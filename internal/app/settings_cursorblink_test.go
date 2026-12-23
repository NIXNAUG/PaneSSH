package app

import (
	"path/filepath"
	"testing"

	"panessh/internal/data/settings"
	"panessh/locales"
)

func TestTerminalCursorBlinkSettings(t *testing.T) {
	a, tt := newTestApp(t)
	a.openSettings(prefTerminal)
	if !a.Settings().TerminalCursorBlink {
		t.Fatal("cursor blinking must default on")
	}
	tt.Frame()
	m := locales.In("en")
	scrollToSetting(t, tt, m.CursorBlock())
	for _, on := range []bool{false, true} {
		clickControl(t, tt, m.TerminalCursorBlink())
		tt.Frame()
		if got := a.Settings().TerminalCursorBlink; got != on {
			t.Fatalf("live cursor blink = %v, want %v", got, on)
		}
		saved, err := settings.Load(filepath.Join(a.p.DataDir, "settings.json"))
		if err != nil || saved.TerminalCursorBlink != on {
			t.Fatalf("saved cursor blink = %v, want %v, error %v", saved.TerminalCursorBlink, on, err)
		}
	}
}
