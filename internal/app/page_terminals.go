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

// The terminals page: what runs, then where. The active sessions are the
// terminals open here and every tmux session of the servers connected,
// open or not, each a click from its terminal; the servers follow.

// liveSession is a row of the active sessions: an open terminal (cn), a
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

func (a *App) shellTerminalsPage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	for _, w := range a.watches {
		a.peekTmux(c, w)
	}
	a.shellPage(c, "shellterminals", m.Terminal(), func() {
		w := a.winState
		live, hosts := a.liveSessions(""), a.shellHosts()
		ui.Column(c).Gap(theme.Space(2.5)).FillWidth().Children(func() {
			if a.sectionHead(c, m, tok, "live", m.ShellActiveSessions(), nil, tok.Success, len(live), &w.shellFolded) && len(live) == 0 {
				ui.Text(c.Key("none"), m.ShellNoSessions()).FontSize(theme.Footnote).TextColor(tok.TextMuted).Margin(0, 0, 0, theme.Space(5))
			}
			if !w.shellFolded {
				for _, s := range live {
					a.liveRow(c, m, tok, s)
				}
			}
			ui.Box(c.Key("gap")).Height(theme.Space(2)).Shrink(0)
			a.sectionHead(c, m, tok, "servers", m.ShellServers(), icons.Host, tok.Accent, len(hosts), nil)
			if len(hosts) == 0 {
				a.shellEmptyHosts(c, m, tok)
				return
			}
			a.eachGroup(c, m, tok, hosts, func(g hostGroup) {
				for _, h := range g.hosts {
					a.serverRow(c, m, tok, h)
				}
			})
		})
	})
}

// sectionHead names a section of the page, with how many it holds; folded,
// when set, is turned by the arrow at its end. It reports whether the
// section shows.
func (a *App) sectionHead(c *ui.Context, m locales.Messages, tok theme.Tokens, key, title string, ic *icons.Icon, col ui.Color, n int, folded *bool) bool {
	ui.Row(c.Key("section:"+key)).Height(32).Shrink(0).Padding(0, theme.Space(4), 0, theme.Space(4)).Gap(theme.Space(2)).AlignItems(ui.Center).FillWidth().Children(func() {
		if ic != nil {
			ui.Icon(c, ic.SVG).Size(17, 17).Shrink(0).TextColor(col)
		} else {
			kit.Dot(c, col)
		}
		ui.Text(c, title).FontSize(theme.Title3).FontWeight(600).SingleLine()
		if n > 0 {
			kit.CountBadge(c, col, n)
		}
		ui.Spacer(c)
		if folded != nil {
			arrow, label := icons.Collapse, m.ShellFold()
			if *folded {
				arrow, label = icons.Submenu, m.ShellUnfold()
			}
			if (kit.IconButton{Icon: arrow, Label: label, Size: kit.Small}).Clicked(c, "fold:"+key) {
				*folded = !*folded
			}
		}
	})
	return folded == nil || !*folded
}

// liveKey is the row's key: its tmux session's, else its terminal's.
func (s liveSession) key() string {
	if s.s != nil {
		return "tmux:" + s.h.ID + ":" + s.s.ID
	}
	return "pane:" + strconv.Itoa(s.cn.id)
}

// openLive shows the session of a row.
func (a *App) openLive(s liveSession) {
	if s.s != nil {
		a.openTmux(s.h.ID, *s.s)
		return
	}
	a.showPane(s.cn)
}

func (a *App) liveRow(c *ui.Context, m locales.Messages, tok theme.Tokens, s liveSession) {
	name, detail := a.pv(a.liveName(s)), a.shellHostLabel(s.h)
	st := session.Connected
	if s.s == nil {
		detail += " · " + a.pv(s.h.Target())
		if s.cn.s != nil {
			st = s.cn.s.Status().State
		}
	} else if s.s.Idle() {
		detail += " · " + m.ShellIdle()
	} else {
		detail += " · " + s.s.Command
	}
	b := kit.ListRow(c, tok, "live:"+s.key(), name+" "+detail).Radius(kit.GroupRadius)
	if !b.Hovered() && !b.Pressed() {
		b.Background(tok.Inset)
	} else {
		kit.HoverFill(b, tok)
	}
	if s.cn != nil {
		b.Drag(dragSession{ID: s.cn.id})
	}
	b.Children(func() {
		if s.tab != nil {
			if tint, ok := tok.TintNamed(s.tab.Color); ok {
				ui.Box(c.Key("tabcolor")).Size(4, 34).Shrink(0).Radius(2).Background(tint)
			}
		}
		hostBadge(c, tok, s.h, 38, st, true)
		kit.RowTexts(c, tok, name, detail, func() {
			if s.s != nil {
				tmuxBadge(c, tok)
				if s.cn != nil {
					kit.TintBadge(c, "open", nil, tok.Accent, m.ShellOpened())
				}
			}
			if a.jobDone(s) {
				kit.TintBadge(c, "done", icons.Check, tok.Accent, m.JobDone())
			}
		})
		if s.has {
			runSummary(c, m, tok, s.run)
		}
		kit.Chevron(c, tok)
	})
	a.ContextMenu(b, func() []kit.MenuEntry { return a.liveEntries(m, s) })
	if b.Clicked() {
		a.winState.shellHost = ""
		a.openLive(s)
		c.Invalidate()
	}
}

// runTitle is how far a job is in words: its epoch, else its percentage.
func runTitle(m locales.Messages, p runprogress.Progress) string {
	if p.Epochs > 0 {
		return m.ShellEpoch(strconv.Itoa(p.Epoch), strconv.Itoa(p.Epochs))
	}
	return fmt.Sprintf("%.0f%%", p.Pct)
}

// runSummary is how far a job is at the end of a row: the words, and its
// bar under them.
func runSummary(c *ui.Context, m locales.Messages, tok theme.Tokens, p runprogress.Progress) {
	ui.Column(c.Key("run")).Width(170).Shrink(0).Gap(theme.Space(1.5)).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, runTitle(m, p)).FontSize(theme.Footnote).FontWeight(600).TextColor(tok.Success).SingleLine()
			end := fmt.Sprintf("%.0f%%", p.Done()*100)
			if p.Epochs == 0 {
				// The percentage is the title already.
				if end = ""; p.Left != "" {
					end = m.ShellTimeLeft(p.Left)
				}
			}
			ui.Text(c, end).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
		})
		kit.ThinBar(c, p.Done(), tok.Success, 5).FillWidth()
	})
}

// liveEntries is the menu of an active session: its tab's when it is
// open, and what can be done to its tmux session.
func (a *App) liveEntries(m locales.Messages, s liveSession) []kit.MenuEntry {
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
	b := kit.ListRow(c, tok, "server:"+h.ID, name+" "+detail).Radius(kit.GroupRadius).Drag(dragHost{h.ID})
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
