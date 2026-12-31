package kit

import (
	"math"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/theme"
)

// Accents draw what is in the accent in place of its plain color, for a
// theme that has more than a color there.
type Accents struct {
	// Fill returns what fills a rectangle of el, its corners rounded by radius:
	// the switches that are on, the segment chosen, the main button.
	// strength, up to 1, is how much of what is under it it covers.
	Fill func(c *ui.Context, el ui.Element) func(p *ui.Painter, r ui.Rect, radius, strength float32)
	// Knob draws the knob of a switch in r, a square when still, in color,
	// turned by turn radians; nil draws the usual one.
	Knob func(p *ui.Painter, r ui.Rect, turn float32, color ui.Color)
	// Tile draws a tile of tint, a rounded square, with an icon on it; nil
	// draws the usual one.
	Tile func(p *ui.Painter, r ui.Rect, ic *icons.Icon, tint ui.Color)
	// Gauge draws g on el.
	Gauge func(c *ui.Context, el ui.Element, g Gauge)
	// Levels returns the colors of what tells of a low level and of a high
	// one, blended in between; nil has the usual three.
	Levels func(tok theme.Tokens) (low, high ui.Color)
	// Rates are the colors of what comes in and of what goes out; nil has
	// the usual two.
	Rates func(tok theme.Tokens) (in, out ui.Color)
	// Curve returns what colors the curve of such a rate, from left to
	// right, given its color.
	Curve func(c *ui.Context, el ui.Element, color ui.Color) func(p *ui.Painter) ui.LinearGradient
	// Ink colors the text and the icons in el.
	Ink func(c *ui.Context, el ui.Element) ui.Element
}

var accents atomic.Pointer[Accents]

func (a *Accents) fill(c *ui.Context, el ui.Element) func(p *ui.Painter, r ui.Rect, radius, strength float32) {
	if a == nil || a.Fill == nil {
		return nil
	}
	return a.Fill(c, el)
}

// ScallopKnob is a knob with a wavy edge, as Accents.Knob.
func ScallopKnob(p *ui.Painter, r ui.Rect, turn float32, c ui.Color) {
	const lobes, steps = 10, 120
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	path := &ui.Path{}
	for i := range steps {
		at := 2 * math.Pi * float64(i) / steps
		reach := 0.94 + 0.06*math.Cos(lobes*(at-float64(turn)))
		x, y := cx+r.W/2*float32(reach*math.Cos(at)), cy+r.H/2*float32(reach*math.Sin(at))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	p.Shadow(ui.Rect{X: cx - r.W*0.45, Y: cy - r.H*0.45, W: r.W * 0.9, H: r.H * 0.9}, min(r.W, r.H)*0.45, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.25).Alpha(float32(c.A)/255))
	p.FillPath(path.Close(), c)
}

// tile is a tile as the theme draws it, and false where it has none.
func (a *Accents) tile(c *ui.Context, ic *icons.Icon, tint ui.Color, size float32) (ui.Element, bool) {
	if a == nil || a.Tile == nil {
		return ui.Element{}, false
	}
	return ui.Box(c).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { a.Tile(p, r, ic, tint) }), true
}

// OwnTiles reports whether the theme draws tiles its own way.
func OwnTiles() bool {
	a := accents.Load()
	return a != nil && a.Tile != nil
}

// UseAccents has the controls drawn with a from here on; nil goes back to
// the plain accent.
func UseAccents(a *Accents) { accents.Store(a) }

// Ink colors the text and the icons in el, which are in the accent, as the
// theme does.
func Ink(c *ui.Context, el ui.Element) ui.Element {
	if a := accents.Load(); a != nil && a.Ink != nil {
		return a.Ink(c, el)
	}
	return el
}

// AccentFill fills b, which has the accent as its background, as the theme
// does, and reports whether the theme has a fill of its own.
func AccentFill(c *ui.Context, b ui.Element, radius float32) bool {
	fill := accents.Load().fill(c, b)
	if fill == nil {
		return false
	}
	strength := float32(1)
	switch {
	case b.Pressed():
		strength = 0.75
	case b.Hovered():
		strength = 0.88
	}
	b.Draw(func(p *ui.Painter, r ui.Rect) { fill(p, r, radius, strength) })
	return true
}
