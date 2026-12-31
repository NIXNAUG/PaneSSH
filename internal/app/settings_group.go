package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The settings are pages of the dashboard, in the look of its More page,
// which lists them: cards of rows, each with a tile of its own color, its
// name, and at its end what it is set to. A page shows in place of the one
// it was opened from, and the round button of the top bar goes back to it.
//
//	settings_group.go          what the pages are built of, and going between them
//	settings_pages.go   the pages of the app itself
//	settings_search.go every setting with its tile, and the search over them
//	ai_settings.go     the assistant's models, chat settings and prompts

// settingsState is the settings as they show: the page, the search and
// the fields being edited. App embeds it.
type settingsState struct {
	// pref is the settings page showing, prefSearch the settings' search
	pref       prefPage
	prefSearch prefSearchState
	// pageScrolls are how far the pages of cards are scrolled, by key
	pageScrolls map[string]*ui.ScrollState
	// schemeScroll are how far the rows of color schemes are scrolled
	schemeScroll   map[string]*ui.ScrollState
	fontChoice     float64
	idleChoice     float64
	idleSendText   string
	idleSendCustom bool
	// the terminal's row height and cell width, in percent, as edited
	lineChoice, widthChoice float64
	// the transfers at once and the size to confirm opening, as edited
	concChoice, openMBChoice float64
	osc52KiB                 float64
	storage                  storageState
	// hlForm is the keyword highlighting rule sheet's draft while
	// hlEditing; hlHold keeps its pattern focused as it opens.
	hlForm    *hlRuleForm
	hlEditing bool
	hlHold    kit.FocusHold
	// recording is the action whose shortcut is being recorded, and
	// recordErr why the last key pressed for it could not be its shortcut
	recording, recordErr string
	metMount             string
	metMountFocus        bool
	// upMode is the uploaded files' permissions field, upModeFocus set
	// while it has the keyboard; edForm is the external editors' sheet.
	upMode      string
	upModeFocus bool
	// rzArgs and trzArgs are the terminal drag-and-drop upload flag fields.
	rzArgs       string
	rzArgsFocus  bool
	trzArgs      string
	trzArgsFocus bool
	edForm       *editorsForm
	edFormOpen   bool
	// termCustom shows the terminal type setting's custom field, termText
	// its text; termFocus is set while it has the keyboard (termTypeRow).
	termCustom bool
	termText   string
	termFocus  bool
	// login is the start at login (settings_login.go).
	login loginState
}

// pageWidth is the widest the cards of a page of the dashboard get.
const pageWidth float32 = 1080

// kit.RowHeight is the least height of a row of a card, tileSize the size of
// its tile, and tileInset where what follows the tile starts.
const (
	tileSize  float32 = 28
	tileInset float32 = 16 + tileSize + 12
)

// prefParents are the pages opened from another page of the settings
// rather than from the More page.
var prefParents = map[prefPage]prefPage{
	prefHighlight: prefTerminal,
	prefTransfer:  prefTerminal,
	prefSkills:    prefChat,
}

// settingsBack leaves the settings page showing for the one it is part of,
// else for what showed before the settings.
func (a *App) settingsBack() {
	if up, ok := prefParents[a.prefNow()]; ok {
		a.openSettings(up)
		return
	}
	a.closeSettings()
}

// inSettings reports whether the window shows a page of the settings.
func (a *App) inSettings() bool { return a.page == pageSettings }

// prefsView is the settings page showing: its title over its cards.
func (a *App) prefsView(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	cur := a.prefNow()
	if cur != prefAppearance {
		a.setBackgroundPreview(nil)
	}
	title := prefItemOf(prefGroups(m), cur).title
	ui.Column(c.Key("prefs")).Fill().MinHeight(0).Children(func() {
		if a.p.Phone { // the top bar has the title
			a.pageScroll(c, "prefpage:"+string(cur), func() { a.prefBody(c, m, tok, cur) })
			return
		}
		ui.Row(c.Key("prefhead")).FillWidth().Shrink(0).Height(44).Center().Children(func() {
			ui.Text(c, title).FontSize(theme.Title3).FontWeight(600).SingleLine()
		})
		a.pageScroll(c, "prefpage:"+string(cur), func() { a.prefBody(c, m, tok, cur) })
	})
	// a row the search found that the page did not draw is not waited for
	if ps := &a.prefSearch; ps.row != "" {
		ps.row, ps.flash = "", ""
	}
}

// pageScroll is the body of a page of cards: as wide as the window up to
// pageWidth, then in its middle. How far it is scrolled is kept under key,
// for the way back to it.
func (a *App) pageScroll(c *ui.Context, key string, body func()) {
	if a.pageScrolls == nil {
		a.pageScrolls = map[string]*ui.ScrollState{}
	}
	st := a.pageScrolls[key]
	if st == nil {
		st = &ui.ScrollState{}
		a.pageScrolls[key] = st
	}
	kit.FadeScroll(c, ui.Scroll(c.Key(key)), st).Grow(1).Shrink(1).MinHeight(0).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(theme.Space(1), pageEdge(c), theme.Space(8), pageEdge(c)).AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(pageWidth).Gap(theme.Space(5)).Children(body)
		})
	})
}

// prefBody draws the cards of page p and saves what was changed on them.
func (a *App) prefBody(c *ui.Context, m locales.Messages, tok theme.Tokens, p prefPage) {
	s := a.settings
	changed := false
	switch p {
	case prefGeneral:
		a.prefGeneral(c, m, tok, &s, &changed)
	case prefNotify:
		a.prefNotify(c, m, tok, &s, &changed)
	case prefAppearance:
		a.prefAppearance(c, m, tok, &s, &changed)
	case prefTerminal:
		a.prefTerminal(c, m, tok, &s, &changed)
	case prefHighlight:
		a.highlightSection(c, m, tok, &s, &changed)
	case prefTransfer:
		a.prefTerminalTransfers(c, m, tok, &s, &changed)
	case prefMonitoring:
		a.prefMonitoring(c, m, tok, &s, &changed)
	case prefFiles:
		a.prefFiles(c, m, tok, &s, &changed)
	case prefAI:
		a.prefModels(c, m, tok, &s, &changed)
	case prefChat:
		a.prefChat(c, m, tok, &s, &changed)
	case prefSkills:
		a.prefSkills(c, m, tok, &s, &changed)
	case prefAgents:
		a.prefAgents(c, m, tok, &s, &changed)
	case prefServers:
		a.prefServers(c, m, tok)
	case prefCredentials:
		a.credentialsSection(c, m, tok)
		if !a.p.Phone { // it has no keys but those saved in PaneSSH
			a.localKeysSection(c, m, tok, &s, &changed)
		}
	case prefProxies:
		a.proxiesSection(c, m, tok)
	case prefKnownHosts:
		a.knownHostsPage(c, m, tok)
	case prefBackup:
		a.backupSection(c, m, tok)
	case prefShortcuts:
		a.shortcutsPage(c, m, tok)
	case prefAbout:
		a.aboutPage(c, m, tok)
	}
	if changed {
		if err := a.ApplySettings(s); err != nil {
			c.AddToast(ui.Toast{Title: m.ErrGeneric(err.Error()), Type: "error"})
		}
	}
}

// prefAdd is what the round + of the top bar adds on page p, nil for
// nothing.
func (a *App) prefAdd(m locales.Messages, p prefPage) (label string, do func()) {
	switch p {
	case prefServers:
		return m.ShellAdd(), func() { a.editHost(nil) }
	case prefCredentials:
		return m.NewCredential(), func() { a.openCredForm(nil, nil) }
	case prefProxies:
		return m.NewProxy(), func() { a.openProxyForm(nil, nil) }
	case prefAI:
		return m.AiAddProvider(), func() { a.openProvider(nil) }
	case prefSkills:
		return m.AiSkillAdd(), func() { a.openSkillForm(-1) }
	}
	return "", nil
}

// settingsGroup is a card of settings: rows split by hairlines that start
// where the rows' names do.
type settingsGroup struct {
	c   *ui.Context
	tok theme.Tokens
	// a scrolls to the row the search found; none outside the pages
	a    *App
	rows int
}

// settingsSection is a card of settings under its title; with no title,
// the card alone.
func (a *App) settingsSection(c *ui.Context, tok theme.Tokens, title string, fn func(g *settingsGroup)) {
	a.settingsSectionNote(c, tok, title, "", fn)
}

// settingsSectionNote is settingsSection with note, a word on the whole
// card, under it.
func (a *App) settingsSectionNote(c *ui.Context, tok theme.Tokens, title, note string, fn func(g *settingsGroup)) {
	at := c // told by its place, unless it has a title
	if title != "" {
		at = c.Key("sec:" + title)
	}
	sec := ui.Column(at).Gap(theme.Space(2)).FillWidth()
	sec.Children(func() {
		if title != "" {
			head := ui.Row(c.Key("title")).Padding(0, theme.Space(4))
			a.revealRow(c, tok, title, sec, head)
			head.Children(func() {
				ui.Text(c, title).FontSize(theme.Footnote).FontWeight(600).TextColor(tok.TextMuted).SingleLine()
			})
		}
		kit.Group(c, tok, "card", func() { fn(&settingsGroup{c: c, tok: tok, a: a}) })
		if note != "" {
			kit.FootNote(c, tok, note)
		}
	})
}

// line parts the row about to be drawn from the one before it.
func (g *settingsGroup) line(inset float32) {
	if g.rows > 0 {
		c := g.c
		ui.Row(c).FillWidth().Height(1).Shrink(0).Padding(0, theme.Space(4), 0, inset).Children(func() {
			ui.Box(c).Grow(1).Height(1).Background(g.tok.Line)
		})
	}
	g.rows++
}

// divider is the hairline before what is not a row.
func (g *settingsGroup) divider() { g.line(theme.Space(4)) }

// mark is what leads the row labelled label: lead when given, else the
// tile the setting has (settingMarks), nil for none.
func (g *settingsGroup) mark(label string, lead []func()) func() {
	if len(lead) > 0 {
		return lead[0]
	}
	if mk, ok := settingMark(locales.In(g.c.Locale()), label); ok {
		return func() { kit.Tile(g.c, mk.icon, g.tok.TintAt(mk.tint), tileSize) }
	}
	return nil
}

// row adds one setting: its tile, its name over a muted note, and its
// control at the end.
func (g *settingsGroup) row(label, note string, control func(), lead ...func()) {
	c, tok := g.c, g.tok
	mark := g.mark(label, lead)
	inset := theme.Space(4)
	if mark != nil {
		inset = tileInset
	}
	g.line(inset)
	r := ui.Row(c).MinHeight(kit.RowHeight).Padding(theme.Space(2), theme.Space(4)).Gap(theme.Space(3)).AlignItems(ui.Center).FillWidth()
	if g.a != nil {
		g.a.revealRow(c, tok, label, r, r)
	}
	r.Children(func() {
		if mark != nil {
			mark()
		}
		kit.RowName(c, tok, label, note)
		if control != nil {
			ui.Row(c).Shrink(0).Gap(theme.Space(2)).AlignItems(ui.Center).Children(control)
		}
	})
}

// open adds a row that opens something: its name, value in muted text at
// the end, and an arrow. It reports the click.
func (g *settingsGroup) open(label, note, value string, lead ...func()) bool {
	c, tok := g.c, g.tok
	mark := g.mark(label, lead)
	inset := theme.Space(4)
	if mark != nil {
		inset = tileInset
	}
	g.line(inset)
	b := kit.PressRow(c, tok, "open:"+label, label)
	if g.a != nil {
		g.a.revealRow(c, tok, label, b, b)
	}
	b.Children(func() {
		if mark != nil {
			mark()
		}
		kit.RowName(c, tok, label, note)
		if value != "" {
			ui.Text(c, value).FontSize(theme.Body).TextColor(tok.TextMuted).SingleLine().Shrink(1).MaxWidth(320).MinWidth(0)
		}
		kit.Chevron(c, tok)
	})
	return b.Clicked()
}

// act adds a row that does something, named in the accent, or in red for
// what cannot be undone. It reports the click.
func (g *settingsGroup) act(ic *icons.Icon, label string, danger, disabled bool) bool {
	c, tok := g.c, g.tok
	g.line(tileInset)
	b := kit.PressRow(c, tok, "act:"+label, label).Disabled(disabled)
	col := tok.Accent
	if danger {
		col = tok.Danger
	}
	if disabled {
		b.Opacity(0.45).Cursor(ui.CursorDefault)
	}
	b.Children(func() {
		ui.Box(c).Size(tileSize, tileSize).Shrink(0).Center().Children(func() {
			icon := ui.Icon(c, ic.SVG).Size(20, 20).TextColor(col)
			if !danger {
				kit.Ink(c, icon)
			}
		})
		text := ui.Text(c, label).FontSize(theme.Body).TextColor(col).SingleLine()
		if !danger {
			kit.Ink(c, text)
		}
	})
	return b.Clicked() && !disabled
}

// empty says in the card that there is nothing in it yet.
func (g *settingsGroup) empty(text string) {
	c := g.c
	g.line(theme.Space(4))
	ui.Row(c).MinHeight(kit.RowHeight).Padding(theme.Space(2), theme.Space(4)).AlignItems(ui.Center).FillWidth().Children(func() {
		ui.Text(c, text).FontSize(theme.Body).TextColor(g.tok.TextMuted)
	})
}

// toggle adds a switch of *v, setting changed as it is flipped.
func (g *settingsGroup) toggle(key, label, note string, v, changed *bool) {
	g.row(label, note, func() {
		on := *v
		if kit.Switch(g.c.Key(key), &on).Label(label).Changed() {
			*v, *changed = on, true
		}
	})
}

// toggleNot is toggle for a setting kept as its opposite.
func (g *settingsGroup) toggleNot(key, label, note string, v, changed *bool) {
	g.row(label, note, func() {
		on := !*v
		if kit.Switch(g.c.Key(key), &on).Label(label).Changed() {
			*v, *changed = !on, true
		}
	})
}

// choice adds a setting that is one of codes, named by names: the one
// chosen shows at the end of the row, and opens the others.
func (g *settingsGroup) choice(key, label, note string, codes, names []string, v *string, changed *bool) {
	g.row(label, note, func() {
		cur := names[max(slices.Index(codes, *v), 0)]
		if kit.ValueSelect(g.c.Key(key), &cur, names).Label(label).Changed() {
			if i := slices.Index(names, cur); i >= 0 {
				*v, *changed = codes[i], true
			}
		}
	})
}

// pick adds a setting that is one of names, the one at cur, and calls set
// with another.
func (g *settingsGroup) pick(key, label, note string, names []string, cur int, set func(int)) {
	g.row(label, note, func() {
		name := names[min(max(cur, 0), len(names)-1)]
		if kit.ValueSelect(g.c.Key(key), &name, names).Label(label).Changed() {
			if i := slices.Index(names, name); i >= 0 {
				set(i)
			}
		}
	})
}
