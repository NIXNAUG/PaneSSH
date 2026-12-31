package kit

import (
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// quietControl shares the quiet pill's fill without fading its text.
func quietControl(c *ui.Context, el ui.Element) ui.Element {
	tok := Tokens(c)
	Pointer(el).Radius(theme.Capsule).TextColor(tok.Text)
	switch {
	case el.IsDisabled():
		el.Background(tok.Fill)
	case el.Pressed():
		el.Background(tok.Text.Alpha(0.14))
	case el.Hovered():
		el.Background(tok.Text.Alpha(0.10))
	default:
		el.Background(tok.Fill)
	}
	return el
}

func Select(c *ui.Context, selected *string, options []string) ui.Element {
	return SelectWith(c, selected, options, func(label string) {
		ui.Text(c, label).FontSize(theme.Body).TextColor(Tokens(c).Text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
	})
}

// SelectBase retains the native popup, keyboard, focus and Changed semantics.
func SelectWith(c *ui.Context, selected *string, options []string, content func(string)) ui.Element {
	tok := Tokens(c)
	sel := ui.SelectBase(c, selected)
	quietControl(c, sel.Trigger).Padding(theme.Space(1.5), theme.Space(3.5)).Gap(theme.Space(1.5)).MinWidth(theme.Space(35)).Children(func() {
		content(*selected)
		ui.Icon(c, icons.Collapse.SVG).Size(12, 12).TextColor(tok.TextMuted).Shrink(0)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Padding(theme.Space(1)).Radius(theme.RadiusCard).Background(tok.Inset).Border(1, tok.Line).MaxHeight(MenuHeight)
		GutterScroll(c, ui.Scroll(c).MaxHeight(MenuHeight)).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for _, option := range options {
					c.Key(option)
					item := Disable(sel.Item(option), false).Padding(theme.Space(1.5), theme.Space(2)).Gap(theme.Space(1.5)).Radius(theme.RadiusSmall)
					if item.Highlighted() {
						item.Background(tok.Press)
					} else if option == *selected {
						item.Background(tok.Fill)
					}
					item.Children(func() { content(option) })
				}
			})
		})
	})
	return sel.Trigger
}

func Checkbox(c *ui.Context, checked *bool, label string) ui.Element {
	return Disable(ui.Checkbox(c, checked, label), false)
}

// MyGo's disabled nodes keep an explicit cursor, so set both together.
func Disable(el ui.Element, disabled bool) ui.Element {
	el.Disabled(disabled)
	return Pointer(el)
}

func Pointer(el ui.Element) ui.Element {
	if el.IsDisabled() {
		return el.Cursor(ui.CursorDefault)
	}
	return el.Cursor(ui.CursorPointer)
}

// SideForm is ui.Form with its labels in a column of sideLabelWidth; its
// fields are SideField.
func SideForm(c *ui.Context, fn func()) ui.Element {
	return ui.Column(c).Gap(theme.Space(3)).FillWidth().Children(fn)
}

// SideField is ui.Field in a SideForm: its label, at the right of
// sideLabelWidth and level with the first line of the controls fn builds
// beside it. The label names them as a group, and a click on it focuses
// the first, as a Field's does.
func SideField(c *ui.Context, label string, fn func()) ui.Element {
	return ui.Row(c).Gap(theme.Space(3)).AlignItems(ui.Baseline).FillWidth().Children(func() {
		l := ui.Text(c, label).Width(sideLabelWidth).Shrink(0).TextAlign(ui.End)
		in := ui.Column(c).Gap(theme.Space(1.5)).Grow(1).MinWidth(0).Children(fn)
		if label != "" {
			in.Role(ui.RoleGroup).LabelledBy(l)
		}
	})
}

// Literal has a phone's keyboard type in el what its keys say, for names,
// addresses, commands and code: no capital at the start and no corrections.
// It asks for the keyboard of web addresses, as some keyboards (vivo's) begin
// any other text with a capital, asked not to or not.
func Literal(el ui.Element) ui.Element {
	return el.Keyboard(ui.KeyboardURL).Capitalize(ui.CapitalizeNone).Autocorrect(false)
}

func TextInput(c *ui.Context, value *string) ui.Element {
	return Literal(ui.TextInput(c, value)).Background(Tokens(c).Fill).Radius(theme.RadiusControl)
}

func TextArea(c *ui.Context, value *string) ui.Element {
	return Literal(ui.TextArea(c, value)).Background(Tokens(c).Fill).Radius(theme.RadiusControl)
}

// Combobox lights its options in the neutral tint the selects use,
// not MyGo's solid accent: the options take the theme's Accent and
// AccentText as they build, so those are swapped for the call; the field's
// focus border and caret read the accent as they paint, after it is back.
func Combobox(c *ui.Context, selected *string, options []string) ui.Element {
	tok := Tokens(c)
	th := c.Theme()
	accent, accentText := th.Accent, th.AccentText
	th.Accent, th.AccentText = tok.Press, tok.Text
	defer func() { th.Accent, th.AccentText = accent, accentText }()
	return ui.Combobox(c, selected, options).Background(tok.Fill).Radius(theme.RadiusControl)
}

// Choice is a segmented choice.
type Choice struct {
	ui.Element
	dragged bool
}

// Changed reports a new choice, clicked or dragged to.
func (s Choice) Changed() bool { return s.Element.Changed() || s.dragged }

// Label names the choice.
func (s Choice) Label(text string) Choice { return Choice{s.Element.Label(text), s.dragged} }

func Segmented(c *ui.Context, selected *int, disabled bool, labels ...string) Choice {
	return SegmentedWith(c, selected, disabled, labels, theme.Space(3), func(i int, col ui.Color) {
		ui.Text(c, labels[i]).FontSize(theme.Footnote).FontWeight(500).TextColor(col).SingleLine()
	})
}

// SegmentedWith is the one look of a segmented choice: a capsule track
// of the segments, the selected one raised on it. content draws segment i
// in col; padX is a segment's horizontal padding.
func SegmentedWith(c *ui.Context, selected *int, disabled bool, labels []string, padX float32, content func(i int, col ui.Color)) Choice {
	tok := Tokens(c)
	parts := ui.SegmentedBase(c, selected, len(labels))
	parts.Track.Disabled(disabled)
	dropped := -1 // where the mark was dragged to
	Pointer(parts.Track).AlignItems(ui.Stretch).Padding(theme.Space(0.5)).Gap(theme.Space(0.5)).Radius(theme.Capsule).Background(tok.Fill).Children(func() {
		mark := MarkOf(c, parts.Track)
		paint, on := segmentMark(c, parts.Track, tok)
		for i, label := range labels {
			el := Pointer(parts.Segment(i)).Label(label).Padding(theme.Space(1), padX).Gap(theme.Space(1.5)).Radius(theme.Capsule).AlignItems(ui.Center)
			col := Mix(tok.TextMuted, on, float64(mark.Over(el, i == *selected)))
			if i == *selected {
				if to, ok := mark.Show(el, i, paint); ok {
					dropped = to
				}
			} else if el.Hovered() && !el.IsDisabled() {
				el.Background(tok.Hover)
			}
			el.Children(func() { content(i, col) })
		}
	})
	changed := dropped >= 0 && dropped != *selected
	if changed {
		*selected = dropped
	}
	return Choice{parts.Track, changed}
}

func NumberDecimals(step float64) int {
	if s := strconv.FormatFloat(step, 'f', -1, 64); strings.Contains(s, ".") {
		return len(s) - strings.IndexByte(s, '.') - 1
	}
	return 0
}

func ClampNumber(v, lo, hi float64, decimals int) float64 {
	v = math.Max(lo, math.Min(hi, v))
	p := math.Pow(10, float64(decimals))
	v = math.Round(v*p) / p
	v = math.Max(lo, math.Min(hi, v))
	if v == 0 {
		v = 0 // avoid -0
	}
	return v
}

func ParseNumber(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// NumberInput edits *value within [lo, hi], stepping by step on Up/Down
// and the −/+ buttons. Typed text is committed and clamped to [lo, hi] on
// Enter or when focus leaves the field rather than on each intermediate
// keystroke; invalid or empty text restores *value.
func NumberInput(c *ui.Context, value *float64, lo, hi, step float64, label string, disabled bool) bool {
	t := c.Theme()
	m := locales.In(c.Locale())
	decimals := NumberDecimals(step)
	format := func(v float64) string { return strconv.FormatFloat(v, 'f', decimals, 64) }

	row := ui.Row(c).Gap(t.Space(1)).Shrink(0).AlignItems(ui.Center).Disabled(disabled)
	st := ui.Local(row, numberInputKey{}, func() numberInputState {
		return numberInputState{text: format(*value), synced: *value}
	})
	if *value != st.synced {
		st.text = format(*value)
		st.synced = *value
	}
	rowDisabled := row.IsDisabled()
	changed := false
	set := func(v float64) {
		v = ClampNumber(v, lo, hi, decimals)
		if v != *value {
			*value = v
			changed = true
		}
		st.synced = *value
		st.text = format(*value)
	}
	commit := func() {
		if v, ok := ParseNumber(st.text); ok {
			set(v)
		} else {
			st.synced = *value
			st.text = format(*value)
		}
	}
	stepBase := func() float64 {
		if v, ok := ParseNumber(st.text); ok {
			return ClampNumber(v, lo, hi, decimals)
		}
		return *value
	}

	row.Children(func() {
		in := ui.TextInput(c.Key("in"), &st.text).Width(t.Space(20)).Shrink(1).MinWidth(0)
		if label != "" {
			in.Label(label)
		}
		focused := in.Focused()
		focusLeft := in.FocusLeft()
		if !rowDisabled {
			switch {
			case in.Submitted() || focusLeft || (st.focused && !focused):
				commit()
			case focused && st.text != format(*value) && in.Shortcut(0, ui.KeyEscape):
				st.text = format(*value)
			case in.Shortcut(0, ui.KeyUp):
				set(stepBase() + step)
			case in.Shortcut(0, ui.KeyDown):
				set(stepBase() - step)
			case !focused && st.text != format(*value):
				st.text = format(*value)
			}
			st.focused = focused
		} else {
			st.focused = false
			if st.text != format(*value) {
				st.text = format(*value)
			}
		}

		cur := stepBase()
		for _, b := range []struct {
			key, glyph, tip string
			delta           float64
		}{
			{"dec", "−", m.NumberDecrease(), -step},
			{"inc", "+", m.NumberIncrease(), step},
		} {
			off := rowDisabled || (b.delta < 0 && cur <= lo) || (b.delta > 0 && cur >= hi)
			btn := Disable(ui.Button(c.Key(b.key), b.glyph), off).
				Padding(t.Space(1), t.Space(2)).Label(b.tip).TextColor(t.Text)
			if !off && btn.Clicked() {
				set(stepBase() + b.delta)
			}
		}
	})
	return changed
}

// ValueSelect is a choice at the end of a row: what is chosen in the
// accent beside a pair of arrows, opening the options.
func ValueSelect(c *ui.Context, selected *string, options []string) ui.Element {
	tok := Tokens(c)
	sel := ui.SelectBase(c, selected)
	tr := Pointer(sel.Trigger).Padding(theme.Space(1), theme.Space(1), theme.Space(1), theme.Space(2)).Gap(theme.Space(0.5)).Radius(theme.RadiusSmall).AlignItems(ui.Center)
	switch {
	case tr.Pressed():
		tr.Background(tok.Press)
	case tr.Hovered():
		tr.Background(tok.Hover)
	}
	Ink(c, tr).Children(func() {
		ui.Text(c, *selected).FontSize(theme.Body).TextColor(tok.Accent).SingleLine().MaxWidth(300)
		ui.Icon(c, icons.UpDown.SVG).Size(18, 18).TextColor(tok.Accent).Shrink(0)
	})
	selectPopup(c, tok, sel, *selected, options)
	return sel.Trigger
}

// selectPopup lists the options of sel, the one chosen checked.
func selectPopup(c *ui.Context, tok theme.Tokens, sel ui.SelectParts[string], cur string, options []string) {
	sel.Popup(func(panel ui.Element) {
		panel.Padding(theme.Space(1.5)).MinWidth(180).Radius(theme.RadiusCard).Background(tok.Inset).Border(1, tok.GlassEdge).MaxHeight(MenuHeight)
		tok.Lift.On(panel)
		GutterScroll(c, ui.Scroll(c).MaxHeight(MenuHeight)).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for _, option := range options {
					c.Key(option)
					item := Disable(sel.Item(option), false).Padding(theme.Space(1.5), theme.Space(2.5)).Gap(theme.Space(3)).Radius(theme.RadiusSmall).AlignItems(ui.Center)
					if item.Highlighted() {
						item.Background(tok.Press)
					}
					item.Children(func() {
						ui.Text(c, option).FontSize(theme.Body).TextColor(tok.Text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
						if option == cur {
							ui.Icon(c, icons.Check.SVG).Size(16, 16).Shrink(0).TextColor(tok.Accent)
						}
					})
				}
			})
		})
	})
}

// Switch turns *on on and off: a wide knob on a capsule in the accent
// while on.
func Switch(c *ui.Context, on *bool) ui.Element {
	tok := Tokens(c)
	sw := ui.SwitchBase(c, on).Size(switchW, switchH).Shrink(0).Radius(switchH / 2)
	look := accents.Load()
	wavy := look != nil && look.Knob != nil
	const in = (switchH - knobH) / 2
	wide := float32(knobW)
	if wavy {
		wide = knobH
	}
	way := switchW - wide - 2*in // from off to on
	lo, hi := float32(in), in+wide
	if *on {
		lo, hi = lo+way, hi+way
	}
	d := dropTo(sw, *on, lo, hi, dropAhead, dropBehind).within(in, switchW-in)
	roll := ((d.lo+d.hi)/2 - in - wide/2) / way
	pos := max(0, min(1, roll))
	off := ui.Hex("#D9D9DE")
	if tok.Dark {
		off = ui.Hex("#48484C")
	}
	sw.Background(Mix(off, tok.Accent, float64(pos)))
	fill := look.fill(c, sw)
	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		if fill != nil && pos > 0 {
			fill(p, r, switchH/2, pos)
		}
		h := knobH * d.thin(wide)
		knob := ui.Rect{X: r.X + d.lo, Y: r.Y + (r.H-h)/2, W: d.hi - d.lo, H: h}
		white := ui.Hex("#FFFFFF")
		if wavy {
			look.Knob(p, knob, roll*math.Pi, white) // it rolls from one side to the other
		} else {
			p.Shadow(knob, h/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.22))
			p.Fill(knob, white, h/2)
		}
	})
	return Disable(sw, false)
}

// SearchField is a panel's search field, as the hosts' one: a magnifier,
// the text and, while it holds any, an IconButton clearing it, as Escape
// does. It returns the text's field.
func SearchField(c *ui.Context, m locales.Messages, tok theme.Tokens, key string, q *string, placeholder string) ui.Element {
	var in ui.Element
	ui.Row(c.Key(key)).FillWidth().Height(30).Padding(0, theme.Space(1), 0, theme.Space(2.5)).Gap(theme.Space(1.5)).AlignItems(ui.Center).
		Radius(theme.RadiusControl).Background(tok.Fill).Children(func() {
		ui.Icon(c, icons.Search.SVG).Size(14, 14).Shrink(0).TextColor(tok.TextMuted)
		in = ui.TextInputBase(c.Key("q"), q).Placeholder(placeholder).Label(placeholder).Grow(1).Shrink(1).MinWidth(40)
		if *q != "" {
			if (IconButton{Icon: icons.ClearText, Label: m.ClearSearch(), Size: Small}).Clicked(c, "clear") || in.Shortcut(0, ui.KeyEscape) {
				*q = ""
				in.Focus()
			}
		} else {
			// as high as with the button, so that the field keeps its size
			ui.Box(c).Size(24, 24).Shrink(0)
		}
	})
	return in
}

// PickState is how a check box shows: unchecked, checked, or mixed for a
// group of which some is checked and some not.
type PickState int

const (
	PickNone PickState = iota
	PickFull
	PickSome
)

// PickBox is the check box of a host or group while choosing several,
// toggle told what it is set to: checked from mixed. A toggle changes the
// boxes of the groups above, already built this frame, and those of the
// toolbar: the next frame shows them. MyGo's Checkbox has no mixed look,
// which is drawn as its own: the accent box with a dash.
func PickBox(c *ui.Context, key, label string, state PickState, toggle func(bool)) {
	on := state == PickFull
	if state != PickSome {
		Checkbox(c.Key(key), &on, "").Label(label).Shrink(0)
		if on != (state == PickFull) {
			toggle(on)
			c.Invalidate()
		}
		return
	}
	t := c.Theme()
	row := ui.CheckboxBase(c.Key(key), &on).Label(label).Mixed().FocusRing(false)
	row.Children(func() {
		ui.Box(c).Size(t.Space(4), t.Space(4)).Radius(t.Space(1)).Shrink(0).Background(t.Accent).
			DrawOver(func(p *ui.Painter, r ui.Rect) {
				w := r.W / 2
				p.Fill(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + r.H/2 - 1, W: w, H: 2}, t.AccentText, 1)
				if row.FocusVisible() {
					rad := t.Space(1)
					p.FocusRing(r, [4]float32{rad, rad, rad, rad})
				}
			})
	})
	if on {
		toggle(true)
		c.Invalidate()
	}
}

// sideLabelWidth is the width of a SideForm's labels in every language:
// a longer label wraps rather than widening the column and narrowing every
// control beside it.
var sideLabelWidth = theme.Space(30)

type numberInputKey struct{}

type numberInputState struct {
	text    string
	synced  float64
	focused bool
}

// The size of a switch, and of its knob.
const (
	switchW, switchH = 48, 26
	knobW, knobH     = 27, 22
)
