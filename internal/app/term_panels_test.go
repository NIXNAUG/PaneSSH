package app

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/ui/keymap"
	"panessh/locales"
)

// TestSettingsNav: the More page leads to every page of the settings, whose
// Back returns to it, and a page opened over the work goes back there.
func TestSettingsNav(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1200, 2400)
	m := locales.In("en")
	mustClick(t, tt, m.ShellMore())
	tt.Frame()
	for _, g := range prefGroups(m) {
		if g.hidden {
			continue
		}
		for _, it := range g.items {
			// The last of the name: the pages of the top bar come first.
			at, ok := ui.Rect{}, false
			for _, x := range tt.AccessAll() {
				if x.Name == it.title && x.Role == ui.RoleButton {
					at, ok = x.Bounds, true
				}
			}
			if !ok {
				t.Fatalf("no %q on the More page: %q", it.title, tt.Texts())
			}
			tt.ClickAt(at.X+at.W/2, at.Y+at.H/2)
			tt.Frame()
			if a.page != pageSettings || a.prefNow() != it.page {
				t.Fatalf("page %v %q after %q", a.page, a.prefNow(), it.title)
			}
			mustClick(t, tt, m.Back())
			tt.Frame()
			if a.page != pageWorkspace || a.shellTab != shellMoreTab {
				t.Fatalf("back from %q: page %v, tab %d", it.title, a.page, a.shellTab)
			}
		}
	}

	h := savedHost(t, a, "web", "10.0.0.5")
	a.shellTab, a.shellView, a.shellHost = shellTerminalsTab, shellViewServer, h.ID
	a.openSettings(prefTerminal)
	tt.Frame()
	mustClick(t, tt, m.Back())
	tt.Frame()
	if a.page != pageWorkspace || a.shellView != shellViewServer || a.shellHost != h.ID {
		t.Fatalf("back to page %v, view %v of %q", a.page, a.shellView, a.shellHost)
	}
}

func TestKeyCaps(t *testing.T) {
	for _, tc := range []struct {
		goos string
		mods ui.Modifiers
		key  ui.Key
		want []string
	}{
		{"darwin", ui.Super, ui.KeyK, []string{"⌘", "K"}},
		{"darwin", ui.Super | ui.Shift, ui.KeyA, []string{"⇧", "⌘", "A"}},
		{"linux", ui.Ctrl | ui.Shift, ui.KeyT, []string{"Ctrl", "Shift", "T"}},
		{"windows", ui.Ctrl, ui.KeyPeriod, []string{"Ctrl", "."}},
		{"darwin", ui.Super | ui.Alt, ui.Key7, []string{"⌥", "⌘", "7"}},
		{"linux", ui.Ctrl | ui.Shift, ui.KeyF11, []string{"Ctrl", "Shift", "F11"}},
		{"darwin", ui.Super, ui.KeyBracketLeft, []string{"⌘", "["}},
		{"windows", ui.Ctrl | ui.Shift, ui.KeySlash, []string{"Ctrl", "Shift", "/"}},
	} {
		if got := keymap.Caps(tc.goos, tc.mods, tc.key); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s %v %v: %q, want %q", tc.goos, tc.mods, tc.key, got, tc.want)
		}
	}
}

func TestAboutPage(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1600)
	var opened string
	a.p.OpenPath = func(p string) error { opened = p; return nil }
	a.openSettings(prefAbout)
	tt.Frame()
	mustClick(t, tt, "Open Data Folder")
	if opened != a.p.DataDir {
		t.Fatalf("opened %q", opened)
	}
}

// TestToolsBesideTerminal: the menu of a terminal's header opens the system
// monitor, then the server's details, at its right, one in the place of the
// other; the terminal keeps the keys, and each closes on its own.
func TestToolsBesideTerminal(t *testing.T) {
	ex := &frameExec{frames: linuxFrames(true)}
	srv := startMetricSrv(t, ex.run)
	a, tt := newTestApp(t)
	tt.SetSize(1400, 1400)
	cn := connected(t, a, tt, srv)
	tab := a.ws.ActiveTab()
	fromMore(t, tt, "System Monitor")
	if tab.Count(layout.Monitor) != 1 || a.focused() != cn {
		t.Fatalf("items %v, focused %v", tab.Items(), a.focused())
	}
	fromMore(t, tt, "Host Details")
	if tab.Count(layout.Monitor) != 0 || tab.Count(layout.HostInfo) != 1 || a.focused() != cn {
		t.Fatalf("items %v, focused %v", tab.Items(), a.focused())
	}
	a.ToggleTool(layout.HostInfo)
	tt.Frame()
	if tab.Count(layout.HostInfo) != 0 {
		t.Fatal("the server's details did not close")
	}

	mustClick(t, tt, "Open Files for This Host")
	if tab := a.ws.ActiveTab(); tab.Count(layout.Files) != 1 || tab.Count(layout.Terminal) != 1 {
		t.Fatalf("items %v", tab.Items())
	}
}

// TestMonitorMetricsOff: with the metrics off, the monitor leads to
// their settings instead of reading the host.
func TestMonitorMetricsOff(t *testing.T) {
	ex := &frameExec{frames: linuxFrames(false)}
	srv := startMetricSrv(t, ex.run)
	a, tt := newTestApp(t)
	s := a.Settings()
	s.MetricsEnabled = false
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	connected(t, a, tt, srv)
	a.ShowTool(layout.Monitor)
	tt.Frame()
	mustClick(t, tt, "Open Settings")
	if a.page != pageSettings || a.prefNow() != prefMonitoring {
		t.Fatalf("page %v %q", a.page, a.prefNow())
	}
	if ex.starts.Load() != 0 {
		t.Fatal("the monitor ran the metrics command while they are off")
	}
}

func TestFmtDur(t *testing.T) {
	m := locales.In("en")
	for d, want := range map[time.Duration]string{
		-time.Second:                     "0s",
		42 * time.Second:                 "42s",
		5*time.Minute + 3*time.Second:    "5m",
		2*time.Hour + 7*time.Minute:      "2h 7m",
		4*24*time.Hour + 2*time.Hour + 1: "4d 2h",
	} {
		if got := fmtDur(m, d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

// TestNoBannerText: a server that takes the connection and stays silent
// is told apart from one that cannot be reached.
func TestNoBannerText(t *testing.T) {
	err := fmt.Errorf("%w: %w", session.ErrNoBanner, context.DeadlineExceeded)
	h := assets.Host{Name: "aliyun", Address: "203.0.113.7", Port: 22}
	if got := errText(locales.In("en"), h, err); !strings.Contains(got, "aliyun accepted the connection") {
		t.Errorf("en: %q", got)
	}
}

// TestHostToolPanes: the panes on a server are one of each in the
// workspace: showing one already open keeps it, toggling it closes it.
func TestHostToolPanes(t *testing.T) {
	a, tt := newTestApp(t)
	for _, k := range []layout.Kind{layout.Monitor, layout.HostInfo, layout.Usage, layout.Tmux} {
		if !isTool(k) {
			t.Fatalf("%v is no tool pane", k)
		}
		a.ShowTool(k)
		tt.Frame()
		a.ShowTool(k) // once only
		tt.Frame()
		if tab := a.ws.ActiveTab(); tab.Count(k) != 1 {
			t.Fatalf("%v: items %v", k, tab.Items())
		}
	}
	a.ToggleTool(layout.Tmux)
	tt.Frame()
	if a.toolPane(layout.Tmux) != nil {
		t.Fatal("the pane did not close")
	}
}

// TestAssistantStaysBesideFiles: the top bar has the files and the assistant
// whatever is open. The assistant opens past the files where there is room
// for both, and in their place where there is not; beside them the terminal
// keeps its width, and takes the room back as they close. In a split they
// open for the terminal used last.
func TestAssistantStaysBesideFiles(t *testing.T) {
	ex := &frameExec{frames: linuxFrames(true)}
	srv := startMetricSrv(t, ex.run)
	a, tt := newTestApp(t)
	tt.SetSize(1600, 900)
	cn := connected(t, a, tt, srv)
	tab := a.ws.ActiveTab()
	kinds := func() (out []layout.Kind) {
		for _, p := range tab.Panes() {
			out = append(out, p.Item.Kind)
		}
		return out
	}
	want := func(when string, ks ...layout.Kind) {
		t.Helper()
		tt.Frame()
		tt.Frame()
		if !slices.Equal(kinds(), ks) {
			t.Fatalf("%s: panes %v, want %v", when, kinds(), ks)
		}
	}

	mustClick(t, tt, "Open Files for This Host")
	want("files opened", layout.Terminal, layout.Files)
	if main, _ := a.mainPane(tab); main == nil || main.Item.ID != cn.id {
		t.Fatalf("the header is about %v, not the terminal", main)
	}
	mustClick(t, tt, "AI Assistant")
	want("assistant opened", layout.Terminal, layout.Files, layout.AI)
	wide := func() float32 { return a.paneBounds[cn.id].W }
	if w := wide(); w < 1600-2*(sideWidth+2*paneGap)-10 {
		t.Errorf("the terminal is %v wide beside both", w)
	}
	tt.SetSize(1200, 900)
	mustClick(t, tt, "AI Assistant")
	want("assistant closed", layout.Terminal, layout.Files)
	mustClick(t, tt, "AI Assistant")
	want("assistant again", layout.Terminal, layout.Files, layout.AI)
	if w := wide(); w < terminalMin-2*paneGap {
		t.Errorf("the terminal is %v wide in a narrow window", w)
	}
	mustClick(t, tt, "AI Assistant")
	want("assistant closed again", layout.Terminal, layout.Files)
	if w := wide(); w < 1200-sideWidth-20 {
		t.Errorf("the terminal is %v wide with the assistant gone", w)
	}
	tt.SetSize(1600, 900)
	tt.Frame()
	var files ui.Rect
	for _, x := range tt.AccessAll() {
		if x.Role == ui.RoleButton && x.Name == "Files" {
			files = x.Bounds
		}
	}
	tt.ClickAt(files.X+files.W/2, files.Y+files.H/2)
	want("files closed", layout.Terminal)

	mustClick(t, tt, "AI Assistant")
	want("assistant alone", layout.Terminal, layout.AI)
	mustClick(t, tt, "Open Files for This Host")
	want("files after it", layout.Terminal, layout.Files, layout.AI)

	mustClick(t, tt, "AI Assistant")
	tt.Frame()
	tt.SetSize(760, 900)
	tt.Frame()
	mustClick(t, tt, "AI Assistant")
	want("no room for both", layout.Terminal, layout.AI)

	a.ToggleAI()
	tt.SetSize(1600, 900)
	tt.Frame()
	a.SplitFocused(layout.Right)
	want("split", layout.Terminal, layout.Terminal)
	mustClick(t, tt, "AI Assistant")
	want("assistant in a split", layout.Terminal, layout.Terminal, layout.AI)
	last := tab.Panes()[1]
	if tab.Focused().Kind != layout.AI {
		t.Fatalf("focused %v", tab.Focused().Kind)
	}
	if n, _ := a.barPane(tab); n != last {
		t.Error("the top bar left the terminal used last for another")
	}
}
