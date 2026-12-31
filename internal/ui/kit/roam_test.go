package kit

import (
	"math"
	"testing"
)

// The light wanders without a jump, stays about where it can be seen, and
// never the same for two controls.
func TestRoaming(t *testing.T) {
	a, b := roaming(1), roaming(2)
	low, high, apart := 1.0, -1.0, 0.0
	was := a.wander(0, 0, 4)
	for i := 1; i < 30*600; i++ {
		s := float64(i) / 30
		x := a.wander(0, s, 4)
		if math.Abs(x-was) > 0.05 {
			t.Fatalf("jumps from %v to %v at %v s", was, x, s)
		}
		was, low, high, apart = x, min(low, x), max(high, x), max(apart, math.Abs(x-b.wander(0, s, 4)))
	}
	if low < -0.8 || high > 0.8 || high-low < 0.6 {
		t.Errorf("wanders from %v to %v", low, high)
	}
	if apart < 0.3 {
		t.Error("two controls move alike")
	}
}

// A gauge is blue while it is empty and red when it is full, and no color of
// it turns to a gray on the way.
func TestGaugeLight(t *testing.T) {
	for heat := 0.0; heat <= 1; heat += 0.05 {
		for i, c := range lightGauge(heat).from {
			if hi, lo := max(c[0], c[1], c[2]), min(c[0], c[1], c[2]); hi-lo < 0.35 {
				t.Errorf("color %d at %.2f is gray: %v", i, heat, c)
			}
		}
	}
	for i, c := range lightGauge(0).from {
		if c[2] <= c[0] {
			t.Errorf("color %d of an empty gauge: %v", i, c)
		}
	}
	for i, c := range lightGauge(1).from {
		if c[0] < 0.9 || c[2] > c[0]-0.3 {
			t.Errorf("color %d of a full gauge: %v", i, c)
		}
	}
}
