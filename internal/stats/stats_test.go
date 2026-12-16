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
