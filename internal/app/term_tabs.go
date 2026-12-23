package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// tabHost is the host of a tab: its focused pane's.
func (a *App) tabHost(t *layout.Tab) string {
	if cn := a.conns[t.Focused().ID]; cn != nil {
		return cn.host.ID
	}
	return ""
}

// tabEntries are the context menu of the i-th tab: closing it, or the tabs
// round it, others, on its host or on others.
func (a *App) tabEntries(m locales.Messages, i int) []kit.MenuEntry {
	n := len(a.ws.Tabs)
	if i >= n {
		return nil
	}
	host := a.tabHost(a.ws.Tabs[i])
	same, others := 0, 0
	for _, t := range a.ws.Tabs {
		if a.tabHost(t) == host {
			same++
		} else {
			others++
		}
	}
	closing := func(close func(j int, t *layout.Tab) bool) func() {
		return func() { a.closeTabs(close) }
	}
	t := a.ws.Tabs[i]
	cur := a.winState
	_, _, canSplitRight := a.splitTabTarget(t, layout.Right)
	_, _, canSplitDown := a.splitTabTarget(t, layout.Bottom)
	return append(append([]kit.MenuEntry{
		{Icon: icons.Rename, Label: m.RenameTabEllipsis(), Do: func() { a.openTabRename(t) }},
		{Icon: icons.Appearance, Label: m.TabColor(), Sub: a.tabColorEntries(m, t)},
		kit.MenuSep,
		{Icon: icons.Duplicate, Label: m.DuplicateSession(), Disabled: host == "", Do: func() { a.duplicateTab(m, t) }},
		{Icon: icons.Copy, Label: m.CopyHostIP(), Disabled: a.tabAddress(t) == "", Do: func() { a.copyTabAddress(t) }},
		kit.MenuSep,
		{Icon: icons.SplitRight, Label: m.SplitIntoCurrentTabRight(), Disabled: !canSplitRight, Do: func() {
			a.post(func() { a.splitTabIntoCurrent(cur, t.ID, layout.Right) })
		}},
		{Icon: icons.SplitDown, Label: m.SplitIntoCurrentTabDown(), Disabled: !canSplitDown, Do: func() {
			a.post(func() { a.splitTabIntoCurrent(cur, t.ID, layout.Bottom) })
		}},
	}, a.windowEntries(m, t.ID, 0)...), []kit.MenuEntry{
		kit.MenuSep,
		{Icon: icons.Close, Label: m.CloseTab(), Do: closing(func(j int, _ *layout.Tab) bool { return j == i })},
		{Label: m.CloseOtherTabs(), Disabled: n < 2, Do: closing(func(j int, _ *layout.Tab) bool { return j != i })},
		{Label: m.CloseTabsLeft(), Disabled: i == 0, Do: closing(func(j int, _ *layout.Tab) bool { return j < i })},
		{Label: m.CloseTabsRight(), Disabled: i == n-1, Do: closing(func(j int, _ *layout.Tab) bool { return j > i })},
		kit.MenuSep,
		{Icon: icons.Host, Label: m.CloseHostTabs(), Disabled: same == 0, Do: closing(func(_ int, t *layout.Tab) bool { return a.tabHost(t) == host })},
		{Label: m.CloseOtherHostTabs(), Disabled: others == 0, Do: closing(func(_ int, t *layout.Tab) bool { return a.tabHost(t) != host })},
		kit.MenuSep,
		{Icon: icons.Clear, Label: m.CloseAllTabs(), Danger: true, Do: closing(func(int, *layout.Tab) bool { return true })},
	}...)
}

// splitTabTarget reports whether single-pane tab t can merge into the active
// tab of the current window on edge, returning its item ID and target node.
func (a *App) splitTabTarget(t *layout.Tab, edge layout.Edge) (int, *layout.Node, bool) {
	if a.page != pageWorkspace || t == nil {
		return 0, nil, false
	}
	active := a.ws.ActiveTab()
	if active == nil || active == t || len(t.Panes()) != 1 {
		return 0, nil, false
	}
	src := t.Focused().ID
	dst := active.Pane(active.Focus)
	if src == 0 || dst == nil || !a.fits(src, dst, edge) {
		return 0, nil, false
	}
	return src, dst, true
}

// splitTabIntoCurrent merges single-pane tab tabID into window w's active tab
// on edge and focuses the moved pane.
func (a *App) splitTabIntoCurrent(w *winState, tabID int, edge layout.Edge) bool {
	if !slices.Contains(a.wins, w) {
		return false
	}
	defer a.enter(w)()
	idx := slices.IndexFunc(a.ws.Tabs, func(t *layout.Tab) bool { return t.ID == tabID })
	if idx < 0 {
		return false
	}
	src, dst, ok := a.splitTabTarget(a.ws.Tabs[idx], edge)
	if !ok || !a.ws.Move(src, dst.ID, edge) {
		return false
	}
	a.focusReq = src
	a.page = pageWorkspace
	a.shellShowContent(shellTerminalsTab)
	a.saveLayout()
	a.invalidate()
	return true
}

// tabColorEntries are the entries of tab t's color submenu: none, then
// each of the theme's tints, the one it has checked.
func (a *App) tabColorEntries(m locales.Messages, t *layout.Tab) []kit.MenuEntry {
	out := []kit.MenuEntry{{Label: m.TabColorNone(), Checked: t.Color == "", Do: func() { a.SetTabColor(t.ID, "") }}}
	names := colorNames(m)
	for i, key := range theme.TintNames {
		out = append(out, kit.MenuEntry{Swatch: key, Label: names[i], Checked: t.Color == key, Do: func() { a.SetTabColor(t.ID, key) }})
	}
	return out
}

// SetTabColor gives the tab of id the tint of name (theme.TintNames), or
// none for "" or a name it does not know.
func (a *App) SetTabColor(id int, name string) {
	if !slices.Contains(theme.TintNames, name) {
		name = ""
	}
	for _, t := range a.allTabs() {
		if t.ID == id {
			t.Color = name
		}
	}
}

// duplicateTab opens a new session on tab t's host in a new tab: a files
// pane for a files pane, a terminal for any other.
func (a *App) duplicateTab(m locales.Messages, t *layout.Tab) {
	cn := a.conns[t.Focused().ID]
	if cn == nil || cn.host.ID == "" || !slices.Contains(a.ws.Tabs, t) {
		return
	}
	kind := layout.Terminal
	if cn.kind == layout.Files {
		kind = layout.Files
	}
	if _, err := a.open(cn.host.ID, kind, openAt{}); err != nil {
		a.toastError(m.ErrGeneric(err.Error()))
	}
}

// tabAddress is the address of tab t's host, "" for a local terminal.
func (a *App) tabAddress(t *layout.Tab) string {
	cn := a.conns[t.Focused().ID]
	if cn == nil || cn.host.ID == "" || isLocal(cn.host.ID) {
		return ""
	}
	return a.liveHost(cn.host).Address
}

// copyTabAddress copies the address of tab t's host.
func (a *App) copyTabAddress(t *layout.Tab) {
	if addr := a.tabAddress(t); addr != "" {
		a.svc.WriteClipboard(addr)
		a.toast(func(m locales.Messages) ui.Toast { return ui.Toast{Title: m.Copied(), Type: "success"} })
	}
}

// closeTabs closes the tabs that close says to, by their place and tab.
func (a *App) closeTabs(close func(i int, t *layout.Tab) bool) {
	var items []layout.Item
	for i, t := range a.ws.Tabs {
		if close(i, t) {
			items = append(items, t.Items()...)
		}
	}
	a.closeItems(items)
}

// tabRenameForm is the tab rename sheet: the tab, by its ID, and the name
// typed.
type tabRenameForm struct {
	tab  int
	name string
}

func (a *App) openTabRename(t *layout.Tab) {
	a.tabRename, a.renaming = &tabRenameForm{tab: t.ID, name: t.Title}, true
}

// RenameTab names the tab of id for as long as it is open; "" gives it
// back its host's name.
func (a *App) RenameTab(id int, name string) {
	for _, t := range a.allTabs() {
		if t.ID == id {
			t.Title = strings.TrimSpace(name)
		}
	}
}

// saveTabRename names the sheet's tab and closes the sheet.
func (a *App) saveTabRename() {
	if f := a.tabRename; f != nil {
		a.RenameTab(f.tab, f.name)
	}
	a.renaming = false
}

func (a *App) tabRenameView(c *ui.Context, m locales.Messages) {
	f := a.tabRename
	if f == nil {
		return
	}
	tok := kit.Tokens(c)
	kit.Sheet(ui.Modal(c, &a.renaming, func() {
		ui.Column(c).Gap(18).Width(380).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				kit.Tile(c, icons.Rename, theme.Brand, 36)
				kit.SheetTitle(c, m.RenameTab())
			})
			ui.Form(c, func() {
				ui.Field(c, m.TabName(), func() {
					in := kit.TextInput(c.Key("tabname"), &f.name).Placeholder(m.TabNamePlaceholder()).AutoFocus()
					a.tabRenameHold.Apply(c, f, in)
					if in.Submitted() {
						a.saveTabRename()
					}
				})
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.Spacer(c)
				if kit.Pill(c, m.Cancel(), false, false, false) {
					a.renaming = false
				}
				if kit.Pill(c, m.Save(), true, false, false) {
					a.saveTabRename()
				}
			})
		})
	}), tok)
	if !a.renaming {
		a.tabRename = nil
	}
}
