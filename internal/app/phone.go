package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/data/settings"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The phone's window (Platform.Phone) shows one page at a time: a bar at
// the top with its title and what is done there, the page, and at the
// bottom the four pages of the dashboard. The pages themselves, the
// connections and the settings are those of the desktop; its terminal,
// files and editor are laid out for a finger:
//
//	phone.go           the window: its bars, going forward and back
//	phone_terminal.go  a terminal, with the keys a phone's keyboard lacks
//	phone_files.go     the files of a server
//	phone_editor.go    a file being edited
//	phone_more.go      the settings a phone has
//
//	phone_chat.go      the assistant, alone or about a terminal
//
// Split panes, the agents of a computer and its own files and terminal are
// the desktop's alone.

// phoneState is what the phone's window keeps of its own. App embeds it.
type phoneState struct {
	phone struct {
		term phoneTerm
		// editor is the editor showing, by its conn, over the page it was
		// opened from; 0 for none.
		editor int
		// awake is whether the screen is kept on.
		awake bool
		// split is whether what shows has room for two panes, and side what
		// was last asked for beside a terminal.
		split bool
		side  layout.Kind
		// short is that the keyboard of a phone on its side leaves room for
		// a few lines: what is typed in has all of it.
		short bool
	}
	// phoneKeyboardOn is the terminal that has the keyboard, 0 for none.
	phoneKeyboardOn int
}

// The sizes of what a finger touches: the bars at the top and the bottom,
// a button of the top bar and its icon.
const (
	phoneBarHeight  = 56
	phoneNavHeight  = 60
	phoneButton     = 44
	phoneIcon       = 23
	phoneGestureBar = 16
)

// phoneFontSize is the terminal's size of text on a phone until the user
// chooses another: about 60 columns across.
const phoneFontSize = 11

// phoneDefaults are the settings a phone starts with in place of a
// computer's.
func phoneDefaults(s *settings.Settings) {
	s.TerminalFontSize = phoneFontSize
	s.HideHiddenRemote = true
	s.LocalKeys = false // it has no ~/.ssh to look in
}

// phoneKeeps leaves in s, the settings of a computer's backup taken over on a
// phone, those of the phone, cur, that a computer's do not fit: the sizes of
// what shows, and what a phone has no page to change or no program for.
func phoneKeeps(s *settings.Settings, cur settings.Settings) {
	s.TerminalFontSize, s.TerminalLineHeight, s.TerminalCharWidth = cur.TerminalFontSize, cur.TerminalLineHeight, cur.TerminalCharWidth
	s.TerminalLineNumbers, s.TerminalTimestamps = cur.TerminalLineNumbers, cur.TerminalTimestamps
	s.UIZoom, s.FilesZoom = cur.UIZoom, cur.FilesZoom
	s.HideHiddenLocal, s.HideHiddenRemote, s.HideHiddenFiles = cur.HideHiddenLocal, cur.HideHiddenRemote, cur.HideHiddenFiles
	s.FileEditor, s.ExternalEditors = cur.FileEditor, cur.ExternalEditors
	s.LocalKeys = cur.LocalKeys
	s.PhoneScreenOn = cur.PhoneScreenOn
	s.Updates, s.SkipUpdate = cur.Updates, cur.SkipUpdate
}

// A tablet, or a phone on its side, has room for more: from phoneWideFrom the
// pages are at the left (phoneRail) and not at the bottom, and from
// phoneSplitFrom two things show beside each other, a terminal with its
// assistant or files, or the files with the one being edited.
const (
	phoneWideFrom  = 600
	phoneSplitFrom = 760
	phoneRailWidth = 76
	phoneListWidth = 340
)

// phoneShortBelow is the height the keyboard has to leave for the bars to
// show over what is typed in.
const phoneShortBelow = 240

func phoneWide(c *ui.Context) bool {
	w, _ := c.Size()
	return w >= phoneWideFrom
}

// phoneFrame is the whole window.
func (a *App) phoneFrame(c *ui.Context, m locales.Messages, tok theme.Tokens) ui.Element {
	w := a.winState
	w.Touch = true
	a.settleShell()
	width, height := c.Size()
	top, _, bottom, _ := c.SafeArea()
	a.phone.split = width >= phoneSplitFrom
	a.phone.short = bottom >= phoneKeyboardLeast && height-top-bottom < phoneShortBelow
	if a.phoneCanBack() && c.Shortcut(0, ui.KeyBack) {
		a.phoneBack()
		c.Invalidate()
	}
	ed := a.phoneEditorConn()
	a.phoneKeepAwake()
	frame := ui.Row(c.Key("phone")).Fill().TextColor(tok.Text)
	if width > height && bottom == 0 {
		// Some phones on their side do not say that their gesture bar covers
		// the bottom.
		frame.PaddingBottom(phoneGestureBar)
	}
	return frame.Children(func() {
		wide := phoneWide(c)
		if wide && bottom < phoneKeyboardLeast {
			a.phoneRail(c, m, tok)
		}
		ui.Column(c.Key("phonepage")).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
			files := a.focused()
			beside := a.phone.split && w.shellView == shellViewContent && !a.inSettings() && files != nil && files.kind == layout.Files
			switch {
			case ed == nil:
				a.phonePage(c, m, tok)
			case beside:
				ui.Row(c.Key("filesedit")).Fill().MinHeight(0).Children(func() {
					if !a.phone.short {
						ui.Column(c.Key("list")).Width(phoneListWidth).Shrink(0).FillHeight().Children(func() {
							a.phone.split = false // the files alone
							a.phonePage(c, m, tok)
							a.phone.split = true
						})
						ui.Box(c.Key("line")).Width(1).Shrink(0).FillHeight().Background(tok.Line)
					}
					ui.Column(c.Key("edit")).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() { a.phoneEditor(c, m, tok, ed, icons.Close) })
				})
			default:
				a.phoneEditor(c, m, tok, ed, icons.Previous)
			}
			if !wide && !a.phoneCanBack() {
				a.phoneNav(c, m, tok)
			}
			a.shellKillView(c, m)
		})
	})
}

// phonePage is the page showing under its bar.
func (a *App) phonePage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	w := a.winState
	if !a.phone.short {
		a.phoneBar(c, m, tok)
	}
	if a.showSecretsStatus() {
		a.secretsBanner(c, m, tok)
	}
	ui.Column(c.Key("phonemain")).Grow(1).Shrink(1).MinWidth(0).MinHeight(0).FillWidth().Background(tok.Canvas).Children(func() {
		switch {
		case a.shellFormOpen():
			a.shellHostForm(c, m, tok)
		case a.inSettings():
			a.prefsView(c, m, tok)
		case w.shellView == shellViewContent:
			a.phoneContent(c, m, tok)
		case w.shellView == shellViewServer:
			a.phoneServer(c, m, tok)
		case w.shellTab == shellMoreTab:
			a.phoneMore(c, m, tok)
		default:
			a.shellPageView(c, m, tok)
		}
	})
}

// phoneKeepAwake keeps the screen on while a terminal shows, when the
// settings say so.
func (a *App) phoneKeepAwake() {
	cn := a.phoneMain()
	on := a.settings.PhoneScreenOn && a.winState.shellView == shellViewContent && !a.inSettings() && cn != nil && cn.kind == layout.Terminal
	if on != a.phone.awake {
		a.phone.awake = on
		a.awake.Set(&a.phone, on)
	}
}

// phoneCanBack reports whether what shows was opened over a page of the
// bottom bar.
func (a *App) phoneCanBack() bool {
	return a.phone.editor != 0 || a.shellFormOpen() || a.inSettings() || a.winState.shellView != shellViewPage
}

// phoneBack leaves what shows, as Android's back does.
func (a *App) phoneBack() {
	w := a.winState
	switch {
	case a.phoneEditorConn() != nil:
		a.phoneCloseEditor()
	case a.shellFormOpen():
		a.editing = false
	case a.inSettings():
		a.settingsBack()
	case w.shellView == shellViewContent && a.phoneContentBack():
	default:
		a.shellBack()
	}
}

// phoneContentBack leaves what is in the way of the terminal or the files
// that show: choosing text, or the folder shown.
func (a *App) phoneContentBack() bool {
	cn := a.focused()
	switch {
	case cn == nil:
		return false
	case cn.kind == layout.Terminal:
		if a.phone.term.selecting {
			a.phoneSelectEnd(cn)
			return true
		}
		return false
	case cn.kind == layout.Files && a.phoneFilesBack(cn):
		return true
	}
	return !a.phone.split && a.phoneToTerminal(cn)
}

// phoneButtonEl is an icon a finger touches.
func phoneButtonEl(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label string, on bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(phoneButton, phoneButton).Shrink(0).Radius(theme.Capsule).Center()
	fg := tok.Text
	if on {
		fg = tok.Accent
		b.Background(tok.Accent.Alpha(0.16))
	}
	if b.Pressed() {
		b.Background(tok.Press)
	}
	b.Children(func() { ui.Icon(c, ic.SVG).Size(phoneIcon, phoneIcon).TextColor(fg) })
	return b
}

// phoneBar is the bar at the top: back from what was opened, its title,
// and what is done there.
func (a *App) phoneBar(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	w := a.winState
	back := a.phoneCanBack()
	lead := pageEdge(c) + theme.Space(1)
	if back {
		lead = theme.Space(1)
	}
	ui.Row(c.Key("phonebar")).Height(phoneBarHeight).Shrink(0).FillWidth().Background(tok.Canvas).KeepFocus().
		Padding(0, theme.Space(1.5), 0, lead).Gap(theme.Space(0.5)).AlignItems(ui.Center).Children(func() {
		if back && phoneButtonEl(c, tok, "phone:back", icons.Previous, m.Back(), false).Clicked() {
			a.phoneBack()
			c.Invalidate()
		}
		name := func(title, sub string) {
			ui.Column(c.Key("title")).Grow(1).Shrink(1).MinWidth(0).Margin(0, theme.Space(1)).Children(func() {
				ui.Text(c, title).FontSize(theme.Title3).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				if sub != "" {
					ui.Text(c, sub).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(1).MinWidth(0)
				}
			})
		}
		switch {
		case a.shellFormOpen():
			title := m.ShellAdd()
			if !a.form.isNew {
				title = m.EditHost()
			}
			name(title, "")
			if kit.Pill(c, m.Save(), true, false, false) {
				a.SaveForm(m)
			}
		case a.inSettings():
			name(prefItemOf(prefGroups(m), a.prefNow()).title, "")
			if label, add := a.prefAdd(m, a.prefNow()); add != nil && phoneButtonEl(c, tok, "phone:add", icons.Add, label, false).Clicked() {
				add()
			}
		case w.shellView == shellViewContent:
			a.phoneContentBar(c, m, tok, name)
		case w.shellView == shellViewServer:
			h, ok := a.host(w.shellHost)
			if !ok {
				return
			}
			v := a.viewHost(h)
			hostBadge(c, tok, h, 34, v.st.State, v.known)
			name(a.shellHostLabel(h), a.pv(h.Target()))
			a.phoneMenu(c, m, tok, "phone:server", func() []kit.MenuEntry { return a.phoneHostEntries(m, h) })
		default:
			titles := []string{m.ShellMetrics(), m.Terminal(), m.Sftp(), m.ShellMore()}
			ui.Text(c, titles[w.shellTab]).FontSize(theme.Title1 + 2).FontWeight(700).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			if w.shellTab != shellMoreTab && phoneButtonEl(c, tok, "phone:addserver", icons.Add, m.ShellAdd(), false).Clicked() {
				a.editHost(nil)
				c.Invalidate()
			}
		}
	})
}

// phoneMenu is the button opening a menu at the end of the top bar.
func (a *App) phoneMenu(c *ui.Context, m locales.Messages, tok theme.Tokens, key string, entries func() []kit.MenuEntry) {
	a.DropDown(c, key, phoneButtonEl(c, tok, key, icons.More, m.MoreActions(), a.MenuOpen(key)), false, entries)
}

// phoneTab is one of the pages at the bottom of a phone, or at the left of
// a tablet.
type phoneTab struct {
	label    string
	icon, on *icons.Icon
	chosen   bool
	open     func()
}

// phoneTabs are the pages, and the assistant, which has none of its own: it
// opens over the page shown.
func (a *App) phoneTabs(m locales.Messages) []phoneTab {
	w := a.winState
	chat := a.chatConn() != nil
	page := func(i int, label string, icon, on *icons.Icon) phoneTab {
		return phoneTab{label, icon, on, i == w.shellTab && !chat && !a.inSettings() || i == shellMoreTab && a.inSettings(), func() {
			a.editing = false
			a.shellGo(i)
		}}
	}
	return []phoneTab{
		page(shellMetricsTab, m.ShellMetrics(), icons.Monitor, icons.MonitorOn),
		page(shellTerminalsTab, m.Terminal(), icons.Terminal, icons.TerminalOn),
		page(shellFilesTab, m.Sftp(), icons.Folder, icons.FolderOn),
		{"AI", icons.SparkleLine, icons.Sparkle, chat, func() {
			from := w.shellTab
			if a.inSettings() {
				a.closeSettings()
			}
			a.openChatPage()
			w.shellTab = from
		}},
		page(shellMoreTab, m.ShellMore(), icons.Sliders, icons.Sliders),
	}
}

// phoneTabButton is the button of t.
func (a *App) phoneTabButton(c *ui.Context, tok theme.Tokens, t phoneTab) ui.Element {
	b := ui.ButtonBase(c.Key("phonenav:" + t.label)).Label(t.label).Role(ui.RoleTab).AccessSelected(t.chosen).
		Column().Gap(theme.Space(0.5)).AlignItems(ui.Center).Justify(ui.Center)
	fg, ic := tok.TextMuted, t.icon
	if t.chosen {
		fg, ic = tok.Accent, t.on
	}
	b.Children(func() {
		pill := ui.Box(c).Height(28).Width(56).Radius(theme.Capsule).Center()
		switch {
		case t.chosen:
			pill.Background(tok.Accent.Alpha(0.16))
		case b.Pressed():
			pill.Background(tok.Press)
		}
		pill.Children(func() { ui.Icon(c, ic.SVG).Size(21, 21).TextColor(fg) })
		ui.Text(c, t.label).FontSize(theme.Caption).FontWeight(500).TextColor(fg).SingleLine()
	})
	if b.Clicked() {
		a.phone.editor = 0 // what is edited stays: its file shows it again
		t.open()
		c.Invalidate()
	}
	return b
}

// phoneNav is the bar of the pages at the bottom of a phone.
func (a *App) phoneNav(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	ui.Box(c.Key("phonenavline")).Height(1).Shrink(0).FillWidth().Background(tok.Line)
	ui.Row(c.Key("phonenav")).Height(phoneNavHeight).Shrink(0).FillWidth().Background(tok.Canvas).AlignItems(ui.Stretch).Role(ui.RoleTabList).Children(func() {
		for _, t := range a.phoneTabs(m) {
			a.phoneTabButton(c, tok, t).Grow(1).Shrink(1).Basis(0).MinWidth(0)
		}
	})
}

// phoneRail is the pages at the left of a tablet, whatever shows.
func (a *App) phoneRail(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	tabs := a.phoneTabs(m)
	_, height := c.Size()
	top, _, bottom, _ := c.SafeArea()
	pad, gap := theme.Space(3), theme.Space(2)
	if n := float32(len(tabs)); height-max(top+bottom, phoneGestureBar) < n*phoneNavHeight+(n-1)*gap+2*pad {
		pad, gap = theme.Space(1), 0 // a phone on its side
	}
	ui.Column(c.Key("phonerail")).Width(phoneRailWidth).Shrink(0).FillHeight().Background(tok.Canvas).Padding(pad, 0).Gap(gap).
		AlignItems(ui.Stretch).KeepFocus().Role(ui.RoleTabList).Children(func() {
		for _, t := range tabs {
			a.phoneTabButton(c, tok, t).Height(phoneNavHeight).Shrink(1).MinHeight(phoneButton)
		}
	})
	ui.Box(c.Key("phonerailline")).Width(1).Shrink(0).FillHeight().Background(tok.Line)
}

// phoneServer is a server's page: opening a terminal or its files, how it
// does, and its sessions.
func (a *App) phoneServer(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	h, ok := a.host(a.winState.shellHost)
	if !ok {
		return
	}
	v, w := a.viewHost(h), a.watches[h.ID]
	if w != nil {
		a.peekTmux(c, w)
	}
	a.refreshMetrics(c, v)
	shellPageWith(c, "phoneserver:"+h.ID, nil, func() {
		ui.Column(c).Gap(theme.Space(3)).FillWidth().Children(func() {
			ui.Row(c.Key("open")).FillWidth().Gap(theme.Space(2.5)).Children(func() {
				if kit.BigLabelButtonEl(c, tok, "phone:terminal", icons.Terminal, m.ShellNewTerminal(), m.ShellNewTerminal(), true).
					Grow(1).Shrink(1).Basis(0).MinWidth(0).Justify(ui.Center).Clicked() {
					a.shellOpenTerminal(h.ID)
					a.winState.shellHost = h.ID
				}
				if kit.BigLabelButtonEl(c, tok, "phone:files", icons.Folder, m.Sftp(), m.OpenFilesHere(), false).
					Grow(1).Shrink(1).Basis(0).MinWidth(0).Justify(ui.Center).Clicked() {
					a.shellOpenFiles(h.ID)
					a.winState.shellHost = h.ID
				}
			})
			a.serverBody(c, m, tok, v, w)
		})
	})
}

// phoneHostEntries is the menu of a server.
func (a *App) phoneHostEntries(m locales.Messages, h assets.Host) []kit.MenuEntry {
	connect := kit.MenuEntry{Icon: icons.AutoConnect, Label: m.ShellConnect(), Do: func() { a.openWatch(h.ID) }}
	if a.watches[h.ID].connected() {
		connect = kit.MenuEntry{Icon: icons.Disconnect, Label: m.ShellDisconnect(), Do: func() { a.closeWatch(h.ID) }}
	}
	return []kit.MenuEntry{
		{Icon: icons.Terminal, Label: m.ShellNewTerminal(), Do: func() { a.shellOpenTerminal(h.ID) }},
		{Icon: icons.Folder, Label: m.Sftp(), Do: func() { a.shellOpenFiles(h.ID) }},
		kit.MenuSep,
		connect,
		{Icon: icons.Star, Label: m.Favorite(), Checked: h.Favorite, Do: func() { a.store.SetFavorite(h.ID, !h.Favorite) }},
		{Icon: icons.Edit, Label: m.EditHost(), Do: func() { a.editHost(&h) }},
		kit.MenuSep,
		{Icon: icons.Delete, Label: m.Delete(), Danger: true, Do: func() { a.deleteID, a.deleting = h.ID, true }},
	}
}

// phoneLiveEntries is the menu of the card of session s.
func (a *App) phoneLiveEntries(m locales.Messages, s liveSession) []kit.MenuEntry {
	var out []kit.MenuEntry
	if s.s != nil {
		out = slices.DeleteFunc(a.tmuxEntries(m, s.h.ID, *s.s), func(e kit.MenuEntry) bool { return e.Icon == icons.OpenInTab })
	}
	if s.cn != nil {
		if len(out) > 0 {
			out = append(out, kit.MenuSep)
		}
		out = append(out, kit.MenuEntry{Icon: icons.Close, Label: m.PhoneCloseTerminal(), Do: func() { a.closeSoon(s.cn.id) }})
	}
	return out
}
