package card

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Theme はカードの差し色。月別のグラフ、活動の六角形、言語の1位などに使う。
type Theme struct {
	accent string
	heat   [5]string // 活動量の段階ごとの六角形の塗り。0 は活動なし
}

// DefaultTheme は既定の金色の差し色。
var DefaultTheme = Theme{
	accent: "#d5b465",
	heat:   [5]string{heatEmpty, "#3b3527", "#6f6140", "#a48c53", "#efcb74"},
}

// heatEmpty は活動のない六角形の塗り。差し色によらず同じにする。
const heatEmpty = "#1d1d21"

var hexColor = regexp.MustCompile(`^#?([0-9a-fA-F]{6})$`)

// ParseAccent は "#rrggbb" または "rrggbb" 形式の色から差し色を作る。空文字列なら DefaultTheme を返す。
// YAML では # 以降がコメントになるため、# のない形式も受け付ける。
func ParseAccent(color string) (Theme, error) {
	color = strings.TrimSpace(color)
	if color == "" {
		return DefaultTheme, nil
	}
	m := hexColor.FindStringSubmatch(color)
	if m == nil {
		return Theme{}, fmt.Errorf("invalid accent color %q: use a hex color such as #d5b465", color)
	}
	accent := "#" + strings.ToLower(m[1])
	if accent == DefaultTheme.accent {
		return DefaultTheme, nil
	}
	// 既定の濃淡と同じく、最も強い段階は差し色より少し明るくし、ほかの段階は背景との中間色にする
	bright := mix(accent, "#ffffff", 0.15)
	t := Theme{accent: accent}
	t.heat[0] = heatEmpty
	for i, ratio := range []float64{0.14, 0.39, 0.64} {
		t.heat[i+1] = mix(heatEmpty, bright, ratio)
	}
	t.heat[4] = bright
	return t, nil
}

// Accents はカードごとの差し色。
type Accents struct {
	base   Theme
	byCard map[string]Theme
}

// ParseAccents は差し色の指定を読み取る。指定はカンマ区切りで、次の2種類を組み合わせられる。
//   - "#5cc3d6": 名前を指定していないカードの差し色
//   - "monthly=#5cc3d6": そのカードの差し色
//
// 空文字列や、どちらも指定がないカードには DefaultTheme を使う。
func ParseAccents(spec string) (Accents, error) {
	a := Accents{base: DefaultTheme, byCard: map[string]Theme{}}
	hasBase := false
	for entry := range strings.SplitSeq(spec, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		name, color, named := strings.Cut(entry, "=")
		if !named {
			if hasBase {
				return Accents{}, fmt.Errorf("more than one accent color without a card name: %q", spec)
			}
			theme, err := ParseAccent(entry)
			if err != nil {
				return Accents{}, err
			}
			a.base, hasBase = theme, true
			continue
		}
		name = strings.TrimSpace(name)
		if !slices.ContainsFunc(All(), func(c Card) bool { return c.Name == name }) {
			return Accents{}, fmt.Errorf("unknown card %q (available: %s)", name, Names())
		}
		if _, ok := a.byCard[name]; ok {
			return Accents{}, fmt.Errorf("accent color for %s is set more than once", name)
		}
		if strings.TrimSpace(color) == "" {
			return Accents{}, fmt.Errorf("%s: accent color is empty", name)
		}
		theme, err := ParseAccent(color)
		if err != nil {
			return Accents{}, fmt.Errorf("%s: %w", name, err)
		}
		a.byCard[name] = theme
	}
	return a, nil
}

// For は name のカードに使う差し色を返す。
func (a Accents) For(name string) Theme {
	if t, ok := a.byCard[name]; ok {
		return t
	}
	return a.base
}

// mix は2つの "#rrggbb" 形式の色を、b の割合が ratio になるよう混ぜる。
func mix(a, b string, ratio float64) string {
	ca, cb := rgb(a), rgb(b)
	var out [3]int
	for i := range out {
		out[i] = int(math.Round(float64(ca[i])*(1-ratio) + float64(cb[i])*ratio))
	}
	return fmt.Sprintf("#%02x%02x%02x", out[0], out[1], out[2])
}

func rgb(color string) [3]int {
	v, _ := strconv.ParseUint(color[1:], 16, 32) // 呼び出し元で形式を確認済み
	return [3]int{int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff)}
}
