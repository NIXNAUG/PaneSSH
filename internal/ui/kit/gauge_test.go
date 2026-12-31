package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/theme"
)

// A theme with levels of its own goes from one color to the other as a
// gauge fills, and has no color where the level is not known.
func TestGaugeLevels(t *testing.T) {
	low, high := ui.Hex("#102030"), ui.Hex("#F04030")
	UseAccents(&Accents{Levels: func(theme.Tokens) (ui.Color, ui.Color) { return low, high }})
	defer UseAccents(nil)
	tok := theme.LightTokens()
	for _, c := range []struct {
		pct  float64
		ok   bool
		want ui.Color
	}{{0, true, low}, {33, true, low}, {90, true, high}, {100, true, high}, {100, false, tok.TextMuted}} {
		if got := GaugeColor(tok, c.pct, c.ok); got != c.want {
			t.Errorf("%v%%, known %v: %v, want %v", c.pct, c.ok, got, c.want)
		}
	}
	if a, b := GaugeColor(tok, 50, true), GaugeColor(tok, 75, true); a.R <= low.R || b.R <= a.R || b.R >= high.R {
		t.Errorf("not redder the fuller: %v, then %v", a, b)
	}
}
