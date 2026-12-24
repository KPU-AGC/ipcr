package thermoaddons

import "testing"

func TestLengthPenaltyIsContinuousAndSaturates(t *testing.T) {
	const knee, k, max = 550, 0.003, 10.0
	prev := 0.0
	for bp := 1; bp <= 20000; bp++ {
		got := LengthPenalty(bp, knee, k, max)
		if bp <= knee && got != 0 {
			t.Fatalf("%d bp: got %g below the knee", bp, got)
		}
		if got < prev || got-prev > 0.02 {
			t.Fatalf("%d bp: penalty jumped from %g to %g", bp, prev, got)
		}
		prev = got
	}
	if prev < 0.99*max || prev > max {
		t.Fatalf("penalty should saturate at %g, got %g", max, prev)
	}
	if got := LengthPenalty(5000, knee, 0, max); got != 0 {
		t.Fatalf("zero steepness should disable the penalty, got %g", got)
	}
}
