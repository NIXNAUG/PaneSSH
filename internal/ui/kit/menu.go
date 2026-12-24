package kit

import (
	"runtime"
	"strconv"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/keymap"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// touchRow is the least height of what a finger chooses in a menu.
const touchRow = 44

// ActionBar draws acts gap apart, under key, unique in the app: as many
// as fit in a row w wide less reserve, what the row's other parts keep,
// and those that do not, from the last, as entries of a More menu after
// them, over menu's own entries (nil for none). w is the row's width last
// frame, 0 before it was laid out, when all show.
func (s *Menus) ActionBar(c *ui.Context, key string, w, reserve, gap float32, acts []BarAction, menu func() []MenuEntry, m locales.Messages) {
	if s.barWidths == nil {
		s.barWidths = map[string]float32{}
	}
	room := w - reserve
	size := float32(Tiny)
	var widths []float32
	for _, b := range acts {
		if b.Show != nil {
			room -= s.barWidths[key+"/"+b.Key] + gap
			continue
		}
		size = b.Button.Size
		widths = append(widths, b.Button.Width())
	}
	more := IconButton{Icon: icons.More, Label: m.MoreActions(), Size: size}
	fit := len(widths)
	if w > 0 {
		fit = barFit(widths, gap, room, more.Width(), menu != nil)
	}
	if len(acts) == 0 && menu == nil {
		return
	}
	ui.Row(c.Key("bar:" + key)).Shrink(0).Gap(gap).AlignItems(ui.Center).Children(func() {
		var hidden []BarAction
		i := 0
		for _, b := range acts {
			if b.Show != nil {
				s.barWidths[key+"/"+b.Key] = b.Show().Bounds().W
				continue
			}
			if i++; i > fit {
				hidden = append(hidden, b)
				continue
			}
			if b.Button.Clicked(c, b.Key) && b.Do != nil {
				b.Do()
			}
		}
		if len(hidden) == 0 && menu == nil {
			return
		}
		s.MenuButton(c, "more:"+key, more, func() []MenuEntry {
			var es []MenuEntry
			for _, b := range hidden {
				es = append(es, b.entry())
			}
			if menu != nil {
				if len(es) > 0 {
					es = append(es, MenuSep)
				}
				es = append(es, menu()...)
			}
			return es
		})
	})
}

// Menus is the drop-down or context menu open in a window, at most one.
type Menus struct {
	Menu    DropMenu
	Context ctxMenu
	// Touch opens the context menus as a finger holds what has one, and
	// makes the entries of all as high as a fingertip.
	Touch          bool
	pressX, pressY float32
	// barWidths are how wide the actions an actionBar keeps drew last
	// frame, by bar and action
	barWidths map[string]float32
}

// MenuOpen reports whether the drop-down menu under key is open.
func (s *Menus) MenuOpen(key string) bool { return s.Menu.Key == key }

// OpenMenu opens the drop-down menu under key, its first entry taking the
// focus.
func (s *Menus) OpenMenu(key string) { s.Menu = DropMenu{Key: key, Sub: -1} }

// CloseMenu closes the menu open.
func (s *Menus) CloseMenu() { s.Menu = DropMenu{} }

// ContextMenu gives el a context menu drawn as the app's drop-down menus
// are, an icon on each entry, in place of one of the system's: it opens
// where el is right-clicked (the innermost element with one gets the
// click), or below el on Shift+F10 while the focus is in it. entries runs
// as it opens and while it shows.
func (s *Menus) ContextMenu(el ui.Element, entries func() []MenuEntry) {
	s.contextMenuOr(el, entries, nil)
}

// contextMenuOr is contextMenu on an element that takes other input too:
// other, when set, sees each event first, and the menu those it leaves.
func (s *Menus) contextMenuOr(el ui.Element, entries func() []MenuEntry, other func(ui.InputEvent) bool) {
	b := el.Bounds()
	el.HandleInput(func(ev ui.InputEvent) bool {
		if s.Touch && ev.Kind == ui.InputPointerDown {
			s.pressX, s.pressY = b.X+ev.X, b.Y+ev.Y
		}
		return other != nil && other(ev) || s.ContextPress(b, ev, entries)
	})
	if s.Touch && el.LongPressed() {
		s.OpenContext(s.pressX, s.pressY, entries)
	}
	if el.Shortcut(ui.Shift, ui.KeyF10) {
		s.OpenContext(b.X, b.Y+b.H, entries)
	}
}

// ContextPress opens the context menu of entries for ev, a right press on
// the element at b, and reports whether it did, for an element's own
// HandleInput.
func (s *Menus) ContextPress(b ui.Rect, ev ui.InputEvent, entries func() []MenuEntry) bool {
	if ev.Kind != ui.InputPointerDown || ev.Button != 1 {
		return false
	}
	s.OpenContext(b.X+ev.X, b.Y+ev.Y, entries)
	return true
}

// OpenContext opens the context menu of entries at (x, y) in the main
// window, closing any other menu.
func (s *Menus) OpenContext(x, y float32, entries func() []MenuEntry) {
	s.OpenContextIn(0, x, y, entries)
}

// OpenContextIn opens the context menu of entries at (x, y) in the window
// win (see ctxMenu), closing any other menu.
func (s *Menus) OpenContextIn(win int, x, y float32, entries func() []MenuEntry) {
	s.Context = ctxMenu{x: x, y: y, Win: win, n: s.Context.n + 1, Entries: entries, fresh: true}
	s.Menu = DropMenu{Key: ContextMenuKey, Sub: -1, Focus: 0}
}

// Veil takes the tap beside a menu open under a finger, which closes it and
// does nothing else.
func (s *Menus) Veil(c *ui.Context) {
	if s.Touch {
		ui.Overlay(c, func() {
			if ui.Box(c.Key("menuveil")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Clicked() {
				s.CloseMenu()
			}
		})
	}
}

// ContextMenuView shows the context menu open in the main window.
func (s *Menus) ContextMenuView(c *ui.Context) { s.ContextMenuIn(c, 0) }

// ContextMenuIn shows the context menu open in the window win (see
// ctxMenu), above everything else. A press outside it or Escape closes
// it, as a choice does.
func (s *Menus) ContextMenuIn(c *ui.Context, win int) {
	if s.Menu.Key != ContextMenuKey || s.Context.Entries == nil || s.Context.Win != win {
		return
	}
	entries := s.Context.Entries()
	open := len(entries) > 0
	if open {
		tok := Tokens(c)
		s.Veil(c)
		ui.Overlay(c, func() {
			at := ui.Box(c.Key("ctxat")).Absolute().Left(s.Context.x).Top(s.Context.y).Size(1, 1)
			ui.PopoverBase(c.Key("ctxmenu:"+strconv.Itoa(s.Context.n)), at, &open, func(panel ui.Element) {
				panel.AttachTo(at, ui.AnchorTopStart, ui.AnchorTopStart).MaxWidth(MenuMaxWidth)
				s.MenuPanel(c, tok, panel, entries, 0)
			})
		})
		if s.Context.fresh {
			s.Context.fresh, open = false, true
		}
	}
	if !open && s.Menu.Key == ContextMenuKey {
		s.Menu, s.Context.Entries = DropMenu{}, nil
	}
}

// MenuButton is b opening a drop-down menu of entries below it, under
// key, which is unique in the window: the app's own, drawn as its
// popovers are, an icon on each entry. entries runs only while it shows.
func (s *Menus) MenuButton(c *ui.Context, key string, b IconButton, entries func() []MenuEntry, options ...menuLayout) ui.Element {
	b.Active = b.Active || s.MenuOpen(key)
	return s.DropDown(c, key, b.Show(c, key), b.Disabled, entries, options...)
}

// MenuChip is ch opening a drop-down menu of entries below it, under key,
// as menuButton is an IconButton: for a choice that shows what is chosen.
func (s *Menus) MenuChip(c *ui.Context, key string, ch Chip, entries func() []MenuEntry) ui.Element {
	ch.open = s.MenuOpen(key)
	el := ch.show(c, key)
	layout := menuLayout{compact: ch.CompactMenu}
	if ch.FitMenu {
		layout.maxHeight = menuHeightAt(c, el.Bounds())
	}
	return s.DropDown(c, key, el, false, entries, layout)
}

// DropDown makes el, a button under key, open a drop-down menu of entries
// below it while it is not disabled.
func (s *Menus) DropDown(c *ui.Context, key string, el ui.Element, disabled bool, entries func() []MenuEntry, options ...menuLayout) ui.Element {
	open := s.MenuOpen(key)
	el.Role(ui.RoleMenuButton).Expanded(open)
	if el.Clicked() && !disabled {
		if open {
			s.CloseMenu()
		} else {
			s.OpenMenu(key)
		}
		open = !open
	}
	if !open {
		return el
	}
	tok := Tokens(c)
	s.Veil(c)
	ui.PopoverBase(c.Key("menu:"+key), el, &open, func(panel ui.Element) {
		panel.Margin(4, 0, 0, 0)
		s.MenuPanel(c, tok, panel, entries(), 0, options...)
	})
	if !open {
		s.CloseMenu()
	}
	return el
}

// MenuPanel lays out the panel of a drop-down menu at level, 0 the menu
// and 1 a submenu of it, with its entries.
func (s *Menus) MenuPanel(c *ui.Context, tok theme.Tokens, panel ui.Element, entries []MenuEntry, level int, options ...menuLayout) {
	layout := menuLayout{maxHeight: MenuHeight}
	if len(options) > 0 {
		layout.focusAfterOpen = options[0].focusAfterOpen
		layout.compact = options[0].compact
		if options[0].maxHeight > 0 {
			layout.maxHeight = options[0].maxHeight
		}
		if options[0].width > 0 {
			layout.width = options[0].width
		}
	}
	compact := layout.compact
	for _, e := range entries {
		if e.Icon != nil || e.Image != nil || e.Lead != nil || e.Swatch != "" || e.Note != "" {
			compact = false // Illustrated or multi-line menus retain their icon column.
		}
	}
	width := float32(menuWidth)
	if layout.width > 0 {
		width = layout.width
	}
	if compact {
		width = theme.Space(28)
	}
	panel.Role(ui.RoleMenu).MinWidth(width).Padding(5).Radius(theme.RadiusCard).Background(tok.Inset).
		Border(1, tok.GlassEdge).FocusGroup(ui.Vertical)
	tok.Lift.On(panel)
	focus := s.Menu.Focus == level
	if focus {
		s.Menu.Focus = -1
	}
	panel.Children(func() {
		GutterScroll(c, ui.Scroll(c.Key("scroll")).MaxHeight(layout.maxHeight).FillWidth()).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for i, e := range entries {
					if e.Sep {
						ui.Box(c.Key("sep:"+strconv.Itoa(i))).Height(1).Margin(4, 8).Background(tok.Line)
						continue
					}
					if e.Search != nil {
						var in ui.Element
						ui.Box(c.Key("search:"+strconv.Itoa(i))).FillWidth().Padding(0, 0, 4, 0).Children(func() {
							in = SearchField(c, locales.In(c.Locale()), tok, "field", e.Search, e.Label)
						})
						if focus {
							in.Focus()
							focus = false
						}
						if in.Submitted() {
							s.CloseMenu()
							if e.Do != nil {
								e.Do()
							}
						}
						continue
					}
					row := s.MenuRow(c, tok, e, i, level, compact)
					if focus && !e.Disabled {
						if layout.focusAfterOpen != nil {
							*layout.focusAfterOpen = row
						} else {
							row.Focus()
						}
						focus = false
					}
				}
			})
		})
	})
}

// MenuRow is the i-th entry e of a drop-down menu at level: lit in a
// neutral tint (a danger entry's red) under the pointer or the keyboard's
// focus; its submenu after it, which the pointer or the right arrow opens.
func (s *Menus) MenuRow(c *ui.Context, tok theme.Tokens, e MenuEntry, i, level int, compactMenu ...bool) ui.Element {
	row := ui.ButtonBase(c.Key("mi:"+strconv.Itoa(i))).Role(ui.RoleMenuItem).FillWidth().Justify(ui.Start).
		Padding(6, 8).Gap(10).Radius(theme.RadiusSmall).FocusRing(false).Disabled(e.Disabled)
	if s.Touch {
		row.MinHeight(touchRow)
	}
	if !row.IsDisabled() {
		row.Cursor(ui.CursorPointer)
	}
	if e.Checked {
		row.Role(ui.RoleMenuItemCheckBox).Checked(true)
	}
	strong := float32(0.12)
	if tok.Dark {
		strong = 0.22
	}
	subOpen := level == 0 && e.Sub != nil && s.Menu.Sub == i
	if level == 0 && !s.Touch && row.Hovered() && s.Menu.Sub != i && !e.Disabled {
		// The pointer moves the submenu shown onto its entry's, or
		// closes it over another.
		s.Menu.Sub = -1
		if e.Sub != nil {
			s.Menu.Sub = i
		}
		c.Invalidate()
	}
	lit := !e.Disabled && (row.Hovered() || row.FocusVisible() || subOpen)
	fg, muted := tok.Text, tok.TextMuted
	switch {
	case e.Disabled:
		row.Opacity(0.4)
	case e.Danger:
		fg, muted = tok.Danger, tok.Danger
		if lit && row.Pressed() {
			row.Background(tok.Danger.Alpha(strong * 1.8))
		} else if lit {
			row.Background(tok.Danger.Alpha(strong))
		}
	case lit:
		row.Background(tok.Press)
	}
	row.Children(func() {
		var ic ui.Element
		if len(compactMenu) == 0 || !compactMenu[0] {
			ic = ui.Box(c).Size(16, 16).Shrink(0)
		}
		tint := muted
		if e.Tint != (ui.Color{}) && !(lit && e.Danger) && !e.Disabled {
			tint = e.Tint
		}
		switch {
		case e.Lead != nil:
			ic.Children(e.Lead)
		case e.Swatch != "":
			if tint, ok := tok.TintNamed(e.Swatch); ok {
				ic.Children(func() { ui.Box(c).Size(12, 12).Margin(2).Radius(theme.Capsule).Background(tint) })
			}
		case e.Image != nil:
			src := e.Image
			if tok.Dark && e.DarkImage != nil {
				src = e.DarkImage
			}
			ic.Children(func() { ui.Image(c, src).Size(16, 16) })
		case e.Icon != nil:
			ic.Children(func() { ui.Icon(c, e.Icon.SVG).Size(16, 16).TextColor(tint) })
		}
		if e.Note == "" {
			ui.Text(c, e.Label).FontSize(theme.Body).TextColor(fg).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		} else {
			ic.AlignSelf(ui.Start).Margin(1, 0, 0, 0)
			ui.Column(c).Gap(1).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				ui.Text(c, e.Label).FontSize(theme.Body).TextColor(fg).SingleLine()
				ui.Text(c, e.Note).FontSize(theme.Caption).TextColor(muted).SingleLine()
			})
		}
		if e.InlineNote != "" {
			ui.Text(c, e.InlineNote).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(0)
		}
		if e.Key != 0 {
			ui.Text(c, keymap.Text(runtime.GOOS, e.Mods, e.Key)).FontSize(theme.Footnote).TextColor(muted).SingleLine().
				Shrink(0).MarginStart(theme.Space(4))
		}
		if e.Checked {
			ui.Icon(c, icons.Check.SVG).Size(14, 14).Shrink(0).TextColor(tok.Accent)
		}
		if e.Sub != nil {
			more := icons.Submenu
			if s.Touch && subOpen {
				more = icons.Collapse
			}
			ui.Icon(c, more.SVG).Size(14, 14).Shrink(0).TextColor(muted)
		}
	})
	if e.Disabled {
		return row
	}
	if e.Sub != nil && s.Touch {
		// No room beside the menu: its entries open under it.
		if row.Clicked() {
			if s.Menu.Sub = i; subOpen {
				s.Menu.Sub = -1
			}
			c.Invalidate()
		}
		if subOpen {
			ui.Column(c.Key("sub:"+strconv.Itoa(i))).FillWidth().Padding(0, 0, 0, theme.Space(4)).Children(func() {
				for j, sub := range e.Sub {
					if sub.Sep {
						ui.Box(c.Key("sep:"+strconv.Itoa(j))).Height(1).Margin(4, 8).Background(tok.Line)
						continue
					}
					s.MenuRow(c, tok, sub, j, 1)
				}
			})
		}
		return row
	}
	if e.Sub != nil {
		if row.Clicked() || row.Shortcut(0, ui.KeyRight) {
			s.Menu.Sub, s.Menu.Focus = i, 1
			subOpen = true
		}
		if subOpen {
			open := true
			ui.PopoverBase(c.Key("sub:"+strconv.Itoa(i)), row, &open, func(panel ui.Element) {
				panel.AttachTo(row, ui.AnchorTopEnd, ui.AnchorTopStart).Margin(0, 0, 0, 6).Top(-6)
				s.MenuPanel(c, tok, panel, e.Sub, 1, menuLayout{width: e.SubWidth})
				if panel.OverlayShortcut(0, ui.KeyLeft) {
					open = false
					row.Focus()
				}
			})
			if !open && s.Menu.Sub == i {
				s.Menu.Sub = -1
			}
		}
		return row
	}
	if row.Clicked() {
		s.CloseMenu()
		if e.Do != nil {
			e.Do()
		}
	}
	return row
}

// MenuEntry is an entry of a menu, the same in the app's drop-down menus
// (menuButton) and context menus (contextMenu), drawn with its icon.
type MenuEntry struct {
	Icon *icons.Icon
	// Image keeps a content icon's original colors; DarkImage is its dark-theme variant.
	Image, DarkImage ui.ImageSource
	// Lead, when set, builds what shows in place of the icon, 16 DIPs
	// square, as a host's tile.
	Lead  func()
	Label string
	// Mods and Key are the shortcut shown beside it; Key 0 shows none.
	Mods ui.Modifiers
	Key  ui.Key
	// Note is a line below the label that says more of it; "" for none.
	Note       string
	InlineNote string
	// Tint colors its icon; zero is the muted text color.
	Tint ui.Color
	// Swatch, the name of a theme tint (theme.TintNames), shows a dot of
	// it in place of the icon.
	Swatch string
	// Checked marks the entry with a check, Danger tints it red.
	Disabled, Checked, Danger bool
	// Sep makes the entry a separator.
	Sep bool
	// Sub are the entries of its submenu, nil for none.
	Sub []MenuEntry
	// SubWidth is the narrowest that submenu grows to; 0 for menuWidth.
	SubWidth float32
	// Search, when set, makes the entry a search field editing it, Label
	// its placeholder; it takes the keyboard as the menu opens and Do runs
	// on Enter.
	Search *string
	// Do runs as the entry is chosen.
	Do func()
}

// MenuSep is a separator between entries.
var MenuSep = MenuEntry{Sep: true}

// menuWidth is the narrowest a drop-down menu is, MenuMaxWidth the widest
// a context menu grows to; MenuHeight the most it grows to before it
// scrolls.
const (
	menuWidth    = 200
	MenuMaxWidth = 420
	MenuHeight   = 480
)

// DropMenu is the drop-down menu open, at most one: the key of its
// button, the entry whose submenu shows (-1 for none), and the level, 0
// the menu and 1 its submenu, whose first entry takes the focus in the
// next frame as it opens, for the arrows (-1 for none). The focus shows
// on it only when it came from the keyboard.
type DropMenu struct {
	Key   string
	Sub   int
	Focus int
}

// ContextMenuKey is the key of the menu open while it is a context menu.
const ContextMenuKey = "\x00context"

// ctxMenu is the context menu open (contextMenu): where it opened, in the
// window's DIPs, and its entries, which run while it shows. n counts the
// menus opened, so that one opened over another is a new popover. win is
// the window it shows in: 0 the main one, else the pane of an editor
// window.
type ctxMenu struct {
	x, y    float32
	Win     int
	n       int
	Entries func() []MenuEntry
	// fresh is set until the menu has shown once: the press that opened
	// it is still a press outside it in that frame.
	fresh bool
}

type menuLayout struct {
	// Set for a button that keeps focus. Give the first row focus after
	// PopoverBase has recorded the previous owner for dismissal.
	focusAfterOpen *ui.Element
	compact        bool
	maxHeight      float32
	// width is the narrowest the panel grows to; 0 for menuWidth.
	width float32
}

// menuHeightAt reserves the popover gap, window margin and panel insets
// on the roomier side of the anchor, without changing other menus.
func menuHeightAt(c *ui.Context, anchor ui.Rect) float32 {
	_, height := c.Size()
	return min(MenuHeight, max(1, max(anchor.Y, height-anchor.Y-anchor.H)-theme.Space(5)))
}

// Chip is a capsule button showing a choice, its icon and label in tint
// over a light wash of it, and a chevron: what opens a drop-down menu of
// the choices (menuChip), as a permission or a model.
type Chip struct {
	Icon *icons.Icon
	// Lead, when set, draws what shows in place of the icon, size DIPs
	// square, as a model's mark.
	Lead  func(size float32)
	Label string
	// Tip names what it chooses, from the locale catalog: its tooltip
	// and accessible label.
	Tip string
	// Tint colors it; zero is the muted text color.
	Tint ui.Color
	// Bare shows the icon alone, where there is no room for the label;
	// LabelMax narrows the label, 0 for chipLabelWidth.
	Bare     bool
	LabelMax float32
	open     bool
	// CompactMenu narrows a text-only choice menu and omits its empty icon column.
	CompactMenu bool
	// FitMenu limits the scroll height to the room above or below this chip.
	FitMenu bool
	// Meter shows Level of meterBars lit as signal bars in place of the
	// icon, so a level reads even on a bare chip.
	Meter bool
	Level int
}

// show builds the chip under key and returns it.
func (ch Chip) show(c *ui.Context, key string) ui.Element {
	tok := Tokens(c)
	tint, wash := ch.Tint, float32(0.12)
	if tint == (ui.Color{}) {
		tint, wash = tok.TextMuted, 0.10
	}
	el := ui.ButtonBase(c.Key("chip:"+key)).Label(ch.Tip).Tooltip(ch.Tip).Padding(3, 6, 3, 8).Gap(4).
		AlignItems(ui.Center).Radius(theme.Capsule).Shrink(0).Cursor(ui.CursorPointer)
	if ch.Bare {
		el.Padding(3, 4, 3, 6).Gap(2)
	}
	switch {
	case el.Pressed():
		wash *= 2.4
	case el.Hovered() || ch.open:
		wash *= 1.7
	}
	el.Background(tint.Alpha(wash))
	el.Children(func() {
		switch {
		case ch.Meter:
			ui.Row(c).Size(14, 14).Gap(2).AlignItems(ui.End).Padding(1, 0, 1, 0).Shrink(0).Children(func() {
				for i := range meterBars {
					bar := tint.Alpha(0.3)
					if i < ch.Level {
						bar = tint
					}
					ui.Box(c).Size(2, float32(3+3*i)).Radius(1).Background(bar)
				}
			})
		case ch.Lead != nil:
			ch.Lead(14)
		default:
			ui.Icon(c, ch.Icon.SVG).Size(14, 14).Shrink(0).TextColor(tint)
		}
		if !ch.Bare {
			w := ch.LabelMax
			if w == 0 {
				w = chipLabelWidth
			}
			ui.Text(c, ch.Label).FontSize(theme.Footnote).FontWeight(500).TextColor(tint).SingleLine().MaxWidth(w)
		}
		ui.Icon(c, icons.Collapse.SVG).Size(12, 12).Shrink(0).TextColor(tint)
	})
	return el
}

// meterBars is how many bars a chip's meter has.
const meterBars = 4

// chipLabelWidth is the widest a chip's label grows; a longer one is cut.
const chipLabelWidth = 150

// BarAction is an action of a bar that gives way to its width
// (actionBar): its IconButton while the bar has room for it, else an
// entry of the bar's More menu.
type BarAction struct {
	Key    string
	Button IconButton
	// Do runs as it is clicked or chosen from the menu.
	Do func()
	// Show, when set, draws it in place of Button, as a spinner or a
	// button with a menu of its own: it stays in the bar and takes the
	// room it took last frame.
	Show func() ui.Element
}

// entry is the action as an entry of a More menu: its badge as a note,
// checked while it is on.
func (b BarAction) entry() MenuEntry {
	ic := b.Button.Icon
	if b.Button.Active && b.Button.On != nil {
		ic = b.Button.On
	}
	return MenuEntry{Icon: ic, Label: b.Button.Label, InlineNote: b.Button.Badge, Checked: b.Button.Active,
		Disabled: b.Button.Disabled, Danger: b.Button.Danger, Do: b.Do}
}

// barFit is how many of the buttons, as wide as widths and gap apart,
// show in room, from the first, the others going into a More button as
// wide as more: all of them when they fit, else as many as fit beside
// it. menu keeps the More button even when all fit.
func barFit(widths []float32, gap, room, more float32, menu bool) int {
	if !menu {
		var total float32
		for i, w := range widths {
			if i > 0 {
				total += gap
			}
			total += w
		}
		if total <= room {
			return len(widths)
		}
	}
	used, k := more, 0
	for k < len(widths) && used+gap+widths[k] <= room {
		used += gap + widths[k]
		k++
	}
	return k
}
