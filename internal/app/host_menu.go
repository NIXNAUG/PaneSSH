package app

import (
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/locales"
)

// dragHost is a server dragged from a page's list onto a pane.
type dragHost struct{ ID string }

// hostEntries are what can be done with a server: its context menu on the
// pages listing it.
func (a *App) hostEntries(m locales.Messages, h assets.Host) []kit.MenuEntry {
	noTab := a.ws.ActiveTab() == nil
	beside := func(open func(at openAt)) func() {
		return func() {
			if t := a.ws.ActiveTab(); t != nil {
				open(openAt{pane: t.Focus, edge: layout.Right})
			}
		}
	}
	groups := []kit.MenuEntry{
		{Icon: icons.Folder, Label: m.NoGroup(), Checked: h.Group == "", Do: func() {
			if h.Group != "" {
				a.store.SetGroup(h.ID, "")
			}
		}},
	}
	groupNames := a.store.Groups()
	if len(groupNames) > 0 {
		groups = append(groups, kit.MenuSep)
	}
	for _, g := range groupNames {
		groups = append(groups, kit.MenuEntry{Icon: icons.Folder, Label: g, Checked: h.Group == g, Do: func() {
			if h.Group != g {
				a.store.SetGroup(h.ID, g)
			}
		}})
	}
	groups = append(groups, kit.MenuSep, kit.MenuEntry{Icon: icons.NewFolder, Label: m.NewGroupEllipsis(), Do: func() { a.openGroupForm("", h.ID) }})
	connect := []kit.MenuEntry{{Icon: icons.Terminal, Label: m.ShellNewTerminal(), Do: func() { a.Connect(h.ID, openAt{}) }}}
	if h.Tmux != "" {
		// A way in should the host's tmux session not start.
		connect = append(connect, kit.MenuEntry{Icon: icons.Terminal, Label: m.ConnectWithoutTmux(), Do: func() { a.ConnectWithoutTmux(h.ID) }})
	}
	if h.PreConnect {
		// A way in when what the pre-connect command sets up is there, or it fails.
		connect = append(connect, kit.MenuEntry{Icon: icons.Terminal, Label: m.ConnectWithoutPreConnect(), Do: func() { a.ConnectWithoutPreConnect(h.ID) }})
	}
	if h.Startup {
		// A way in should the host's startup commands keep its shell from starting.
		connect = append(connect, kit.MenuEntry{Icon: icons.Terminal, Label: m.ConnectWithoutStartup(), Do: func() { a.ConnectWithoutStartup(h.ID) }})
	}
	return append(connect, []kit.MenuEntry{
		{Icon: icons.SplitRight, Label: m.SplitRight(), Disabled: noTab, Do: beside(func(at openAt) { a.Connect(h.ID, at) })},
		{Icon: icons.Folder, Label: m.OpenFiles(), Do: func() { a.OpenFiles(h.ID, openAt{}) }},
		{Icon: icons.Robot, Label: m.OpenAI(), Do: func() { a.OpenAIFor(h.ID) }},
		{Icon: icons.OpenFile, Label: openFilesLabel(m, a.filesEdge()), Disabled: noTab, Do: beside(func(at openAt) {
			at.edge = a.filesEdge()
			a.OpenFiles(h.ID, at)
		})},
		kit.MenuSep,
		{Icon: icons.Star, Label: m.Favorite(), Checked: h.Favorite, Do: func() { a.store.SetFavorite(h.ID, !h.Favorite) }},
		{Icon: icons.MoveTo, Label: m.MoveToGroup(), Sub: groups},
		{Icon: icons.Edit, Label: m.Edit(), Do: func() {
			hh := h
			a.editHost(&hh)
		}},
		{Icon: icons.Copy, Label: m.CloneHost(), Do: func() { a.openClone(h) }},
		{Icon: icons.InstallKey, Label: m.InstallPublicKey(), Do: func() { a.openInstall(h.ID) }},
		{Icon: icons.HostKey, Label: m.ForgetHostKey(), Disabled: !a.knowsHostKey(h), Do: func() { a.forgetHostKey(h) }},
		{Icon: icons.Delete, Label: m.Delete(), Danger: true, Do: func() { a.deleteID, a.deleting = h.ID, true }},
	}...)
}

// hostState is how the sessions open on host id are, the best of them
// (connected, then on the way, then failed), and false with none.
func (a *App) hostState(id string) (session.State, bool) {
	rank := func(st session.State) int {
		switch st {
		case session.Connected:
			return 3
		case session.Connecting, session.Reconnecting:
			return 2
		case session.Failed, session.Disconnected:
			return 1
		}
		return 0
	}
	if a.sysDesktops[id] > 0 {
		// Open in the Windows client, as far as the app can tell.
		return session.Connected, true
	}
	best, ok := session.State(0), false
	for _, cn := range a.conns {
		if cn.host.ID != id {
			continue
		}
		var st session.State
		switch {
		case cn.s != nil:
			st = cn.s.Status().State

		default:
			continue
		}
		if rank(st) > 0 && (!ok || rank(st) > rank(best)) {
			best, ok = st, true
		}
	}
	return best, ok
}

// selectedHost is the ID of the host chosen in the sidebar, if it still is.
func (a *App) selectedHost() string {
	id := a.selected
	if len(id) > 4 && id[:4] == "fav:" {
		id = id[4:]
	}
	if _, ok := a.store.Get(id); !ok {
		return ""
	}
	return id
}
