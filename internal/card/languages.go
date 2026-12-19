package card

import (
	"fmt"
	"math"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

// languageCount は色を分けて表示する言語の数。残りの合計には otherColor の色を使う。
const languageCount = 7

// languageColors は2位以降の言語に順に割り当てる色の候補。1位には差し色を使う。
// 差し色に近い色は区別しにくいため除き、末尾の候補で補う。
var languageColors = []string{colorBlue, colorRed, "#6fcf97", "#c58be0", "#5cc3d6", "#e08a4a", DefaultTheme.accent, "#ff7eb6"}

// languagePalette は上位の言語に順に割り当てる色を返す。
func (t Theme) languagePalette() []string {
	palette := []string{t.accent}
	for _, color := range languageColors {
		if len(palette) == languageCount {
			break
		}
		if !similar(color, t.accent) {
			palette = append(palette, color)
		}
	}
	return palette
}

// colorOtherAlt は、差し色が colorMuted に近い場合に、残りの合計に使う色。
const colorOtherAlt = "#62626b"

// otherColor は残りの合計（OTHER）に使う色を返す。
// 円では1位の直後に並ぶため、差し色と見分けられる灰色にする。
func (t Theme) otherColor() string {
	if similar(t.accent, colorMuted) {
		return colorOtherAlt
	}
	return colorMuted
}

// similar は2つの色が見分けにくいほど近いかを返す。
func similar(a, b string) bool {
	ca, cb := rgb(a), rgb(b)
	d := 0
	for i := range ca {
		d += (ca[i] - cb[i]) * (ca[i] - cb[i])
	}
	return d < 40*40 // 既定の配色で最も近い金色とオレンジ（約51）は区別できる
}

// allocate は割合の合計が total 個になるよう、端数の大きい順に切り上げて個数を割り当てる。
func allocate(shares []stats.Share, total int) []int {
	counts := make([]int, len(shares))
	rests := make([]float64, len(shares))
	left := total
	for i, s := range shares {
		exact := s.Ratio * float64(total)
		counts[i] = int(exact)
		rests[i] = exact - float64(counts[i])
		left -= counts[i]
	}
	for ; left > 0 && len(shares) > 0; left-- {
		best := 0
		for i, r := range rests {
			if r > rests[best] {
				best = i
			}
		}
		counts[best]++
		rests[best] = -1
	}
	return counts
}

// Languages は言語構成を、1目盛りを1%とする円形の計器と一覧で描く。
func Languages(s stats.Stats, t Theme) ([]byte, error) {
	c, err := newCanvas(width, t)
	if err != nil {
		return nil, err
	}
	const (
		ticks  = 100
		cx, cy = 112.0, 156.0
		inner  = 60.0
		outer  = 82.0
		listX  = 226.0
		right  = width - margin
	)
	c.heading("LANGUAGES", "言語構成", scope(s, "Average share per repository"))
	palette := t.languagePalette()
	langs := s.TopLanguages(len(palette))
	if len(langs) == 0 {
		c.noSignal()
		return c.render("Languages", "No language data.")
	}

	desc := "Average share per repository:"
	tick := 0
	for i, n := range allocate(langs, ticks) {
		l := langs[i]
		color := t.otherColor()
		if i < len(palette) {
			color = palette[i]
		}
		for range n {
			// 真上から時計回りに並べる
			sin, cos := math.Sincos((float64(tick) + 0.5) / ticks * 2 * math.Pi)
			c.line(cx+inner*sin, cy-inner*cos, cx+outer*sin, cy-outer*cos, stroke(color, 3))
			tick++
		}

		y := 87 + float64(i)*21.5
		c.rect(listX, y-9, 9, 9, fill(color))
		c.label(listX+18, y, 13, l.Name, colorInk, start, 140)
		c.strong(right, y, 14, fmt.Sprintf("%.1f%%", l.Ratio*100), colorInk, end, 0)
		if i > 0 {
			c.line(listX, y-15.5, right, y-15.5, stroke("#27272b", 1))
		}
		desc += fmt.Sprintf(" %s %.1f%%", l.Name, l.Ratio*100)
	}
	c.raw(`<circle cx="%s" cy="%s" r="52" %s/>`, num(cx), num(cy), stroke(colorBorder, 1))
	c.label(cx, cy-12, 12, langs[0].Name, t.accent, middle, 84)
	c.strong(cx, cy+15, 27, fmt.Sprintf("%.1f%%", langs[0].Ratio*100), colorInk, middle, 88)
	return c.render("Languages", describe(s, desc+"."))
}
