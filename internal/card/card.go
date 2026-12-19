// Package card は統計値をSVGカードとして描画する。
package card

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

// 全カード共通の寸法。
const (
	width     = 480
	wideWidth = 980 // 横長カードの幅。通常カード2枚分と隙間に相当する
	height    = 260
	margin    = 22.0
)

// 配色。
const (
	colorCard   = "#18181b"
	colorPanel  = "#222226"
	colorBorder = "#34343a"
	colorInk    = "#fafafa"
	colorMuted  = "#9f9fa9"
	colorRed    = "#f0492c"
	colorDigit  = "#ff6238"
	colorBlue   = "#7b8ae6"
)

// sharedDefs は全カードで使うスタイルと効果。アニメーションは停止しても内容が読める範囲に限る。
func sharedDefs(t Theme) string {
	return `<style>` +
		`.pulse{animation:pulse 2.4s ease-in-out infinite}` +
		`@keyframes pulse{50%{opacity:.5}}` +
		`@media(prefers-reduced-motion:reduce){.pulse{animation:none}}` +
		`</style><defs>` +
		`<pattern id="hatch" width="8" height="8" patternUnits="userSpaceOnUse"><path d="M-2 10L10 -2M-2 2L2 -2M6 10L10 6" stroke="` + colorRed + `" opacity=".55"/></pattern>` +
		`<linearGradient id="edge"><stop stop-color="` + colorRed + `"/><stop offset="1" stop-color="` + colorRed + `" stop-opacity="0"/></linearGradient>` +
		`<linearGradient id="area" x2="0" y2="1"><stop stop-color="` + t.accent + `" stop-opacity=".5"/><stop offset="1" stop-color="` + t.accent + `" stop-opacity=".08"/></linearGradient>` +
		`<filter id="glow" filterUnits="userSpaceOnUse" x="0" y="0" width="100%" height="100%"><feGaussianBlur stdDeviation="5" result="b"/><feMerge><feMergeNode in="b"/><feMergeNode in="SourceGraphic"/></feMerge></filter>` +
		`</defs>`
}

// Card はカード名、描画に必要なデータ、描画関数の組。
type Card struct {
	Name   string
	Needs  stats.Section
	Render func(stats.Stats, Theme) ([]byte, error)
}

// All は生成するカードの一覧を返す。
func All() []Card {
	return []Card{
		{"contributions", stats.SectionTotal, Contributions},
		{"languages", stats.SectionLanguages, Languages},
		{"activity", stats.SectionCalendar, Activity},
		{"monthly", stats.SectionMonths, Monthly},
		{"breakdown", stats.SectionKinds, Breakdown},
		{"streak", stats.SectionCalendarYear, Streak},
	}
}

// File は出力ファイル名を返す。
func (c Card) File() string {
	return c.Name + ".svg"
}

// Select はカンマ区切りの名前で指定したカードを返す。空文字列の場合はすべてのカードを返す。
// 同じ名前が複数ある場合は1つにまとめる。
func Select(names string) ([]Card, error) {
	all := All()
	if names == "" {
		return all, nil
	}
	var cards []Card
	for name := range strings.SplitSeq(names, ",") {
		name = strings.TrimSpace(name)
		i := slices.IndexFunc(all, func(c Card) bool { return c.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("unknown card %q (available: %s)", name, Names())
		}
		if !slices.ContainsFunc(cards, func(c Card) bool { return c.Name == name }) {
			cards = append(cards, all[i])
		}
	}
	return cards, nil
}

// Names は指定できるカード名をカンマ区切りで返す。
func Names() string {
	var names []string
	for _, c := range All() {
		names = append(names, c.Name)
	}
	return strings.Join(names, ",")
}

func stroke(color string, w float64) string {
	return fmt.Sprintf(`fill="none" stroke="%s" stroke-width="%s"`, color, num(w))
}

func fill(color string) string {
	return `fill="` + color + `"`
}

// outlined は塗りと1pxの枠線を持つ図形の属性を返す。
func outlined(fillColor, strokeColor string) string {
	return fmt.Sprintf(`fill="%s" stroke="%s"`, fillColor, strokeColor)
}

// quantity は件数と、それに合わせて単数形か複数形にした名詞を返す。英語の慣例に合わせ、0は複数形にする。
func quantity(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// scope は、公開分だけの集計であることを補足に付け加える。
func scope(s stats.Stats, note string) string {
	if s.PublicOnly {
		return note + " · public only"
	}
	return note
}

// describe は、公開分だけの集計であることを画像の説明文に付け加える。
func describe(s stats.Stats, desc string) string {
	if s.PublicOnly {
		return desc + " Public only."
	}
	return desc
}

// heading は英語の見出しと、その右に日本語、下に補足を描く。
func (c *canvas) heading(en, jp, note string) {
	x := c.strong(margin, 36, 17, en, colorInk, start, 0)
	c.jp(x+10, 36, 17, jp, colorMuted, start)
	c.label(margin, 54, 12, note, colorMuted, start, 0)
}

// Contributions は直近1年のコントリビューション数を7セグメント表示で描く。
func Contributions(s stats.Stats, t Theme) ([]byte, error) {
	c, err := newCanvas(width, t)
	if err != nil {
		return nil, err
	}
	c.rect(0, 0, width, 2, `fill="url(#edge)"`)
	if s.PublicOnly {
		// 内訳を示す必要がないため、数字を全幅に広げる
		c.heading("CONTRIBUTIONS", "年間貢献総数", scope(s, "Last year"))
		c.raw("%s", countStyle())
		c.sevenSegment(margin, 82, width-2*margin, 146, s.Total, 4)
		return c.render("Contributions", quantity(s.Total, "public contribution", "public contributions")+" in the last year.")
	}
	note := "Last year"
	desc := fmt.Sprintf("%s in the last year (%d public, %d private", quantity(s.Total, "contribution", "contributions"), s.Public(), s.Private)
	if s.Unclassified > 0 {
		note += fmt.Sprintf(" · %d unclassified", s.Unclassified)
		desc += fmt.Sprintf(", %d unclassified", s.Unclassified)
	}
	c.heading("CONTRIBUTIONS", "年間貢献総数", note)
	c.raw("%s", countStyle())
	c.sevenSegment(margin, 82, 296, 146, s.Total, 4)

	box := func(y float64, jp, en, color, border string, value int) {
		c.rect(334, y, 124, 68, outlined("none", border))
		c.jp(344, y+31, 23, jp, color, start)
		c.label(344, y+54, 11, en, color, start, 0)
		c.countUp(value, func(v int) {
			c.strong(449, y+54, 21, strconv.Itoa(v), colorInk, end, 50)
		})
	}
	box(82, "外部", "PUBLIC", colorMuted, colorBorder, s.Public())
	c.rect(408, 161, 49, 25, `fill="url(#hatch)"`)
	box(160, "内部", "PRIVATE", colorRed, colorRed, s.Private)
	return c.render("Contributions", desc+").")
}

// noSignal は表示するデータがないことを示す。
func (c *canvas) noSignal() {
	c.strong(float64(c.width)/2, 150, 24, "NO SIGNAL", colorRed, middle, 0)
}

// heatLevel は件数を、期間内の最大値に対する段階（0〜4）に変換する。
func heatLevel(count, peak int) int {
	if count <= 0 || peak <= 0 {
		return 0
	}
	return min(4, int(math.Ceil(math.Sqrt(float64(count)/float64(peak))*4)))
}

// Activity は直近の日別コントリビューション数を六角形の格子で描く。
func Activity(s stats.Stats, t Theme) ([]byte, error) {
	c, err := newCanvas(width, t)
	if err != nil {
		return nil, err
	}
	const (
		hexW   = (width - 2*margin) / (stats.ActivityWeeks + 0.5)
		radius = hexW / 1.7320508
		top    = 82.0
	)
	weeks := s.RecentWeeks(stats.ActivityWeeks)
	total, peak := 0, 0
	for _, w := range weeks {
		for _, d := range w {
			total += d.Count
			peak = max(peak, d.Count)
		}
	}
	c.heading("ACTIVITY", "活動観測", scope(s, fmt.Sprintf("Daily, last %d weeks", len(weeks))))

	for wi, w := range weeks {
		for di, d := range w {
			cx := margin + hexW/2 + float64(wi)*hexW
			if di%2 == 1 {
				cx += hexW / 2
			}
			cy := top + float64(di)*radius*1.5
			lv := heatLevel(d.Count, peak)
			edge := colorBorder
			if lv > 1 {
				edge = t.accent
			}
			attrs := outlined(t.heat[lv], edge)
			if lv == 4 {
				attrs += ` class="pulse"`
			}
			const r, hw = radius - 1.5, (radius - 1.5) * 0.8660254
			c.poly(attrs, cx, cy-r, cx+hw, cy-r/2, cx+hw, cy+r/2, cx, cy+r, cx-hw, cy+r/2, cx-hw, cy-r/2)
		}
	}

	stat := func(x float64, jp, en string, value int, color string) {
		c.jp(x, 242, 16, jp, colorMuted, start)
		c.label(x+32, 241, 11, en, colorMuted, start, 0)
		c.strong(x+128, 242, 19, strconv.Itoa(value), color, end, 46)
	}
	stat(margin, "直近", "TOTAL", total, colorInk)
	stat(176, "最大", "PEAK", peak, t.accent)
	stat(330, "連続", "STREAK", s.Streak(), colorInk)
	return c.render("Activity",
		describe(s, fmt.Sprintf("%s in the last %s, peak %d per day, current streak %s.",
			quantity(total, "contribution", "contributions"), quantity(len(weeks), "week", "weeks"), peak, quantity(s.Streak(), "day", "days"))))
}
