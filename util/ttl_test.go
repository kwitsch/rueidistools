package util_test

import (
	"math"
	"testing"
	"time"

	"github.com/kwitsch/rueidistools/util"
)

func TestDurationToTTL(t *testing.T) {
	t.Parallel()

	tests := map[time.Duration]int64{
		-time.Second:           0,
		0:                      0,
		499 * time.Millisecond: 0,
		500 * time.Millisecond: 1,
		time.Second:            1,
		90 * time.Minute:       5400,
		math.MaxInt64:          9223372037,
	}
	for d, want := range tests {
		if got := util.DurationToTTL(d); got != want {
			t.Errorf("DurationToTTL(%v) = %d, want %d", d, got, want)
		}
	}
}

func TestFloat64ToTTL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		seconds float64
		want    int64
	}{
		{-1, 0},
		{math.Inf(-1), 0},
		{math.NaN(), 0},
		{0, 0},
		{1.4, 1},
		{1.5, 2},
		{math.MaxInt64, math.MaxInt64}, // rounds up to 2^63 as float64
		{math.MaxFloat64, math.MaxInt64},
		{math.Inf(1), math.MaxInt64},
	}
	for _, tt := range tests {
		if got := util.Float64ToTTL(tt.seconds); got != tt.want {
			t.Errorf("Float64ToTTL(%v) = %d, want %d", tt.seconds, got, tt.want)
		}
	}
}
