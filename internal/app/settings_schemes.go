package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// schemeOf is the scheme the settings choose for the appearance of tok, ""
// for the app's own colors.
func schemeOf(s settings.Settings, dark bool) string {
	if dark {
		return s.SchemeDark
	}
	return s.SchemeLight
}

// termPalette is the terminal's colors: those of the scheme chosen for the
// appearance, or the app's own.
func (a *App) termPalette(tok theme.Tokens) theme.Terminal {
	if sc, ok := theme.FindScheme(schemeOf(a.settings, tok.Dark), a.settings.TerminalSchemes); ok {
		return sc.Terminal(tok.Terminal)
	}
	return tok.Terminal
}

// schemeSection chooses the terminal's color schemes, one while the
// interface is dark and one while it is light, among the app's own colors,
// the built-in schemes and the imported ones, and imports more.
func (a *App) schemeSection(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.settingsSection(c, tok, m.ColorScheme(), func(g *settingsGroup) {
		a.schemeRow(g, m, "dark", m.SchemeDarkLabel(), true, s, &s.SchemeDark, changed)
		a.schemeRow(g, m, "light", m.SchemeLightLabel(), false, s, &s.SchemeLight, changed)
		g.row(m.SchemeImport(), "", func() {
			if kit.LabelButton(c, tok, "scheme:import", icons.Import, m.SchemeImportButton(), false) && a.p.PickFile != nil {
				a.pickScheme(m)
			}
		})
		for _, sc := range s.TerminalSchemes {
			g.row(sc.Name, m.SchemeImported(), func() {
				if (kit.IconButton{Icon: icons.Delete, Label: m.SchemeDelete(), Danger: true, Size: kit.Small}).Clicked(c, "scheme:del:"+sc.ID) {
					s.RemoveTerminalScheme(sc.ID)
					*changed = true
				}
			}, func() { schemeSwatch(c, tok, sc.Terminal(tok.Terminal)) })
		}
	})
}

// schemeRow is the choice of *cur, the scheme of one appearance: the name
// of the one chosen, and under it as cards the app's own colors, the
// built-in schemes made for the appearance and the imported ones, in a row
// that scrolls sideways when they do not fit.
func (a *App) schemeRow(g *settingsGroup, m locales.Messages, key, label string, dark bool, s *settings.Settings, cur *string, changed *bool) {
	c, tok := g.c, g.tok
	own := theme.LightTokens().Terminal
	if dark {
		own = theme.DarkTokens().Terminal
	}
	name := m.SchemeOwn()
	if sc, ok := theme.FindScheme(*cur, s.TerminalSchemes); ok {
		name = sc.Name
	}
	g.row(label, "", func() { ui.Text(c, name).FontSize(theme.Body).TextColor(tok.TextMuted).SingleLine() })
	box := ui.Box(c.Key("schemes:" + key)).FillWidth()
	if box.FileDragOver() {
		box.Background(tok.Accent.Alpha(0.08))
	}
	for _, p := range box.DroppedFiles() {
		data, err := readSchemeFile(p)
		a.addScheme(m, p, data, err)
	}
	if a.schemeScroll == nil {
		a.schemeScroll = map[string]*ui.ScrollState{}
	}
	st := a.schemeScroll[key]
	if st == nil {
		st = &ui.ScrollState{}
		a.schemeScroll[key] = st
	}
	box.Children(func() {
		ui.ScrollHorizontal(c.Key("row")).TrackScroll(st).FillWidth().Scrollbars(false).Children(func() {
			ui.Row(c).Shrink(0).Gap(theme.Space(2)).Padding(0, theme.Space(3), theme.Space(3), theme.Space(3)).Children(func() {
				card := func(id, name string, pal theme.Terminal) {
					if schemeCard(c, tok, a.termFamily(), key+":"+id, name, pal, *cur == id) {
						*cur, *changed = id, true
					}
				}
				card("", m.SchemeOwn(), own)
				for _, sc := range schemeChoices(dark, *cur, s.TerminalSchemes) {
					card(sc.ID, sc.Name, sc.Terminal(own))
				}
			})
		})
		// A mouse has no way to scroll sideways: arrows at the ends do.
		page := max(box.Bounds().W-120, 200)
		if st.X > 1 && schemeArrow(c, tok, "back", icons.Previous, m.SchemeBack()).Left(theme.Space(2)).Clicked() {
			st.X = max(st.X-page, 0)
			c.Invalidate()
		}
		if st.X < st.MaxX-1 && schemeArrow(c, tok, "more", icons.Submenu, m.SchemeMore()).Right(theme.Space(2)).Clicked() {
			st.X = min(st.X+page, st.MaxX)
			c.Invalidate()
		}
	})
}

// schemeChoices are the schemes to choose from for one appearance: the
// built-in ones made for it, and the one chosen now even if it is not, then
// the imported ones.
func schemeChoices(dark bool, cur string, imported []theme.Scheme) []theme.Scheme {
	own := slices.DeleteFunc(slices.Clone(theme.Schemes), func(sc theme.Scheme) bool { return sc.Dark() != dark && sc.ID != cur })
	return append(own, imported...)
}

// schemeArrow is a round button over an end of a row of schemes.
func schemeArrow(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Absolute().Top(schemeCardHeight/2-14).Size(32, 32).Radius(16).
		Background(tok.Inset).Border(1, tok.GlassEdge).Center().Cursor(ui.CursorPointer)
	tok.Lift.On(b)
	if b.Hovered() {
		b.Background(tok.SurfaceHover)
	}
	return b.Children(func() { ui.Icon(c, ic.SVG).Size(20, 20).TextColor(tok.Text) })
}

// schemeSwatch is a scheme as a tile: its colors on its background.
func schemeSwatch(c *ui.Context, tok theme.Tokens, pal theme.Terminal) {
	ui.Box(c).Size(tileSize, tileSize).Shrink(0).Radius(tileSize*0.26).Background(pal.Background).Border(1, tok.GlassEdge).Center().Children(func() {
		ui.Row(c).Gap(2).Children(func() {
			for _, i := range []int{1, 2, 4} {
				ui.Box(c).Size(5, 5).Radius(2.5).Background(pal.ANSI[i])
			}
		})
	})
}

// The size of a scheme's card, without its name.
const (
	schemeCardWidth  = 140
	schemeCardHeight = 66
)

// schemeCard is one scheme to choose: a prompt and its colors on its
// background, checked when chosen, over its name; it reports a click.
func schemeCard(c *ui.Context, tok theme.Tokens, font string, key, name string, pal theme.Terminal, on bool) bool {
	b := ui.ButtonBase(c.Key("scheme:" + key)).Label(name).Checked(on).Column().Width(schemeCardWidth + 8).Shrink(0).Gap(theme.Space(1.5)).
		AlignItems(ui.Stretch).Justify(ui.Start).Cursor(ui.CursorPointer)
	b.Children(func() {
		ring := ui.Box(c.Key("ring")).FillWidth().Height(schemeCardHeight + 8).Padding(3).Radius(theme.RadiusCard)
		switch {
		case on:
			ring.Border(2, tok.Accent)
		case b.Hovered():
			ring.Border(2, tok.Text.Alpha(0.22))
		default:
			ring.Border(2, ui.Transparent)
		}
		ring.Children(func() {
			ui.Column(c).Fill().Padding(theme.Space(2), theme.Space(3)).Gap(theme.Space(2)).Justify(ui.Center).Radius(theme.RadiusCard-4).
				Background(pal.Background).Border(1, tok.GlassEdge).Children(func() {
				ui.RichText(c, ui.Span{Text: "→ ", Color: pal.ANSI[2], Font: font}, ui.Span{Text: "~ ", Color: pal.ANSI[4], Font: font},
					ui.Span{Text: "ls", Color: pal.Foreground, Font: font}).FontSize(theme.Caption).SingleLine()
				ui.Row(c).Gap(theme.Space(1)).Children(func() {
					for i := 1; i <= 6; i++ {
						ui.Box(c).Size(10, 10).Radius(5).Background(pal.ANSI[i])
					}
				})
			})
			if on {
				ui.Box(c.Key("on")).Absolute().Top(8).Right(8).Size(18, 18).Radius(9).Background(tok.AccentText).Center().Children(func() {
					ui.Icon(c, icons.RadioOn.SVG).Size(18, 18).TextColor(tok.Accent)
				})
			}
		})
		t := ui.Text(c, name).FontSize(theme.Caption).SingleLine().Padding(0, theme.Space(1.5))
		if on {
			t.FontWeight(700)
		} else {
			t.TextColor(tok.TextMuted)
		}
	})
	return b.Clicked()
}

var errSchemeTooLarge = errors.New("color scheme file too large")

// readSchemeFile bounds the read even if the file grows after Stat.
func readSchemeFile(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, &os.PathError{Op: "read", Path: path, Err: os.ErrInvalid}
	}
	if st.Size() > theme.MaxSchemeBytes {
		return nil, errSchemeTooLarge
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, theme.MaxSchemeBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > theme.MaxSchemeBytes {
		return nil, errSchemeTooLarge
	}
	return data, nil
}

// pickScheme imports a scheme through the system's open dialog, off the
// UI thread.
func (a *App) pickScheme(m locales.Messages) {
	title := m.SchemeChooseFile()
	go func() {
		path, err := a.p.PickFile(title)
		if path == "" && err == nil {
			return
		}
		var data []byte
		if err == nil {
			data, err = readSchemeFile(path)
		}
		a.post(func() { a.addScheme(m, path, data, err) })
	}()
}

// addScheme imports the scheme read from path, named after the file, and
// chooses it; one of the same name is replaced.
func (a *App) addScheme(m locales.Messages, path string, data []byte, err error) {
	base := filepath.Base(path)
	if err == errSchemeTooLarge {
		a.toastError(m.ErrSchemeTooLarge(base, humanSize(theme.MaxSchemeBytes)))
		return
	}
	if err != nil {
		a.toastError(m.ErrReadFile(base, err.Error()))
		return
	}
	ext := filepath.Ext(base)
	parse, invalid := theme.ParseITermColors, m.ErrSchemeImport
	if strings.EqualFold(ext, ".scs") {
		parse, invalid = theme.ParseXshellColors, m.ErrXshellSchemeImport
	}
	sc, err := parse(strings.TrimSuffix(base, ext), data)
	if err != nil {
		a.toastError(invalid(base))
		return
	}
	s := a.settings
	s.AddTerminalScheme(sc)
	if err := a.ApplySettings(s); err != nil {
		a.toastError(m.ErrGeneric(err.Error()))
	}
}
