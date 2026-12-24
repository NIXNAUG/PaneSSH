package app

import (
	"slices"
	"time"

	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/locales"
)

// Several terminals and files in one view: the split button of the top bar
// adds another beside those of the tab, of any server, and lays them all
// out as a grid (layout.Tile). The assistant and the tools keep to the right
// of it.

const (
	// tileMin is how narrow a column of the grid may get for another one,
	// and tileThree how wide the view is for three panes to stand side by
	// side.
	tileMin   = 380
	tileThree = 1650
)

// offGrid tells the panes that are no part of a grid.
func offGrid(k layout.Kind) bool { return k == layout.AI || isTool(k) }

// tileColumns gives how many columns a number of panes takes in tab t.
func (a *App) tileColumns(t *layout.Tab) func(n int) int {
	w := a.rowWidth(t.Root, 0)
	for _, p := range t.Panes() {
		if offGrid(p.Item.Kind) {
			w -= a.paneBounds[p.Item.ID].W
		}
	}
	if w <= 0 {
		w = 2 * tileMin
	}
	return func(n int) int {
		k := 1
		for k*k < n {
			k++
		}
		if n == 3 && w >= tileThree {
			k = 3
		}
		return min(k, max(int(w/tileMin), 1))
	}
}

// tileTab lays tab t out as a grid.
func (a *App) tileTab(t *layout.Tab) {
	a.keepSides(t)
	a.ws.Tile(t, a.tileColumns(t), offGrid)
	a.fitSides(t)
}

// addTile adds item, of a pane just made or of another one, to tab t's grid.
func (a *App) addTile(t *layout.Tab, item layout.Item) {
	a.keepSides(t)
	a.ws.AddTile(t, item, a.tileColumns(t), offGrid)
	a.ws.Activate(item.ID)
	a.fitSides(t)
}

// tiledTab is the tab of pane c when it is a grid that the panes beside it
// keep out of: when c is one of those.
func (a *App) tiledTab(c *conn) *layout.Tab {
	if t, _ := a.ws.Locate(c.id); t != nil && t.Tiled && offGrid(c.kind) {
		return t
	}
	return nil
}

func (a *App) keepSides(t *layout.Tab) {
	for _, p := range t.Panes() {
		if c := a.conns[p.Item.ID]; c != nil && offGrid(c.kind) {
			a.keepSideWidth(c)
		}
	}
}

// fitSides gives the panes beside tab t's grid the width the user gave them.
func (a *App) fitSides(t *layout.Tab) {
	w := a.rowWidth(t.Root, 0)
	for n := t.Root; w > 0 && !n.Leaf() && n.Axis == layout.Row && n.B.Leaf() && offGrid(n.B.Item.Kind); n = n.A {
		side := a.sideWidths[n.B.Item.Kind]
		if side == 0 {
			side = sideWidth
		}
		n.Ratio = 1 - min(max((side+paneGap)/w, 0.15), 0.5)
		w *= n.Ratio
	}
}

// oneFollows has the files panes of tab t but its first stay where they are,
// rather than all go where the terminal goes.
func (a *App) oneFollows(t *layout.Tab) {
	var first *conn
	var files []*conn
	for _, p := range t.Panes() {
		if c := a.conns[p.Item.ID]; c != nil && c.fs != nil {
			files = append(files, c)
			if first == nil || c.id < first.id {
				first = c
			}
		}
	}
	for _, c := range files {
		c.fs.noFollow = c.fs.noFollow || c != first
	}
}

// splitEntries are the menu of the split button: what it adds to the view of
// tab t, on the server of pane n, cn, or on another; and, for what is not to
// be in this view, a tab or a window of its own.
func (a *App) splitEntries(t *layout.Tab, n *layout.Node, cn *conn, m locales.Messages) []kit.MenuEntry {
	if p := t.Pane(t.Focus); p != nil && !offGrid(p.Item.Kind) && a.conns[p.Item.ID] != nil {
		n, cn = p, a.conns[p.Item.ID] // the one the user is at
	}
	add, noFiles := openAt{pane: n.ID, tile: true}, !remoteOnly(cn)
	out := []kit.MenuEntry{
		{Icon: icons.Terminal, Label: m.AddTerminal(), Do: func() { a.openAnother(cn, layout.Terminal, add) }},
		{Icon: icons.Folder, Label: m.AddFiles(), Disabled: noFiles, Do: func() { a.openAnother(cn, layout.Files, add) }},
	}
	if sessions := a.tileSessions(t, cn, m, add); len(sessions) > 0 {
		out = append(out, kit.MenuEntry{Icon: icons.Tmux, Label: m.AddTmux(), Sub: sessions})
	}
	var others []kit.MenuEntry
	for _, h := range a.sortedHosts("") {
		if h.ID == cn.host.ID {
			continue
		}
		label := a.shellHostLabel(h)
		others = append(others, kit.MenuEntry{Icon: icons.Terminal, Label: label + " · " + m.Terminal(), Do: func() { a.openTile(h.ID, layout.Terminal, add) }})
		if !isLocal(h.ID) {
			others = append(others, kit.MenuEntry{Icon: icons.Folder, Label: label + " · " + m.Sftp(), Do: func() { a.openTile(h.ID, layout.Files, add) }})
		}
	}
	if len(others) > 0 {
		out = append(out, kit.MenuEntry{Icon: icons.Host, Label: m.OtherServers(), Sub: others})
	}
	focus := func(do func()) func() {
		return func() {
			t.Focus = n.ID
			do()
		}
	}
	return append(out, kit.MenuSep,
		a.bound(actSplitRight, kit.MenuEntry{Icon: icons.SplitRight, Label: m.SplitRight(), Do: focus(func() { a.SplitFocused(layout.Right) })}),
		a.bound(actSplitDown, kit.MenuEntry{Icon: icons.SplitDown, Label: m.SplitDown(), Do: focus(func() { a.SplitFocused(layout.Bottom) })}),
		kit.MenuEntry{Icon: icons.CardStyle, Label: m.TilePanes(), Disabled: len(t.Panes()) < 2, Do: func() { a.tileTab(t); a.saveLayout() }},
		kit.MenuEntry{Icon: icons.OpenInTab, Label: m.SeparateIntoTabs(), Disabled: len(t.Panes()) < 2, Do: func() {
			a.post(func() { a.separateTab(t.ID) })
		}})
}

func (a *App) openTile(hostID string, kind layout.Kind, at openAt) {
	if _, err := a.open(hostID, kind, at); err != nil {
		a.shellError(err)
	}
}

// tileSessions are the tmux sessions to add to the view of tab t: those of
// the servers connected that it does not show yet, cn's server first.
func (a *App) tileSessions(t *layout.Tab, cn *conn, m locales.Messages, at openAt) []kit.MenuEntry {
	var out []kit.MenuEntry
	hosts := a.sortedHosts("")
	slices.SortStableFunc(hosts, func(x, y assets.Host) int {
		if here := cn.host.ID; (x.ID == here) != (y.ID == here) {
			if x.ID == here {
				return -1
			}
			return 1
		}
		return 0
	})
	for _, h := range hosts {
		w := a.watches[h.ID]
		if w == nil || !w.connected() {
			continue
		}
		for _, s := range runningFirst(w.info.Sessions) {
			open := a.tmuxPane(h.ID, s)
			if open != nil {
				if in, _ := a.ws.Locate(open.id); in == t {
					continue
				}
			}
			label := a.pv(s.Name)
			if h.ID != cn.host.ID {
				label += " · " + a.shellHostLabel(h)
			}
			note := ""
			if !s.Idle() {
				note = s.Command
			}
			out = append(out, kit.MenuEntry{Icon: icons.Tmux, Label: label, InlineNote: note, Do: func() { a.tileTmux(t, h.ID, s, open, at) }})
		}
	}
	return out
}

// tileTmux adds tmux session s of server hostID to the view of tab t: the
// terminal open in it already, else a new one.
func (a *App) tileTmux(t *layout.Tab, hostID string, s session.TmuxSession, open *conn, at openAt) {
	if open != nil && a.conns[open.id] == open {
		if in, _ := a.ws.Locate(open.id); in != nil {
			a.addTile(t, open.item())
			a.showPane(open)
			a.saveLayout()
			return
		}
	}
	c, err := a.makeConn(hostID, layout.Terminal, 0)
	if err != nil {
		a.shellError(err)
		return
	}
	if c.start != nil {
		c.start.mark = markOf(s, time.Now())
	}
	a.place(c, at)
}

// openAnother opens a terminal, or files, on the server of pane cn: the
// files on the folder cn is in.
func (a *App) openAnother(cn *conn, kind layout.Kind, at openAt) {
	dir := ""
	if kind == layout.Files {
		if cn.fs != nil {
			dir = cn.fs.remote.dir
		} else if d, in, _ := a.tmuxDir(cn, time.Now()); in {
			dir = d
		} else {
			dir = cn.cwd
		}
	}
	id, err := a.open(cn.host.ID, kind, at)
	if err != nil {
		a.shellError(err)
		return
	}
	if c := a.conns[id]; c != nil && c.fs != nil && c.fs.remote.dir == "" {
		c.fs.remote.dir = dir
		if t, _ := a.ws.Locate(id); t != nil {
			a.oneFollows(t)
		}
	}
}
