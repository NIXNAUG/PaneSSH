package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/remote/runprogress"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// A server's page: how it does in a line of gauges, and its tmux sessions
// as cards showing the end of what each has on screen, read again every
// few seconds, so that a training run is followed without attaching to
// it. A click on a card attaches.

// previewLines is how many lines of a session's screen its card shows,
// previewFont their size and previewLine their height.
const (
	previewLines         = 9
	previewFont  float32 = 12
	previewLine  float32 = 18
)

// sessionCardWidth is the least width of a session's card.
const sessionCardWidth = 460

func (a *App) shellServerPage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	h, ok := a.host(a.winState.shellHost)
	if !ok {
		return
	}
	v := a.viewHost(h)
	w := a.watches[h.ID]
	if w != nil {
		a.peekTmux(c, w)
	}
	a.refreshMetrics(c, v)
	shellPageWith(c, "shellserver:"+h.ID, func() {
		hostBadge(c, tok, h, 48, v.st.State, v.known)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, a.shellHostLabel(h)).FontSize(theme.Title1).FontWeight(700).SingleLine()
			parts := []string{a.pv(h.Target())}
			if v.rd.OSName != "" {
				parts = append(parts, v.rd.OSName)
			}
			if v.rd.Uptime > 0 {
				parts = append(parts, m.ShellUptime(fmtUptime(v.rd.Uptime)))
			}
			ui.Text(c, strings.Join(parts, " · ")).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
		})
		if kit.LabelButton(c, tok, "server:terminal", icons.Terminal, m.ShellNewTerminal(), true) {
			a.shellOpenTerminal(h.ID)
			a.winState.shellHost = h.ID
		}
		if kit.LabelButtonAs(c, tok, "server:files", icons.Folder, m.Sftp(), m.OpenFilesHere(), false) {
			a.shellOpenFiles(h.ID)
		}
		a.MenuButton(c, "server:more", kit.IconButton{Icon: icons.More, Label: m.ShellMore()}, func() []kit.MenuEntry {
			return append([]kit.MenuEntry{
				{Icon: icons.Edit, Label: m.EditHost(), Do: func() { a.editHost(&h) }},
				kit.MenuSep}, a.shellHostEntries(m, h)...)
		})
	}, func() {
		ui.Column(c).Gap(theme.Space(3)).FillWidth().Children(func() { a.serverBody(c, m, tok, v, w) })
	})
}

// refreshMetrics asks for a frame as the metrics of v are read again.
func (a *App) refreshMetrics(c *ui.Context, v hostView) {
	if v.up {
		c.After(time.Duration(session.MetricsInterval(a.settings.MetricsInterval)) * time.Second)
	}
}

// serverBody is the server's page under its title: the gauges, the tmux
// sessions and the terminals open on it.
func (a *App) serverBody(c *ui.Context, m locales.Messages, tok theme.Tokens, v hostView, w *hostWatch) {
	h := v.h
	if !v.up {
		a.serverOffline(c, m, tok, v)
		return
	}
	a.serverGauges(c, m, tok, v)
	a.metricsReasonLine(c, m, tok, v)
	live := a.liveSessions(h.ID)
	at := slices.IndexFunc(live, func(s liveSession) bool { return s.s == nil })
	if at < 0 {
		at = len(live)
	}
	a.serverSessions(c, m, tok, h, w, live[:at])
	if live = live[at:]; len(live) > 0 {
		sectionHead(c, "terms", m.ShellOpenTerminals(), icons.Terminal, tok.Accent, len(live))
		a.sessionCards(c, m, tok, live)
	}
}

// serverOffline stands in for the page of a server not connected: what it
// waits for or why it failed, and the way to try again.
func (a *App) serverOffline(c *ui.Context, m locales.Messages, tok theme.Tokens, v hostView) {
	text, failed := a.connectText(m, v, c.Now())
	waiting := v.known && !failed && v.st.State != session.Closed
	ui.Column(c.Key("offline")).FillWidth().Padding(theme.Space(12), theme.Space(6)).Gap(theme.Space(3)).AlignItems(ui.Center).
		Radius(kit.GroupRadius).Background(tok.Inset).Children(func() {
		if waiting {
			ui.Spinner(c)
		} else {
			ic, col := icons.Host, tok.TextMuted
			if failed {
				ic, col = icons.Warning, tok.Danger
			}
			ui.Icon(c, ic.SVG).Size(40, 40).TextColor(col)
			if !failed {
				text = m.ShellNotConnected()
			}
		}
		// As wide as the card, so that a long fingerprint breaks inside it.
		ui.Text(c, text).FontSize(theme.Body).TextColor(tok.TextMuted).TextAlign(ui.Center).FillWidth().MinWidth(0).MaxWidth(560)
		if !waiting && kit.Pill(c, m.ShellConnect(), true, false, false) {
			a.openWatch(v.h.ID)
		}
	})
}

// serverGauges is the server's state in one row: the CPU, the memory, the
// GPUs and the disk.
func (a *App) serverGauges(c *ui.Context, m locales.Messages, tok theme.Tokens, v hostView) {
	rd := v.rd
	type cell struct {
		key, label, value, sub string
		share                  float64
		col                    ui.Color
	}
	cells := []cell{}
	add := func(key, label, value, sub string, pct float64, ok bool, col ui.Color) {
		if !ok {
			value, sub, pct = "—", "", 0
		}
		cells = append(cells, cell{key, label, value, sub, pct / 100, col})
	}
	cpuSub := ""
	if rd.CPUCount > 0 {
		cpuSub = m.CpuCores(rd.CPUCount)
	}
	if rd.TempOK {
		cpuSub = strings.TrimPrefix(cpuSub+" · ", " · ") + a.fmtTemp(rd.Temp, 0)
	}
	add("cpu", "CPU", fmtPct(rd.CPU), cpuSub, rd.CPU, rd.CPUOK, kit.GaugeColor(tok, rd.CPU, rd.CPUOK))
	add("mem", m.MemorySection(), fmtPct(rd.MemPct), a.fmtBytes(float64(rd.MemUsedKB)*1024)+" / "+a.fmtBytes(float64(rd.MemTotalKB)*1024), rd.MemPct, rd.MemOK, kit.GaugeColor(tok, rd.MemPct, rd.MemOK))
	for i, g := range rd.GPUs[:min(len(rd.GPUs), 4)] {
		name, vram := "GPU", m.ShellVRAM()
		if len(rd.GPUs) > 1 {
			name, vram = fmt.Sprintf("GPU %d", i), fmt.Sprintf("%s %d", vram, i)
		}
		sub := ""
		if g.TempOK {
			sub = a.fmtTemp(float64(g.Temp), 0)
		}
		// A busy GPU is what a training wants: no warning color for its load.
		add(fmt.Sprintf("gpu%d", i), name, fmtPct(float64(g.Util)), sub, float64(g.Util), g.UtilOK, tok.Success)
		mem, pct := gpuMem(g)
		switch {
		case g.Shared && mem == "":
			mem = m.VramShared()
		case g.Shared:
			mem += " · " + m.VramShared()
		}
		add(fmt.Sprintf("vram%d", i), vram, fmtPct(pct), mem, pct, g.MemOK, kit.GaugeColor(tok, pct, g.MemOK))
		cells[len(cells)-1].sub = mem
	}
	if d, ok := diskOf(rd); ok {
		add("disk", m.DisksSection(), fmtPct(d.Pct), a.fmtBytes(float64(d.UsedKB)*1024)+" / "+a.fmtBytes(float64(d.TotalKB)*1024), d.Pct, true, kit.GaugeColor(tok, d.Pct, true))
	}
	least := float32(170)
	if a.p.Phone && !phoneWide(c) {
		least = 140 // two beside each other
	}
	ui.Row(c.Key("gauges")).Wrap().Gap(theme.Space(2.5)).FillWidth().AlignItems(ui.Stretch).Children(func() {
		for _, g := range cells {
			ui.Column(c.Key(g.key)).Grow(1).Shrink(1).Basis(least + 10).MinWidth(least).Padding(theme.Space(4)).Gap(theme.Space(2.5)).
				Radius(theme.RadiusCard).Background(tok.Inset).Children(func() {
				ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, g.label).FontSize(theme.Body).FontWeight(600).TextColor(tok.TextMuted).SingleLine().Grow(1).Shrink(1).MinWidth(0)
					ui.Text(c, g.value).FontSize(theme.Title1).FontWeight(700).SingleLine()
				})
				kit.ThinBar(c, g.share, g.col, 8).FillWidth()
				sub := g.sub
				if sub == "" {
					sub = " "
				}
				ui.Text(c, sub).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
			})
		}
	})
}

// serverSessions are the tmux sessions of the server, each a card.
func (a *App) serverSessions(c *ui.Context, m locales.Messages, tok theme.Tokens, h assets.Host, w *hostWatch, live []liveSession) {
	ui.Row(c.Key("tmuxhead")).Height(40).Shrink(0).Padding(0, theme.Space(1), 0, theme.Space(2)).Gap(theme.Space(2)).AlignItems(ui.Center).FillWidth().Margin(theme.Space(1), 0, 0, 0).Children(func() {
		ui.Icon(c, icons.Tmux.SVG).Size(20, 20).Shrink(0).TextColor(tok.Success)
		ui.Text(c, m.TmuxManager()).FontSize(theme.Title3).FontWeight(600).SingleLine()
		if w.connected() && len(w.info.Sessions) > 0 {
			kit.CountBadge(c, tok.Success, len(w.info.Sessions))
		}
		ui.Spacer(c)
		if w.connected() && w.read && kit.LabelButton(c, tok, "tmux:new", icons.Add, m.TmuxNewSession(), false) {
			a.shellTmuxForm(h.ID, nil)
		}
	})
	note := func(text string, busy bool) {
		ui.Row(c.Key("tmuxnote")).FillWidth().Padding(theme.Space(6)).Gap(theme.Space(2)).Center().Radius(kit.GroupRadius).Background(tok.Inset).Children(func() {
			if busy {
				ui.Spinner(c)
			}
			ui.Text(c, text).FontSize(theme.Body).TextColor(tok.TextMuted).Shrink(1)
		})
	}
	switch {
	case !w.connected():
		// A terminal is connected and the watch is not, as after the user
		// disconnected it.
		note(m.ShellNotConnected(), false)
		if kit.Pill(c, m.ShellConnect(), true, false, false) {
			a.openWatch(h.ID)
		}
		return
	case errors.Is(w.err, session.ErrNoTmux):
		note(m.TmuxMissing(), false)
		return
	case w.err != nil && !w.read:
		note(tmuxErrText(m, w.err), false)
		return
	case !w.read:
		note(m.ShellReadingTmux(), true)
		return
	case len(w.info.Sessions) == 0:
		note(m.TmuxNone(), false)
		return
	}
	a.sessionCards(c, m, tok, live)
}

// sessionCards are sessions as cards, as many beside each other as fit.
func (a *App) sessionCards(c *ui.Context, m locales.Messages, tok theme.Tokens, live []liveSession) {
	if len(live) == 0 {
		return
	}
	width, _ := c.Size()
	if a.p.Phone && phoneWide(c) {
		width -= phoneRailWidth
	}
	cols := max(int((width-2*pageEdge(c)+theme.Space(3))/(sessionCardWidth+theme.Space(3))), 1)
	cols = min(cols, len(live))
	ui.Grid(c.Key("sessions")).Columns(cols).Gap(theme.Space(3)).FillWidth().Children(func() {
		for _, s := range live {
			a.sessionCard(c, m, tok, s)
		}
	})
}

// sessionCard is a tmux session or an open terminal: what it runs, how far
// it is, and the end of its screen.
func (a *App) sessionCard(c *ui.Context, m locales.Messages, tok theme.Tokens, s liveSession) {
	name, label := a.pv(a.liveName(s)), m.ShellAttach()
	st := session.Connected
	if s.s == nil {
		label = m.Terminal()
		if s.tab.Title == "" {
			name = s.cn.numbered(name)
		}
		if s.cn.s != nil {
			st = s.cn.s.Status().State
		}
	}
	b := ui.ButtonBase(c.Key("live:"+s.key())).Label(label+" "+name).Column().FillWidth().Padding(theme.Space(3)).Gap(theme.Space(2.5)).
		Radius(kit.GroupRadius).Background(tok.Inset).Border(1, tok.Inset).AlignItems(ui.Stretch).Justify(ui.Start).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Border(1, tok.Accent.Alpha(0.6))
	}
	if s.cn != nil {
		a.drags(b, dragSession{ID: s.cn.id})
	}
	b.Children(func() {
		ui.Row(c.Key("head")).Gap(theme.Space(2)).AlignItems(ui.Center).FillWidth().Children(func() {
			if s.tab != nil {
				if tint, ok := tok.TintNamed(s.tab.Color); ok {
					ui.Box(c.Key("tabcolor")).Size(4, 20).Shrink(0).Radius(2).Background(tint)
				}
			}
			ui.Text(c, name).FontSize(theme.Title3).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
			switch {
			case s.s == nil:
			case s.s.Idle():
				kit.TintBadge(c, "state", nil, tok.TextMuted, m.ShellIdle())
			default:
				kit.TintBadge(c, "state", icons.Resume, tok.Success, s.s.Command)
			}
			switch {
			case s.cn == nil:
			case st == session.Connected:
				kit.TintBadge(c, "open", nil, tok.Accent, m.ShellOpened())
			default:
				kit.TintBadge(c, "open", nil, stateColor(tok, st), a.statusText(m, s.h, s.cn.s.Status(), c.Now()))
			}
			if a.jobDone(s) {
				kit.TintBadge(c, "done", icons.Check, tok.Accent, m.JobDone())
			}
			ui.Spacer(c)
			if a.p.Phone { // one button leaves the name its room
				a.MenuButton(c, "live:more:"+s.key(), kit.IconButton{Icon: icons.More, Label: m.MoreActions()}, func() []kit.MenuEntry { return a.liveEntries(m, s) })
				return
			}
			if s.s == nil {
				if (kit.IconButton{Icon: icons.Rename, Label: m.RenameTab(), Size: kit.Small}).Clicked(c, "rename") {
					a.openTabRename(s.tab)
				}
				if (kit.IconButton{Icon: icons.Close, Label: m.ClosePane(), Danger: true, Size: kit.Small}).Clicked(c, "close") {
					a.closeSoon(s.cn.id)
				}
				return
			}
			if (kit.IconButton{Icon: icons.Rename, Label: m.TmuxRename(), Size: kit.Small}).Clicked(c, "rename") {
				a.shellTmuxForm(s.h.ID, s.s)
			}
			if (kit.IconButton{Icon: icons.Delete, Label: m.TmuxKill(), Danger: true, Size: kit.Small}).Clicked(c, "kill") {
				a.killAsk, a.killHost, a.killID = true, s.h.ID, s.s.ID
			}
		})
		if s.has {
			runLine(c, m, tok, s.run)
		}
		screen, foot, when := []string(nil), a.pv(s.h.Target()), ""
		if s.s != nil {
			screen = s.s.Screen
			parts := []string{m.TmuxWindowCount(s.s.Windows)}
			if s.s.Attached > 0 {
				parts = append(parts, m.TmuxAttachedCount(s.s.Attached))
			}
			if s.s.Path != "" {
				parts = append(parts, a.pv(s.s.Path))
			}
			foot = strings.Join(parts, " · ")
			if s.s.Idle() && !s.s.Activity.IsZero() {
				when = m.TmuxActiveAgo(fmtDur(m, max(c.Now().Sub(s.s.Activity), 0)))
			}
		} else {
			if s.cn.s != nil {
				screen = lastLines(s.cn.s.Term.ScreenText())
			}
			if s.cn.cwd != "" {
				foot += " · " + a.pv(s.cn.cwd)
			}
		}
		a.sessionPreview(c, tok, screen)
		ui.Row(c.Key("foot")).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, foot).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			if when != "" {
				ui.Text(c, when).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(0)
			}
		})
	})
	a.ContextMenu(b, func() []kit.MenuEntry { return a.liveEntries(m, s) })
	if b.Clicked() {
		a.openLive(s)
		c.Invalidate()
	}
}

// runLine is how far a job is: the words, and its bar under them.
func runLine(c *ui.Context, m locales.Messages, tok theme.Tokens, run runprogress.Progress) {
	ui.Column(c.Key("run")).Gap(theme.Space(1.5)).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(theme.Space(3)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, runTitle(m, run)).FontSize(theme.Footnote).FontWeight(600).TextColor(tok.Success).SingleLine()
			if run.Epochs > 0 && run.HasPct {
				ui.Text(c, m.ShellThisEpoch(fmt.Sprintf("%.0f%%", run.Pct))).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
			}
			ui.Spacer(c)
			if run.Rate != "" {
				ui.Text(c, run.Rate).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
			}
			if run.Left != "" {
				ui.Text(c, m.ShellTimeLeft(run.Left)).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
			}
		})
		kit.ThinBar(c, run.Done(), tok.Success, 6).FillWidth()
	})
}

// lastLines are the lines of a terminal's screen without the blank ones at
// its end.
func lastLines(screen string) []string {
	return strings.Split(strings.TrimRight(screen, " \n"), "\n")
}

// sectionHead names a section of the page, with how many it holds.
func sectionHead(c *ui.Context, key, title string, ic *icons.Icon, col ui.Color, n int) {
	ui.Row(c.Key("section:"+key)).Height(40).Shrink(0).Padding(0, theme.Space(2)).Gap(theme.Space(2)).AlignItems(ui.Center).FillWidth().Margin(theme.Space(1), 0, 0, 0).Children(func() {
		ui.Icon(c, ic.SVG).Size(20, 20).Shrink(0).TextColor(col)
		ui.Text(c, title).FontSize(theme.Title3).FontWeight(600).SingleLine()
		kit.CountBadge(c, col, n)
	})
}

// sessionPreview is the end of a session's screen, in the terminal's font
// and colors, at least previewLines tall.
func (a *App) sessionPreview(c *ui.Context, tok theme.Tokens, screen []string) {
	if n := len(screen) - previewLines; n > 0 {
		screen = screen[n:]
	}
	pal := tok.Terminal
	fam := a.termFamily()
	ui.Column(c.Key("screen")).FillWidth().MinHeight(previewLines*previewLine+theme.Space(4)).Grow(1).Shrink(0).Padding(theme.Space(2), theme.Space(3)).
		Radius(theme.RadiusControl).Background(pal.Background).Border(1, tok.Line).Clip().Children(func() {
		for i, line := range screen {
			if line == "" {
				ui.Box(c.Key(i)).Height(previewLine).Shrink(0)
				continue
			}
			t := ui.Text(c.Key(i), a.pv(line)).FontSize(previewFont).FixedLineHeight(previewLine).TextColor(pal.Foreground).PreserveSpaces().NoWrap().Shrink(0)
			if fam != "" {
				t.Font(fam)
			}
		}
	})
}

// runningFirst are the sessions with those running something first, each
// kind in the server's order.
func runningFirst(ss []session.TmuxSession) []session.TmuxSession {
	out := slices.Clone(ss)
	slices.SortStableFunc(out, func(a, b session.TmuxSession) int {
		switch {
		case a.Idle() == b.Idle():
			return 0
		case a.Idle():
			return 1
		}
		return -1
	})
	return out
}
