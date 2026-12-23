package app

import (
	"context"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/data/settings"
	"panessh/internal/remote/session"
	"panessh/internal/remote/sftpsvc"
	"panessh/internal/term/cmdline"
	"panessh/internal/term/highlight"
	"panessh/internal/term/termview"
	"panessh/internal/term/vt"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/keymap"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// termShared is what the terminals share. App embeds it.
type termShared struct {
	// cwdSeq counts the directory reports of terminals
	cwdSeq  int
	sug     *suggestState // what the terminals complete from
	listAsk int           // the pane whose path list its shortcut asked for, 0 none
	pct     map[int]*float32
	clip    clipGate
	clipAsk *oscAsk
	// xfer is the questions of the terminals' transfers; xferZmodemOn and
	// xferTrzszOn mirror settings.ZmodemEnabled/TrzszEnabled off the UI thread.
	xfer         xferState
	xferZmodemOn atomic.Bool
	xferTrzszOn  atomic.Bool
	// returnDirOn is settings.ReturnToFolder, read off the UI thread.
	returnDirOn atomic.Bool
	// hl colors the keywords of the terminals' output as settings.Highlight
	// says; nil until built, again after it changes.
	hl *highlight.Highlighter
	// termSeq is the next terminal-pane number per host. See conn.termNo.
	termSeq map[string]int
	// cmdProbe and cmdNow are test seams for watchCommands.
	cmdProbe func(context.Context, *conn) (bool, error)
	cmdNow   func() time.Time
	// localName is what local terminals are called, in the language of
	// the last frame.
	localName string
	// toolNames are what the tool panes are called, in the language of
	// the last frame; toolFocus is the pane each tab focused last, by tab
	// ID, which a tool pane gives the focus back to.
	toolNames map[layout.Kind]string
	toolFocus map[int]int
	// sideWidths are how wide, in DIPs, the panes the rail opens were
	// last left beside another pane, by kind; see fitSideWidth.
	sideWidths map[layout.Kind]float32
	// shells are this computer's shells, found as the app starts; see
	// localID.
	shells []session.Shell
	// renaming is the tab rename sheet open, tabRename its tab and name
	tabRename     *tabRenameForm
	renaming      bool
	tabRenameHold kit.FocusHold
}

// dragSession is a pane, terminal or files, dragged by its header or its
// row in the list of sessions.
type dragSession struct{ ID int }

// paneDrop is what a pane takes dropped: a dragSession or a dragHost.
type paneDrop interface{ paneDrop() }

func (dragSession) paneDrop() {}
func (dragHost) paneDrop()    {}

// dropTarget is where a drag over the panes would land.
type dropTarget struct {
	pane int // the node
	edge layout.Edge
}

// edgeFor is where on a pane w×h a drop at x, y lands: the outer quarter
// of a side splits the pane there, the middle replaces it.
func edgeFor(x, y, w, h float32) layout.Edge {
	if w <= 0 || h <= 0 {
		return layout.Center
	}
	fx, fy := x/w, y/h
	type cand struct {
		d float32
		e layout.Edge
	}
	best := cand{1, layout.Center}
	for _, c := range []cand{{fx, layout.Left}, {1 - fx, layout.Right}, {fy, layout.Top}, {1 - fy, layout.Bottom}} {
		if c.d < 0.25 && c.d < best.d {
			best = c
		}
	}
	return best.e
}

// edgeRect is the part of a pane a drop at edge would take.
func edgeRect(r ui.Rect, e layout.Edge) ui.Rect {
	switch e {
	case layout.Left:
		r.W /= 2
	case layout.Right:
		r.X += r.W / 2
		r.W /= 2
	case layout.Top:
		r.H /= 2
	case layout.Bottom:
		r.Y += r.H / 2
		r.H /= 2
	}
	return r
}

func stateColor(tok theme.Tokens, st session.State) ui.Color {
	switch st {
	case session.Connected:
		return tok.Success
	case session.Connecting, session.Reconnecting, session.Idle:
		return tok.Warning
	case session.Failed:
		return tok.Danger
	}
	return tok.TextMuted
}

// kindIcon is the icon of a pane kind, the "-fill" one when on.
func kindIcon(k layout.Kind, on bool) *icons.Icon {
	switch {
	case k == layout.Files && on:
		return icons.FolderOn
	case k == layout.Files:
		return icons.Folder
	case k == layout.AI && on:
		return icons.RobotOn
	case k == layout.AI:
		return icons.Robot

	case k == layout.Monitor && on:
		return icons.MonitorOn
	case k == layout.Monitor:
		return icons.Monitor
	case k == layout.Usage && on:
		return icons.UsageOn
	case k == layout.Usage:
		return icons.Usage
	case k == layout.HostInfo && on:
		return icons.InfoOn
	case k == layout.HostInfo:
		return icons.Info

	case k == layout.Tmux && on:
		return icons.TmuxOn
	case k == layout.Tmux:
		return icons.Tmux
	case on:
		return icons.TerminalOn
	}
	return icons.Terminal
}

// OpenFilesBeside opens a files pane on the focused pane's host, to its
// right.
func (a *App) OpenFilesBeside() {
	t := a.ws.ActiveTab()
	cn := a.focused()
	if t == nil || cn == nil {
		return
	}
	a.OpenFiles(cn.host.ID, openAt{pane: t.Focus, edge: a.filesEdge()})
}

// filesEdge is where a files pane opened from a terminal goes, as the
// settings say.
func (a *App) filesEdge() layout.Edge {
	if a.settings.FilesEdge == settings.FilesBelow {
		return layout.Bottom
	}
	return layout.Right
}

// openFilesLabel names opening a files pane at edge of a pane.
func openFilesLabel(m locales.Messages, edge layout.Edge) string {
	if edge == layout.Bottom {
		return m.OpenFilesBelow()
	}
	return m.OpenFilesBeside()
}

// SplitFocused opens a terminal on the focused pane's host beside it.
func (a *App) SplitFocused(edge layout.Edge) {
	t := a.ws.ActiveTab()
	cn := a.focused()
	if t == nil || cn == nil {
		return
	}
	a.Connect(cn.host.ID, openAt{pane: t.Focus, edge: edge})
}

// CloseFocused closes the focused pane.
func (a *App) CloseFocused() {
	if cn := a.focusedPane(); cn != nil {
		a.CloseSession(cn.id)
	}
}

// paneBadges tell of pane cn after its title: that the program in it takes
// the mouse, with how to select all the same, that its server is not saved,
// or that its files move with scp.
func paneBadges(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	if cn.kind == layout.Terminal && cn.s != nil && cn.s.Term.Modes().MouseTracking {
		ui.Row(c.Key("mouse")).Shrink(0).AlignItems(ui.Center).Label(m.MouseReporting()).Tooltip(m.MouseReporting()).Children(func() {
			ui.Icon(c, icons.Mouse.SVG).Size(kit.Tiny, kit.Tiny).TextColor(tok.Accent)
		})
	}
	if isTemp(cn.host.ID) {
		tempBadge(c, m, tok)
	}
	if cn.fs != nil && cn.fs.remote.client != nil && cn.fs.remote.client.SCP() {
		scpBadge(c, m, tok, cn.fs.remote.client.Protocol() == sftpsvc.SCPOnly)
	}
}

// tempBadge marks a tab or pane on a temporary host of quick connect.
func tempBadge(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	ui.Box(c.Key("temp")).Shrink(0).Padding(1, 6).Radius(theme.Capsule).Background(tok.Accent.Alpha(0.14)).Children(func() {
		ui.Text(c, m.Temporary()).FontSize(theme.Caption).FontWeight(500).TextColor(tok.Accent).SingleLine()
	})
}

// scpBadge marks a files pane whose files move with scp and the server's
// shell: the server has no SFTP, or chosen when the host was set to scp.
func scpBadge(c *ui.Context, m locales.Messages, tok theme.Tokens, chosen bool) {
	note := m.ScpFallbackNote()
	if chosen {
		note = m.ScpChosenNote()
	}
	ui.Box(c.Key("scp")).Shrink(0).Padding(1, 6).Radius(theme.Capsule).Background(tok.Warning.Alpha(0.14)).
		Label(note).Tooltip(note).Children(func() {
		ui.Text(c, "SCP").FontSize(theme.Caption).FontWeight(500).TextColor(tok.Warning).SingleLine()
	})
}

// toolbarTrail is the toolbar's right padding: a small gap before the
// window buttons where they sit on the right (Windows, Linux), and the
// toolbar's own margin where they do not (macOS, on the left).
func toolbarTrail(bar ui.TitleBar) float32 {
	if bar.Right > 0 {
		return bar.Right + 6
	}
	return 12
}

// paneHeadHeight is the height of a pane's header: its title's line and
// room round it; paneHeadIcon the size of its host's tile.
const (
	paneHeadHeight = 28
	paneHeadIcon   = 16
)

func (a *App) terminalPage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	t := a.ws.ActiveTab()
	if t == nil {
		a.finding = false

		return
	}

	a.settleFocus(t)
	cn := a.focused()
	if cn == nil || cn.kind != layout.Terminal {
		a.finding = false
	} else {
		if a.finding {
			if wait := cn.tv.UpdateFind(a.query, true, c.Now()); wait > 0 {
				c.After(wait)
			}
		}
		n := len(cn.tv.Matches)
		if a.match >= n {
			a.match = max(n-1, 0)
		}
		bar := ui.FindBar(c.Key("find"), &a.finding, &a.query, n, &a.match)
		if bar.Changed() || (a.finding && cn.tv.Current != a.match) {
			cn.tv.ShowMatch(a.match)
		}
		if !a.finding {
			cn.tv.UpdateFind("", false, c.Now())
		}
	}
	a.dropPreview = nil
	// Keyed: the find bar above shows only while a terminal has the focus,
	// and the panes must keep their state, and their fields the keys, as
	// the focus moves between a terminal and another pane.
	ui.Box(c.Key("panes")).Fill().Shrink(1).MinHeight(0).Padding(paneGap / 2).Children(func() { a.nodeView(c, t, t.Root, tok, m) })
}

func (a *App) ratio(n *layout.Node) *float32 {
	p, ok := a.pct[n.ID]
	if !ok {
		v := n.Ratio * 100
		if v <= 0 || v >= 100 {
			v = 50
		}
		p = &v
		a.pct[n.ID] = p
	}
	return p
}

func (a *App) nodeView(c *ui.Context, t *layout.Tab, n *layout.Node, tok theme.Tokens, m locales.Messages) {
	if n == nil {
		return
	}
	if n.Leaf() {
		a.paneView(c, t, n, tok, m)
		return
	}
	p := a.ratio(n)
	first := func() { a.nodeView(c, t, n.A, tok, m) }
	second := func() { a.nodeView(c, t, n.B, tok, m) }
	kit.GutterSplit(c.Key("split:"+strconv.Itoa(n.ID)), n.Axis != layout.Row, p, first, second).Fill()
	n.Ratio = *p / 100
}

// onTokens are the tokens for what is drawn on bg: tok, unless the other
// appearance's text reads better on it (a dark terminal scheme in light
// mode, or a light one in dark mode).
func onTokens(tok theme.Tokens, bg ui.Color) theme.Tokens {
	other := theme.LightTokens()
	if !tok.Dark {
		other = theme.DarkTokens()
	}
	if theme.Contrast(other.Text, bg) > theme.Contrast(tok.Text, bg) {
		return other
	}
	return tok
}

// paneGap is the gutter between two panes, and from the edges of the
// content: half of it round each pane and half round all.
const paneGap = 4

func (a *App) paneView(c *ui.Context, t *layout.Tab, n *layout.Node, tok theme.Tokens, m locales.Messages) {
	cn := a.conns[n.Item.ID]
	if cn == nil {
		return
	}
	multi := len(t.Panes()) > 1
	focused := t.Focus == n.ID
	pal := a.termPalette(tok)
	bg := pal.Background
	switch {
	case isTool(cn.kind):
		bg = tok.Canvas // under the cards of its own
	case cn.kind != layout.Terminal:
		bg = tok.Inset
	}
	// Each pane is a card on the canvas: a hairline edge, a soft shadow,
	// and the same gutter all round, paneGap between two panes and from
	// the edges of the content. (The gutter is the padding of a box the
	// card fills: a margin on a card that fills would push it out on the
	// right and at the bottom.)
	var pane ui.Element
	ui.Box(c.Key("pw:" + strconv.Itoa(n.ID))).Fill().Padding(paneGap / 2).Children(func() {
		pane = ui.Column(c.Key("pane:" + strconv.Itoa(n.ID))).Grow(1).Shrink(1).MinHeight(0).Radius(theme.RadiusCard).Clip().Background(a.contentFill(bg, paneAlpha))
		a.paneBackground(c, pane, tok, bg)
		theme.Shadow(tok.Card).On(pane)
		// The ask names a pane by number. Outline that pane in the accent
		// color, wider than the focus hairline, until the question is gone.
		if a.clipAsk != nil && a.clipAsk.open && a.clipAsk.pane == cn.id {
			pane.Border(2, tok.Accent)
		} else if main, _ := a.mainPane(t); multi && focused && (main == nil || a.tabPane(t, layout.Files) != nil) {
			pane.Border(1, tok.Accent.Alpha(0.7))
		} else {
			pane.Border(1, tok.Line)
		}
		var st session.Status
		if cn.s != nil {
			st = cn.s.Status()
		}
		pane.Children(func() {
			if cn.kind == layout.AI {
				a.aiPane(c, t, n, cn, tok, m)
				return
			}
			if isTool(cn.kind) {
				a.toolPaneView(c, cn, tok, m)
				return
			}

			// The pane the shell's own header is about needs no other: the
			// panes of a split workspace have one each.
			if main, _ := a.mainPane(t); main != n {
				// The header is drawn on the pane's color: on a terminal scheme
				// of the other appearance it takes that appearance's tokens, so
				// its text and buttons keep their contrast.
				headTok := onTokens(tok, bg)
				ui.Themed(c.Key("headbar"), headTok.Apply(*c.Theme())).Background(ui.Transparent).Shrink(0).FillWidth().Children(func() {
					tok := headTok
					title := a.pv(cn.host.Label())
					switch cn.kind {
					case layout.Files:
						title = m.FilesPane(a.pv(cn.host.Label()))
					}
					leadMin := paneHeadIcon + 8 + kit.TitleRoom(c, title)
					if cn.s != nil {
						leadMin += 7 + 8
					}
					head := a.paneHead(c, cn, m, func() {
						// How its session is first; then a terminal shows its host
						// as the sidebar does, the others what they are, in its
						// color.
						if cn.s != nil {
							kit.Dot(c, stateColor(tok, st.State))
						}
						if cn.kind == layout.Terminal {
							hostAvatar(c, tok, a.liveHost(cn.host), paneHeadIcon)
						} else {
							kit.SoftTile(c, kindIcon(cn.kind, focused), hostTint(tok, a.liveHost(cn.host)), paneHeadIcon)
						}
						tt := ui.Text(c, title).FontWeight(600).FontSize(theme.Footnote).SingleLine().Shrink(1).MinWidth(0)
						if !focused && multi {
							tt.TextColor(tok.TextMuted)
						}
						paneBadges(c, m, tok, cn)
						ui.Text(c, a.pv(cn.host.Target())).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(1)
					}, leadMin, a.paneActions(c, t, n, cn, focused, m), nil)
					if head.Clicked() {
						t.Focus = n.ID
						a.focusReq = cn.id
					}
					ui.Box(c).Height(1).Shrink(0).FillWidth().Background(tok.Line)
				})
			}
			switch cn.kind {
			case layout.Files:
				a.filesBody(c, t, n, cn, pane.Bounds().W, tok, m)
			default:
				a.termElement(c, t, n, cn, &pal, m)
				a.xferBanner(c, cn, tok, m)
				if st.State == session.Connected {
					h := cn.host
					if cur, ok := a.host(cn.host.ID); ok {
						h = cur
					}
					if a.metricsWanted(h) {
						a.metricsBar(c, cn, tok, m)
					}
				}
			}
			if cn.s != nil && st.State != session.Connected {
				a.banner(c, cn, st, tok, m)
			}
		})
	})
	a.paneDrops(n, cn, pane, tok)
}

// paneActions are the actions of a session pane's header, as many as fit
// shown and the others in its More menu: a terminal finds and opens its
// host's files and the assistant, a files pane shows this computer's, its
// transfers, follows the terminal and opens one; both split.
func (a *App) paneActions(c *ui.Context, t *layout.Tab, n *layout.Node, cn *conn, focused bool, m locales.Messages) []kit.BarAction {
	// Its action works on the pane it is in.
	on := func(do func()) func() {
		return func() {
			t.Focus = n.ID
			do()
		}
	}
	var acts []kit.BarAction
	if isTemp(cn.host.ID) {
		acts = append(acts, kit.BarAction{Key: "saveas", Button: kit.IconButton{Icon: icons.Save, Label: m.SaveAsHost(), Size: kit.Tiny},
			Do: on(func() { a.SaveTempAs(cn.id) })})
	}
	if cn.kind == layout.Terminal {
		finding := a.finding && focused
		acts = append(acts,
			kit.BarAction{Key: "find", Button: kit.IconButton{Icon: icons.Search, Label: m.Find(), Size: kit.Tiny, Active: finding},
				Do: on(func() { a.finding = !finding })},
			kit.BarAction{Key: "files", Button: kit.IconButton{Icon: icons.Folder, Label: m.OpenFilesHere(), Size: kit.Tiny, Disabled: !remoteOnly(cn)},
				Do: on(func() { a.OpenFiles(cn.host.ID, openAt{pane: n.ID, edge: a.filesEdge()}) })},
			kit.BarAction{Key: "ai", Button: kit.IconButton{Icon: icons.Sparkle, Label: m.AiAssistant(), Size: kit.Tiny, Active: a.tabPane(t, layout.AI) != nil, Disabled: !canAI(cn)},
				Do: func() { a.post(func() { a.toggleSideAI(t, n) }) }})
	} else {
		acts = append(acts,
			kit.BarAction{Key: "dual", Button: kit.IconButton{Icon: icons.LocalDisk, On: icons.LocalDiskOn, Label: m.ShowLocalFiles(), Toggle: true, Active: a.settings.FilesDual, Size: kit.Tiny},
				Do: on(a.toggleDual)},
			a.transfersAction(c, cn, m))
		if len(cn.fs.edits) > 0 {
			acts = append(acts, a.extEditsAction(cn, m))
		}
		if f, ok := a.followAction(t, n, cn, m); ok {
			acts = append(acts, f)
		}
		acts = append(acts, kit.BarAction{Key: "term", Button: kit.IconButton{Icon: icons.Terminal, Label: m.OpenTerminalBeside(), Size: kit.Tiny},
			Do: on(func() { a.Connect(cn.host.ID, openAt{pane: n.ID, edge: layout.Right}) })})
	}
	return append(acts,
		kit.BarAction{Key: "splitright", Button: kit.IconButton{Icon: icons.SplitRight, Label: m.SplitRight(), Size: kit.Tiny},
			Do: on(func() { a.SplitFocused(layout.Right) })},
		kit.BarAction{Key: "splitdown", Button: kit.IconButton{Icon: icons.SplitDown, Label: m.SplitDown(), Size: kit.Tiny},
			Do: on(func() { a.SplitFocused(layout.Bottom) })})
}

func (a *App) paneDrops(n *layout.Node, cn *conn, pane ui.Element, tok theme.Tokens) {
	a.paneBounds[cn.id] = pane.Bounds()
	// Drops: a session from a tab or a pane, a host from the sidebar. An
	// element takes the one type it last asked for, so both go as one.
	v, over := ui.DragOver[paneDrop](pane)
	edge := layout.Center
	if x, y, ok := pane.PointerPosition(); ok {
		b := pane.Bounds()
		edge = edgeFor(x, y, b.W, b.H)
	}
	if s, ok := v.(dragSession); ok && (s.ID == cn.id || !a.fits(s.ID, n, edge)) {
		// Onto itself, or a second files or AI pane into a tab, which has
		// one at most.
		over = false
	}
	if over {
		a.dropPreview = &dropTarget{pane: n.ID, edge: edge}
		pane.DrawOver(func(p *ui.Painter, r ui.Rect) {
			dropPreview(p, r, edge, tok)
		})
	}
	if v, ok := ui.Drop[paneDrop](pane); ok {
		switch v := v.(type) {
		case dragSession:
			if v.ID != cn.id && a.fits(v.ID, n, edge) {
				a.ws.Move(v.ID, n.ID, edge)
				a.focusReq = v.ID
			}
		case dragHost:
			a.Connect(v.ID, openAt{pane: n.ID, edge: edge})
		}
		a.saveLayout()
	}
}

// dropPreview shows on a pane r the region a drop at edge would give
// the item: a translucent accent fill of it, inset as a pane is, with an
// accent outline.
func dropPreview(p *ui.Painter, r ui.Rect, edge layout.Edge, tok theme.Tokens) {
	er := edgeRect(r, edge)
	const inset = 4
	er = ui.Rect{X: er.X + inset, Y: er.Y + inset, W: er.W - 2*inset, H: er.H - 2*inset}
	rad := theme.RadiusCard - inset
	p.Fill(er, tok.Accent.Alpha(0.28), rad)
	p.Stroke(er, tok.Accent, rad, 2)
}

// rightClicks are what settings.TerminalRightClick chooses.
var rightClicks = map[string]termview.RightClick{
	settings.RightClickMenu: termview.RightClickMenu, settings.RightClickPaste: termview.RightClickPaste, settings.RightClickCopyPaste: termview.RightClickCopyPaste,
}

func (a *App) termElement(c *ui.Context, t *layout.Tab, n *layout.Node, cn *conn, pal *theme.Terminal, m locales.Messages) {
	tv := cn.tv
	cn.drawn = a.frame
	term := ui.Box(c.Key("term")).Grow(1).FillWidth().Focusable().FocusRing(false).Clip().
		Cursor(ui.CursorText).Label(m.Terminal() + " " + cn.host.Label())
	if a.focusReq == cn.id && a.page == pageWorkspace {
		tv.Blink.At = time.Time{}
		term.Focus()
		a.focusReq = 0
	}
	tv.Local = isLocal(cn.host.ID)
	// Files dropped on a local terminal type their paths at its prompt,
	// as macOS Terminal does; on a remote one they are sent with rz or
	// trz, as the user chooses.
	if tv.Local {
		if files := term.DroppedFiles(); len(files) > 0 {
			if s := cmdline.QuotePaths(files, runtime.GOOS, a.shell(cn.host.ID).ID); s != "" {
				tv.Paste(s)
			}
			t.Focus = n.ID
			a.focusReq = cn.id
		}
	} else if a.settings.AnyTerminalTransferEnabled() && cn.s.Status().State == session.Connected {
		if files := term.DroppedFiles(); len(files) > 0 {
			a.dropOnRemote(cn, files)
			t.Focus = n.ID
		}
	}
	has := term.Focused()
	tv.FocusChanged(has)
	if cn.s.Term.Modes().MouseTracking {
		term.Cursor(ui.CursorDefault) // the program's, not a text's
	}
	if tv.Link.On {
		term.Cursor(ui.CursorPointer)
	}
	if !term.Hovered() && !tv.BarDrag {
		tv.BarHover = false
	}
	if tv.BarHover || tv.BarDrag {
		term.Cursor(ui.CursorDefault) // the scrollbar's, not a text's
	}
	if has && t.Focus != n.ID {
		t.Focus = n.ID
	}
	svc := c.Services()
	tb := term.Bounds()
	entries := func() []kit.MenuEntry { return a.termEntries(t, n, cn, tv, svc, m) }
	term.ObserveInput(func(ev ui.InputEvent) {
		tv.Keys = termKeys(a.settings.Shortcuts)
		tv.AppKey(ev)
	})
	term.HandleInput(func(ev ui.InputEvent) bool {
		// A left click gives the terminal the keyboard back. A right click
		// must not: focusing here inserts the find bar and the tab dot
		// before the next frame, which would move the menu's place.
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			t.Focus = n.ID
			if !has {
				a.focusReq = cn.id
			}
		}
		if a.altTabKey(ev) {
			return true
		}
		tv.Keys = termKeys(a.settings.Shortcuts)
		tv.RightClick, tv.CopyOnSelect = rightClicks[a.settings.TerminalRightClick], a.settings.CopyOnSelect
		tv.OpenLink = svc.OpenURL
		tv.ZoomFont = a.stepTermFont
		// While a transfer has the shell, Ctrl+C stops it and the other
		// keys go nowhere.
		if a.xferKey(cn, ev) {
			return true
		}
		if a.disconnectedTermKey(cn, ev) {
			return true
		}
		// A program reading the mouse takes the right click too.
		return tv.Input(ev, svc) || a.ContextPress(tb, ev, entries)
	})
	if term.Shortcut(ui.Shift, ui.KeyF10) {
		a.OpenContext(tb.X, tb.Y, entries)
	}
	term.TextCaret(tv.Caret())
	tv.CursorBlink = a.settings.TerminalCursorBlink
	tv.LineNumbers, tv.Timestamps = a.settings.TerminalLineNumbers, a.settings.TerminalTimestamps
	tv.ScrollOnKey = a.settings.TerminalScrollOnKey
	tv.CursorStyle = vt.CursorBlock
	switch a.settings.TerminalCursorStyle {
	case settings.CursorBar:
		tv.CursorStyle = vt.CursorBar
	case settings.CursorUnderline:
		tv.CursorStyle = vt.CursorUnderline
	}
	tv.Clear = a.clearContent
	tv.Highlighter, tv.HighlightOverride, tv.HighlightFullScreen = a.highlighter(), a.settings.Highlight.Override, a.settings.Highlight.FullScreen
	a.suggestFrame(c, cn, has, tb, m)
	term.Draw(func(p *ui.Painter, r ui.Rect) { tv.Paint(p, r, pal, has) })
}

// termEntries are the context menu of a terminal pane n of tab t.
func (a *App) termEntries(t *layout.Tab, n *layout.Node, cn *conn, tv *termview.View, svc ui.Services, m locales.Messages) []kit.MenuEntry {
	sel := tv.SelectedText()
	noFiles, noAI := !remoteOnly(cn), !canAI(cn)
	edge, other := a.filesEdge(), layout.Bottom
	if edge == layout.Bottom {
		other = layout.Right
	}
	focus := func(do func()) func() {
		return func() {
			t.Focus = n.ID
			do()
		}
	}
	entries := []kit.MenuEntry{
		a.bound(actTermCopy, kit.MenuEntry{Icon: icons.Copy, Label: m.Copy(), Disabled: sel == "", Do: func() { svc.WriteClipboard(sel) }}),
		a.bound(actTermPaste, kit.MenuEntry{Icon: icons.Paste, Label: m.Paste(), Do: focus(func() {
			tv.PasteClipboard(svc)
			a.focusReq = cn.id
		})}),
		a.bound(actFind, kit.MenuEntry{Icon: icons.Search, Label: m.Find(), Do: focus(func() { a.finding = true })}),
		a.bound(actClearScreen, kit.MenuEntry{Icon: icons.Clear, Label: m.ClearScreen(), Do: focus(func() { tv.ClearScreen() })}),
		{Icon: icons.Save, Label: m.LogSaveOutput(), Disabled: a.p.SaveFile == nil, Do: func() { a.saveOutput(cn, m) }},
	}
	if a.canReconnect(cn) {
		entries = append(entries, a.bound(actReconnect, kit.MenuEntry{Icon: icons.Reconnect, Label: m.Reconnect(), Do: focus(func() { a.reconnectPane(cn) })}))
	}

	return append(append(entries, []kit.MenuEntry{
		kit.MenuSep,
		a.bound(actSplitRight, kit.MenuEntry{Icon: icons.SplitRight, Label: m.SplitRight(), Do: focus(func() { a.SplitFocused(layout.Right) })}),
		a.bound(actSplitDown, kit.MenuEntry{Icon: icons.SplitDown, Label: m.SplitDown(), Do: focus(func() { a.SplitFocused(layout.Bottom) })}),
		a.bound(actOpenFiles, kit.MenuEntry{Icon: icons.Folder, Label: openFilesLabel(m, edge), Disabled: noFiles, Do: focus(a.OpenFilesBeside)}),
		{Label: openFilesLabel(m, other), Disabled: noFiles, Do: focus(func() {
			a.OpenFiles(cn.host.ID, openAt{pane: n.ID, edge: other})
		})},
		a.bound(actOpenAI, kit.MenuEntry{Icon: icons.Robot, Label: m.OpenAIRight(), Disabled: noAI, Do: focus(func() {
			a.OpenAI(cn.host.ID, openAt{pane: n.ID, edge: layout.Right}, cn.id)
		})}),
		{Label: m.OpenAIBelow(), Disabled: noAI, Do: focus(func() {
			a.OpenAI(cn.host.ID, openAt{pane: n.ID, edge: layout.Bottom}, cn.id)
		})},
		{Icon: icons.Robot, Label: m.AskAI(), Disabled: sel == "" || noAI, Do: func() { a.AskAI(cn, sel) }},
		kit.MenuSep,
	}...), append(a.windowEntries(m, 0, cn.id), []kit.MenuEntry{
		kit.MenuSep,
		a.bound(actClosePane, kit.MenuEntry{Icon: icons.Close, Label: m.ClosePane(), Do: func() { a.closeSoon(cn.id) }}),
	}...)...)
}

// canReconnect reports whether pane cn can be reconnected (or unlocked to
// start) right now. A session that failed because its host key changed
// stays gated behind host-key review until the user reviews it.
func (a *App) canReconnect(cn *conn) bool {
	if cn == nil || cn.s == nil {
		return false
	}
	st := cn.s.Status()
	if st.State == session.Idle && cn.waitingSecrets {
		return !a.unlock.busy
	}
	switch st.State {
	case session.Failed:
		if session.Classify(st.Err) == session.KindHostChanged && !cn.restoredQuiet {
			return false
		}
		return true
	case session.Disconnected, session.Exited, session.Reconnecting:
		return true
	}
	return false
}

// reconnectPane reconnects pane cn, or unlocks secrets to start it when it
// was waiting on the encrypted store. It returns whether a reconnect or
// unlock was started.
func (a *App) reconnectPane(cn *conn) bool {
	if !a.canReconnect(cn) {
		return false
	}
	if cn.kind == layout.Terminal {
		a.focusReq = cn.id
	}
	st := cn.s.Status()
	if st.State == session.Idle && cn.waitingSecrets {
		a.withSecrets(func() {
			if a.conns[cn.id] == cn {
				cn.waitingSecrets = false
				cn.restorePending = false
				cn.restoredQuiet = false
				cn.s.Start()
			}
		})
		return true
	}
	cn.handled = nil
	cn.restoredQuiet = false
	if a.connectionNeedsSecrets(cn.host) {
		a.withSecrets(func() {
			if a.conns[cn.id] == cn {
				cn.s.Reconnect()
			}
		})
	} else {
		cn.s.Reconnect()
	}
	return true
}

// disconnectedTermKey handles Enter on a focused, reconnectable terminal
// pane so the user can reconnect without reaching for the mouse. It leaves
// modifiers, app shortcuts, IME composition and live sessions untouched.
func (a *App) disconnectedTermKey(cn *conn, ev ui.InputEvent) bool {
	if cn == nil || cn.kind != layout.Terminal || cn.tv == nil || cn.tv.Preedit != "" {
		return false
	}
	if ev.Kind != ui.InputKeyDown || ev.Mods != 0 || ev.Key != ui.KeyEnter {
		return false
	}
	if isAppShortcut(a.settings.Shortcuts, ev.Key, ev.Mods) {
		return false
	}
	return a.reconnectPane(cn)
}

// bannerKeyCap draws a compact keycap tinted with a banner's accent color.
func bannerKeyCap(c *ui.Context, col ui.Color, s string) {
	ui.Box(c).MinWidth(20).Height(18).Padding(0, 5).Radius(theme.RadiusSmall).
		Background(col.Alpha(0.14)).Border(1, col.Alpha(0.28)).Center().Children(func() {
		ui.Text(c, s).FontSize(theme.Caption).FontWeight(600).SingleLine()
	})
}

func (a *App) banner(c *ui.Context, cn *conn, st session.Status, tok theme.Tokens, m locales.Messages) {
	waiting := st.State == session.Idle && cn.waitingSecrets
	col := tok.Warning
	if st.State == session.Failed {
		col = tok.Danger
	}
	actionLabel := m.Reconnect()
	if waiting {
		actionLabel = m.SecretsRetry()
		if a.unlocked() {
			actionLabel = m.Connect()
		}
	}
	// A rounded notice floating inside the bottom of the pane card.
	ui.Row(c.Key("banner")).Margin(0, 8, 8, 8).Padding(6, 8, 6, 12).MinHeight(36).Gap(8).AlignItems(ui.Center).
		Radius(theme.RadiusControl).Background(col.Alpha(0.12)).Border(1, col.Alpha(0.22)).Children(func() {
		if !waiting && (st.State == session.Connecting || st.State == session.Reconnecting || st.State == session.Idle) {
			ui.Spinner(c)
		} else {
			ui.Icon(c, icons.Warning.SVG).Size(14, 14).Shrink(0).TextColor(col)
		}
		text := a.pv(a.statusText(m, cn.host, st, c.Now()))
		if waiting {
			text = m.SecretsLockedTitle()
			if a.unlocked() {
				text = m.Connect()
			}
		}
		ui.Text(c, text).FontSize(theme.Footnote).Grow(1).Shrink(1)
		if cn.kind == layout.Terminal && a.canReconnect(cn) {
			enterKey := keymap.Text(runtime.GOOS, 0, ui.KeyEnter)
			tip := actionLabel
			if !waiting {
				k := a.keyOf(actReconnect)
				tip = m.BannerReconnectHint(enterKey, keymap.Text(runtime.GOOS, k.Mods, k.Key))
			}
			ui.Row(c.Key("banner-key")).Shrink(0).Gap(theme.Space(1)).AlignItems(ui.Center).Tooltip(tip).Children(func() {
				bannerKeyCap(c, col, enterKey)
				ui.Text(c, actionLabel).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
			})
		}
		if waiting {
			if (kit.IconButton{Icon: icons.Key, Label: actionLabel, Size: kit.Small, Disabled: a.unlock.busy}).Clicked(c, "unlock-connection") {
				a.reconnectPane(cn)
			}
		}
		switch st.State {
		case session.Failed, session.Disconnected, session.Exited, session.Reconnecting:
			if cn.kind == layout.Terminal {
				if (kit.IconButton{Icon: icons.Save, Label: m.LogSaveOutput(), Disabled: a.p.SaveFile == nil, Size: kit.Small}).Clicked(c, "save-output") {
					a.saveOutput(cn, m)
				}
			}
			// The record of how the login went, for a report: it names no
			// password, key or answer (session.AuthTrace).
			if trace := session.AuthTrace(st.Err); trace != "" {
				if (kit.IconButton{Icon: icons.Copy, Label: m.CopyAuthTrace(), Size: kit.Small}).Clicked(c, "copy-auth-trace") {
					c.WriteClipboard("PaneSSH " + runtime.GOOS + "/" + runtime.GOARCH + "\n" + trace)
					c.AddToast(ui.Toast{Title: m.Copied(), Type: "success"})
				}
			}
			if session.Classify(st.Err) == session.KindHostChanged {
				if (kit.IconButton{Icon: icons.HostKey, Label: m.HostKeyReview(), Size: kit.Small}).Clicked(c, "review-host-key") {
					a.reviewHostKey(cn)
				}
			}
			if a.canReconnect(cn) {
				if (kit.IconButton{Icon: icons.Reconnect, Label: m.Reconnect(), Size: kit.Small}).Clicked(c, "reconnect") {
					a.reconnectPane(cn)
				}
			}
		}
	})
	if st.State == session.Reconnecting {
		d := st.Retry.Sub(c.Now()) % time.Second
		if d <= 0 {
			d = time.Second
		}
		c.After(d + 50*time.Millisecond)
	}
}

// paneHead is the header row of pane cn, which drags it: lead, what the
// pane is, giving way to the actions down to leadMin wide and cut beyond;
// then the pane's actions, as many as fit (actionBar); then its close
// button, always there.
func (a *App) paneHead(c *ui.Context, cn *conn, m locales.Messages, lead func(), leadMin float32, acts []kit.BarAction, menu func() []kit.MenuEntry) ui.Element {
	row := ui.Row(c.Key("head")).Height(paneHeadHeight).Shrink(0).Padding(0, 6, 0, 10).Gap(8).AlignItems(ui.Center).
		Drag(dragSession{ID: cn.id}).Label(m.PaneActions())
	closeB := kit.IconButton{Icon: icons.Close, Label: m.ClosePane(), Size: kit.Tiny, Danger: true}
	reserve := 10 + 6 + leadMin + 8 + 8 + closeB.Width()
	row.Children(func() {
		ui.Row(c.Key("lead")).Grow(1).Shrink(1).MinWidth(0).Clip().Gap(8).AlignItems(ui.Center).Children(lead)
		a.ActionBar(c, "head:"+strconv.Itoa(cn.id), row.Bounds().W, reserve, 8, acts, menu, m)
		if closeB.Clicked(c, "close") {
			a.closeSoon(cn.id)
		}
	})
	a.tearPane(c, row, cn.id)
	return row
}
