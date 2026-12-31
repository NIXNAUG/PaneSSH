package kit

import (
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/theme"
)

// fadeRoom is how far from an edge that cuts what scrolls the content
// starts to fade.
const fadeRoom float32 = 12

// scrollFadeKey keys the state FadeScroll keeps on a Scroll.
type scrollFadeKey struct{}

// FadeScroll has the content of a vertical Scroll fade out at the top and
// the bottom where there is more of it, rather than be cut there. st is
// what the Scroll tracks, nil for a state of its own.
func FadeScroll(c *ui.Context, el ui.Element, st *ui.ScrollState) ui.Element {
	if st == nil {
		st = *ui.Local(el, scrollFadeKey{}, func() *ui.ScrollState {
			c.AnimationFrame() // the next frame knows what is below
			return &ui.ScrollState{}
		})
	}
	el.TrackScroll(st)
	return fadeEdges(el, 0, st.Y, st.MaxY-st.Y)
}

// FadeList is FadeScroll for a List, or a Table with a header head high,
// which stays as it is.
func FadeList(el ui.Element, st *ui.ListState, head float32) ui.Element {
	first, last := st.Visible()
	to := func(key string, on bool) float32 {
		room := float32(0)
		if on && last >= first {
			room = fadeRoom
		}
		return el.AnimateTo(key, room, ui.Animation{Duration: 140 * time.Millisecond, NonMotion: true})
	}
	return fadeEdges(el, head, to("fadetop", first > 0), to("fadeend", !st.AtEnd()))
}

// fadeEdges masks el, whose first head stay as they are, where above and
// below are out of view. With nothing there it leaves el alone.
func fadeEdges(el ui.Element, head, above, below float32) ui.Element {
	h := el.Bounds().H
	if h-head < 2*theme.RadiusControl {
		return el
	}
	room := min(fadeRoom, (h-head)/5)
	above, below = min(max(above, 0), room), min(max(below, 0), room)
	if above < 0.5 && below < 0.5 {
		return el
	}
	// As few stops as do: the mask is reckoned for all that is drawn.
	var stops []ui.GradientStop
	stop := func(alpha, y float32) {
		stops = append(stops, ui.GradientStop{Color: ui.RGB(0, 0, 0).Alpha(alpha), At: y / h})
	}
	if above >= 0.5 {
		if head > 0 {
			stop(1, head)
		}
		stop(0, head)
		stop(1, head+above)
	}
	if below >= 0.5 {
		stop(1, h-below)
		stop(0, h)
	}
	return el.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: stops})
}
