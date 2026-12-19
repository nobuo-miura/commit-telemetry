// sample は、README に載せる見本のカードを架空のデータで docs に出力する。
// 何度実行しても同じ結果になる。リポジトリのルートで実行する。
package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"

	"github.com/nobuo-miura/commit-telemetry/internal/card"
	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

func main() {
	s := sample()
	for _, c := range card.All() {
		svg, err := c.Render(s, card.DefaultTheme)
		if err == nil {
			err = os.WriteFile(filepath.Join("docs", c.File()), svg, 0o600)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	}
}

// sample は架空の統計値を返す。合計と月別の値は、日別の件数から求めて矛盾がないようにする。
func sample() stats.Stats {
	const days = 52*7 + 4
	first := time.Date(2025, time.June, 15, 0, 0, 0, 0, time.UTC) // 日曜日
	today := first.AddDate(0, 0, days-1)
	random := rand.New(rand.NewPCG(1, 2))

	var s stats.Stats
	for i := range 12 {
		s.Months = append(s.Months, stats.Month{Month: time.Month((int(today.Month())+i)%12 + 1)})
	}
	for i := range days {
		day := first.AddDate(0, 0, i)
		// 数か月ごとの波に、平日と週末の差とばらつきを加える
		level := 4.5 + 3*math.Sin(float64(i)/29) + 1.5*math.Sin(float64(i)/11)
		if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
			level *= 0.35
		}
		count := int(math.Round(level * random.Float64() * 2))
		if i >= days-12 {
			count = max(count, 1)
		}

		if i%7 == 0 {
			s.Weeks = append(s.Weeks, nil)
		}
		week := &s.Weeks[len(s.Weeks)-1]
		*week = append(*week, stats.Day{Date: day.Format(time.DateOnly), Count: count})
		s.Total += count
		if age := (today.Year()-day.Year())*12 + int(today.Month()-day.Month()); age < 12 {
			s.Months[11-age].Count += count
		}
	}
	// 非公開分は、標準の GITHUB_TOKEN では種類が分からない
	s.Private = s.Total * 3 / 10
	s.Restricted = s.Private
	public := s.Total - s.Private
	s.Kinds = stats.Kinds{PullRequests: public * 14 / 100, Issues: public * 6 / 100, Reviews: public * 7 / 100, Repositories: 9}
	s.Kinds.Commits = public - s.Kinds.Sum()
	s.Languages = []stats.Language{
		{Name: "TypeScript", Weight: 31.4},
		{Name: "Go", Weight: 22.8},
		{Name: "Rust", Weight: 14.2},
		{Name: "Python", Weight: 11.5},
		{Name: "Swift", Weight: 7.3},
		{Name: "CSS", Weight: 5.1},
		{Name: "Shell", Weight: 3.2},
		{Name: "Lua", Weight: 2.6},
		{Name: "HTML", Weight: 1.9},
	}
	return s
}
