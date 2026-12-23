package kit

import (
	"math"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/theme"
)

// GaugeColor is the color of a gauge at pct, muted when it is not known.
func GaugeColor(tok theme.Tokens, pct float64, ok bool) ui.Color {
	switch {
	case !ok:
		return tok.TextMuted
	case pct >= 90:
		return tok.Danger
	case pct >= 75:
		return tok.Warning
	}
	return tok.Success
}

// Ring is a gauge: a circle of size drawn width wide, filled clockwise
// from the top to pct in col, with text in it; not filled unless ok.
func Ring(c *ui.Context, size, width, font float32, pct float64, ok bool, col ui.Color, text string) {
	ui.Box(c).Size(size, size).Shrink(0).Center().Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, (min(r.W, r.H)-width)/2
		var track ui.Path
		p.StrokePath(track.Circle(cx, cy, rad), width, col.Alpha(0.22))
		if share := min(pct/100, 1); ok && share > 0.004 {
			var arc ui.Path
			arcTo(&arc, cx, cy, rad, share)
			p.StrokePath(&arc, width, col)
		}
	}).Children(func() {
		ui.Text(c, text).FontSize(font).FontWeight(700).TextColor(col).SingleLine()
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

// ThinBar is a horizontal gauge, share of it (0 to 1) in col.
func ThinBar(c *ui.Context, share float64, col ui.Color, height float32) ui.Element {
	return ui.Box(c.Key("bar")).Height(height).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, col.Alpha(0.2), height/2)
		if share > 0 {
			f := r
			f.W = max(r.W*float32(min(share, 1)), height)
			p.Fill(f, col, height/2)
		}
	})
}

// Curves draws two series of rates over each other, to one scale, each
// smooth and ending in a dot.
func Curves(c *ui.Context, a, b []float64, colA, colB ui.Color) ui.Element {
	return ui.Box(c.Key("curves")).Grow(1).Shrink(1).MinWidth(24).FillHeight().Draw(func(p *ui.Painter, r ui.Rect) {
		const pad = 3
		r = ui.Rect{X: r.X + pad, Y: r.Y + pad, W: r.W - 2*pad, H: r.H - 2*pad}
		top := 1.0
		for _, s := range [][]float64{a, b} {
			for _, v := range s {
				top = max(top, v)
			}
		}
		draw := func(s []float64, col ui.Color) {
			if len(s) < 2 {
				return
			}
			at := func(i int) (x, y float32) {
				i = min(max(i, 0), len(s)-1)
				return r.X + r.W*float32(i)/float32(len(s)-1), r.Y + r.H*float32(1-s[i]/top)
			}
			var path ui.Path
			x, y := at(0)
			path.MoveTo(x, y)
			for i := 1; i < len(s); i++ {
				// Halfway handles keep the curve between its points: a rate
				// never dips under zero.
				nx, ny := at(i)
				mid := (x + nx) / 2
				path.CubeTo(mid, y, mid, ny, nx, ny)
				x, y = nx, ny
			}
			p.StrokePath(&path, 1.6, col)
			p.Fill(ui.Rect{X: x - 2, Y: y - 2, W: 4, H: 4}, col, 2)
		}
		draw(b, colB)
		draw(a, colA)
	})
}
