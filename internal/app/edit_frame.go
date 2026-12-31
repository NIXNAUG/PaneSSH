package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/remote/sftpsvc"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The frame of an editor window, in the look of the main one: the file shown
// and what is done to it in the top bar, and under it two cards, the folders
// (edit_tree.go) and the files open, in tabs over the text of the one shown.

// The sizes of the frame's parts.
const (
	editorTabsHeight = 54
	editorTabMost    = 280
	editorIcon       = 24 // of the buttons without a name
	foldersMin       = 200
	foldersMost      = 600
	// editorLabelsMin is how wide the window is before the buttons of its
	// top bar have room for their names.
	editorLabelsMin = 860
)

// foldersMods are the modifiers of 1, which shows and hides the folders.
var foldersMods = func() ui.Modifiers {
	if saveMods == ui.Super {
		return ui.Super
	}
	return ui.Alt
}()

// editorFrame is an editor window's content, with ed the file shown, nil for
// none.
func (a *App) editorFrame(c *ui.Context, cn *conn, ed *editState, tok theme.Tokens, m locales.Messages) {
	ew := cn.ed
	ui.Column(c.Key("editorwin")).Fill().TextColor(tok.Text).Children(func() {
		a.editorBar(c, cn, ed, tok, m)
		under := ui.Box(c.Key("edbody")).Grow(1).Shrink(1).FillWidth().MinHeight(0).Padding(paneGap / 2).Background(a.contentFill(tok.Canvas, canvasAlpha))
		under.Children(func() {
			files := func() { a.editorCard(c, "edpane", tok, func() { a.editorPane(c, cn, ed, tok, m) }) }
			if a.settings.EditorTreeHidden {
				files()
				return
			}
			ew.treeW = min(max(ew.treeW, foldersMin), foldersMost)
			kit.GutterSidebar(c.Key("edsplit"), &ew.treeW, func() {
				a.editorCard(c, "edtree", tok, func() { a.treeView(c, cn, tok, m) })
			}, files).Fill()
			a.saveTreeWidth(c, ew)
		})
	})
}

// editorCard is a card of an editor window, as a pane of the main one is.
func (a *App) editorCard(c *ui.Context, key string, tok theme.Tokens, body func()) {
	ui.Box(c.Key(key)).Fill().Padding(paneGap / 2).Children(func() {
		card := ui.Column(c.Key("card")).Grow(1).Shrink(1).MinWidth(0).MinHeight(0).Radius(theme.RadiusCard).Clip().Background(a.contentFill(tok.Inset, paneAlpha))
		a.paneBackground(c, card, tok, tok.Inset)
		theme.Shadow(tok.Card).On(card)
		card.Border(1, tok.Line).Children(body)
	})
}

// toggleFolders shows or hides the folders of the editor windows.
func (a *App) toggleFolders() {
	st := a.settings
	st.EditorTreeHidden = !st.EditorTreeHidden
	a.ApplySettings(st)
}

// editorBar is the top bar of an editor window: the button showing the
// folders, the file shown and where it is, then what is done to it and the
// window's buttons.
func (a *App) editorBar(c *ui.Context, cn *conn, ed *editState, tok theme.Tokens, m locales.Messages) {
	ew, bar := cn.ed, c.TitleBar()
	width, _ := c.Size()
	row := ui.Row(c.Key("edbar")).Height(max(bandHeight(c), shellBarHeight)).Shrink(0).FillWidth().Background(a.chromeFill(tok.Canvas)).AlignItems(ui.Center).
		DragWindow().KeepFocus().Padding(0, toolbarTrail(bar), 0, bar.Left+theme.Space(4)).Gap(theme.Space(2))
	row.Children(func() {
		if kit.RoundButton(c, tok, "folders", icons.Folder, m.EditorShowFolders(), !a.settings.EditorTreeHidden) {
			a.toggleFolders()
		}
		a.editorTitle(c, cn, ed, tok, m)
		ui.Spacer(c)
		button := func(key string, ic *icons.Icon, label, name string, on bool) ui.Element {
			if width < editorLabelsMin {
				label = ""
			}
			return kit.BigLabelButtonEl(c, tok, key, ic, label, name, on)
		}
		dir := ew.tree.root
		if ed != nil {
			dir = sideDir(!ew.local, ed.path)
		}
		if button("edterminal", icons.Terminal, m.Terminal(), m.OpenTerminalHere(), false).Clicked() {
			a.editorTerminal(cn, dir)
		}
		if ed != nil {
			if ed.st != nil {
				off := ed.saving || ed.loading || !ed.modified()
				save := button("save", icons.Save, m.EditorSave(), m.EditorSave(), !off)
				if off {
					save.Disabled(true).Cursor(ui.CursorDefault)
				} else if save.Clicked() {
					a.saveTab(cn, ed, false)
				}
				if button("edfind", icons.Search, m.Find(), m.Find(), false).Clicked() {
					ed.st.Run(editor.Find)
				}
			}
			a.MenuButton(c, "edmore", kit.IconButton{Icon: icons.More, Label: m.MoreActions(), Size: editorIcon}, func() []kit.MenuEntry { return a.editorEntries(cn, ed, m) })
		}
		windowButtons(c, m, tok, ew.ctl, ew.maximized)
	})
}

// editorTitle names the file shown over the server and the folder it is in,
// or how the server is connected while it is not.
func (a *App) editorTitle(c *ui.Context, cn *conn, ed *editState, tok theme.Tokens, m locales.Messages) {
	ew := cn.ed
	place := m.Local()
	if !ew.local {
		place = a.shellHostLabel(cn.host)
	}
	title, sub, dir := place, "", ""
	if ed != nil {
		title, sub, dir = shownName(ed.name), place, shownName(sideDir(!ew.local, ed.path))
	}
	st := session.Status{State: session.Connected}
	if !ew.local {
		if st = cn.s.Status(); st.State != session.Connected {
			sub, dir = a.pv(a.statusText(m, cn.host, st, c.Now())), ""
		}
	}
	ui.Row(c.Key("edtitle")).Shrink(1).MinWidth(0).Clip().Margin(0, 0, 0, theme.Space(2)).Gap(theme.Space(3)).AlignItems(ui.Center).Children(func() {
		hostBadge(c, tok, a.liveHost(cn.host), 36, st.State, !ew.local)
		ui.Column(c).Shrink(1).MinWidth(0).Gap(theme.Space(0.75)).Children(func() {
			ui.Text(c, title).FontSize(theme.Body).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
			if sub == "" {
				return
			}
			small := func(s string) ui.Element {
				return ui.Text(c, s).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().MinWidth(0)
			}
			ui.Row(c.Key("where")).MinWidth(0).Gap(theme.Space(1.25)).AlignItems(ui.Center).Children(func() {
				small(sub).FontWeight(500).Shrink(1)
				if dir != "" {
					ui.Box(c).Size(1, 10).Shrink(0).Margin(0, theme.Space(0.75)).Background(tok.TextMuted.Alpha(0.45))
					ui.Icon(c, icons.Folder.SVG).Size(13, 13).Shrink(0).TextColor(tok.TextMuted)
					small(dir).Shrink(3) // the server's name gives way last
				}
			})
		})
	})
}

// editorEntries are the menu at the end of the top bar: reading the file
// again, going to a line, and how the text is colored and its lines end.
func (a *App) editorEntries(cn *conn, ed *editState, m locales.Messages) []kit.MenuEntry {
	reload := m.EditorReloadFromServer()
	if cn.ed.local {
		reload = m.EditorReloadFromDisk()
	}
	out := []kit.MenuEntry{
		{Icon: icons.Refresh, Label: reload, Disabled: ed.saving || ed.loading, Do: func() { a.reloadTab(cn, ed) }},
		{Icon: icons.CopyPath, Label: m.CopyPath(), Do: func() { a.svc.WriteClipboard(ed.path) }},
	}
	if ed.st == nil {
		return out
	}
	// The text takes the keyboard again after a choice.
	syntax := func(name string) func() {
		return func() {
			ed.lang, ed.focused = name, false
			ed.st.Buffer.SetLanguage(editor.LanguageNamed(name))
		}
	}
	langs := []kit.MenuEntry{{Label: m.PlainText(), Checked: ed.lang == "", Do: syntax("")}}
	for _, l := range editor.Languages() {
		langs = append(langs, kit.MenuEntry{Label: l.Name, Checked: ed.lang == l.Name, Do: syntax(l.Name)})
	}
	var endings []kit.MenuEntry
	for _, e := range lineEndings {
		endings = append(endings, kit.MenuEntry{Label: e.name, Checked: ed.st.Buffer.LineEnding() == e.text, Do: func() {
			ed.st.Buffer.SetLineEnding(e.text)
			ed.focused = false
		}})
	}
	return append(out, kit.MenuSep,
		kit.MenuEntry{Icon: icons.LineNumbers, Label: m.EditorGoToLine(), Do: func() { ed.st.Run(editor.GoToLine) }},
		kit.MenuEntry{Icon: icons.Highlight, Label: m.EditorSyntax(), Sub: langs},
		kit.MenuEntry{Icon: icons.FileText, Label: m.EditorLineEnding(), Sub: endings})
}

// lineEndings are how the lines of a text end, by their names.
var lineEndings = [...]struct{ name, text string }{{"LF", "\n"}, {"CRLF", "\r\n"}}

// editorTerminal opens a terminal in the folder dir of an editor window's
// server, or of this computer, in the main window.
func (a *App) editorTerminal(cn *conn, dir string) {
	var err error
	if cn.ed.local {
		_, err = a.OpenLocalTerminalAt(dir)
	} else {
		_, err = a.openIn(cn.host.ID, layout.Terminal, openAt{}, dir)
	}
	if err != nil {
		text := err.Error()
		a.editorToast(cn, func(m locales.Messages) ui.Toast {
			return ui.Toast{Title: m.ErrGeneric(securityText(m, text)), Type: "error"}
		})
		return
	}
	a.focusMain()
}

// editorPane is the files open, in tabs, over the one shown, ed: its text or
// its picture, under what went wrong with it.
func (a *App) editorPane(c *ui.Context, cn *conn, ed *editState, tok theme.Tokens, m locales.Messages) {
	if ed == nil {
		ui.Column(c.Key("noedit")).Grow(1).FillWidth().Center().Gap(theme.Space(3)).Padding(theme.Space(4)).Children(func() {
			ui.Icon(c, icons.FileCode.SVG).Size(40, 40).TextColor(tok.TextMuted.Alpha(0.5))
			ui.Text(c, m.EditorNoFile()).FontSize(theme.Body).TextColor(tok.TextMuted)
		})
		return
	}
	if !a.p.Phone || len(cn.ed.tabs) > 1 {
		a.editorTabs(c, cn, tok, m)
	}
	if ed.img != nil {
		a.imageView(c, ed, tok, m)
		return
	}
	if ed.err != "" {
		ui.Row(c.Key("ederr")).FillWidth().Shrink(0).Padding(theme.Space(2), theme.Space(3.5)).Gap(theme.Space(2)).AlignItems(ui.Center).Background(tok.Danger.Alpha(0.12)).Children(func() {
			ui.Icon(c, icons.Warning.SVG).Size(16, 16).Shrink(0).TextColor(tok.Danger)
			ui.Text(c, m.ErrGeneric(securityText(m, ed.err))).FontSize(theme.Footnote).TextColor(tok.Danger).Shrink(1).MinWidth(0)
		})
	}
	if clear := a.hasBackground(); ed.st.Theme == nil || ed.dark != tok.Dark || ed.clear != clear || ed.skin != a.skin().id {
		ed.st.Theme, ed.dark, ed.clear, ed.skin = codeTheme(c, tok, clear), tok.Dark, clear, a.skin().id
	}
	a.readyComplete(cn, ed, tok)
	v := kit.Literal(editor.View(c.Key("ed:"+ed.path), ed.st)).Grow(1).FillWidth().MinHeight(0)
	if !ed.focused && !a.p.Phone { // a phone's keyboard waits for a tap
		v.Focus()
		ed.focused = true
	}
}

// codeTheme are the colors of the text on its card, clear over the picture
// behind it.
func codeTheme(c *ui.Context, tok theme.Tokens, clear bool) *editor.Theme {
	th := editor.DefaultTheme(c.Theme())
	th.Background = tok.Inset
	if clear {
		// Nonzero RGB with zero alpha avoids the editor's zero-value
		// default substitution while leaving only its default fill clear.
		th.Background.A = 0
	}
	return th
}

// imageView is the picture of an image's tab, over the buttons that zoom it.
func (a *App) imageView(c *ui.Context, ed *editState, tok theme.Tokens, m locales.Messages) {
	im := ed.img
	ui.Box(c.Key("edimg:" + ed.path)).Grow(1).FillWidth().MinHeight(0).Center().Clip().Padding(theme.Space(4)).Children(func() {
		switch {
		case ed.loading:
			ui.Spinner(c)
		case im.big || ed.err != "":
			msg := m.ImageTooLarge(humanSize(ed.ver.Size))
			if !im.big {
				msg = m.ImageFailed(securityText(m, ed.err))
			}
			ui.Column(c).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.Warning.SVG).Size(22, 22).TextColor(tok.Warning)
				ui.Text(c, msg).FontSize(theme.Footnote).TextColor(tok.TextMuted)
			})
		case im.bmp != nil:
			im.pic.view(c, im.bmp, shownName(ed.name))
		}
	})
	if im.bmp != nil {
		ui.Row(c.Key("edimgfoot")).FillWidth().Shrink(0).Padding(0, theme.Space(3), theme.Space(2)).Justify(ui.End).Children(func() {
			im.pic.buttons(c, tok, m)
		})
	}
}

// editorTabs are the files open in an editor window, each in a tab.
func (a *App) editorTabs(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages) {
	ew := cn.ed
	ui.ScrollHorizontal(c.Key("edtabs")).Height(editorTabsHeight).Shrink(0).FillWidth().MinWidth(0).Scrollbars(false).KeepFocus().Children(func() {
		ui.Row(c.Key("edtabrow")).FillHeight().Padding(0, theme.Space(2)).Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
			for i, ed := range slices.Clone(ew.tabs) {
				a.editorTabChip(c, cn, ed, i, tok, m)
			}
		})
	})
	ui.Box(c).Height(1).Shrink(0).FillWidth().Background(tok.Line)
	ew.reveal = false
}

// editorTabChip is the tab of a file open in an editor window: its icon and
// name, whether it is edited or busy, and its close button, shown while it is
// the tab shown or under the pointer.
func (a *App) editorTabChip(c *ui.Context, cn *conn, ed *editState, i int, tok theme.Tokens, m locales.Messages) {
	ew := cn.ed
	on := i == ew.at
	chip := ui.Row(c.Key("edtab:"+ed.path)).Height(40).MaxWidth(editorTabMost).Shrink(0).Gap(theme.Space(2)).Padding(0, theme.Space(1), 0, theme.Space(3)).
		AlignItems(ui.Center).Radius(theme.Capsule).Cursor(ui.CursorPointer).Tooltip(shownName(a.editorWhere(cn, ed.path)))
	hovered := chip.Hovered()
	switch {
	case on:
		chip.Background(tok.Accent.Alpha(0.16))
	case hovered:
		chip.Background(tok.Hover)
	}
	closed := false
	chip.Children(func() {
		fileImage(c, entryIcon(sftpsvc.Entry{Name: ed.name}), 18)
		txt := ui.Text(c, shownName(ed.name)).FontSize(theme.Body).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
		if on {
			txt.TextColor(tok.Accent)
		} else {
			txt.TextColor(tok.TextMuted)
		}
		switch {
		case ed.saving || ed.loading:
			ui.Spinner(c).Size(12, 12)
		case ed.conflictOpen:
			label := m.EditorConflictTitle()
			if ew.local {
				label = m.EditorDiskConflictTitle()
			}
			ui.Icon(c, icons.Warning.SVG).Size(14, 14).Shrink(0).TextColor(tok.Warning).Label(label)
		case ed.err != "":
			ui.Icon(c, icons.Warning.SVG).Size(14, 14).Shrink(0).TextColor(tok.Warning).Label(m.ErrGeneric(securityText(m, ed.err)))
		case ed.modified():
			kit.Dot(c, tok.Accent).Label(m.EditorModified())
		}
		x := (kit.IconButton{Icon: icons.Close, Label: m.EditorCloseTab(shownName(ed.name)), Size: kit.Small}).Show(c, "x")
		if !on && !hovered {
			x.Invisible()
		}
		closed = x.Clicked()
	})
	chip.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputPointerDown || ev.Button != 2 {
			return false
		}
		a.post(func() { a.closeFileTab(cn, ed) })
		return true
	})
	if on && ew.reveal {
		chip.ScrollIntoView()
	}
	switch {
	case closed:
		a.closeFileTab(cn, ed)
	case chip.Clicked() && !on:
		a.showTab(cn, ed)
	}
}

// editorWhere is where the file p of an editor window is: on its host,
// or this computer's path.
func (a *App) editorWhere(cn *conn, p string) string {
	if cn.ed.local {
		return p
	}
	return a.pv(cn.host.Target()) + ":" + p
}
