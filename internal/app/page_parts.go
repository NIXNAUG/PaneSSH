package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/settings"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
)

// What the dashboard's pages are built of: glass controls in the top bar,
// large titles, grouped cards of rows parted by hairlines, tinted badges,
// and the rings and curves of the metrics.

// shellPage is a page of the dashboard: its large title and a scrolling
// body.
func (a *App) shellPage(c *ui.Context, key, title string, body func()) {
	if a.p.Phone { // its top bar has the title
		shellPageWith(c, key, nil, body)
		return
	}
	shellPageWith(c, key, func() {
		ui.Text(c, title).FontSize(theme.Large).FontWeight(700).SingleLine().Shrink(1).MinWidth(0)
	}, body)
}

// pageEdge is the room at the sides of a page.
func pageEdge(c *ui.Context) float32 {
	if w, _ := c.Size(); w < 600 {
		return theme.Space(3.5)
	}
	return theme.Space(5)
}

// drags makes el drag v, but on a phone, where holding it opens its menu.
func (a *App) drags(el ui.Element, v any) ui.Element {
	if a.p.Phone {
		return el
	}
	return el.Drag(v)
}

// shellPageWith is shellPage with head in the title's row, nil for no row.
func shellPageWith(c *ui.Context, key string, head, body func()) {
	ui.Column(c.Key(key)).Fill().MinHeight(0).Children(func() {
		if head != nil {
			ui.Row(c.Key("shellhead")).FillWidth().Shrink(0).Padding(theme.Space(1), theme.Space(6), theme.Space(3), theme.Space(6)).
				Gap(theme.Space(3)).AlignItems(ui.Center).Children(head)
		}
		ui.Scroll(c.Key("shellscroll")).Grow(1).Shrink(1).MinHeight(0).FillWidth().
			Padding(0, pageEdge(c), theme.Space(6), pageEdge(c)).Children(body)
	})
}

// favoriteMark is the star after the name of a favorite server.
func favoriteMark(c *ui.Context, tok theme.Tokens, h assets.Host) {
	if h.Favorite {
		ui.Icon(c.Key("favorite"), icons.StarOn.SVG).Size(14, 14).Shrink(0).TextColor(tok.Warning)
	}
}

// hostBadge is a server's icon in its color on a wash of it, with how it
// is connected as a dot on the corner when known.
func hostBadge(c *ui.Context, tok theme.Tokens, h assets.Host, size float32, st session.State, known bool) {
	ic, text := hostIcon(h)
	tint := hostTint(tok, h)
	ui.Box(c.Key("hostbadge")).Size(size, size).Shrink(0).Children(func() {
		if ic != nil && kit.OwnTiles() {
			kit.Tile(c, ic, tint, size)
		} else {
			ui.Box(c).Size(size, size).Radius(size*0.26).Background(tint.Alpha(0.2)).Border(1, tint.Alpha(0.16)).Center().Children(func() {
				if ic != nil {
					ui.Icon(c, ic.SVG).Size(size*0.58, size*0.58).TextColor(tint)
					return
				}
				ui.Text(c, text).FontSize(size * 0.5).SingleLine().TextAlign(ui.Center)
			})
		}
		if known {
			ui.Box(c).Absolute().Right(-2).Bottom(-2).Size(11, 11).Radius(5.5).Background(stateColor(tok, st)).Border(2, tok.Inset)
		}
	})
}

func tmuxBadge(c *ui.Context, tok theme.Tokens) {
	kit.TintBadge(c, "tmux", icons.SplitRight, tok.Success, "tmux")
}

// rateHistory is the recent rates of a server, for the curves of its card.
type rateHistory struct {
	down, up, read, write []float64
	at                    time.Time
}

// rateHistoryLen is how many readings a curve shows.
const rateHistoryLen = 30

// rates keeps what rd says of server id's network and disks, once for
// each interval the metrics are read at, and returns the recent ones.
func (a *App) rates(id string, rd session.Reading, now time.Time) *rateHistory {
	if a.rateHist == nil {
		a.rateHist = map[string]*rateHistory{}
	}
	h := a.rateHist[id]
	if h == nil {
		h = &rateHistory{}
		a.rateHist[id] = h
	}
	every := time.Duration(session.MetricsInterval(a.settings.MetricsInterval)) * time.Second
	if !rd.NetOK || now.Sub(h.at) < every-50*time.Millisecond {
		return h
	}
	h.at = now
	add := func(s []float64, v float64) []float64 {
		s = append(s, v)
		if n := len(s) - rateHistoryLen; n > 0 {
			s = append(s[:0], s[n:]...)
		}
		return s
	}
	h.down, h.up = add(h.down, rd.NetDown), add(h.up, rd.NetUp)
	h.read, h.write = add(h.read, rd.DiskRead), add(h.write, rd.DiskWrite)
	return h
}

// fmtBytes is n bytes in the unit that keeps it short: "5.8 G", each 1024
// of the smaller, or 1000 as the settings choose.
func (a *App) fmtBytes(n float64) string {
	units := []string{"B", "K", "M", "G", "T", "P"}
	step := 1024.0
	if a.settings.SizeUnit == settings.SizeDecimal {
		step = 1000
	}
	i := 0
	for n >= 1000 && i < len(units)-1 {
		n /= step
		i++
	}
	if i == 0 || n >= 100 {
		return fmt.Sprintf("%.0f %s", n, units[i])
	}
	return fmt.Sprintf("%.1f %s", n, units[i])
}

// fmtUptime is how long a server has been up, in its two largest units:
// "23h 12m".
func fmtUptime(d time.Duration) string {
	days, hours, mins := int(d.Hours())/24, int(d.Hours())%24, int(d.Minutes())%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}
