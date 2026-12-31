package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A picture zooms where the pointer is, drags no farther than its sides, and
// shows whole again.
func TestPicture(t *testing.T) {
	p := &picture{w: 400, h: 200, bw: 800, bh: 800}
	if p.fit() != 0.25 || p.movable() {
		t.Fatalf("fits at %v, movable %v", p.fit(), p.movable())
	}
	p.input(ui.InputEvent{Kind: ui.InputPointerDown, X: 200, Y: 100, Clicks: 1})
	p.input(ui.InputEvent{Kind: ui.InputPointerMove, X: 260, Y: 100})
	p.input(ui.InputEvent{Kind: ui.InputPointerUp})
	if p.x != 0 || p.y != 0 {
		t.Errorf("a whole picture moved to %v, %v", p.x, p.y)
	}

	// The point of the picture under the pointer stays there, once the
	// picture reaches beyond the box.
	p.zoomBy(3, 0, 0)
	at := func() float64 { return float64((250 - p.w/2 - p.x) / p.times()) }
	was := at()
	for range 6 {
		p.input(ui.InputEvent{Kind: ui.InputScroll, X: 250, Y: 110, DY: -1})
	}
	if p.times() < 8 || math.Abs(at()-was) > 0.01 {
		t.Errorf("zoomed %v times, the point went from %v to %v", p.times(), was, at())
	}

	p.input(ui.InputEvent{Kind: ui.InputPointerDown, X: 200, Y: 100, Clicks: 1})
	p.input(ui.InputEvent{Kind: ui.InputPointerMove, X: 5000, Y: 5000})
	s := p.fit() * p.times()
	if x, y := (p.bw*s-p.w)/2, (p.bh*s-p.h)/2; p.x != x || p.y != y {
		t.Errorf("dragged to %v, %v, want its corner at %v, %v", p.x, p.y, x, y)
	}
	p.input(ui.InputEvent{Kind: ui.InputPointerUp})
	x := p.x
	if p.input(ui.InputEvent{Kind: ui.InputPointerMove, X: 1, Y: 1}); p.x != x {
		t.Error("moves without the button")
	}

	double := ui.InputEvent{Kind: ui.InputPointerDown, X: 200, Y: 100, Clicks: 2}
	if p.input(double); p.times() != 1 || p.x != 0 {
		t.Errorf("a double click leaves it %v times at %v", p.times(), p.x)
	}
	if p.input(double); p.fit()*p.times() != 1 {
		t.Errorf("a double click shows it at %v, want its own size", p.fit()*p.times())
	}
	for range 40 {
		p.input(ui.InputEvent{Kind: ui.InputZoom, X: 200, Y: 100, Scale: 1.5})
	}
	if got := p.fit() * p.times(); math.Abs(float64(got-pictureMost)) > 0.01 {
		t.Errorf("zooms to %v, want %v at most", got, pictureMost)
	}
}
