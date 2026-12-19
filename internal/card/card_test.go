package card

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

func sample() stats.Stats {
	s := stats.Stats{
		Total: 1294, Private: 1002, Restricted: 990,
		Kinds:     stats.Kinds{Commits: 200, PullRequests: 50, Issues: 20, Reviews: 25, Repositories: 5},
		Languages: []stats.Language{{Name: "Go", Weight: 900}, {Name: "C++", Weight: 50}, {Name: "Jupyter Notebook", Weight: 50}},
	}
	for w := range 53 {
		days := make([]stats.Day, 7)
		for d := range days {
			days[d].Count = (w * d) % 11
		}
		s.Weeks = append(s.Weeks, days)
	}
	for m := time.January; m <= time.December; m++ {
		s.Months = append(s.Months, stats.Month{Month: m, Count: int(m) * 17 % 90})
	}
	return s
}

func TestCardsAreValidXML(t *testing.T) {
	huge := sample()
	huge.Total, huge.Private = 1234567, 1000000
	cases := map[string]stats.Stats{"通常": sample(), "データなし": {}, "大きな値": huge}
	for name, s := range cases {
		for _, card := range All() {
			t.Run(name+"/"+card.Name, func(t *testing.T) {
				svg, err := card.Render(s, DefaultTheme)
				if err != nil {
					t.Fatal(err)
				}
				dec := xml.NewDecoder(strings.NewReader(string(svg)))
				for {
					if _, err := dec.Token(); errors.Is(err, io.EOF) {
						break
					} else if err != nil {
						t.Fatalf("XMLとして不正: %v", err)
					}
				}
				if strings.Contains(string(svg), "NaN") || strings.Contains(string(svg), "%!") {
					t.Error("不正な値が含まれている")
				}
			})
		}
	}
}

func TestDescriptionHasValues(t *testing.T) {
	svg, err := Contributions(sample(), DefaultTheme)
	if err != nil {
		t.Fatal(err)
	}
	if want := "1294 contributions in the last year (292 public, 1002 private)"; !strings.Contains(string(svg), want) {
		t.Errorf("説明文に %q がない", want)
	}
}

func TestContributionsShowsUnclassified(t *testing.T) {
	s := sample()
	s.Unclassified = 5
	svg, err := Contributions(s, DefaultTheme)
	if err != nil {
		t.Fatal(err)
	}
	if want := "(287 public, 1002 private, 5 unclassified)"; !strings.Contains(string(svg), want) {
		t.Errorf("説明文に %q がない", want)
	}
}

func TestPublicOnlyIsStated(t *testing.T) {
	s := sample()
	s.PublicOnly = true
	for _, card := range All() {
		svg, err := card.Render(s, DefaultTheme)
		if err != nil {
			t.Fatal(err)
		}
		if desc := strings.ToLower(string(svg)); !strings.Contains(desc, "public only") && !strings.Contains(desc, "public contributions") {
			t.Errorf("%s の説明文に公開分だけであることが書かれていない", card.Name)
		}
		if strings.Contains(string(svg), "private") {
			t.Errorf("%s の説明文に非公開分がある", card.Name)
		}
	}
}

func TestMissingGlyphIsError(t *testing.T) {
	c, err := newCanvas(width, DefaultTheme)
	if err != nil {
		t.Fatal(err)
	}
	c.jp(0, 0, 10, "犬", colorRed, start)
	if _, err := c.render("", ""); err == nil {
		t.Error("フォントにない文字でエラーにならない")
	}
}

func TestHeatLevel(t *testing.T) {
	for _, tt := range []struct{ count, peak, want int }{{0, 10, 0}, {0, 0, 0}, {1, 100, 1}, {25, 100, 2}, {100, 100, 4}} {
		if got := heatLevel(tt.count, tt.peak); got != tt.want {
			t.Errorf("heatLevel(%d, %d) = %d, want %d", tt.count, tt.peak, got, tt.want)
		}
	}
}

func TestSelect(t *testing.T) {
	tests := []struct {
		names   string
		want    string
		wantErr bool
	}{
		{"", Names(), false},
		{"monthly, activity", "monthly,activity", false},
		{"monthly,monthly", "monthly", false},
		{"monthly,unknown", "", true},
		{"monthly,", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.names, func(t *testing.T) {
			cards, err := Select(tt.names)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			var got []string
			for _, c := range cards {
				got = append(got, c.Name)
			}
			if joined := strings.Join(got, ","); joined != tt.want {
				t.Errorf("Select(%q) = %q, want %q", tt.names, joined, tt.want)
			}
		})
	}
}

func TestBreakdownDescription(t *testing.T) {
	s := sample()
	s.Unclassified = 4
	svg, err := Breakdown(s, DefaultTheme)
	if err != nil {
		t.Fatal(err)
	}
	want := "200 commits, 50 pull requests, 20 issues, 25 reviews, 5 new repositories, 990 private contributions of unknown type, 4 unclassified contributions."
	if !strings.Contains(string(svg), want) {
		t.Errorf("説明文に %q がない", want)
	}
}

func TestBreakdownPublicOnlyHasNoPrivateRow(t *testing.T) {
	s := sample()
	// 公開分だけの集計で値が残っていても、種類の分からない行は描かない
	s.PublicOnly, s.Unclassified = true, 4
	svg, err := Breakdown(s, DefaultTheme)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(svg), "url(#hatch)\" stroke") || strings.Contains(string(svg), "unclassified") {
		t.Error("公開分だけの内訳に、種類の分からない行がある")
	}
}

func TestStreakDescription(t *testing.T) {
	s := stats.Stats{Weeks: [][]stats.Day{
		{{Date: "2026-01-04", Count: 0}, {Count: 1}, {Count: 1}, {Count: 1}, {Count: 0}, {Count: 2}, {Count: 0}},
		{{Count: 3}, {Count: 1}, {Count: 0}},
	}}
	svg, err := Streak(s, DefaultTheme)
	if err != nil {
		t.Fatal(err)
	}
	if want := "<desc id=\"d\">Current streak 2 days, longest streak 3 days, 6 active days in the last 365 days.</desc>"; !strings.Contains(string(svg), want) {
		t.Errorf("説明文に %q がない", want)
	}
	if note := streakNote(s); note != "Last 365 days" {
		t.Errorf("streakNote() = %q, want %q", note, "Last 365 days")
	}
}

func TestStreakMayBeLonger(t *testing.T) {
	// 取得した先頭の日から当日まで毎日活動している
	s := stats.Stats{Weeks: [][]stats.Day{{{Date: "2026-01-04", Count: 1}, {Count: 2}, {Count: 1}}}}
	if note, want := streakNote(s), "Last 365 days · streak may be longer"; note != want {
		t.Errorf("streakNote() = %q, want %q", note, want)
	}
	svg, err := Streak(s, DefaultTheme)
	if err != nil {
		t.Fatal(err)
	}
	if want := "The current streak continues to 2026-01-04, the first day of the data, and may be longer."; !strings.Contains(string(svg), want) {
		t.Errorf("説明文に %q がない", want)
	}
}

func TestActiveRuns(t *testing.T) {
	days := []stats.Day{{Count: 1}, {Count: 1}, {Count: 0}, {Count: 0}, {Count: 2}, {Count: 0}, {Count: 1}}
	got := activeRuns(days)
	want := []run{{0, 1}, {4, 4}, {6, 6}}
	if !slices.Equal(got, want) {
		t.Errorf("activeRuns() = %v, want %v", got, want)
	}
	if got := activeRuns(nil); got != nil {
		t.Errorf("activeRuns(nil) = %v, want nil", got)
	}
}

func TestKindPaletteAvoidsAccent(t *testing.T) {
	for _, accent := range []string{DefaultTheme.accent, colorBlue, "#6fcf97", "#5cc3d6"} {
		theme, err := ParseAccents(accent)
		if err != nil {
			t.Fatal(err)
		}
		palette := theme.For("breakdown").kindPalette(5)
		if len(palette) != 5 {
			t.Fatalf("accent %s: %d 色しかない", accent, len(palette))
		}
		for _, color := range palette[1:] {
			if similar(color, palette[0]) {
				t.Errorf("accent %s: %s が差し色に近い", accent, color)
			}
		}
	}
}

func TestSegmentWidths(t *testing.T) {
	const total = 436.0
	tests := []struct {
		name   string
		counts []int
	}{
		{"少数の項目が続く", []int{5000, 1, 1, 4998}},
		{"0件を含む", []int{10, 0, 3, 0, 1}},
		{"1項目だけ", []int{7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			widths := segmentWidths(tt.counts, total)
			sum := 0.0
			for i, w := range widths {
				if tt.counts[i] == 0 && w != 0 {
					t.Errorf("0件の項目 %d の幅 = %g, want 0", i, w)
				}
				if tt.counts[i] > 0 && w < segmentMin {
					t.Errorf("項目 %d の幅 = %g, want %g 以上", i, w, segmentMin)
				}
				sum += w
			}
			// 開始位置は幅の累積なので、合計が全体の幅に一致すれば帯は重ならず、はみ出さない
			if math.Abs(sum-total) > 1e-9 {
				t.Errorf("幅の合計 = %g, want %g", sum, total)
			}
		})
	}
	if got := segmentWidths([]int{0, 0}, total); got[0] != 0 || got[1] != 0 {
		t.Errorf("すべて0件で幅 = %v", got)
	}
}

func TestStreakBeganEarlier(t *testing.T) {
	// 当日は0件で、前日までの365日連続。先頭の日は活動していない
	days := make([]stats.Day, 371)
	days[0].Date = "2025-12-14"
	for i := 5; i < 370; i++ {
		days[i].Count = 1
	}
	s := stats.Stats{Weeks: [][]stats.Day{days}}
	if note, want := streakNote(s), "Last 365 days · streak began earlier"; note != want {
		t.Errorf("streakNote() = %q, want %q", note, want)
	}
	svg, err := Streak(s, DefaultTheme)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"longest streak 365 days, 364 active days", "began before the last 365 days, and the longest streak counts all of its days."} {
		if !strings.Contains(string(svg), want) {
			t.Errorf("説明文に %q がない", want)
		}
	}
	if strings.Contains(string(svg), "may be longer") {
		t.Error("先頭の日まで続いていないのに、より長い可能性があるとしている")
	}
}

func TestDescriptionUsesSingular(t *testing.T) {
	one := stats.Stats{
		Total: 7, Restricted: 1, Unclassified: 1,
		Kinds: stats.Kinds{Commits: 1, PullRequests: 1, Issues: 1, Reviews: 1, Repositories: 1},
		Weeks: [][]stats.Day{{{Date: "2026-01-04", Count: 0}, {Count: 1}}},
	}
	for _, tt := range []struct {
		render func(stats.Stats, Theme) ([]byte, error)
		want   string
	}{
		{Breakdown, "1 commit, 1 pull request, 1 issue, 1 review, 1 new repository, 1 private contribution of unknown type, 1 unclassified contribution."},
		{Streak, "Current streak 1 day, longest streak 1 day, 1 active day in the last 365 days."},
	} {
		svg, err := tt.render(one, DefaultTheme)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(svg), tt.want) {
			t.Errorf("説明文に %q がない", tt.want)
		}
	}
}

func TestQuantity(t *testing.T) {
	for _, tt := range []struct {
		n    int
		want string
	}{{0, "0 days"}, {1, "1 day"}, {2, "2 days"}} {
		if got := quantity(tt.n, "day", "days"); got != tt.want {
			t.Errorf("quantity(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestExistingCardsUseSingular(t *testing.T) {
	one := stats.Stats{Total: 1, Weeks: [][]stats.Day{{{Date: "2026-01-04", Count: 1}}}}
	public := one
	public.PublicOnly = true
	for _, tt := range []struct {
		name   string
		render func(stats.Stats, Theme) ([]byte, error)
		s      stats.Stats
		want   string
	}{
		{"contributions", Contributions, one, "1 contribution in the last year (1 public, 0 private)."},
		{"contributions の公開分だけ", Contributions, public, "1 public contribution in the last year."},
		{"activity", Activity, one, "1 contribution in the last 1 week, peak 1 per day, current streak 1 day."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svg, err := tt.render(tt.s, DefaultTheme)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(svg), tt.want) {
				t.Errorf("説明文に %q がない", tt.want)
			}
		})
	}
}
