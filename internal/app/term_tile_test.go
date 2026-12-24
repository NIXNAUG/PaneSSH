package app

import (
	"fmt"
	"testing"

	"panessh/internal/data/layout"
	"panessh/internal/ui/kit"
	"panessh/locales"
)

// view writes what a tab shows: t, f and a for terminals, files and the
// assistant, columns with | and rows with /.
func (a *App) viewOf(n *layout.Node) string {
	if n.Leaf() {
		return map[layout.Kind]string{layout.Terminal: "t", layout.Files: "f", layout.AI: "a"}[n.Item.Kind] + a.conns[n.Item.ID].host.Name
	}
	sep := "|"
	if n.Axis == layout.Column {
		sep = "/"
	}
	return "(" + a.viewOf(n.A) + sep + a.viewOf(n.B) + ")"
}

func entry(t *testing.T, es []kit.MenuEntry, labels ...string) kit.MenuEntry {
	t.Helper()
	for _, e := range es {
		if e.Label == labels[0] {
			if len(labels) > 1 {
				return entry(t, e.Sub, labels[1:]...)
			}
			return e
		}
	}
	t.Fatalf("no %q in %v", labels[0], func() (out []string) {
		for _, e := range es {
			out = append(out, e.Label)
		}
		return
	}())
	return kit.MenuEntry{}
}

// TestSplitView: the split button fills one view with terminals and files of
// several servers, laid out as a grid that stays even as they close.
func TestSplitView(t *testing.T) {
	a, tt := newTestApp(t)
	m := locales.In("en")
	one, two := savedHost(t, a, "1", "127.0.0.1"), savedHost(t, a, "2", "127.0.0.1")
	cn, err := a.makeConn(one.ID, layout.Terminal, 0)
	if err != nil {
		t.Fatal(err)
	}
	tab := a.ws.Open(cn.item())
	a.shellShowContent(shellTerminalsTab)
	tt.Frame()
	if n, _ := a.mainPane(tab); n == nil {
		t.Fatal("one terminal has the top bar as its header")
	}
	choose := func(want string, labels ...string) {
		t.Helper()
		n, bar := a.barPane(tab)
		entry(t, a.splitEntries(tab, n, bar, m), labels...).Do()
		tt.Frame()
		tt.Frame()
		if got := a.viewOf(tab.Root); got != want {
			t.Fatalf("after %q: %s, want %s", labels, got, want)
		}
		if a.ws.ActiveTab() != tab || len(a.ws.Tabs) != 1 {
			t.Fatalf("after %q: %d tabs", labels, len(a.ws.Tabs))
		}
	}
	choose("(t1|f1)", m.AddFiles())
	choose("(t1|(f1/t1))", m.AddTerminal())
	choose("((t1/f2)|(f1/t1))", m.OtherServers(), "2 · "+m.Sftp())
	if n, _ := a.mainPane(tab); n != nil {
		t.Error("the panes of a grid have no headers")
	}
	if one, two := a.conns[tab.Root.B.A.Item.ID], a.conns[tab.Root.A.B.Item.ID]; one.fs.noFollow || two.kind != layout.Files {
		t.Error("the first files do not follow the terminal")
	}
	if tab.Focused().Kind != layout.Files {
		t.Error("the pane added has no focus")
	}
	// The pane focused tells the server of the next one.
	choose("((t1/f2)|((f1/t1)|t2))", m.AddTerminal())
	if r := tab.Root.Ratio; r < 0.33 || r > 0.34 {
		t.Errorf("the first of three columns has %v", r)
	}

	// The assistant stands beside the grid, not in it.
	a.ToggleAI()
	tt.Frame()
	if got := a.viewOf(tab.Root); got != "(((t1/f2)|((f1/t1)|t2))|a2)" {
		t.Errorf("with the assistant: %s", got)
	}
	a.ToggleAI()
	tt.Frame()

	choose("((t1/f2)|((f1/t1)|(t2/f1)))", m.AddFiles())
	if c := a.conns[tab.Focused().ID]; !c.fs.noFollow {
		t.Error("the third files follow the terminal as well")
	}
	a.CloseSession(tab.Focused().ID)
	tt.Frame()

	last := tab.Root.B.B.Item.ID
	a.CloseSession(last)
	tt.Frame()
	if got := a.viewOf(tab.Root); got != "((t1/f2)|(f1/t1))" || tab.Root.Ratio != 0.5 {
		t.Errorf("after closing one: %s at %v", got, tab.Root.Ratio)
	}

	// The user's own sizes stay as they are.
	*a.ratio(tab.Root) = 70
	tt.Frame()
	a.CloseSession(tab.Root.B.B.Item.ID)
	tt.Frame()
	if got := fmt.Sprintf("%s %.1f", a.viewOf(tab.Root), tab.Root.Ratio); got != "((t1/f2)|f1) 0.7" {
		t.Errorf("after closing one of a view resized: %s", got)
	}
	entry(t, a.splitEntries(tab, tab.Root.B, a.conns[tab.Root.B.Item.ID], m), m.TilePanes()).Do()
	if tab.Root.Ratio != 0.5 {
		t.Errorf("arranged at %v", tab.Root.Ratio)
	}
	_ = two
}
