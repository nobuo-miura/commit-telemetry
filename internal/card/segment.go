package card

import (
	"fmt"
	"strconv"
	"strings"
)

// segments は数字ごとに点灯する7セグメント。下位ビットから順に a（上）〜g（中央）を表す。
var segments = [10]uint8{0x3f, 0x06, 0x5b, 0x4f, 0x66, 0x6d, 0x7d, 0x07, 0x7f, 0x6f}

// segmentDigit は7セグメントの1桁の位置と寸法を表す。
type segmentDigit struct {
	x, y, w, h, thickness float64
}

// path は mask で指定したセグメントのSVGパスを返す。
func (d segmentDigit) path(mask uint8) string {
	t, w, h := d.thickness, d.w, d.h
	g, m := t*0.1, h/2
	horizontal := func(y float64) []float64 {
		return []float64{t/2 + g, y, t + g, y - t/2, w - t - g, y - t/2, w - t/2 - g, y, w - t - g, y + t/2, t + g, y + t/2}
	}
	vertical := func(x, y0, y1 float64) []float64 {
		return []float64{x, y0 + g, x + t/2, y0 + t/2 + g, x + t/2, y1 - t/2 - g, x, y1 - g, x - t/2, y1 - t/2 - g, x - t/2, y0 + t/2 + g}
	}
	shapes := [7][]float64{
		horizontal(t / 2),
		vertical(w-t/2, t/2, m),
		vertical(w-t/2, m, h-t/2),
		horizontal(h - t/2),
		vertical(t/2, m, h-t/2),
		vertical(t/2, t/2, m),
		horizontal(m),
	}
	var out strings.Builder
	for bit, p := range shapes {
		if mask&(1<<bit) == 0 {
			continue
		}
		for i := 0; i < len(p); i += 2 {
			cmd := "L"
			if i == 0 {
				cmd = "M"
			}
			out.WriteString(cmd + num(d.x+p[i]+(h-p[i+1])*segmentSlant) + " " + num(d.y+p[i+1]))
		}
		out.WriteString("Z")
	}
	return out.String()
}

// segmentSlant は数字の傾き。
const segmentSlant = 0.09

// sevenSegment は数値を7セグメント表示で、(x, y) を左上とする w×h の範囲に、0から数え上げて描く。
// 桁数が minDigits に満たない場合は、消灯した桁で左側を埋める。
func (c *canvas) sevenSegment(x, y, w, h float64, value, minDigits int) {
	digits := max(minDigits, len(strconv.Itoa(value)))
	pitch := (w - h*segmentSlant) / float64(digits)
	dw := pitch * 0.84
	cells := make([]segmentDigit, digits)
	var off strings.Builder
	for i := range cells {
		cells[i] = segmentDigit{x: x + float64(i)*pitch, y: y, w: dw, h: h, thickness: min(h*0.12, dw*0.22)}
		off.WriteString(cells[i].path(0x7f))
	}
	c.raw(`<path d="%s" fill="%s"/>`, off.String(), colorPanel)
	c.raw(`<g fill="%s" filter="url(#glow)">`, colorDigit)
	c.countUp(value, func(v int) {
		var on strings.Builder
		for i, r := range fmt.Sprintf("%*d", digits, v) {
			if r >= '0' && r <= '9' {
				on.WriteString(cells[i].path(segments[r-'0']))
			}
		}
		c.raw(`<path d="%s"/>`, on.String())
	})
	c.raw(`</g>`)
}
