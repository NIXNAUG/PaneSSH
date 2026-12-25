package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// A file opened on a phone fills the window: its name over its text or its
// picture, and under it, while the keyboard is up, the characters of code
// that a phone's keyboard hides. It is a tab of the desktop's editor window,
// without the window.

// phoneEditorConn is the editor showing, nil for none.
func (a *App) phoneEditorConn() *conn {
	cn := a.conns[a.phone.editor]
	if cn == nil || cn.ed == nil {
		a.phone.editor = 0
		return nil
	}
	if len(cn.ed.tabs) == 0 {
		a.phone.editor = 0
		a.closeSoon(cn.id)
		return nil
	}
	return cn
}

// phoneCloseEditor closes the file shown, asking first about its unsaved
// changes.
func (a *App) phoneCloseEditor() {
	cn := a.phoneEditorConn()
	if cn == nil {
		return
	}
	ew := cn.ed
	a.closeFileTab(cn, ew.tabs[min(max(ew.at, 0), len(ew.tabs)-1)])
}

// phoneEditor is the editor cn; leave is the icon of the button closing its
// file.
func (a *App) phoneEditor(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn, leave *icons.Icon) {
	ew := cn.ed
	a.ensureSFTP(cn)
	for _, t := range ew.toasts {
		c.AddToast(t(m))
	}
	ew.toasts = nil
	if ed := ew.tabs[min(max(ew.at, 0), len(ew.tabs)-1)]; ed.img != nil && !ed.img.started {
		a.loadImage(cn, ed)
	}
	a.editorBody(c, cn, tok, m, func(ed *editState) {
		if ed == nil {
			return
		}
		if !a.phone.short {
			a.phoneEditorBar(c, m, tok, cn, ed, leave)
		}
		if ed.st != nil {
			ed.st.NoFolding = true // its marks are for a mouse, as wide bars are
			ed.st.Scrollbar = ui.ScrollbarStyle{TrackWidth: 5, ThumbWidth: 3}
		}
		body := ui.Column(c.Key("phoneed:" + ed.path)).Grow(1).Shrink(1).MinHeight(0).FillWidth().Background(tok.Inset)
		body.Children(func() { a.editorPane(c, cn, ed, tok, m) })
		if _, _, bottom, _ := c.SafeArea(); ed.st != nil && (bottom >= phoneKeyboardLeast || body.FocusWithin()) {
			a.phoneEditorKeys(c, m, tok, ed)
		}
	})
}

func (a *App) phoneEditorBar(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn, ed *editState, leave *icons.Icon) {
	ui.Row(c.Key("phoneedbar")).Height(phoneBarHeight).Shrink(0).FillWidth().Background(tok.Canvas).KeepFocus().
		Padding(0, theme.Space(1.5), 0, theme.Space(1)).Gap(theme.Space(0.5)).AlignItems(ui.Center).Children(func() {
		if phoneButtonEl(c, tok, "phone:back", leave, m.Back(), false).Clicked() {
			a.phoneCloseEditor()
			c.Invalidate()
		}
		ui.Column(c.Key("title")).Grow(1).Shrink(1).MinWidth(0).Margin(0, theme.Space(1)).Children(func() {
			ui.Row(c).Gap(theme.Space(1.5)).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, shownName(ed.name)).FontSize(theme.Title3).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				if ed.modified() {
					kit.Dot(c, tok.Accent)
				}
			})
			ui.Text(c, shownName(sideDir(true, ed.path))).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(1).MinWidth(0)
		})
		switch {
		case ed.saving || ed.loading:
			ui.Box(c.Key("busy")).Size(phoneButton, phoneButton).Shrink(0).Center().Children(func() { ui.Spinner(c) })
		case ed.st != nil:
			save := phoneButtonEl(c, tok, "phone:save", icons.Save, m.EditorSave(), ed.modified())
			if save.Clicked() && ed.modified() {
				a.saveTab(cn, ed, false)
			}
		}
		a.phoneMenu(c, m, tok, "phone:editor", func() []kit.MenuEntry {
			var out []kit.MenuEntry
			if ed.st != nil {
				out = append(out, kit.MenuEntry{Icon: icons.Search, Label: m.Find(), Do: func() { ed.st.Run(editor.Find) }},
					kit.MenuEntry{Icon: icons.LineNumbers, Label: m.EditorGoToLine(), Do: func() { ed.st.Run(editor.GoToLine) }},
					kit.MenuEntry{Icon: icons.FileText, Label: m.PhoneWrapLines(), Checked: ed.st.SoftWrap, Do: func() { ed.st.SoftWrap = !ed.st.SoftWrap }},
					kit.MenuSep)
			}
			return append(out,
				kit.MenuEntry{Icon: icons.Refresh, Label: m.EditorReloadFromServer(), Disabled: ed.saving || ed.loading, Do: func() { a.reloadTab(cn, ed) }},
				kit.MenuEntry{Icon: icons.CopyPath, Label: m.CopyPath(), Do: func() { a.svc.WriteClipboard(ed.path) }})
		})
	})
}

// phoneEditorKeys are the keys of code under the text of ed.
func (a *App) phoneEditorKeys(c *ui.Context, m locales.Messages, tok theme.Tokens, ed *editState) {
	run := func(cmd editor.Command) func() { return func() { ed.st.Run(cmd) } }
	text := func(s string) phoneKeyDef {
		return phoneKeyDef{text: s, label: s, do: func() { ed.st.Insert(s) }}
	}
	rows := [][]phoneKeyDef{{
		{text: "TAB", label: "Tab", do: run(editor.Tab)},
		text("("), text(")"), text("["), text("]"), text("{"), text("}"), text(":"), text("="), text("_"),
	}, {
		{icon: icons.Reset, label: m.PhoneUndo(), do: run(editor.Undo)},
		text("\""), text("'"), text("#"), text("/"), text("*"),
		{icon: icons.Previous, label: m.PhoneKeyLeft(), do: run(editor.MoveLeft), repeat: true},
		{icon: icons.Expand, label: m.PhoneKeyUp(), do: run(editor.MoveUp), repeat: true},
		{icon: icons.Collapse, label: m.PhoneKeyDown(), do: run(editor.MoveDown), repeat: true},
		{icon: icons.Submenu, label: m.PhoneKeyRight(), do: run(editor.MoveRight), repeat: true},
	}}
	if a.phone.short {
		rows = [][]phoneKeyDef{append(rows[0], rows[1]...)}
	}
	a.phoneKeyRows(c, tok, rows)
}
