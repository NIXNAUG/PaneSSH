package kit

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/theme"
)

// GroupRadius is the corner radius of the dashboard's cards.
const GroupRadius float32 = 18

// BarButton is the diameter of the top bar's round buttons.
const BarButton float32 = 40

// Glass gives el the look of a control floating in the top bar.
func Glass(el ui.Element, tok theme.Tokens) ui.Element {
	return el.Background(tok.Inset).Border(1, tok.GlassEdge)
}

// NavChosen is the fill of the page chosen in the top bar: sunk into the
// bar in the dark, raised on it in the light.
func NavChosen(tok theme.Tokens) ui.Color {
	if tok.Dark {
		return tok.Canvas.Alpha(0.6)
	}
	return tok.Accent.Alpha(0.12)
}

// Tokens are the tokens of the theme in use.
func Tokens(c *ui.Context) theme.Tokens {
	if c.Theme().Dark {
		return theme.DarkTokens()
	}
	return theme.LightTokens()
}

// Tile is a rounded square of tint holding a white icon, like the macOS
// sidebar's colored icons.
func Tile(c *ui.Context, ic *icons.Icon, tint ui.Color, size float32) ui.Element {
	if el, ok := accents.Load().tile(c, ic, tint, size); ok {
		return el
	}
	return ui.Box(c).Size(size, size).Shrink(0).Radius(size * 0.28).Background(tint).Center().Children(func() {
		ui.Icon(c, ic.SVG).Size(size*0.58, size*0.58).TextColor(ui.Hex("#FFFFFF"))
	})
}

// SoftTile is a tile tinted lightly with the icon in the tint, for rows
// that are not chosen.
func SoftTile(c *ui.Context, ic *icons.Icon, tint ui.Color, size float32) ui.Element {
	if OwnTiles() {
		return ui.Box(c).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { softGlowTile(p, r, ic, tint) })
	}
	return ui.Box(c).Size(size, size).Shrink(0).Radius(size * 0.28).Background(tint.Alpha(0.15)).Center().Children(func() {
		ui.Icon(c, ic.SVG).Size(size*0.58, size*0.58).TextColor(tint)
	})
}

// TintTile is a tile of a row: white on its color, lighter at the top.
func TintTile(c *ui.Context, ic *icons.Icon, tint ui.Color, size float32) ui.Element {
	if el, ok := accents.Load().tile(c, ic, tint, size); ok {
		return el
	}
	return ui.Box(c).Size(size, size).Shrink(0).Radius(size * 0.26).
		LinearGradient(ui.LinearGradient{From: Mix(tint, ui.Hex("#FFFFFF"), 0.22), To: tint, Angle: 180}).Center().Children(func() {
		ui.Icon(c, ic.SVG).Size(size*0.62, size*0.62).TextColor(ui.Hex("#FFFFFF"))
	})
}

// Dot is a status dot.
func Dot(c *ui.Context, col ui.Color) ui.Element {
	return ui.Box(c).Size(7, 7).Shrink(0).Radius(3.5).Background(col)
}

// Card is a rounded inset card on the canvas: a group of settings, a
// pane. Its children go in fn.
func Card(c *ui.Context, tok theme.Tokens) ui.Element {
	el := ui.Column(c).Radius(theme.RadiusCard).Background(tok.Inset).Border(1, tok.Line)
	return tok.Card.On(el)
}

// Group is a card of rows parted by hairlines.
func Group(c *ui.Context, tok theme.Tokens, key string, fn func()) ui.Element {
	return ui.Column(c.Key(key)).FillWidth().Shrink(0).Radius(GroupRadius).Background(tok.Inset).Clip().Children(fn)
}

// RowLine is the hairline between two rows of a group, from inset.
func RowLine(c *ui.Context, tok theme.Tokens, key string, inset float32) {
	ui.Row(c.Key("line:"+key)).FillWidth().Height(1).Shrink(0).Padding(0, theme.Space(4), 0, inset).Children(func() {
		ui.Box(c).Grow(1).Height(1).Background(tok.Line)
	})
}

// ListRow is a row of a group, or a card of its own, that opens what it
// shows.
func ListRow(c *ui.Context, tok theme.Tokens, key, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).FillWidth().Shrink(0).MinHeight(68).
		Padding(theme.Space(3), theme.Space(4), theme.Space(3), theme.Space(4.5)).Gap(theme.Space(3.5)).
		AlignItems(ui.Center).Cursor(ui.CursorPointer)
	switch {
	case b.Pressed():
		b.Background(tok.Press)
	case b.Hovered():
		b.Background(tok.Hover)
	}
	return b
}

// RowTexts are the name and the detail of a row; badges follow the name.
func RowTexts(c *ui.Context, tok theme.Tokens, name, detail string, badges func()) {
	ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
		ui.Row(c).Gap(theme.Space(2)).AlignItems(ui.Center).MinWidth(0).Children(func() {
			ui.Text(c, name).FontSize(theme.Title3).FontWeight(500).SingleLine().Shrink(1).MinWidth(0)
			if badges != nil {
				badges()
			}
		})
		if detail != "" {
			ui.Text(c, detail).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
		}
	})
}

// RowName is the name of a row over its note.
func RowName(c *ui.Context, tok theme.Tokens, label, note string) {
	ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
		ui.Text(c, label).FontSize(theme.Body)
		if note != "" {
			ui.Text(c, note).FontSize(theme.Caption).TextColor(tok.TextMuted)
		}
	})
}

// PressRow is a row of a card that takes a click anywhere on it.
func PressRow(c *ui.Context, tok theme.Tokens, key, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).FillWidth().Shrink(0).MinHeight(RowHeight).Padding(theme.Space(2), theme.Space(4)).
		Gap(theme.Space(3)).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
	switch {
	case b.Pressed():
		b.Background(tok.Press)
	case b.Hovered():
		b.Background(tok.Hover)
	}
	return b
}

// Chevron ends a row that opens something.
func Chevron(c *ui.Context, tok theme.Tokens) {
	ui.Icon(c, icons.Submenu.SVG).Size(22, 22).Shrink(0).TextColor(tok.TextMuted.Alpha(0.7))
}

// TintBadge is a small capsule of text on a wash of col.
func TintBadge(c *ui.Context, key string, ic *icons.Icon, col ui.Color, text string) {
	ui.Row(c.Key("badge:"+key)).Shrink(0).Height(22).Padding(0, theme.Space(2)).Gap(theme.Space(1)).Radius(theme.Capsule).
		AlignItems(ui.Center).Background(col.Alpha(0.16)).Children(func() {
		if ic != nil {
			ui.Icon(c, ic.SVG).Size(13, 13).Shrink(0).TextColor(col)
		}
		ui.Text(c, text).FontSize(theme.Caption).FontWeight(600).TextColor(col).SingleLine()
	})
}

// CountBadge is a number on a wash of col.
func CountBadge(c *ui.Context, col ui.Color, n int) {
	ui.Box(c.Key("count")).Shrink(0).MinWidth(24).Height(22).Padding(0, 7).Radius(theme.Capsule).Background(col.Alpha(0.18)).Center().Children(func() {
		ui.Text(c, strconv.Itoa(n)).FontSize(theme.Footnote).FontWeight(600).TextColor(col).SingleLine()
	})
}

// Notice is a rounded banner tinted col with icon ic, for what to know
// before saving.
func Notice(c *ui.Context, key string, ic *icons.Icon, col ui.Color, text string) {
	ui.Row(c.Key(key)).Padding(8, 10).Gap(8).Radius(theme.RadiusControl).Background(col.Alpha(0.12)).
		Border(1, col.Alpha(0.35)).FillWidth().Children(func() {
		ui.Icon(c, ic.SVG).Size(14, 14).Shrink(0).TextColor(col)
		ui.Text(c, text).FontSize(theme.Footnote).Shrink(1)
	})
}

// AccentWash is how much accent fills what is chosen, more in the dark.
func AccentWash(tok theme.Tokens) float32 {
	if tok.Dark {
		return 0.22
	}
	return 0.12
}

// Mix is t of b over a, opaque.
func Mix(a, b ui.Color, t float64) ui.Color {
	ch := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return ui.Color{R: ch(a.R, b.R), G: ch(a.G, b.G), B: ch(a.B, b.B), A: 0xFF}
}

// FootNote is a word on the card above it.
func FootNote(c *ui.Context, tok theme.Tokens, note string) {
	ui.Text(c.Key("footnote:"+note), note).FontSize(theme.Caption).TextColor(tok.TextMuted).Padding(0, theme.Space(4)).FillWidth()
}

// TreeGuide draws the guide of a group beside one of its subgroups or
// hosts: down its whole height, from just under the group's arrow for the
// first, and for the last down to the middle of its first row and into it,
// round at the turn.
func TreeGuide(p *ui.Painter, r ui.Rect, tok theme.Tokens, first, last bool) {
	x := r.X + theme.Space(2) + 7 // under the group's arrow
	top := r.Y - theme.Space(0.5) // across the gap above it
	if first {
		top -= theme.Space(1.5)
	}
	color := tok.TextMuted.Alpha(0.35)
	if !last {
		p.Fill(ui.Rect{X: x - 0.5, Y: top, W: 1, H: r.Y + r.H - top}, color, 0)
		return
	}
	mid := r.Y + min(r.H, TreeRowHeight)/2
	var elbow ui.Path
	elbow.MoveTo(x, top).LineTo(x, mid-theme.RadiusSmall).
		QuadTo(x, mid, x+theme.RadiusSmall, mid).LineTo(r.X+TreeIndent, mid)
	p.StrokePath(&elbow, 1, color)
}

// TreeIndent is how far in from a group its subgroups and hosts sit: past
// its arrow and a step past its folder, so that the level shows.
var TreeIndent = 14 + theme.Space(4)

// TreeRowHeight is the height of a group's header in the sidebar, that
// of a host there, so that the guide meets either at its middle.
const TreeRowHeight = 32

// TitleRoom is the room a pane header keeps for title: as wide as it is,
// up to paneTitleMin.
func TitleRoom(c *ui.Context, title string) float32 {
	w, _ := c.MeasureText(0, ui.Span{Text: title, Size: theme.Footnote, Weight: 600})
	return min(w, paneTitleMin)
}

// paneTitleMin is the narrowest a pane header's title gives way to its
// actions.
const paneTitleMin = 96

const RowHeight float32 = 52

// GutterSplit shares its room between first and second, cards of their
// own, one above the other when stacked: *p is first's percentage. The
// gutter between the cards tells them apart, so the line the user drags
// shows only under the pointer.
func GutterSplit(c *ui.Context, stacked bool, p *float32, first, second func()) ui.Element {
	return gutter(c, first, second, func(first, second func()) {
		if stacked {
			ui.SplitVerticalPercent(c, p, first, second).Fill()
		} else {
			ui.SplitPercent(c, p, first, second).Fill()
		}
	})
}

// GutterSidebar is GutterSplit with first beside second, *w wide whatever the
// room.
func GutterSidebar(c *ui.Context, w *float32, first, second func()) ui.Element {
	return gutter(c, first, second, func(first, second func()) { ui.Split(c, w, first, second).Fill() })
}

// gutter has split part the room between two cards, without its line.
func gutter(c *ui.Context, first, second func(), split func(first, second func())) ui.Element {
	base := c.Theme()
	bare := *base
	bare.Border = ui.Transparent
	side := func(name string, body func()) func() {
		return func() { ui.Themed(c.Key(name), base).Fill().Background(ui.Transparent).Children(body) }
	}
	first, second = side("first", first), side("second", second)
	return ui.Themed(c, &bare).Background(ui.Transparent).Children(func() { split(first, second) })
}
