package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ai/brands"
	"panessh/internal/data/settings"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
)

func brandImage(c *ui.Context, icon *brands.Icon, size float32) {
	bitmap := icon.Light
	if kit.Tokens(c).Dark {
		bitmap = icon.Dark
	}
	ui.Image(c, bitmap()).Label(icon.Name).Size(size, size).Shrink(0)
}

// brandTile is a service's mark on a tile as large as those of the other
// rows: a white one, in the dark too, where many marks would be too dark.
func brandTile(c *ui.Context, icon *brands.Icon, size float32) {
	ui.Box(c).Size(size, size).Shrink(0).Center().Radius(size*0.28).Background(ui.Hex("#FFFFFF")).
		Shadow(0, 1, 4, 0, ui.RGBA(0x20, 0x18, 0x40, 0.24)).Children(func() {
		ui.Image(c, icon.Light()).Label(icon.Name).Size(size*0.74, size*0.74).Shrink(0)
	})
}

func brandAutocomplete(c *ui.Context, value *string, models []string, provider settings.AIProvider) ui.Element {
	tok := kit.Tokens(c)
	cb := ui.ComboboxBase(c, value)
	in := cb.Input.Padding(theme.Space(1.5), theme.Space(3.5)).Radius(theme.RadiusControl).Background(tok.Fill).Border(1, tok.Line).TextColor(tok.Text)
	cb.Popup(func(panel ui.Element) {
		panel.Padding(theme.Space(1)).Radius(theme.RadiusCard).Background(tok.Inset).Border(1, tok.Line)
		kit.GutterScroll(c, ui.Scroll(c).MaxHeight(240)).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for _, model := range models {
					if cb.Filtering() && !strings.Contains(strings.ToLower(model), strings.ToLower(strings.TrimSpace(*value))) {
						continue
					}
					c.Key(model)
					item := kit.Pointer(cb.Item(model)).Padding(theme.Space(1.5), theme.Space(2)).Gap(theme.Space(1.5)).Radius(theme.RadiusSmall)
					if item.Highlighted() {
						item.Background(tok.Press)
					}
					item.Children(func() {
						brandImage(c, brands.Model(model, provider), 16)
						ui.Text(c, model).FontSize(theme.Body).TextColor(tok.Text).SingleLine()
					})
				}
			})
		})
	})
	if chosen, ok := cb.Chosen(); ok {
		*value = chosen
		in.SetChanged()
	}
	return in
}
