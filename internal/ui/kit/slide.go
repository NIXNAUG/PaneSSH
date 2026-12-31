package kit

import (
	_ "embed"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"panessh/internal/ui/theme"
)

// What marks the choice in a control slides to the next one like a drop:
// the edge ahead leaves first and the one behind follows, which draws it
// out; it passes the place a little and springs back. A Mark is of glass on
// the way and while it is pressed (glass.kage); the knob of a switch is not.

// drop is where a mark is, across, from the left of its control.
type drop struct{ lo, hi float32 }

// The springs of the edge ahead and of the one behind.
var (
	dropAhead  = ui.Animation{Spring: ui.SpringOptions{Duration: 210 * time.Millisecond, Bounce: 0.36, Precision: 0.05}}
	dropBehind = ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.38, Precision: 0.05}}
	// Those of a drop held by the pointer, which it keeps up with.
	heldAhead  = ui.Animation{Spring: ui.SpringOptions{Duration: 90 * time.Millisecond, Bounce: 0.1, Precision: 0.05}}
	heldBehind = ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond, Bounce: 0.2, Precision: 0.05}}
)

// dropTo moves the drop of el toward lo and hi, to the right or to the left.
func dropTo(el ui.Element, right bool, lo, hi float32, ahead, behind ui.Animation) drop {
	first, last := behind, ahead
	if !right {
		first, last = last, first
	}
	d := drop{lo: el.AnimateTo("drop:lo", lo, first), hi: el.AnimateTo("drop:hi", hi, last)}
	// Never less than half as wide, however the edges swing.
	if least := (hi - lo) / 2; d.hi-d.lo < least {
		mid := (d.lo + d.hi) / 2
		d.lo, d.hi = mid-least/2, mid+least/2
	}
	return d
}

// glass is how much of glass the drop of el is, from 0 to 1, on its way to
// lo and hi: all of it while it moves or is pressed.
func (d drop) glass(c *ui.Context, el ui.Element, pressed bool, lo, hi float32) float32 {
	if c.Preferences().ReduceMotion {
		return 0
	}
	to, in := float32(0), 200*time.Millisecond
	if pressed || abs32(d.lo-lo)+abs32(d.hi-hi) > 5 {
		to, in = 1, 70*time.Millisecond
	}
	return el.AnimateTo("drop:glass", to, ui.Animation{Duration: in, NonMotion: true})
}

// within has the drop press against lo and hi rather than leave them.
func (d drop) within(lo, hi float32) drop {
	const give = 0.25
	if d.lo < lo {
		d.lo = lo - (lo-d.lo)*give
	}
	if d.hi > hi {
		d.hi = hi + (d.hi-hi)*give
	}
	return d
}

// thin is how high the drop is, for one as wide as rest when still: drawn
// out, it gets thinner.
func (d drop) thin(rest float32) float32 {
	return max(0.8, min(1.06, float32(math.Pow(float64(rest/max(d.hi-d.lo, 1)), 0.3))))
}

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }

// Mark slides under the one chosen of the elements in a track, a row. Make
// it with MarkOf before them.
type Mark struct {
	c     *ui.Context
	track ui.Element
	*markState
}

type markState struct {
	known  bool
	chosen int
	right  bool
	to     drop // where the one chosen is
	at     drop // where the mark was last drawn

	// spans are where the elements are, and last where they were in the
	// frame before.
	spans, last []drop
	// pulled is how far the pointer holding the mark has moved it.
	pulled float32
}

// MarkOf is the mark of track.
func MarkOf(c *ui.Context, track ui.Element) Mark {
	m := ui.Local(track, "mark", func() markState { return markState{} })
	m.spans, m.last = m.last[:0], m.spans
	return Mark{c, track, m}
}

// Over is how much of el the mark is under, from 0 to 1, for the color of
// its label. Call it for each of the elements, in their order.
func (m Mark) Over(el ui.Element, chosen bool) float32 {
	t, b := m.track.LayoutBounds(), el.LayoutBounds()
	m.spans = append(m.spans, drop{b.X - t.X, b.X + b.W - t.X})
	if !m.known || t.W <= 0 || b.W <= 0 {
		if chosen {
			return 1
		}
		return 0
	}
	lo, hi := max(b.X-t.X, m.at.lo), min(b.X+b.W-t.X, m.at.hi)
	// A color halfway between two would show on neither.
	return max(0, min(1, ((hi-lo)/b.W-0.4)*5))
}

// Show draws the mark with paint, its corners rounded by radius, on its way
// to el, which is the one chosen, the nth. The pointer may hold it and drag
// it along the row: where it lets go, ok is true and to is the element
// nearest, the same one maybe.
func (m Mark) Show(el ui.Element, n int, paint func(p *ui.Painter, r ui.Rect, radius float32)) (to int, ok bool) {
	t, b := m.track.LayoutBounds(), el.LayoutBounds()
	if t.W <= 0 || b.W <= 0 {
		// Not laid out before: it is where el is.
		m.known = false
		el.Draw(func(p *ui.Painter, r ui.Rect) { paint(p, r, min(r.W, r.H)/2) })
		m.c.Invalidate()
		return n, false
	}
	rest := drop{lo: b.X - t.X, hi: b.X + b.W - t.X}
	switch {
	case !m.known:
		m.known, m.chosen = true, n
		m.jump(rest)
	case m.chosen != n:
		m.right, m.chosen = rest.lo > m.at.lo, n
	case abs32(rest.lo-m.to.lo)+abs32(rest.hi-m.to.hi) > 0.1:
		m.jump(rest) // the row changed, not the choice
	}
	m.to = rest
	ahead, behind := dropAhead, dropBehind
	aim := rest
	if dx, _, held := el.Dragged(); held {
		m.pulled += dx
		if abs32(m.pulled) > 3 {
			ahead, behind = heldAhead, heldBehind
			if dx != 0 {
				m.right = dx > 0
			}
			by := m.pulled
			if k := len(m.last); k > 0 {
				by = max(m.last[0].lo-rest.lo, min(m.last[k-1].hi-rest.hi, by))
			}
			aim.lo, aim.hi = rest.lo+by, rest.hi+by
		}
	} else if m.pulled != 0 {
		ok = abs32(m.pulled) > 3 && !el.PressCanceled()
		m.right = m.pulled < 0 // it goes back, unless to another
		to, m.pulled = n, 0
		if ok {
			to = nearest(m.last, (m.at.lo+m.at.hi)/2, n)
			m.c.Invalidate()
		}
	}
	d := dropTo(m.track, m.right, aim.lo, aim.hi, ahead, behind)
	lift := d.glass(m.c, m.track, el.Pressed(), aim.lo, aim.hi)
	inset := b.Y - t.Y
	d = d.within(min(inset, rest.lo), max(t.W-inset, rest.hi))
	if abs32(d.lo-m.at.lo)+abs32(d.hi-m.at.hi) > 0.1 {
		m.c.Invalidate() // for the labels, which follow it
	}
	m.at = d
	h := b.H * d.thin(rest.hi-rest.lo)
	place := func(r ui.Rect) ui.Rect {
		return ui.Rect{X: r.X + d.lo, Y: r.Y + inset + (b.H-h)/2, W: d.hi - d.lo, H: h}
	}
	m.track.Draw(func(p *ui.Painter, r ui.Rect) { at := place(r); paint(p, at, min(at.W, at.H)/2) })
	if lift > 0 {
		m.track.DrawOver(func(p *ui.Painter, r ui.Rect) { drawGlass(p, place(r), lift, 5.5, 0) })
	}
	return to, ok
}

// nearest is the span whose middle is nearest to x, and n of none.
func nearest(spans []drop, x float32, n int) int {
	best := float32(math.Inf(1))
	for i, s := range spans {
		if d := abs32((s.lo+s.hi)/2 - x); d < best {
			best, n = d, i
		}
	}
	return n
}

func (m Mark) jump(to drop) {
	m.track.Jump("drop:lo", to.lo)
	m.track.Jump("drop:hi", to.hi)
	m.at.lo, m.at.hi = to.lo, to.hi
}

//go:embed glass.kage
var glassSource string

type glassShader struct {
	*shader.Shader
	lift, milk shader.Uniform
}

var glassy = sync.OnceValue(func() glassShader {
	s := shader.MustCompile(glassSource)
	return glassShader{s, s.Uniform("Lift"), s.Uniform("Milk")}
})

// drawGlass lays a drop of glass on r, larger than it by grow on each side
// when lift is 1.
func drawGlass(p *ui.Painter, r ui.Rect, lift, grow, milk float32) {
	if lift <= 0.01 || !p.Accelerated() {
		return
	}
	grow *= lift
	r = ui.Rect{X: r.X - grow, Y: r.Y - grow, W: r.W + 2*grow, H: r.H + 2*grow}
	radius := min(r.W, r.H) / 2
	p.Shadow(r, radius, 0, 3, 10, 0, ui.RGBA(0, 0, 0, 0.20*lift))
	s := glassy()
	s.Draw(p, r, shader.Options{Radius: radius, Values: s.NewValues().Float(s.lift, lift).Float(s.milk, milk)})
}

// segmentMark paints the segment chosen, as the theme does, and returns the
// color of its label.
func segmentMark(c *ui.Context, track ui.Element, tok theme.Tokens) (func(p *ui.Painter, r ui.Rect, radius float32), ui.Color) {
	fill := accents.Load().fill(c, track)
	shadow := func(p *ui.Painter, r ui.Rect, radius float32) {
		p.Shadow(r, radius, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.12))
	}
	if fill == nil {
		return func(p *ui.Painter, r ui.Rect, radius float32) { shadow(p, r, radius); p.Fill(r, tok.Inset, radius) }, tok.Text
	}
	return func(p *ui.Painter, r ui.Rect, radius float32) { shadow(p, r, radius); fill(p, r, radius, 1) }, tok.AccentText
}
