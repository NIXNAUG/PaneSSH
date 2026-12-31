package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/remote/session"
	"panessh/internal/term/highlight"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The settings' search finds the pages and the settings on them by what
// they are called, in the field of the More page's top bar: the matches
// show by page in place of the More page's rows, and choosing one opens its
// page at it.

// prefSearchState is the settings' search: what is typed, the match
// chosen, and the row an opened page scrolls to and lights.
type prefSearchState struct {
	query string
	sel   int
	// reveal scrolls to the match chosen, after the keyboard moved it
	reveal bool
	// focus gives the field the keyboard in the next frame
	focus bool
	// row is the label of the row or section the page scrolls to when it
	// is next drawn, flash the one lit until flashTill
	row       string
	flash     string
	flashTill time.Time
}

// prefFlashFor is how long a row found stays lit.
const prefFlashFor = 1500 * time.Millisecond

// settingEntry is a setting the search finds, on its page: the label of
// its row (or the title of its section), and the tile the row shows, its
// icon on theme tint number tint.
type settingEntry struct {
	page  prefPage
	label func(locales.Messages) string
	icon  *icons.Icon
	tint  int
}

// settingEntries are the settings on the pages, by page in the order of
// the More page. A new row or section of a page is added here
// (TestSettingsIndexCoversPages tells of one missing).
var settingEntries = []settingEntry{
	{prefGeneral, locales.Messages.Language, icons.Language, 2},
	{prefGeneral, locales.Messages.ShellRememberPage, icons.Uptime, 5},
	{prefGeneral, locales.Messages.RememberLayout, icons.RestoreWindow, 4},
	{prefGeneral, locales.Messages.PrivacyMode, icons.Privacy, 1},
	{prefGeneral, locales.Messages.WindowTraySection, nil, 0},
	{prefGeneral, locales.Messages.OpenAtLogin, icons.LoginItem, 0},
	{prefGeneral, locales.Messages.LoginShowWindow, icons.ShowWindow, 7},
	{prefGeneral, locales.Messages.CloseBehavior, icons.CloseWindow, 6},
	{prefGeneral, locales.Messages.TrayIconStyle, icons.TrayIcon, 3},
	{prefNotify, locales.Messages.CommandDoneNotify, icons.Bell, 6},
	{prefNotify, locales.Messages.CommandDoneMinTime, icons.Timer, 1},
	{prefNotify, locales.Messages.Osc52Notify, icons.Paste, 2},
	{prefNotify, locales.Messages.ExternalNotify, icons.ExternalEdit, 7},
	{prefNotify, locales.Messages.NotificationTest, icons.Send, 0},
	{prefAppearance, locales.Messages.Theme, icons.Appearance, 2},
	{prefAppearance, locales.Messages.NewYearShow, icons.StarOn, 1},
	{prefAppearance, locales.Messages.ThemeMode, icons.Theme, 4},
	{prefAppearance, locales.Messages.UiZoom, icons.Zoom, 7},
	{prefAppearance, locales.Messages.InterfaceFont, icons.FontFamily, 5},
	{prefAppearance, locales.Messages.BackgroundSection, icons.Image, 0},
	{prefAppearance, locales.Messages.BackgroundFit, icons.FullView, 2},
	{prefAppearance, locales.Messages.MaterialSection, nil, 0},
	{prefAppearance, locales.Messages.MaterialChrome, icons.Window, 7},
	{prefAppearance, locales.Messages.MaterialContent, icons.CardStyle, 3},
	{prefMonitoring, locales.Messages.MetricTempUnit, icons.Temperature, 1},
	{prefMonitoring, locales.Messages.MetricSizeUnit, icons.Drive, 4},
	{prefMonitoring, locales.Messages.MetricsInterval, icons.Uptime, 3},
	{prefMonitoring, locales.Messages.ShellCardStyle, icons.CardStyle, 5},
	{prefMonitoring, locales.Messages.MetricLatency, icons.Gauge, 7},
	{prefMonitoring, locales.Messages.MetricOfflineLast, icons.ToBottom, 1},
	{prefMonitoring, locales.Messages.MetricSummary, icons.Stack, 4},
	{prefMonitoring, locales.Messages.ShellAutoConnect, icons.Pulse, 0},
	{prefMonitoring, locales.Messages.MetricSoleServer, icons.FullView, 7},
	{prefMonitoring, locales.Messages.MetricsBar, icons.Terminal, 2},
	{prefMonitoring, locales.Messages.MetricsMount, icons.Disk, 3},
	{prefTerminal, locales.Messages.ColorScheme, nil, 0},
	{prefTerminal, locales.Messages.SchemeDarkLabel, icons.Appearance, 3},
	{prefTerminal, locales.Messages.SchemeLightLabel, icons.Appearance, 7},
	{prefTerminal, locales.Messages.SchemeImport, icons.Brush, 2},
	{prefTerminal, locales.Messages.FontsSection, nil, 0},
	{prefTerminal, locales.Messages.TerminalFont, icons.FontFamily, 5},
	{prefTerminal, locales.Messages.FontSize, icons.FontSize, 7},
	{prefTerminal, locales.Messages.TerminalFallbackFont, icons.FontFallback, 4},
	{prefTerminal, locales.Messages.MonospacedOnly, icons.Monospace, 2},
	{prefTerminal, locales.Messages.TerminalLineHeight, icons.LineHeight, 0},
	{prefTerminal, locales.Messages.TerminalCharWidth, icons.LetterSpace, 1},
	{prefTerminal, locales.Messages.TermDisplaySection, nil, 0},
	{prefTerminal, locales.Messages.CursorShape, icons.CursorShape, 4},
	{prefTerminal, locales.Messages.TerminalCursorBlink, icons.Blink, 7},
	{prefTerminal, locales.Messages.TerminalLineNumbers, icons.LineNumbers, 2},
	{prefTerminal, locales.Messages.TerminalTimestamps, icons.Uptime, 1},
	{prefTerminal, locales.Messages.TerminalScrollOnKey, icons.ScrollKey, 3},
	{prefTerminal, locales.Messages.TermSessionSection, nil, 0},
	{prefTerminal, locales.Messages.TermPicker, icons.Tmux, 7},
	{prefTerminal, locales.Messages.TermNewHere, icons.FolderHere, 4},
	{prefTerminal, locales.Messages.TermFilesHere, icons.Folder, 7},
	{prefTerminal, locales.Messages.ReturnToFolder, icons.FolderReturn, 0},
	{prefTerminal, locales.Messages.ExitClose, icons.Exit, 6},
	{prefTerminal, locales.Messages.ConnectionSection, nil, 0},
	{prefTerminal, locales.Messages.KeepAlive, icons.Pulse, 5},
	{prefTerminal, locales.Messages.AutoReconnect, icons.Reconnect, 0},
	{prefTerminal, locales.Messages.AntiIdle, icons.KeepAlive, 4},
	{prefTerminal, locales.Messages.AntiIdleSeconds, icons.Timer, 1},
	{prefTerminal, locales.Messages.AntiIdleSend, icons.ScrollKey, 7},
	{prefTerminal, locales.Messages.AntiIdleWhen, icons.Sliders, 2},
	{prefTerminal, locales.Messages.TermType, icons.Braces, 4},
	{prefTerminal, locales.Messages.CompletionSection, nil, 0},
	{prefTerminal, locales.Messages.TerminalCompletion, icons.Completion, 3},
	{prefTerminal, locales.Messages.ClipboardSection, nil, 0},
	{prefTerminal, locales.Messages.RightClick, icons.Mouse, 7},
	{prefTerminal, locales.Messages.CopyOnSelect, icons.Copy, 0},
	{prefTerminal, locales.Messages.Osc52Title, icons.Paste, 2},
	{prefTerminal, locales.Messages.Osc52Limit, icons.Limit, 1},
	{prefTerminal, locales.Messages.LocalTerminal, icons.LocalShell, 4},
	{prefTerminal, locales.Messages.OpenLocalOnStart, icons.LocalShell, 4},
	{prefTerminal, locales.Messages.DefaultShell, icons.Command, 3},
	{prefHighlight, locales.Messages.HighlightOn, icons.Highlight, 5},
	{prefHighlight, locales.Messages.HighlightOverride, icons.Brush, 1},
	{prefHighlight, locales.Messages.HighlightFullScreen, icons.FullView, 7},
	{prefHighlight, locales.Messages.HighlightPresets, nil, 0},
	{prefHighlight, locales.Messages.HighlightRules, nil, 0},
	{prefTransfer, locales.Messages.TermXferZmodem, icons.Swap, 7},
	{prefTransfer, locales.Messages.TermXferRzArgs, icons.Braces, 4},
	{prefTransfer, locales.Messages.TermXferTrzsz, icons.Swap, 0},
	{prefTransfer, locales.Messages.TermXferTrzArgs, icons.Braces, 2},
	{prefTransfer, locales.Messages.TermXferDropProtocol, icons.Hand, 3},
	{prefTransfer, locales.Messages.TermXferDownloadFolder, icons.FolderDownload, 1},
	{prefFiles, locales.Messages.DefaultDownloadFolder, icons.FolderDownload, 7},
	{prefFiles, locales.Messages.TransferConcurrency, icons.Queue, 4},
	{prefFiles, locales.Messages.KeepAwake, icons.KeepAlive, 5},
	{prefFiles, locales.Messages.OpenConfirmMB, icons.FileSize, 1},
	{prefFiles, locales.Messages.FilesEdge, icons.SplitPane, 3},
	{prefFiles, locales.Messages.ShowHiddenLocal, icons.ShowHidden, 2},
	{prefFiles, locales.Messages.ShowHiddenRemote, icons.ShowHidden, 0},
	{prefFiles, locales.Messages.FilesZoom, icons.Zoom, 7},
	{prefFiles, locales.Messages.UploadSection, nil, 0},
	{prefFiles, locales.Messages.UploadFileMode, icons.Chmod, 6},
	{prefFiles, locales.Messages.IgnoreSystemFiles, icons.SystemFiles, 4},
	{prefFiles, locales.Messages.UploadGitignore, icons.GitIgnore, 1},
	{prefFiles, locales.Messages.UnsafeUploadDir, icons.Shield, 0},
	{prefFiles, locales.Messages.ExternalEdits, nil, 0},
	{prefFiles, locales.Messages.FileEditor, icons.EditFile, 7},
	{prefFiles, locales.Messages.EditorCompletion, icons.Braces, 0},
	{prefFiles, locales.Messages.ExternalEditors, icons.OpenWithApp, 3},
	{prefFiles, locales.Messages.ExternalUpload, icons.Upload, 2},
	{prefChat, locales.Messages.AiSystemPrompt, nil, 0},
	{prefChat, locales.Messages.AiTemperature, nil, 0},
	{prefChat, locales.Messages.AiMaxOutput, icons.FontSize, 7},
	{prefChat, locales.Messages.AiEffortDefault, icons.Thinking, 1},
	{prefChat, locales.Messages.AiPermissionSection, nil, 0},
	{prefChat, locales.Messages.AiDefaultMode, icons.ModeAsk, 0},
	{prefChat, locales.Messages.AiReviewProvider, icons.ModeReview, 4},
	{prefChat, locales.Messages.AiReviewStrictness, icons.Limit, 1},
	{prefChat, locales.Messages.AiReviewWith, icons.Model, 3},
	{prefChat, locales.Messages.AiReviewKind, icons.Sliders, 2},
	{prefChat, locales.Messages.AiReviewModelName, icons.Chip, 7},
	{prefChat, locales.Messages.AiRequestSection, nil, 0},
	{prefChat, locales.Messages.AiContextLines, icons.ContextLines, 4},
	{prefChat, locales.Messages.AiMaxToolCalls, icons.Loop, 2},
	{prefChat, locales.Messages.AiRequestTimeout, icons.Hourglass, 5},
	{prefChat, locales.Messages.AiRedact, icons.Mask, 0},
	{prefChat, locales.Messages.AiAuditDays, icons.Audit, 1},
	{prefChat, locales.Messages.AiAgentSection, nil, 0},
	{prefChat, locales.Messages.AiSkillsPage, icons.Magic, 3},
	{prefChat, locales.Messages.AiDefaultAgent, icons.Robot, 7},
	{prefChat, locales.Messages.AiACP, icons.PlugSocket, 4},
	{prefChat, locales.Messages.AiConsentSection, nil, 0},
	{prefAI, locales.Messages.AiProvidersSection, nil, 0},
	{prefAgents, locales.Messages.ApiSection, nil, 0},
	{prefAgents, locales.Messages.McpEnable, icons.API, 1},
	{prefAgents, locales.Messages.FieldPort, icons.Ports, 4},
	{prefAgents, locales.Messages.ApiAddress, icons.API, 7},
	{prefAgents, locales.Messages.McpToken, icons.Key, 6},
	{prefAgents, locales.Messages.McpHostsSection, nil, 0},
	{prefAgents, locales.Messages.McpAllowlist, icons.AllowedHosts, 0},
	{prefAgents, locales.Messages.McpSection, nil, 0},
	{prefAgents, locales.Messages.McpAddress, icons.MCP, 3},
	{prefAgents, locales.Messages.McpSessions, nil, 0},
	{prefAgents, locales.Messages.SkillSection, nil, 0},
	{prefAgents, locales.Messages.SkillAbout, icons.Skill, 2},
	{prefCredentials, locales.Messages.LocalKeysSection, nil, 0},
	{prefCredentials, locales.Messages.LocalKeysTry, icons.Key, 0},
	{prefCredentials, locales.Messages.LocalKeysMCP, icons.MCP, 3},
	{prefBackup, locales.Messages.ExportBackup, icons.Upload, 7},
	{prefBackup, locales.Messages.RestoreBackup, icons.Reset, 0},
	{prefBackup, locales.Messages.ImportSSHConfig, icons.Import, 6},
	{prefAbout, locales.Messages.Updates, nil, 0},
	{prefAbout, locales.Messages.UpdateCheck, icons.Update, 0},
	{prefAbout, locales.Messages.UpdateHow, icons.Bell, 6},
	{prefAbout, locales.Messages.AboutInfo, nil, 0},
	{prefAbout, locales.Messages.AboutVersion, icons.Info, 7},
	{prefAbout, locales.Messages.AboutPlatform, icons.LocalDisk, 4},
	{prefAbout, locales.Messages.AboutDataFolder, icons.Folder, 2},
	{prefAbout, locales.Messages.AboutLogsFolder, icons.FileText, 1},
	{prefAbout, locales.Messages.StorageLocation, icons.Disk, 3},
	{prefAbout, locales.Messages.AboutSecrets, icons.Lock, 0},
	{prefAbout, locales.Messages.AboutLinks, nil, 0},
	{prefAbout, locales.Messages.PrivacyPolicy, icons.Lock, 0},
	{prefAbout, locales.Messages.License, icons.Certificate, 5},
}

// settingMark is the tile of the setting labelled label in m.
func settingMark(m locales.Messages, label string) (settingEntry, bool) {
	marks := settingMarks[m]
	if marks == nil {
		marks = map[string]settingEntry{}
		for _, e := range rowEntries() {
			if name := e.label(m); e.icon != nil && marks[name].icon == nil {
				marks[name] = e
			}
		}
		settingMarks[m] = marks
	}
	e, ok := marks[label]
	return e, ok
}

// settingMarks are the settings with a tile by their label, for each
// language they showed in. The UI thread's.
var settingMarks = map[locales.Messages]map[string]settingEntry{}

// rowEntries are settingEntries with the rows this system has besides.
func rowEntries() []settingEntry {
	out := slices.Clone(settingEntries)
	if session.AgentSocketSupported {
		out = append(out, settingEntry{prefCredentials, locales.Messages.LocalKeysAgentSocket, icons.Quick, 1})
	}
	return out
}

// settingsIndex is everything the search finds on the pages: the settings
// above, the highlighting presets and the actions with a shortcut, as their
// pages list them.
func settingsIndex() []settingEntry {
	out := rowEntries()
	for _, p := range highlight.Presets {
		id := p.ID
		out = append(out, settingEntry{page: prefHighlight, label: func(m locales.Messages) string { return presetName(m, id) }})
	}
	for _, ac := range actions {
		out = append(out, settingEntry{page: prefShortcuts, label: ac.label})
	}
	return out
}

// settingHit is a page or a setting the search found; a page itself has
// no label.
type settingHit struct {
	page  prefPage
	label string
}

// settingHits are the hits on one page, the page first if it matched,
// then its settings, the best first.
type settingHits struct {
	item prefItem
	hits []settingHit
}

// matchScore is how well a title, with the rest of what finds it, matches
// all the words, which are in lower case: more for a title starting with a
// word, then a word of it starting so, then the word in it, then in the
// rest, then its letters in order in the title; 0 when a word does not
// match. No word matches everything.
func matchScore(title, rest string, words []string) int {
	if len(words) == 0 {
		return 1
	}
	title, rest = strings.ToLower(title), strings.ToLower(rest)
	total := 0
	for _, w := range words {
		switch {
		case strings.HasPrefix(title, w):
			total += 40
		case wordStarts(title, w):
			total += 30
		case strings.Contains(title, w):
			total += 20
		case strings.Contains(rest, w):
			total += 10
		case len(w) > 1 && inOrder(title, w):
			total += 5
		default:
			return 0
		}
	}
	return total
}

// wordStarts reports a word of s, after a space or a punctuation mark,
// starting with w.
func wordStarts(s, w string) bool {
	for i, r := range s {
		if strings.ContainsRune(" -_/.:(", r) && strings.HasPrefix(s[i+1:], w) {
			return true
		}
	}
	return false
}

// inOrder reports the runes of w in s in order, as "spr" in "split right".
func inOrder(s, w string) bool {
	for _, r := range w {
		i := strings.IndexRune(s, r)
		if i < 0 {
			return false
		}
		s = s[i+len(string(r)):]
	}
	return true
}

// settingsMatches are the pages and settings matching q in m, by page,
// the page with the best match first; none for an empty q. A setting
// matches by its label in m, and in English.
func settingsMatches(m locales.Messages, q string) []settingHits {
	words := strings.Fields(strings.ToLower(q))
	if len(words) == 0 {
		return nil
	}
	en := locales.In("en")
	type scored struct {
		hit   settingHit
		score int
	}
	byPage := map[prefPage][]scored{}
	enGroups := prefGroups(en)
	for _, g := range prefGroups(m) {
		for _, it := range g.items {
			enIt := prefItemOf(enGroups, it.page)
			if s := matchScore(it.title, enIt.title, words); s > 0 {
				// the page goes before its settings, whatever their score
				byPage[it.page] = append(byPage[it.page], scored{settingHit{page: it.page}, s + 1000})
			}
		}
	}
	seen := map[settingHit]bool{}
	for _, e := range settingsIndex() {
		h := settingHit{page: e.page, label: e.label(m)}
		if seen[h] {
			continue
		}
		seen[h] = true
		if s := matchScore(h.label, e.label(en), words); s > 0 {
			byPage[e.page] = append(byPage[e.page], scored{h, s})
		}
	}
	var out []settingHits
	best := map[prefPage]int{}
	for _, g := range prefGroups(m) {
		for _, it := range g.items {
			list := byPage[it.page]
			if len(list) == 0 {
				continue
			}
			slices.SortStableFunc(list, func(x, y scored) int { return y.score - x.score })
			hs := settingHits{item: it}
			for _, sc := range list {
				hs.hits = append(hs.hits, sc.hit)
				best[it.page] = max(best[it.page], sc.score%1000)
			}
			out = append(out, hs)
		}
	}
	slices.SortStableFunc(out, func(x, y settingHits) int { return best[y.item.page] - best[x.item.page] })
	return out
}

// prefItemOf is page p's item in groups.
func prefItemOf(groups []prefGroup, p prefPage) prefItem {
	for _, g := range groups {
		for _, it := range g.items {
			if it.page == p {
				return it
			}
		}
	}
	return prefItem{}
}

// openSetting shows the settings on page p, scrolled to the row or the
// section labelled label (none for the top of the page), lit a moment.
func (a *App) openSetting(p prefPage, label string) {
	a.openSettings(p)
	a.prefSearch.query, a.prefSearch.sel = "", 0
	a.prefSearch.row, a.prefSearch.flash, a.prefSearch.flashTill = label, label, time.Time{}
}

// revealRow scrolls to el, the row or section labelled label, when the
// search opened its page at it, and lights lit (el, or a section's
// title) a moment.
func (a *App) revealRow(c *ui.Context, tok theme.Tokens, label string, el, lit ui.Element) {
	if settingsRowDrawn != nil {
		settingsRowDrawn(label)
	}
	ps := &a.prefSearch
	if label == "" || label != ps.flash {
		return
	}
	now := c.Now()
	if label == ps.row {
		el.ScrollIntoView()
		ps.row, ps.flashTill = "", now.Add(prefFlashFor)
	}
	if now.Before(ps.flashTill) {
		lit.Background(tok.Accent.Alpha(0.12)).Radius(theme.RadiusCard)
		c.After(ps.flashTill.Sub(now))
		return
	}
	ps.flash = ""
}

// settingsRowDrawn hears of each row and section drawn on a settings
// page, by its label; tests set it.
var settingsRowDrawn func(label string)

// settingsSearchField is the search of the settings, in the top bar: Up
// and Down choose a match, Enter opens it, Escape empties the field.
func (a *App) settingsSearchField(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	ps := &a.prefSearch
	in := barSearch(c, m, tok, "pref:search", &ps.query, m.SearchSettings())
	if ps.focus {
		in.Focus()
		ps.focus = false
	}
	hits := settingsMatches(m, ps.query)
	n := 0
	for _, h := range hits {
		n += len(h.hits)
	}
	in.OnTextKey(func(k ui.TextKey) bool {
		if k.Mods != 0 || n == 0 {
			return false
		}
		switch k.Key {
		case ui.KeyDown:
			ps.sel++
		case ui.KeyUp:
			ps.sel--
		default:
			return false
		}
		ps.reveal = true
		return true
	})
	if in.Changed() {
		ps.sel = 0
	}
	ps.sel = max(0, min(ps.sel, n-1))
	if in.Submitted() && n > 0 {
		h := flatHits(hits)[ps.sel]
		a.openSetting(h.page, h.label)
	}
}

// flatHits are the hits of all pages, in the order they show.
func flatHits(hits []settingHits) []settingHit {
	var out []settingHit
	for _, h := range hits {
		out = append(out, h.hits...)
	}
	return out
}

// settingsResults shows the matches in place of the More page's rows: a
// card for each page, with a row for each match; a click opens the page at
// it.
func (a *App) settingsResults(c *ui.Context, m locales.Messages, tok theme.Tokens, hits []settingHits) {
	ps := &a.prefSearch
	if len(hits) == 0 {
		ui.Text(c, m.SettingsNoResults()).FontSize(theme.Body).TextColor(tok.TextMuted).Padding(0, theme.Space(4))
		return
	}
	i := 0
	for _, h := range hits {
		a.settingsSection(c, tok, h.item.title, func(g *settingsGroup) {
			for _, hit := range h.hits {
				if a.settingResult(g, m, h.item, hit, i == ps.sel) {
					a.openSetting(hit.page, hit.label)
				}
				i++
			}
		})
	}
	ps.reveal = false
}

// settingResult is one match's row: its label, or a page's title; it
// reports a click.
func (a *App) settingResult(g *settingsGroup, m locales.Messages, it prefItem, hit settingHit, chosen bool) bool {
	c, tok := g.c, g.tok
	label, ic, tint := hit.label, it.icon, it.tint
	if label == "" {
		label = it.title
	} else if mk, ok := settingMark(m, label); ok {
		ic, tint = mk.icon, mk.tint
	}
	g.line(tileInset)
	row := kit.PressRow(c, tok, "prefhit:"+string(hit.page)+":"+hit.label, label)
	if chosen {
		row.Background(tok.Hover)
		if a.prefSearch.reveal {
			row.ScrollIntoView()
		}
	}
	row.Children(func() {
		kit.Tile(c, ic, tok.TintAt(tint), tileSize)
		kit.RowName(c, tok, label, "")
		kit.Chevron(c, tok)
	})
	return row.Clicked()
}
