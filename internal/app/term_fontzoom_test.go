package app

import (
	"path/filepath"
	"testing"

	"panessh/internal/data/settings"
	"panessh/internal/term/termview"
	"panessh/internal/term/vt"
)

// TestStepTermFont: a step changes the font of the terminals open and
// persists it, within the settings' bounds.
func TestStepTermFont(t *testing.T) {
	a, _ := newTestApp(t)
	tv := termview.New(paintTarget{vt.New(20, 4)}, float32(a.settings.TerminalFontSize))
	a.conns[-1] = &conn{tv: tv}

	want := a.settings.TerminalFontSize + 2
	a.stepTermFont(2)
	if a.settings.TerminalFontSize != want || tv.FontSize != float32(want) || a.fontChoice != float64(want) {
		t.Fatalf("after +2: settings %d, terminal %v, field %v, want %d", a.settings.TerminalFontSize, tv.FontSize, a.fontChoice, want)
	}
	saved, err := settings.Load(filepath.Join(a.p.DataDir, "settings.json"))
	if err != nil || saved.TerminalFontSize != want {
		t.Fatalf("saved %d, want %d, %v", saved.TerminalFontSize, want, err)
	}

	a.stepTermFont(100)
	if a.settings.TerminalFontSize != settings.MaxFontSize {
		t.Errorf("past the top: %d", a.settings.TerminalFontSize)
	}
	a.stepTermFont(-100)
	if a.settings.TerminalFontSize != settings.MinFontSize || tv.FontSize != settings.MinFontSize {
		t.Errorf("past the bottom: %d, terminal %v", a.settings.TerminalFontSize, tv.FontSize)
	}
}
