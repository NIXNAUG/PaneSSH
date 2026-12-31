package kit

import (
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/theme"
)

// SheetTitle is the title of a dialog or sheet.
func SheetTitle(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(theme.Title2).FontWeight(600)
}

// Sheet styles the panel MyGo's Modal returns as a sheet: the larger
// radius, a hairline and a lifted shadow.
func Sheet(el ui.Element, tok theme.Tokens) ui.Element {
	el.Radius(theme.RadiusSheet).Background(tok.Inset).Border(1, tok.GlassEdge).Padding(theme.Space(6))
	return tok.Lift.On(el)
}

// sheetMargin is the least room beside a sheet, on both sides together, and
// sheetPad its own padding (Sheet), likewise.
const sheetMargin, sheetPad float32 = 40, 48

// SheetWidth is the width of a sheet's content that wants w: less in a window
// as narrow as a phone's.
func SheetWidth(c *ui.Context, w float32) float32 {
	width, _ := c.Size()
	return max(min(w, width-sheetMargin-sheetPad), 0)
}

// modalPanel gives the panel of a dialog over back the look of ui.Modal, in
// what the system's bars and keyboard leave of a phone's screen.
func modalPanel(c *ui.Context, back, panel ui.Element) {
	t := c.Theme()
	w, h := c.Size()
	top, right, bottom, left := c.SafeArea()
	back.Background(ui.RGBA(0, 0, 0, 0.4)).Padding(top, right, bottom, left)
	panel.Padding(t.Space(5)).Gap(t.Space(3)).Radius(t.Space(2.5)).Background(t.Background).
		MaxWidth(w - sheetMargin).MaxHeight(h - top - bottom - sheetMargin)
	panel.Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, 0.3))
}

// Modal is ui.Modal clear of a phone's keyboard.
func Modal(c *ui.Context, open *bool, fn func()) ui.Element {
	return ui.DialogBase(c, open, func(back, panel ui.Element) {
		modalPanel(c, back, panel)
		fn()
	})
}

// StickyModal is Modal for a sheet holding typing or choices worth
// keeping: a click on the dimmed window around it, easily a slip, leaves
// it open, while Escape and its own buttons still close it.
func StickyModal(c *ui.Context, open *bool, fn func()) ui.Element {
	missed := false
	panel := ui.DialogBase(c, open, func(back, panel ui.Element) {
		missed = back.Clicked()
		modalPanel(c, back, panel)
		fn()
	})
	if missed {
		*open = true
	}
	return panel
}

// SheetScroll lets a vertical Scroll reach ScrollGutter into the padding
// of the column holding it, as a sheet's, and keeps its scroll bar there:
// the content stays as wide as the column, in line with the title and the
// buttons. The column must have that much padding at its end.
func SheetScroll(c *ui.Context, el ui.Element) ui.Element {
	return FadeScroll(c, el, nil).AlignSelf(ui.Stretch).MarginEnd(-ScrollGutter).PaddingEnd(ScrollGutter)
}

// ScrollGutter is the room a vertical Scroll keeps at its end for its
// scroll bar, which MyGo draws over the content (the theme's 8 DIPs, 3 in
// from the edge) and some space before it: the bar never covers or
// crowds a field's border, a pill or a row's trailing button. In a sheet
// it sits about midway between the content and the sheet's edge.
var ScrollGutter = theme.Space(4.5)

// scrollGutterKey keys the state GutterScroll keeps on a Scroll.
type scrollGutterKey struct{}

// GutterScroll keeps the content of a vertical Scroll with no padding to
// spare, as a menu's, clear of its scroll bar while it has one: while the
// content overflowed in the last frame. A Scroll that just appeared asks
// for a second frame, which knows.
func GutterScroll(c *ui.Context, el ui.Element) ui.Element {
	st := ui.Local(el, scrollGutterKey{}, func() *ui.ScrollState {
		c.AnimationFrame()
		return &ui.ScrollState{}
	})
	FadeScroll(c, el, *st)
	if (*st).MaxY > 0 {
		el.PaddingEnd(ScrollGutter)
	}
	return el
}

// FocusHold keeps the keyboard on a dialog's first field for a moment
// after the dialog opens (or shows a new error), whatever else claims the
// focus as the overlay settles: the field that had it, the window coming
// to the front. AutoFocus alone acts only in the frame the field is born,
// which may come before the window is ready for keys; the password prompt
// then took no typing until it was clicked.
type FocusHold struct {
	Key   any
	until time.Time
}

// Apply focuses in while key is new or the hold lasts.
func (h *FocusHold) Apply(c *ui.Context, key any, in ui.Element) {
	now := c.Now()
	if key != h.Key {
		h.Key, h.until = key, now.Add(FocusHoldFor)
	}
	if now.Before(h.until) {
		if !in.Focused() {
			in.Focus()
		}
		c.After(50 * time.Millisecond)
	}
}

const FocusHoldFor = 600 * time.Millisecond

// NavSheet is a page over the window: its title in the middle of a bar with
// what lead and trail build at its ends, over the cards of body, which
// scroll. missable has a click beside it close it.
func NavSheet(c *ui.Context, key string, open *bool, width float32, missable bool, title string, lead, trail, body func(tok theme.Tokens)) {
	tok := Tokens(c).Raised()
	w, h := c.Size()
	missed := false
	ui.DialogBase(c.Key(key), open, func(back, panel ui.Element) {
		missed = back.Clicked()
		top, right, bottom, left := c.SafeArea()
		back.Background(ui.RGBA(0, 0, 0, 0.45)).Padding(top, right, bottom, left)
		panel.Padding(0).Gap(0).Radius(26).Background(tok.Canvas).Border(1, tok.GlassEdge).Clip().
			Width(min(width, w-theme.Space(10))).MaxHeight(h - top - bottom - theme.Space(16))
		tok.Lift.On(panel)
		panel.Children(func() {
			ui.Row(c.Key("bar")).FillWidth().Height(64).Shrink(0).Padding(0, theme.Space(3.5)).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
				ui.Row(c.Key("lead")).Grow(1).Shrink(1).Basis(0).AlignItems(ui.Center).Children(func() {
					if lead != nil {
						lead(tok)
					}
				})
				ui.Text(c, title).FontSize(theme.Title3).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				ui.Row(c.Key("trail")).Grow(1).Shrink(1).Basis(0).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					if trail != nil {
						trail(tok)
					}
				})
			})
			FadeScroll(c, ui.Scroll(c.Key("body")), nil).FillWidth().Shrink(1).MinHeight(0).Children(func() {
				ui.Column(c).FillWidth().Padding(theme.Space(1), theme.Space(4.5), theme.Space(5), theme.Space(4.5)).Gap(theme.Space(5)).Children(func() { body(tok) })
			})
		})
	})
	if missed && !missable {
		*open = true
	}
}
