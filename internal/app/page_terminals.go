package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/crypto/ssh"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/runprogress"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The terminals page: a server's page (page_server.go), or all the servers
// one after the other. The active sessions are the terminals open here and
// every tmux session of the servers connected, open or not, each a card a
// click from its terminal.

// liveSession is an active session: an open terminal (cn), a
// tmux session (s) of server h, or both when the terminal is in it.
type liveSession struct {
	h   assets.Host
	tab *layout.Tab
	cn  *conn
	s   *session.TmuxSession
	run runprogress.Progress
	has bool // run says something
}

// liveSessions are the active sessions of the search, by server: with
// only set, those of that server.
func (a *App) liveSessions(only string) []liveSession {
	q := strings.ToLower(strings.TrimSpace(a.winState.shellSearch))
	if only != "" {
		q = ""
	}
	inTmux := map[int]bool{}
	var out []liveSession
	hosts := a.shellHosts()
	if q != "" {
		hosts = a.store.List() // a session's own name may match
	}
	for _, h := range hosts {
		w := a.watches[h.ID]
		if w == nil || !w.connected() || only != "" && h.ID != only {
			continue
		}
		for _, ts := range runningFirst(w.info.Sessions) {
			s := &ts
			row := liveSession{h: h, s: s, cn: a.tmuxPane(h.ID, *s)}
			row.run, row.has = w.runs[s.ID]
			if row.cn != nil {
				inTmux[row.cn.id] = true
				row.tab, _ = a.ws.Locate(row.cn.id)
			}
			out = append(out, row)
		}
	}
	for _, t := range a.ws.Tabs {
		for _, p := range t.Panes() {
			cn := a.conns[p.Item.ID]
			if cn == nil || cn.kind != layout.Terminal || inTmux[cn.id] || only != "" && cn.host.ID != only {
				continue
			}
			out = append(out, liveSession{h: a.liveHost(cn.host), tab: t, cn: cn})
		}
	}
	if q != "" {
		out = slices.DeleteFunc(out, func(s liveSession) bool {
			return !matchesHost(s.h, q) && !strings.Contains(strings.ToLower(a.liveName(s)), q)
		})
	}
	return out
}

// liveName is what the row of s is called: its tmux session, the name its
// tab was given, or its server.
func (a *App) liveName(s liveSession) string {
	switch {
	case s.s != nil:
		return s.s.Name
	case s.tab != nil && s.tab.Title != "":
		return s.tab.Title
	}
	return s.h.Label()
}

// navServer is the server whose page the Terminal tab opens: last, the one
// shown last, while it is still saved, else the only remote server; "" for
// the page of them all.
func (a *App) navServer(last string) string {
	if a.settings.SkipSessionPicker {
		return ""
	}
	if h, ok := a.host(last); ok && !isLocal(h.ID) {
		return h.ID
	}
	only := ""
	for _, h := range a.store.List() {
		if isLocal(h.ID) {
			continue
		}
		if only != "" {
			return ""
		}
		only = h.ID
	}
	return only
}

// shellNavGo is a click on page tab of the top bar. The Terminal tab shows a
// server's page, the same a card of the metrics opens.
func (a *App) shellNavGo(tab int) {
	last := a.winState.lastServer
	a.shellGo(tab)
	if tab != shellTerminalsTab {
		return
	}
	if id := a.navServer(last); id != "" {
		a.shellOpenServer(id)
	}
}

// manyServers reports whether the page of all the servers has more than the
// page of its only server.
func (a *App) manyServers() bool {
	hosts := a.store.List()
	if len(hosts) != 1 {
		return true
	}
	for _, s := range a.liveSessions("") {
		if s.h.ID != hosts[0].ID {
			return true
		}
	}
	return false
}

// serverTabsMin is the least width of the start of the top bar with the
// servers in it: the round button, their menu and an update.
const serverTabsMin = 230

// serverTabs are the servers in the top bar over the page of one, cur, or of
// all of them, "": each a click from its page while they fit there, else a
// menu of them.
func (a *App) serverTabs(c *ui.Context, m locales.Messages, tok theme.Tokens, cur string) {
	var hosts []assets.Host
	names := m.ShellAllServers()
	for _, h := range a.sortedHosts("") {
		if !isLocal(h.ID) {
			hosts = append(hosts, h)
			names += "\n" + a.shellHostLabel(h)
		}
	}
	w := a.winState
	chip := func(key, label string, on bool, lead func(fg ui.Color), more *icons.Icon) ui.Element {
		b := ui.ButtonBase(c.Key("servertab:"+key)).Label(label).Height(36).Padding(0, theme.Space(3)).Gap(theme.Space(2)).Shrink(0).
			Radius(theme.Capsule).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		fg := tok.Text
		switch {
		case on:
			b.Background(tok.Accent.Alpha(0.2)).Border(1, tok.Accent.Alpha(0.6))
			fg = tok.Accent
		case b.Pressed():
			b.Background(tok.SurfacePressed).Border(1, tok.Line)
		case b.Hovered():
			b.Background(tok.SurfaceHover).Border(1, tok.Line)
		default:
			b.Background(tok.Inset).Border(1, tok.Inset)
		}
		b.Children(func() {
			lead(fg)
			ui.Text(c, label).FontSize(theme.Footnote).FontWeight(600).TextColor(fg).SingleLine().MaxWidth(150).Shrink(1).MinWidth(0)
			if more != nil {
				ui.Icon(c, more.SVG).Size(16, 16).Shrink(0).TextColor(fg)
			}
		})
		return b
	}
	badge := func(h assets.Host) {
		v := a.viewHost(h)
		hostBadge(c, tok, h, 22, v.st.State, v.known)
	}
	allIcon := func(fg ui.Color) { ui.Icon(c, icons.CardStyle.SVG).Size(17, 17).Shrink(0).TextColor(fg) }
	openAll := func() {
		a.shellGo(shellTerminalsTab)
		w.lastServer = ""
		c.Invalidate()
	}
	open := func(id string) {
		a.shellOpenServer(id)
		w.fromMetrics = false
		c.Invalidate()
	}

	bar := ui.Row(c.Key("servertabs")).Grow(1).Shrink(1).Basis(0).MinWidth(0).AlignItems(ui.Center)
	if w.tabNames != names {
		// Drawn once to see how wide they are.
		w.tabNames, w.tabsWidth = names, 0
	}
	if w.tabsWidth > bar.Bounds().W {
		bar.Children(func() {
			label, icon := m.ShellAllServers(), allIcon
			if h, ok := a.host(cur); ok {
				label, icon = a.shellHostLabel(h), func(ui.Color) { badge(h) }
			}
			b := chip("menu", label, true, icon, icons.Collapse).Shrink(1).MinWidth(0)
			a.DropDown(c, "servertabs", b, false, func() []kit.MenuEntry {
				out := []kit.MenuEntry{{Icon: icons.CardStyle, Label: m.ShellAllServers(), Checked: cur == "", Do: openAll}, kit.MenuSep}
				for _, h := range hosts {
					out = append(out, kit.MenuEntry{Icon: icons.Host, Label: a.shellHostLabel(h), Checked: cur == h.ID, Do: func() { open(h.ID) }})
				}
				return out
			})
		})
		return
	}
	bar.Clip().Children(func() {
		row := ui.Row(c.Key("chips")).Shrink(0).Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
			if chip("", m.ShellAllServers(), cur == "", allIcon, nil).Clicked() {
				openAll()
			}
			for _, h := range hosts {
				b := chip(h.ID, a.shellHostLabel(h), cur == h.ID, func(ui.Color) { badge(h) }, nil)
				a.ContextMenu(b, func() []kit.MenuEntry { return a.shellHostEntries(m, h) })
				if b.Clicked() {
					open(h.ID)
				}
			}
		})
		if width := row.Bounds().W; width > 0 {
			w.tabsWidth = width
		} else {
			c.AnimationFrame()
		}
	})
}

// shellTerminalsPage is every server, as its own page shows it: the sessions
// on it as cards, under its row.
func (a *App) shellTerminalsPage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	if id := a.navServer(""); id != "" && !a.manyServers() {
		// As the app starts on this page: its only server's says it all.
		a.winState.shellView, a.winState.shellHost = shellViewServer, id
		c.Invalidate()
		return
	}
	for _, w := range a.watches {
		a.peekTmux(c, w)
	}
	ui.Column(c.Key("shellterminals")).Fill().MinHeight(0).Children(func() {
		ui.Scroll(c.Key("shellscroll")).Grow(1).Shrink(1).MinHeight(0).FillWidth().
			Padding(theme.Space(1), pageEdge(c), theme.Space(6), pageEdge(c)).Children(func() {
			live, hosts := a.liveSessions(""), a.shellHosts()
			of := map[string][]liveSession{}
			for _, s := range live {
				if of[s.h.ID] == nil && !slices.ContainsFunc(hosts, func(h assets.Host) bool { return h.ID == s.h.ID }) {
					hosts = append(hosts, s.h) // found by its session, or not saved
				}
				of[s.h.ID] = append(of[s.h.ID], s)
			}
			if len(hosts) == 0 {
				a.shellEmptyHosts(c, m, tok)
				return
			}
			a.eachGroup(c, m, tok, hosts, func(g hostGroup) {
				for _, h := range g.hosts {
					ui.Column(c.Key("server:" + h.ID)).FillWidth().Gap(theme.Space(3)).Children(func() {
						a.serverRow(c, m, tok, h)
						a.sessionCards(c, m, tok, of[h.ID])
					})
				}
			})
		})
	})
}

// key is the key of a session's card: its tmux session's, else its terminal's.
func (s liveSession) key() string {
	if s.s != nil {
		return "tmux:" + s.h.ID + ":" + s.s.ID
	}
	return "pane:" + strconv.Itoa(s.cn.id)
}

// openLive shows the session of a card.
func (a *App) openLive(s liveSession) {
	if s.s != nil {
		a.openTmux(s.h.ID, *s.s)
		return
	}
	a.showPane(s.cn)
}

// runTitle is how far a job is in words: its epoch, else its percentage.
func runTitle(m locales.Messages, p runprogress.Progress) string {
	if p.Epochs > 0 {
		return m.ShellEpoch(strconv.Itoa(p.Epoch), strconv.Itoa(p.Epochs))
	}
	return fmt.Sprintf("%.0f%%", p.Pct)
}

// liveEntries is the menu of an active session: its tab's when it is
// open, and what can be done to its tmux session.
func (a *App) liveEntries(m locales.Messages, s liveSession) []kit.MenuEntry {
	if a.p.Phone {
		return a.phoneLiveEntries(m, s)
	}
	var out []kit.MenuEntry
	if s.s != nil {
		out = a.tmuxEntries(m, s.h.ID, *s.s)
	}
	if s.tab == nil {
		return out
	}
	for i, t := range a.ws.Tabs {
		if t == s.tab {
			if len(out) > 0 {
				out = append(out, kit.MenuSep)
			}
			return append(out, a.tabEntries(m, i)...)
		}
	}
	return out
}

func (a *App) tmuxEntries(m locales.Messages, hostID string, s session.TmuxSession) []kit.MenuEntry {
	return []kit.MenuEntry{
		{Icon: icons.Terminal, Label: m.ShellAttach(), Do: func() { a.openTmux(hostID, s) }},
		{Icon: icons.OpenInTab, Label: m.TmuxOpenTab(), Do: func() {
			mark := markOf(s, time.Now())
			if _, err := a.openTerminal(hostID, func(cn *conn) {
				if cn.start != nil {
					cn.start.mark = mark
				}
			}); err != nil {
				a.shellError(err)
			}
		}},
		{Icon: icons.Rename, Label: m.TmuxRename(), Do: func() { a.shellTmuxForm(hostID, &s) }},
		kit.MenuSep,
		{Icon: icons.Delete, Label: m.TmuxKill(), Danger: true, Do: func() { a.killAsk, a.killHost, a.killID = true, hostID, s.ID }},
	}
}

// shellTmuxForm opens the sheet creating a tmux session on server hostID,
// or renaming s, on the tmux panel's state as the server's watch has it.
func (a *App) shellTmuxForm(hostID string, s *session.TmuxSession) {
	w := a.watches[hostID]
	if !w.connected() {
		return
	}
	if a.tmux == nil {
		a.tmux = &tmuxState{open: map[string]bool{}}
	}
	d := a.tmux
	d.gen++
	d.conn, d.connects, d.tag, d.running, d.busy, d.err = w.c.id, w.status().Connects, "", false, "", nil
	d.info, d.read = w.info, true
	a.openTmuxForm(w.c, s)
	if s == nil {
		d.form.where = tmuxOpenTab
	}
}

// shellTmuxFormView is that sheet, over the page of any server.
func (a *App) shellTmuxFormView(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	if a.tmux == nil || !a.tmux.formOpen {
		return
	}
	if tc := a.conns[a.tmux.conn]; tc != nil && tc.kind == kindWatch {
		a.tmuxFormView(c, m, tok, tc)
		if !a.tmux.formOpen {
			if w := a.watches[tc.host.ID]; w != nil {
				w.peekAgain()
			}
		}
	}
}

// shellKillView asks before a tmux session ends, with what runs in it.
func (a *App) shellKillView(c *ui.Context, m locales.Messages) {
	a.shellTmuxFormView(c, m, kit.Tokens(c))
	if !a.killAsk {
		return
	}
	w := a.watches[a.killHost]
	s, ok := session.TmuxSession{}, false
	if w != nil {
		s, ok = w.info.Session(a.killID)
	}
	if !ok {
		a.killAsk = false
		return
	}
	msg := m.TmuxKillConfirm(a.pv(s.Name))
	if s.Attached > 0 {
		msg = m.TmuxKillConfirmAttached(a.pv(s.Name))
	}
	if !s.Idle() {
		msg = m.ShellKillRunning(s.Command) + " " + msg
	}
	if ui.AlertDialog(c, &a.killAsk, m.TmuxKill(), msg, m.Cancel(), m.TmuxEnd()) == 1 {
		id := s.ID
		a.watchRun(w, func(ctx context.Context, client *ssh.Client) error { return session.TmuxKill(ctx, client, id) }, nil)
	}
}

// serverRow is a server of the page: a click opens its own page, the
// round button a new terminal.
func (a *App) serverRow(c *ui.Context, m locales.Messages, tok theme.Tokens, h assets.Host) {
	v := a.viewHost(h)
	name, detail := a.shellHostLabel(h), a.pv(h.Target())
	if !strings.HasSuffix(h.Target(), ":"+strconv.Itoa(h.Port)) {
		detail += ":" + strconv.Itoa(h.Port)
	}
	b := kit.ListRow(c, tok, "server:"+h.ID, name+" "+detail).Radius(kit.GroupRadius)
	a.drags(b, dragHost{h.ID})
	if !b.Hovered() && !b.Pressed() {
		b.Background(tok.Inset)
	} else {
		kit.HoverFill(b, tok)
	}
	n := len(a.liveSessions(h.ID))
	b.Children(func() {
		hostBadge(c, tok, h, 38, v.st.State, v.known)
		kit.RowTexts(c, tok, name, detail, func() {
			favoriteMark(c, tok, h)
			if text, failed := a.connectText(m, v, c.Now()); failed {
				ui.Text(c, text).FontSize(theme.Caption).TextColor(tok.Danger).SingleLine().Shrink(1).MinWidth(0)
			} else if v.known && !v.up && text != "" {
				ui.Spinner(c)
			}
		})
		if n > 0 {
			ui.Row(c.Key("live")).Height(26).Padding(0, theme.Space(2.5)).Gap(theme.Space(1.5)).Radius(theme.Capsule).AlignItems(ui.Center).Shrink(0).
				Background(tok.Success.Alpha(0.16)).Children(func() {
				kit.Dot(c, tok.Success)
				ui.Text(c, strconv.Itoa(n)).FontSize(theme.Footnote).FontWeight(600).TextColor(tok.Success).SingleLine()
			})
		}
		label := m.ShellNewTerminal()
		t := ui.ButtonBase(c.Key("newterm")).Label(label).Tooltip(label).Size(36, 36).Shrink(0).Radius(18).Center().Cursor(ui.CursorPointer)
		switch {
		case t.Pressed():
			t.Background(tok.Accent.Alpha(0.35))
		case t.Hovered():
			t.Background(tok.Accent.Alpha(0.26))
		default:
			t.Background(tok.Accent.Alpha(0.14))
		}
		t.Children(func() { ui.Icon(c, icons.Terminal.SVG).Size(18, 18).TextColor(tok.Accent) })
		if t.Clicked() {
			a.winState.shellHost = ""
			a.shellOpenTerminal(h.ID)
			c.Invalidate()
		}
	})
	a.ContextMenu(b, func() []kit.MenuEntry { return a.shellHostEntries(m, h) })
	if b.Clicked() {
		if a.settings.SkipSessionPicker {
			a.winState.shellHost = ""
			a.shellOpenTerminal(h.ID)
		} else {
			a.shellOpenServer(h.ID)
		}
		c.Invalidate()
	}
}

// shellHostEntries is a server's menu, with its connection to the
// dashboard first.
func (a *App) shellHostEntries(m locales.Messages, h assets.Host) []kit.MenuEntry {
	if a.p.Phone {
		return a.phoneHostEntries(m, h)
	}
	out := a.hostEntries(m, h)
	if isLocal(h.ID) {
		return out
	}
	w := a.watches[h.ID]
	if w.connected() {
		return append([]kit.MenuEntry{
			{Icon: icons.Disconnect, Label: m.ShellDisconnect(), Do: func() { a.closeWatch(h.ID) }}, kit.MenuSep}, out...)
	}
	return append([]kit.MenuEntry{
		{Icon: icons.AutoConnect, Label: m.ShellConnect(), Do: func() { a.openWatch(h.ID) }}, kit.MenuSep}, out...)
}
