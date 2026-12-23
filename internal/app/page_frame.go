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
//	page_frame.go            the frame, the top bar, the content's header, navigation
//	page_parts.go         what the pages are built of: groups, rows, rings, badges
//	page_metrics.go    the metrics page and its cards
//	page_terminals.go  the active sessions and the servers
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
	w.shellTab, w.shellView, w.shellHost, w.shellSearch = tab, shellViewPage, "", ""
	if w == a.main && !a.settings.ForgetPage && a.settings.LastPage != tab {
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
	w.shellTab, w.shellView, w.shellHost = shellTerminalsTab, shellViewServer, id
	a.openWatch(id)
}

// shellFrame is the whole shell window: the top bar, the secrets banner
// when needed, and the view.
func (a *App) shellFrame(c *ui.Context, m locales.Messages, tok theme.Tokens, clear bool) ui.Element {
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
	return ui.Column(c.Key("shell")).Fill().TextColor(tok.Text).Children(func() {
		a.shellTitleBar(c, m, tok, clear)
		if a.showSecretsStatus() {
			a.secretsBanner(c, m, tok)
		}
		ui.Column(c.Key("shellmain")).Grow(1).Shrink(1).MinWidth(0).MinHeight(0).FillWidth().
			Background(a.contentFill(tok.Canvas, canvasAlpha)).Children(func() {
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
	row.Children(func() {
		// The two sides share the room left evenly, which keeps the pages in
		// the middle while there is some.
		ui.Row(c.Key("shellbarlead")).Grow(1).Shrink(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Gap(theme.Space(2)).Children(func() {
			a.shellBarLead(c, m, tok)
		})
		a.shellNav(c, m, tok)
		ui.Row(c.Key("shellbartrail")).Grow(1).Shrink(1).Basis(0).AlignItems(ui.Center).Justify(ui.End).Gap(theme.Space(2)).Children(func() {
			a.shellBarTrail(c, m, tok)
			a.windowButtons(c, m, tok)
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
	if w.shellView != shellViewPage {
		if kit.RoundButton(c, tok, "shell:back", icons.Previous, m.ShellBack(), false) {
			a.shellBack()
			c.Invalidate()
		}
		if cn := a.chatConn(); cn != nil {
			a.chatBarLead(c, m, tok, cn)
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
// what adds, and the search of a list.
func (a *App) shellBarTrail(c *ui.Context, m locales.Messages, tok theme.Tokens) {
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
		}
		return
	case w.shellView == shellViewServer:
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
	kit.Glass(ui.Row(c.Key("shellnav")).Shrink(0).Height(40).Padding(3).AlignItems(ui.Stretch).Radius(theme.Capsule), tok).Children(func() {
		for i, label := range labels {
			b := ui.ButtonBase(c.Key("shelltab:"+strconv.Itoa(i))).Label(label).Padding(0, theme.Space(4)).
				Radius(theme.Capsule).AlignItems(ui.Center).Shrink(0).Cursor(ui.CursorPointer)
			fg := tok.Text
			switch {
			case i == w.shellTab:
				b.Background(kit.NavChosen(tok))
				fg = tok.Accent
			case b.Pressed():
				b.Background(tok.Press)
			case b.Hovered():
				b.Background(tok.Hover)
			}
			b.Children(func() {
				ui.Text(c, label).FontSize(theme.Body).FontWeight(600).TextColor(fg).SingleLine()
			})
			if b.Clicked() {
				if a.shellFormOpen() {
					a.editing = false
				}
				a.shellGo(i)
				c.Invalidate()
			}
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
	kit.Glass(ui.Row(c.Key(key)).Width(220).MinWidth(120).Shrink(1).Height(kit.BarButton).Padding(0, theme.Space(1), 0, theme.Space(3)).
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

// mainPane is the pane the header over tab t is about: its only terminal,
// whatever of the files, the assistant and the tool panes is beside it, or
// the files in a tab without one; nil for a tab with more terminals, whose
// panes have headers of their own.
func (a *App) mainPane(t *layout.Tab) (*layout.Node, *conn) {
	if t == nil {
		return nil, nil
	}
	var main, files *layout.Node
	for _, p := range t.Panes() {
		switch k := p.Item.Kind; {
		case k == layout.AI || isTool(k):
		case k == layout.Files:
			files = p
		case main != nil:
			return nil, nil
		default:
			main = p
		}
	}
	if main == nil {
		main = files
	}
	if main == nil {
		return nil, nil
	}
	return main, a.conns[main.Item.ID]
}

// shellContentView is the workspace content opened from the dashboard: the
// assistant as a page, or the panes, a terminal or files with the header of
// the shell over them.
func (a *App) shellContentView(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	t := a.ws.ActiveTab()
	if t == nil {
		return
	}
	if cn := a.chatConn(); cn != nil {
		a.chatPage(c, m, tok, t, cn)
		return
	}
	if _, cn := a.mainPane(t); cn != nil {
		a.shellContentHeader(c, m, tok, t, cn)
	}
	a.terminalPage(c, m, tok)
}

// shellContentHeader is over a terminal or files pane: what it is, and
// what is done there most, a click away; at its end the assistant, which
// opens at the right of the pane.
func (a *App) shellContentHeader(c *ui.Context, m locales.Messages, tok theme.Tokens, t *layout.Tab, cn *conn) {
	_, n := a.ws.Locate(cn.id)
	if n == nil {
		return
	}
	h := a.liveHost(cn.host)
	title, sub := a.shellHostLabel(h), a.pv(h.Target())
	var mark *tmuxMark
	if cn.start != nil {
		cn.start.mu.Lock()
		mark = cn.start.mark
		cn.start.mu.Unlock()
	}
	if mark != nil && mark.name != "" {
		title, sub = a.pv(mark.name), title+" · "+sub
	}
	acts := a.paneActions(c, t, n, cn, t.Focus == n.ID, m)
	// The files and the assistant are the labeled buttons.
	acts = slices.DeleteFunc(acts, func(b kit.BarAction) bool { return b.Key == "files" || b.Key == "ai" })
	for i := range acts {
		if acts[i].Show == nil {
			acts[i].Button.Size = shellIcon
		}
	}
	show := func(k layout.Kind) {
		t.Focus = n.ID
		a.focusReq = cn.id
		a.ShowTool(k)
	}
	if cn.kind == layout.Terminal && !isLocal(h.ID) {
		acts = append(acts, kit.BarAction{Key: "shelltmux", Button: kit.IconButton{Icon: icons.Tmux, Label: m.TmuxManager(), Size: shellIcon},
			Do: func() { show(layout.Tmux) }})
	}
	more := func() []kit.MenuEntry {
		noSSH := isLocal(h.ID)
		return []kit.MenuEntry{
			{Icon: icons.Terminal, Label: m.OpenInNewTab(), Do: func() { a.Connect(cn.host.ID, openAt{}) }},
			{Icon: icons.Sparkle, Label: m.AiAssistant(), Checked: a.tabPane(t, layout.AI) != nil, Do: func() { a.toggleSideAI(t, n) }},
			kit.MenuSep,
			{Icon: icons.Monitor, Label: m.SystemMonitor(), Disabled: noSSH, Do: func() { show(layout.Monitor) }},
			{Icon: icons.Usage, Label: m.ProcessUsage(), Disabled: noSSH, Do: func() { show(layout.Usage) }},
			{Icon: icons.Info, Label: m.HostDetails(), Disabled: noSSH, Do: func() { show(layout.HostInfo) }},
		}
	}
	closeB := kit.IconButton{Icon: icons.Close, Label: m.ClosePane(), Size: shellIcon, Danger: true}
	row := ui.Row(c.Key("shellcontenthead")).Height(52).Shrink(0).FillWidth().Padding(0, theme.Space(4), theme.Space(1), theme.Space(4)).
		Gap(theme.Space(2)).AlignItems(ui.Center).Drag(dragSession{ID: cn.id})
	row.Children(func() {
		ui.Row(c.Key("shellcontenttitle")).Grow(1).Shrink(1).MinWidth(120).Gap(theme.Space(2.5)).AlignItems(ui.Center).Children(func() {
			st, known := session.State(0), cn.s != nil
			if known {
				st = cn.s.Status().State
			}
			hostBadge(c, tok, h, 34, st, known)
			ui.Column(c).Shrink(1).MinWidth(0).Gap(0).Children(func() {
				ui.Row(c).Gap(theme.Space(2)).AlignItems(ui.Center).MinWidth(0).Children(func() {
					ui.Text(c, title).FontSize(theme.Body).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
					if mark != nil {
						tmuxBadge(c, tok)
					}
					paneBadges(c, m, tok, cn)
				})
				ui.Text(c, sub).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(1).MinWidth(0)
			})
		})
		reserve := float32(170) + closeB.Width()
		if cn.kind == layout.Files {
			reserve += a.shellFileButtons(c, m, tok, cn)
		} else if remoteOnly(cn) {
			files := a.tabPane(t, layout.Files)
			on, name := files != nil && files.host.ID == cn.host.ID, m.OpenFilesHere()
			if on {
				name = m.Sftp()
			}
			if kit.LabelButtonAs(c, tok, "shell:files", icons.Folder, m.Sftp(), name, on) {
				t.Focus = n.ID
				if files != nil && !on {
					a.OpenFiles(cn.host.ID, openAt{pane: n.ID, edge: a.filesEdge()})
				} else {
					a.ToggleFiles()
				}
			}
			reserve += 90
		}
		on := a.tabPane(t, layout.AI) != nil
		if kit.LabelButtonAs(c, tok, "shell:ai", icons.Sparkle, "AI", m.AiAssistant(), on) {
			a.toggleSideAI(t, n)
		}
		reserve += 76
		a.ActionBar(c, "shellcontent:"+strconv.Itoa(cn.id), row.Bounds().W, reserve, 8, acts, more, m)
		if closeB.Clicked(c, "shellcontent:close") {
			a.closeSoon(cn.id)
		}
	})
}

// toggleSideAI opens the assistant at the right of pane n of tab t, on its
// server and working with it when it is a terminal, or closes it.
func (a *App) toggleSideAI(t *layout.Tab, n *layout.Node) {
	if ai := a.tabPane(t, layout.AI); ai != nil {
		a.keepSideWidth(ai)
		a.CloseSession(ai.id)
		return
	}
	t.Focus = n.ID
	a.ToggleAI()
}

// shellFileButtons are the labeled buttons of a files pane: uploading
// files and folders to the folder it shows. It returns their width.
func (a *App) shellFileButtons(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) float32 {
	if cn.fs == nil {
		return 0
	}
	off := cn.fs.remote.client == nil
	if a.p.PickFiles != nil && kit.LabelButtonAs(c, tok, "shell:upload", icons.Upload, m.ShellUploadFiles(), m.UploadFiles(), true) && !off {
		a.pickUpload(cn, cn.fs.remote.dir, false, m)
	}
	if a.p.PickFolder != nil && kit.LabelButtonAs(c, tok, "shell:uploadfolder", icons.UploadFolder, m.ShellUploadFolder(), m.UploadFolder(), false) && !off {
		a.pickUpload(cn, cn.fs.remote.dir, true, m)
	}
	return 240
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
	q := strings.ToLower(strings.TrimSpace(a.winState.shellSearch))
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

// shellOpenFiles shows the files of server hostID, in the pane open on
// them or a new one.
func (a *App) shellOpenFiles(hostID string) {
	for _, w := range a.wins {
		for _, it := range w.ws.Items() {
			if cn := a.conns[it.ID]; cn != nil && cn.kind == layout.Files && cn.host.ID == hostID && w == a.winState {
				a.showPane(cn)
				return
			}
		}
	}
	if _, err := a.OpenFiles(hostID, openAt{}); err != nil {
		a.shellError(err)
	}
}
