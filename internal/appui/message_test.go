package appui

import (
	"testing"
	"time"
)

// TestMeasureTokenRate verifies that speed is measured from a recent window
// of token deltas rather than a decaying lifetime average.
func TestMeasureTokenRate(t *testing.T) {
	now := time.Now()
	// A steady 50 tok/s over the last 2 s after a slow start. Old samples
	// outside the window must not pull the measured rate down.
	samples := []statSample{
		{at: now.Add(-10 * time.Second), tokens: 0},
		{at: now.Add(-1900 * time.Millisecond), tokens: 100},
		{at: now.Add(-900 * time.Millisecond), tokens: 150},
		{at: now, tokens: 200},
	}
	got := measureTokenRate(samples, now)
	// The recent window gives 100 tokens / 1.9 s ≈ 52.6 tok/s. A lifetime
	// average from the 10 s old sample would instead report ~20 tok/s.
	if got < 47 || got > 57 {
		t.Fatalf("measureTokenRate = %.2f, want ~52", got)
	}
}

func TestMeasureTokenRateStall(t *testing.T) {
	now := time.Now()
	// No new tokens for 3 s: the window has aged out and the rate is zero,
	// so a server stall cannot show a leftover speed as if still generating.
	samples := []statSample{
		{at: now.Add(-5 * time.Second), tokens: 100},
		{at: now.Add(-4 * time.Second), tokens: 200},
	}
	if got := measureTokenRate(samples, now); got != 0 {
		t.Fatalf("measureTokenRate after stall = %.2f, want 0", got)
	}
}
