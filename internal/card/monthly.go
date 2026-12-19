package card

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

// axisStep は最大値 peak を4目盛り以内に収める、切りのよい目盛り幅を返す。
func axisStep(peak int) int {
	for base := 1; ; base *= 10 {
		for _, m := range []int{1, 2, 5} {
			if base*m*4 >= peak {
				return base * m
			}
		}
	}
}

// smooth は等間隔の点を、点の間で値が行き過ぎない曲線で結ぶSVGパスを返す。先頭の点への移動は含まない。
func smooth(x, y []float64) string {
	n := len(x)
	tangent := make([]float64, n)
	for i := 1; i < n-1; i++ {
		a, b := y[i]-y[i-1], y[i+1]-y[i]
		if a*b > 0 {
			tangent[i] = 2 * a * b / (a + b)
		}
	}
	var d strings.Builder
	for i := 1; i < n; i++ {
		dx := (x[i] - x[i-1]) / 3
		fmt.Fprintf(&d, "C%s %s %s %s %s %s",
			num(x[i-1]+dx), num(y[i-1]+tangent[i-1]/3), num(x[i]-dx), num(y[i]-tangent[i]/3), num(x[i]), num(y[i]))
	}
	return d.String()
}

// Monthly は月別のコントリビューション数を面グラフで描く。
func Monthly(s stats.Stats, t Theme) ([]byte, error) {
	c, err := newCanvas(wideWidth, t)
	if err != nil {
		return nil, err
	}
	const (
		left   = 68.0
		right  = wideWidth - 40.0
		top    = 88.0
		bottom = 216.0
	)
	c.heading("MONTHLY CONTRIBUTIONS", "月別貢献数", scope(s, "Last 12 months"))
	if len(s.Months) < 2 {
		c.noSignal()
		return c.render("Monthly contributions", "No monthly data.")
	}

	peak := 0
	for _, m := range s.Months {
		peak = max(peak, m.Count)
	}
	step := axisStep(peak)
	ticks := max(1, int(math.Ceil(float64(peak)/float64(step))))
	toY := func(v int) float64 {
		return bottom - float64(v)/float64(ticks*step)*(bottom-top)
	}
	for i := range ticks + 1 {
		y := toY(i * step)
		c.line(left, y, right, y, stroke(colorBorder, 1))
		c.label(left-14, y+4, 12, strconv.Itoa(i*step), colorMuted, end, left-margin-14)
	}

	n := len(s.Months)
	x, y := make([]float64, n), make([]float64, n)
	for i, m := range s.Months {
		x[i] = left + float64(i)*(right-left)/float64(n-1)
		y[i] = toY(m.Count)
	}
	curve := smooth(x, y)
	c.raw(`<path d="M%s %sV%s%sV%sZ" fill="url(#area)"/>`, num(x[0]), num(bottom), num(y[0]), curve, num(bottom))
	c.raw(`<path d="M%s %s%s" %s filter="url(#glow)"/>`, num(x[0]), num(y[0]), curve, stroke(t.accent, 2))

	var desc strings.Builder
	desc.WriteString("Contributions per month:")
	for i, m := range s.Months {
		label, color, dot := strings.ToUpper(m.Month.String()[:3]), colorMuted, t.accent
		if i == n-1 {
			// 当月は途中の値なので、ほかの月と区別する
			label, color, dot = "NOW", colorInk, colorInk
		}
		c.raw(`<circle cx="%s" cy="%s" r="3" fill="%s"/>`, num(x[i]), num(y[i]), dot)
		c.strong(x[i], y[i]-11, 14, strconv.Itoa(m.Count), colorInk, middle, 0)
		c.label(x[i], 239, 12, label, color, middle, 0)
		fmt.Fprintf(&desc, " %s %d", m.Month.String()[:3], m.Count)
	}
	return c.render("Monthly contributions", describe(s, desc.String()+"."))
}
