package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

// トークンで非公開リポジトリの活動も読める場合の応答。公開分はコミット3・PR2・Issue1・レビュー1・作成1。
const activityPage = `{"data":{"user":{"contributionsCollection":{
"totalCommitContributions":8,"totalPullRequestContributions":6,"totalIssueContributions":4,"totalPullRequestReviewContributions":3,"totalRepositoryContributions":2,"restrictedContributionsCount":4,
"commitContributionsByRepository":[{"repository":{"isPrivate":false},"contributions":{"totalCount":3}},{"repository":{"isPrivate":true},"contributions":{"totalCount":5}}],
"pullRequestContributionsByRepository":[{"repository":{"isPrivate":false},"contributions":{"totalCount":2}},{"repository":{"isPrivate":true},"contributions":{"totalCount":4}}],
"issueContributionsByRepository":[{"repository":{"isPrivate":false},"contributions":{"totalCount":1}},{"repository":{"isPrivate":true},"contributions":{"totalCount":3}}],
"pullRequestReviewContributionsByRepository":[{"repository":{"isPrivate":false},"contributions":{"totalCount":1}},{"repository":{"isPrivate":true},"contributions":{"totalCount":2}}],
"repositoryContributions":{"nodes":[{"repository":{"isPrivate":false}},{"repository":{"isPrivate":true}}]},
"contributionCalendar":{"totalContributions":27,"weeks":[{"contributionDays":[{"date":"2026-01-04","contributionCount":27}]}]}}}}}`

const repositoriesPage1 = `{"data":{"user":{"repositories":{"pageInfo":{"hasNextPage":true,"endCursor":"next"},
"nodes":[{"name":"a","languages":{"edges":[{"size":100,"node":{"name":"Go"}}]}}]}}}}`

// 非公開リポジトリ c の言語一覧には続きがある。
const repositoriesPage2 = `{"data":{"user":{"repositories":{"pageInfo":{"hasNextPage":false},
"nodes":[{"name":"b","languages":{"edges":[]}},
{"name":"c","languages":{"pageInfo":{"hasNextPage":true,"endCursor":"more"},"edges":[{"size":2000,"node":{"name":"C#"}}]}}]}}}}`

const languagesPage = `{"data":{"user":{"repository":{"languages":{"pageInfo":{"hasNextPage":false},
"edges":[{"size":1000,"node":{"name":"Go"}},{"size":1000,"node":{"name":"Rust"}}]}}}}}`

func monthsPage() string {
	months := make([]string, monthCount)
	for i := range months {
		months[i] = fmt.Sprintf(`"p%d":{"contributionCalendar":{"totalContributions":%d}}`, i, i*3)
	}
	return fmt.Sprintf(`{"data":{"user":{%s}}}`, strings.Join(months, ","))
}

// newTestClient は応答を模したサーバーに接続するクライアントと、受け取ったデータの種類の記録を返す。
func newTestClient(t *testing.T) (*Client, *[]string) {
	t.Helper()
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); auth != "Bearer dummy" {
			t.Errorf("Authorization = %q", auth)
		}
		var req struct {
			Query     string `json:"query"`
			Variables struct {
				Cursor  *string `json:"cursor"`
				Privacy *string `json:"privacy"`
			} `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("リクエストを解釈できない: %v", err)
		}
		kind, page := "", activityPage
		switch q := req.Query; {
		case strings.Contains(q, "p0:"):
			kind, page = "months", monthsPage()
			for _, want := range []string{`p0: contributionsCollection(from: "2025-03-01T00:00:00Z", to: "2025-03-31T23:59:59Z")`, `p11: contributionsCollection(from: "2026-02-01T00:00:00Z", to: "2026-02-28T23:59:59Z")`} {
				if !strings.Contains(q, want) {
					t.Errorf("クエリに %q がない", want)
				}
			}
		case strings.Contains(q, "repository(name:"):
			kind, page = "languages", languagesPage
		case strings.Contains(q, "repositories("):
			kind, page = "repositories", repositoriesPage1
			if req.Variables.Privacy != nil {
				kind += ":" + *req.Variables.Privacy
			}
			if req.Variables.Cursor != nil {
				page = repositoriesPage2
			}
		case strings.Contains(q, "restrictedContributionsCount"):
			kind = "total"
		case strings.Contains(q, "contributionDays"):
			kind = "calendar"
		default:
			t.Errorf("想定外のクエリ: %s", q)
		}
		got = append(got, kind)
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := NewClient(srv.URL, "dummy")
	c.now = func() time.Time { return time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC) }
	return c, &got
}

func TestFetchSeparatesPrivateActivity(t *testing.T) {
	c, _ := newTestClient(t)
	s, err := c.Fetch(t.Context(), "octocat", stats.SectionTotal|stats.SectionCalendar, false)
	if err != nil {
		t.Fatal(err)
	}
	if s.Total != 27 || s.Private != 19 || s.Public() != 8 {
		t.Errorf("Total, Private, Public = %d, %d, %d, want 27, 19, 8", s.Total, s.Private, s.Public())
	}
	if len(s.Weeks) != 1 || s.Weeks[0][0].Count != 27 {
		t.Errorf("Weeks = %+v", s.Weeks)
	}
}

func TestFetchKinds(t *testing.T) {
	tests := []struct {
		name       string
		publicOnly bool
		kinds      stats.Kinds
		restricted int
	}{
		{"非公開分を含む", false, stats.Kinds{Commits: 8, PullRequests: 6, Issues: 4, Reviews: 3, Repositories: 2}, 4},
		{"公開分だけ", true, stats.Kinds{Commits: 3, PullRequests: 2, Issues: 1, Reviews: 1, Repositories: 1}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := newTestClient(t)
			s, err := c.Fetch(t.Context(), "octocat", stats.SectionKinds, tt.publicOnly)
			if err != nil {
				t.Fatal(err)
			}
			if s.Kinds != tt.kinds || s.Restricted != tt.restricted {
				t.Errorf("Kinds, Restricted = %+v, %d, want %+v, %d", s.Kinds, s.Restricted, tt.kinds, tt.restricted)
			}
		})
	}
}

func TestFetchLanguages(t *testing.T) {
	c, _ := newTestClient(t)
	s, err := c.Fetch(t.Context(), "octocat", stats.SectionLanguages, false)
	if err != nil {
		t.Fatal(err)
	}
	// Go は公開リポジトリの100%と、続きのページにある非公開リポジトリの25%を合算する
	want := []stats.Share{{Name: "Go", Ratio: 0.625}, {Name: "C#", Ratio: 0.25}, {Name: "Rust", Ratio: 0.125}}
	if got := s.TopLanguages(5); !slices.Equal(got, want) {
		t.Errorf("TopLanguages() = %+v, want %+v", got, want)
	}
}

func TestFetchLanguagesPublicOnly(t *testing.T) {
	c, got := newTestClient(t)
	if _, err := c.Fetch(t.Context(), "octocat", stats.SectionLanguages, true); err != nil {
		t.Fatal(err)
	}
	if want := []string{"repositories:PUBLIC", "repositories:PUBLIC", "languages"}; !slices.Equal(*got, want) {
		t.Errorf("リクエスト = %v, want %v", *got, want)
	}
}

func TestUseForLanguages(t *testing.T) {
	c, _ := newTestClient(t)
	used := map[string][]string{}
	c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		kind := "件数"
		if strings.Contains(string(body), "languages(") {
			kind = "言語"
		}
		if token := r.Header.Get("Authorization"); !slices.Contains(used[kind], token) {
			used[kind] = append(used[kind], token)
		}
		r.Header.Set("Authorization", "Bearer dummy") // 応答を模したサーバーが受け付ける値
		return http.DefaultTransport.RoundTrip(r)
	})
	c.UseForLanguages("languages")
	// 言語の後に取得する月別の件数に、言語用のトークンが使われないことも確かめる
	sections := stats.SectionTotal | stats.SectionCalendar | stats.SectionLanguages | stats.SectionMonths
	if _, err := c.Fetch(t.Context(), "octocat", sections, false); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Bearer dummy"}; !slices.Equal(used["件数"], want) {
		t.Errorf("件数に使ったトークン = %v, want %v", used["件数"], want)
	}
	if want := []string{"Bearer languages"}; !slices.Equal(used["言語"], want) {
		t.Errorf("言語に使ったトークン = %v, want %v", used["言語"], want)
	}
}

func TestFetchMonths(t *testing.T) {
	c, _ := newTestClient(t)
	s, err := c.Fetch(t.Context(), "octocat", stats.SectionMonths, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Months) != 12 || s.Months[0].Month != time.March || s.Months[11] != (stats.Month{Month: time.February, Count: 33}) {
		t.Errorf("Months = %+v", s.Months)
	}
}

func TestFetchRequestsOnlyNeededSections(t *testing.T) {
	tests := []struct {
		name     string
		sections stats.Section
		want     []string
	}{
		{"合計", stats.SectionTotal, []string{"total"}},
		{"日別", stats.SectionCalendar, []string{"calendar"}},
		{"言語", stats.SectionLanguages, []string{"repositories", "repositories", "languages"}},
		{"月別", stats.SectionMonths, []string{"months"}},
		{"組み合わせ", stats.SectionCalendar | stats.SectionMonths, []string{"calendar", "months"}},
		{"1年分の日別", stats.SectionCalendarYear, []string{"calendar"}},
		{"種類別", stats.SectionKinds, []string{"total"}},
		{"合計と種類別", stats.SectionTotal | stats.SectionKinds, []string{"total"}},
		{"日別と1年分の日別", stats.SectionCalendar | stats.SectionCalendarYear, []string{"calendar"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, got := newTestClient(t)
			if _, err := c.Fetch(t.Context(), "octocat", tt.sections, false); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(*got, tt.want) {
				t.Errorf("リクエスト = %v, want %v", *got, tt.want)
			}
		})
	}
}

var periodPattern = regexp.MustCompile(`(p\d+): contributionsCollection\(from: "([^"]+)", to: "([^"]+)"\)`)

// fakeCommits は、start からの日ごとのコミット先リポジトリの数をもとに応答するサーバーを作る。
// 各リポジトリへのコミットは1日1件とし、リポジトリ別の一覧は上限で切り、公開リポジトリを先に並べる。
// 実際のAPIと同じく、期間は時刻を無視して日付単位で数える。
func fakeCommits(t *testing.T, start string, public, private []int) *Client {
	t.Helper()
	first, err := time.Parse(time.DateOnly, start)
	if err != nil {
		t.Fatal(err)
	}
	date := func(i int) string { return first.AddDate(0, 0, i).Format(time.DateOnly) }
	collection := func(from, to string) string {
		total := 0
		var repos []string
		for _, kind := range []struct {
			perDay  []int
			private bool
		}{{public, false}, {private, true}} {
			for i, n := range kind.perDay {
				if date(i) < from[:10] || date(i) > to[:10] {
					continue
				}
				total += n
				for range n {
					repos = append(repos, fmt.Sprintf(`{"repository":{"isPrivate":%t},"contributions":{"totalCount":1}}`, kind.private))
				}
			}
		}
		var weeks []string
		for i := 0; i < len(public); i += 7 {
			var days []string
			for d := i; d < min(i+7, len(public)); d++ {
				days = append(days, fmt.Sprintf(`{"date":%q,"contributionCount":%d}`, date(d), public[d]+private[d]))
			}
			weeks = append(weeks, `{"contributionDays":[`+strings.Join(days, ",")+`]}`)
		}
		return fmt.Sprintf(`{"totalCommitContributions":%d,"commitContributionsByRepository":[%s],"contributionCalendar":{"totalContributions":%d,"weeks":[%s]}}`,
			total, strings.Join(repos[:min(listLimit, len(repos))], ","), total, strings.Join(weeks, ","))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("リクエストを解釈できない: %v", err)
		}
		fields := []string{`"contributionsCollection":` + collection(date(0), date(len(public)-1))}
		if periods := periodPattern.FindAllStringSubmatch(req.Query, -1); periods != nil {
			fields = nil
			for _, p := range periods {
				fields = append(fields, fmt.Sprintf("%q:%s", p[1], collection(p[2], p[3])))
			}
		}
		_, _ = fmt.Fprintf(w, `{"data":{"user":{%s}}}`, strings.Join(fields, ","))
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, "dummy")
}

func TestFetchTotalKeepsUnknownContributionsUnclassified(t *testing.T) {
	tests := []struct {
		name                          string
		total                         int
		public, private, unclassified int
	}{
		{"すべて内訳がある", 2, 1, 1, 0},
		{"内訳のない件数は公開にも非公開にも入れない", 5, 1, 1, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests++
				_, _ = fmt.Fprintf(w, `{"data":{"user":{"contributionsCollection":{"totalPullRequestContributions":1,"restrictedContributionsCount":1,"contributionCalendar":{"totalContributions":%d}}}}}`, tt.total)
			}))
			defer srv.Close()
			s, err := NewClient(srv.URL, "dummy").Fetch(t.Context(), "octocat", stats.SectionTotal, false)
			if err != nil {
				t.Fatal(err)
			}
			if s.Public() != tt.public || s.Private != tt.private || s.Unclassified != tt.unclassified {
				t.Errorf("Public, Private, Unclassified = %d, %d, %d, want %d, %d, %d", s.Public(), s.Private, s.Unclassified, tt.public, tt.private, tt.unclassified)
			}
			if requests != 1 {
				t.Errorf("リクエスト = %d 回, want 1", requests)
			}
		})
	}
}

// repoList は、各リポジトリに1件ずつ活動したリポジトリ別の一覧を返す。
func repoList(n int, private bool) string {
	list := make([]string, n)
	for i := range list {
		list[i] = fmt.Sprintf(`{"repository":{"isPrivate":%t},"contributions":{"totalCount":1}}`, private)
	}
	return "[" + strings.Join(list, ",") + "]"
}

// splitServer は、2026-01-01 からの2日間の年間の集計と、期間を分けて取得し直したときの p0・p1 の応答を返すサーバーに接続するクライアントを返す。
// 年間の集計は、種類別の件数などの項目 year と合計 total からなる。
func splitServer(t *testing.T, year string, total int, p0, p1 string) *Client {
	t.Helper()
	yearPage := fmt.Sprintf(`{"data":{"user":{"contributionsCollection":{%s,`+
		`"contributionCalendar":{"totalContributions":%d,"weeks":[{"contributionDays":[{"date":"2026-01-01"},{"date":"2026-01-02"}]}]}}}}}`, year, total)
	halves := `{"data":{"user":{"p0":{` + p0 + `},"p1":{` + p1 + `}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("リクエストを解釈できない: %v", err)
		}
		page := yearPage
		if periodPattern.MatchString(req.Query) {
			page = halves
			// 応答は取得項目に関係なく値を返すため、取り直すときに合計と種類の分からない非公開分を問い合わせていることを確かめる
			for _, field := range []string{"restrictedContributionsCount", "contributionCalendar { totalContributions }"} {
				if !strings.Contains(req.Query, field) {
					t.Errorf("期間を分けて取得し直すクエリに %q がない", field)
				}
			}
		}
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, "dummy")
}

// commits は、コミット数 n の件数と一覧を返す。一覧は上限で切る。
func commits(n int, private bool) string {
	return fmt.Sprintf(`"totalCommitContributions":%d,"commitContributionsByRepository":%s`, n, repoList(min(n, listLimit), private))
}

// calendar は、合計 total と、種類の分からない非公開分 restricted の項目を返す。
func calendar(total, restricted int) string {
	return fmt.Sprintf(`"restrictedContributionsCount":%d,"contributionCalendar":{"totalContributions":%d}`, restricted, total)
}

func TestFetchCountsFromSameResponse(t *testing.T) {
	tests := []struct {
		name       string
		year       string // 年間の集計の種類別の件数と、種類の分からない非公開分
		yearTotal  int
		p0, p1     string // 期間を分けて取得し直したときの応答
		publicOnly bool
		kinds      stats.Kinds
		total      int
		public     int
		private    int
	}{
		// 取得し直すまでに、非公開のIssueが1件増える
		{"活動が増える・公開分だけ", commits(101, false), 101,
			commits(51, false) + "," + calendar(51, 0), commits(50, false) + `,"totalIssueContributions":1,"issueContributionsByRepository":` + repoList(1, true) + "," + calendar(51, 0),
			true, stats.Kinds{Commits: 101}, 101, 101, 0},
		{"活動が増える・公開コミット", commits(101, false), 101,
			commits(51, false) + "," + calendar(51, 0), commits(50, false) + `,"totalIssueContributions":1,"issueContributionsByRepository":` + repoList(1, true) + "," + calendar(51, 0),
			false, stats.Kinds{Commits: 101, Issues: 1}, 102, 101, 1},
		{"活動が増える・非公開コミット", commits(101, true), 101,
			commits(51, true) + "," + calendar(51, 0), commits(50, true) + `,"totalIssueContributions":1,"issueContributionsByRepository":` + repoList(1, true) + "," + calendar(51, 0),
			false, stats.Kinds{Commits: 101, Issues: 1}, 102, 0, 102},
		// 合計111件のまま、トークンで読めなかった非公開の10件が公開になる
		{"非公開から公開になる", commits(101, false) + "," + `"restrictedContributionsCount":10`, 111,
			commits(51, false) + "," + calendar(51, 0), commits(60, false) + "," + calendar(60, 0),
			false, stats.Kinds{Commits: 111}, 111, 111, 0},
		// 合計111件のまま、公開の10件がトークンで読めない非公開になる
		{"公開から非公開になる", commits(101, false) + "," + `"restrictedContributionsCount":10`, 111,
			commits(51, false) + "," + calendar(51, 0), commits(40, false) + "," + calendar(60, 20),
			false, stats.Kinds{Commits: 91}, 111, 91, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := splitServer(t, tt.year, tt.yearTotal, tt.p0, tt.p1).Fetch(t.Context(), "octocat", stats.SectionTotal|stats.SectionKinds, tt.publicOnly)
			if err != nil {
				t.Fatal(err)
			}
			if s.Kinds != tt.kinds || s.Total != tt.total || s.Public() != tt.public || s.Private != tt.private {
				t.Errorf("Kinds, Total, Public, Private = %+v, %d, %d, %d, want %+v, %d, %d, %d",
					s.Kinds, s.Total, s.Public(), s.Private, tt.kinds, tt.total, tt.public, tt.private)
			}
		})
	}
}

func TestFetchKindsIgnoresListLimit(t *testing.T) {
	// 非公開分を切り分けないなら、1日に上限を超える数のリポジトリで活動していても種類別の件数を取得できる
	c := fakeCommits(t, "2026-01-01", []int{100}, []int{1})
	s, err := c.Fetch(t.Context(), "octocat", stats.SectionKinds, false)
	if err != nil {
		t.Fatal(err)
	}
	if s.Kinds.Commits != 101 || s.Total != 101 || s.Private != 0 {
		t.Errorf("Commits, Total, Private = %d, %d, %d, want 101, 101, 0", s.Kinds.Commits, s.Total, s.Private)
	}
	// 合計も必要なら、従来どおり切り分けに失敗する
	if _, err := c.Fetch(t.Context(), "octocat", stats.SectionTotal|stats.SectionKinds, false); err == nil {
		t.Error("合計の取得でエラーにならない")
	}
}

func TestFetchCalendarIgnoresListLimit(t *testing.T) {
	// 1日に上限を超える数のリポジトリで活動していても、全体の日別件数だけなら取得できる
	c := fakeCommits(t, "2026-01-01", []int{100}, []int{1})
	if _, err := c.Fetch(t.Context(), "octocat", stats.SectionCalendar, false); err != nil {
		t.Error(err)
	}
}

func TestFetchCountsPrivateBeyondListLimit(t *testing.T) {
	t.Run("期間を分けて数える", func(t *testing.T) {
		// どこで分けても境界の日を二重に数えないよう、毎日活動がある状態で確かめる
		public, private := make([]int, 40), make([]int, 40)
		for i := range public {
			public[i], private[i] = 30, 1
		}
		s, err := fakeCommits(t, "2025-12-14", public, private).Fetch(t.Context(), "octocat", stats.SectionTotal, false)
		if err != nil {
			t.Fatal(err)
		}
		if s.Private != 40 || s.Public() != 1200 {
			t.Errorf("Private, Public = %d, %d, want 40, 1200", s.Private, s.Public())
		}
	})
	t.Run("1日で上限を超えたらエラーにする", func(t *testing.T) {
		c := fakeCommits(t, "2025-12-13", []int{0, 100, 0}, []int{0, 1, 0})
		if _, err := c.Fetch(t.Context(), "octocat", stats.SectionTotal, false); err == nil || !strings.Contains(err.Error(), "2025-12-14") {
			t.Errorf("err = %v, want 対象日を含むエラー", err)
		}
	})
	t.Run("ちょうど上限ならそのまま数える", func(t *testing.T) {
		s, err := fakeCommits(t, "2025-12-13", []int{99}, []int{1}).Fetch(t.Context(), "octocat", stats.SectionTotal, false)
		if err != nil || s.Private != 1 || s.Public() != 99 {
			t.Errorf("Private, Public = %d, %d, err = %v, want 1, 99", s.Private, s.Public(), err)
		}
	})
}

func TestFetchPublicOnly(t *testing.T) {
	// 期間をまとめて取得する単位（periodBatch）をまたぐ日数で確かめる
	public, private := make([]int, 70), make([]int, 70)
	for i := range public {
		public[i], private[i] = i%4, i%3
	}
	want := 0
	for _, n := range public {
		want += n
	}
	c := fakeCommits(t, "2026-01-01", public, private)
	c.now = func() time.Time { return time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC) }
	s, err := c.Fetch(t.Context(), "octocat", stats.SectionTotal|stats.SectionCalendar|stats.SectionMonths, true)
	if err != nil {
		t.Fatal(err)
	}
	if !s.PublicOnly || s.Total != want || s.Private != 0 || s.Unclassified != 0 {
		t.Errorf("Total, Private, Unclassified = %d, %d, %d, want %d, 0, 0", s.Total, s.Private, s.Unclassified, want)
	}
	for i, d := range s.Days() {
		if d.Count != public[i] {
			t.Errorf("%s = %d, want %d", d.Date, d.Count, public[i])
		}
	}
	months := 0
	for _, m := range s.Months {
		months += m.Count
	}
	if months != want {
		t.Errorf("月別の合計 = %d, want %d", months, want)
	}
}

func TestFetchPublicCalendarReadsOnlyNeededDays(t *testing.T) {
	const days = 53 * 7
	shown := days - stats.ActivityWeeks*7
	// 1日の一覧の上限を超え、公開分を確定できない日
	overLimit := func(public, private []int, day int) { public[day], private[day] = listLimit, 1 }
	fetch := func(t *testing.T, public, private []int) (stats.Stats, error) {
		t.Helper()
		return fakeCommits(t, "2025-12-14", public, private).Fetch(t.Context(), "octocat", stats.SectionCalendar, true)
	}

	t.Run("表示範囲より前の日は影響しない", func(t *testing.T) {
		public, private := make([]int, days), make([]int, days)
		overLimit(public, private, shown-1)
		public[days-1] = 2
		s, err := fetch(t, public, private)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Weeks) != stats.ActivityWeeks || s.Streak() != 1 {
			t.Errorf("週数, Streak = %d, %d, want %d, 1", len(s.Weeks), s.Streak(), stats.ActivityWeeks)
		}
	})
	t.Run("連続日数が表示範囲を超えたらさかのぼる", func(t *testing.T) {
		public, private := make([]int, days), make([]int, days)
		const streak = 200
		for i := days - streak; i < days; i++ {
			public[i] = 1
		}
		private[days-streak-1] = 1 // 非公開だけの日は連続に含めない
		overLimit(public, private, 0)
		s, err := fetch(t, public, private)
		if err != nil {
			t.Fatal(err)
		}
		if s.Streak() != streak {
			t.Errorf("Streak = %d, want %d", s.Streak(), streak)
		}
	})
	for _, tt := range []struct {
		name    string
		private int // 途切れた日の非公開分の件数
	}{
		{"活動のない日で途切れたら、それより前は影響しない", 0},
		{"非公開だけの日で途切れたら、それより前は影響しない", 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			public, private := make([]int, days), make([]int, days)
			for i := shown; i < days; i++ {
				public[i] = 1
			}
			private[shown-1] = tt.private
			overLimit(public, private, shown-2)
			s, err := fetch(t, public, private)
			if err != nil {
				t.Fatal(err)
			}
			if want := days - shown; s.Streak() != want {
				t.Errorf("Streak = %d, want %d", s.Streak(), want)
			}
		})
	}
	t.Run("連続している日を確定できなければエラーにする", func(t *testing.T) {
		public, private := make([]int, days), make([]int, days)
		for i := shown; i < days; i++ {
			public[i] = 1
		}
		overLimit(public, private, shown-1)
		if _, err := fetch(t, public, private); err == nil {
			t.Error("エラーにならない")
		}
	})
	t.Run("1年分を指定したら表示範囲より前の日も数え直す", func(t *testing.T) {
		public, private := make([]int, days), make([]int, days)
		// 直近365日に入り、表示範囲より前の日
		for i := 10; i < 20; i++ {
			public[i], private[i+20] = 1, 1
		}
		public[days-1] = 1
		s, err := fakeCommits(t, "2025-12-14", public, private).Fetch(t.Context(), "octocat", stats.SectionCalendar|stats.SectionCalendarYear, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Weeks) != 53 || s.LongestStreak() != 10 || s.ActiveDays() != 11 || s.Streak() != 1 {
			t.Errorf("週数, LongestStreak, ActiveDays, Streak = %d, %d, %d, %d, want 53, 10, 11, 1", len(s.Weeks), s.LongestStreak(), s.ActiveDays(), s.Streak())
		}
	})
	// 53週分のうち、直近365日より前の日
	older := days - stats.YearDays
	t.Run("1年分を指定しても直近365日より前の日は影響しない", func(t *testing.T) {
		public, private := make([]int, days), make([]int, days)
		for i := range older {
			overLimit(public, private, i)
		}
		public[days-1] = 1
		s, err := fakeCommits(t, "2025-12-14", public, private).Fetch(t.Context(), "octocat", stats.SectionCalendarYear, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Weeks) != 53 || len(s.Days()) != days || s.Streak() != 1 || s.ActiveDays() != 1 {
			t.Errorf("週数, 日数, Streak, ActiveDays = %d, %d, %d, %d, want 53, %d, 1, 1", len(s.Weeks), len(s.Days()), s.Streak(), s.ActiveDays(), days)
		}
	})
	t.Run("1年分を指定して連続が直近365日を超えたらさかのぼる", func(t *testing.T) {
		public, private := make([]int, days), make([]int, days)
		for i := 2; i < days; i++ {
			public[i] = 1
		}
		private[1] = 1 // 非公開だけの日は連続に含めない
		overLimit(public, private, 0)
		s, err := fakeCommits(t, "2025-12-14", public, private).Fetch(t.Context(), "octocat", stats.SectionCalendar|stats.SectionCalendarYear, true)
		if err != nil {
			t.Fatal(err)
		}
		if s.Streak() != days-2 || s.LongestStreak() != days-2 || s.Days()[1].Count != 0 {
			t.Errorf("Streak, LongestStreak, 2日目 = %d, %d, %d, want %d, %d, 0", s.Streak(), s.LongestStreak(), s.Days()[1].Count, days-2, days-2)
		}
		if got := s.RecentWeeks(stats.ActivityWeeks); len(got) != stats.ActivityWeeks || len(got[len(got)-1]) != 7 {
			t.Errorf("activity の週の区切りが崩れている: %d 週", len(got))
		}
	})
	t.Run("1年分を指定したら直近365日の日を確定できなければエラーにする", func(t *testing.T) {
		public, private := make([]int, days), make([]int, days)
		overLimit(public, private, older)
		_, err := fakeCommits(t, "2025-12-14", public, private).Fetch(t.Context(), "octocat", stats.SectionCalendarYear, true)
		if err == nil {
			t.Error("エラーにならない")
		}
	})
	t.Run("表示範囲の日を確定できなければエラーにする", func(t *testing.T) {
		public, private := make([]int, days), make([]int, days)
		overLimit(public, private, shown)
		if _, err := fetch(t, public, private); err == nil {
			t.Error("エラーにならない")
		}
	})
}

// textBody は、text を本文とする応答を作る関数を返す。
func textBody(text string) func() io.ReadCloser {
	return func() io.ReadCloser { return io.NopCloser(strings.NewReader(text)) }
}

// roundTripFunc は、応答を差し替えるための http.RoundTripper。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// failWhen は、reject が true を返したリクエストに、指定した応答を返させる。
// reject には、リクエストに含まれる期間の開始日を渡す。返り値はリクエストごとの期間の数。
func failWhen(t *testing.T, c *Client, status int, body func() io.ReadCloser, reject func(dates []string) bool) *[]int {
	t.Helper()
	var sizes []int
	c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		query, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		r.Body = io.NopCloser(bytes.NewReader(query))
		var req struct {
			Query string `json:"query"`
		}
		if err := json.Unmarshal(query, &req); err != nil {
			return nil, err
		}
		var dates []string
		for _, p := range periodPattern.FindAllStringSubmatch(req.Query, -1) {
			dates = append(dates, p[2][:10])
		}
		if len(dates) > 0 {
			sizes = append(sizes, len(dates))
		}
		if reject(dates) {
			return &http.Response{
				StatusCode: status, Status: fmt.Sprintf("%d %s", status, http.StatusText(status)),
				Body: body(), Request: r,
			}, nil
		}
		return http.DefaultTransport.RoundTrip(r)
	})
	return &sizes
}

func TestFetchPublicStreakSurvivesHeavyOlderDays(t *testing.T) {
	const days = 53 * 7
	shown := days - stats.ActivityWeeks*7
	// 表示範囲は毎日公開の活動があり、直前の日は非公開だけ、それより前にも活動がある
	public, private := make([]int, days), make([]int, days)
	for i := range public {
		if i != shown-1 {
			public[i] = 1
		}
	}
	private[shown-1] = 3
	const start = "2025-12-14"
	first, err := time.Parse(time.DateOnly, start)
	if err != nil {
		t.Fatal(err)
	}
	boundary := first.AddDate(0, 0, shown-1).Format(time.DateOnly)
	fetch := func(t *testing.T, status int, body func() io.ReadCloser, reject func(string) bool) (stats.Stats, error) {
		t.Helper()
		c := fakeCommits(t, start, public, private)
		failWhen(t, c, status, body, func(dates []string) bool { return slices.ContainsFunc(dates, reject) })
		return c.Fetch(t.Context(), "octocat", stats.SectionCalendar, true)
	}
	older := func(date string) bool { return date < boundary }

	for _, tt := range []struct {
		name   string
		status int
		body   func() io.ReadCloser
	}{
		{"504", http.StatusGatewayTimeout, textBody("We couldn't respond to your request in time")},
		{"502", http.StatusBadGateway, textBody("")},
		{"リソース上限（種類）", http.StatusOK, textBody(`{"data":{"user":{"p0":null}},"errors":[{"type":"RESOURCE_LIMITS_EXCEEDED","message":"exceeded"}]}`)},
		{"リソース上限（文言）", http.StatusOK, textBody(`{"data":{"user":{"p0":null}},"errors":[{"message":"Resource limits for this query exceeded."}]}`)},
		{"本文の途中で時間切れ", http.StatusOK, func() io.ReadCloser { return timeoutBody{strings.NewReader(`{"data":`)} }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := fetch(t, tt.status, tt.body, older)
			if err != nil {
				t.Fatal(err)
			}
			if want := days - shown; s.Streak() != want {
				t.Errorf("Streak = %d, want %d", s.Streak(), want)
			}
		})
	}
	t.Run("途切れたかを判定する日を取得できなければエラーにする", func(t *testing.T) {
		_, err := fetch(t, http.StatusGatewayTimeout, textBody(""), func(date string) bool { return date == boundary })
		if err == nil || !strings.Contains(err.Error(), "504") {
			t.Errorf("err = %v, want 504 を含むエラー", err)
		}
	})
}

func TestFetchPeriodsReducesBatch(t *testing.T) {
	public := make([]int, 60)
	for i := range public {
		public[i] = i + 1
	}
	fetch := func(t *testing.T, status int, limit int) (stats.Stats, []int, error) {
		t.Helper()
		c := fakeCommits(t, "2026-01-01", public, make([]int, len(public)))
		sizes := failWhen(t, c, status, textBody(""), func(dates []string) bool { return len(dates) > limit })
		s, err := c.Fetch(t.Context(), "octocat", stats.SectionCalendar, true)
		return s, *sizes, err
	}
	t.Run("まとめる数を減らしても順番と件数が変わらない", func(t *testing.T) {
		s, sizes, err := fetch(t, http.StatusGatewayTimeout, 10)
		if err != nil {
			t.Fatal(err)
		}
		for i, d := range s.Days() {
			if d.Count != public[i] {
				t.Errorf("%s = %d, want %d", d.Date, d.Count, public[i])
			}
		}
		if want := []int{30, 15, 7, 7, 7, 7, 7, 7, 7, 7, 4}; !slices.Equal(sizes, want) {
			t.Errorf("期間の数 = %v, want %v", sizes, want)
		}
	})
	t.Run("ほかのエラーでは取得し直さない", func(t *testing.T) {
		_, sizes, err := fetch(t, http.StatusUnauthorized, 10)
		if err == nil || len(sizes) != 1 {
			t.Errorf("err = %v, リクエスト = %v, want 1回で失敗", err, sizes)
		}
	})
}

func TestPostTimeout(t *testing.T) {
	// どちらの段階でも、クライアントが切断するまで応答を終えない
	for _, tt := range []struct {
		name    string
		respond func(http.ResponseWriter)
	}{
		{"応答の開始前", func(http.ResponseWriter) {}},
		{"本文の途中", func(w http.ResponseWriter) {
			_, _ = io.WriteString(w, `{"data":`)
			_ = http.NewResponseController(w).Flush()
		}},
	} {
		newClient := func(t *testing.T) *Client {
			t.Helper()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				tt.respond(w)
				<-r.Context().Done()
			}))
			t.Cleanup(srv.Close)
			return NewClient(srv.URL, "dummy")
		}
		const limit = 100 * time.Millisecond
		t.Run(tt.name+"に時間切れ", func(t *testing.T) {
			c := newClient(t)
			c.http.Timeout = limit
			if _, err := post[totalUser](t.Context(), c, totalQuery, nil); !errors.Is(err, errTooHeavy) {
				t.Errorf("err = %v, want errTooHeavy", err)
			}
		})
		t.Run(tt.name+"に呼び出し元の期限切れ", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			if _, err := post[totalUser](ctx, newClient(t), totalQuery, nil); err == nil || errors.Is(err, errTooHeavy) {
				t.Errorf("err = %v, want errTooHeavy 以外のエラー", err)
			}
		})
	}
}

func TestCancelWhileReadingErrorBody(t *testing.T) {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, status := range []int{http.StatusForbidden, http.StatusGatewayTimeout} {
		for _, days := range []int{1, 3} {
			t.Run(fmt.Sprintf("%d、%d日分", status, days), func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				c := NewClient("http://127.0.0.1", "dummy")
				requests := 0
				c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
					requests++
					return &http.Response{
						StatusCode: status, Status: http.StatusText(status), Request: r,
						Body: cancelBody{cancel},
					}, nil
				})
				periods := make([]period, days)
				for i := range periods {
					periods[i] = period{day.AddDate(0, 0, i), day.AddDate(0, 0, i)}
				}
				_, err := fetchPeriods[breakdown](ctx, c, "octocat", countFields, periods)
				if !errors.Is(err, context.Canceled) || errors.Is(err, errTooHeavy) {
					t.Errorf("err = %v, want context.Canceled", err)
				}
				if requests != 1 {
					t.Errorf("リクエスト = %d回, want 1回", requests)
				}
			})
		}
	}
}

// cancelBody は、読み取りの途中で呼び出し元が中断した応答の本文。
type cancelBody struct{ cancel context.CancelFunc }

func (b cancelBody) Read([]byte) (int, error) {
	b.cancel()
	return 0, context.Canceled
}

func (cancelBody) Close() error { return nil }

// timeoutBody は、途中まで読んだところで時間切れになる応答の本文。
type timeoutBody struct{ io.Reader }

func (b timeoutBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err == io.EOF {
		err = context.DeadlineExceeded
	}
	return n, err
}

func (timeoutBody) Close() error { return nil }

func TestFetchErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"HTTPエラー", http.StatusUnauthorized, "Bad credentials", "401"},
		{"GraphQLエラー", http.StatusOK, `{"errors":[{"message":"rate limited"}]}`, "rate limited"},
		{"ユーザーなし", http.StatusOK, `{"data":{"user":null}}`, "user not found"},
		{"不正なJSON", http.StatusOK, `<html>`, "decode GitHub API response"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			_, err := NewClient(srv.URL, "dummy").Fetch(t.Context(), "octocat", stats.SectionTotal, false)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q を含むエラー", err, tt.want)
			}
		})
	}
}
