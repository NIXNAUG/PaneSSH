package app

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
	"panessh/internal/term/termview"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The zoom of a picture: how much larger than its pixels it gets at most,
// or, where it is small, than it shows at first; what a click of a button and
// a notch of the wheel zoom by; and how far a touchpad scrolls to double it.
const (
	pictureMost    = 8
	pictureStep    = 1.5
	pictureNotch   = 1.2
	pictureDoubles = 160
)

// picture is a picture shown whole in its box, which the wheel, a pinch, a
// double click and buttons zoom, and the pointer drags around while it is
// larger than the box.
type picture struct {
	zoom   float32 // times the size it fits its box at, 0 as 1
	x, y   float32 // the middle of the picture from that of the box
	w, h   float32 // the box as drawn last
	bw, bh float32 // the picture's pixels
	held   bool
	px, py float32 // the pointer while held
}

// times is how much larger the picture is than it fits its box.
func (p *picture) times() float32 { return max(p.zoom, 1) }

// fit is the scale the picture fits its box at, no larger than it is.
func (p *picture) fit() float32 {
	if p.w <= 0 || p.h <= 0 || p.bw <= 0 || p.bh <= 0 {
		return 1
	}
	return min(1, p.w/p.bw, p.h/p.bh)
}

// most is the largest zoom.
func (p *picture) most() float32 { return pictureMost / p.fit() }

// zoomBy makes the picture k times as large, keeping what is at x, y from
// the middle of the box where it is.
func (p *picture) zoomBy(k, x, y float32) {
	was := p.times()
	p.zoom = min(max(was*k, 1), p.most())
	k = p.zoom / was
	p.x, p.y = x-(x-p.x)*k, y-(y-p.y)*k
	p.keepIn()
}

// move drags the picture.
func (p *picture) move(dx, dy float32) {
	p.x, p.y = p.x+dx, p.y+dy
	p.keepIn()
}

// keepIn leaves no gap at a side the picture reaches beyond, and centers it
// where it does not.
func (p *picture) keepIn() {
	s := p.fit() * p.times()
	mx, my := max(0, (p.bw*s-p.w)/2), max(0, (p.bh*s-p.h)/2)
	p.x, p.y = min(max(p.x, -mx), mx), min(max(p.y, -my), my)
}

// movable reports whether the picture is larger than its box.
func (p *picture) movable() bool {
	s := p.fit() * p.times()
	return p.bw*s > p.w+0.5 || p.bh*s > p.h+0.5
}

// reset shows the picture whole.
func (p *picture) reset() { p.zoom, p.x, p.y, p.held = 1, 0, 0, false }

// input zooms and drags the picture.
func (p *picture) input(ev ui.InputEvent) bool {
	x, y := ev.X-p.w/2, ev.Y-p.h/2
	switch ev.Kind {
	case ui.InputZoom:
		if ev.Scale <= 0 {
			return false
		}
		p.zoomBy(ev.Scale, x, y)
	case ui.InputScroll:
		zooms := ev.Mods&termview.FontMods() != 0
		switch {
		case ev.Precise && !zooms: // two fingers move it, as they scroll
			p.move(-ev.DX, -ev.DY)
		case ev.Precise && ev.Momentum:
			// The glide after the fingers leave would keep on zooming.
		case ev.Precise:
			p.zoomBy(float32(math.Exp2(float64(-ev.DY/pictureDoubles))), x, y)
		case ev.DY < 0:
			p.zoomBy(pictureNotch, x, y)
		case ev.DY > 0:
			p.zoomBy(1/pictureNotch, x, y)
		}
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		if ev.Clicks == 2 {
			if p.times() > 1 {
				p.reset()
			} else {
				p.zoomBy(max(2, 1/p.fit()), x, y) // its own size, if larger
			}
			return true
		}
		p.held, p.px, p.py = true, ev.X, ev.Y
	case ui.InputPointerMove:
		if !p.held {
			return false
		}
		p.move(ev.X-p.px, ev.Y-p.py)
		p.px, p.py = ev.X, ev.Y
	case ui.InputPointerUp:
		p.held = false
	default:
		return false
	}
	return true
}

// view shows bmp, named name, filling what it is in.
func (p *picture) view(c *ui.Context, bmp *ui.Bitmap, name string) {
	bw, bh := bmp.Size()
	p.bw, p.bh = float32(bw), float32(bh)
	el := ui.Box(c.Key("picture")).Fill().Clip().Role(ui.RoleImage).Label(name).HandleInput(p.input)
	if b := el.Bounds(); b.W <= 0 {
		c.Invalidate() // for the zoom shown, which the box's size tells
	} else {
		p.w, p.h = b.W, b.H
	}
	switch {
	case p.held && p.movable():
		el.Cursor(ui.CursorGrabbing)
	case p.movable():
		el.Cursor(ui.CursorGrab)
	}
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		if p.w != r.W || p.h != r.H {
			p.w, p.h = r.W, r.H
			p.keepIn()
		}
		s := p.fit() * p.times()
		w, h := p.bw*s, p.bh*s
		pt.ImageRegion(bmp, ui.Rect{}, ui.Rect{X: r.X + (r.W-w)/2 + p.x, Y: r.Y + (r.H-h)/2 + p.y, W: w, H: h}, ui.ImageOptions{})
	})
}

// buttons are the zoom of the picture, which a click undoes, between the
// buttons that change it.
func (p *picture) buttons(c *ui.Context, tok theme.Tokens, m locales.Messages) {
	ui.Row(c.Key("picturezoom")).Shrink(0).Gap(2).AlignItems(ui.Center).Children(func() {
		if (kit.IconButton{Icon: icons.ZoomOut, Label: m.PictureZoomOut(), Size: kit.Small, Disabled: p.times() <= 1}).Clicked(c, "zoomout") {
			p.zoomBy(1/pictureStep, 0, 0)
		}
		whole := ui.ButtonBase(c.Key("zoomwhole")).Label(m.PictureWhole()).Tooltip(m.PictureWhole()).Height(28).MinWidth(52).Center().
			Radius(theme.RadiusSmall).Cursor(ui.CursorPointer)
		if whole.Hovered() {
			whole.Background(tok.Hover)
		}
		whole.Children(func() {
			ui.Text(c, strconv.Itoa(int(math.Round(float64(p.fit()*p.times()*100))))+"%").FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
		})
		if whole.Clicked() {
			p.reset()
		}
		if (kit.IconButton{Icon: icons.ZoomIn, Label: m.PictureZoomIn(), Size: kit.Small, Disabled: p.times() >= p.most()}).Clicked(c, "zoomin") {
			p.zoomBy(pictureStep, 0, 0)
		}
	})
}

// shortcuts zoom the picture of a dialog with +, - and 0.
func (p *picture) shortcuts(panel ui.Element) {
	switch {
	case panel.OverlayShortcut(0, ui.KeyEqual), panel.OverlayShortcut(ui.Shift, ui.KeyEqual):
		p.zoomBy(pictureStep, 0, 0)
	case panel.OverlayShortcut(0, ui.KeyMinus):
		p.zoomBy(1/pictureStep, 0, 0)
	case panel.OverlayShortcut(0, ui.Key0):
		p.reset()
	}
}
