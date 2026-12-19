package card

import (
	_ "embed"
	"errors"
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/ShipporiMinchoB1-ExtraBold-subset.ttf
var minchoTTF []byte

//go:embed fonts/Geist-Medium-subset.ttf
var mediumTTF []byte

//go:embed fonts/Geist-SemiBold-subset.ttf
var semiboldTTF []byte

// typeface は文字をSVGパスへ変換するためのフォント。
type typeface struct {
	font *sfnt.Font
	ppem fixed.Int26_6
	unit float64
}

func parseFace(b []byte) (*typeface, error) {
	f, err := sfnt.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("parse font: %w", err)
	}
	upem := int(f.UnitsPerEm())
	return &typeface{font: f, ppem: fixed.I(upem), unit: float64(upem)}, nil
}

type anchor int

const (
	start anchor = iota
	middle
	end
)

// textStyle は文字の描画方法を表す。
type textStyle struct {
	face   *typeface
	size   float64
	fill   string
	scaleX float64 // 横方向の倍率。0は等倍
	anchor anchor
	max    float64 // 最大幅。超える場合は横方向に縮める。0は制限なし
}

// canvas はSVG要素を書き込むバッファ。最初に発生したエラーを保持し、render で返す。
type canvas struct {
	width                    int
	theme                    Theme
	mincho, medium, semibold *typeface
	b                        strings.Builder
	buf                      sfnt.Buffer
	err                      error
}

func newCanvas(width int, theme Theme) (*canvas, error) {
	mincho, err1 := parseFace(minchoTTF)
	medium, err2 := parseFace(mediumTTF)
	semibold, err3 := parseFace(semiboldTTF)
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, err
	}
	return &canvas{width: width, theme: theme, mincho: mincho, medium: medium, semibold: semibold}, nil
}

// num は座標を小数第1位までの短い表記にする。
func num(v float64) string {
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
}

func (c *canvas) raw(format string, args ...any) {
	fmt.Fprintf(&c.b, format, args...)
}

func (c *canvas) rect(x, y, w, h float64, attrs string) {
	c.raw(`<rect x="%s" y="%s" width="%s" height="%s" %s/>`, num(x), num(y), num(w), num(h), attrs)
}

// poly は x, y を交互に並べた座標から多角形を描く。
func (c *canvas) poly(attrs string, pts ...float64) {
	var p strings.Builder
	for i := 0; i+1 < len(pts); i += 2 {
		if i > 0 {
			p.WriteByte(' ')
		}
		p.WriteString(num(pts[i]) + "," + num(pts[i+1]))
	}
	c.raw(`<polygon points="%s" %s/>`, p.String(), attrs)
}

func (c *canvas) line(x1, y1, x2, y2 float64, attrs string) {
	c.raw(`<path d="M%s %sL%s %s" %s/>`, num(x1), num(y1), num(x2), num(y2), attrs)
}

// text は文字列をパスに変換して描き、右端の位置を返す。y はベースラインの位置。
func (c *canvas) text(x, y float64, s string, st textStyle) float64 {
	f := st.face
	glyphs := make([]sfnt.GlyphIndex, 0, len(s))
	advances := make([]float64, 0, len(s))
	width := 0.0
	for _, r := range s {
		g, err := f.font.GlyphIndex(&c.buf, r)
		if err == nil && g == 0 {
			err = fmt.Errorf("font has no glyph for %q", r)
		}
		if err != nil {
			c.err = errors.Join(c.err, err)
			return x
		}
		adv, err := f.font.GlyphAdvance(&c.buf, g, f.ppem, font.HintingNone)
		if err != nil {
			c.err = errors.Join(c.err, err)
			return x
		}
		a := float64(adv) / 64
		glyphs = append(glyphs, g)
		advances = append(advances, a)
		width += a
	}

	sy := st.size / f.unit
	sx := sy
	if st.scaleX > 0 {
		sx *= st.scaleX
	}
	if st.max > 0 && width*sx > st.max {
		sx = st.max / width
	}
	switch st.anchor {
	case middle:
		x -= width * sx / 2
	case end:
		x -= width * sx
	}

	var d strings.Builder
	for i, g := range glyphs {
		segs, err := f.font.LoadGlyph(&c.buf, g, f.ppem, nil)
		if err != nil {
			c.err = errors.Join(c.err, err)
			return x
		}
		pt := func(p fixed.Point26_6) string {
			return num(x+float64(p.X)/64*sx) + " " + num(y+float64(p.Y)/64*sy)
		}
		for _, seg := range segs {
			switch seg.Op {
			case sfnt.SegmentOpMoveTo:
				d.WriteString("M" + pt(seg.Args[0]))
			case sfnt.SegmentOpLineTo:
				d.WriteString("L" + pt(seg.Args[0]))
			case sfnt.SegmentOpQuadTo:
				d.WriteString("Q" + pt(seg.Args[0]) + " " + pt(seg.Args[1]))
			case sfnt.SegmentOpCubeTo:
				d.WriteString("C" + pt(seg.Args[0]) + " " + pt(seg.Args[1]) + " " + pt(seg.Args[2]))
			}
		}
		x += advances[i] * sx
	}
	if d.Len() > 0 {
		c.raw(`<path d="%s" fill="%s"/>`, d.String(), st.fill)
	}
	return x
}

// jp は極太明朝をやや縦長に描く。
func (c *canvas) jp(x, y, size float64, s, fill string, a anchor) {
	c.text(x, y, s, textStyle{face: c.mincho, size: size, fill: fill, scaleX: 0.88, anchor: a})
}

// strong は見出しと数値を太字で描き、右端の位置を返す。maxWidth が0より大きい場合は、その幅に収まるように縮める。
func (c *canvas) strong(x, y, size float64, s, fill string, a anchor, maxWidth float64) float64 {
	return c.text(x, y, s, textStyle{face: c.semibold, size: size, fill: fill, anchor: a, max: maxWidth})
}

// label は補足の文字を中字で描く。maxWidth の扱いは strong と同じ。
func (c *canvas) label(x, y, size float64, s, fill string, a anchor, maxWidth float64) {
	c.text(x, y, s, textStyle{face: c.medium, size: size, fill: fill, anchor: a, max: maxWidth})
}

// render は書き込んだ内容を、共通のスタイルと枠を付けたSVG文書にする。
func (c *canvas) render(title, desc string) ([]byte, error) {
	if c.err != nil {
		return nil, c.err
	}
	var out strings.Builder
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-labelledby="t d">`, c.width, height, c.width, height)
	fmt.Fprintf(&out, `<title id="t">%s</title><desc id="d">%s</desc>`, html.EscapeString(title), html.EscapeString(desc))
	out.WriteString(sharedDefs(c.theme))
	fmt.Fprintf(&out, `<rect x="0.5" y="0.5" width="%d" height="%d" %s/>`, c.width-1, height-1, outlined(colorCard, colorBorder))
	out.WriteString(c.b.String())
	out.WriteString("</svg>\n")
	return []byte(out.String()), nil
}
