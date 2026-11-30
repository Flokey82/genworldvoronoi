package bio

import "math"

// getDiversionFromRange returns the amount a value diverges from a range.
func getDiversionFromRange(x float64, rng [2]float64) float64 {
	if x < rng[0] {
		return rng[0] - x
	}
	if x > rng[1] {
		return x - rng[1]
	}
	return 0
}

// getRangeFit returns 1 if x is within rng, linearly decays from 1 down to 0
// within 20% of the range span outside rng, and returns -1 beyond that margin.
func getRangeFit(x float64, rng [2]float64) float64 {
	if x >= rng[0] && x <= rng[1] {
		return 1
	}
	span := rng[1] - rng[0]
	margin := math.Abs(span) * 0.2
	if margin < 1e-6 {
		margin = math.Max(math.Abs(rng[0])*0.2, 1e-6)
	}
	var dist float64
	if x < rng[0] {
		dist = rng[0] - x
	} else {
		dist = x - rng[1]
	}
	if dist > margin {
		return -1
	}
	return 1.0 - dist/margin
}
