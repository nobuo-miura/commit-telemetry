package stats

import (
	"math"
	"testing"
)

func week(counts ...int) []Day {
	days := make([]Day, len(counts))
	for i, c := range counts {
		days[i].Count = c
	}
	return days
}

func TestStreak(t *testing.T) {
	tests := []struct {
		name  string
		weeks [][]Day
		want  int
	}{
		{"データなし", nil, 0},
		{"週をまたぐ", [][]Day{week(0, 1, 2), week(3, 4)}, 4},
		{"当日が0件なら前日から数える", [][]Day{week(1, 0, 1, 1, 0)}, 2},
		{"2日以上の空白で途切れる", [][]Day{week(1, 1, 0, 0)}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Stats{Weeks: tt.weeks}).Streak(); got != tt.want {
				t.Errorf("Streak() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestStreakReachesStart(t *testing.T) {
	tests := []struct {
		name  string
		weeks [][]Day
		want  bool
	}{
		{"データなし", nil, false},
		{"毎日活動", [][]Day{week(1, 1, 1)}, true},
		{"当日だけ0件", [][]Day{week(1, 1, 0)}, true},
		{"先頭の日が0件", [][]Day{week(0, 1, 1)}, false},
		{"途中で途切れる", [][]Day{week(1, 0, 1, 1)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Stats{Weeks: tt.weeks}).StreakReachesStart(); got != tt.want {
				t.Errorf("StreakReachesStart() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestTopLanguages(t *testing.T) {
	s := Stats{Languages: []Language{{"CSS", 10}, {"Go", 60}, {"Rust", 20}, {"C", 10}}}
	got := s.TopLanguages(2)
	want := []Share{{"Go", 0.6}, {"Rust", 0.2}, {"OTHER", 0.2}}
	if len(got) != len(want) {
		t.Fatalf("TopLanguages() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i].Name != want[i].Name || math.Abs(got[i].Ratio-want[i].Ratio) > 1e-9 {
			t.Errorf("TopLanguages()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
	if got := (Stats{}).TopLanguages(5); got != nil {
		t.Errorf("言語データなしで %v が返った", got)
	}
}

func TestPublic(t *testing.T) {
	if got := (Stats{Total: 10, Private: 4, Unclassified: 1}).Public(); got != 5 {
		t.Errorf("Public() = %d, want 5", got)
	}
}

func TestLongestStreak(t *testing.T) {
	tests := []struct {
		name  string
		weeks [][]Day
		want  int
	}{
		{"データなし", nil, 0},
		{"週をまたぐ", [][]Day{week(0, 1, 1), week(1, 0, 1)}, 3},
		{"途中の連続が最長", [][]Day{week(1, 1, 1, 0, 1, 1)}, 3},
		{"活動なし", [][]Day{week(0, 0)}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Stats{Weeks: tt.weeks}).LongestStreak(); got != tt.want {
				t.Errorf("LongestStreak() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLastYear(t *testing.T) {
	// 53週分（371日）のうち、直近365日より前の6日間だけ活動している
	weeks := make([][]Day, 53)
	for i := range weeks {
		weeks[i] = week(0, 0, 0, 0, 0, 0, 0)
	}
	for d := range 6 {
		weeks[0][d].Count = 1
	}
	s := Stats{Weeks: weeks}
	if got := len(s.LastYear()); got != YearDays {
		t.Errorf("len(LastYear()) = %d, want %d", got, YearDays)
	}
	if s.ActiveDays() != 0 || s.LongestStreak() != 0 {
		t.Errorf("ActiveDays, LongestStreak = %d, %d, want 0, 0", s.ActiveDays(), s.LongestStreak())
	}
	// 現在の連続が直近365日より前から続いている場合は、その日数を最長とする
	for _, w := range weeks {
		for d := range w {
			w[d].Count = 1
		}
	}
	if s.ActiveDays() != YearDays || s.LongestStreak() != 371 {
		t.Errorf("ActiveDays, LongestStreak = %d, %d, want %d, 371", s.ActiveDays(), s.LongestStreak(), YearDays)
	}
}

func TestActiveDays(t *testing.T) {
	if got := (Stats{Weeks: [][]Day{week(0, 2, 0), week(1, 5)}}).ActiveDays(); got != 3 {
		t.Errorf("ActiveDays() = %d, want 3", got)
	}
}

func TestKinds(t *testing.T) {
	a := Kinds{Commits: 5, PullRequests: 4, Issues: 3, Reviews: 2, Repositories: 1}
	b := Kinds{Commits: 1, PullRequests: 1, Issues: 1, Reviews: 1, Repositories: 1}
	if got := a.Sum(); got != 15 {
		t.Errorf("Sum() = %d, want 15", got)
	}
	if got, want := a.Sub(b), (Kinds{4, 3, 2, 1, 0}); got != want {
		t.Errorf("Sub() = %+v, want %+v", got, want)
	}
	if got := a.Sub(b).Add(b); got != a {
		t.Errorf("Add() = %+v, want %+v", got, a)
	}
}

func TestStreakBeganBeforeYear(t *testing.T) {
	// 53週分（371日）のうち、当日は0件で、前日までの365日連続で活動している
	days := make([]Day, 371)
	for i := 5; i < 370; i++ {
		days[i].Count = 1
	}
	s := Stats{Weeks: [][]Day{days}}
	if !s.StreakBeganBeforeYear() {
		t.Error("直近365日より前から続く連続を検出しない")
	}
	if s.Streak() != 365 || s.LongestStreak() != 365 || s.ActiveDays() != 364 {
		t.Errorf("Streak, LongestStreak, ActiveDays = %d, %d, %d, want 365, 365, 364", s.Streak(), s.LongestStreak(), s.ActiveDays())
	}
	// 当日も活動していれば、直近365日にちょうど収まる
	days[5].Count, days[370].Count = 0, 1
	if s.StreakBeganBeforeYear() {
		t.Error("直近365日に収まる連続を、それより前からと判定した")
	}
	if got := (Stats{}).StreakBeganBeforeYear(); got {
		t.Error("データなしで true になった")
	}
}
