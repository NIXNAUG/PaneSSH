package termview

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const cursorBlinkInterval = 500 * time.Millisecond

type cursorBlinkClock struct {
	At   time.Time
	x, y int
}

// showCursor schedules only the next blink edge, using the painter's clock
// so input and repaint-only frames share the same time source.
func (v *View) showCursor(p *ui.Painter, focused bool) bool {
	snap := &v.Snap
	visible := snap.CursorVisible && snap.CursorY >= 0 && snap.CursorY < snap.Rows && v.Preedit == ""
	if !visible || !focused || !v.CursorBlink || !snap.CursorBlink {
		v.Blink.At = time.Time{}
		return visible
	}
	now := p.Now()
	if v.Blink.At.IsZero() || v.Blink.x != snap.CursorX || v.Blink.y != snap.CursorY {
		v.Blink = cursorBlinkClock{At: now, x: snap.CursorX, y: snap.CursorY}
	}
	elapsed := now.Sub(v.Blink.At)
	p.After(cursorBlinkInterval - elapsed%cursorBlinkInterval)
	return elapsed/cursorBlinkInterval%2 == 0
}
