package app

import (
	"math/rand/v2"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The New Year edition: a greeting over the metrics until the user closes
// it, and light that flows over it, over the page chosen in the top bar and
// around the assistant's input while it works. Nothing moves over a
// terminal. The light is a theme of its own (skins.go), and the
// greeting shows in the themes that have a card for it.

// newYear is the year greeted.
const newYear = 2027

// newYearUntil is when the greeting is over, closed or not: after the
// Lantern Festival.
var newYearUntil = time.Date(newYear, time.March, 1, 0, 0, 0, 0, time.Local)

// newYearOn reports whether the theme and the time are for greeting at all.
func (a *App) newYearOn(now time.Time) bool {
	return a.skin().greeting != nil && now.Before(newYearUntil)
}

func (a *App) newYearShows(now time.Time) bool {
	return a.newYearOn(now) && a.settings.NewYearSeen < newYear
}

// newYearCard greets the user, at the top of the metrics page.
func (a *App) newYearCard(c *ui.Context, m locales.Messages) {
	if !a.newYearShows(c.Now()) {
		return
	}
	// The shadow keeps the words readable where the light is bright.
	white, shade := ui.Hex("#FFFFFF"), ui.RGBA(0x2A, 0x0A, 0x5E, 0.55)
	card := ui.Row(c.Key("newyear")).FillWidth().Shrink(0).Padding(theme.Space(4), theme.Space(3), theme.Space(4), theme.Space(5)).
		Margin(0, 0, theme.Space(3), 0).Gap(theme.Space(3)).AlignItems(ui.Center).Radius(kit.GroupRadius)
	a.skin().greeting(c, card, kit.GroupRadius).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, m.NewYearTitle(strconv.Itoa(newYear))).FontSize(theme.Title2).FontWeight(700).TextColor(white).TextShadow(0, 1, 5, shade)
			ui.Text(c, m.NewYearWish()).FontSize(theme.Footnote).TextColor(white).TextShadow(0, 1, 4, shade)
		})
		b := ui.ButtonBase(c.Key("newyear:close")).Label(m.Close()).Size(28, 28).Shrink(0).Radius(theme.Capsule).Center().
			Cursor(ui.CursorPointer).Background(ui.RGBA(0, 0, 0, 0.18))
		if b.Hovered() {
			b.Background(ui.RGBA(0, 0, 0, 0.30))
		}
		b.Children(func() { ui.Icon(c, icons.Close.SVG).Size(16, 16).TextColor(white) })
		if b.Clicked() {
			a.shellSet(func(s *settings.Settings) { s.NewYearSeen = newYear })
			c.Invalidate()
		}
	})
}

const (
	wishFirst   = 8 * time.Second // after the app starts
	wishLasts   = 7 * time.Second
	wishFades   = 0.35            // seconds
	wishSoonest = 6 * time.Minute // from one wish to the next, at least,
	wishSpread  = 9 * time.Minute // and as much more as chance has it
	countsDown  = 10 * time.Second
)

// newYearAt is midnight, which is counted down to.
var newYearAt = time.Date(newYear, time.January, 1, 0, 0, 0, 0, time.Local)

// newYearShow is what pops up now and then: a wish at the bottom of the
// window.
type newYearShow struct {
	next, since time.Time
	wish        int // the one shown, from 1; 0 is midnight's
	showing     bool
	rung        bool // midnight was greeted
}

func newYearWishes(m locales.Messages) []string {
	return []string{m.NewYearWish1(), m.NewYearWish2(), m.NewYearWish3(), m.NewYearWish4(), m.NewYearWish5(), m.NewYearWish6()}
}

// newYearView pops up the wishes, over any page but a terminal and only in
// the window in use, and counts down to midnight. The pointer goes through.
func (a *App) newYearView(c *ui.Context, m locales.Messages) {
	s, now := &a.newYear, c.Now()
	if !a.newYearOn(now) || a.settings.NewYearQuiet || a.p.Phone {
		*s = newYearShow{}
		return
	}
	if !c.WindowActive() || a.terminalShown() {
		return
	}
	if s.next.IsZero() {
		s.next = now.Add(wishFirst)
	}
	wishes, text := newYearWishes(m), ""
	left := newYearAt.Sub(now)
	switch {
	case left > 0 && left <= countsDown:
		s.showing = false
		text = strconv.Itoa(int((left + time.Second - 1) / time.Second))
		c.After(left - (left-1)/time.Second*time.Second)
	case left <= 0 && left > -wishLasts && !s.rung:
		s.rung, s.showing, s.wish, s.since = true, true, 0, now
	case !s.showing && !now.Before(s.next):
		was := s.wish
		for s.wish == was || s.wish == 0 {
			s.wish = 1 + rand.IntN(len(wishes))
		}
		s.showing, s.since = true, now
	}
	if left > countsDown {
		c.After(left - countsDown)
	}
	age := now.Sub(s.since)
	if s.showing && age >= wishLasts {
		s.showing = false
		s.next = now.Add(wishSoonest + rand.N(wishSpread))
	}
	shown := float32(1)
	if s.showing {
		text = m.NewYearTitle(strconv.Itoa(newYear))
		if s.wish > 0 {
			text = wishes[s.wish-1]
		}
		t := min(age.Seconds(), (wishLasts-age).Seconds()) / wishFades
		if t < 1 {
			shown = float32(t * t * (3 - 2*t))
			c.AnimationFrame()
		}
		c.After(max(wishLasts-age-time.Duration(wishFades*float64(time.Second)), 0))
	} else if text == "" {
		c.After(max(s.next.Sub(now), time.Second))
	}
	if text == "" {
		return
	}
	w, h := c.Size()
	white, shade := ui.Hex("#FFFFFF"), ui.RGBA(0x2A, 0x0A, 0x5E, 0.55)
	ui.Overlay(c, func() {
		ui.Row(c.Key("newyear:wish")).Absolute().Left(0).Top(h - 92).Width(w).Height(60).PassThrough().Center().Children(func() {
			pill := ui.Row(c.Key("pill")).Height(48).MaxWidth(w-theme.Space(10)).Padding(0, theme.Space(6)).Radius(24).AlignItems(ui.Center).
				PassThrough().Opacity(shown).Translate(0, (1-shown)*24)
			a.skin().greeting(c, pill, 24).Children(func() {
				ui.Text(c, text).FontSize(theme.Title3).FontWeight(700).TextColor(white).TextShadow(0, 1, 5, shade).SingleLine().Shrink(1).MinWidth(0)
			})
		})
	})
}
