package app

import (
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/platform/fonts"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/keymap"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// languageNames are the languages offered, by their own names.
var languageNames = map[string]string{"en": "English", "zh-Hans": "简体中文", "zh-Hant": "繁體中文", "ko": "한국어", "ja": "日本語"}

// licenseURL is the text of the license the app is under.
const licenseURL = "https://www.gnu.org/licenses/agpl-3.0.html"

// privacyURL is what the app does with the user's data.
const privacyURL = "https://github.com/NIXNAUG/PaneSSH/blob/main/PRIVACY.md"

// releasesURL is where the versions are.
const releasesURL = "https://github.com/NIXNAUG/panessh/releases"

// prefPage is a page of the settings, opened from the More page.
type prefPage string

const (
	prefGeneral     prefPage = "general"
	prefNotify      prefPage = "notifications"
	prefAppearance  prefPage = "appearance"
	prefTerminal    prefPage = "terminal"
	prefHighlight   prefPage = "highlight"
	prefTransfer    prefPage = "transfer"
	prefMonitoring  prefPage = "monitoring"
	prefFiles       prefPage = "files"
	prefAI          prefPage = "ai"
	prefChat        prefPage = "chat"
	prefSkills      prefPage = "skills"
	prefAgents      prefPage = "agents"
	prefServers     prefPage = "servers"
	prefCredentials prefPage = "credentials"
	prefProxies     prefPage = "proxies"
	prefKnownHosts  prefPage = "knownhosts"
	prefBackup      prefPage = "backup"
	prefShortcuts   prefPage = "shortcuts"
	prefAbout       prefPage = "about"
)

// prefItem is one page of the settings: its tile and its title.
type prefItem struct {
	page  prefPage
	icon  *icons.Icon
	tint  int
	title string
}

// prefGroup is a card of pages on the More page; hidden is of the pages
// opened from another page (prefParents).
type prefGroup struct {
	title  string
	items  []prefItem
	hidden bool
}

func prefGroups(m locales.Messages) []prefGroup {
	return []prefGroup{
		{title: m.Settings(), items: []prefItem{
			{prefGeneral, icons.Settings, 7, m.General()},
			{prefAppearance, icons.Appearance, 5, m.Appearance()},
			{prefMonitoring, icons.Pulse, 0, m.ShellMetrics()},
			{prefTerminal, icons.Terminal, 4, m.TerminalSection()},
			{prefFiles, icons.Folder, 7, m.FilesSection()},
			{prefNotify, icons.Bell, 6, m.NotifyPage()},
			{prefShortcuts, icons.Shortcuts, 2, m.ShortcutsSection()},
		}},
		{title: m.AiAssistant(), items: []prefItem{
			{prefAI, icons.Chip, 3, m.AiModelsPage()},
			{prefChat, icons.Sliders, 7, m.AiChatSettings()},
			{prefAgents, icons.MCP, 2, m.AgentsPage()},
		}},
		{title: m.MoreData(), items: []prefItem{
			{prefServers, icons.Host, 3, m.ServersPage()},
			{prefCredentials, icons.Key, 0, m.Credentials()},
			{prefKnownHosts, icons.HostKey, 2, m.KnownHosts()},
			{prefProxies, icons.Proxy, 7, m.Proxies()},
			{prefBackup, icons.Backup, 1, m.ShellBackupRestore()},
		}},
		{items: []prefItem{
			{prefAbout, icons.Info, 7, m.About()},
		}},
		{hidden: true, items: []prefItem{
			{prefHighlight, icons.Highlight, 5, m.HighlightSection()},
			{prefTransfer, icons.Swap, 7, m.TermXferSection()},
			{prefSkills, icons.Magic, 3, m.AiSkillsPage()},
		}},
	}
}

// prefNow is the settings page showing, the first one when none was
// chosen.
func (a *App) prefNow() prefPage {
	if a.pref == "" {
		return prefGeneral
	}
	return a.pref
}

// openSettings shows the settings on page p.
func (a *App) openSettings(p prefPage) {
	if !a.inSettings() || prefParents[a.prefNow()] != p {
		// Opened anew, a page starts at its top; gone back to, it is where
		// it was left.
		delete(a.pageScrolls, "prefpage:"+string(p))
	}
	a.page, a.pref = pageSettings, p
	// The login item may have changed in the system's settings.
	a.login.known = false
}

// closeSettings goes back to what showed before them, the focused terminal
// taking the keyboard again.
func (a *App) closeSettings() {
	a.setBackgroundPreview(nil)
	a.page = pageWorkspace
	if cn := a.focused(); cn != nil {
		a.focusReq = cn.id
	}
}

// themeSwitch chooses the appearance: a capsule track of the modes, each
// with its icon, the one chosen raised on it.
func (a *App) themeSwitch(c *ui.Context, m locales.Messages) (theme.Mode, bool) {
	a.themeIdx = 0
	for i, md := range theme.Modes {
		if md == a.settings.Theme {
			a.themeIdx = i
		}
	}
	icon := []*icons.Icon{icons.LocalDisk, icons.Light, icons.Dark}
	labels := []string{m.ThemeAuto(), m.ThemeLight(), m.ThemeDark()}
	track := kit.SegmentedWith(c.Key("theme"), &a.themeIdx, false, labels, theme.Space(3), func(i int, col ui.Color) {
		ui.Icon(c, icon[i].SVG).Size(14, 14).TextColor(col)
		ui.Text(c, labels[i]).FontSize(theme.Footnote).FontWeight(500).TextColor(col).SingleLine()
	}).Label(m.Appearance())
	if !track.Changed() {
		return a.settings.Theme, false
	}
	return theme.Modes[a.themeIdx], true
}

// prefGeneral is what applies to all of PaneSSH rather than to how it
// looks: the language, what it starts with, and the window and the tray.
func (a *App) prefGeneral(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		codes := append([]string{""}, settings.Languages...)
		names := make([]string, len(codes))
		for i, l := range codes {
			names[i] = languageNames[l]
		}
		names[0] = m.LanguageAuto()
		g.choice("lang", m.Language(), "", codes, names, &s.Language, changed)
		g.toggleNot("rememberpage", m.ShellRememberPage(), "", &s.ForgetPage, changed)
		g.toggle("rememberlayout", m.RememberLayout(), "", &s.RememberLayout, changed)
		g.toggle("privacy", m.PrivacyMode(), "", &s.Privacy, changed)
	})
	a.settingsSection(c, tok, m.WindowTraySection(), func(g *settingsGroup) {
		a.loginPreferences(c, m, g, s, changed)
		g.choice("closebehavior", m.CloseBehavior(), "",
			[]string{settings.CloseToTray, settings.CloseQuit}, []string{m.CloseToTray(), m.CloseQuit()}, &s.CloseBehavior, changed)
		g.choice("trayicon", m.TrayIconStyle(), "",
			[]string{settings.TrayIconMono, settings.TrayIconColor}, []string{m.TrayIconMono(), m.TrayIconColor()}, &s.TrayIcon, changed)
	})
}

// prefNotify is what PaneSSH tells of by itself.
func (a *App) prefNotify(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		g.toggle("cmddonenotify", m.CommandDoneNotify(), "", &s.CommandDoneNotify, changed)
		if s.CommandDoneNotify {
			opts := settings.CommandDoneMinOptions
			names := make([]string, len(opts))
			for i, sec := range opts {
				names[i] = m.Seconds(strconv.Itoa(sec))
				if sec == 0 {
					names[i] = m.CommandDoneAlways()
				}
			}
			g.pick("cmddonemin", m.CommandDoneMinTime(), "", names, slices.Index(opts, s.CommandDoneMinSeconds), func(i int) {
				s.CommandDoneMinSeconds, *changed = opts[i], true
			})
		}
		g.toggle("osc52notify", m.Osc52Notify(), "", &s.OSC52Notify, changed)
		g.toggle("extnotify", m.ExternalNotify(), "", &s.ExternalNotify, changed)
	})
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		g.row(m.NotificationTest(), "", func() {
			if kit.LabelButton(c, tok, "notify:test", icons.Bell, m.SendTestNotification(), false) {
				a.testNotification(m)
			}
		})
	})
}

func (a *App) prefAppearance(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		g.skinRow("skin", m, s, changed)
		if a.newYearOn(c.Now()) {
			g.toggleNot("newyear", m.NewYearShow(), m.NewYearShowNote(), &s.NewYearQuiet, changed)
		}
		g.row(m.ThemeMode(), "", func() {
			if md, ok := a.themeSwitch(c, m); ok {
				s.Theme, *changed = md, true
			}
		})
		zooms := append([]int{0}, settings.UIZooms...)
		names := make([]string, len(zooms))
		for i, z := range zooms {
			names[i] = zoomLabel(m, z)
		}
		names[0] = m.ZoomSystem()
		g.pick("uizoom", m.UiZoom(), "", names, slices.Index(zooms, s.UIZoom), func(i int) { s.UIZoom, *changed = zooms[i], true })
		g.row(m.InterfaceFont(), "", func() {
			if f, ok := a.fontPicker(c, "uifont", m.InterfaceFont(), m.SystemDefault(), &a.fonts.uiSel, s.UIFont, a.fonts.list); ok {
				s.UIFont, *changed = f, true
			}
		})
	})
	a.backgroundSection(c, m, tok, s, changed)
	if c.Vibrancy() && !a.hasBackground() {
		a.materialSection(c, m, tok, s, changed)
	}
}

// materials are the materials a part of the window may have, as the
// segments of its choice show them.
var materials = []string{settings.MaterialTranslucent, settings.MaterialOpaque}

// materialSection chooses how the top bar, and the content, show the
// window's material, where the system gives it one: translucent or opaque,
// each on its own.
func (a *App) materialSection(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	names := []string{m.MaterialTranslucent(), m.MaterialOpaque()}
	a.settingsSection(c, tok, m.MaterialSection(), func(g *settingsGroup) {
		g.choice("matchrome", m.MaterialChrome(), "", materials, names, &s.ChromeMaterial, changed)
		g.choice("matcontent", m.MaterialContent(), "", materials, names, &s.ContentMaterial, changed)
	})
}

func (a *App) prefTerminal(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.schemeSection(c, m, tok, s, changed)
	a.settingsSection(c, tok, m.FontsSection(), func(g *settingsGroup) {
		g.row(m.TerminalFont(), "", func() {
			if f, ok := a.fontPicker(c, "termfont", m.TerminalFont(), m.SystemDefault(), &a.fonts.termSel, s.TerminalFont, fonts.ForTerminal(a.fonts.list, s.MonospacedOnly)); ok {
				s.TerminalFont, *changed = f, true
			}
		})
		g.row(m.FontSize(), "", func() {
			if kit.NumberInput(c.Key("font"), &a.fontChoice, settings.MinFontSize, settings.MaxFontSize, 1, m.FontSize(), false) {
				s.TerminalFontSize = int(a.fontChoice)
				*changed = true
			}
		})
		g.row(m.TerminalFallbackFont(), "", func() {
			if f, ok := a.fontPicker(c, "termfallback", m.TerminalFallbackFont(), m.SystemDefault(), &a.fonts.fallbackSel, s.TerminalFallbackFont, a.fonts.list); ok {
				s.TerminalFallbackFont, *changed = f, true
			}
		})
		g.toggle("monoonly", m.MonospacedOnly(), "", &s.MonospacedOnly, changed)
		g.row(m.TerminalLineHeight(), "", func() {
			if kit.NumberInput(c.Key("lineheight"), &a.lineChoice, settings.MinLineHeight, settings.MaxLineHeight, 5, m.TerminalLineHeight(), false) {
				s.TerminalLineHeight, *changed = int(a.lineChoice), true
			}
		})
		g.row(m.TerminalCharWidth(), "", func() {
			if kit.NumberInput(c.Key("charwidth"), &a.widthChoice, settings.MinCharWidth, settings.MaxCharWidth, 5, m.TerminalCharWidth(), false) {
				s.TerminalCharWidth, *changed = int(a.widthChoice), true
			}
		})
		g.divider()
		a.termFontPreview(c, tok)
	})
	a.settingsSection(c, tok, m.TermDisplaySection(), func(g *settingsGroup) {
		g.choice("cursorstyle", m.CursorShape(), "", []string{settings.CursorBlock, settings.CursorBar, settings.CursorUnderline},
			[]string{m.CursorBlock(), m.CursorBar(), m.CursorUnderline()}, &s.TerminalCursorStyle, changed)
		g.toggle("cursorblink", m.TerminalCursorBlink(), "", &s.TerminalCursorBlink, changed)
		g.toggle("linenumbers", m.TerminalLineNumbers(), "", &s.TerminalLineNumbers, changed)
		g.toggle("timestamps", m.TerminalTimestamps(), "", &s.TerminalTimestamps, changed)
		g.toggle("scrollonkey", m.TerminalScrollOnKey(), "", &s.TerminalScrollOnKey, changed)
		on := m.StateOff()
		if s.Highlight.On {
			on = m.StateOn()
		}
		if g.open(m.HighlightSection(), "", on, func() { kit.Tile(c, icons.Highlight, tok.TintAt(5), tileSize) }) {
			a.openSettings(prefHighlight)
		}
	})
	a.settingsSection(c, tok, m.TermSessionSection(), func(g *settingsGroup) {
		g.toggleNot("picker", m.TermPicker(), "", &s.SkipSessionPicker, changed)
		g.toggle("newhere", m.TermNewHere(), "", &s.NewTerminalHere, changed)
		g.toggleNot("fileshere", m.TermFilesHere(), "", &s.FilesFromHome, changed)
		g.toggle("returndir", m.ReturnToFolder(), "", &s.ReturnToFolder, changed)
		g.choice("exitclose", m.ExitClose(), "", exitCloseCodes, []string{m.ExitCloseNever(), m.ExitCloseSuccess(), m.ExitCloseAlways()}, &s.ExitClose, changed)
	})
	a.settingsSection(c, tok, m.ConnectionSection(), func(g *settingsGroup) {
		every := []int{0, 10, 15, 30, 60, 120, 300}
		if !slices.Contains(every, s.KeepAliveSeconds) {
			every = append(every, s.KeepAliveSeconds)
			slices.Sort(every)
		}
		names := make([]string, len(every))
		for i, sec := range every {
			names[i] = m.Seconds(strconv.Itoa(sec))
			if sec == 0 {
				names[i] = m.StateOff()
			}
		}
		g.pick("keep", m.KeepAlive(), "", names, slices.Index(every, s.KeepAliveSeconds), func(i int) {
			s.KeepAliveSeconds, *changed = every[i], true
		})
		g.toggle("recon", m.AutoReconnect(), "", &s.AutoReconnect, changed)
		a.antiIdleRows(g, m, s, changed)
		g.row(m.TermType(), "", func() { a.termTypeRow(c, m, tok, s, changed) })
	})
	a.settingsSection(c, tok, m.CompletionSection(), func(g *settingsGroup) {
		note := m.TerminalCompletionShortcut(a.suggestionKeyText(m))
		g.choice("completion", m.TerminalCompletion(), note, []string{settings.CompletionOff, settings.CompletionInline, settings.CompletionAuto},
			[]string{m.CompletionOff(), m.CompletionInline(), m.CompletionAuto()}, &s.TerminalCompletion, changed)
	})
	a.settingsSection(c, tok, m.ClipboardSection(), func(g *settingsGroup) {
		g.choice("rightclick", m.RightClick(), "", []string{settings.RightClickMenu, settings.RightClickPaste, settings.RightClickCopyPaste},
			[]string{m.RightClickMenu(), m.Paste(), m.RightClickCopyPaste()}, &s.TerminalRightClick, changed)
		g.toggle("copyonselect", m.CopyOnSelect(), "", &s.CopyOnSelect, changed)
		g.choice("osc52", m.Osc52Title(), "", []string{settings.OSC52Allow, settings.OSC52Ask, settings.OSC52Deny},
			[]string{m.Osc52Allow(), m.Osc52Ask(), m.Osc52Deny()}, &s.OSC52Write, changed)
		g.row(m.Osc52Limit(), "", func() {
			if kit.NumberInput(c.Key("osc52max"), &a.osc52KiB, 64, 8192, 64, m.Osc52Limit(), false) {
				s.OSC52MaxBytes = int(a.osc52KiB) << 10
				*changed = true
			}
		})
	})
	a.settingsSection(c, tok, m.LocalTerminal(), func(g *settingsGroup) {
		g.toggle("localstart", m.OpenLocalOnStart(), "", &s.OpenLocalOnStart, changed)
		if len(a.shells) < 2 {
			return
		}
		names := make([]string, len(a.shells))
		cur := 0
		for i, sh := range a.shells {
			names[i] = sh.Name
			if sh.ID == s.LocalShell {
				cur = i
			}
		}
		g.pick("localshell", m.DefaultShell(), "", names, cur, func(i int) { s.LocalShell, *changed = a.shells[i].ID, true })
	})
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		if g.open(m.TermXferSection(), "", "", func() { kit.Tile(c, icons.Swap, tok.TintAt(7), tileSize) }) {
			a.openSettings(prefTransfer)
		}
	})
}

// prefTerminalTransfers are the transfers a terminal's shell starts with rz
// and sz, or trz and tsz.
func (a *App) prefTerminalTransfers(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		g.row(m.TermXferZmodem(), "", func() {
			on := s.ZmodemEnabled()
			if kit.Switch(c.Key("termxfer:zmodem"), &on).Label(m.TermXferZmodem()).Changed() {
				s.SetZmodemEnabled(on)
				*changed = true
			}
		})
		if s.ZmodemEnabled() {
			g.row(m.TermXferRzArgs(), "", func() {
				a.transferArgsField(c, m, tok, "termxfer:rzargs", "rz", settings.DefaultRzArgs,
					&a.rzArgs, &a.rzArgsFocus, &s.TerminalTransfer.RzArgs,
					m.TermXferRzArgs(), m.TermXferRzArgsPlaceholder(), m.TermXferRzArgsReset(), changed)
			})
		}
	})
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		g.row(m.TermXferTrzsz(), "", func() {
			on := s.TrzszEnabled()
			if kit.Switch(c.Key("termxfer:trzsz"), &on).Label(m.TermXferTrzsz()).Changed() {
				s.SetTrzszEnabled(on)
				*changed = true
			}
		})
		if s.TrzszEnabled() {
			g.row(m.TermXferTrzArgs(), "", func() {
				a.transferArgsField(c, m, tok, "termxfer:trzargs", "trz", "",
					&a.trzArgs, &a.trzArgsFocus, &s.TerminalTransfer.TrzArgs,
					m.TermXferTrzArgs(), m.TermXferTrzArgsPlaceholder(), m.TermXferTrzArgsReset(), changed)
			})
		}
	})
	if !s.AnyTerminalTransferEnabled() {
		return
	}
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		codes, labels := []string{settings.TermDropAsk}, []string{m.TermXferDropAsk()}
		if s.ZmodemEnabled() {
			codes, labels = append(codes, settings.TermDropZmodem), append(labels, m.TermXferDropProtoRz())
		}
		if s.TrzszEnabled() {
			codes, labels = append(codes, settings.TermDropTrzsz), append(labels, m.TermXferDropProtoTrz())
		}
		g.pick("termxfer:drop", m.TermXferDropProtocol(), "", labels, slices.Index(codes, s.EffectiveDropProtocol()), func(i int) {
			s.TerminalTransfer.DropProtocol, *changed = codes[i], true
		})
		g.row(m.TermXferDownloadFolder(), "", func() {
			names := []string{m.TermXferDropAsk(), m.TermXferDownloadUseDefault()}
			cur := names[0]
			if s.TerminalTransfer.DownloadAsk == settings.TermDownloadDefault {
				cur = names[1]
			}
			dir := a.termXferDownloadsDir()
			folderPath(c, tok, dir)
			if (kit.IconButton{Icon: icons.Edit, Label: m.TermXferChangeDownloadFolder(), Disabled: a.p.PickFolder == nil, Size: kit.Small}).Clicked(c, "termxfer-dir:choose") {
				a.chooseTermXferDownloadDir(m, dir)
			}
			if (kit.IconButton{Icon: icons.Reset, Label: m.TermXferResetDownloadFolder(), Disabled: s.TerminalTransfer.DownloadDir == "", Size: kit.Small}).Clicked(c, "termxfer-dir:reset") {
				s.TerminalTransfer.DownloadDir, *changed = "", true
			}
			if kit.ValueSelect(c.Key("termxfer:dlask"), &cur, names).Label(m.TermXferDownloadFolder()).Changed() {
				s.TerminalTransfer.DownloadAsk, *changed = settings.TermDownloadAsk, true
				if cur == names[1] {
					s.TerminalTransfer.DownloadAsk = settings.TermDownloadDefault
				}
			}
		})
	})
}

// folderPath is a folder of this computer at the end of a row, its middle
// left out when it is long.
func folderPath(c *ui.Context, tok theme.Tokens, dir string) {
	ui.Text(c, dir).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine().TruncateMiddle().MaxWidth(260).Tooltip(dir)
}

func (a *App) transferArgsField(c *ui.Context, m locales.Messages, tok theme.Tokens, key, cmd, def string, buf *string, wasFocused *bool, target *string, label, placeholder, resetLabel string, changed *bool) {
	ui.Text(c, cmd).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
	in := kit.TextInput(c.Key(key), buf).Label(label).Placeholder(placeholder).Width(120)
	focused := in.Focused()
	focusLeft := in.FocusLeft()
	switch {
	case in.Submitted() || focusLeft || (*wasFocused && !focused):
		if clean, ok := settings.ParseTransferArgs(cmd, *buf); !ok {
			*buf = *target
			a.toast(func(m locales.Messages) ui.Toast { return ui.Toast{Title: m.TermXferArgsInvalid(), Type: "error"} })
		} else {
			*buf = clean
			if clean != *target {
				*target, *changed = clean, true
			}
		}
	case focused && *buf != *target && in.Shortcut(0, ui.KeyEscape):
		*buf = *target
	}
	*wasFocused = focused
	if (kit.IconButton{Icon: icons.Reset, Label: resetLabel, Disabled: *target == def && *buf == def, Size: kit.Small}).Clicked(c, key+":reset") {
		*buf, *target, *changed = def, def, true
	}
}

// metricsEvery are the seconds between two readings to choose from.
var metricsEvery = []int{1, 2, 5, 10}

// prefMonitoring is how the metrics page reads and shows the servers, and
// the bar of a terminal.
func (a *App) prefMonitoring(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		g.choice("tempunit", m.MetricTempUnit(), "", []string{"", settings.TempFahrenheit}, []string{"°C", "°F"}, &s.TempUnit, changed)
		g.choice("sizeunit", m.MetricSizeUnit(), "", []string{"", settings.SizeDecimal}, []string{m.MetricSizeBinary(), m.MetricSizeDecimal()}, &s.SizeUnit, changed)
		names := make([]string, len(metricsEvery))
		for i, sec := range metricsEvery {
			names[i] = m.Seconds(strconv.Itoa(sec))
		}
		g.pick("metevery", m.MetricsInterval(), "", names, slices.Index(metricsEvery, session.MetricsInterval(s.MetricsInterval)), func(i int) {
			s.MetricsInterval, *changed = metricsEvery[i], true
		})
		g.choice("metcard", m.ShellCardStyle(), "", []string{"", settings.MetricCardCompact}, []string{m.ShellCardFull(), m.ShellCardCompact()}, &s.MetricCard, changed)
		g.toggle("latency", m.MetricLatency(), "", &s.ShowLatency, changed)
		g.toggleNot("offlinelast", m.MetricOfflineLast(), "", &s.OfflineInPlace, changed)
		g.toggle("summary", m.MetricSummary(), "", &s.SummaryCards, changed)
	})
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		g.toggleNot("autoconnect", m.ShellAutoConnect(), "", &s.ConnectOnDemand, changed)
		g.toggle("soleserver", m.MetricSoleServer(), "", &s.SoleServerOpen, changed)
	})
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		g.toggle("meton", m.MetricsBar(), "", &s.MetricsEnabled, changed)
		g.row(m.MetricsMount(), "", func() {
			in := kit.TextInput(c.Key("metmount"), &a.metMount).Label(m.MetricsMount()).Placeholder("/data").Width(180)
			focused := in.Focused()
			focusLeft := in.FocusLeft()
			// Enter, or the caret leaving the field. Typing restarts
			// the remote command, so it waits for one of those.
			switch {
			case in.Submitted() || focusLeft || (a.metMountFocus && !focused):
				if s.MetricsMount != a.metMount {
					s.MetricsMount = a.metMount
					*changed = true
				}
			case focused && a.metMount != s.MetricsMount && in.Shortcut(0, ui.KeyEscape):
				a.metMount = s.MetricsMount
			}
			a.metMountFocus = focused
		})
	})
}

func (a *App) prefFiles(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		g.row(m.DefaultDownloadFolder(), "", func() {
			dir := a.downloadsDir()
			folderPath(c, tok, dir)
			if (kit.IconButton{Icon: icons.Edit, Label: m.ChangeDownloadFolder(), Disabled: a.p.PickFolder == nil, Size: kit.Small}).Clicked(c, "download-dir:choose") {
				a.chooseDownloadDir(m, dir)
			}
			if (kit.IconButton{Icon: icons.Reset, Label: m.ResetDownloadFolder(), Disabled: s.DownloadDir == "", Size: kit.Small}).Clicked(c, "download-dir:reset") {
				s.DownloadDir, *changed = "", true
			}
		})
		g.row(m.TransferConcurrency(), "", func() {
			if kit.NumberInput(c.Key("conc"), &a.concChoice, 1, 10, 1, m.TransferConcurrency(), false) {
				s.TransferConcurrency = int(a.concChoice)
				*changed = true
			}
		})
		g.toggle("keepawake", m.KeepAwake(), "", &s.KeepAwake, changed)
		g.row(m.OpenConfirmMB(), "", func() {
			if kit.NumberInput(c.Key("openmb"), &a.openMBChoice, 1, 1024, 1, m.OpenConfirmMB(), false) {
				s.OpenConfirmMB = int(a.openMBChoice)
				*changed = true
			}
		})
		g.choice("filesedge", m.FilesEdge(), "", []string{settings.FilesRight, settings.FilesBelow}, []string{m.FilesEdgeRight(), m.FilesEdgeBelow()}, &s.FilesEdge, changed)
		g.toggleNot("showhiddenlocal", m.ShowHiddenLocal(), "", &s.HideHiddenLocal, changed)
		g.toggleNot("showhiddenremote", m.ShowHiddenRemote(), "", &s.HideHiddenRemote, changed)
		names := make([]string, len(settings.FilesZooms))
		for i, z := range settings.FilesZooms {
			names[i] = zoomLabel(m, z)
		}
		g.pick("fileszoom", m.FilesZoom(), "", names, slices.Index(settings.FilesZooms, int(s.FilesScale()*100+0.5)), func(i int) {
			s.FilesZoom, *changed = settings.FilesZooms[i], true
		})
	})
	a.prefUploads(c, m, tok, s, changed)
	a.prefExternal(c, m, tok, s, changed)
}

func (a *App) chooseDownloadDir(m locales.Messages, start string) {
	title := m.ChangeDownloadFolder()
	go func() {
		dir, err := a.p.PickFolder(title, start)
		a.post(func() {
			if err != nil {
				a.toastError(m.ErrGeneric(err.Error()))
				return
			}
			if dir != "" {
				s := a.settings
				s.DownloadDir = dir
				if err := a.ApplySettings(s); err != nil {
					a.toastError(m.ErrGeneric(err.Error()))
				}
			}
		})
	}()
}

func (a *App) chooseTermXferDownloadDir(m locales.Messages, start string) {
	title := m.TermXferChangeDownloadFolder()
	go func() {
		dir, err := a.p.PickFolder(title, start)
		a.post(func() {
			if err != nil {
				a.toastError(m.ErrGeneric(err.Error()))
				return
			}
			if dir != "" {
				s := a.settings
				s.TerminalTransfer.DownloadDir = dir
				if err := a.ApplySettings(s); err != nil {
					a.toastError(m.ErrGeneric(err.Error()))
				}
			}
		})
	}()
}

// shortcutKeys lists the keys to show in settings. Super+Right is the
// usual End key on Mac keyboards without a dedicated one.
func (a *App) shortcutKeys(id string) ([]keymap.Combo, bool) {
	k, custom := shortcutFor(runtime.GOOS, a.settings.Shortcuts, id)
	if id == actTermSuggest && !custom {
		if runtime.GOOS == "darwin" {
			return suggestionDefaults[:], false
		}
		return suggestionDefaults[:2], false
	}
	return []keymap.Combo{k}, custom
}

func (a *App) suggestionKeyText(m locales.Messages) string {
	keys, _ := a.shortcutKeys(actTermSuggest)
	var names []string
	for _, k := range keys {
		names = append(names, keymap.Text(runtime.GOOS, k.Mods, k.Key))
	}
	return strings.Join(names, " "+m.ShortcutOr()+" ")
}

func shortcutCaps(c *ui.Context, m locales.Messages, keys []keymap.Combo) {
	tok := kit.Tokens(c)
	for i, k := range keys {
		if i > 0 {
			ui.Text(c, m.ShortcutOr()).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
		}
		for _, cap := range keymap.Caps(runtime.GOOS, k.Mods, k.Key) {
			keyCap(c, tok, cap)
		}
	}
}

// shortcutsPage lists the actions with their shortcuts: each records a
// new one, or goes back to its own.
func (a *App) shortcutsPage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	custom := false
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		for i, ac := range actions {
			keys, changed := a.shortcutKeys(ac.id)
			label := ac.label(m)
			recording := a.recording == ac.id
			note := ""
			switch {
			case recording:
				note = m.ShortcutRecordHint()
			case ac.id == actTermSuggest:
				note = m.ShortcutSuggestionNote()
			case ac.id == actTermCopy && keys[0] == (keymap.Combo{Mods: ui.Ctrl, Key: ui.KeyC}):
				note = m.ShortcutTerminalCopyCtrlCNote()
			}
			custom = custom || changed
			g.row(label, note, func() {
				if recording {
					a.shortcutRecorder(c, m, tok, label)
					return
				}
				shortcutCaps(c, m, keys)
				if (kit.IconButton{Icon: icons.Record, Label: m.ShortcutRecord(label), Size: kit.Small}).Clicked(c, "sc:rec:"+ac.id) {
					a.recording, a.recordErr = ac.id, ""
				}
				if changed && (kit.IconButton{Icon: icons.Reset, Label: m.ShortcutReset(label), Size: kit.Small}).Clicked(c, "sc:reset:"+ac.id) {
					if err := a.setShortcut(m, ac.id, keymap.Combo{}); err != nil {
						a.toastError(m.ErrGeneric(err.Error()))
					}
				}
			}, func() { kit.Tile(c, ac.icon, tok.TintAt(i), tileSize) })
		}
	})
	if !custom {
		return
	}
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		if g.act(icons.Reset, m.ShortcutsResetAll(), true, false) {
			s := a.settings
			s.Shortcuts = nil
			a.recording, a.recordErr = "", ""
			if err := a.ApplySettings(s); err != nil {
				a.toastError(m.ErrGeneric(err.Error()))
			}
		}
	})
}

// shortcutRecorder takes the keys while a shortcut is recorded: the next
// one pressed with its modifiers becomes it, Esc gives up.
func (a *App) shortcutRecorder(c *ui.Context, m locales.Messages, tok theme.Tokens, label string) {
	if a.recordErr != "" {
		ui.Text(c, a.recordErr).FontSize(theme.Caption).TextColor(tok.Danger).MaxWidth(260)
	}
	box := ui.Box(c.Key("sc:recorder")).Focusable().Label(m.ShortcutRecord(label)).MinWidth(120).Height(24).Padding(0, 10).
		Radius(theme.RadiusSmall).Background(tok.Accent.Alpha(0.12)).Border(1, tok.Accent).Center()
	box.Focus()
	box.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputCommand && runtime.GOOS == "darwin" {
			if _, ok := darwinCommandCombo(ev.Text); ok {
				a.recordKey(m, ev)
				return true
			}
			return false
		}
		if ev.Kind != ui.InputKeyDown {
			return false
		}
		a.recordKey(m, ev)
		return true
	})
	box.Children(func() {
		ui.Text(c, m.ShortcutPressKeys()).FontSize(theme.Footnote).FontWeight(500).TextColor(tok.Accent).SingleLine()
	})
	if (kit.IconButton{Icon: icons.Close, Label: m.Cancel(), Size: kit.Small}).Clicked(c, "sc:cancel") {
		a.recording, a.recordErr = "", ""
	}
}

// darwinCommandCombo maps an Edit menu command back to its macOS shortcut
// so the shortcut recorder can capture ⌘C, ⌘V and the other Edit keys.
func darwinCommandCombo(cmd string) (keymap.Combo, bool) {
	switch cmd {
	case "copy":
		return keymap.Combo{Mods: ui.Super, Key: ui.KeyC}, true
	case "cut":
		return keymap.Combo{Mods: ui.Super, Key: ui.KeyX}, true
	case "paste", "pasteAndMatchStyle":
		return keymap.Combo{Mods: ui.Super, Key: ui.KeyV}, true
	case "selectAll":
		return keymap.Combo{Mods: ui.Super, Key: ui.KeyA}, true
	case "undo":
		return keymap.Combo{Mods: ui.Super, Key: ui.KeyZ}, true
	case "redo":
		return keymap.Combo{Mods: ui.Super | ui.Shift, Key: ui.KeyZ}, true
	}
	return keymap.Combo{}, false
}

// recordKey takes a key (or macOS Edit menu command) pressed while a
// shortcut is recorded.
func (a *App) recordKey(m locales.Messages, ev ui.InputEvent) {
	var k keymap.Combo
	if ev.Kind == ui.InputCommand {
		var ok bool
		if k, ok = darwinCommandCombo(ev.Text); !ok {
			return
		}
	} else {
		key := ev.Key
		if key == ui.KeyUnknown {
			key = ev.PhysicalKey
		}
		if key == ui.KeyUnknown {
			return // a modifier on its own, or Caps Lock: the key comes next
		}
		if key == ui.KeyEscape && ev.Mods == 0 {
			a.recording, a.recordErr = "", ""
			return
		}
		k = keymap.Combo{Mods: ev.Mods, Key: key}
	}
	if err := a.setShortcut(m, a.recording, k); err != nil {
		a.recordErr = m.ErrGeneric(err.Error())
		return
	}
	a.recording, a.recordErr = "", ""
}

// keyCap is one key of a shortcut, drawn as a key.
func keyCap(c *ui.Context, tok theme.Tokens, s string) {
	ui.Box(c).MinWidth(24).Height(22).Padding(0, 7).Radius(theme.RadiusSmall).Background(tok.Inset).Border(1, tok.Border).
		Center().Children(func() {
		ui.Text(c, s).FontSize(theme.Footnote).FontWeight(500).SingleLine()
	})
}

// aboutPage is the app itself, its folders and its license.
func (a *App) aboutPage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	v := a.p.Version
	if v == "" {
		v = "dev"
	}
	ui.Column(c.Key("aboutapp")).FillWidth().Padding(theme.Space(4), 0, theme.Space(1), 0).Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
		a.showLogo(c, 84, m.AppName())
		ui.Text(c, m.AppName()).FontSize(theme.Title1).FontWeight(700).Margin(theme.Space(1), 0, 0, 0)
	})
	value := func(s string) func() {
		return func() { ui.Text(c, s).FontSize(theme.Body).TextColor(tok.TextMuted).SingleLine() }
	}
	a.updateSection(c, m, tok)
	a.settingsSection(c, tok, m.AboutInfo(), func(g *settingsGroup) {
		g.row(m.AboutVersion(), "", value(v))
		g.row(m.AboutPlatform(), "", value(runtime.GOOS+" / "+runtime.GOARCH))
		folder := func(key, label, dir, open string, make bool) {
			note := dir
			if dir == "" {
				note = m.AboutDataInMemory()
			}
			g.row(label, note, func() {
				if dir == "" || a.p.OpenPath == nil || !kit.ClickIcon(c, key, icons.OpenFile, open) {
					return
				}
				var err error
				if make {
					err = os.MkdirAll(dir, 0o700)
				}
				if err == nil {
					err = a.p.OpenPath(dir)
				}
				if err != nil {
					c.AddToast(ui.Toast{Title: m.ErrGeneric(err.Error()), Type: "error"})
				}
			})
		}
		if a.p.Phone { // no other app sees its folders
			if a.kc.PasswordProtected() {
				g.row(m.AboutSecrets(), m.SecretsMasterPassword(), func() {
					if kit.Pill(c, m.ChangePasswordEllipsis(), false, false, false) {
						a.withSecrets(func() { a.openMasterPassword(masterPwChange) })
					}
				})
			}
			return
		}
		folder("datadir", m.AboutDataFolder(), a.p.DataDir, m.OpenDataFolder(), false)
		folder("logsdir", m.AboutLogsFolder(), a.p.LogsDir, m.OpenLogsFolder(), true)
		a.storageRow(c, m, g)
		if !a.kc.PasswordProtected() {
			g.row(m.AboutSecrets(), "", value(m.SecretsKeychain()))
			return
		}
		g.row(m.AboutSecrets(), m.SecretsMasterPassword(), func() {
			if kit.Pill(c, m.UseSystemKeychainEllipsis(), false, false, false) {
				a.withSecrets(func() { a.openMasterPassword(masterPwSystem) })
			}
			if kit.Pill(c, m.ChangePasswordEllipsis(), false, false, false) {
				a.withSecrets(func() { a.openMasterPassword(masterPwChange) })
			}
		})
	})
	a.settingsSection(c, tok, m.AboutLinks(), func(g *settingsGroup) {
		if a.p.Phone && a.p.Updates == nil && g.open(m.UpdateCheck(), "", "") {
			c.Services().OpenURL(releasesURL)
		}
		g.row(m.PrivacyPolicy(), "", func() { ui.Link(c.Key("privacy"), "PRIVACY.md", privacyURL).FontSize(theme.Body) })
		g.row(m.License(), "", func() { ui.Link(c.Key("license"), "AGPL-3.0", licenseURL).FontSize(theme.Body) })
	})
}
