// Package stats はカードに表示する統計値の型と集計処理を提供する。
package stats

import (
	"cmp"
	"slices"
	"time"
)

// Day は1日分のコントリビューション数を表す。
type Day struct {
	Date  string // YYYY-MM-DD
	Count int
}

// Month は1か月分のコントリビューション数（非公開分を含む）を表す。
type Month struct {
	Month time.Month
	Count int
}

// Language は言語ごとの重みを表す。重みは、各リポジトリでの構成比（0〜1）を合計したもの。
type Language struct {
	Name   string
	Weight float64
}

// Share は言語構成に占める割合（0〜1）を表す。
type Share struct {
	Name  string
	Ratio float64
}

// Section は取得するデータのまとまりを表す。複数を | で組み合わせられる。
type Section uint

// データのまとまり。
const (
	SectionTotal     Section = 1 << iota // 直近1年の合計と非公開分
	SectionCalendar                      // 日別件数
	SectionLanguages                     // 言語
	SectionMonths                        // 月別件数
	SectionKinds                         // 直近1年の種類別件数。公開分だけの場合を除き、非公開分の切り分けはしない
	// SectionCalendarYear は直近1年すべての日の日別件数。
	// 公開分だけの場合、SectionCalendar は表示する週と連続活動日数に必要な日だけを数え直すが、こちらはすべての日を数え直す。
	SectionCalendarYear
)

// Kinds は種類別のコントリビューション数を表す。
type Kinds struct {
	Commits      int
	PullRequests int
	Issues       int
	Reviews      int
	Repositories int // 作成したリポジトリ
}

// Sum は種類別の件数の合計を返す。
func (k Kinds) Sum() int {
	return k.Commits + k.PullRequests + k.Issues + k.Reviews + k.Repositories
}

// Add は種類ごとに o を加えた件数を返す。
func (k Kinds) Add(o Kinds) Kinds {
	return Kinds{
		Commits:      k.Commits + o.Commits,
		PullRequests: k.PullRequests + o.PullRequests,
		Issues:       k.Issues + o.Issues,
		Reviews:      k.Reviews + o.Reviews,
		Repositories: k.Repositories + o.Repositories,
	}
}

// Sub は種類ごとに o を差し引いた件数を返す。
func (k Kinds) Sub(o Kinds) Kinds {
	return Kinds{
		Commits:      k.Commits - o.Commits,
		PullRequests: k.PullRequests - o.PullRequests,
		Issues:       k.Issues - o.Issues,
		Reviews:      k.Reviews - o.Reviews,
		Repositories: k.Repositories - o.Repositories,
	}
}

// ActivityWeeks は日別の活動を表示する週数。
const ActivityWeeks = 18

// Stats は1ユーザー分の統計値を表す。
type Stats struct {
	PublicOnly bool // 公開リポジトリの分だけを集計した値か
	Total      int  // 直近1年の合計（公開設定されている非公開分を含む）
	// Private は Total のうち非公開リポジトリの分。公開分だけの場合と SectionTotal を取得しない場合は0。
	Private int
	// Kinds は Total のうち、種類の分かっている分の内訳。トークンで読める非公開リポジトリの分を含む。
	Kinds Kinds
	// Restricted は Private のうち、トークンで読めず種類が分からない分。
	Restricted int
	// Unclassified は Total のうち、APIから公開・非公開を確定できない分（Discussion など）。
	Unclassified int
	// Weeks は日曜始まりの週ごとの日別データで、古い順に並ぶ。最後の週は途中で終わることがある。
	Weeks [][]Day
	// Months は当月を含む直近12か月の月別データで、古い順に並ぶ。
	Months    []Month
	Languages []Language
}

// Public は公開リポジトリだと確定できたコントリビューション数を返す。
// 非公開分を切り分けた値（SectionTotal を取得した値か、公開分だけの値）でだけ使える。
// SectionKinds だけを取得した場合は Private を集計しないため、非公開分も含めた値になる。
func (s Stats) Public() int {
	return max(0, s.Total-s.Private-s.Unclassified)
}

// Days は全期間の日別データを古い順に返す。
func (s Stats) Days() []Day {
	return slices.Concat(s.Weeks...)
}

// RecentWeeks は直近 n 週分のデータを古い順に返す。
func (s Stats) RecentWeeks(n int) [][]Day {
	return s.Weeks[max(0, len(s.Weeks)-n):]
}

// Streak は現在の連続活動日数を返す。当日分がまだ0件の場合は前日から数える。
func (s Stats) Streak() int {
	days := s.Days()
	if n := len(days); n > 0 && days[n-1].Count == 0 {
		days = days[:n-1]
	}
	streak := 0
	for _, d := range slices.Backward(days) {
		if d.Count == 0 {
			break
		}
		streak++
	}
	return streak
}

// StreakReachesStart は、連続活動日数がデータの先頭の日まで続いているかを返す。
// true の場合、実際の日数はデータの範囲より長い可能性がある。
func (s Stats) StreakReachesStart() bool {
	days := s.Days()
	return len(days) > 0 && days[0].Count > 0 && s.Streak() >= len(days)-1
}

// YearDays は、連続活動の記録で集計する日数。
const YearDays = 365

// LastYear は、当日を含む直近 YearDays 日分のデータを古い順に返す。
// カレンダーは週単位で返るため、それより前の日が含まれていても除く。
func (s Stats) LastYear() []Day {
	days := s.Days()
	return days[max(0, len(days)-YearDays):]
}

// LongestStreak は、直近 YearDays 日で最も長い連続活動日数を返す。
// 現在の連続がそれより前から続いている場合は、データの範囲で数えた現在の連続日数を返す。
func (s Stats) LongestStreak() int {
	longest, run := s.Streak(), 0
	for _, d := range s.LastYear() {
		if d.Count == 0 {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}

// StreakBeganBeforeYear は、現在の連続が直近 YearDays 日より前から続いているかを返す。
// この場合 LongestStreak は直近 YearDays 日に収まらない日を含み、ActiveDays を上回ることがある。
func (s Stats) StreakBeganBeforeYear() bool {
	days := s.LastYear()
	if n := len(days); n > 0 && days[n-1].Count == 0 {
		days = days[:n-1]
	}
	inYear := 0
	for _, d := range slices.Backward(days) {
		if d.Count == 0 {
			break
		}
		inYear++
	}
	return s.Streak() > inYear
}

// ActiveDays は、直近 YearDays 日のうち、1件以上のコントリビューションがあった日数を返す。
func (s Stats) ActiveDays() int {
	n := 0
	for _, d := range s.LastYear() {
		if d.Count > 0 {
			n++
		}
	}
	return n
}

// TopLanguages は重みの大きい順に最大 n 言語を返す。残りがある場合は末尾に OTHER としてまとめる。
func (s Stats) TopLanguages(n int) []Share {
	langs := slices.Clone(s.Languages)
	slices.SortFunc(langs, func(a, b Language) int {
		return cmp.Or(cmp.Compare(b.Weight, a.Weight), cmp.Compare(a.Name, b.Name))
	})
	total := 0.0
	for _, l := range langs {
		total += l.Weight
	}
	if total == 0 {
		return nil
	}
	shares := make([]Share, 0, n+1)
	rest := 0.0
	for i, l := range langs {
		if i < n {
			shares = append(shares, Share{Name: l.Name, Ratio: l.Weight / total})
		} else {
			rest += l.Weight
		}
	}
	if rest > 0 {
		shares = append(shares, Share{Name: "OTHER", Ratio: rest / total})
	}
	return shares
}
