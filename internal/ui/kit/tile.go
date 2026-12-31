package kit

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/icons"
)

// tileRadius is that of a tile's corners, for a side of 1.
const tileRadius = 0.28

// drawTile draws ic in white on a tile of tint, all one color.
func drawTile(p *ui.Painter, r ui.Rect, ic *icons.Icon, tint ui.Color) {
	p.Fill(r, tint, r.W*tileRadius)
	raisedIcon(p, r, ic, tint)
}

// drawSoftTile is drawTile for what is not chosen: the icon in its tint, on
// a wash of it.
func drawSoftTile(p *ui.Painter, r ui.Rect, ic *icons.Icon, tint ui.Color) {
	p.Fill(r, tint.Alpha(0.15), r.W*tileRadius)
	softIcon(p, r, ic, tint)
}

// FlowTile is the light as Accents.Tile, in the colors beside tint's own.
func FlowTile(c *ui.Context, el ui.Element, ic *icons.Icon, tint ui.Color, soft bool) {
	colors := tileColors(tint)
	at := flowAt{strength: 1, roam: roamOf(el), colors: palette{colors, colors}, clock: clockOf(c)}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		at.radius = r.W * tileRadius
		switch {
		case soft && p.Accelerated():
			at.strength = 0.22
			at.draw(p, r)
			softIcon(p, r, ic, tint)
		case soft:
			drawSoftTile(p, r, ic, tint)
		case p.Accelerated():
			at.draw(p, r)
			raisedIcon(p, r, ic, tint)
		default:
			drawTile(p, r, ic, tint)
		}
	})
}

// tileIcon is where the icon goes on a tile, how large for a side of 1, and
// what to draw of it: its shape, filled, and what is cut out of that, if
// anything.
func tileIcon(r ui.Rect, ic *icons.Icon, size float32) (at ui.Rect, shape, cut *ui.SVG) {
	side := r.W * size
	at = ui.Rect{X: r.X + (r.W-side)/2, Y: r.Y + (r.H-side)/2, W: side, H: side}
	if shape, cut = ic.Solid(); shape == nil {
		shape = ic.SVG
	}
	return at, shape, cut
}

// raisedIcon draws ic in white over a soft shadow, on a tile of tint.
func raisedIcon(p *ui.Painter, r ui.Rect, ic *icons.Icon, tint ui.Color) {
	at, shape, cut := tileIcon(r, ic, 0.66)
	shade := turnHue(tint, 14, -0.26)
	// An icon has no blur: a few faint ones, each a little larger.
	for i := range 4 {
		grow := at.W * 0.022 * float32(i)
		p.Icon(shape, ui.Rect{X: at.X - grow, Y: at.Y - grow + r.H*0.03, W: at.W + 2*grow, H: at.H + 2*grow}, shade.Alpha(0.11))
	}
	p.Icon(shape, at, ui.Hex("#FFFFFF"))
	if cut != nil {
		p.Icon(cut, at, turnHue(tint, 0, -0.06))
	}
}

func softIcon(p *ui.Painter, r ui.Rect, ic *icons.Icon, tint ui.Color) {
	at, shape, cut := tileIcon(r, ic, 0.62)
	p.Icon(shape, at, tint)
	if cut != nil {
		p.Icon(cut, at, ui.Hex("#FFFFFF").Alpha(0.92))
	}
}

// tileColors are the light's colors for a tile of tint: tint, and what lies
// to both sides of it on the wheel. On the way to green a warm tint keeps
// close, where the next colors would be olive.
func tileColors(tint ui.Color) hues {
	h, s, l := hsl(tint)
	on := 1.0
	if h < 1 {
		on = 0.45
	}
	if s > 0.3 { // neither glaring nor dusty, and a gray stays one
		s = min(max(s, 0.72), 0.86)
	}
	var out hues
	for i, by := range [6]struct{ turn, light float64 }{{0, 0.02}, {14 * on, 0.01}, {-20, 0.06}, {-36, 0.11}, {24 * on, 0.06}, {42 * on, 0.10}} {
		c := ofHSL(h+by.turn/60, s, min(l+by.light, 0.68), 255)
		out[i] = rgb{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
	}
	return out
}

// Swatch is a color to choose, of size, with a ring around it and a check on
// it when chosen.
func Swatch(c *ui.Context, key, label string, color ui.Color, size float32, on bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(size, size).Shrink(0).Radius(size / 2).Cursor(ui.CursorPointer).Checked(on)
	ring := b.AnimateTo("ring", map[bool]float32{true: 1, false: 0}[on], ui.Animation{Duration: 160 * time.Millisecond})
	hovered := b.Hovered()
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		in := size * (0.06 + 0.10*ring)
		if hovered && !on {
			in = size * 0.02
		}
		dot := ui.Rect{X: r.X + in, Y: r.Y + in, W: r.W - 2*in, H: r.H - 2*in}
		p.FillGradient(dot, ui.LinearGradient{From: turnHue(color, -12, 0.12), To: turnHue(color, 10, 0), Angle: 145}, dot.W/2)
		if ring > 0 {
			p.Stroke(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, color.Alpha(ring), r.W/2-1, 2)
			side := dot.W * 0.72
			p.Icon(icons.Check.SVG, ui.Rect{X: dot.X + (dot.W-side)/2, Y: dot.Y + (dot.H-side)/2, W: side, H: side}, ui.Hex("#FFFFFF").Alpha(ring))
		}
	})
}

// turnHue is c with its hue turned by degrees, and lighter by light, from
// -1 to 1. A gray stays gray.
func turnHue(c ui.Color, degrees, light float64) ui.Color {
	h, s, l := hsl(c)
	return ofHSL(h+degrees/60, s, min(max(l+light, 0), 1), c.A)
}

// mixHue is the color t of the way from a to b, around the wheel by the
// shorter way: from green to orange it is yellow, where Mix has a brown.
// Halfway it is quieter and darker than both: yellow glares, and text in it
// is hard to read.
func mixHue(a, b ui.Color, t float64) ui.Color {
	switch t {
	case 0:
		return a
	case 1:
		return b
	}
	ha, sa, la := hsl(a)
	hb, sb, lb := hsl(b)
	turn := math.Mod(hb-ha+9, 6) - 3
	far := math.Abs(turn) * 4 * t * (1 - t)
	return ofHSL(ha+turn*t, (sa+(sb-sa)*t)*(1-0.03*far), la+(lb-la)*t-0.018*far, a.A)
}

// hsl is c as a hue from 0 to 6, a saturation and a lightness.
func hsl(c ui.Color) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	l, d := (hi+lo)/2, hi-lo
	if d == 0 {
		return 0, 0, l
	}
	switch hi {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h, d / (1 - math.Abs(2*l-1)), l
}

// ofHSL is the color of a hue, which may be off the wheel by a turn or two, a
// saturation and a lightness.
func ofHSL(h, s, l float64, alpha uint8) ui.Color {
	h = math.Mod(h+12, 6)
	k := (1 - math.Abs(2*l-1)) * s
	x := k * (1 - math.Abs(math.Mod(h, 2)-1))
	rgb := [][3]float64{{k, x, 0}, {x, k, 0}, {0, k, x}, {0, x, k}, {x, 0, k}, {k, 0, x}}[int(h)%6]
	to := func(v float64) uint8 { return uint8(math.Round(255 * min(max(v+l-k/2, 0), 1))) }
	out := ui.RGB(to(rgb[0]), to(rgb[1]), to(rgb[2]))
	out.A = alpha
	return out
}

// AppMark is the mark on the app's icon, in the middle of a square of 100.
var AppMark = ui.MustParseSVG([]byte(`<svg viewBox="0 0 100 100" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="8.4"><path d="M30.5 33.5L48 50L30.5 66.5"/><path d="M58.8 66.6H70"/></svg>`))

// FlowEmblem is mark in white, part as large as the square of size it is on,
// which is flowing light: the app's icon, or the assistant's.
func FlowEmblem(c *ui.Context, size float32, mark *ui.SVG, part float32) ui.Element {
	el := ui.Box(c).Size(size, size).Shrink(0)
	at := flowAt{radius: size * 0.25, strength: 1, roam: roamOf(el), colors: lightFill, clock: clockOf(c)}
	return el.Draw(func(p *ui.Painter, r ui.Rect) {
		at.draw(p, r)
		w := r.W * part
		r = ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-w)/2, W: w, H: w}
		for i := range 4 { // a soft shadow, as raisedIcon's
			grow := w * 0.008 * float32(i)
			p.Icon(mark, ui.Rect{X: r.X - grow, Y: r.Y - grow + size*0.015, W: w + 2*grow, H: w + 2*grow}, ui.Hex("#2A1466").Alpha(0.10))
		}
		p.Icon(mark, r, ui.Hex("#FFFFFF"))
	})
}
