package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

func TestSkinOf(t *testing.T) {
	for chosen, want := range map[string]string{"": firstSkin, "default": "default", "flow": "flow", "of a later version": firstSkin} {
		if got := skinOf(settings.Settings{Skin: chosen}).id; got != want {
			t.Errorf("skin %q is %q, want %q", chosen, got, want)
		}
	}
}

// Every theme draws the pages, in the light and in the dark, and has a name
// of its own in every language.
func TestSkins(t *testing.T) {
	for _, lang := range settings.Languages {
		seen := map[string]bool{}
		for _, k := range skins {
			name := k.name(locales.In(lang))
			if name == "" || seen[name] {
				t.Errorf("%s: theme %q is named %q, as another or not at all", lang, k.id, name)
			}
			seen[name] = true
		}
	}
	a, tt := newTestApp(t)
	for _, k := range skins {
		for _, md := range []theme.Mode{theme.Light, theme.Dark} {
			s := a.Settings()
			s.Skin, s.Theme = k.id, md
			if err := a.ApplySettings(s); err != nil {
				t.Fatal(err)
			}
			for _, page := range []string{"Terminal", "Files", "More", "Metrics"} {
				if err := tt.Click(page); err != nil {
					t.Fatal(k.id, md, page, err)
				}
				tt.Frame()
			}
		}
	}
}

// A theme's colors reach the interface as it is chosen, and leave with it.
func TestSkinColors(t *testing.T) {
	old := skins
	t.Cleanup(func() { skins = old; theme.Recolor(nil); kit.UseAccents(nil) })
	red := ui.Hex("#C40D11")
	skins = append(skins[:len(skins):len(skins)], skin{id: "red", name: locales.Messages.ThemeDefault,
		colors: func(tok theme.Tokens) theme.Tokens { tok.Accent = red; return tok }})
	plain := theme.Brand

	a, _ := newTestApp(t)
	for _, c := range []struct {
		skin string
		want ui.Color
	}{{"red", red}, {"default", plain}} {
		s := a.Settings()
		s.Skin = c.skin
		if err := a.ApplySettings(s); err != nil {
			t.Fatal(err)
		}
		if got := theme.For(theme.Light, false).Accent; got != c.want {
			t.Errorf("%s: accent %v, want %v", c.skin, got, c.want)
		}
	}
}
