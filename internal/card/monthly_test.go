package card

import "testing"

func TestAxisStep(t *testing.T) {
	for _, tt := range []struct{ peak, want int }{{0, 1}, {4, 1}, {5, 2}, {21, 10}, {80, 20}, {201, 100}, {801, 500}} {
		if got := axisStep(tt.peak); got != tt.want {
			t.Errorf("axisStep(%d) = %d, want %d", tt.peak, got, tt.want)
		}
	}
}

func TestSmoothKeepsFlatLine(t *testing.T) {
	if got, want := smooth([]float64{0, 3}, []float64{5, 5}), "C1 5 2 5 3 5"; got != want {
		t.Errorf("smooth() = %q, want %q", got, want)
	}
}
