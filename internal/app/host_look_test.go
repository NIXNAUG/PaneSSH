package app

import (
	"strings"
	"testing"
	"time"

	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// TestPrivacyMode masks the addresses the app shows, from the switch of
// the general settings, and keeps the setting.
func TestPrivacyMode(t *testing.T) {
	a, tt := newTestApp(t)
	m := locales.In("en")
	if _, err := a.Store().Add(assets.Host{Address: "198.51.100.55", User: "root"}); err != nil {
		t.Fatal(err)
	}
	shows := func(s string) bool {
		a.shellGo(shellMetricsTab)
		tt.Frame()
		return tt.HasText(s)
	}
	turn := func() {
		a.openSettings(prefGeneral)
		tt.Frame()
		clickControl(t, tt, m.PrivacyMode())
		tt.Frame()
	}
	if !shows("198.51.100.55") {
		t.Fatalf("no address in %q", tt.Texts())
	}
	turn()
	if !a.settings.Privacy || shows("198.51.100.55") || !shows("1**.**.***.*5") {
		t.Errorf("address not masked: %q", tt.Texts())
	}
	turn()
	if a.settings.Privacy || !shows("198.51.100.55") {
		t.Errorf("privacy mode not off: %q", tt.Texts())
	}
}

// TestGroups makes a group from a server's menu, which parts the pages by
// it, renames it from its heading and deletes it, the servers staying.
func TestGroups(t *testing.T) {
	a, tt := newTestApp(t)
	m := locales.In("en")
	h := savedHost(t, a, "web", "10.0.0.5")
	savedHost(t, a, "db", "10.0.0.6")
	tt.Frame()
	if tt.HasText(m.Ungrouped()) {
		t.Fatal("servers without a group are parted")
	}
	menu := func(on string, path ...string) {
		t.Helper()
		if err := tt.RightClick(on); err != nil {
			t.Fatal(err)
		}
		if err := chooseMenu(a, tt, path...); err != nil {
			t.Fatalf("%v menu %q", err, menuOf(a))
		}
		tt.Frame()
	}
	menu("web", m.MoveToGroup(), m.NewGroupEllipsis())
	if a.group == nil || !tt.HasText("New group") {
		t.Fatalf("no group sheet in %q", tt.Texts())
	}
	a.group.name = "Prod"
	if !a.SaveGroup(m) {
		t.Fatalf("not saved: %q", a.group.err)
	}
	if got, _ := a.Store().Get(h.ID); got.Group != "Prod" {
		t.Fatalf("the server is in %q", got.Group)
	}
	for _, page := range []int{shellMetricsTab, shellTerminalsTab, shellFilesTab} {
		a.shellGo(page)
		tt.Frame()
		prod, none := mustFind(t, tt, "Prod"), mustFind(t, tt, m.Ungrouped())
		row := func(name string) string {
			for _, x := range tt.Texts() { // the terminals page has the names over the rows too
				if page == shellTerminalsTab && strings.HasPrefix(x, name+" ") {
					return x
				}
			}
			return name
		}
		web, db := mustFind(t, tt, row("web")), mustFind(t, tt, row("db"))
		if !(prod.Y < web.Y && web.Y < none.Y && none.Y < db.Y) {
			t.Fatalf("page %d: Prod %v, web %v, ungrouped %v, db %v", page, prod, web, none, db)
		}
	}
	// The same name again is refused.
	a.openGroupForm("", "")
	a.group.name = "prod"
	if a.SaveGroup(m) || a.group.err != m.GroupTaken() {
		t.Errorf("taken name: err %q", a.group.err)
	}
	a.grouping, a.group = false, nil
	tt.Frame()

	menu("Prod", m.EditGroup())
	if a.group == nil || a.group.old != "Prod" {
		t.Fatal("no rename sheet")
	}
	a.group.name = "Live"
	if !a.SaveGroup(m) {
		t.Fatalf("not renamed: %q", a.group.err)
	}
	tt.Frame()
	if got, _ := a.Store().Get(h.ID); got.Group != "Live" || !tt.HasText("Live") || tt.HasText("Prod") {
		t.Fatalf("the server is in %q; texts %q", got.Group, tt.Texts())
	}

	// Deleted: the servers stay, without a group.
	menu("Live", m.DeleteGroup())
	if !tt.HasText(m.DeleteGroupConfirm("Live")) {
		t.Fatalf("no confirmation in %q", tt.Texts())
	}
	tt.Advance(time.Second)
	mustClick(t, tt, m.Delete())
	tt.Advance(time.Second)
	if got, _ := a.Store().Get(h.ID); got.Group != "" || len(a.Store().Groups()) != 0 || tt.HasText("Live") {
		t.Fatalf("the server is in %q, groups %q", got.Group, a.Store().Groups())
	}
}

// TestFavoritesFirst: a favorite is listed before the others, with a star.
func TestFavoritesFirst(t *testing.T) {
	a, tt := newTestApp(t)
	savedHost(t, a, "alpha", "10.0.0.5")
	z := savedHost(t, a, "zulu", "10.0.0.6")
	if names := labelsOf(a.shellHosts()); names != "alpha zulu" {
		t.Fatalf("listed %s", names)
	}
	tt.Frame()
	if err := tt.RightClick("zulu"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenu(a, tt, locales.In("en").Favorite()); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.Store().Get(z.ID); !got.Favorite || labelsOf(a.shellHosts()) != "zulu alpha" {
		t.Fatalf("favorite %v, listed %s", got.Favorite, labelsOf(a.shellHosts()))
	}
}

func labelsOf(hosts []assets.Host) string {
	var names []string
	for _, h := range hosts {
		names = append(names, h.Label())
	}
	return strings.Join(names, " ")
}

// TestHostAppearance sets a host's icon and color in the editor, and an
// emoji instead; a host without either looks the same in every run.
func TestHostAppearance(t *testing.T) {
	a, tt := newTestApp(t)
	m := locales.In("en")
	h, err := a.Store().Add(assets.Host{Name: "db", Address: "10.0.0.7", User: "root"})
	if err != nil {
		t.Fatal(err)
	}
	a.openEditor(&h)
	tt.Frame()
	mustClick(t, tt, "Database")
	mustClick(t, tt, "Purple")
	tt.Frame()
	if !a.SaveForm(m) {
		t.Fatalf("not saved: %q", a.form.err)
	}
	got, _ := a.Store().Get(h.ID)
	if got.Icon != assets.IconPrefix+"database" || got.Color != "purple" {
		t.Fatalf("saved icon %q, color %q", got.Icon, got.Color)
	}
	tok := theme.LightTokens()
	if ic, text := hostIcon(got); ic != icons.HostIcons[1].Icon || text != "" {
		t.Errorf("icon %v, text %q", ic, text)
	}
	if want, _ := tok.TintNamed("purple"); hostTint(tok, got) != want {
		t.Error("tint is not the one chosen")
	}

	// An emoji instead, typed.
	a.openEditor(&got)
	tt.Frame()
	tt.Advance(kit.FocusHoldFor) // the name field lets the keyboard go
	tt.Frame()
	mustClick(t, tt, "Emoji or text")
	tt.Type("🚀")
	tt.Frame()
	tt.Frame()
	if a.form.icon != "🚀" {
		t.Fatalf("form icon %q", a.form.icon)
	}
	mustClick(t, tt, "Automatic color")
	if !a.SaveForm(m) {
		t.Fatalf("not saved: %q", a.form.err)
	}
	got, _ = a.Store().Get(h.ID)
	if ic, text := hostIcon(got); ic != nil || text != "🚀" || got.Color != "" {
		t.Errorf("icon %v, text %q, color %q", ic, text, got.Color)
	}
	tt.Frame()
	if !tt.HasText("🚀") {
		t.Errorf("no emoji in the sidebar: %q", tt.Texts())
	}

	// Automatic: from the address, whatever the name or ID.
	one := assets.Host{ID: "a", Name: "x", Address: "192.168.1.20"}
	two := assets.Host{ID: "b", Name: "y", Address: "192.168.1.20"}
	ic1, _ := hostIcon(one)
	ic2, _ := hostIcon(two)
	if ic1 != ic2 || hostTint(tok, one) != hostTint(tok, two) {
		t.Error("one address, two looks")
	}
}

// TestLocalTerminal opens a shell on this computer from the status bar,
// splits it, and offers no files for it but an assistant that types
// into it.
func TestLocalTerminal(t *testing.T) {
	a, tt := newTestApp(t)
	if _, err := a.OpenLocalTerminal(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	cn := a.focused()
	if cn == nil || !isLocal(cn.host.ID) || cn.kind != layout.Terminal {
		t.Fatalf("no local terminal: %v", a.ws.Items())
	}
	waitForIn(t, tt, slowWait, "shell", func() bool { return cn.s.Status().State == session.Connected })
	if !tt.HasText(cn.host.Label()) {
		t.Errorf("no title in %q", tt.Texts())
	}
	a.SplitFocused(layout.Right)
	tt.Frame()
	tab := a.ws.ActiveTab()
	if tab.Count(layout.Terminal) != 2 || !isLocal(a.focused().host.ID) {
		t.Fatalf("split: %v", a.ws.Items())
	}
	if tt.HasText("Open Files for This Host") {
		t.Error("a button for the files of this computer's terminal")
	}
	a.OpenFilesBeside()
	a.OpenAIBeside()
	tt.Frame()
	if tab.Count(layout.Files) != 0 || tab.Count(layout.AI) != 1 {
		t.Errorf("files, or no assistant, on this computer: %v", a.ws.Items())
	}
	if _, err := a.OpenFiles(localID, openAt{}); err != errLocalTerminalOnly {
		t.Errorf("open files: %v", err)
	}

	// Another, with a tab open: under the focused pane, in its tab.
	above := a.focused()
	tabs := len(a.ws.Tabs)
	if _, err := a.OpenLocalTerminal(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	below := a.focused()
	if len(a.ws.Tabs) != tabs || tab.Count(layout.Terminal) != 3 || below == above {
		t.Fatalf("not split in the tab: %d tabs, %v", len(a.ws.Tabs), a.ws.Items())
	}
	if r1, r2 := a.paneBounds[above.id], a.paneBounds[below.id]; r2.Y <= r1.Y+r1.H/2 || r2.X != r1.X {
		t.Errorf("new pane at %v, not under %v", r2, r1)
	}
}
