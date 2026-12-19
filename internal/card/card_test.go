package card

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

func sample() stats.Stats {
	s := stats.Stats{
		Total: 1294, Private: 1002,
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
