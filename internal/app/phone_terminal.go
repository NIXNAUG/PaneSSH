package app

import (
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// A terminal on a phone fills the page over two rows of the keys a phone's
// keyboard lacks. A tap brings the keyboard up; a finger that moves scrolls,
// in tmux too; held, it chooses the word under it, and the choice then
// follows the finger until it is copied.

// phoneTerm is what the phone keeps of the terminal showing.
type phoneTerm struct {
	// ctrl and alt hold for the next key.
	ctrl, alt bool
	// selecting has a finger extend the choice rather than scroll.
	selecting bool
	// pressX and pressY are where the finger last went down.
	pressX, pressY float32
	// focus brings the keyboard up (2, then 1 in the frame after: Android
	// shows it again only to what takes the focus anew), and blur puts it
	// away.
	focus int
	blur  bool
	// typed is what an input method still composes of a letter that went as
	// a key with ctrl or alt: it is not typed again.
	typed string
	// held is the key held down, repeating from at; repeated is set once it
	// did.
	held     string
	at       time.Time
	repeated bool
}

// How long a key is held before it repeats, and how fast then.
const (
	phoneKeyWait   = 400 * time.Millisecond
	phoneKeyRepeat = 60 * time.Millisecond
	phoneKeyHeight = 40
	phoneOneRow    = 700 // the width from which the keys fit in one row
)

// phoneMain is what the top bar is about: the pane that has the focus, or
// on a tablet the terminal, whatever is beside it.
func (a *App) phoneMain() *conn {
	if a.phone.split {
		if term := a.tabPane(a.ws.ActiveTab(), layout.Terminal); term != nil {
			return term
		}
	}
	return a.focused()
}

// phoneContent is the terminal, the files or the assistant opened, and on a
// tablet what is beside the terminal.
func (a *App) phoneContent(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	t, cn := a.ws.ActiveTab(), a.phoneMain()
	if t == nil || cn == nil {
		return
	}
	a.settleFocus(t)
	side := a.phoneSide(t, cn)
	if side == nil {
		a.phonePane(c, m, tok, t, cn)
		return
	}
	ui.Row(c.Key("phonesplit")).Fill().MinHeight(0).Children(func() {
		// In the room a keyboard leaves on a phone on its side, what is typed
		// in shows alone. It stays where it is in the tree, or it would lose
		// the keyboard.
		inSide := a.focused() == side
		if !a.phone.short || !inSide {
			ui.Column(c.Key("main")).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() { a.phonePane(c, m, tok, t, cn) })
		}
		if a.phone.short {
			if inSide {
				ui.Column(c.Key("side")).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() { a.phonePane(c, m, tok, t, side) })
			}
			return
		}
		ui.Box(c.Key("line")).Width(1).Shrink(0).FillHeight().Background(tok.Line)
		width, _ := c.Size()
		ui.Column(c.Key("side")).Width(min(max(width*0.38, 320), 480)).Shrink(0).FillHeight().Children(func() {
			ui.Row(c.Key("sidebar")).Height(phoneBarHeight).Shrink(0).FillWidth().Padding(0, theme.Space(1), 0, theme.Space(2)).AlignItems(ui.Center).Children(func() {
				if side.kind == layout.AI {
					a.phoneChatBar(c, m, tok, side)
				} else {
					ui.Text(c, m.Sftp()).FontSize(theme.Title3).FontWeight(600).SingleLine().Padding(0, theme.Space(2)).Grow(1).Shrink(1).MinWidth(0)
					a.phoneFilesActions(c, m, tok, side)
				}
				if phoneButtonEl(c, tok, "phone:closeside", icons.Close, m.Close(), false).Clicked() {
					a.closeSoon(side.id)
				}
			})
			a.phonePane(c, m, tok, t, side)
		})
	})
}

// phoneSide is the assistant or the files beside main in tab t on a tablet,
// nil for none.
func (a *App) phoneSide(t *layout.Tab, main *conn) *conn {
	if !a.phone.split || main.kind != layout.Terminal {
		return nil
	}
	for _, k := range []layout.Kind{a.phone.side, layout.AI, layout.Files} {
		if k == layout.AI || k == layout.Files {
			if cn := a.tabPane(t, k); cn != nil {
				return cn
			}
		}
	}
	return nil
}

func (a *App) phonePane(c *ui.Context, m locales.Messages, tok theme.Tokens, t *layout.Tab, cn *conn) {
	_, n := a.ws.Locate(cn.id)
	if n == nil {
		return
	}
	switch cn.kind {
	case layout.Terminal:
		a.phoneTerminal(c, m, tok, t, n, cn)
	case layout.Files:
		a.phoneFiles(c, m, tok, cn)
	case layout.AI:
		a.phoneChat(c, m, tok, t, n, cn)
	}
}

// phoneBeside shows the files or the assistant of terminal cn, in its tab:
// in its place on a phone, and on a tablet at its right, from where it closes
// again.
func (a *App) phoneBeside(cn *conn, k layout.Kind) {
	t, n := a.ws.Locate(cn.id)
	if t == nil {
		return
	}
	if side := a.phoneSide(t, cn); side != nil && side.kind == k {
		a.closeSoon(side.id)
		return
	}
	a.phone.side = k
	t.Focus = n.ID
	switch side := a.tabPane(t, k); {
	case side != nil:
		a.showPane(side)
	case k == layout.AI:
		a.OpenAIBeside()
	default:
		a.OpenFilesBeside()
	}
}

// phoneToTerminal goes from cn, the files or the assistant of a terminal, to
// the terminal; it reports false for one of none.
func (a *App) phoneToTerminal(cn *conn) bool {
	t, _ := a.ws.Locate(cn.id)
	term := a.tabPane(t, layout.Terminal)
	if term == nil {
		return false
	}
	a.showPane(term)
	return true
}

// phoneContentBar is the top bar over what is open.
func (a *App) phoneContentBar(c *ui.Context, m locales.Messages, tok theme.Tokens, name func(title, sub string)) {
	cn := a.phoneMain()
	if cn == nil {
		return
	}
	h := a.liveHost(cn.host)
	switch cn.kind {
	case layout.Files:
		name(m.Sftp(), a.shellHostLabel(h))
		a.phoneFilesActions(c, m, tok, cn)
		return
	case layout.AI:
		a.phoneChatBar(c, m, tok, cn)
		return
	}
	title, sub, _ := a.paneTitle(cn, h)
	name(title, sub)
	side := a.phoneSide(a.ws.ActiveTab(), cn)
	beside := func(key string, ic *icons.Icon, label string, k layout.Kind) {
		if remoteOnly(cn) && phoneButtonEl(c, tok, key, ic, label, side != nil && side.kind == k).Clicked() {
			a.phoneBeside(cn, k)
			c.Invalidate()
		}
	}
	if a.phone.split {
		beside("phone:files", icons.Folder, m.OpenFilesHere(), layout.Files)
	}
	beside("phone:ai", icons.Sparkle, m.AiAssistant(), layout.AI)
	focused := cn.id == a.phoneKeyboardOn
	label := m.PhoneShowKeyboard()
	if focused {
		label = m.PhoneHideKeyboard()
	}
	if phoneButtonEl(c, tok, "phone:keyboard", icons.Shortcuts, label, focused).Clicked() {
		if focused {
			a.phone.term.blur = true
		} else {
			a.phone.term.focus = 2
		}
		c.Invalidate()
	}
	svc := c.Services()
	a.phoneMenu(c, m, tok, "phone:terminal", func() []kit.MenuEntry { return a.phoneTermEntries(m, cn, svc) })
}

// phoneTermEntries is the menu of terminal cn.
func (a *App) phoneTermEntries(m locales.Messages, cn *conn, svc ui.Services) []kit.MenuEntry {
	out := []kit.MenuEntry{
		{Icon: icons.Paste, Label: m.Paste(), Do: func() { cn.tv.PasteClipboard(svc) }},
		{Icon: icons.CursorShape, Label: m.PhoneSelectText(), Do: func() { a.phone.term.selecting = true }},
		{Icon: icons.Search, Label: m.Find(), Do: func() {
			a.showPane(cn)
			a.finding = true
		}},
		kit.MenuSep,
		{Icon: icons.ZoomIn, Label: m.PhoneTextLarger(), Do: func() { a.stepTermFont(1) }},
		{Icon: icons.ZoomOut, Label: m.PhoneTextSmaller(), Do: func() { a.stepTermFont(-1) }},
		{Icon: icons.Clear, Label: m.ClearScreen(), Do: func() { cn.tv.ClearScreen() }},
		kit.MenuSep,
		{Icon: icons.Folder, Label: m.Sftp(), Disabled: !remoteOnly(cn), Do: func() { a.phoneBeside(cn, layout.Files) }},
	}
	if a.canReconnect(cn) {
		out = append(out, kit.MenuEntry{Icon: icons.Reconnect, Label: m.Reconnect(), Do: func() { a.reconnectPane(cn) }})
	}
	return append(out, kit.MenuSep, kit.MenuEntry{Icon: icons.Close, Label: m.PhoneCloseTerminal(), Danger: true, Do: func() { a.closeSoon(cn.id) }})
}

// phoneTerminal is terminal cn, pane n of tab t, over its keys.
func (a *App) phoneTerminal(c *ui.Context, m locales.Messages, tok theme.Tokens, t *layout.Tab, n *layout.Node, cn *conn) {
	a.findBar(c)
	pal := a.termPalette(tok)
	pane := ui.Column(c.Key("phoneterm:" + strconv.Itoa(cn.id))).Grow(1).Shrink(1).MinHeight(0).FillWidth().Background(pal.Background)
	a.paneBounds[cn.id] = pane.Bounds()
	pane.Children(func() {
		a.termElement(c, t, n, cn, &pal, m)
		a.xferBanner(c, cn, tok, m)
		if st := cn.s.Status(); st.State != session.Connected {
			a.banner(c, cn, st, tok, m)
		}
	})
	if a.phone.term.selecting {
		a.phoneSelectBar(c, m, tok, cn)
		return
	}
	a.phoneKeys(c, m, tok, cn)
}

// phoneTerm has term, the element of terminal cn, take a finger's taps and
// holds, and the keyboard.
func (a *App) phoneTerm(c *ui.Context, cn *conn, term ui.Element, m locales.Messages) {
	p := &a.phone.term
	kit.Literal(term.KeepFocus())
	if a.focusReq == cn.id {
		a.focusReq = 0 // the keyboard would hide half of what is there to read
	}
	sink := ui.Box(c.Key("nokeyboard")).Absolute().Size(1, 1).Focusable().FocusRing(false).PassThrough()
	_, _, bottom, _ := c.SafeArea()
	switch {
	case p.blur:
		p.blur, p.focus = false, 0
		sink.Focus()
	case p.focus == 2:
		p.focus = 1
		if term.Focused() {
			sink.Focus()
		}
		c.Invalidate()
	case p.focus == 1:
		p.focus = 0
		cn.tv.Blink.At = time.Time{}
		term.Focus()
	}
	a.phoneKeyboardOn = 0
	if term.Focused() {
		a.phoneKeyboardOn = cn.id
	}
	if term.LongPressed() {
		a.phoneSelectWord(c, cn, p.pressX, p.pressY)
	}
	if p.selecting {
		term.PointerPosition() // a finger that moves drags the choice
		return
	}
	if term.Clicked() {
		if cn.s.Term.Modes().MouseTracking {
			// The program in it takes the tap as a click.
			svc := c.Services()
			for _, kind := range []ui.InputKind{ui.InputPointerDown, ui.InputPointerUp} {
				cn.tv.Input(ui.InputEvent{Kind: kind, X: p.pressX, Y: p.pressY, Clicks: 1, Time: c.Now()}, svc)
			}
		}
		if !term.Focused() || bottom < phoneKeyboardLeast {
			p.focus = 2
			c.Invalidate()
		}
	}
}

// phoneKeyboardLeast is more than the system's bar at the bottom of the
// screen takes, and less than any keyboard.
const phoneKeyboardLeast = 100

// phoneTermInput handles ev before terminal cn does: done says that it is
// dealt with, and taken what the handler answers.
func (a *App) phoneTermInput(cn *conn, ev ui.InputEvent, svc ui.Services) (taken, done bool) {
	p := &a.phone.term
	switch ev.Kind {
	case ui.InputKeyDown, ui.InputKeyUp:
		if (ev.Key == ui.KeyEscape || ev.Key == ui.KeyBack) && ev.PhysicalKey == 0 {
			// Android's back, which no key of a keyboard sent: it is the
			// window's.
			return false, true
		}
		if ev.Kind == ui.InputKeyDown && (p.ctrl || p.alt) {
			a.phoneKey(cn, ev.Key, svc)
			return true, true
		}
	case ui.InputText:
		if p.typed != "" {
			typed := p.typed
			p.typed = ""
			if ev.Text == typed {
				return true, true
			}
		}
		if p.ctrl || p.alt {
			a.phoneType(cn, ev.Text, svc)
			return true, true
		}
	case ui.InputCompose:
		if p.typed != "" {
			if ev.Text == "" {
				p.typed = ""
			}
			return true, true
		}
		if ev.Text != "" && (p.ctrl || p.alt) {
			p.typed, p.focus = ev.Text, 2 // the keyboard starts anew
			a.phoneType(cn, ev.Text, svc)
			return true, true
		}
	case ui.InputPointerDown:
		p.pressX, p.pressY = ev.X, ev.Y
		if ev.Button != 0 {
			return false, false
		}
		if p.selecting {
			ev.Mods, ev.Clicks = ui.Shift, 1 // from where it was chosen to here
			cn.tv.Input(ev, svc)
		}
		return true, true
	case ui.InputPointerMove, ui.InputPointerUp:
		if p.selecting {
			ev.Mods = ui.Shift
			cn.tv.Input(ev, svc)
		}
		return true, true
	}
	return false, false
}

// phoneSelectWord chooses the word at x, y of terminal cn, for a finger to
// extend.
func (a *App) phoneSelectWord(c *ui.Context, cn *conn, x, y float32) {
	a.phone.term.selecting = true
	svc := c.Services()
	for _, kind := range []ui.InputKind{ui.InputPointerDown, ui.InputPointerUp} {
		cn.tv.Input(ui.InputEvent{Kind: kind, X: x, Y: y, Clicks: 2, Mods: ui.Shift, Time: c.Now()}, svc)
	}
	c.Invalidate()
}

// phoneSelectEnd leaves the choice of text in terminal cn.
func (a *App) phoneSelectEnd(cn *conn) {
	a.phone.term.selecting = false
	cn.tv.Selected, cn.tv.Selecting = false, false
}

// phoneSelectBar is what is done with the text chosen in terminal cn.
func (a *App) phoneSelectBar(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	text := cn.tv.SelectedText()
	ui.Row(c.Key("phoneselect")).Height(2*phoneKeyHeight+theme.Space(3)).Shrink(0).FillWidth().Background(tok.Canvas).KeepFocus().
		Padding(0, theme.Space(3)).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
		if text == "" {
			ui.Text(c, m.PhoneSelectHint()).FontSize(theme.Footnote).TextColor(tok.TextMuted).Grow(1).Shrink(1).MinWidth(0)
		} else {
			if kit.BigLabelButtonEl(c, tok, "copy", icons.Copy, m.Copy(), m.Copy(), true).Clicked() {
				c.WriteClipboard(text)
				c.AddToast(ui.Toast{Title: m.Copied(), Type: "success"})
				a.phoneSelectEnd(cn)
			}
			if remoteOnly(cn) && kit.BigLabelButtonEl(c, tok, "ask", icons.Sparkle, m.AskAI(), m.AskAI(), false).Clicked() {
				a.phoneSelectEnd(cn)
				a.AskAI(cn, text)
			}
			ui.Spacer(c)
		}
		if kit.BigLabelButtonEl(c, tok, "done", icons.Close, "", m.Done(), false).Clicked() {
			a.phoneSelectEnd(cn)
		}
	})
}

// phoneKeyDef is a key of the rows: what it says, and what it does, which
// repeats while it is held if repeat is set; on lights it.
type phoneKeyDef struct {
	text, label string
	icon        *icons.Icon
	do          func()
	repeat, on  bool
}

// phoneKeys are the rows of keys under terminal cn.
func (a *App) phoneKeys(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	p, svc := &a.phone.term, c.Services()
	key := func(k ui.Key) func() { return func() { a.phoneKey(cn, k, svc) } }
	text := func(s string) phoneKeyDef {
		return phoneKeyDef{text: s, label: s, do: func() { a.phoneType(cn, s, svc) }}
	}
	rows := [2][]phoneKeyDef{{
		{text: "ESC", label: "Escape", do: key(ui.KeyEscape)},
		text("/"), text("-"), text("|"),
		{text: "HOME", label: "Home", do: key(ui.KeyHome)},
		{icon: icons.Expand, label: m.PhoneKeyUp(), do: key(ui.KeyUp), repeat: true},
		{text: "END", label: "End", do: key(ui.KeyEnd)},
		{text: "PGUP", label: "Page Up", do: key(ui.KeyPageUp), repeat: true},
	}, {
		{text: "TAB", label: "Tab", do: key(ui.KeyTab)},
		{text: "CTRL", label: "Control", on: p.ctrl, do: func() { p.ctrl = !p.ctrl }},
		{text: "ALT", label: "Alt", on: p.alt, do: func() { p.alt = !p.alt }},
		{text: "^C", label: "Control C", do: func() {
			p.ctrl, p.alt = true, false
			a.phoneType(cn, "c", svc)
		}},
		{icon: icons.Previous, label: m.PhoneKeyLeft(), do: key(ui.KeyLeft), repeat: true},
		{icon: icons.Collapse, label: m.PhoneKeyDown(), do: key(ui.KeyDown), repeat: true},
		{icon: icons.Submenu, label: m.PhoneKeyRight(), do: key(ui.KeyRight), repeat: true},
		{text: "PGDN", label: "Page Down", do: key(ui.KeyPageDown), repeat: true},
	}}
	if a.phone.short || a.paneBounds[cn.id].W >= phoneOneRow {
		a.phoneKeyRows(c, tok, [][]phoneKeyDef{append(rows[0], rows[1]...)})
		return
	}
	a.phoneKeyRows(c, tok, rows[:])
}

// phoneKeyRows draws rows of keys.
func (a *App) phoneKeyRows(c *ui.Context, tok theme.Tokens, rows [][]phoneKeyDef) {
	ui.Column(c.Key("phonekeys")).Shrink(0).FillWidth().Background(tok.Canvas).Padding(theme.Space(1)).Gap(theme.Space(1)).KeepFocus().Children(func() {
		for i, row := range rows {
			ui.Row(c.Key(i)).Height(phoneKeyHeight).FillWidth().Gap(theme.Space(1)).AlignItems(ui.Stretch).Children(func() {
				for _, k := range row {
					a.phoneKeyButton(c, tok, k)
				}
			})
		}
	})
}

func (a *App) phoneKeyButton(c *ui.Context, tok theme.Tokens, k phoneKeyDef) {
	b := ui.ButtonBase(c.Key("key:" + k.label)).Label(k.label).Grow(1).Shrink(1).Basis(0).MinWidth(0).Radius(theme.RadiusSmall).Center().Background(tok.Inset)
	fg := tok.Text
	switch {
	case k.on:
		b.Background(tok.Accent)
		fg = tok.AccentText
	case b.Pressed():
		b.Background(tok.SurfacePressed)
	}
	b.Children(func() {
		if k.icon != nil {
			ui.Icon(c, k.icon.SVG).Size(20, 20).TextColor(fg)
			return
		}
		size := theme.Caption
		switch n := utf8.RuneCountInString(k.text); {
		case n < 3:
			size = theme.Body
		case n > 3: // eight keys share the width of a phone
			size = theme.KeyName
		}
		ui.Text(c, k.text).FontSize(size).FontWeight(600).TextColor(fg).SingleLine()
	})
	p := &a.phone.term
	if k.repeat && b.Pressed() {
		now := c.Now()
		switch {
		case p.held != k.label:
			p.held, p.at, p.repeated = k.label, now.Add(phoneKeyWait), false
		case !now.Before(p.at):
			p.at, p.repeated = now.Add(phoneKeyRepeat), true
			k.do()
		}
		c.After(p.at.Sub(now))
	}
	if b.Clicked() {
		if !(p.held == k.label && p.repeated) {
			k.do()
		}
		p.held = ""
		c.Invalidate()
	}
}

// phoneKey presses key k in terminal cn, with ctrl and alt when they hold.
func (a *App) phoneKey(cn *conn, k ui.Key, svc ui.Services) {
	p := &a.phone.term
	var mods ui.Modifiers
	if p.ctrl {
		mods |= ui.Ctrl
	}
	if p.alt {
		mods |= ui.Alt
	}
	p.ctrl, p.alt = false, false
	now := time.Now()
	a.termInput(cn, ui.InputEvent{Kind: ui.InputKeyDown, Key: k, PhysicalKey: k, Mods: mods, Time: now}, svc)
	a.termInput(cn, ui.InputEvent{Kind: ui.InputKeyUp, Key: k, PhysicalKey: k, Mods: mods, Time: now}, svc)
}

// phoneType types text in terminal cn: its first letter as a key with ctrl
// or alt when they hold.
func (a *App) phoneType(cn *conn, text string, svc ui.Services) {
	p := &a.phone.term
	r, size := utf8.DecodeRuneInString(text)
	if l := unicode.ToLower(r); p.ctrl && l >= 'a' && l <= 'z' {
		a.phoneKey(cn, ui.KeyA+ui.Key(l-'a'), svc)
		text, size = text[size:], 0
	}
	if ctrl, alt := p.ctrl, p.alt; size > 0 && (ctrl || alt) {
		p.ctrl, p.alt = false, false
		var keys []byte
		if alt {
			keys = append(keys, 0x1b)
		}
		if b, ok := controlOf(r); ctrl && ok {
			keys = append(keys, b)
		} else {
			keys = utf8.AppendRune(keys, r)
		}
		if !a.xferKey(cn, ui.InputEvent{Kind: ui.InputText, Text: string(keys)}) {
			cn.tv.Send(keys)
		}
		text = text[size:]
	}
	if text != "" {
		a.termInput(cn, ui.InputEvent{Kind: ui.InputText, Text: text, Time: time.Now()}, svc)
	}
}

// controlOf is the character ctrl makes of r, as terminals have it.
func controlOf(r rune) (byte, bool) {
	r = unicode.ToUpper(r)
	switch {
	case r >= '@' && r <= '_':
		return byte(r - '@'), true
	case r == ' ':
		return 0, true
	case r == '/':
		return 0x1f, true
	case r == '?':
		return 0x7f, true
	}
	return 0, false
}
