package app

import (
	"testing"

	"panessh/internal/data/layout"
	"panessh/internal/ui/kit"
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

// With several sessions open, the window shows one at a time, whole: nothing
// over it lists them. The page of the terminals opens each.
func TestSessionsOpenFromTheirPage(t *testing.T) {
	a, tt := twoTerminalTabs(t)
	one, two := a.ws.Tabs[0], a.ws.Tabs[1]
	mustClick(t, tt, "Terminal two")
	tt.Frame()
	tt.Frame()
	if a.ws.ActiveTab() != two || a.shellView != shellViewContent {
		t.Fatalf("shown %q, view %d", a.ws.ActiveTab().Title, a.shellView)
	}
	if tt.HasText("one") {
		t.Error("the other session shows over this one")
	}
	a.shellGo(shellTerminalsTab)
	tt.Frame()
	mustClick(t, tt, "Terminal one")
	tt.Frame()
	if a.ws.ActiveTab() != one {
		t.Fatalf("shown %q", a.ws.ActiveTab().Title)
	}
	m := locales.In("en")
	labels := func(es []kit.MenuEntry) (out []string) {
		for _, e := range es {
			out = append(out, e.Label)
		}
		return out
	}
	cn := a.conns[one.Focused().ID]
	for _, e := range labels(a.splitEntries(one, one.Root, cn, m)) {
		if e == "New tab" || e == "New window" {
			t.Errorf("the split menu has %q", e)
		}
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
		b.restoreTabs([]tabSnap{{Root: tc.root}}, 0, map[int]*layout.Node{}, map[int]int{}, &skipped)
		if n := b.ws.Tabs[0].Count(layout.Files); n != tc.want || skipped {
			t.Errorf("restored %d files panes, skipped %v", n, skipped)
		}
	}
}
