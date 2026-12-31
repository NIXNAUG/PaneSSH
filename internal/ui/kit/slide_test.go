package kit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/theme"
)

func TestNearest(t *testing.T) {
	spans := []drop{{0, 50}, {50, 100}, {100, 180}}
	for x, want := range map[float32]int{-20: 0, 40: 0, 60: 1, 110: 2, 400: 2} {
		if got := nearest(spans, x, 1); got != want {
			t.Errorf("nearest to %v is %d, want %d", x, got, want)
		}
	}
	if got := nearest(nil, 10, 3); got != 3 {
		t.Errorf("nearest of none is %d, want the one chosen", got)
	}
}

func TestDropWithin(t *testing.T) {
	if d := (drop{-8, 40}).within(0, 100); d.lo != -2 || d.hi != 40 {
		t.Errorf("past the start: %v", d)
	}
	if d := (drop{60, 104}).within(0, 100); d.lo != 60 || d.hi != 101 {
		t.Errorf("past the end: %v", d)
	}
}

// The mark of a segmented choice may be dragged to another segment, which
// is a change as a click is; let go near where it was, it changes nothing.
func TestSegmentedDrag(t *testing.T) {
	chosen, changes := 0, 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(theme.Space(4)).AlignItems(ui.Start).Children(func() {
			if Segmented(c.Key("s"), &chosen, false, "First", "Second", "Third").Label("Order").Changed() {
				changes++
			}
		})
	}, 500, 200)
	tt.Frame()
	tt.Frame()
	at := func(label string) (float32, float32) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q", label)
		}
		return r.X + r.W/2, r.Y + r.H/2
	}
	drag := func(from, to string, share float32) {
		t.Helper()
		x0, y := at(from)
		x1, _ := at(to)
		x1 = x0 + (x1-x0)*share
		tt.Press(x0, y)
		for i := range 10 {
			tt.Move(x0+(x1-x0)*float32(i+1)/10, y)
			tt.Advance(16 * time.Millisecond)
		}
		for range 30 {
			tt.Advance(16 * time.Millisecond)
		}
		tt.Release(x1, y)
		for range 60 {
			tt.Advance(16 * time.Millisecond)
		}
	}
	drag("First", "Third", 1)
	if chosen != 2 || changes != 1 {
		t.Fatalf("dragged to the third: chosen %d, changes %d", chosen, changes)
	}
	drag("Third", "Second", 0.2)
	if chosen != 2 || changes != 1 {
		t.Fatalf("let go near where it was: chosen %d, changes %d", chosen, changes)
	}
	x, y := at("First")
	tt.ClickAt(x, y)
	tt.Frame()
	if chosen != 0 || changes != 2 {
		t.Fatalf("clicked: chosen %d, changes %d", chosen, changes)
	}
}
