package card

import (
	"fmt"
	"math"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

// languageColors は上位の言語に順に割り当てる色。残りの合計には colorMuted を使う。
var languageColors = [7]string{colorGold, colorBlue, colorRed, "#6fcf97", "#c58be0", "#5cc3d6", "#e08a4a"}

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
func Languages(s stats.Stats) ([]byte, error) {
	c, err := newCanvas(width)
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
	langs := s.TopLanguages(len(languageColors))
	if len(langs) == 0 {
		c.noSignal()
		return c.render("Languages", "No language data.")
	}

	desc := "Average share per repository:"
	tick := 0
	for i, n := range allocate(langs, ticks) {
		l := langs[i]
		color := colorMuted
		if i < len(languageColors) {
			color = languageColors[i]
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
	c.label(cx, cy-12, 12, langs[0].Name, colorGold, middle, 84)
	c.strong(cx, cy+15, 27, fmt.Sprintf("%.1f%%", langs[0].Ratio*100), colorInk, middle, 88)
	return c.render("Languages", describe(s, desc+"."))
}
