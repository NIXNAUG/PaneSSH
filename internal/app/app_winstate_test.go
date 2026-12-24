package app

import (
	"os"
	"path/filepath"
	"testing"

	"panessh/internal/data/layout"
)

// testWin is the window's state for an App a test builds by hand.
func testWin() *winState { return newWinState(layout.New()) }

// openLocal opens a local terminal and returns its ID.
func openLocal(t *testing.T, a *App) int {
	t.Helper()
	id, err := a.OpenLocalTerminal()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// A pane split off, or a tab separated, makes tabs of their own, keeping the
// sessions.
func TestSeparateIntoTabs(t *testing.T) {
	a, _ := newTestApp(t)
	one, two := openLocal(t, a), openLocal(t, a) // two splits one's tab
	if len(a.ws.Tabs) != 1 || len(a.ws.Tabs[0].Panes()) != 2 {
		t.Fatalf("tabs %d", len(a.ws.Tabs))
	}
	s2 := a.conns[two].s
	if !a.paneToNewTab(two) || len(a.ws.Tabs) != 2 {
		t.Fatalf("split off: tabs %d", len(a.ws.Tabs))
	}
	if a.ws.ActiveTab().Focused().ID != two || a.focusReq != two || a.conns[two].s != s2 {
		t.Fatal("split-off pane not shown with its session")
	}
	if a.paneToNewTab(one) {
		t.Fatal("split off a lone pane")
	}
	// Back in one tab, then separated.
	if !a.ws.Move(two, a.ws.Tabs[0].Root.ID, layout.Bottom) || len(a.ws.Tabs) != 1 {
		t.Fatal("regroup")
	}
	tab := a.ws.Tabs[0].ID
	if !a.separateTab(tab) || len(a.ws.Tabs) != 2 {
		t.Fatalf("separate: tabs %d", len(a.ws.Tabs))
	}
	if a.conns[one] == nil || a.conns[two].s != s2 {
		t.Fatal("sessions not kept")
	}
	if a.separateTab(tab) || a.separateTab(-1) {
		t.Fatal("separated a lone pane or a missing tab")
	}
}

// The tabs earlier builds saved for windows of their own open in the window,
// after its own, which stays the one shown; a damaged window list blocks the
// layout.
func TestLayoutWindowsRestore(t *testing.T) {
	saved := func(t *testing.T, tabs string) *App {
		t.Helper()
		dir := t.TempDir()
		rememberLayoutIn(t, dir)
		raw := []byte(`{"version":1,"tabs":[` + tabs + `],
			"windows":[{"key":"window-3","active":1,"tabs":[
				{"focus":2,"root":{"id":2,"kind":"tmux"}},
				{"focus":3,"root":{"id":3,"kind":"monitor"}}]}]}`)
		if err := os.WriteFile(filepath.Join(dir, "layout.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		a, _ := appIn(t, dir, nil)
		if a.layoutBlocked {
			t.Fatal("blocked")
		}
		return a
	}
	a := saved(t, `{"focus":1,"root":{"id":1,"kind":"usage"}}`)
	if len(a.ws.Tabs) != 3 || a.ws.Active != 0 || a.ws.Tabs[1].Root.Item.Kind != layout.Tmux {
		t.Fatalf("tabs %d active %d", len(a.ws.Tabs), a.ws.Active)
	}
	if snap := a.layoutSnapshot(); len(snap.Windows) != 0 || len(snap.Tabs) != 3 {
		t.Fatalf("saved %d windows, %d tabs", len(snap.Windows), len(snap.Tabs))
	}
	if a := saved(t, ``); len(a.ws.Tabs) != 2 || a.ws.Active != 0 {
		t.Fatalf("no main tabs: tabs %d active %d", len(a.ws.Tabs), a.ws.Active)
	}
	for _, bad := range []layoutSnap{
		{Version: 1, Windows: []windowSnap{{Key: "main"}}},
		{Version: 1, Windows: []windowSnap{{Key: "window-2"}, {Key: "window-2"}}},
		{Version: 1, Tabs: []tabSnap{{Root: &nodeSnap{ID: 1, Kind: "logs"}}}, Windows: []windowSnap{{Key: "window-2", Tabs: []tabSnap{{Root: &nodeSnap{ID: 1, Kind: "history"}}}}}},
	} {
		if validLayout(bad) {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
