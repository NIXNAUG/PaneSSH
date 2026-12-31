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

// Without one, a gauge is green, orange as it fills and then red, redder
// with every step.
func TestGaugeColor(t *testing.T) {
	for name, tok := range map[string]theme.Tokens{"light": theme.LightTokens(), "dark": theme.DarkTokens()} {
		for pct, want := range map[float64]ui.Color{0: tok.Success, 20: tok.Success, 60: tok.Warning, 90: tok.Danger, 120: tok.Danger} {
			if got := GaugeColor(tok, pct, true); got != want {
				t.Errorf("%s, %v%%: %v, want %v", name, pct, got, want)
			}
		}
		last := 9.0
		for pct := 20.0; pct <= 90; pct += 5 {
			hue, _, _ := hsl(GaugeColor(tok, pct, true))
			if hue >= last {
				t.Errorf("%s, %v%%: hue %.2f, no redder than %.2f", name, pct, hue, last)
			}
			last = hue
		}
	}
}
