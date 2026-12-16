package production

import "testing"

func TestNarrationCapRatioUsesAllFivePacingLevels(t *testing.T) {
	cases := []struct {
		pacing string
		want   float64
	}{
		{PacingRapid, 0.05},
		{PacingFast, 0.10},
		{PacingStandard, 0.15},
		{PacingRelaxed, 0.20},
		{PacingSlow, 0.25},
	}
	for _, tc := range cases {
		if got := NarrationCapRatio(tc.pacing); got != tc.want {
			t.Errorf("NarrationCapRatio(%q) = %v, want %v", tc.pacing, got, tc.want)
		}
	}
}
