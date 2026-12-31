package kit

import (
	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/theme"
)

// IconButton is the app's one icon-only button: every action shown as an
// icon (toolbar, tab, pane header, sidebar row, files toolbar) is one, and
// a text Button is kept only for the primary actions of a dialog or form.
// Label is required and localized: it is both the tooltip and the name
// assistive technology reads. The look follows the theme in use (light or
// dark): a circle, clear and muted at rest; a quiet tint of the brand
// accent (#1984FC) with the icon in the accent on hover, press and while
// Active, a little deeper on hover while Active; MyGo's focus ring in the
// accent's focus color from the keyboard.
type IconButton struct {
	Icon *icons.Icon
	// On is the icon while Active, as the "-fill" of a "-line" icon; nil
	// keeps Icon.
	On *icons.Icon
	// Label names the action, from the locale catalog.
	Label string
	// InstantTooltip shows a tip immediately on hover or keyboard focus.
	InstantTooltip bool
	// Active shows the button on: a toggle that is set, a view that shows.
	Active bool
	// Toggle reports Active to assistive technology as a toggle's state.
	Toggle bool
	// Disabled dims the button; it reports no clicks.
	Disabled bool
	// Danger tints the hover red, for a destructive action, and an
	// Active button red at rest, as Stop while a turn runs.
	Danger bool
	// Prominent keeps the accent (or danger tint) visible at rest.
	Prominent bool
	// Size is the icon's size; 0 is 22. Small is 20, for pane headers, the
	// files toolbar and rows, Tiny 18, for a field or a tab.
	Size float32
	// Badge is a count shown on the button's corner, as transfers to go;
	// "" shows none. BadgeDanger draws it red, for failures.
	Badge       string
	BadgeDanger bool
	// Dot shows an accent dot when there is no count.
	Dot bool
}

// metrics are the size of b's icon and the padding round it: a circle 34
// DIPs wide, 32 for the small one, 28 for the tiny one.
func (b IconButton) metrics() (size, pad float32) {
	size = b.Size
	if size == 0 {
		size = 22
	}
	if size <= Tiny {
		return size, 5
	}
	return size, 6
}

// Width is how wide b is.
func (b IconButton) Width() float32 {
	size, pad := b.metrics()
	return size + 2*pad
}

// Show builds the button under key and returns it, for Clicked.
func (b IconButton) Show(c *ui.Context, key string) ui.Element {
	th := c.Theme()
	size, pad := b.metrics()
	el := ui.ButtonBase(c.Key("ib:" + key)).Label(b.Label).Padding(pad).Radius(theme.Capsule).Disabled(b.Disabled)
	if !b.InstantTooltip {
		el.Tooltip(b.Label)
	}
	if !el.IsDisabled() {
		el.Cursor(ui.CursorPointer)
	}
	if b.Toggle {
		el.Checked(b.Active)
	}
	strong := float32(0.12)
	if th.Dark {
		strong = 0.22
	}
	hue := th.Accent
	if b.Danger {
		hue = th.Danger
	}
	fg := th.TextMuted
	if b.Prominent {
		fg = hue
	}
	switch {
	case b.Disabled:
		el.Opacity(0.4)
	case el.Pressed():
		el.Background(hue.Alpha(strong * 1.8))
		fg = hue
	case el.Hovered() && b.Active:
		el.Background(hue.Alpha(strong * 1.4))
		fg = hue
	case el.Hovered(), b.Active:
		el.Background(hue.Alpha(strong))
		fg = hue
	}
	if b.Active && !b.Disabled {
		fg = hue
	}
	ic := b.Icon
	if b.Active && b.On != nil {
		ic = b.On
	}
	el.Children(func() {
		icon := ui.Icon(c, ic.SVG).Width(size).Height(size).TextColor(fg)
		if fg == th.Accent && !b.Disabled {
			Ink(c, icon)
		}
		if b.Badge != "" {
			bg := th.Accent
			if b.BadgeDanger {
				bg = th.Danger
			}
			ui.Box(c).Absolute().Top(-4).Right(-5).Height(15).MinWidth(15).Padding(0, 4).Radius(theme.Capsule).Background(bg).Center().Children(func() {
				ui.Text(c, b.Badge).FontSize(theme.Caption).FontWeight(600).TextColor(ui.Hex("#FFFFFF")).SingleLine()
			})
		} else if b.Dot {
			ui.Box(c).Absolute().Top(theme.Space(0.25)).Right(theme.Space(0.25)).
				Size(theme.Space(1.5), theme.Space(1.5)).Radius(theme.Capsule).Background(th.Accent)
		}
	})
	if b.InstantTooltip && !b.Disabled {
		instantTooltip(c, el, b.Label, key)
	}
	return el
}

// Clicked reports whether an enabled button was clicked; it saves callers
// from checking Disabled again.
func (b IconButton) Clicked(c *ui.Context, key string) bool {
	el := b.Show(c, key)
	return el.Clicked() && !b.Disabled
}

// Small is the icon size of IconButtons in pane headers, the files toolbar
// and rows, Tiny in what is slimmer still (a field, a tab).
const (
	Small = 20
	Tiny  = 18
)

// ClickIcon is the common case: an icon and its label.
func ClickIcon(c *ui.Context, key string, ic *icons.Icon, label string) bool {
	return IconButton{Icon: ic, Label: label}.Clicked(c, key)
}

// instantTooltip uses an overlay instead of MyGo's fixed 600ms delay.
func instantTooltip(c *ui.Context, anchor ui.Element, label, key string) {
	if label == "" || anchor.Pressed() || !(anchor.Hovered() || anchor.FocusVisible()) {
		return
	}
	tok := Tokens(c)
	width, _ := c.Size()
	ui.Overlay(c, func() {
		// AttachTo resolves against the window, flips to the other side when
		// needed and clamps along the anchor, including the rightmost button.
		tip := ui.Box(c.Key("instant-tip:"+key)).AttachTo(anchor, ui.AnchorBottomEnd, ui.AnchorTopEnd).
			Margin(theme.Space(1), 0, 0, 0).MaxWidth(max(0, width-theme.Space(4))).
			Padding(theme.Space(1), theme.Space(2)).Radius(theme.RadiusSmall).
			Background(tok.Inset).Border(1, tok.GlassEdge).TextColor(tok.Text).
			PassThrough().Role(ui.RoleTooltip)
		tok.Lift.On(tip)
		tip.Children(func() { ui.Text(c, label).FontSize(theme.Footnote) })
	})
}

// RoundButton is a round glass button holding an icon, and reports its
// click; accent draws the icon in the accent.
func RoundButton(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label string, accent bool) bool {
	b := Glass(ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(BarButton, BarButton).Shrink(0).
		Radius(theme.Capsule).Center().Cursor(ui.CursorPointer), tok)
	HoverFill(b, tok)
	fg := tok.Text
	if accent {
		fg = tok.Accent
	}
	b.Children(func() {
		icon := ui.Icon(c, ic.SVG).Size(22, 22).TextColor(fg)
		if accent {
			Ink(c, icon)
		}
	})
	return b.Clicked()
}

// TextButton is a glass capsule with its label in the accent.
func TextButton(c *ui.Context, tok theme.Tokens, key, label string) bool {
	b := Glass(ui.ButtonBase(c.Key(key)).Label(label).Height(BarButton).Padding(0, theme.Space(4)).Shrink(0).
		Radius(theme.Capsule).Center().Cursor(ui.CursorPointer), tok)
	HoverFill(b, tok)
	b.Children(func() {
		Ink(c, ui.Text(c, label).FontSize(theme.Body).FontWeight(600).TextColor(tok.Accent).SingleLine())
	})
	return b.Clicked()
}

// LabelButton is a small capsule with an icon and its name, for the
// actions worth reading; primary fills it with the accent.
func LabelButton(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label string, primary bool) bool {
	return LabelButtonAs(c, tok, key, ic, label, label, primary)
}

// LabelButtonAs is LabelButton with name, longer than the label it shows,
// as its tip and what assistive technology reads.
func LabelButtonAs(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label, name string, primary bool) bool {
	return LabelButtonEl(c, tok, key, ic, label, name, primary).Clicked()
}

// LabelButtonEl is LabelButtonAs as the element, for one that opens a menu;
// without a label it is the icon alone.
func LabelButtonEl(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label, name string, primary bool) ui.Element {
	return labelButton(c, tok, key, ic, label, name, primary, 34, 17, theme.Footnote)
}

// BigLabelButtonEl is LabelButtonEl as high as the round buttons of a bar.
func BigLabelButtonEl(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label, name string, primary bool) ui.Element {
	return labelButton(c, tok, key, ic, label, name, primary, BarButton, 22, theme.Body)
}

// labelButton is a label button height high, with an icon and a label of the
// sizes icon and text.
func labelButton(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label, name string, primary bool, height, icon, text float32) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(name).Height(height).Padding(0, theme.Space(3.5), 0, theme.Space(3)).Gap(theme.Space(1.5)).Shrink(0).
		Radius(theme.Capsule).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	fg := tok.Accent
	switch {
	case primary:
		fg = tok.AccentText
		switch {
		case b.Pressed():
			b.Background(tok.AccentPressed)
		case b.Hovered():
			b.Background(tok.AccentHover)
		default:
			b.Background(tok.Accent)
		}
		AccentFill(c, b, theme.Capsule)
	case b.Pressed():
		b.Background(tok.Accent.Alpha(0.28))
	case b.Hovered():
		b.Background(tok.Accent.Alpha(0.22))
	default:
		b.Background(tok.Accent.Alpha(0.14))
	}
	if name != label {
		b.Tooltip(name)
	}
	b.Children(func() {
		in := ui.Row(c.Key("in")).AlignItems(ui.Center).Gap(theme.Space(1.5))
		if !primary {
			Ink(c, in)
		}
		in.Children(func() {
			ui.Icon(c, ic.SVG).Size(icon, icon).Shrink(0).TextColor(fg)
			if label != "" {
				ui.Text(c, label).FontSize(text).FontWeight(600).TextColor(fg).SingleLine()
			}
		})
	})
	if label == "" {
		b.Width(height).Padding(0).Center()
	}
	return b
}

// HoverFill lights a button on the Inset fill under the pointer.
func HoverFill(b ui.Element, tok theme.Tokens) {
	switch {
	case b.Pressed():
		b.Background(tok.SurfacePressed)
	case b.Hovered():
		b.Background(tok.SurfaceHover)
	}
}

// Pill is a capsule text button: quiet (a tint of the text) or primary
// (the accent), for the actions of a dialog or a form. It returns whether
// it was clicked while enabled.
func Pill(c *ui.Context, label string, primary, danger, disabled bool) bool {
	el, ok := PillButton(c, label, primary, danger, disabled)
	_ = el
	return ok
}

// PillButton is pill, and the element, so a dialog can hold focus on it.
func PillButton(c *ui.Context, label string, primary, danger, disabled bool) (ui.Element, bool) {
	tok := Tokens(c)
	b := ui.ButtonBase(c.Key("pill:"+label)).Label(label).Padding(6, 14).Radius(theme.Capsule).Disabled(disabled).
		AlignItems(ui.Center).Justify(ui.Center).MinWidth(72)
	fg := tok.Text
	switch {
	case primary:
		fg = tok.AccentText
		switch {
		case b.Pressed():
			b.Background(tok.AccentPressed)
		case b.Hovered():
			b.Background(tok.AccentHover)
		default:
			b.Background(tok.Accent)
		}
		AccentFill(c, b, theme.Capsule)
	default:
		if danger {
			fg = tok.Danger
		}
		switch {
		case b.Pressed():
			b.Background(tok.Text.Alpha(0.14))
		case b.Hovered():
			b.Background(tok.Text.Alpha(0.10))
		default:
			b.Background(tok.Fill)
		}
	}
	if disabled {
		b.Opacity(0.45)
	} else {
		b.Cursor(ui.CursorPointer)
	}
	b.Children(func() { ui.Text(c, label).FontSize(theme.Body).FontWeight(500).TextColor(fg).SingleLine() })
	return b, b.Clicked() && !disabled
}
