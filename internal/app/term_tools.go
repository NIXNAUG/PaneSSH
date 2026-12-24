package app

import (
	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The tool panes, the system monitor, the processes, the server's details
// and its tmux sessions, work on the focused session's server, not on a
// session of their own. They are panes as the others are, dragged by their
// header to any edge of a pane or another tab, but on no host, and one of
// each in the whole workspace. The layout saves where they are, never what
// they show. A tool pane never keeps a tab's focus: the focused pane stays
// the session the panels and the shortcuts work on.
//
// The files and the assistant opened from a terminal stand beside it as the
// tool panes do; together they are the side panes, of which a tab shows one
// at a time: opening one takes the place of the one there. The files and the
// assistant stay open together where there is room for both.

// isTool reports a tool pane's kind.
func isTool(k layout.Kind) bool {
	switch k {
	case layout.Monitor, layout.Usage, layout.HostInfo, layout.Tmux:
		return true
	}
	return false
}

// toolPane is the tool pane of kind k, nil when it is not open.
func (a *App) toolPane(k layout.Kind) *conn {
	for _, c := range a.conns {
		if c.kind == k {
			return c
		}
	}
	return nil
}

// toolHere reports whether the tool pane of kind k is in the active tab.
func (a *App) toolHere(k layout.Kind) bool {
	c := a.toolPane(k)
	if c == nil {
		return false
	}
	t, _ := a.ws.Locate(c.id)
	return t != nil && t == a.ws.ActiveTab()
}

// connLabel names pane cn: its host, or what a tool pane is.
func (a *App) connLabel(cn *conn) string {
	if isTool(cn.kind) {
		return a.toolNames[cn.kind]
	}
	return a.pv(cn.host.Label())
}

// nameTools keeps what the tool panes are called in m's language.
func (a *App) nameTools(m locales.Messages) {
	if a.toolNames == nil {
		a.toolNames = map[layout.Kind]string{}
	}
	a.toolNames[layout.Monitor] = m.SystemMonitor()
	a.toolNames[layout.Usage] = m.ProcessUsage()
	a.toolNames[layout.HostInfo] = m.HostDetails()
	a.toolNames[layout.Tmux] = m.TmuxManager()
}

// ShowTool opens the tool pane of kind k in the active tab, or brings it
// there, leaving it open when it already is.
func (a *App) ShowTool(k layout.Kind) {
	if k == layout.Files {
		if a.tabPane(a.ws.ActiveTab(), k) == nil {
			a.ToggleFiles()
		}
		return
	}
	if !a.toolHere(k) {
		a.ToggleTool(k)
	}
}

// ToggleTool closes the tool pane of kind k when it is in the active tab;
// else it opens it, or brings it from the tab it is in, beside the session
// the tab works on (sideAnchor), in the place of the side pane the tab shows
// (sideOld).
func (a *App) ToggleTool(k layout.Kind) {
	t := a.ws.ActiveTab()
	a.settleFocus(t)
	defer func() { a.settleFocus(a.ws.ActiveTab()) }()
	old := a.sideOld(t, k)
	at := 0
	if p := a.sideAnchor(t); p != nil {
		at = p.ID
	} else if t != nil {
		at = t.Focus
	}
	if c := a.toolPane(k); c != nil {
		// One of each in the app: from another window it comes here.
		if src := a.winOf(c.id); src != nil && src != a.winState {
			back := a.enter(src)
			a.keepSideWidth(c)
			back()
			src.ws.Take(c.id)
			a.placeTool(c, t, at, old)
			return
		}
		if ct, _ := a.ws.Locate(c.id); ct == t || t == nil {
			a.CloseSession(c.id)
			return
		}
		a.keepSideWidth(c)
		if a.ws.Move(c.id, at, layout.Right) {
			a.fitSideWidth(c)
		}
		a.settleSide(c, old)
		a.focusReq = c.id
		a.page = pageWorkspace
		if !a.restoring {
			a.shellShowContent(a.shellTabFor(c))
		}
		a.saveLayout()
		return
	}

	a.nextConn++
	c := &conn{id: a.nextConn, kind: k}
	a.conns[c.id] = c
	a.placeTool(c, t, at, old)
}

// placeTool puts tool pane c, in no pane, beside the pane at of the active
// tab t, or in a tab of its own when there is none.
func (a *App) placeTool(c *conn, t *layout.Tab, at int, old *conn) {
	if t == nil || !a.ws.Place(c.item(), at, layout.Right) {
		a.ws.Open(c.item())
	} else {
		a.fitSideWidth(c)
	}
	a.settleSide(c, old)
	a.focusReq = c.id
	a.page = pageWorkspace
	if !a.restoring {
		a.shellShowContent(a.shellTabFor(c))
	}
	a.saveLayout()
}

// sidePane reports whether panes of kind k are side panes: the tool panes,
// the files and the assistant.
func sidePane(k layout.Kind) bool { return isTool(k) || single(k) }

// sideOld is the side pane of tab t that opening one of kind k replaces: of
// another kind, opened last, and not busy. There is none while the tab has
// side panes alone, one of which is what it is for. The files and the
// assistant do not replace each other where both fit.
func (a *App) sideOld(t *layout.Tab, k layout.Kind) *conn {
	if t == nil {
		return nil
	}
	var last *conn
	session := false
	both := single(k) && a.roomBeside(t, k)
	for _, it := range t.Items() {
		c := a.conns[it.ID]
		switch {
		case c == nil:
		case !sidePane(c.kind):
			session = true
		case both && single(c.kind):
		case c.kind != k && !paneBusy(c) && (c.fs == nil || len(c.fs.extUnsynced()) == 0) && (last == nil || c.id > last.id):
			last = c
		}
	}
	if !session {
		return nil
	}
	return last
}

// roomBeside reports whether a pane of kind k, the files or the assistant,
// opens in tab t with room left for every column of the row of the session,
// as wide as the row was last frame.
func (a *App) roomBeside(t *layout.Tab, k layout.Kind) bool {
	if k == layout.Files && a.filesEdge() == layout.Bottom {
		return true
	}
	p := a.sideAnchor(t)
	if p == nil {
		return false
	}
	row := rowOf(t, p)
	return a.rowWidth(row, 0) >= float32(len(rowColumns(row))+1)*(columnMin+paneGap)
}

// aiBeside is the pane the assistant of session pane p of tab t opens at the
// right of: the files there, so that it is the last of the row, else p.
func (a *App) aiBeside(t *layout.Tab, p *layout.Node) *layout.Node {
	files, seen := a.tabPane(t, layout.Files), false
	for _, col := range rowColumns(rowOf(t, p)) {
		switch {
		case col.n == p:
			seen = true
		case seen && files != nil && col.n.Leaf() && col.n.Item.ID == files.id:
			return col.n
		}
	}
	return p
}

// replaceSide puts c, just opened beside, in old's place, and closes old.
func (a *App) replaceSide(c, old *conn) {
	if _, p := a.ws.Locate(old.id); p != nil && a.ws.Move(c.id, p.ID, layout.Center) {
		a.CloseSession(old.id)
	}
}

// columnMin is the narrowest a column of a row is still of use, and
// terminalMin the width a terminal keeps, while the side panes beside it
// have sideMin: what a training run prints wraps in less.
const (
	columnMin   = 280
	terminalMin = 560
	sideMin     = 320
)

// sideAnchor is the pane of tab t the side panes open beside, none of them
// itself: the focused pane, else the session focused last, else the first;
// nil when the tab has side panes alone.
func (a *App) sideAnchor(t *layout.Tab) *layout.Node {
	if t == nil {
		return nil
	}
	session := func(p *layout.Node) bool {
		c := a.conns[p.Item.ID]
		return c != nil && !sidePane(c.kind)
	}
	if p := t.Pane(t.Focus); p != nil && session(p) {
		return p
	}
	if p := t.Pane(a.sessionFocus[t.ID]); p != nil && session(p) {
		return p
	}
	for _, p := range t.Panes() {
		if session(p) {
			return p
		}
	}
	return nil
}

// settleSide finishes opening c, just opened beside: in old's place, or as a
// column of its own.
func (a *App) settleSide(c, old *conn) {
	switch {
	case c == nil:
	case old != nil:
		a.replaceSide(c, old)
	case a.tiledTab(c) != nil:
		a.tileTab(a.tiledTab(c))
	default:
		a.fitRow(c)
	}
}

// fitRow shares out the row of pane c, just opened in it.
func (a *App) fitRow(c *conn) {
	if t, p := a.ws.Locate(c.id); t != nil {
		row := rowOf(t, p)
		a.shareRow(row, a.rowWidth(row, c.id))
	}
}

// shareRow gives the columns of row, w wide, their widths: a side pane the
// one the user gave it, else sideWidth, or less, down to sideMin, while the
// terminals have not terminalMin; and the terminals the rest, as they shared
// it before. Every column gets the same where that leaves one narrower than
// columnMin.
func (a *App) shareRow(row *layout.Node, w float32) {
	cols := rowColumns(row)
	if w <= 0 || len(cols) < 2 {
		return
	}
	widths := map[*layout.Node]float32{}
	var sides []*layout.Node
	rest := w - float32(len(cols)-1) // the lines between them
	var terms, termShare float32
	for _, col := range cols {
		if !col.n.Leaf() || !sidePane(col.n.Item.Kind) {
			terms, termShare = terms+1, termShare+col.share
			continue
		}
		if c := a.conns[col.n.Item.ID]; c != nil {
			a.keepSideWidth(c)
		}
		side := a.sideWidths[col.n.Item.Kind]
		if side == 0 {
			side = sideWidth
		}
		sides = append(sides, col.n)
		widths[col.n] = side + paneGap
		rest -= side + paneGap
	}
	if terms == 0 {
		a.evenRow(row)
		return
	}
	if short := terms*(terminalMin+paneGap) - rest; short > 0 {
		var spare float32
		for _, n := range sides {
			spare += max(widths[n]-sideMin-paneGap, 0)
		}
		if spare > 0 {
			cut := min(short/spare, 1)
			for _, n := range sides {
				widths[n] -= max(widths[n]-sideMin-paneGap, 0) * cut
			}
			rest += spare * cut
		}
	}
	for _, col := range cols {
		if widths[col.n] == 0 {
			widths[col.n] = rest * col.share / termShare
		}
		if widths[col.n] < columnMin+paneGap {
			a.evenRow(row)
			return
		}
	}
	for _, n := range sides {
		if a.sideShared == nil {
			a.sideShared = map[layout.Kind]float32{}
		}
		a.sideShared[n.Item.Kind] = widths[n] - paneGap
	}
	a.setRow(row, widths)
}

// closedBeside shares out the row of tab t's one terminal again, w wide with
// the side pane just closed beside it: the room goes to the terminal.
func (a *App) closedBeside(t *layout.Tab, w float32) {
	if t != a.ws.ActiveTab() || t.Count(layout.Terminal) != 1 {
		return
	}
	if p := a.sideAnchor(t); p != nil {
		a.shareRow(rowOf(t, p), w)
	}
}

// setRow sets the splits of row n for its columns to have widths, and
// returns their sum.
func (a *App) setRow(n *layout.Node, widths map[*layout.Node]float32) float32 {
	if w, ok := widths[n]; ok {
		return w
	}
	l, r := a.setRow(n.A, widths), a.setRow(n.B, widths)
	n.Ratio = l / (l + r)
	delete(a.pct, n.ID)
	return l + r
}

// evenRow gives each column of row n the same width, and reports how
// many columns it has.
func (a *App) evenRow(n *layout.Node) int {
	if n.Leaf() || n.Axis != layout.Row {
		return 1
	}
	l, r := a.evenRow(n.A), a.evenRow(n.B)
	n.Ratio = float32(l) / float32(l+r)
	// The split's divider keeps its own copy of the ratio.
	delete(a.pct, n.ID)
	return l + r
}

// rowOf is the split of tab t, side by side all the way down, holding
// node n: n itself when it is split, or sits, top and bottom.
func rowOf(t *layout.Tab, n *layout.Node) *layout.Node {
	for p := t.Parent(n); p != nil && p.Axis == layout.Row; p = t.Parent(p) {
		n = p
	}
	return n
}

// column is a column of a row, a pane or a split top and bottom, and its
// share of the row's width.
type column struct {
	n     *layout.Node
	share float32
}

// rowColumns lists the columns of row n, left to right.
func rowColumns(n *layout.Node) []column {
	var out []column
	var walk func(n *layout.Node, w float32)
	walk = func(n *layout.Node, w float32) {
		if !n.Leaf() && n.Axis == layout.Row {
			walk(n.A, w*share(n))
			walk(n.B, w*(1-share(n)))
			return
		}
		out = append(out, column{n, w})
	}
	walk(n, 1)
	return out
}

// share is split n's share of its first side, half when it has none yet,
// as its divider reads it.
func share(n *layout.Node) float32 {
	if n.Ratio <= 0 || n.Ratio >= 1 {
		return 0.5
	}
	return n.Ratio
}

// rowWidth is how wide row n was last frame, by where its panes but skip
// were, gutters included; 0 when none was drawn.
func (a *App) rowWidth(n *layout.Node, skip int) float32 {
	var left, right float32
	seen := false
	var walk func(n *layout.Node)
	walk = func(n *layout.Node) {
		if !n.Leaf() {
			walk(n.A)
			walk(n.B)
			return
		}
		b, ok := a.paneBounds[n.Item.ID]
		if !ok || n.Item.ID == skip || b.W <= 0 {
			return
		}
		if !seen || b.X < left {
			left = b.X
		}
		if !seen || b.X+b.W > right {
			right = b.X + b.W
		}
		seen = true
	}
	walk(n)
	if !seen {
		return 0
	}
	return right - left + paneGap
}

// keepSideWidth remembers how wide side pane c is, when it sits beside
// another pane: alone in its tab, or only above or below others, its width
// is the tab's, and as shareRow left it the row's, not one the user chose.
func (a *App) keepSideWidth(c *conn) {
	t, p := a.ws.Locate(c.id)
	w := a.paneBounds[c.id].W
	if !sidePane(c.kind) || t == nil || w <= 0 {
		return
	}
	if s := a.sideShared[c.kind]; s > 0 && w > s-2 && w < s+2 {
		return
	}
	for n := t.Parent(p); n != nil; n = t.Parent(n) {
		if n.Axis == layout.Row {
			if a.sideWidths == nil {
				a.sideWidths = map[layout.Kind]float32{}
			}
			a.sideWidths[c.kind] = w
			return
		}
	}
}

// sideWidth is how wide the side panes open beside a terminal, until their
// edge is dragged.
const sideWidth = 420

// fitSideWidth gives pane c, just opened at the left or right edge of a
// pane, the width remembered for its kind, else sideWidth, and never more
// than most of the room nor less than a sliver.
func (a *App) fitSideWidth(c *conn) {
	w := a.sideWidths[c.kind]
	if w == 0 {
		w = sideWidth
	}
	t, p := a.ws.Locate(c.id)
	if t == nil {
		return
	}
	split := t.Parent(p)
	if split == nil || split.Axis != layout.Row || !split.A.Leaf() || !split.B.Leaf() {
		return
	}
	other := split.A
	if other == p {
		other = split.B
	}
	// The split shares what the other pane had last frame: each cell is a
	// card and its gutter, with a one-DIP line between the two.
	room := a.paneBounds[other.Item.ID].W + paneGap - 1
	if room <= 0 {
		return
	}
	share := min(max((w+paneGap)/room, 0.15), 0.85)
	if split.A == p {
		split.Ratio = share
	} else {
		split.Ratio = 1 - share
	}
}

// settleFocus keeps tab t's focus off its tool panes: on the pane it
// focused last, or else its first other pane. A tab of tool panes alone
// keeps it where it is.
func (a *App) settleFocus(t *layout.Tab) {
	if t == nil {
		return
	}
	if a.toolFocus == nil {
		a.toolFocus = map[int]int{}
	}
	if a.sessionFocus == nil {
		a.sessionFocus = map[int]int{}
	}
	if !sidePane(t.Focused().Kind) {
		a.sessionFocus[t.ID] = t.Focus
	}
	if !isTool(t.Focused().Kind) {
		a.toolFocus[t.ID] = t.Focus
		return
	}
	if p := t.Pane(a.toolFocus[t.ID]); p != nil && !isTool(p.Item.Kind) {
		t.Focus = p.ID
		return
	}
	for _, p := range t.Panes() {
		if !isTool(p.Item.Kind) {
			t.Focus = p.ID
			return
		}
	}
}

// toolPaneView is tool pane cn: its header, which drags it, with the
// pane's own actions, over what it shows.
func (a *App) toolPaneView(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages) {
	// Opened, or its tab chosen: the keyboard goes to its field, if any.
	focus := a.focusReq == cn.id && a.page == pageWorkspace
	if focus {
		a.focusReq = 0
	}
	title := a.connLabel(cn)
	a.paneHead(c, cn, m, func() {
		kit.SoftTile(c, kindIcon(cn.kind, true), tok.Accent, paneHeadIcon)
		ui.Text(c, title).FontWeight(600).FontSize(theme.Body).SingleLine().Shrink(1).MinWidth(0)
	}, paneHeadIcon+8+kit.TitleRoom(c, title), nil, nil)
	ui.Box(c).Height(1).Shrink(0).FillWidth().Background(tok.Line)
	ui.Column(c.Key("body")).Grow(1).Shrink(1).MinHeight(0).FillWidth().Children(func() {
		a.hostToolPanel(c, m, tok, cn.kind)
	})
}
