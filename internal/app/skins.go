package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/data/settings"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// A skin is a theme the user may choose, in the light and in the dark. A
// new one is added to skins, with its name in locales; what it leaves nil
// looks as in the default theme.
type skin struct {
	id   string // kept in the settings: never change one
	name func(locales.Messages) string
	// colors changes the colors of the interface, given those of the default
	// theme, once for the light and once for the dark (Tokens.Dark).
	colors func(theme.Tokens) theme.Tokens
	// accents draw the controls that are on or chosen, the main buttons, and
	// the text and icons in the accent.
	accents *kit.Accents
	// backdrop draws on el, a part of a window behind its cards, over its
	// fill: the top bar, or what is under it. It is left out where the user
	// has a picture there.
	backdrop func(c *ui.Context, el ui.Element, tok theme.Tokens)
	// chosen returns what paints the mark of the page chosen in nav, the
	// pages of the top bar, and the color of its label.
	chosen func(c *ui.Context, nav ui.Element, tok theme.Tokens) (func(p *ui.Painter, r ui.Rect, radius float32), ui.Color)
	// working draws over box, whose corners are rounded by radius, while the
	// assistant works.
	working func(c *ui.Context, box ui.Element, radius float32)
	// greeting fills the card that greets the user on a holiday, under white
	// text. Without it the theme has no greeting.
	greeting func(c *ui.Context, card ui.Element, radius float32) ui.Element
	// emblem shows the app's icon and the assistant's: mark, part as large
	// as the square of size it is on.
	emblem func(c *ui.Context, size float32, mark *ui.SVG, part float32) ui.Element
}

// skins are the themes, in the order the settings list them.
var skins = []skin{
	{id: "default", name: locales.Messages.ThemeDefault},
	{
		id: "flow", name: locales.Messages.ThemeFlow,
		colors: flowColors,
		accents: &kit.Accents{
			Fill: kit.FlowFill, Knob: kit.ScallopKnob, Tile: kit.FlowTile, Panel: kit.GlassPanel, Ink: kit.FlowInk, Gauge: kit.FlowGauge, Curve: kit.FlowCurve,
			// Cool and warm, to tell the two curves apart.
			Rates:  func(theme.Tokens) (in, out ui.Color) { return ui.Hex("#5279F7"), ui.Hex("#E85C93") },
			Levels: func(tok theme.Tokens) (low, high ui.Color) { return tok.Accent, tok.Danger },
		},
		backdrop: func(c *ui.Context, el ui.Element, tok theme.Tokens) {
			if tok.Dark {
				kit.FlowUnder(c, el, 1, -0.50) // the top bar is lighter than the page
			} else {
				kit.FlowUnder(c, el, 1, 0.52) // the cards stay the brightest
			}
		},
		chosen: func(c *ui.Context, nav ui.Element, tok theme.Tokens) (func(p *ui.Painter, r ui.Rect, radius float32), ui.Color) {
			return kit.FlowMark(c, nav), tok.AccentText
		},
		working: func(c *ui.Context, box ui.Element, radius float32) { kit.FlowEdge(c, box, radius, 2) },
		greeting: func(c *ui.Context, card ui.Element, radius float32) ui.Element {
			return kit.Flow(c, card.Shadow(0, 10, 28, -6, ui.RGBA(0x5B, 0x2A, 0xC8, 0.40)), radius)
		},
		emblem: kit.FlowEmblem,
	},
}

// flowColors has the violet of the light in place of the blue, for what is
// too small to flow.
func flowColors(tok theme.Tokens) theme.Tokens {
	tok.Accent, tok.AccentHover, tok.AccentPressed = ui.Hex("#7A45F0"), ui.Hex("#8A5AF4"), ui.Hex("#6533D6")
	if tok.Dark {
		tok.Accent, tok.AccentHover, tok.AccentPressed = ui.Hex("#9068FF"), ui.Hex("#A07DFF"), ui.Hex("#7A4DF0")
	}
	if !tok.Dark {
		tok.TextMuted = ui.Hex("#464552") // to be read on the colored background
	}
	tok.Selection, tok.Focus = tok.Accent.Alpha(0.25), tok.Accent.Alpha(0.5)
	if tok.Dark {
		tok.Selection, tok.Focus = tok.Accent.Alpha(0.4), tok.Accent.Alpha(0.6)
	}
	// A gray over the light would look dirty.
	tok.Fill, tok.Hover, tok.Press = tok.Accent.Alpha(0.09), tok.Accent.Alpha(0.08), tok.Accent.Alpha(0.15)
	if tok.Dark {
		tok.Fill, tok.Hover, tok.Press = tok.Accent.Alpha(0.18), tok.Accent.Alpha(0.14), tok.Accent.Alpha(0.24)
	}
	if tok.Dark {
		tok.TextMuted = ui.Hex("#B9B6C6")
		// A black over the light would stand out.
		tok.Canvas = ui.Hex("#150F27") // what shows of it in an editor window
		tok.Inset, tok.Raise, tok.Surface = ui.Hex("#241B40"), ui.Hex("#392C5C"), ui.Hex("#33284F")
		tok.RaiseHover, tok.RaisePressed = ui.Hex("#483A72"), ui.Hex("#564689")
	}
	tok.SurfaceHover, tok.SurfacePressed = kit.Mix(tok.Inset, tok.Accent, 0.10), kit.Mix(tok.Inset, tok.Accent, 0.18)
	tok.Tile = tok.Accent.Alpha(0.055)
	if tok.Dark {
		tok.Tile = tok.Accent.Alpha(0.11)
	}
	return tok
}

// firstSkin is the theme of a user who has not chosen one.
const firstSkin = "flow"

// skinOf is the theme s names: the first one where it names none, or one
// of another version.
func skinOf(s settings.Settings) skin {
	first := skins[0]
	for _, k := range skins {
		if k.id == s.Skin {
			return k
		}
		if k.id == firstSkin {
			first = k
		}
	}
	return first
}

func (a *App) skin() skin { return skinOf(a.settings) }

// useSkin gives the interface the colors and the controls of the theme
// chosen.
func (a *App) useSkin() {
	theme.Recolor(a.skin().colors)
	kit.UseAccents(a.skin().accents)
}

// terminalShown reports whether the main window shows a terminal, next to
// which nothing may move by itself for long.
func (a *App) terminalShown() bool {
	if a.winState.shellView != shellViewContent || a.inSettings() || a.shellFormOpen() {
		return false
	}
	t := a.ws.ActiveTab()
	return t != nil && slices.ContainsFunc(t.Panes(), func(p *layout.Node) bool { return p.Item.Kind == layout.Terminal })
}

// showLogo shows the app's icon, of size.
func (a *App) showLogo(c *ui.Context, size float32, label string) {
	if show := a.skin().emblem; show != nil {
		show(c, size, kit.AppMark, 1).Role(ui.RoleImage).Label(label)
		return
	}
	ui.Image(c, a.logo).Size(size, size).Shrink(0).Radius(size * 0.24).Label(label)
}

// skinBackdrop draws the theme's backdrop on el, a part of the window.
func (a *App) skinBackdrop(c *ui.Context, el ui.Element, tok theme.Tokens) {
	if draw := a.skin().backdrop; draw != nil && !a.hasBackground() {
		draw(c, el, tok)
	}
}

// skinRow chooses the theme.
func (g *settingsGroup) skinRow(key string, m locales.Messages, s *settings.Settings, changed *bool) {
	ids, names := make([]string, len(skins)), make([]string, len(skins))
	for i, k := range skins {
		ids[i], names[i] = k.id, k.name(m)
	}
	id := skinOf(*s).id
	was := id
	g.choice(key, m.Theme(), "", ids, names, &id, changed)
	if id != was {
		s.Skin = id
	}
}
