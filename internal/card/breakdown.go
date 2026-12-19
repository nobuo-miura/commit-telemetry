package card

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

// kindColors は種類ごとに順に割り当てる色の候補。最初の種類には差し色を使う。
// 赤は種類の分からない非公開分に使うため除く。差し色に近い色は区別しにくいため除き、末尾の候補で補う。
var kindColors = []string{colorBlue, "#6fcf97", "#c58be0", "#5cc3d6", "#e08a4a", DefaultTheme.accent, "#ff7eb6"}

// kindPalette は種類別の件数に順に割り当てる n 色を返す。
func (t Theme) kindPalette(n int) []string {
	palette := []string{t.accent}
	for _, color := range kindColors {
		if len(palette) == n {
			break
		}
		if !similar(color, t.accent) {
			palette = append(palette, color)
		}
	}
	return palette
}

// 構成比の帯の、項目ごとの最小の幅と隙間。
const (
	segmentMin = 3.0 // 隙間を含む。件数が少なくても色が2px見える
	segmentGap = 1.0
)

// segmentWidths は、件数の構成比に応じて全体の幅 total を項目に割り当てる。
// 件数が1以上の項目には segmentMin を確保し、残りの幅を件数に比例して配る。合計は total に一致するため、帯は重ならない。
// 件数が0の項目の幅は0になる。
func segmentWidths(counts []int, total float64) []float64 {
	sum, shown := 0, 0
	for _, n := range counts {
		if n > 0 {
			sum += n
			shown++
		}
	}
	widths := make([]float64, len(counts))
	if sum == 0 {
		return widths
	}
	rest := max(0, total-segmentMin*float64(shown))
	for i, n := range counts {
		if n > 0 {
			widths[i] = segmentMin + rest*float64(n)/float64(sum)
		}
	}
	return widths
}

// share は内訳の1行分を表す。
type share struct {
	name  string
	one   string // 説明文での呼び方（1件）
	many  string // 説明文での呼び方（2件以上と0件）
	count int
	attrs string // 帯と目印の塗り
}

// Breakdown は直近1年のコントリビューション数を、種類別の帯と一覧で描く。
func Breakdown(s stats.Stats, t Theme) ([]byte, error) {
	c, err := newCanvas(width, t)
	if err != nil {
		return nil, err
	}
	const (
		barY   = 72.0
		barH   = 14.0
		listY  = 116.0
		rowH   = 21.0
		ratioX = 380.0
		right  = width - margin
	)
	c.heading("BREAKDOWN", "活動構成", scope(s, "Last year, by type"))

	k := s.Kinds
	palette := t.kindPalette(5)
	rows := []share{
		{"COMMITS", "commit", "commits", k.Commits, fill(palette[0])},
		{"PULL REQUESTS", "pull request", "pull requests", k.PullRequests, fill(palette[1])},
		{"ISSUES", "issue", "issues", k.Issues, fill(palette[2])},
		{"REVIEWS", "review", "reviews", k.Reviews, fill(palette[3])},
		{"NEW REPOSITORIES", "new repository", "new repositories", k.Repositories, fill(palette[4])},
	}
	// 公開分だけの集計は、公開リポジトリだと確定できた種類別の件数だけからなる
	if !s.PublicOnly {
		if s.Restricted > 0 {
			rows = append(rows, share{"PRIVATE", "private contribution of unknown type", "private contributions of unknown type", s.Restricted, `fill="url(#hatch)" stroke="` + colorRed + `"`})
		}
		if s.Unclassified > 0 {
			rows = append(rows, share{"OTHER", "unclassified contribution", "unclassified contributions", s.Unclassified, fill(t.otherColor())})
		}
	}
	total := 0
	for _, r := range rows {
		total += r.count
	}
	if total == 0 {
		c.noSignal()
		return c.render("Breakdown", describe(s, "No contributions in the last year."))
	}

	c.rect(margin, barY, right-margin, barH, fill(colorPanel))
	counts := make([]int, len(rows))
	for i, r := range rows {
		counts[i] = r.count
	}
	x := margin
	var desc strings.Builder
	desc.WriteString("Contributions by type in the last year:")
	for i, w := range segmentWidths(counts, right-margin) {
		r := rows[i]
		ratio := float64(r.count) / float64(total)
		if w > 0 {
			// 隣の帯と見分けられるよう、右端を1px空ける
			c.rect(x, barY, w-segmentGap, barH, r.attrs)
			x += w
		}

		y := listY + float64(i)*rowH
		c.rect(margin, y-9, 9, 9, r.attrs)
		c.label(margin+18, y, 12, r.name, colorInk, start, 200)
		c.label(ratioX, y, 12, fmt.Sprintf("%.1f%%", ratio*100), colorMuted, end, 0)
		c.strong(right, y, 14, strconv.Itoa(r.count), colorInk, end, 0)
		if i > 0 {
			c.line(margin, y-15, right, y-15, stroke("#27272b", 1))
		}
		sep := ","
		if i == 0 {
			sep = ""
		}
		fmt.Fprintf(&desc, "%s %s", sep, quantity(r.count, r.one, r.many))
	}
	return c.render("Breakdown", describe(s, desc.String()+"."))
}
