package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/remote/sshtest"
	"panessh/internal/secret/keychain"
)

func disableAutoReconnect(t *testing.T, a *App) {
	t.Helper()
	st := a.Settings()
	st.AutoReconnect = false
	if err := a.ApplySettings(st); err != nil {
		t.Fatal(err)
	}
}

// TestReconnectEnterOnDisconnectedTerminal verifies that pressing Enter on a
// focused disconnected terminal pane reconnects it, while modifiers, IME
// preedit, and live sessions are left untouched.
func TestReconnectEnterOnDisconnectedTerminal(t *testing.T) {
	srv, sh := startScript(t, "ready\r\n")
	a, tt := newTestApp(t)
	disableAutoReconnect(t, a)
	cn := connected(t, a, tt, srv)
	waitFor(t, tt, "initial output", func() bool { return strings.Contains(cn.s.Term.ScreenText(), "ready") })

	// While connected, Enter goes to the shell and does not reconnect.
	sh.take()
	if a.canReconnect(cn) {
		t.Fatal("canReconnect must be false while connected")
	}
	if a.disconnectedTermKey(cn, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("disconnectedTermKey must ignore Enter while connected")
	}
	tt.Key(0, ui.KeyEnter)
	expectRead(t, tt, sh, "\r")
	if got := cn.s.Status().Connects; got != 1 {
		t.Fatalf("connected Enter reconnected: connects=%d", got)
	}

	// Disconnect the session.
	srv.Drop()
	waitFor(t, tt, "disconnected", func() bool { return cn.s.Status().State == session.Disconnected })
	if !a.canReconnect(cn) {
		t.Fatal("canReconnect must be true while disconnected")
	}

	// Modifiers and IME preedit must not trigger reconnect.
	if a.disconnectedTermKey(cn, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEnter, Mods: ui.Shift}) {
		t.Fatal("Shift+Enter must not trigger disconnected reconnect")
	}
	cn.tv.Preedit = "zhong"
	if a.disconnectedTermKey(cn, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("Enter during IME composition must not trigger reconnect")
	}
	cn.tv.Preedit = ""
	if cn.s.Status().State != session.Disconnected {
		t.Fatalf("unexpected state after ignored keys: %v", cn.s.Status().State)
	}

	// Plain Enter on the focused disconnected terminal reconnects.
	tt.Key(0, ui.KeyEnter)
	waitFor(t, tt, "reconnected via Enter", func() bool {
		st := cn.s.Status()
		return st.State == session.Connected && st.Connects >= 2
	})
}

// TestReconnectShortcutAction verifies that the global actReconnect shortcut
// is registered as an app shortcut, reconnects disconnected terminal and files
// panes, and is a no-op while connected.
func TestReconnectShortcutAction(t *testing.T) {
	if !isAppShortcut(nil, ui.KeyR, appMods) {
		t.Fatal("default reconnect shortcut must be recognized as an app shortcut")
	}
	srv, _ := startScript(t, "ok\r\n")
	a, tt := newTestApp(t)
	disableAutoReconnect(t, a)
	cn := connected(t, a, tt, srv)

	// No-op while connected.
	tt.Key(appMods, ui.KeyR)
	tt.Frame()
	if got := cn.s.Status().Connects; got != 1 {
		t.Fatalf("shortcut reconnected live terminal: connects=%d", got)
	}

	// Reconnects disconnected terminal via shortcut.
	srv.Drop()
	waitFor(t, tt, "terminal disconnected", func() bool { return cn.s.Status().State == session.Disconnected })
	tt.Key(appMods, ui.KeyR)
	waitFor(t, tt, "terminal reconnected via shortcut", func() bool {
		st := cn.s.Status()
		return st.State == session.Connected && st.Connects >= 2
	})

	// Also works on a disconnected files pane.
	a.OpenFiles(cn.host.ID, openAt{pane: a.paneNode(cn.id), edge: layout.Right})
	fc := a.focused()
	if fc == nil || fc.kind != layout.Files {
		t.Fatalf("expected focused files pane, got %+v", fc)
	}
	waitFor(t, tt, "files connected", func() bool { return fc.s.Status().State == session.Connected })
	srv.Drop()
	waitFor(t, tt, "files disconnected", func() bool { return fc.s.Status().State == session.Disconnected })
	if a.disconnectedTermKey(fc, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("disconnectedTermKey must not handle files panes")
	}
	a.runAction(actReconnect)
	waitFor(t, tt, "files reconnected via action", func() bool {
		st := fc.s.Status()
		return st.State == session.Connected && st.Connects >= 2
	})
}

// TestReconnectSecurityGates checks that quick reconnect refuses to bypass
// changed host-key review and respects the locked secret store.
func TestReconnectSecurityGates(t *testing.T) {
	srv, err := sshtest.Start("127.0.0.1:0", "demo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	a, tt := newTestApp(t)
	h := addHost(t, a, srv, "vps", "secret")
	a.known.Add(srv.Addr, sshtest.NewHostKey().PublicKey())
	a.Connect(h.ID, openAt{})
	c := a.focused()
	waitFor(t, tt, "host key changed failure", func() bool {
		return c.s.Status().State == session.Failed && session.Classify(c.s.Status().Err) == session.KindHostChanged
	})

	if a.canReconnect(c) {
		t.Fatal("canReconnect must be false for unreviewed changed host key")
	}
	if a.reconnectPane(c) {
		t.Fatal("reconnectPane must refuse unreviewed changed host key")
	}
	if a.disconnectedTermKey(c, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("Enter must not bypass changed host key review")
	}

	// Waiting-secrets pane must unlock before starting, and must not trigger
	// while an unlock is already in flight.
	dir := t.TempDir()
	lockedApp, err := New(Platform{DataDir: dir, Secrets: keychain.NewMemory(), HomeDir: dir, CacheDir: filepath.Join(dir, "cache")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// This test marks an unlock busy without starting its cleanup worker:
		// Close would leave the store, and on Windows its lock file, open.
		lockedApp.unlock.mu.Lock()
		lockedApp.unlock.busy = false
		lockedApp.unlock.mu.Unlock()
		lockedApp.Close()
	})
	waitConn := &conn{
		id:             1,
		kind:           layout.Terminal,
		host:           assets.Host{ID: "h1", Name: "locked", Address: "127.0.0.1", Port: 22, User: "demo", Auth: assets.AuthPassword},
		s:              session.New(session.Config{}, session.Options{}, 80, 24),
		waitingSecrets: true,
	}
	if !lockedApp.canReconnect(waitConn) {
		t.Fatal("waitingSecrets pane should be actionable when unlock is idle")
	}
	lockedApp.unlock.busy = true
	if lockedApp.canReconnect(waitConn) {
		t.Fatal("waitingSecrets pane must not be actionable while unlock is busy")
	}
}
