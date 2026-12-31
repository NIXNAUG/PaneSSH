package kit

import (
	"math"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/theme"
)

// GaugeColor is the color of a gauge at pct, muted when it is not known:
// green, and over yellow and orange to red the fuller it is.
func GaugeColor(tok theme.Tokens, pct float64, ok bool) ui.Color {
	if !ok {
		return tok.TextMuted
	}
	if a := accents.Load(); a != nil && a.Levels != nil {
		low, high := a.Levels(tok)
		return Mix(low, high, Heat(pct))
	}
	const low, mid, high = 20, 60, 90
	if pct < mid {
		return mixHue(tok.Success, tok.Warning, max(pct-low, 0)/(mid-low))
	}
	return mixHue(tok.Warning, tok.Danger, min((pct-mid)/(high-mid), 1))
}

// Heat is how much of a warning a level of pct is, from 0 to 1: none up to
// a third, and all of one at 90.
func Heat(pct float64) float64 { return min(max((pct-33)/(90-33), 0), 1) }

// Gauge is a level as a ring or a bar.
type Gauge struct {
	Share float64 // how much is filled, from 0 to 1
	Heat  float64 // how much of a warning it is, from 0 to 1
	Color ui.Color
	Width float32 // of a ring's line; 0 is a bar
}

// on draws g on el, as the theme does.
func (g Gauge) on(c *ui.Context, el ui.Element) ui.Element {
	g.Share = min(max(g.Share, 0), 1)
	if a := accents.Load(); a != nil && a.Gauge != nil {
		a.Gauge(c, el, g)
		return el
	}
	return el.Draw(g.draw)
}

// draw draws g in its color.
func (g Gauge) draw(p *ui.Painter, r ui.Rect) {
	if g.Width == 0 {
		p.Fill(r, g.Color.Alpha(0.2), r.H/2)
		if g.Share > 0 {
			r.W = max(r.W*float32(g.Share), r.H)
			p.Fill(r, g.Color, r.H/2)
		}
		return
	}
	cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, (min(r.W, r.H)-g.Width)/2
	var track ui.Path
	p.StrokePath(track.Circle(cx, cy, rad), g.Width, g.Color.Alpha(0.22))
	if g.Share > 0.004 {
		var arc ui.Path
		arcTo(&arc, cx, cy, rad, g.Share)
		p.StrokePath(&arc, g.Width, g.Color)
	}
}

// Ring is g as a circle of size, filled clockwise from the top, with text
// in it.
func Ring(c *ui.Context, size, font float32, g Gauge, text string) {
	g.on(c, ui.Box(c.Key("ring")).Size(size, size).Shrink(0).Center()).Children(func() {
		ui.Text(c, text).FontSize(font).FontWeight(700).TextColor(g.Color).SingleLine()
	})
}

// arcTo adds share of the circle to path, clockwise from its top, as one
// curve for each eighth of a turn.
func arcTo(path *ui.Path, cx, cy, r float32, share float64) {
	total := share * 2 * math.Pi
	n := max(int(math.Ceil(total/(math.Pi/4))), 1)
	step := total / float64(n)
	k := float32(4. / 3 * math.Tan(step/4))
	at := func(t float64) (x, y, dx, dy float32) {
		s, co := math.Sincos(t - math.Pi/2)
		return cx + r*float32(co), cy + r*float32(s), -r * float32(s), r * float32(co)
	}
	x0, y0, dx0, dy0 := at(0)
	path.MoveTo(x0, y0)
	for i := 1; i <= n; i++ {
		x1, y1, dx1, dy1 := at(step * float64(i))
		path.CubeTo(x0+k*dx0, y0+k*dy0, x1-k*dx1, y1-k*dy1, x1, y1)
		x0, y0, dx0, dy0 = x1, y1, dx1, dy1
	}
}

// ThinBar is g as a bar.
func ThinBar(c *ui.Context, g Gauge, height float32) ui.Element {
	return g.on(c, ui.Box(c.Key("bar")).Height(height).Shrink(0))
}

// RateColors are the colors of what comes in and of what goes out.
func RateColors(tok theme.Tokens) (in, out ui.Color) {
	if a := accents.Load(); a != nil && a.Rates != nil {
		return a.Rates(tok)
	}
	return tok.Success, tok.Accent
}

// Curves draws two series of rates over each other, to one scale, each
// smooth and ending in a dot.
func Curves(c *ui.Context, a, b []float64, colA, colB ui.Color) ui.Element {
	el := ui.Box(c.Key("curves")).Grow(1).Shrink(1).MinWidth(24).FillHeight()
	var paintA, paintB func(p *ui.Painter) ui.LinearGradient
	if t := accents.Load(); t != nil && t.Curve != nil {
		paintA, paintB = t.Curve(c, el, colA), t.Curve(c, el, colB)
	}
	return el.Draw(func(p *ui.Painter, r ui.Rect) {
		const pad = 3
		r = ui.Rect{X: r.X + pad, Y: r.Y + pad, W: r.W - 2*pad, H: r.H - 2*pad}
		top := 1.0
		for _, s := range [][]float64{a, b} {
			for _, v := range s {
				top = max(top, v)
			}
		}
		draw := func(s []float64, col ui.Color, paint func(p *ui.Painter) ui.LinearGradient) {
			if len(s) < 2 {
				return
			}
			if paint == nil {
				path, x, y := curve(r, s, top, false)
				p.StrokePath(path, 1.6, col)
				p.Fill(ui.Rect{X: x - 2, Y: y - 2, W: 4, H: 4}, col, 2)
				return
			}
			under, _, _ := curve(r, s, top, true)
			p.FillPathGradient(under, ui.LinearGradient{From: col.Alpha(0.20), To: col.Alpha(0), Angle: 180})
			path, x, y := curve(r, s, top, false)
			p.StrokePathGradient(path, 2.2, paint(p))
			p.Fill(ui.Rect{X: x - 3, Y: y - 3, W: 6, H: 6}, col, 3)
		}
		draw(b, colB, paintB)
		draw(a, colA, paintA)
	})
}

// curve is the curve of series s in r, whose height is top, and where it
// ends: a line, or closed the room under it.
func curve(r ui.Rect, s []float64, top float64, closed bool) (path *ui.Path, x, y float32) {
	at := func(i int) (x, y float32) {
		return r.X + r.W*float32(i)/float32(len(s)-1), r.Y + r.H*float32(1-s[i]/top)
	}
	path = &ui.Path{}
	x, y = at(0)
	path.MoveTo(x, y)
	for i := 1; i < len(s); i++ {
		// Halfway handles keep the curve between its points: a rate
		// never dips under zero.
		nx, ny := at(i)
		mid := (x + nx) / 2
		path.CubeTo(mid, y, mid, ny, nx, ny)
		x, y = nx, ny
	}
	if closed {
		path.LineTo(r.X+r.W, r.Y+r.H)
		path.LineTo(r.X, r.Y+r.H)
		path.Close()
	}
	return path, x, y
}
