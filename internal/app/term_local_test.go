package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/remote/session"
	"panessh/internal/secret/keychain"
	"panessh/locales"
)

// withShells stands in shells for this computer's, for apps made after.
func withShells(t *testing.T, shells ...session.Shell) {
	t.Helper()
	old := detectShells
	detectShells = func() []session.Shell { return shells }
	t.Cleanup(func() { detectShells = old })
}

// threeShells are shells of names as on Windows, of programs this
// computer runs.
var threeShells = []session.Shell{
	{ID: "pwsh", Name: "PowerShell", Path: "/bin/sh"},
	{ID: "gitbash", Name: "Git Bash", Path: "/bin/sh"},
	{ID: "wsl:Ubuntu", Name: "WSL · Ubuntu", Path: "/bin/sh"},
}

// shellPane is the conn of the pane id.
func shellPane(t *testing.T, a *App, id int, err error) *conn {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	c := a.conns[id]
	if c == nil {
		t.Fatalf("no pane %d", id)
	}
	return c
}

// TestOpenLocalOnStart: off by default, the app starts with no tab; on,
// it starts with a local terminal, and the terminal settings say so even
// with one shell.
func TestOpenLocalOnStart(t *testing.T) {
	withShells(t, session.Shell{ID: "/bin/sh", Name: "sh", Path: "/bin/sh"})
	a, tt := newTestApp(t)
	if len(a.ws.Tabs) != 0 {
		t.Fatalf("started with %d tabs", len(a.ws.Tabs))
	}
	a.openSettings(prefTerminal)
	tt.SetSize(1200, 2600)
	tt.Frame()
	mustFind(t, tt, locales.In("en").OpenLocalOnStart())

	dir := t.TempDir()
	s := settings.Default()
	s.OpenLocalOnStart = true
	if err := settings.Save(filepath.Join(dir, "settings.json"), s); err != nil {
		t.Fatal(err)
	}
	a, tt = newTestAppIn(t, dir)
	tt.Frame()
	if len(a.ws.Tabs) != 1 || len(a.conns) != 1 {
		t.Fatalf("%d tabs, %d panes at launch", len(a.ws.Tabs), len(a.conns))
	}
	for _, c := range a.conns {
		if !isLocal(c.host.ID) {
			t.Errorf("opened %q, want a local terminal", c.host.ID)
		}
	}
}

// TestOpenLocalTerminalAt: a local terminal opens in the folder asked for,
// and a path that is not a folder is refused.
func TestOpenLocalTerminalAt(t *testing.T) {
	withShells(t, session.Shell{ID: "/bin/sh", Name: "sh", Path: "/bin/sh"})
	a, _ := newTestApp(t)
	dir := t.TempDir()
	id, err := a.OpenLocalTerminalAt(dir)
	c := shellPane(t, a, id, err)
	if c.s.Dir() != dir {
		t.Errorf("opened in %q, want %q", c.s.Dir(), dir)
	}

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenLocalTerminalAt(file); !errors.Is(err, errLocalDirNotDir) {
		t.Errorf("opening at a file: %v, want errLocalDirNotDir", err)
	}
	if _, err := a.OpenLocalTerminalAt(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("opening at a missing folder succeeded")
	}
}

// TestLaunchDir: the folder a launch asks for opens a local terminal once
// the app is ready, even with OpenLocalOnStart off.
func TestLaunchDirOpensLocalTerminal(t *testing.T) {
	withShells(t, session.Shell{ID: "/bin/sh", Name: "sh", Path: "/bin/sh"})
	data, dir := t.TempDir(), t.TempDir()
	a, err := New(Platform{DataDir: data, Secrets: keychain.NewMemory(), HomeDir: data, CacheDir: filepath.Join(data, "cache")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.SetLaunchDir(dir)
	a.Start()
	a.withSecrets(nil)
	tt := ui.NewTester(a.View, 1200, 760)
	tt.SetLocale("en")
	tt.Frame()
	waitFor(t, tt, "the launched local terminal", func() bool { return len(a.conns) == 1 })
	for _, c := range a.conns {
		if got := c.s.Dir(); got != dir {
			t.Errorf("opened in %q, want %q", got, dir)
		}
	}

	other := t.TempDir()
	a.SetLaunchDir(other)
	waitFor(t, tt, "the second launched local terminal", func() bool { return len(a.conns) == 2 })
	for _, c := range a.conns {
		if got := c.s.Dir(); got != dir && got != other {
			t.Errorf("opened in %q, want %q or %q", got, dir, other)
		}
	}
}
