package domain

import "math"

func ProgressPercent(completed, total int) float64 {
	if total <= 0 {
		return 0
	}

	return math.Round(float64(completed)*1000/float64(total)) / 10
}
