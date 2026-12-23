package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/secret/keychain"
	"panessh/internal/term/termview"
	"panessh/internal/term/vt"
)

// TestTabOfNumber: the first eight numbers show their tab, the ninth the
// last, and a number past the tabs, or none, shows none.
func TestTabOfNumber(t *testing.T) {
	for _, tc := range []struct{ n, count, want int }{
		{1, 3, 0}, {3, 3, 2}, {4, 3, -1}, {8, 8, 7}, {8, 12, 7},
		{9, 1, 0}, {9, 3, 2}, {9, 12, 11},
		{1, 0, -1}, {9, 0, -1}, {0, 3, -1}, {10, 12, -1},
	} {
		if got := tabOfNumber(tc.n, tc.count); got != tc.want {
			t.Errorf("tab %d of %d: %d, want %d", tc.n, tc.count, got, tc.want)
		}
	}
}

// TestTabShortcuts: appMods with 1 to 9 are the app's, recordable like
// any other, and run by their action; Ctrl with a digit alone still
// reaches the shell as the control character it types.
func TestTabShortcuts(t *testing.T) {
	for n := 1; n <= tabJumps; n++ {
		id := actTab + string(rune('0'+n))
		if tabNumber(id) != n {
			t.Errorf("%s: number %d", id, tabNumber(id))
		}
		if !isAppShortcut(nil, ui.Key0+ui.Key(n), appMods) {
			t.Errorf("%s: its default does not reach the app", id)
		}
	}
	for _, id := range []string{actTab, actTab + "0", actTab + "10", actNewTab} {
		if tabNumber(id) != 0 {
			t.Errorf("%s is not a tab action", id)
		}
	}
	if isAppShortcut(nil, ui.Key2, ui.Ctrl) {
		t.Error("Ctrl+2 must stay the shell's")
	}
	if b, ok := termview.EncodeKey(ui.Key2, ui.Ctrl, vt.Modes{}); !ok || string(b) != "\x00" {
		t.Errorf("Ctrl+2 sends %q", b)
	}

	a, _ := newTestApp(t)
	h := savedHost(t, a, "saved", "127.0.0.1")
	for range 4 {
		cn, err := a.makeConn(h.ID, layout.Terminal, 0)
		if err != nil {
			t.Fatal(err)
		}
		a.ws.Open(cn.item())
	}
	a.page = pageSettings
	a.runAction(actTab + "2")
	if a.ws.Active != 1 || a.page != pageWorkspace || a.focusReq != a.ws.Tabs[1].Focused().ID {
		t.Fatalf("tab 2: active %d, page %v", a.ws.Active, a.page)
	}
	a.runAction(actTab + "9")
	if a.ws.Active != 3 {
		t.Fatalf("last tab: active %d", a.ws.Active)
	}
	a.runAction(actTab + "6")
	if a.ws.Active != 3 {
		t.Fatalf("a tab past the last moved to %d", a.ws.Active)
	}

	// A recorded Alt and digit runs as the terminal gets it, which takes
	// the key: Windows sounds its alert for an Alt and a character no
	// one took. The others go by.
	a.settings.Shortcuts = map[string]string{actTab + "1": "alt+1"}
	alt := func(k ui.Key, mods ui.Modifiers) ui.InputEvent {
		return ui.InputEvent{Kind: ui.InputKeyDown, Key: k, Mods: mods}
	}
	if !a.altTabKey(alt(ui.Key1, ui.Alt)) || a.ws.Active != 0 {
		t.Fatalf("recorded Alt+1: active %d", a.ws.Active)
	}
	for _, ev := range []ui.InputEvent{alt(ui.Key2, ui.Alt), alt(ui.Key1, ui.Alt|ui.Shift), alt(ui.Key1, appMods), {Kind: ui.InputKeyUp, Key: ui.Key1, Mods: ui.Alt}} {
		if a.altTabKey(ev) {
			t.Errorf("%v %v %v: taken", ev.Kind, ev.Mods, ev.Key)
		}
	}
	a.settings.Shortcuts = map[string]string{actQuickConnect: "alt+1"}
	if a.altTabKey(alt(ui.Key1, ui.Alt)) {
		t.Error("only a tab's shortcut may be Alt and a digit alone")
	}
}

// TestLayoutTabColorRoundTrip: a tab's color is saved with the layout and
// comes back with it; one the app does not know does not.
func TestLayoutTabColorRoundTrip(t *testing.T) {
	dir, backend := t.TempDir(), keychain.NewMemory()
	rememberLayoutIn(t, dir)
	a, _ := appIn(t, dir, backend)
	h := savedHost(t, a, "saved", "127.0.0.1")
	for range 3 {
		cn, err := a.makeConn(h.ID, layout.Terminal, 0)
		if err != nil {
			t.Fatal(err)
		}
		a.ws.Open(cn.item())
	}
	a.SetTabColor(a.ws.Tabs[0].ID, "teal")
	a.SetTabColor(a.ws.Tabs[1].ID, "chartreuse")
	if a.ws.Tabs[1].Color != "" {
		t.Fatalf("unknown color kept: %q", a.ws.Tabs[1].Color)
	}
	a.SetTabColor(a.ws.Tabs[2].ID, "red")
	a.Close()

	path := filepath.Join(dir, "layout.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"color": "teal"`) || strings.Count(string(raw), `"color"`) != 2 {
		t.Fatalf("colors not saved: %s", raw)
	}
	// A file edited to a color the app does not know.
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), `"red"`, `"chartreuse"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	again, _ := appIn(t, dir, backend)
	if len(again.ws.Tabs) != 3 {
		t.Fatalf("%d tabs", len(again.ws.Tabs))
	}
	for i, want := range []string{"teal", "", ""} {
		if got := again.ws.Tabs[i].Color; got != want {
			t.Errorf("tab %d: color %q, want %q", i, got, want)
		}
	}
}
