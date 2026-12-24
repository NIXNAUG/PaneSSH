package app

import (
	"testing"

	"panessh/internal/data/layout"
	"panessh/locales"
)

// The Terminal tab opens the page a card of the metrics opens: of the server
// shown last, else of the only one. With several and none shown yet it shows
// them all.
func TestTerminalTabOpensServerPage(t *testing.T) {
	a, tt := newTestApp(t)
	web := savedHost(t, a, "web-01", "127.0.0.1")
	w := a.winState
	// Opening a server asks for its password, which the test does not give.
	click := func(label string) {
		t.Helper()
		mustClick(t, tt, label)
		tt.Frame()
		if a.prompt != nil {
			mustClick(t, tt, "Cancel")
			tt.Frame()
		}
	}
	on := func(what string, view shellView, tab int, host string) {
		t.Helper()
		if w.shellView != view || w.shellTab != tab || w.shellHost != host {
			t.Fatalf("%s: view %d of tab %d, host %q", what, w.shellView, w.shellTab, w.shellHost)
		}
	}

	a.shellGo(shellMetricsTab)
	tt.Frame()
	click("Terminal")
	on("one server", shellViewServer, shellTerminalsTab, web.ID)
	if tt.HasText("All servers") {
		t.Error("one server has a page of them all")
	}

	db := savedHost(t, a, "db-01", "127.0.0.1")
	w.lastServer = ""
	click("Metrics")
	click("Terminal")
	on("two servers, none shown", shellViewPage, shellTerminalsTab, "")
	click("db-01")
	on("chosen", shellViewServer, shellTerminalsTab, db.ID)
	click("Metrics")
	click("Terminal")
	on("shown last", shellViewServer, shellTerminalsTab, db.ID)
	click("Back")
	on("back", shellViewPage, shellTerminalsTab, "")

	// Opened from the metrics, Back leads there.
	click("Metrics")
	click("web-01 " + web.Target())
	on("a card", shellViewServer, shellTerminalsTab, web.ID)
	click("Back")
	on("back to the metrics", shellViewPage, shellMetricsTab, "")

	click("Terminal")
	click("db-01")
	click("Metrics")
	if err := a.Store().Delete(db.ID); err != nil {
		t.Fatal(err)
	}
	click("Terminal")
	on("the last one gone", shellViewServer, shellTerminalsTab, web.ID)
}

// Two tabs show in a strip, which switches between them, moves and closes
// them.
func TestTabStrip(t *testing.T) {
	a, tt := newTestApp(t)
	h := savedHost(t, a, "box", "127.0.0.1")
	open := func(name string, kind layout.Kind) *layout.Tab {
		t.Helper()
		cn, err := a.makeConn(h.ID, kind, 0)
		if err != nil {
			t.Fatal(err)
		}
		tab := a.ws.Open(cn.item())
		tab.Title = name
		a.shellShowContent(shellTerminalsTab)
		return tab
	}
	m := locales.In("en")
	one := open("one", layout.Terminal)
	tt.Frame()
	if tt.HasText(m.CloseTab()) {
		t.Fatal("a strip for one tab")
	}
	files := open("files", layout.Files)
	tt.Frame()
	tt.Frame()
	mustClick(t, tt, "one")
	tt.Frame()
	if a.ws.ActiveTab() != one || a.shellTab != shellTerminalsTab {
		t.Fatalf("shown %q under tab %d", a.ws.ActiveTab().Title, a.shellTab)
	}
	mustClick(t, tt, "files")
	tt.Frame()
	if a.ws.ActiveTab() != files || a.shellTab != shellFilesTab {
		t.Fatalf("shown %q under tab %d", a.ws.ActiveTab().Title, a.shellTab)
	}
	if err := tt.RightClick("one"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenu(a, tt, m.TabColor(), "Red"); err != nil || one.Color == "" {
		t.Errorf("tab menu: %v, color %q", err, one.Color)
	}
	from, to := mustFind(t, tt, "files"), mustFind(t, tt, "one")
	tt.Press(from.X+8, from.Y+from.H/2)
	tt.Move(from.X-20, from.Y+from.H/2)
	tt.Move(to.X+2, to.Y+to.H/2)
	tt.Release(to.X+2, to.Y+to.H/2)
	tt.Frame()
	tt.Frame()
	if a.ws.Tabs[0] != files {
		t.Errorf("not moved: %q first", a.ws.Tabs[0].Title)
	}
	mustClick(t, tt, m.CloseTab())
	tt.Frame()
	tt.Frame()
	if len(a.ws.Tabs) != 1 || a.ws.Tabs[0] != one {
		t.Errorf("%d tabs left", len(a.ws.Tabs))
	}
}

// Files open beside files. The files button has one pane beside a terminal;
// the split button adds more, and a saved tab of several comes back.
func TestFilesBesideFiles(t *testing.T) {
	a, tt := newTestApp(t)
	h := savedHost(t, a, "box", "127.0.0.1")
	cn, err := a.makeConn(h.ID, layout.Files, 0)
	if err != nil {
		t.Fatal(err)
	}
	cn.fs.remote.dir = "/srv"
	tab := a.ws.Open(cn.item())
	a.shellShowContent(shellFilesTab)
	tt.Frame()
	if n, _ := a.mainPane(tab); n == nil {
		t.Fatal("the files alone have a header")
	}
	a.openAnother(cn, layout.Files, openAt{pane: tab.Root.ID, edge: layout.Right})
	if tab.Count(layout.Files) != 2 || tab.Root.Ratio != 0.5 {
		t.Fatalf("%d files panes, split at %v", tab.Count(layout.Files), tab.Root.Ratio)
	}
	if c := a.conns[tab.Root.B.Item.ID]; c.fs.remote.dir != "/srv" {
		t.Errorf("opened on %q", c.fs.remote.dir)
	}
	if n, _ := a.mainPane(tab); n != nil {
		t.Error("two files panes share the top bar as their header")
	}
	if _, bar := a.barPane(tab); bar == nil || bar.id != tab.Focused().ID {
		t.Error("the top bar is not about the one focused")
	}
	a.settings.FilesDual = true
	if a.showsLocal(cn) {
		t.Error("this computer's files show beside each")
	}
	tt.Frame()

	term, err := a.makeConn(h.ID, layout.Terminal, 0)
	if err != nil {
		t.Fatal(err)
	}
	other := a.ws.Open(term.item())
	if !a.fits(term.id, tab.Root.A, layout.Right) {
		t.Error("a terminal does not fit beside two files panes")
	}
	for range 2 {
		if _, err := a.OpenFiles(h.ID, openAt{pane: other.Pane(other.Focus).ID, edge: layout.Right}); err != nil {
			t.Fatal(err)
		}
	}
	if n := other.Count(layout.Files); n != 1 {
		t.Errorf("%d files panes beside a terminal", n)
	}

	files := func(id int) *nodeSnap { return &nodeSnap{Kind: "files", Host: h.ID, ID: id} }
	two := &nodeSnap{Split: "row", Ratio: 0.5, A: files(1), B: files(2)}
	for _, tc := range []struct {
		root *nodeSnap
		want int
	}{{two, 2}, {&nodeSnap{Split: "row", Ratio: 0.5, A: &nodeSnap{Kind: "terminal", Host: h.ID, ID: 3}, B: two}, 2}} {
		b, _ := newTestApp(t)
		id := savedHost(t, b, "box", "127.0.0.1").ID
		var on func(n *nodeSnap)
		on = func(n *nodeSnap) {
			if n.Split == "" {
				n.Host = id
				return
			}
			on(n.A)
			on(n.B)
		}
		on(tc.root)
		skipped := false
		b.restoring = true
		b.restoreTabs(b.main, []tabSnap{{Root: tc.root}}, 0, map[int]*layout.Node{}, map[int]int{}, &skipped)
		if n := b.main.ws.Tabs[0].Count(layout.Files); n != tc.want || skipped {
			t.Errorf("restored %d files panes, skipped %v", n, skipped)
		}
	}
}
