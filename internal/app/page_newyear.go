package app

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The New Year edition: a greeting over the metrics until the user closes
// it, and light that flows over it, over the page chosen in the top bar and
// around the assistant's input while it works. Nothing moves over a
// terminal. The light is a theme of its own (skins.go), and the
// greeting shows in the themes that have a card for it.

// newYear is the year greeted.
const newYear = 2027

// newYearUntil is when the greeting is over, closed or not: after the
// Lantern Festival.
var newYearUntil = time.Date(newYear, time.March, 1, 0, 0, 0, 0, time.Local)

func (a *App) newYearShows(now time.Time) bool {
	return a.skin().greeting != nil && a.settings.NewYearSeen < newYear && now.Before(newYearUntil)
}

// newYearCard greets the user, at the top of the metrics page.
func (a *App) newYearCard(c *ui.Context, m locales.Messages) {
	if !a.newYearShows(c.Now()) {
		return
	}
	// The shadow keeps the words readable where the light is bright.
	white, shade := ui.Hex("#FFFFFF"), ui.RGBA(0x2A, 0x0A, 0x5E, 0.55)
	card := ui.Row(c.Key("newyear")).FillWidth().Shrink(0).Padding(theme.Space(4), theme.Space(3), theme.Space(4), theme.Space(5)).
		Margin(0, 0, theme.Space(3), 0).Gap(theme.Space(3)).AlignItems(ui.Center).Radius(kit.GroupRadius)
	a.skin().greeting(c, card, kit.GroupRadius).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, m.NewYearTitle(strconv.Itoa(newYear))).FontSize(theme.Title2).FontWeight(700).TextColor(white).TextShadow(0, 1, 5, shade)
			ui.Text(c, m.NewYearWish()).FontSize(theme.Footnote).TextColor(white).TextShadow(0, 1, 4, shade)
		})
		b := ui.ButtonBase(c.Key("newyear:close")).Label(m.Close()).Size(28, 28).Shrink(0).Radius(theme.Capsule).Center().
			Cursor(ui.CursorPointer).Background(ui.RGBA(0, 0, 0, 0.18))
		if b.Hovered() {
			b.Background(ui.RGBA(0, 0, 0, 0.30))
		}
		b.Children(func() { ui.Icon(c, icons.Close.SVG).Size(16, 16).TextColor(white) })
		if b.Clicked() {
			a.shellSet(func(s *settings.Settings) { s.NewYearSeen = newYear })
			c.Invalidate()
		}
	})
}
