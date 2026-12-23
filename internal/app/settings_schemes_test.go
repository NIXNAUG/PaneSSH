package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/ui/theme"
)

// itermcolors writes sc as iTerm2 does.
func itermcolors(sc theme.Scheme) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>`)
	color := func(key, hex string) {
		v, _ := strconv.ParseUint(hex[1:], 16, 32)
		fmt.Fprintf(&b, `<key>%s</key><dict><key>Blue Component</key><real>%g</real><key>Green Component</key><real>%g</real><key>Red Component</key><real>%g</real></dict>`,
			key, float64(v&0xFF)/255, float64(v>>8&0xFF)/255, float64(v>>16)/255)
	}
	for i, h := range sc.ANSI {
		color(fmt.Sprintf("Ansi %d Color", i), h)
	}
	color("Foreground Color", sc.Foreground)
	color("Background Color", sc.Background)
	b.WriteString(`</dict></plist>`)
	return []byte(b.String())
}

// TestTerminalSchemes: the terminal settings choose a built-in scheme,
// import an .itermcolors file and delete it again.
func TestTerminalSchemes(t *testing.T) {
	a, tt := newTestApp(t)
	a.openSettings(prefTerminal)
	tt.SetSize(1200, 2600)
	tt.Frame()
	for _, s := range []string{"Color Scheme", "Dark theme", "Light theme", "Dracula", "Solarized Light", "Tokyo Night", "Custom theme"} {
		if !tt.HasText(s) {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
	}
	tok := theme.DarkTokens()
	if a.termPalette(tok) != tok.Terminal {
		t.Error("no scheme chosen, yet not the app's colors")
	}
	mustClick(t, tt, "Dracula")
	tt.Frame()
	if a.settings.SchemeDark != "dracula" || a.termPalette(tok).Background != ui.Hex("#282A36") {
		t.Fatalf("dracula not chosen: %q", a.settings.SchemeDark)
	}
	if light := theme.LightTokens(); a.settings.SchemeLight != "" || a.termPalette(light) != light.Terminal {
		t.Fatalf("a dark scheme changed the light one: %q", a.settings.SchemeLight)
	}

	sumi := theme.Schemes[1]
	sumi.Background = "#1E1B18"
	a.addScheme(en, "/tmp/Sumi Ink.itermcolors", itermcolors(sumi), nil)
	tt.Frame()
	if a.settings.SchemeDark != theme.CustomPrefix+"Sumi Ink" || a.termPalette(tok).Background != ui.Hex("#1E1B18") {
		t.Fatalf("import not chosen: %q", a.settings.SchemeDark)
	}
	if !tt.HasText("Sumi Ink") {
		t.Fatalf("imported scheme not listed: %q", tt.Texts())
	}
	a.addScheme(en, "/tmp/notes.itermcolors", []byte("hello"), nil)
	tt.Frame()
	if !tt.HasText("notes.itermcolors is not an .itermcolors color scheme.") || len(a.settings.TerminalSchemes) != 1 {
		t.Errorf("a bad file: %q", tt.Texts())
	}
	mustClick(t, tt, "Delete Color Scheme")
	tt.Frame()
	if len(a.settings.TerminalSchemes) != 0 || a.settings.SchemeDark != "" {
		t.Errorf("not deleted: %+v", a.settings.TerminalSchemes)
	}
}

func TestSchemeChoices(t *testing.T) {
	mine := []theme.Scheme{{ID: theme.CustomPrefix + "Mine", Name: "Mine"}}
	for _, tc := range []struct {
		dark bool
		cur  string
		want string
	}{
		{true, "", "Tokyo Night, Dracula, One Dark, Mine"},
		{false, "", "One Light, Catppuccin Latte, Solarized Light, Mine"},
		{false, "dracula", "Dracula, One Light, Catppuccin Latte, Solarized Light, Mine"},
	} {
		var names []string
		for _, sc := range schemeChoices(tc.dark, tc.cur, mine) {
			names = append(names, sc.Name)
		}
		if got := strings.Join(names, ", "); got != tc.want {
			t.Errorf("dark %v, chosen %q: %s", tc.dark, tc.cur, got)
		}
	}
}

func TestImportXshellScheme(t *testing.T) {
	dir := t.TempDir()
	a, _ := newLaunchTestApp(t, Platform{DataDir: dir})
	const name = "深蓝.夜"
	const id = theme.CustomPrefix + name
	// An iTerm2 property list still works under an unknown extension.
	a.addScheme(en, name+".plist", itermcolors(theme.Schemes[0]), nil)
	previous, ok := theme.FindScheme(id, a.settings.TerminalSchemes)
	if !ok || a.settings.SchemeDark != id {
		t.Fatal("iTerm2 scheme with unknown extension was not selected")
	}
	var b strings.Builder
	b.WriteString("[Color Scheme]\ntext=001122\ntext(bold)=334455\nbackground=667788\n")
	for _, key := range []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"} {
		fmt.Fprintf(&b, "%s=000001\n%s(bold)=000002\n", key, key)
	}
	path := filepath.Join(dir, name+".SCS")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := readSchemeFile(path)
	a.addScheme(en, path, data, err)
	s, err := settings.Load(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemeDark != id || len(s.TerminalSchemes) != 1 || s.TerminalSchemes[0] == previous {
		t.Fatalf("same-name scheme was not replaced and saved: %+v", s.TerminalSchemes)
	}
	a.addScheme(en, name+".scs", itermcolors(previous), nil)
	a.addScheme(en, "wrong.txt", data, nil)
	if a.settings.SchemeDark != id || !slices.Equal(a.settings.TerminalSchemes, s.TerminalSchemes) {
		t.Fatal("invalid imports changed the selected scheme")
	}
}

func TestReadSchemeFileLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.scs")
	if _, err := readSchemeFile(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing scheme: %v", err)
	}
	if err := os.WriteFile(path, make([]byte, theme.MaxSchemeBytes), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := readSchemeFile(path); err != nil || len(data) != theme.MaxSchemeBytes {
		t.Fatalf("at size limit: %d bytes, %v", len(data), err)
	}
	if err := os.Truncate(path, theme.MaxSchemeBytes+1); err != nil {
		t.Fatal(err)
	}
	if data, err := readSchemeFile(path); !errors.Is(err, errSchemeTooLarge) || len(data) != 0 {
		t.Fatalf("oversized file: %d bytes, %v", len(data), err)
	}
}
