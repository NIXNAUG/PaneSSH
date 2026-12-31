package app

import (
	"github.com/egoist/mygo/ui"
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
	// chosen fills b, the page chosen in the top bar, and returns the color
	// of its label. still is set over a terminal, where nothing may move.
	chosen func(c *ui.Context, b ui.Element, tok theme.Tokens, still bool) ui.Color
	// working draws over box, whose corners are rounded by radius, while the
	// assistant works.
	working func(c *ui.Context, box ui.Element, radius float32)
	// greeting fills the card that greets the user on a holiday, under white
	// text. Without it the theme has no greeting.
	greeting func(c *ui.Context, card ui.Element, radius float32) ui.Element
}

// skins are the themes, in the order the settings list them.
var skins = []skin{
	{id: "default", name: locales.Messages.ThemeDefault},
	{
		id: "flow", name: locales.Messages.ThemeFlow,
		chosen: func(c *ui.Context, b ui.Element, tok theme.Tokens, still bool) ui.Color {
			kit.Flow(c, b, theme.Capsule, !still)
			return tok.AccentText
		},
		working: func(c *ui.Context, box ui.Element, radius float32) { kit.FlowEdge(c, box, radius, 2) },
		greeting: func(c *ui.Context, card ui.Element, radius float32) ui.Element {
			return kit.Flow(c, card, radius, true)
		},
	},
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

// useSkin gives the interface the colors of the theme chosen.
func (a *App) useSkin() { theme.Recolor(a.skin().colors) }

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
