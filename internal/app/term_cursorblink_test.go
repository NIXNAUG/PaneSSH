package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/remote/session"
	"panessh/internal/term/vt"
)

func TestTerminalCursorBlinkPreferenceWorkspace(t *testing.T) {
	srv, _ := startScript(t, "cursor-ready")
	a, tt := newTestApp(t)
	cn := connected(t, a, tt, srv)
	shownText(t, tt, cn, "cursor-ready")
	original := cn.s
	s := a.Settings()
	s.TerminalCursorStyle = settings.CursorBar
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	a.focusReq = cn.id
	tt.Frame()
	tt.Frame()
	if cn.tv.CursorStyle != vt.CursorBar || cn.tv.Blink.At.IsZero() {
		t.Fatalf("cursor style %v blinking %v", cn.tv.CursorStyle, !cn.tv.Blink.At.IsZero())
	}
	applyBlinkPreference(t, a, tt, false)
	cn.s.Term.WriteString("\x1b[5 q")
	tt.Frame()
	tt.Advance(750 * time.Millisecond)
	if cn.tv.CursorBlink || !cn.tv.Blink.At.IsZero() {
		t.Fatal("disabled preference left the cursor blinking")
	}
	applyBlinkPreference(t, a, tt, true)
	if !cn.tv.CursorBlink || cn.tv.Blink.At.IsZero() {
		t.Fatal("enabled preference did not resume blinking")
	}
	if cn.s != original || cn.s.Status().State != session.Connected {
		t.Fatal("changing cursor blinking replaced or disconnected the SSH session")
	}
}

func applyBlinkPreference(t *testing.T, a *App, tt *ui.Tester, blink bool) {
	t.Helper()
	s := a.Settings()
	s.TerminalCursorBlink = blink
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}
