package app

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/data/settings"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The shell is the interface around the workspace: a top bar with the
// four pages of the dashboard (metrics, terminals, files and more), and
// under it one view: the page's list, a page of the settings, a server's
// own page with its tmux sessions, the form of a server, this computer's
// files, or the workspace content opened from them, as a terminal or the
// assistant. The panes, the connections and the features are the
// workspace's.
//
//	page_frame.go            the frame, the top bar, navigation
//	page_content.go       the workspace content and its part of the top bar
//	page_tabs.go       the tabs, and opening several terminals or files
//	page_parts.go         what the pages are built of: groups, rows, rings, badges
//	page_metrics.go    the metrics page and its cards
//	page_terminals.go  the sessions of all the servers, and choosing one
//	page_server.go     a server's page: its tmux sessions, live
//	page_files.go      the files page and this computer's files
//	page_more.go       the More page, and the servers to edit
//	settings_group.go            the pages of the settings
//	ai_chat.go         the assistant as a page
//	host_form.go   the form adding or editing a server
//	host_watch.go        the connections the dashboard reads servers through

// dashboard is what the pages of the dashboard read servers through. App
// embeds it.
type dashboard struct {
	// tmuxWarned are the hosts whose terminals were told that their
	// server has no tmux, by ID
	tmuxWarned map[string]bool
	// usage, docker, tmux and hist are what the usage, Docker, tmux and
	// command history panels read
	usage *usageState
	tmux  *tmuxState
	// watches are the dashboard's connections to the servers, by host ID,
	// and rateHist their recent network and disk rates (see host_watch.go).
	watches  map[string]*hostWatch
	rateHist map[string]*rateHistory
	// sessionFocus is the terminal each tab focused last, by tab ID: what
	// the top bar is about and the files beside follow while another pane
	// has the focus.
	sessionFocus map[int]int
	// killAsk asks before the tmux session killID of server killHost ends.
	killAsk          bool
	killHost, killID string
	// metrics are the host collectors, by the host's pool key. One per
	// host, shared by its terminal panes. The channel is not a pool
	// reference. metMu guards the map and minimized; sessions stay on
	// the UI thread.
	metrics   map[string]*session.Collector
	metMu     sync.Mutex
	minimized bool
}

// The pages, in the order of the top bar.
const (
	shellMetricsTab = iota
	shellTerminalsTab
	shellFilesTab
	shellMoreTab
	shellTabCount
)

// shellView is what the shell shows under its top bar.
type shellView int

const (
	shellViewPage    shellView = iota // the list of the page chosen
	shellViewContent                  // the active tab of the workspace
	shellViewServer                   // the page of server shellHost
	shellViewLocal                    // this computer's files
)

// barTrailMin is the least width of the end of the top bar over a list: a
// round button, its search and the window's buttons.
const barTrailMin = 290

// shellBarHeight is the height of the shell's top bar, shellIcon the size
// of its buttons' icons.
const (
	shellBarHeight = 56
	shellIcon      = 20
)

// shellGo shows page tab's list.
func (a *App) shellGo(tab int) {
	w := a.winState
	if a.inSettings() {
		a.closeSettings()
		a.focusReq = 0
	}
	a.prefSearch.query = ""
	w.shellTab, w.shellView, w.shellHost, w.shellSearch, w.fromMetrics = tab, shellViewPage, "", "", false
	if !a.settings.ForgetPage && a.settings.LastPage != tab {
		s := a.settings
		s.LastPage = tab
		_ = a.ApplySettings(s) // only where to start next time
	}
}

// shellShowContent shows the workspace content, under page tab.
func (a *App) shellShowContent(tab int) {
	w := a.winState
	if w == nil {
		return
	}
	if tab != shellTerminalsTab {
		w.shellHost = ""
	}
	w.shellTab, w.shellView = tab, shellViewContent
}

// shellBack leaves what shows for the page it was opened from.
func (a *App) shellBack() {
	w := a.winState
	if w.shellView == shellViewContent && w.shellHost != "" {
		if _, ok := a.host(w.shellHost); ok {
			w.shellView = shellViewServer
			return
		}
	}
	if w.shellView == shellViewServer {
		w.lastServer = ""
		if w.fromMetrics {
			w.shellTab, w.fromMetrics = shellMetricsTab, false
		}
	}
	w.shellView, w.shellHost = shellViewPage, ""
}

// shellOpenServer shows the page of server id, connecting to it.
func (a *App) shellOpenServer(id string) {
	h, ok := a.host(id)
	if !ok {
		return
	}
	if isLocal(h.ID) {
		a.shellOpenTerminal(id) // a terminal or a desktop is all it has
		return
	}
	w := a.winState
	w.shellTab, w.shellView, w.shellHost, w.lastServer = shellTerminalsTab, shellViewServer, id, id
	a.openWatch(id)
}

// shellFrame is the whole shell window: the top bar, the secrets banner
// when needed, and the view.
func (a *App) shellFrame(c *ui.Context, m locales.Messages, tok theme.Tokens, clear bool) ui.Element {
	w := a.winState
	a.settleShell()
	return ui.Column(c.Key("shell")).Fill().TextColor(tok.Text).Children(func() {
		a.shellTitleBar(c, m, tok, clear)
		if a.showSecretsStatus() {
			a.secretsBanner(c, m, tok)
		}
		main := ui.Column(c.Key("shellmain")).Grow(1).Shrink(1).MinWidth(0).MinHeight(0).FillWidth().
			Background(a.contentFill(tok.Canvas, canvasAlpha))
		a.skinBackdrop(c, main, tok)
		main.Children(func() {
			switch {
			case a.shellFormOpen():
				a.shellHostForm(c, m, tok)
				return
			case a.inSettings():
				a.prefsView(c, m, tok)
				return
			}
			switch w.shellView {
			case shellViewContent:
				a.shellContentView(c, m, tok)
			case shellViewServer:
				a.shellServerPage(c, m, tok)
			case shellViewLocal:
				a.shellLocalPage(c, m, tok)
			default:
				a.shellPageView(c, m, tok)
			}
		})
		a.shellKillView(c, m)
	})
}

// settleShell leaves what is no longer there: a page that is none, a tab or
// a server gone.
func (a *App) settleShell() {
	w := a.winState
	if w.shellTab < 0 || w.shellTab >= shellTabCount {
		w.shellTab = shellMetricsTab
	}
	switch w.shellView {
	case shellViewContent:
		if w.ws.ActiveTab() == nil {
			a.shellBack()
		}
	case shellViewServer:
		if _, ok := a.host(w.shellHost); !ok {
			a.shellBack()
		}
	}
}

func (a *App) shellPageView(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	switch a.winState.shellTab {
	case shellMetricsTab:
		a.shellMetricsPage(c, m, tok)
	case shellTerminalsTab:
		a.shellTerminalsPage(c, m, tok)
	case shellFilesTab:
		a.shellFilesPage(c, m, tok)
	default:
		a.shellMorePage(c, m, tok)
	}
}

// shellTitleBar is the top bar: a round button at each end for what the
// page needs most, the pages in the middle of the window, and the
// window's own buttons.
func (a *App) shellTitleBar(c *ui.Context, m locales.Messages, tok theme.Tokens, clear bool) {
	bar := c.TitleBar()
	row := ui.Row(c.Key("shellbar")).Height(max(bandHeight(c), shellBarHeight)).Shrink(0).FillWidth().AlignItems(ui.Center).
		DragWindow().Padding(0, toolbarTrail(bar), 0, bar.Left+theme.Space(4)).Gap(theme.Space(2))
	if a.winState.shellView == shellViewContent && !a.inSettings() && !a.shellFormOpen() {
		// The keys stay the terminal's while the bar is pressed. The other
		// views have a search field in it, which takes them.
		row.KeepFocus()
	}
	if a.hasBackground() || !clear {
		row.Background(a.chromeFill(tok.Canvas))
	}
	a.skinBackdrop(c, row, tok)
	row.Children(func() {
		// The two sides share the room left evenly, which keeps the pages in
		// the middle while there is some.
		lead := ui.Row(c.Key("shellbarlead")).Grow(1).Shrink(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Gap(theme.Space(2))
		lead.Children(func() {
			a.shellBarLead(c, m, tok)
			w := a.winState
			if a.shellFormOpen() || w.shellView == shellViewContent && !a.inSettings() {
				return // no room
			}
			servers := !a.inSettings() && w.shellTab == shellTerminalsTab && a.manyServers()
			if servers {
				lead.MinWidth(serverTabsMin) // the search gives way
				a.serverTabs(c, m, tok, w.shellHost)
			}
			a.updatePill(c, m, tok, servers)
		})
		a.shellNav(c, m, tok)
		// The end keeps what its buttons need, for the window's own to stay
		// in the window; the pages give way to them.
		trail := ui.Row(c.Key("shellbartrail")).Grow(1).Shrink(1).Basis(0).AlignItems(ui.Center).Justify(ui.End)
		trail.Children(func() {
			in := ui.Row(c.Key("in")).Shrink(1).MinWidth(0).AlignItems(ui.Center).Gap(theme.Space(2)).Children(func() {
				a.shellBarTrail(c, m, tok, row.Bounds().W)
				windowButtons(c, m, tok, a.win, a.maximized)
			})
			if a.winState.shellView == shellViewContent && !a.inSettings() && !a.shellFormOpen() {
				in.Shrink(0)
				trail.MinWidth(in.Bounds().W)
			} else {
				trail.MinWidth(barTrailMin) // the search shrinks to it
			}
		})
	})
}

// shellBarLead is the button at the start of the top bar: back, or on a
// page's list what orders or widens it.
func (a *App) shellBarLead(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	w := a.winState
	if a.shellFormOpen() {
		if kit.RoundButton(c, tok, "shell:formback", icons.Previous, m.ShellBack(), false) {
			a.editing = false
		}
		return
	}
	if a.inSettings() {
		if kit.RoundButton(c, tok, "settings:back", icons.Previous, m.Back(), false) {
			a.settingsBack()
			c.Invalidate()
		}
		return
	}
	if w.shellView != shellViewPage && (w.shellView != shellViewServer || w.fromMetrics || a.manyServers()) {
		if kit.RoundButton(c, tok, "shell:back", icons.Previous, m.ShellBack(), false) {
			a.shellBack()
			c.Invalidate()
		}
		if cn := a.chatConn(); cn != nil {
			a.chatBarLead(c, m, tok, cn)
		} else if w.shellView == shellViewContent {
			a.contentBarLead(c, m, tok)
		}
		return
	}
	switch w.shellTab {
	case shellMetricsTab:
		ic, label := icons.SortAsc, m.ShellSortDesc()
		if a.settings.ServerSort == settings.ServerSortDesc {
			ic, label = icons.SortDesc, m.ShellSortAsc()
		}
		if kit.RoundButton(c, tok, "shell:sort", ic, label, true) {
			a.shellSet(func(s *settings.Settings) {
				if s.ServerSort == "" {
					s.ServerSort = settings.ServerSortDesc
				} else {
					s.ServerSort = ""
				}
			})
		}
	case shellTerminalsTab:
		if kit.RoundButton(c, tok, "shell:quick", icons.Plane, m.QuickConnect(), true) {
			a.OpenQuickConnect()
		}
	case shellFilesTab:
		if kit.RoundButton(c, tok, "shell:filesettings", icons.Settings, m.ShellFileSettings(), true) {
			a.openSettings(prefFiles)
		}
	}
}

// shellBarTrail is the end of the top bar, before the window's buttons:
// what adds, and the search of a list, or what is done most with the
// workspace content. width is the bar's.
func (a *App) shellBarTrail(c *ui.Context, m locales.Messages, tok theme.Tokens, width float32) {
	w := a.winState
	switch {
	case a.shellFormOpen():
		if kit.TextButton(c, tok, "shell:formsave", m.Save()) {
			a.SaveForm(m)
		}
		return
	case a.inSettings():
		if label, add := a.prefAdd(m, a.prefNow()); add != nil && kit.RoundButton(c, tok, "settings:add", icons.Add, label, true) {
			add()
		}
		if a.prefNow() == prefKnownHosts && a.known != nil && len(a.known.List()) > 0 {
			barSearch(c, m, tok, "kh:search", &a.khQuery, m.SearchHosts())
		}
		return
	case w.shellView == shellViewContent:
		if cn := a.chatConn(); cn != nil {
			a.chatBarTrail(c, m, tok, cn)
		} else {
			a.contentBarTrail(c, m, tok, width)
		}
		return
	case w.shellView == shellViewServer:
		if kit.RoundButton(c, tok, "shell:termsettings", icons.Settings, m.ShellTerminalSettings(), true) {
			a.openSettings(prefTerminal)
		}
		return
	case w.shellView == shellViewLocal:
		a.shellSearchField(c, m, tok, m.SearchLocalFiles())
		return
	}
	switch w.shellTab {
	case shellMetricsTab:
		a.shellAddButton(c, m, tok)
	case shellTerminalsTab:
		if kit.RoundButton(c, tok, "shell:termsettings", icons.Settings, m.ShellTerminalSettings(), true) {
			a.openSettings(prefTerminal)
		}
		a.shellSearchField(c, m, tok, m.ShellSearchServers())
	case shellFilesTab:
		a.shellAddButton(c, m, tok)
		a.shellSearchField(c, m, tok, m.ShellSearchServers())
	default:
		a.settingsSearchField(c, m, tok)
	}
}

func (a *App) shellNav(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	w := a.winState
	labels := []string{m.ShellMetrics(), m.Terminal(), m.Sftp(), m.ShellMore()}
	nav := kit.Glass(ui.Row(c.Key("shellnav")).Shrink(0).Height(40).Padding(3).AlignItems(ui.Stretch).Radius(theme.Capsule), tok)
	nav.Children(func() {
		mark := kit.MarkOf(c, nav)
		next, dragged := -1, false // the page to go to, and whether the mark was dragged there
		paint, on := func(p *ui.Painter, r ui.Rect, radius float32) { p.Fill(r, kit.NavChosen(tok), radius) }, tok.Accent
		if chosen := a.skin().chosen; chosen != nil {
			paint, on = chosen(c, nav, tok, w.shellView != shellViewPage || a.inSettings())
		}
		for i, label := range labels {
			b := ui.ButtonBase(c.Key("shelltab:"+strconv.Itoa(i))).Label(label).Padding(0, theme.Space(4)).
				Radius(theme.Capsule).AlignItems(ui.Center).Shrink(0).Cursor(ui.CursorPointer)
			fg := kit.Mix(tok.Text, on, float64(mark.Over(b, i == w.shellTab)))
			switch {
			case i == w.shellTab:
				if to, ok := mark.Show(b, i, paint); ok {
					next, dragged = to, true
				}
			case b.Pressed():
				b.Background(tok.Press)
			case b.Hovered():
				b.Background(tok.Hover)
			}
			b.Children(func() {
				ui.Text(c, label).FontSize(theme.Body).FontWeight(600).TextColor(fg).SingleLine()
			})
			if b.Clicked() && next < 0 {
				next = i
			}
		}
		if next >= 0 && (next != w.shellTab || !dragged) {
			if a.shellFormOpen() {
				a.editing = false
			}
			a.shellNavGo(next)
			c.Invalidate()
		}
	})
}

func (a *App) shellAddButton(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	kit.Glass(ui.Row(c.Key("shelladd")).Shrink(0).Size(40, 40).Radius(theme.Capsule).Center(), tok).Children(func() {
		a.MenuButton(c, "shell:add", kit.IconButton{Icon: icons.Add, Label: m.ShellAdd(), Size: 22, Prominent: true}, func() []kit.MenuEntry {
			return []kit.MenuEntry{
				{Icon: icons.Add, Label: m.ShellAdd(), Do: func() { a.editHost(nil) }},
				{Icon: icons.Quick, Label: m.QuickConnect(), Do: a.OpenQuickConnect},
				{Icon: icons.LocalShell, Label: m.LocalTerminal(), Do: func() { a.shellOpenLocalTerminal() }},
				{Icon: icons.Import, Label: m.ImportSSHConfig(), Do: func() { a.OpenImport(m, "") }},
			}
		})
	})
}

func (a *App) shellSearchField(c *ui.Context, m locales.Messages, tok theme.Tokens, placeholder string) {
	in := barSearch(c, m, tok, "shellsearch", &a.winState.shellSearch, placeholder)
	if a.winState.searchFocus {
		a.winState.searchFocus = false
		in.Focus()
	}
}

// barSearch is a search field in the top bar, editing *q; Escape empties
// it. It returns the field.
func barSearch(c *ui.Context, m locales.Messages, tok theme.Tokens, key string, q *string, placeholder string) ui.Element {
	var in ui.Element
	kit.Glass(ui.Row(c.Key(key)).Width(220).MinWidth(100).Shrink(1).Height(kit.BarButton).Padding(0, theme.Space(1), 0, theme.Space(3)).
		Gap(theme.Space(2)).AlignItems(ui.Center).Radius(theme.Capsule), tok).Children(func() {
		ui.Icon(c, icons.Search.SVG).Size(18, 18).Shrink(0).TextColor(tok.Text)
		in = ui.TextInputBase(c.Key("q"), q).Placeholder(placeholder).Label(placeholder).
			Grow(1).Shrink(1).MinWidth(40)
		if *q != "" {
			if (kit.IconButton{Icon: icons.ClearText, Label: m.ClearSearch(), Size: kit.Tiny}).Clicked(c, "clear") || in.Shortcut(0, ui.KeyEscape) {
				*q = ""
				in.Focus()
			}
		}
	})
	return in
}

// shellSet changes the settings with fn and saves them.
func (a *App) shellSet(fn func(*settings.Settings)) {
	s := a.settings
	fn(&s)
	if err := a.ApplySettings(s); err != nil {
		a.shellError(err)
	}
}

// shellTabFor is the page the pane of c shows under: that of the terminal
// or files it stands beside, else that of its kind.
func (a *App) shellTabFor(c *conn) int {
	kind := c.kind
	if t, _ := a.ws.Locate(c.id); t != nil {
		for _, p := range t.Panes() {
			if k := p.Item.Kind; k == layout.Terminal || k == layout.Files {
				kind = k
				break
			}
		}
	}
	switch kind {
	case layout.Terminal:
		return shellTerminalsTab
	case layout.Files:
		return shellFilesTab
	case layout.Monitor, layout.Usage, layout.HostInfo:
		return shellMetricsTab
	}
	return shellMoreTab
}

func (a *App) shellHostLabel(h assets.Host) string { return a.pv(h.Label()) }

// shellHosts are the servers the pages list, those of the search, the
// favorites first, in the order chosen.
func (a *App) shellHosts() []assets.Host {
	return a.sortedHosts(strings.ToLower(strings.TrimSpace(a.winState.shellSearch)))
}

// sortedHosts are the servers matching the lowercase query q, all for "".
func (a *App) sortedHosts(q string) []assets.Host {
	var out []assets.Host
	for _, h := range a.store.List() {
		if q == "" || matchesHost(h, q) {
			out = append(out, h)
		}
	}
	slices.SortStableFunc(out, func(x, y assets.Host) int {
		if x.Favorite != y.Favorite {
			if x.Favorite {
				return -1
			}
			return 1
		}
		d := strings.Compare(strings.ToLower(x.Label()), strings.ToLower(y.Label()))
		if a.settings.ServerSort == settings.ServerSortDesc {
			return -d
		}
		return d
	})
	return out
}

// matchesHost reports whether the lowercase query q is in what names h or
// says where it is.
func matchesHost(h assets.Host, q string) bool {
	return strings.Contains(strings.ToLower(strings.Join([]string{h.Name, h.Address, h.User, h.Group, h.Target()}, " ")), q)
}

// shellTerminalConn is a terminal open on server hostID, a connected one
// first.
func (a *App) shellTerminalConn(hostID string) *conn {
	var best *conn
	for _, cn := range a.conns {
		if cn == nil || cn.s == nil || cn.kind != layout.Terminal || cn.host.ID != hostID {
			continue
		}
		up := cn.s.Status().State == session.Connected
		if best == nil || up && best.s.Status().State != session.Connected || up == (best.s.Status().State == session.Connected) && cn.id < best.id {
			best = cn
		}
	}
	return best
}

// shellOpenTerminal opens a new terminal on server hostID.
func (a *App) shellOpenTerminal(hostID string) {
	if _, err := a.Connect(hostID, openAt{}); err != nil {
		a.shellError(err)
	}
}

func (a *App) shellOpenLocalTerminal() {
	if _, err := a.OpenLocalTerminal(); err != nil {
		a.shellError(err)
	}
}

// shellOpenFiles shows the files of server hostID, in the tab open on them
// (filesPaneOf) or a new one.
func (a *App) shellOpenFiles(hostID string) {
	if cn := a.filesPaneOf(hostID); cn != nil {
		a.showPane(cn)
		return
	}
	if _, err := a.OpenFiles(hostID, openAt{}); err != nil {
		a.shellError(err)
	}
}
