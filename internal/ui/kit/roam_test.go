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
