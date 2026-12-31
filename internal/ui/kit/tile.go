package kit

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/icons"
)

// GlowTile draws ic on a tile of tint, as Accents.Tile: two hues beside
// tint's own across it, light along its top, a glow of its color under it,
// and the icon in two tones.
func GlowTile(p *ui.Painter, r ui.Rect, ic *icons.Icon, tint ui.Color) {
	from, to := turnHue(tint, -12, 0.13), turnHue(tint, 16, 0.02)
	radius := r.W * 0.30
	p.Shadow(ui.Rect{X: r.X + r.W*0.08, Y: r.Y + r.H*0.10, W: r.W * 0.84, H: r.H * 0.86}, radius, 0, r.H*0.09, r.H*0.22, 0, to.Alpha(0.30))
	p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: 145}, radius)
	white := ui.Hex("#FFFFFF")
	// The light from above, and the edge it catches.
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: white.Alpha(0.22), At: 0}, {Color: white.Alpha(0), At: 0.6}, {Color: white.Alpha(0), At: 1}}}, radius)
	p.Stroke(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, white.Alpha(0.18), radius-0.5, 1)

	side := r.W * 0.66
	at := ui.Rect{X: r.X + (r.W-side)/2, Y: r.Y + (r.H-side)/2, W: side, H: side}
	shape, details := ic.Solid()
	if shape == nil {
		p.Icon(ic.SVG, at, white)
		return
	}
	// A little shade of its own under the shape lifts it off the tile.
	p.Icon(shape, ui.Rect{X: at.X, Y: at.Y + r.H*0.03, W: at.W, H: at.H}, turnHue(to, 0, -0.16).Alpha(0.35))
	p.Icon(shape, at, white)
	if details != nil {
		p.Icon(details, at, turnHue(to, 0, -0.04))
	}
}

// softGlowTile is GlowTile for what is not chosen: the icon in its tint, on
// a wash of it.
func softGlowTile(p *ui.Painter, r ui.Rect, ic *icons.Icon, tint ui.Color) {
	p.FillGradient(r, ui.LinearGradient{From: turnHue(tint, -12, 0.13).Alpha(0.12), To: tint.Alpha(0.20), Angle: 145}, r.W*0.30)
	side := r.W * 0.62
	at := ui.Rect{X: r.X + (r.W-side)/2, Y: r.Y + (r.H-side)/2, W: side, H: side}
	shape, details := ic.Solid()
	if shape == nil {
		shape = ic.SVG
	}
	p.Icon(shape, at, tint)
	if details != nil {
		p.Icon(details, at, ui.Hex("#FFFFFF").Alpha(0.92))
	}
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
