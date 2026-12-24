package thermoaddons

import "math"

// LengthPenalty returns a soft-knee penalty: zero up to knee, then a continuous
// rise that saturates at maxPenalty. Steepness is the logistic slope per bp;
// zero disables the penalty and a negative value selects the default 0.003.
func LengthPenalty(bp, knee int, steepness, maxPenalty float64) float64 {
	if bp <= knee {
		return 0
	}
	k := steepness
	if k < 0 {
		k = 0.003
	}
	return maxPenalty * math.Tanh(k*float64(bp-knee)/2)
}
