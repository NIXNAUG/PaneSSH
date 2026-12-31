package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/theme"
)

// A theme draws the cards its own way, but not over the user's picture,
// which would show through them.
func TestPanel(t *testing.T) {
	defer UseAccents(nil)
	defer SolidCards(false)
	drawn := 0
	UseAccents(&Accents{Panel: func(*ui.Context, theme.Tokens, ui.Element, Panel) { drawn++ }})
	show := func() int {
		drawn = 0
		ui.NewTester(func(c *ui.Context) {
			Group(c, Tokens(c), "group", func() {})
		}, 200, 100).Frame()
		return drawn
	}
	if show() == 0 {
		t.Error("the theme does not draw the card")
	}
	SolidCards(true)
	if show() != 0 {
		t.Error("the theme draws the card over a picture")
	}
}
