package kit

import (
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/theme"
)

// Panel is one of the surfaces a page is built of, for Accents.Panel.
type Panel struct {
	Radius float32
	Tint   ui.Color // what it fades from, if any
	Inlay  bool     // a tile on a card, rather than a card on the page
	Lifted bool     // under the pointer
}

// solidCards is set while the user has a picture behind the pages: cards
// that let it through would be hard to read.
var solidCards atomic.Bool

// SolidCards has the cards of every theme hide what is behind them.
func SolidCards(on bool) { solidCards.Store(on) }

// ClearCards reports whether the theme's cards let what is behind them
// through, so that what fills one must not have a fill of its own.
func ClearCards() bool {
	a := accents.Load()
	return a != nil && a.Panel != nil && !solidCards.Load()
}

// Draw gives el the look of the panel.
func (l Panel) Draw(c *ui.Context, tok theme.Tokens, el ui.Element) ui.Element {
	el.Radius(l.Radius)
	if ClearCards() {
		accents.Load().Panel(c, tok, el, l)
		return el
	}
	switch {
	case l.Inlay:
		return el.Background(tok.Tile)
	case l.Tint.A > 0:
		el.LinearGradient(ui.LinearGradient{From: Mix(tok.Deep, l.Tint, 0.2), To: tok.Deep, Angle: 115, End: 0.45}).Border(1, tok.GlassEdge)
		if l.Lifted {
			el.Border(1, l.Tint.Alpha(0.5))
		}
		return el
	case l.Lifted:
		return el.Background(tok.SurfaceHover)
	}
	return el.Background(tok.Inset)
}

// GlassPanel is a panel as Accents.Panel: a sheet of clear glass over the
// light, which shows through it, with an edge that catches the light and a
// shadow on what is behind it. Each has light of its own flowing in
// it, faintly, and a tile on a card is another over that.
func GlassPanel(c *ui.Context, tok theme.Tokens, el ui.Element, l Panel) {
	clock, roam := clockOf(c), roamOf(el)
	// The light in the panel: paler than the page's in the light, and darker
	// in the dark, to be told from it and read on.
	in := flowAt{radius: l.Radius, strength: 0.85, pale: 0.74, roam: roam, colors: lightUnder, clock: clock}
	white, lilac, violet := ui.Hex("#FFFFFF"), ui.Hex("#B4A3FF"), ui.Hex("#3B2A78")
	top, bottom, edge := white.Alpha(0.40), white.Alpha(0.06), white.Alpha(0.90)
	near, far := violet.Alpha(0.10), violet.Alpha(0.20)
	if l.Inlay {
		in.strength, in.pale = 0.80, 0.68
		top, bottom = white.Alpha(0.42), white.Alpha(0.12)
	}
	if tok.Dark {
		in.strength, in.pale, in.colors = 0.82, -0.72, lightDeep
		top, bottom, edge = lilac.Alpha(0.12), lilac.Alpha(0.04), lilac.Alpha(0.18)
		near, far = ui.RGBA(0, 0, 0, 0.30), ui.RGBA(0, 0, 0, 0.50)
		if l.Inlay {
			in.strength, in.pale = 0.60, -0.58
			top, bottom, edge = lilac.Alpha(0.14), lilac.Alpha(0.02), lilac.Alpha(0.24)
		}
	}
	rim := flowAt{edge: 1.5, strength: 0.45, radius: l.Radius, roam: roam, colors: lightUnder, clock: clock}
	drop := float32(10)
	if l.Lifted {
		drop, rim.strength, top, bottom = 14, 0.9, top.Alpha(1.4), bottom.Alpha(2)
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if !l.Inlay {
			p.Shadow(r, l.Radius, 0, drop, 2.6*drop, -0.5*drop, far)
		}
		p.Shadow(r, l.Radius, 0, 2, 5, 0, near)
		if p.Accelerated() {
			in.draw(p, r)
		} else {
			p.Fill(r, tok.Inset, l.Radius)
		}
		p.FillGradient(r, ui.LinearGradient{From: top, To: bottom, Angle: 180}, l.Radius)
		if l.Tint.A > 0 {
			p.FillGradient(r, ui.LinearGradient{From: l.Tint.Alpha(0.26), To: l.Tint.Alpha(0), Angle: 115, End: 0.5}, l.Radius)
		}
		p.Stroke(r, edge, l.Radius, 1)
		if !l.Inlay {
			rim.draw(p, r)
		}
	})
}
