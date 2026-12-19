package card

import (
	"slices"
	"strings"
	"testing"
)

func TestCountValues(t *testing.T) {
	for _, value := range []int{0, 1, 292, 1294} {
		got := countValues(value)
		if len(got) != countFrames || got[0] != 0 {
			t.Errorf("countValues(%d) = %v, 0から始まる%d個の値ではない", value, got, countFrames)
		}
		if !slices.IsSorted(got) || got[len(got)-1] > value {
			t.Errorf("countValues(%d) = %v, 減少しているか確定値を超えている", value, got)
		}
	}
}

func TestContributionsCountsUpAllNumbers(t *testing.T) {
	svg, err := Contributions(sample(), DefaultTheme)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(svg), `class="final"`); got != 3 {
		t.Errorf("確定値が %d 個、want 3", got)
	}
	if got := strings.Count(string(svg), `class="step"`); got != 3*countFrames {
		t.Errorf("途中の値が %d 個、want %d", got, 3*countFrames)
	}
}
