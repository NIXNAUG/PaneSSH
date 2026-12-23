package app

import (
	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The workspace content has no header of its own: the top bar names the
// pane it is about, beside Back, and has what is done there most at its
// end, so that the panes take the window from the bar down.

// mainPane is the pane the top bar alone is the header of: the only
// terminal of tab t, whatever of the files, the assistant and the tool
// panes is beside it, or the files in a tab without one; nil for a tab with
// more terminals, whose panes have headers of their own.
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

// barPane is the pane of tab t the top bar names and works on: its main
// one, or of several terminals the one used last.
func (a *App) barPane(t *layout.Tab) (*layout.Node, *conn) {
	if n, cn := a.mainPane(t); cn != nil {
		return n, cn
	}
	if n := a.sideAnchor(t); n != nil {
		return n, a.conns[n.Item.ID]
	}
	return nil, nil
}

// shellContentView is the workspace content opened from the dashboard: the
// assistant as a page, or the panes.
func (a *App) shellContentView(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	t := a.ws.ActiveTab()
	if t == nil {
		return
	}
	if cn := a.chatConn(); cn != nil {
		a.chatPage(c, m, tok, t, cn)
		return
	}
	a.terminalPage(c, m, tok)
}

// paneTitle names pane cn of server h: by the tmux session a terminal is
// in, over its server, else by the server, over how it is reached.
func (a *App) paneTitle(cn *conn, h assets.Host) (title, sub string, tmux bool) {
	title, sub = a.shellHostLabel(h), a.pv(h.Target())
	mark := cn.tmuxMark()
	if mark != nil && mark.name != "" {
		title, sub = a.pv(mark.name), title+" · "+sub
	}
	return title, sub, mark != nil
}

// contentBarLead names the pane the top bar is about, after Back.
func (a *App) contentBarLead(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	_, cn := a.barPane(a.ws.ActiveTab())
	if cn == nil {
		return
	}
	h := a.liveHost(cn.host)
	title, sub, tmux := a.paneTitle(cn, h)
	ui.Row(c.Key("shellcontenttitle")).Shrink(1).MinWidth(0).Clip().Margin(0, 0, 0, theme.Space(1)).Gap(theme.Space(2.5)).AlignItems(ui.Center).Children(func() {
		st, known := session.State(0), cn.s != nil
		if known {
			st = cn.s.Status().State
		}
		hostBadge(c, tok, h, 32, st, known)
		ui.Column(c).Shrink(1).MinWidth(0).Gap(0).Children(func() {
			ui.Row(c).Gap(theme.Space(2)).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, title).FontSize(theme.Body).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				if tmux {
					tmuxBadge(c, tok)
				}
				paneBadges(c, m, tok, cn)
			})
			ui.Text(c, sub).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(1).MinWidth(0)
		})
	})
}

// barLabelsMin is how wide the top bar is before its buttons have room for
// their names.
const barLabelsMin = 980

// contentBarTrail is the end of the top bar over the workspace content: the
// files and the assistant, which open at the right of the pane and close
// again, what the pane has to show now, and a menu of the rest.
func (a *App) contentBarTrail(c *ui.Context, m locales.Messages, tok theme.Tokens, width float32) {
	t := a.ws.ActiveTab()
	n, cn := a.barPane(t)
	if cn == nil {
		return
	}
	short := width > 0 && width < barLabelsMin
	button := func(key string, ic *icons.Icon, label, name string, on bool) ui.Element {
		if short {
			label = ""
		}
		return kit.LabelButtonEl(c, tok, key, ic, label, name, on)
	}
	if cn.kind == layout.Files {
		a.uploadButton(c, m, cn, button)
	} else if remoteOnly(cn) {
		files := a.tabPane(t, layout.Files)
		on, name := files != nil && files.host.ID == cn.host.ID, m.OpenFilesHere()
		if on {
			name = m.Sftp()
		}
		if button("shell:files", icons.Folder, m.Sftp(), name, on).Clicked() {
			t.Focus = n.ID
			if files != nil && !on {
				a.OpenFiles(cn.host.ID, openAt{pane: n.ID, edge: a.filesEdge()})
			} else {
				a.ToggleFiles()
			}
		}
	}
	if button("shell:ai", icons.Sparkle, "AI", m.AiAssistant(), a.tabPane(t, layout.AI) != nil).Clicked() {
		t.Focus = n.ID
		a.ToggleAI()
	}
	acts := a.paneActions(c, t, n, cn, m)
	if cn.kind == layout.Terminal {
		finding := a.finding && t.Focus == n.ID
		acts = append(acts, kit.BarAction{Key: "find", Button: kit.IconButton{Icon: icons.Search, Label: m.Find(), Active: finding}, Do: func() {
			t.Focus = n.ID
			a.finding = !finding
		}})
	}
	for _, b := range acts {
		b.Button.Size = shellIcon
		if b.Button.Clicked(c, "shell:"+b.Key) {
			b.Do()
		}
	}
	a.MenuButton(c, "shell:more", kit.IconButton{Icon: icons.More, Label: m.MoreActions(), Size: shellIcon}, func() []kit.MenuEntry { return a.contentEntries(t, n, cn, m) })
}

// uploadButton is the button of a files page uploading files or a folder to
// the folder it shows.
func (a *App) uploadButton(c *ui.Context, m locales.Messages, cn *conn, button func(key string, ic *icons.Icon, label, name string, on bool) ui.Element) {
	off := cn.fs.remote.client == nil
	a.DropDown(c, "shell:upload", button("shell:upload", icons.Upload, m.Upload(), m.Upload(), true), off, func() []kit.MenuEntry {
		return []kit.MenuEntry{
			{Icon: icons.Upload, Label: m.UploadFiles(), Disabled: a.p.PickFiles == nil, Do: func() { a.pickUpload(cn, cn.fs.remote.dir, false, m) }},
			{Icon: icons.UploadFolder, Label: m.UploadFolder(), Disabled: a.p.PickFolder == nil, Do: func() { a.pickUpload(cn, cn.fs.remote.dir, true, m) }},
		}
	})
}

// contentEntries are the menu at the end of the top bar over pane n.
func (a *App) contentEntries(t *layout.Tab, n *layout.Node, cn *conn, m locales.Messages) []kit.MenuEntry {
	focus := func(do func()) func() {
		return func() {
			t.Focus = n.ID
			do()
		}
	}
	tool := func(k layout.Kind) func() {
		return focus(func() {
			a.focusReq = cn.id
			a.ShowTool(k)
		})
	}
	noSSH := isLocal(cn.host.ID)
	out := []kit.MenuEntry{{Icon: icons.Terminal, Label: m.OpenInNewTab(), Do: func() { a.Connect(cn.host.ID, openAt{}) }}}
	if cn.kind == layout.Files {
		out = append(out, kit.MenuEntry{Icon: icons.SplitRight, Label: m.OpenTerminalBeside(), Do: func() { a.Connect(cn.host.ID, openAt{pane: n.ID, edge: layout.Right}) }})
	} else {
		out = append(out,
			a.bound(actSplitRight, kit.MenuEntry{Icon: icons.SplitRight, Label: m.SplitRight(), Do: focus(func() { a.SplitFocused(layout.Right) })}),
			a.bound(actSplitDown, kit.MenuEntry{Icon: icons.SplitDown, Label: m.SplitDown(), Do: focus(func() { a.SplitFocused(layout.Bottom) })}),
			kit.MenuSep,
			kit.MenuEntry{Icon: icons.Tmux, Label: m.TmuxManager(), Disabled: noSSH, Do: tool(layout.Tmux)})
	}
	return append(out,
		kit.MenuEntry{Icon: icons.Monitor, Label: m.SystemMonitor(), Disabled: noSSH, Do: tool(layout.Monitor)},
		kit.MenuEntry{Icon: icons.Usage, Label: m.ProcessUsage(), Disabled: noSSH, Do: tool(layout.Usage)},
		kit.MenuEntry{Icon: icons.Info, Label: m.HostDetails(), Disabled: noSSH, Do: tool(layout.HostInfo)},
		kit.MenuSep,
		a.bound(actClosePane, kit.MenuEntry{Icon: icons.Close, Label: m.ClosePane(), Danger: true, Do: func() { a.closeSoon(cn.id) }}))
}
