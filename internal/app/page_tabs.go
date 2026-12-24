package app

import (
	"path"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The tabs of a window, each a view of one or several terminals and files
// (term_tile.go), show in a strip under the top bar once there are two.

// The strip's height, and how wide a tab is at least and at most.
const (
	tabStripHeight = 42
	tabMin         = 120
	tabMax         = 240
)

// tabDrop is what a tab of the strip takes dropped: another tab of it, or a
// session dragged by its header.
type tabDrop interface{ tabDrop() }

// dragTab is a tab with several panes dragged along the strip; one with a
// single pane is dragged as that pane's dragSession, which a pane takes too.
type dragTab struct{ ID int }

func (dragTab) tabDrop()     {}
func (dragSession) tabDrop() {}

// tabStrip is the window's tabs, when it has more than one.
func (a *App) tabStrip(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	w := a.winState
	if len(w.ws.Tabs) < 2 {
		w.stripTab = 0
		return
	}
	active := w.ws.ActiveTab()
	strip := ui.Row(c.Key("tabstrip")).Height(tabStripHeight).Shrink(0).FillWidth().MinWidth(0).Padding(0, theme.Space(2), theme.Space(1), theme.Space(2)).
		Gap(theme.Space(1)).AlignItems(ui.Center)
	n := float32(len(w.ws.Tabs))
	each := (strip.Bounds().W-theme.Space(4)-tabStripHeight)/n - theme.Space(1)
	each = min(max(each, tabMin), tabMax)
	strip.Children(func() {
		ui.ScrollHorizontal(c.Key("tabs")).Grow(1).Shrink(1).MinWidth(0).Scrollbars(false).Children(func() {
			ui.Row(c).Shrink(0).Gap(theme.Space(1)).AlignItems(ui.Center).Children(func() {
				for i, t := range w.ws.Tabs {
					el := a.stripTabView(c, m, tok, i, t, t == active, each)
					if t == active && w.stripTab != t.ID {
						el.ScrollIntoView()
						w.stripTab = t.ID
					}
				}
			})
		})
		if _, cn := a.barPane(active); cn != nil {
			label := m.ShellNewTerminal()
			if cn.kind == layout.Files {
				label = m.NewFilesTab()
			}
			if (kit.IconButton{Icon: icons.Add, Label: label, Size: kit.Small}).Clicked(c, "striptab:new") {
				a.openAnother(cn, cn.kind, openAt{})
			}
		}
	})
}

// stripTabView is tab t, the i-th, in the strip: what it is, its name and
// its close button. It is dragged along the strip, out of the window into
// one of its own, or, with a single pane, onto a pane.
func (a *App) stripTabView(c *ui.Context, m locales.Messages, tok theme.Tokens, i int, t *layout.Tab, active bool, width float32) ui.Element {
	cn := a.tabPaneOf(t)
	title := a.tabTitle(t, cn)
	b := ui.ButtonBase(c.Key("striptab:"+strconv.Itoa(t.ID))).Label(title).Height(34).Width(width).Shrink(0).
		Padding(0, theme.Space(1), 0, theme.Space(3)).Gap(theme.Space(2)).Radius(theme.RadiusControl).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	fg := tok.TextMuted
	switch {
	case active:
		b.Background(tok.Inset).Border(1, tok.Accent.Alpha(0.55))
		fg = tok.Text
	case b.Pressed():
		b.Background(tok.Press)
	case b.Hovered():
		b.Background(tok.Hover)
	}
	single := t.Root.Leaf()
	if single {
		b.Drag(dragSession{ID: t.Focused().ID})
	} else {
		b.Drag(dragTab{ID: t.ID})
	}
	closed := false
	b.Children(func() {
		if tint, ok := tok.TintNamed(t.Color); ok {
			ui.Box(c.Key("color")).Size(4, 18).Shrink(0).Radius(2).Background(tint)
		}
		if cn != nil {
			ic, col := kindIcon(cn.kind, active), tok.Accent
			if cn.kind == layout.Terminal && cn.tmuxMark() != nil {
				ic, col = icons.Tmux, tok.Success
			}
			if !active {
				col = tok.TextMuted
			}
			ui.Icon(c, ic.SVG).Size(17, 17).Shrink(0).TextColor(col)
			if cn.s != nil && cn.s.Status().State != session.Connected {
				kit.Dot(c, stateColor(tok, cn.s.Status().State))
			}
		}
		ui.Text(c, title).FontSize(theme.Footnote).FontWeight(600).TextColor(fg).SingleLine().Grow(1).Shrink(1).MinWidth(0).TextAlign(ui.Start)
		if n := len(t.Panes()); n > 1 {
			ui.Text(c, strconv.Itoa(n)).FontSize(theme.Caption).FontWeight(600).TextColor(tok.TextMuted).SingleLine().Shrink(0)
		}
		closed = kit.IconButton{Icon: icons.Close, Label: m.CloseTab(), Size: 16}.Clicked(c, "close")
	})
	closeTab := func() { a.post(func() { a.closeItems(t.Items()) }) }
	at := b.Bounds()
	b.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputPointerDown && ev.Button == 2 {
			closeTab()
			return true
		}
		return a.ContextPress(at, ev, func() []kit.MenuEntry { return a.tabEntries(m, i) })
	})
	if p, ok := b.DragMissed(); ok {
		if x, y, placed, out := a.tornOut(c, p); out {
			a.post(func() { a.moveTabToNewWindow(t.ID, x, y, placed) })
		}
	}
	after := false
	if x, _, ok := b.PointerPosition(); ok {
		after = x > at.W/2
	}
	if _, ok := ui.DragOver[tabDrop](b); ok {
		b.Background(tok.Accent.Alpha(0.16))
	}
	if d, ok := ui.Drop[tabDrop](b); ok {
		a.post(func() {
			switch d := d.(type) {
			case dragTab:
				if a.ws.MoveTab(d.ID, t.ID, after) {
					a.saveLayout()
				}
			case dragSession:
				a.paneToTab(d.ID, t.ID, after)
			}
		})
	}
	switch {
	case closed:
		closeTab()
	case b.Clicked():
		a.selectTab(t)
		c.Invalidate()
	}
	return b
}

// tabPaneOf is the pane tab t is named after: its main one, else the one the
// top bar would be about, else the one focused.
func (a *App) tabPaneOf(t *layout.Tab) *conn {
	if _, cn := a.barPane(t); cn != nil {
		return cn
	}
	return a.conns[t.Focused().ID]
}

// tabTitle is what tab t, named after pane cn, is called: as the user did,
// else by its tmux session, its folder, or its server, numbered from the
// second terminal there.
func (a *App) tabTitle(t *layout.Tab, cn *conn) string {
	switch {
	case t.Title != "":
		return a.pv(t.Title)
	case cn == nil:
		return ""
	case isTool(cn.kind):
		return a.connLabel(cn)
	}
	label := a.shellHostLabel(a.liveHost(cn.host))
	switch cn.kind {
	case layout.AI:
		return "AI · " + label
	case layout.Files:
		if dir := cn.fs.remote.dir; dir != "" {
			return a.pv(shownName(path.Base(dir))) + " · " + label
		}
	case layout.Terminal:
		if mark := cn.tmuxMark(); mark != nil && mark.name != "" {
			return a.pv(mark.name) + " · " + label
		}
	}
	return cn.numbered(label)
}

// selectTab shows tab t of the current window.
func (a *App) selectTab(t *layout.Tab) {
	if cn := a.conns[t.Focused().ID]; cn != nil {
		a.showPane(cn)
	}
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

// openInWindow is openAnother in a new window.
func (a *App) openInWindow(cn *conn, kind layout.Kind) {
	a.post(func() {
		w := a.NewWindow()
		back := a.enter(w)
		a.openAnother(cn, kind, openAt{})
		opened := len(w.ws.Tabs) > 0
		back()
		if !opened {
			a.dropWin(w)
			a.closeWindow(w)
		}
	})
}
