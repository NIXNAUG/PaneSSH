package kit

import (
	"testing"
	"time"
)

// The light slows down to a stop, stays there however late it is drawn
// again, and picks up from where it was.
func TestFlowClock(t *testing.T) {
	var k flowClock
	now := time.Unix(1000, 0)
	run := func(seconds float64) (moved, most float64, more bool) {
		from, was := k.at, k.at
		for range int(seconds * 20) {
			now = now.Add(50 * time.Millisecond)
			var at float64
			at, more = k.step(now)
			most, was = max(most, at-was), at
		}
		return k.at - from, most, more
	}
	k.head(true, false)
	run(3)
	if moved, _, more := run(1); moved < 0.99 || moved > 1.01 || !more {
		t.Fatalf("flows for %v s in one", moved)
	}

	k.head(false, false)
	if moved, _, more := run(1); moved < 0.5 || moved > 0.98 || !more {
		t.Errorf("moves on for %v s in the first second, more %v", moved, more)
	}
	run(2)
	if moved, _, more := run(1); moved != 0 || more {
		t.Errorf("moves for %v s once it stopped, more %v", moved, more)
	}

	now = now.Add(time.Hour)
	k.head(true, false)
	if _, most, _ := run(0.5); most <= 0 || most > 0.05 {
		t.Errorf("jumps %v s as it starts", most)
	}

	run(2)
	k.head(true, true) // less motion
	if moved, _, more := run(1); moved != 0 || more {
		t.Errorf("moves for %v s where nothing may", moved)
	}
}
