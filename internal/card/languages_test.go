package card

import (
	"slices"
	"testing"

	"github.com/nobuo-miura/commit-telemetry/internal/stats"
)

func TestAllocate(t *testing.T) {
	tests := []struct {
		name   string
		ratios []float64
		want   []int
	}{
		{"1言語", []float64{1}, []int{100}},
		{"端数の大きい順に切り上げる", []float64{0.504, 0.258, 0.238}, []int{50, 26, 24}},
		{"同じ端数は先の言語を優先する", []float64{1.0 / 3, 1.0 / 3, 1.0 / 3}, []int{34, 33, 33}},
		{"データなし", nil, []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shares := make([]stats.Share, len(tt.ratios))
			for i, r := range tt.ratios {
				shares[i].Ratio = r
			}
			if got := allocate(shares, 100); !slices.Equal(got, tt.want) {
				t.Errorf("allocate() = %v, want %v", got, tt.want)
			}
		})
	}
}
