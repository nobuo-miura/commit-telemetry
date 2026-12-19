package card

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

// run は連続して活動した日の範囲（両端を含む）を表す。
type run struct{ from, to int }

// activeRuns は、days のうち活動が続いている範囲を古い順に返す。
func activeRuns(days []stats.Day) []run {
	var runs []run
	for i, d := range days {
		switch {
		case d.Count == 0:
		case len(runs) > 0 && runs[len(runs)-1].to == i-1:
			runs[len(runs)-1].to = i
		default:
			runs = append(runs, run{i, i})
		}
	}
	return runs
}

// monthLabel は "2006-01-02" 形式の日付を "JAN 2006" の形にする。読めない場合は空文字列を返す。
func monthLabel(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s %d", strings.ToUpper(d.Month().String()[:3]), d.Year())
}

// Streak は現在の連続活動日数を7セグメント表示で描き、最長の連続日数と活動した日数、1年分の活動の帯を添える。
func Streak(s stats.Stats, t Theme) ([]byte, error) {
	c, err := newCanvas(width, t)
	if err != nil {
		return nil, err
	}
	const (
		stripY = 214.0
		stripH = 12.0
		right  = width - margin
	)
	c.rect(0, 0, width, 2, `fill="url(#edge)"`)
	days := s.LastYear()
	c.heading("STREAK", "連続活動", scope(s, streakNote(s)))
	if len(days) == 0 {
		c.noSignal()
		return c.render("Streak", describe(s, "No daily data."))
	}

	current, longest, active := s.Streak(), s.LongestStreak(), s.ActiveDays()
	c.raw("%s", countStyle())
	c.sevenSegment(margin, 76, 296, 120, current, 3)

	box := func(y float64, jp, en string, value int, color string) {
		c.rect(334, y, 124, 56, outlined("none", colorBorder))
		c.jp(344, y+25, 19, jp, color, start)
		c.label(344, y+45, 11, en, color, start, 0)
		c.countUp(value, func(v int) {
			c.strong(449, y+45, 21, strconv.Itoa(v), colorInk, end, 50)
		})
	}
	box(76, "最大", "LONGEST", longest, t.accent)
	box(140, "活動", "ACTIVE", active, colorMuted)

	// 1年分の日を横一列に並べ、活動の続いた範囲を帯で示す。最長の範囲は差し色、現在の範囲は数字と同じ色にする
	dayW := (right - margin) / float64(len(days))
	c.rect(margin, stripY, right-margin, stripH, fill(colorPanel))
	runs := activeRuns(days)
	last := len(days) - 1
	if days[last].Count == 0 {
		// 当日がまだ0件の場合は、前日までの連続を現在の範囲とする
		last--
	}
	// 帯の先頭で切れた連続もあるため、最長の範囲は帯の中の長さで選ぶ
	widest := 0
	for _, r := range runs {
		widest = max(widest, r.to-r.from+1)
	}
	for _, r := range runs {
		attrs := fill(colorMuted) + ` opacity=".45"`
		switch {
		case r.to == last:
			attrs = fill(colorDigit)
		case r.to-r.from+1 == widest:
			attrs = fill(t.accent)
		}
		c.rect(margin+float64(r.from)*dayW, stripY, float64(r.to-r.from+1)*dayW, stripH, attrs)
	}
	c.label(margin, stripY+30, 11, monthLabel(days[0].Date), colorMuted, start, 0)
	c.label(right, stripY+30, 11, "NOW", colorInk, end, 0)

	return c.render("Streak", describe(s, streakDescription(s)))
}

// streakNote は連続活動カードの見出しの補足を返す。
// 現在の連続がデータの先頭の日まで続いている場合、データより前の日は取得しないため、先頭の日に始まった連続と区別できない。
// そのため、より長い可能性があることだけを示す。
// 先頭まで続いていなくても直近365日より前から続いている場合は、最長の日数が365日の範囲を超えることを示す。
func streakNote(s stats.Stats) string {
	note := "Last 365 days"
	switch {
	case s.StreakReachesStart():
		note += " · streak may be longer"
	case s.StreakBeganBeforeYear():
		note += " · streak began earlier"
	}
	return note
}

// streakDescription は連続活動カードの説明文を返す。
func streakDescription(s stats.Stats) string {
	current, longest := s.Streak(), s.LongestStreak()
	desc := fmt.Sprintf("Current streak %s, longest streak %s, %s in the last 365 days.",
		quantity(current, "day", "days"), quantity(longest, "day", "days"), quantity(s.ActiveDays(), "active day", "active days"))
	if s.StreakBeganBeforeYear() {
		desc += " The current streak began before the last 365 days, and the longest streak counts all of its days."
	}
	if s.StreakReachesStart() {
		desc += fmt.Sprintf(" The current streak continues to %s, the first day of the data, and may be longer.", s.Days()[0].Date)
	}
	return desc
}
