package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/ui/kit"
	"panessh/locales"
)

// twoTerminalTabs is an app with a terminal in each of two tabs, one and
// two, two the active one, on the page listing them.
func twoTerminalTabs(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a, tt := newTestApp(t)
	for _, name := range []string{"one", "two"} {
		h := savedHost(t, a, name, "127.0.0.1")
		cn, err := a.makeConn(h.ID, layout.Terminal, 0)
		if err != nil {
			t.Fatal(err)
		}
		a.ws.Open(cn.item())
		a.RenameTab(a.ws.ActiveTab().ID, name)
	}
	a.shellGo(shellTerminalsTab) // whose rows have the tabs' menus
	tt.Frame()
	tt.Frame()
	return a, tt
}

func TestTabMenuSplitIntoCurrentTab(t *testing.T) {
	m := locales.In("en")
	rightLabel := m.SplitIntoCurrentTabRight()
	downLabel := m.SplitIntoCurrentTabDown()

	for _, tc := range []struct {
		name  string
		label string
		axis  layout.Axis
	}{
		{name: "right", label: rightLabel, axis: layout.Row},
		{name: "down", label: downLabel, axis: layout.Column},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := twoTerminalTabs(t)
			first, second := a.ws.Tabs[0], a.ws.Tabs[1]
			source, target := first.Focused().ID, second.Focused().ID
			if err := tt.RightClick("Terminal one"); err != nil {
				t.Fatal(err)
			}
			if err := chooseMenu(a, tt, tc.label); err != nil {
				t.Fatalf("%v: %q", err, menuOf(a))
			}
			waitFor(t, tt, "merged into active tab", func() bool { return len(a.ws.Tabs) == 1 })
			tt.Frame()
			tt.Frame()
			tab := a.ws.ActiveTab()
			if tab != second || tab.Root.Leaf() || tab.Root.Axis != tc.axis ||
				tab.Root.A.Item.ID != target || tab.Root.B.Item.ID != source {
				t.Fatalf("merged layout: active=%q root=%+v", tab.Title, tab.Root)
			}
			if tab.Focused().ID != source || !tt.Focused("Terminal one") {
				t.Fatalf("focus after merge: focused=%d termFocused=%v", tab.Focused().ID, tt.Focused("Terminal one"))
			}
		})
	}

	entryDisabled := func(t *testing.T, entries []kit.MenuEntry, label string) bool {
		t.Helper()
		i := slices.IndexFunc(entries, func(e kit.MenuEntry) bool { return !e.Sep && e.Label == label })
		if i < 0 {
			t.Fatalf("missing %q in %q", label, menuLabels(entries))
		}
		return entries[i].Disabled
	}

	t.Run("disabled on active tab", func(t *testing.T) {
		a, _ := twoTerminalTabs(t)
		entries := a.tabEntries(m, 1) // active tab "two"
		if !entryDisabled(t, entries, rightLabel) || !entryDisabled(t, entries, downLabel) {
			t.Fatal("split-into-current entries must be disabled on active tab")
		}
	})

	t.Run("disabled on multi-pane inactive tab", func(t *testing.T) {
		a, tt := twoTerminalTabs(t)
		// Split tab 0 so it has 2 panes, then switch back to tab 1.
		a.ws.Active = 0
		h := savedHost(t, a, "three", "127.0.0.1")
		cn, err := a.makeConn(h.ID, layout.Terminal, 0)
		if err != nil {
			t.Fatal(err)
		}
		a.ws.SplitFocused(layout.Row, cn.item())
		a.ws.Active = 1
		tt.Frame()
		entries := a.tabEntries(m, 0)
		if !entryDisabled(t, entries, rightLabel) || !entryDisabled(t, entries, downLabel) {
			t.Fatal("split-into-current entries must be disabled on multi-pane tab")
		}
	})

	t.Run("disabled when pane does not fit active tab", func(t *testing.T) {
		a, tt := newTestApp(t)
		h1 := savedHost(t, a, "f1", "127.0.0.1")
		h2 := savedHost(t, a, "f2", "127.0.0.1")
		c1, err := a.makeConn(h1.ID, layout.AI, 0)
		if err != nil {
			t.Fatal(err)
		}
		c2, err := a.makeConn(h2.ID, layout.AI, 0)
		if err != nil {
			t.Fatal(err)
		}
		term, err := a.makeConn(h2.ID, layout.Terminal, 0)
		if err != nil {
			t.Fatal(err)
		}
		a.ws.Open(c1.item())
		a.ws.Open(term.item()) // the active tab has the assistant beside its terminal
		a.ws.SplitFocused(layout.Row, c2.item())
		tt.Frame()
		entries := a.tabEntries(m, 0)
		if !entryDisabled(t, entries, rightLabel) || !entryDisabled(t, entries, downLabel) {
			t.Fatal("split-into-current entries must be disabled when !a.fits")
		}
		if a.splitTabIntoCurrent(a.main, a.ws.Tabs[0].ID, layout.Right) {
			t.Fatal("splitTabIntoCurrent must reject incompatible pane")
		}
	})
}
