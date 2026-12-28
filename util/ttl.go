package util

import (
	"math"
	"time"
)

// DurationToTTL converts a duration to a TTL in seconds.
// The value is rounded to full seconds. A negative duration results in 0.
func DurationToTTL(d time.Duration) int64 {
	return Float64ToTTL(d.Seconds())
}

// Float64ToTTL converts a number of seconds to a TTL in seconds.
// The value is rounded to full seconds and limited to the range from 0 to the
// maximum of int64. NaN results in 0.
func Float64ToTTL(f float64) int64 {
	seconds := math.Round(f)

	switch {
	case math.IsNaN(seconds) || seconds < 0:
		return 0
	// float64(math.MaxInt64) is 2^63, one more than fits into an int64
	case seconds >= math.MaxInt64:
		return math.MaxInt64
	default:
		return int64(seconds)
	}
}
