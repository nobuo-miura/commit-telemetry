package card

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

func TestParseAccent(t *testing.T) {
	for _, tt := range []struct{ name, color, accent string }{
		{"空なら既定", "", DefaultTheme.accent},
		{"#付き", "#5CC3D6", "#5cc3d6"},
		{"#なし", "5cc3d6", "#5cc3d6"},
		{"前後の空白", " #5cc3d6 ", "#5cc3d6"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			theme, err := ParseAccent(tt.color)
			if err != nil {
				t.Fatal(err)
			}
			if theme.accent != tt.accent {
				t.Errorf("accent = %q, want %q", theme.accent, tt.accent)
			}
		})
	}
	for _, color := range []string{"gold", "#fff", "#12345g", "##123456", "#1234567"} {
		if _, err := ParseAccent(color); err == nil {
			t.Errorf("ParseAccent(%q) がエラーにならない", color)
		}
	}
}

func TestParseAccents(t *testing.T) {
	blue, green, err := pair(t, "#5cc3d6", "#6fcf97")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, spec      string
		monthly, others Theme
	}{
		{"空", "", DefaultTheme, DefaultTheme},
		{"全体だけ", "#5cc3d6", blue, blue},
		{"カードだけ", "monthly=#5cc3d6", blue, DefaultTheme},
		{"全体とカード", "#6fcf97, monthly=5cc3d6", blue, green},
		{"順番は問わない", "monthly=#5cc3d6,#6fcf97", blue, green},
		{"空の項目は無視", "monthly=#5cc3d6,,", blue, DefaultTheme},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, err := ParseAccents(tt.spec)
			if err != nil {
				t.Fatal(err)
			}
			if got := a.For("monthly"); got != tt.monthly {
				t.Errorf("monthly = %s, want %s", got.accent, tt.monthly.accent)
			}
			for _, name := range []string{"activity", "languages", "contributions"} {
				if got := a.For(name); got != tt.others {
					t.Errorf("%s = %s, want %s", name, got.accent, tt.others.accent)
				}
			}
		})
	}
	for _, tt := range []struct{ spec, want string }{
		{"gold", `invalid accent color "gold"`},
		{"monthly=gold", `monthly: invalid accent color "gold"`},
		{"unknown=#5cc3d6", `unknown card "unknown"`},
		{"monthly=", "monthly: accent color is empty"},
		{"monthly=#5cc3d6,monthly=#6fcf97", "accent color for monthly is set more than once"},
		{"#5cc3d6,#6fcf97", "more than one accent color without a card name"},
	} {
		if _, err := ParseAccents(tt.spec); err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("ParseAccents(%q) = %v, want %q で始まるエラー", tt.spec, err, tt.want)
		}
	}
}

func pair(t *testing.T, a, b string) (Theme, Theme, error) {
	t.Helper()
	ta, err := ParseAccent(a)
	if err != nil {
		return Theme{}, Theme{}, err
	}
	tb, err := ParseAccent(b)
	return ta, tb, err
}

func TestParseAccentKeepsDefault(t *testing.T) {
	// 既定と同じ色なら、調整済みの既定の濃淡をそのまま使う
	for _, color := range []string{"#d5b465", "D5B465"} {
		if theme, err := ParseAccent(color); err != nil || theme != DefaultTheme {
			t.Errorf("ParseAccent(%q) = %+v, %v, want DefaultTheme", color, theme, err)
		}
	}
}

func TestParseAccentHeat(t *testing.T) {
	theme, err := ParseAccent("#5cc3d6")
	if err != nil {
		t.Fatal(err)
	}
	if theme.heat[0] != heatEmpty {
		t.Errorf("活動なしの塗り = %s, want %s", theme.heat[0], heatEmpty)
	}
	// 段階が上がるほど明るくなる
	for i := 1; i < len(theme.heat); i++ {
		prev, cur := rgb(theme.heat[i-1]), rgb(theme.heat[i])
		if cur[0]+cur[1]+cur[2] <= prev[0]+prev[1]+prev[2] {
			t.Errorf("heat[%d] %s が heat[%d] %s より明るくない", i, theme.heat[i], i-1, theme.heat[i-1])
		}
	}
}

func TestLanguagePalette(t *testing.T) {
	if got := DefaultTheme.languagePalette(); len(got) != languageCount || got[0] != DefaultTheme.accent || got[1] != colorBlue {
		t.Errorf("既定の配色 = %v", got)
	}
	for _, color := range append([]string{"#5cc3d6", "#7b8ae6", "#f0492c"}, languageColors...) {
		theme, err := ParseAccent(color)
		if err != nil {
			t.Fatal(err)
		}
		palette := theme.languagePalette()
		if len(palette) != languageCount {
			t.Errorf("%s: 色の数 = %d, want %d", color, len(palette), languageCount)
		}
		for i, a := range palette {
			for _, b := range palette[i+1:] {
				if similar(a, b) {
					t.Errorf("%s: %s と %s が近い（%v）", color, a, b, palette)
				}
			}
		}
	}
}

func TestMix(t *testing.T) {
	for _, tt := range []struct {
		a, b  string
		ratio float64
		want  string
	}{
		{"#000000", "#ffffff", 0, "#000000"},
		{"#000000", "#ffffff", 1, "#ffffff"},
		{"#000000", "#ffffff", 0.5, "#808080"},
		{"#102030", "#305070", 0.5, "#203850"},
	} {
		if got := mix(tt.a, tt.b, tt.ratio); got != tt.want {
			t.Errorf("mix(%s, %s, %v) = %s, want %s", tt.a, tt.b, tt.ratio, got, tt.want)
		}
	}
}

func TestOtherColorDiffersFromLanguages(t *testing.T) {
	for _, color := range []string{"", colorMuted, "#a5a5ad", "#5cc3d6"} {
		theme, err := ParseAccent(color)
		if err != nil {
			t.Fatal(err)
		}
		other := theme.otherColor()
		for _, c := range theme.languagePalette() {
			if similar(c, other) {
				t.Errorf("差し色 %q: OTHER の %s が言語の色 %s に近い", color, other, c)
			}
		}
	}
	if DefaultTheme.otherColor() != colorMuted {
		t.Errorf("既定の OTHER の色 = %s, want %s", DefaultTheme.otherColor(), colorMuted)
	}
}

func TestAccentIsUsedInEveryCard(t *testing.T) {
	const accent = "#5cc3d6"
	theme, err := ParseAccent(accent)
	if err != nil {
		t.Fatal(err)
	}
	// 言語の色の候補を使い切るよう、色を分けて表示する数より多くの言語を用意する
	s := sample()
	s.Languages = nil
	for i := range languageCount + 2 {
		s.Languages = append(s.Languages, stats.Language{Name: fmt.Sprintf("L%d", i), Weight: float64(20 - i)})
	}
	for _, card := range All() {
		svg, err := card.Render(s, theme)
		if err != nil {
			t.Fatal(err)
		}
		// 共通の定義（グラデーションなど）は全カードに入るため、描画している部分だけを調べる
		_, body, ok := strings.Cut(string(svg), "</defs>")
		if !ok {
			t.Fatalf("%s に共通の定義がない", card.Name)
		}
		used := strings.Contains(body, `fill="`+accent+`"`) || strings.Contains(body, `stroke="`+accent+`"`)
		// 年間の合計の数字と非公開の枠は赤で描き、差し色は使わない
		if want := card.Name != "contributions"; used != want {
			t.Errorf("%s: 差し色で描いた要素がある = %t, want %t", card.Name, used, want)
		}
		switch card.Name {
		case "languages":
			// 金色は2位以降の色の候補に含まれるため、1位の色が差し色かを確かめる
			legend := legendColors.FindAllStringSubmatch(body, -1)
			if len(legend) == 0 || legend[0][1] != accent {
				t.Errorf("languages: 1位の色 = %v, want %s", legend, accent)
			}
		default:
			if strings.Contains(body, DefaultTheme.accent) {
				t.Errorf("%s に既定の金色が残っている", card.Name)
			}
		}
	}
}

// legendColors は言語カードの凡例の色見本から、色を取り出す。
var legendColors = regexp.MustCompile(`width="9" height="9" fill="(#[0-9a-f]{6})"`)
