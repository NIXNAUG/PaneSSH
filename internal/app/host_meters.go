package app

import (
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// barColor is the fill of a meter at pct: the accent, warning above 80%
// and danger above 95%.
func barColor(tok theme.Tokens, pct float64) ui.Color {
	switch {
	case pct > 95:
		return tok.Danger
	case pct > 80:
		return tok.Warning
	}
	return tok.Accent
}

// fmtDur is a duration as the status bar and the monitor show it: the
// two largest units.
func fmtDur(m locales.Messages, d time.Duration) string {
	if d < 0 {
		d = 0
	}
	n := func(v time.Duration) string { return strconv.FormatInt(int64(v), 10) }
	switch {
	case d < time.Minute:
		return m.DurSeconds(n(d / time.Second))
	case d < time.Hour:
		return m.DurMinutes(n(d / time.Minute))
	case d < 24*time.Hour:
		return m.DurHours(n(d/time.Hour), n(d%time.Hour/time.Minute))
	}
	return m.DurDays(n(d/(24*time.Hour)), n(d%(24*time.Hour)/time.Hour))
}

// liveHost is h as saved now, or as the pane opened it when it is gone.
func (a *App) liveHost(h assets.Host) assets.Host {
	if cur, ok := a.host(h.ID); ok {
		return cur
	}
	return h
}

// panelNote is a quiet line in place of a panel's content.
func panelNote(c *ui.Context, tok theme.Tokens, s string) {
	ui.Text(c, s).FontSize(theme.Footnote).TextColor(tok.TextMuted)
}

// tickDur asks for the next frame when a duration since then shown by
// fmtDur next changes.
func tickDur(c *ui.Context, d time.Duration) {
	step := time.Minute
	if d < time.Minute {
		step = time.Second
	}
	c.After(step - d%step + 50*time.Millisecond)
}

// hostToolPanel is the body of tool pane k on the focused pane's server:
// the monitor and the server's details as cards scrolling, the processes
// and the tmux sessions as lists that scroll themselves.
func (a *App) hostToolPanel(c *ui.Context, m locales.Messages, tok theme.Tokens, k layout.Kind) {
	switch k {
	case layout.Usage, layout.Tmux:
		ui.Column(c.Key("panel")).Fill().MinHeight(0).Padding(theme.Space(3)).Gap(theme.Space(2.5)).Children(func() {
			if k == layout.Usage {
				a.usagePanel(c, m, tok)
			} else {
				a.tmuxPanel(c, m, tok)
			}
		})
		return
	}
	kit.FadeScroll(c, ui.Scroll(c.Key("panel")), nil).Fill().MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Padding(theme.Space(3)).Gap(theme.Space(2.5)).Children(func() {
			if k == layout.Monitor {
				a.monitorPanel(c, m, tok)
			} else {
				a.hostPanel(c, m, tok)
			}
		})
	})
}

// promptConns are the connections whose failures may ask for a secret:
// the panes', then the dashboard's watches'.
func (a *App) promptConns() []int {
	var ids []int
	for _, it := range a.ws.Items() {
		ids = append(ids, it.ID)
	}
	var watches []int
	for _, w := range a.watches {
		if w.c != nil {
			watches = append(watches, w.c.id)
		}
	}
	slices.Sort(watches)
	return append(ids, watches...)
}
