// Package github は GitHub GraphQL API から統計値を取得する。
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

// DefaultEndpoint は GitHub GraphQL API のURL。
const DefaultEndpoint = "https://api.github.com/graphql"

// listLimit は、APIが1回の応答で返す一覧の上限。
const listLimit = 100

// countFields は、種類別の件数と、公開・非公開を見分けるためのリポジトリ別の内訳。
const countFields = `
      totalCommitContributions
      totalPullRequestContributions
      totalIssueContributions
      totalPullRequestReviewContributions
      totalRepositoryContributions
      commitContributionsByRepository(maxRepositories: 100) { repository { isPrivate } contributions { totalCount } }
      pullRequestContributionsByRepository(maxRepositories: 100) { repository { isPrivate } contributions { totalCount } }
      issueContributionsByRepository(maxRepositories: 100) { repository { isPrivate } contributions { totalCount } }
      pullRequestReviewContributionsByRepository(maxRepositories: 100) { repository { isPrivate } contributions { totalCount } }
      repositoryContributions(first: 100) { nodes { repository { isPrivate } } }`

// splitFields は、期間を分けて取得し直すときの項目。
// 合計と種類の分からない非公開分も、種類別の件数と同じ時点で取得する。
const splitFields = countFields + `
      restrictedContributionsCount
      contributionCalendar { totalContributions }`

const totalQuery = `query($login: String!) {
  user(login: $login) {
    contributionsCollection {` + countFields + `
      restrictedContributionsCount
      contributionCalendar { totalContributions weeks { contributionDays { date } } }
    }
  }
}`

const calendarQuery = `query($login: String!) {
  user(login: $login) {
    contributionsCollection { contributionCalendar { weeks { contributionDays { date contributionCount } } } }
  }
}`

const languageFields = `pageInfo { hasNextPage endCursor } edges { size node { name } }`

const repositoriesQuery = `query($login: String!, $cursor: String, $privacy: RepositoryPrivacy) {
  user(login: $login) {
    repositories(first: 100, after: $cursor, ownerAffiliations: OWNER, isFork: false, privacy: $privacy) {
      pageInfo { hasNextPage endCursor }
      nodes {
        name
        languages(first: 100) { ` + languageFields + ` }
      }
    }
  }
}`

// languagesQuery は1つのリポジトリの言語一覧の続きを取得する。
const languagesQuery = `query($login: String!, $name: String!, $cursor: String!) {
  user(login: $login) {
    repository(name: $name) { languages(first: 100, after: $cursor) { ` + languageFields + ` } }
  }
}`

// monthCount は月別グラフに使う月数。当月を含む。
const monthCount = 12

type response[T any] struct {
	Data struct {
		User *T `json:"user"`
	} `json:"data"`
	Errors []graphQLError `json:"errors"`
}

type graphQLError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type repository struct {
	Private bool `json:"isPrivate"`
}

type byRepository []struct {
	Repository    repository `json:"repository"`
	Contributions struct {
		Total int `json:"totalCount"`
	} `json:"contributions"`
}

// sum は一覧にある全件数と、そのうち非公開リポジトリの件数を返す。
func (b byRepository) sum() (total, private int) {
	for _, r := range b {
		total += r.Contributions.Total
		if r.Repository.Private {
			private += r.Contributions.Total
		}
	}
	return total, private
}

type breakdown struct {
	Commits         int          `json:"totalCommitContributions"`
	Pulls           int          `json:"totalPullRequestContributions"`
	Issues          int          `json:"totalIssueContributions"`
	Reviews         int          `json:"totalPullRequestReviewContributions"`
	Repositories    int          `json:"totalRepositoryContributions"`
	CommitsByRepo   byRepository `json:"commitContributionsByRepository"`
	PullsByRepo     byRepository `json:"pullRequestContributionsByRepository"`
	IssuesByRepo    byRepository `json:"issueContributionsByRepository"`
	ReviewsByRepo   byRepository `json:"pullRequestReviewContributionsByRepository"`
	NewRepositories struct {
		Nodes []struct {
			Repository repository `json:"repository"`
		} `json:"nodes"`
	} `json:"repositoryContributions"`
}

// private は、トークンで読める非公開リポジトリの件数を種類別に数える。
// 一覧が上限で切れていて数えきれない場合は ok が false になる。
func (b breakdown) private() (n stats.Kinds, ok bool) {
	ok = true
	for _, kind := range []struct {
		list  byRepository
		total int
		count *int
	}{
		{b.CommitsByRepo, b.Commits, &n.Commits},
		{b.PullsByRepo, b.Pulls, &n.PullRequests},
		{b.IssuesByRepo, b.Issues, &n.Issues},
		{b.ReviewsByRepo, b.Reviews, &n.Reviews},
	} {
		listed, private := kind.list.sum()
		if len(kind.list) >= listLimit && listed < kind.total {
			ok = false
		}
		*kind.count = private
	}
	for _, r := range b.NewRepositories.Nodes {
		if r.Repository.Private {
			n.Repositories++
		}
	}
	if listed := len(b.NewRepositories.Nodes); listed >= listLimit && listed < b.Repositories {
		ok = false
	}
	return n, ok
}

// kinds は種類別の件数を返す。
func (b breakdown) kinds() stats.Kinds {
	return stats.Kinds{Commits: b.Commits, PullRequests: b.Pulls, Issues: b.Issues, Reviews: b.Reviews, Repositories: b.Repositories}
}

// periodCounts は1つの期間の件数。
type periodCounts struct {
	breakdown
	Restricted int `json:"restrictedContributionsCount"`
	Calendar   struct {
		Total int `json:"totalContributions"`
	} `json:"contributionCalendar"`
}

// split は、期間の件数を公開・非公開に分けた結果。
type split struct {
	public, private stats.Kinds
	restricted      int // 種類の分からない非公開分
	total           int // 種類別の件数がないものも含めた合計
}

func (a split) add(b split) split {
	return split{a.public.Add(b.public), a.private.Add(b.private), a.restricted + b.restricted, a.total + b.total}
}

type week struct {
	Days []struct {
		Date  date `json:"date"`
		Count int  `json:"contributionCount"`
	} `json:"contributionDays"`
}

type totalUser struct {
	Collection struct {
		breakdown
		Restricted int `json:"restrictedContributionsCount"`
		Calendar   struct {
			Total int    `json:"totalContributions"`
			Weeks []week `json:"weeks"`
		} `json:"contributionCalendar"`
	} `json:"contributionsCollection"`
}

type calendarUser struct {
	Collection struct {
		Calendar struct {
			Weeks []week `json:"weeks"`
		} `json:"contributionCalendar"`
	} `json:"contributionsCollection"`
}

type pageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

type languageEdge struct {
	Size int `json:"size"`
	Node struct {
		Name string `json:"name"`
	} `json:"node"`
}

type languageList struct {
	PageInfo pageInfo       `json:"pageInfo"`
	Edges    []languageEdge `json:"edges"`
}

type languageRepository struct {
	Name      string       `json:"name"`
	Languages languageList `json:"languages"`
}

type repositoriesUser struct {
	Repositories struct {
		PageInfo pageInfo             `json:"pageInfo"`
		Nodes    []languageRepository `json:"nodes"`
	} `json:"repositories"`
}

type languagesUser struct {
	Repository *struct {
		Languages languageList `json:"languages"`
	} `json:"repository"`
}

// Client は GitHub GraphQL API のクライアント。
type Client struct {
	endpoint string
	token    string
	// languagesToken は言語の取得だけに使うトークン
	languagesToken string
	http           *http.Client
	now            func() time.Time
}

// NewClient は指定したエンドポイントとトークンを使うクライアントを返す。
func NewClient(endpoint, token string) *Client {
	return &Client{endpoint: endpoint, token: token, languagesToken: token, http: &http.Client{Timeout: 30 * time.Second}, now: time.Now}
}

// UseForLanguages は、言語の取得だけに使うトークンを指定する。
// 非公開リポジトリを読めるトークンでも、種類によっては一部の活動が件数から抜けるため、件数の取得とは分ける。
func (c *Client) UseForLanguages(token string) { c.languagesToken = token }

// Fetch は login の統計値のうち、sections で指定したものだけを取得する。
// publicOnly が true の場合は、公開リポジトリの分だけを集計する。
func (c *Client) Fetch(ctx context.Context, login string, sections stats.Section, publicOnly bool) (stats.Stats, error) {
	s := stats.Stats{PublicOnly: publicOnly}
	steps := []struct {
		section stats.Section
		fetch   func(context.Context, string, *stats.Stats) error
	}{
		{stats.SectionTotal | stats.SectionKinds, func(ctx context.Context, login string, s *stats.Stats) error {
			return c.fetchTotal(ctx, login, s, sections&stats.SectionTotal != 0)
		}},
		{stats.SectionCalendar | stats.SectionCalendarYear, func(ctx context.Context, login string, s *stats.Stats) error {
			return c.fetchCalendar(ctx, login, s, sections&stats.SectionCalendarYear != 0)
		}},
		{stats.SectionLanguages, c.fetchLanguages},
		{stats.SectionMonths, c.fetchMonths},
	}
	for _, step := range steps {
		if sections&step.section == 0 {
			continue
		}
		if err := step.fetch(ctx, login, &s); err != nil {
			return stats.Stats{}, err
		}
	}
	return s, nil
}

// fetchTotal は直近1年の合計と種類別の件数を取得する。
// 公開分だけの場合か splitPrivate が true の場合は、非公開リポジトリの分を種類別の件数から切り分ける。
// トークンの権限によっては、非公開の活動が restrictedContributionsCount ではなく種類別の件数に入る。
// 切り分けにはリポジトリ別の一覧を数え直す必要があり、1日の一覧が上限を超えると失敗するため、使わない場合は行わない。
func (c *Client) fetchTotal(ctx context.Context, login string, s *stats.Stats, splitPrivate bool) error {
	u, err := post[totalUser](ctx, c, totalQuery, map[string]any{"login": login})
	if err != nil {
		return err
	}
	cc := u.Collection
	splitYear := func() (split, error) {
		var year period
		if weeks := cc.Calendar.Weeks; len(weeks) > 0 && len(weeks[0].Days) > 0 {
			last := weeks[len(weeks)-1].Days
			year = period{weeks[0].Days[0].Date.Time, last[len(last)-1].Date.Time}
		}
		pc := periodCounts{breakdown: cc.breakdown, Restricted: cc.Restricted}
		pc.Calendar.Total = cc.Calendar.Total
		return c.separate(ctx, login, pc, year)
	}
	if s.PublicOnly {
		r, err := splitYear()
		if err != nil {
			return err
		}
		s.Kinds = r.public
		s.Total = s.Kinds.Sum()
		return nil
	}
	kinds, restricted, total := cc.kinds(), cc.Restricted, cc.Calendar.Total
	if splitPrivate {
		r, err := splitYear()
		if err != nil {
			return err
		}
		// 期間を分けて取得し直した場合も、すべての内訳が同じ取得結果からの値になる
		kinds, restricted, total = r.public.Add(r.private), r.restricted, r.total
		s.Private = r.restricted + r.private.Sum()
	}
	s.Total, s.Kinds, s.Restricted = total, kinds, restricted
	// 合計には Discussion など種類別の件数がないものも含まれ、公開・非公開を確定できない
	s.Unclassified = max(0, total-restricted-kinds.Sum())
	return nil
}

// fetchCalendar は直近1年の日別件数を取得する。
// 公開分だけの場合、wholeYear が false なら表示する週と連続活動日数に必要な日だけを、true なら直近 stats.YearDays 日と連続活動日数に必要な日を公開分に数え直す。
func (c *Client) fetchCalendar(ctx context.Context, login string, s *stats.Stats, wholeYear bool) error {
	u, err := post[calendarUser](ctx, c, calendarQuery, map[string]any{"login": login})
	if err != nil {
		return err
	}
	for _, w := range u.Collection.Calendar.Weeks {
		days := make([]stats.Day, 0, len(w.Days))
		for _, d := range w.Days {
			days = append(days, stats.Day{Date: d.Date.Format(time.DateOnly), Count: d.Count})
		}
		s.Weeks = append(s.Weeks, days)
	}
	switch {
	case !s.PublicOnly:
		return nil
	case wholeYear:
		return c.keepPublicYear(ctx, login, s)
	default:
		return c.keepPublicDays(ctx, login, s)
	}
}

// keepPublicDays は s.Weeks の件数を公開分だけに置き換える。
// カレンダーは非公開分を含む合計しか返さないため、活動のある日の公開分を数え直す。
// 使わない日の取得失敗に影響されないよう、表示する週と、連続活動日数に必要な日だけを残す。
func (c *Client) keepPublicDays(ctx context.Context, login string, s *stats.Stats) error {
	start := max(0, len(s.Weeks)-stats.ActivityWeeks)
	older := s.Weeks[:start]
	s.Weeks = s.Weeks[start:]
	if err := c.countPublicDays(ctx, login, s.Weeks); err != nil {
		return err
	}
	if !s.StreakReachesStart() {
		return nil
	}
	streak, err := c.publicStreak(ctx, login, slices.Concat(older...))
	if err != nil {
		return err
	}
	if len(streak) > 0 {
		s.Weeks = slices.Concat([][]stats.Day{streak}, s.Weeks)
	}
	return nil
}

// keepPublicYear は、直近 stats.YearDays 日の件数を公開分だけに置き換える。
// それより前の日は結果に影響しないため、取得の失敗に影響されないよう、現在の連続活動が続いている日だけを数え直し、ほかは0件とする。
// ほかのカードと日別データを共有するため、週の区切りは保ち、日は削らない。
func (c *Client) keepPublicYear(ctx context.Context, login string, s *stats.Stats) error {
	cut := max(0, len(s.Days())-stats.YearDays)
	var older []*stats.Day
	var recent [][]stats.Day
	seen := 0
	for _, w := range s.Weeks {
		split := min(len(w), max(0, cut-seen))
		for i := range split {
			older = append(older, &w[i])
		}
		if split < len(w) {
			recent = append(recent, w[split:])
		}
		seen += len(w)
	}
	if err := c.countPublicDays(ctx, login, recent); err != nil {
		return err
	}
	before := make([]stats.Day, len(older))
	for i, d := range older {
		before[i] = *d
		d.Count = 0
	}
	if len(older) == 0 || !(stats.Stats{Weeks: recent}).StreakReachesStart() {
		return nil
	}
	streak, err := c.publicStreak(ctx, login, before)
	if err != nil {
		return err
	}
	for i, d := range streak {
		older[len(older)-len(streak)+i].Count = d.Count
	}
	return nil
}

// publicStreak は、days の最後の日からさかのぼって公開分の活動が続いている日を、古い順に返す。
// 途切れた日より前は結果に影響しないため、内訳を確定できない日があっても失敗しない。
func (c *Client) publicStreak(ctx context.Context, login string, days []stats.Day) ([]stats.Day, error) {
	var periods []period // 新しい順
	for _, d := range slices.Backward(days) {
		if d.Count == 0 {
			break
		}
		day, err := parsePeriod(d)
		if err != nil {
			return nil, err
		}
		periods = append(periods, day)
	}
	var streak []stats.Day // 新しい順
	for b, err := range eachPeriod[breakdown](ctx, c, login, countFields, periods) {
		if err != nil {
			return nil, err
		}
		day := periods[len(streak)]
		r, err := c.separate(ctx, login, periodCounts{breakdown: b}, day)
		if err != nil {
			return nil, err
		}
		count := r.public.Sum()
		if count == 0 {
			break
		}
		streak = append(streak, stats.Day{Date: day.from.Format(time.DateOnly), Count: count})
	}
	slices.Reverse(streak)
	return streak, nil
}

// parsePeriod は d の1日だけの期間を返す。
func parsePeriod(d stats.Day) (period, error) {
	day, err := time.Parse(time.DateOnly, d.Date)
	if err != nil {
		return period{}, fmt.Errorf("decode GitHub API response: %w", err)
	}
	return period{day, day}, nil
}

// countPublicDays は weeks の各日の件数を、公開分だけに書き換える。
func (c *Client) countPublicDays(ctx context.Context, login string, weeks [][]stats.Day) error {
	var active []*stats.Day
	var periods []period
	for _, w := range weeks {
		for i := range w {
			if w[i].Count == 0 {
				continue
			}
			day, err := parsePeriod(w[i])
			if err != nil {
				return err
			}
			active = append(active, &w[i])
			periods = append(periods, day)
		}
	}
	counts, err := c.countPublic(ctx, login, periods)
	if err != nil {
		return err
	}
	for i, n := range counts {
		active[i].Count = n
	}
	return nil
}

// countPublic は期間ごとに、公開リポジトリだと確定できた件数を返す。
func (c *Client) countPublic(ctx context.Context, login string, periods []period) ([]int, error) {
	list, err := fetchPeriods[breakdown](ctx, c, login, countFields, periods)
	if err != nil {
		return nil, err
	}
	counts := make([]int, len(list))
	for i, b := range list {
		r, err := c.separate(ctx, login, periodCounts{breakdown: b}, periods[i])
		if err != nil {
			return nil, err
		}
		counts[i] = r.public.Sum()
	}
	return counts, nil
}

// separate は p の期間の件数 pc を、公開リポジトリと非公開リポジトリの分に種類別に分ける。
// リポジトリ別の一覧は上限を超えた分を取得できないため、切れている場合は期間を半分に分けて取得し直す。
// 取得し直した場合は、その間に活動が増えたり公開範囲が変わったりしても食い違わないよう、
// 合計と種類の分からない非公開分も含め、すべて分けた期間の結果から求める。
func (c *Client) separate(ctx context.Context, login string, pc periodCounts, p period) (split, error) {
	if n, ok := pc.private(); ok {
		return split{pc.kinds().Sub(n), n, pc.Restricted, pc.Calendar.Total}, nil
	}
	days := int(p.to.Sub(p.from) / (24 * time.Hour))
	if days < 1 {
		return split{}, fmt.Errorf("cannot separate private activity: more than %d repositories on %s", listLimit, p.from.Format(time.DateOnly))
	}
	middle := p.from.AddDate(0, 0, days/2)
	halves := []period{{p.from, middle}, {middle.AddDate(0, 0, 1), p.to}}
	list, err := fetchPeriods[periodCounts](ctx, c, login, splitFields, halves)
	if err != nil {
		return split{}, err
	}
	var sum split
	for i, half := range halves {
		r, err := c.separate(ctx, login, list[i], half)
		if err != nil {
			return split{}, err
		}
		sum = sum.add(r)
	}
	return sum, nil
}

// fetchLanguages は所有するリポジトリ（フォークを除く）の言語を取得する。
// 公開分だけの場合を除き、トークンで読める非公開リポジトリを含む。
func (c *Client) fetchLanguages(ctx context.Context, login string, s *stats.Stats) error {
	reader := *c
	reader.token = c.languagesToken
	c = &reader
	var repos []languageRepository
	variables := map[string]any{"login": login}
	if s.PublicOnly {
		variables["privacy"] = "PUBLIC"
	}
	for {
		u, err := post[repositoriesUser](ctx, c, repositoriesQuery, variables)
		if err != nil {
			return err
		}
		repos = append(repos, u.Repositories.Nodes...)
		if !u.Repositories.PageInfo.HasNextPage {
			break
		}
		variables["cursor"] = u.Repositories.PageInfo.EndCursor
	}
	langs := map[string]float64{}
	for _, repo := range repos {
		edges, err := c.allLanguages(ctx, login, repo.Name, repo.Languages)
		if err != nil {
			return err
		}
		size := 0
		for _, e := range edges {
			size += e.Size
		}
		if size == 0 {
			continue
		}
		// 大きなファイルを持つリポジトリに偏らないよう、リポジトリごとの構成比を足し合わせる
		for _, e := range edges {
			langs[e.Node.Name] += float64(e.Size) / float64(size)
		}
	}
	for name, weight := range langs {
		s.Languages = append(s.Languages, stats.Language{Name: name, Weight: weight})
	}
	return nil
}

// allLanguages は first に続くページを取得し、リポジトリのすべての言語を返す。
func (c *Client) allLanguages(ctx context.Context, login, name string, first languageList) ([]languageEdge, error) {
	edges := first.Edges
	for page := first.PageInfo; page.HasNextPage; {
		u, err := post[languagesUser](ctx, c, languagesQuery, map[string]any{"login": login, "name": name, "cursor": page.EndCursor})
		if err != nil {
			return nil, err
		}
		if u.Repository == nil {
			return nil, fmt.Errorf("repository %q not found", name)
		}
		edges = append(edges, u.Repository.Languages.Edges...)
		page = u.Repository.Languages.PageInfo
	}
	return edges, nil
}

type monthActivity struct {
	Calendar struct {
		Total int `json:"totalContributions"`
	} `json:"contributionCalendar"`
}

// fetchMonths は当月を含む直近12か月の月別件数を取得する。
func (c *Client) fetchMonths(ctx context.Context, login string, s *stats.Stats) error {
	now := c.now().UTC()
	first := time.Date(now.Year(), now.Month()-monthCount+1, 1, 0, 0, 0, 0, time.UTC)
	periods := make([]period, monthCount)
	for i := range periods {
		periods[i] = period{first.AddDate(0, i, 0), first.AddDate(0, i+1, -1)}
	}
	counts := make([]int, monthCount)
	if s.PublicOnly {
		var err error
		if counts, err = c.countPublic(ctx, login, periods); err != nil {
			return err
		}
	} else {
		list, err := fetchPeriods[monthActivity](ctx, c, login, "contributionCalendar { totalContributions }", periods)
		if err != nil {
			return err
		}
		for i, m := range list {
			counts[i] = m.Calendar.Total
		}
	}
	for i, n := range counts {
		s.Months = append(s.Months, stats.Month{Month: periods[i].from.Month(), Count: n})
	}
	return nil
}

// date は "2006-01-02" 形式の日付。
type date struct{ time.Time }

// UnmarshalJSON は日付の文字列を読み取る。
func (d *date) UnmarshalJSON(b []byte) (err error) {
	d.Time, err = time.Parse(`"`+time.DateOnly+`"`, string(b))
	return err
}

// period は from から to まで（両端を含む）の日付の期間。
type period struct{ from, to time.Time }

// periodBatch は1回のリクエストで取得する期間の最大数。
const periodBatch = 30

// fetchPeriods は、すべての期間の fields を取得する。
func fetchPeriods[T any](ctx context.Context, c *Client, login, fields string, periods []period) ([]T, error) {
	list := make([]T, 0, len(periods))
	for v, err := range eachPeriod[T](ctx, c, login, fields, periods) {
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, nil
}

// eachPeriod は期間ごとに contributionsCollection の fields を取得し、periods の順に渡す。
// 複数の期間をまとめて取得し、重すぎて処理されなかった場合は、まとめる数を半分にして取得し直す。
// 途中で読むのをやめれば、残りの期間は取得しない。エラーを渡した場合はそこで終わる。
func eachPeriod[T any](ctx context.Context, c *Client, login, fields string, periods []period) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		size := periodBatch
		for len(periods) > 0 {
			size = min(size, len(periods))
			list, err := fetchBatch[T](ctx, c, login, fields, periods[:size])
			if errors.Is(err, errTooHeavy) && size > 1 {
				size /= 2
				continue
			}
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, v := range list {
				if !yield(v, nil) {
					return
				}
			}
			periods = periods[size:]
		}
	}
}

// fetchBatch は periods を1回のリクエストで取得する。
// APIは時刻を無視して日付単位で数え、期間にかかる日をすべて含める。
// 境界の日を二重に数えないよう、UTCの0時から始まる日付単位の期間だけを渡す。
func fetchBatch[T any](ctx context.Context, c *Client, login, fields string, periods []period) ([]T, error) {
	var q strings.Builder
	q.WriteString("query($login: String!) { user(login: $login) {")
	for i, p := range periods {
		fmt.Fprintf(&q, ` p%d: contributionsCollection(from: "%sT00:00:00Z", to: "%sT23:59:59Z") { %s }`,
			i, p.from.Format(time.DateOnly), p.to.Format(time.DateOnly), fields)
	}
	q.WriteString(" } }")
	res, err := post[map[string]T](ctx, c, q.String(), map[string]any{"login": login})
	if err != nil {
		return nil, err
	}
	list := make([]T, len(periods))
	for i := range periods {
		v, ok := (*res)[fmt.Sprintf("p%d", i)]
		if !ok {
			return nil, errors.New("GitHub API response has no data for a requested period")
		}
		list[i] = v
	}
	return list, nil
}

// errTooHeavy は、時間切れかリソースの上限により、APIがリクエストを処理しきれなかったことを示す。
// 取得する範囲を小さくすれば成功する可能性がある。
var errTooHeavy = errors.New("request timed out or exceeded resource limits")

// isTooHeavy は、GraphQL のエラーがリソースの上限によるものかを返す。
func (e graphQLError) isTooHeavy() bool {
	return e.Type == "RESOURCE_LIMITS_EXCEEDED" || strings.Contains(strings.ToLower(e.Message), "resource limits")
}

// markTimeout は、err が時間切れによるものなら errTooHeavy を付け加える。
// 呼び出し元の中断や期限切れは、取得し直しても成功しないため対象にしない。
func markTimeout(ctx context.Context, err error) error {
	if e, ok := errors.AsType[net.Error](err); ok && e.Timeout() && ctx.Err() == nil {
		return fmt.Errorf("%w: %w", errTooHeavy, err)
	}
	return err
}

// post は GraphQL クエリを送り、応答の user を T として返す。
func post[T any](ctx context.Context, c *Client, query string, variables map[string]any) (_ *T, err error) {
	body, err := json.Marshal(map[string]any{
		"query":     query,
		"variables": variables,
	})
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call GitHub API: %w", markTimeout(ctx, err))
	}
	defer func() { err = errors.Join(err, res.Body.Close()) }()

	if res.StatusCode != http.StatusOK {
		msg, err := io.ReadAll(io.LimitReader(res.Body, 512))
		// 本文は補足の情報なので、読めなくてもステータスを伝える。ただし、呼び出し元の中断はそのまま返す
		if err != nil && ctx.Err() != nil {
			return nil, fmt.Errorf("read GitHub API response: %w", ctx.Err())
		}
		err = fmt.Errorf("GitHub API error: %s: %s", res.Status, msg)
		// どちらもAPI側の時間切れを表す
		if res.StatusCode == http.StatusBadGateway || res.StatusCode == http.StatusGatewayTimeout {
			err = fmt.Errorf("%w: %w", errTooHeavy, err)
		}
		return nil, err
	}
	var r response[T]
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		// 制限時間は本文の読み取りにも及ぶため、ここで時間切れになることもある
		return nil, fmt.Errorf("decode GitHub API response: %w", markTimeout(ctx, err))
	}
	if len(r.Errors) > 0 {
		err := fmt.Errorf("GitHub API error: %s", r.Errors[0].Message)
		if slices.ContainsFunc(r.Errors, graphQLError.isTooHeavy) {
			err = fmt.Errorf("%w: %w", errTooHeavy, err)
		}
		return nil, err
	}
	if r.Data.User == nil {
		return nil, errors.New("user not found")
	}
	return r.Data.User, nil
}
