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
	if v.up {
		c.After(time.Duration(session.MetricsInterval(a.settings.MetricsInterval)) * time.Second)
	}
	shellPageWith(c, "shellserver:"+h.ID, func() {
		hostBadge(c, tok, h, 48, v.st.State, v.known)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, a.shellHostLabel(h)).FontSize(theme.Large - 4).FontWeight(700).SingleLine()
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
		ui.Column(c).Gap(theme.Space(3)).FillWidth().Children(func() {
			if !v.up {
				a.serverOffline(c, m, tok, v)
				return
			}
			a.serverGauges(c, m, tok, v)
			a.metricsReasonLine(c, m, tok, v)
			a.serverSessions(c, m, tok, h, w)
			a.serverTerminals(c, m, tok, h)
		})
	})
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
		ui.Text(c, text).FontSize(theme.Body).TextColor(tok.TextMuted).TextAlign(ui.Center).MaxWidth(560)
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
		pct := 0.0
		if g.MemTotal > 0 {
			pct = float64(g.MemUsed) / float64(g.MemTotal) * 100
		}
		add(fmt.Sprintf("vram%d", i), vram, fmtPct(pct), fmt.Sprintf("%.1f / %.1f G", float64(g.MemUsed)/1024, float64(g.MemTotal)/1024), pct, g.MemOK, kit.GaugeColor(tok, pct, g.MemOK))
	}
	if d, ok := diskOf(rd); ok {
		add("disk", m.DisksSection(), fmtPct(d.Pct), a.fmtBytes(float64(d.UsedKB)*1024)+" / "+a.fmtBytes(float64(d.TotalKB)*1024), d.Pct, true, kit.GaugeColor(tok, d.Pct, true))
	}
	ui.Row(c.Key("gauges")).Wrap().Gap(theme.Space(2.5)).FillWidth().AlignItems(ui.Stretch).Children(func() {
		for _, g := range cells {
			ui.Column(c.Key(g.key)).Grow(1).Shrink(1).Basis(150).MinWidth(130).Padding(theme.Space(3), theme.Space(3.5)).Gap(theme.Space(2)).
				Radius(theme.RadiusCard).Background(tok.Inset).Children(func() {
				ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, g.label).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine().Grow(1).Shrink(1).MinWidth(0)
					ui.Text(c, g.value).FontSize(theme.Title3).FontWeight(700).SingleLine()
				})
				kit.ThinBar(c, g.share, g.col, 5).FillWidth()
				sub := g.sub
				if sub == "" {
					sub = " "
				}
				ui.Text(c, sub).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
			})
		}
	})
}

// serverSessions are the tmux sessions of the server, each a card.
func (a *App) serverSessions(c *ui.Context, m locales.Messages, tok theme.Tokens, h assets.Host, w *hostWatch) {
	ui.Row(c.Key("tmuxhead")).Height(36).Shrink(0).Padding(0, theme.Space(1), 0, theme.Space(2)).Gap(theme.Space(2)).AlignItems(ui.Center).FillWidth().Margin(theme.Space(1), 0, 0, 0).Children(func() {
		ui.Icon(c, icons.Tmux.SVG).Size(18, 18).Shrink(0).TextColor(tok.Success)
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
	width, _ := c.Size()
	cols := max(int((width-2*theme.Space(5)+theme.Space(3))/(sessionCardWidth+theme.Space(3))), 1)
	cols = min(cols, max(len(w.info.Sessions), 1))
	ui.Grid(c.Key("tmuxgrid")).Columns(cols).Gap(theme.Space(3)).FillWidth().Children(func() {
		for _, s := range runningFirst(w.info.Sessions) {
			run, has := w.runs[s.ID]
			a.sessionCard(c, m, tok, h, s, run, has)
		}
	})
}

// sessionCard is a tmux session: what it runs, how far it is, and the end
// of its screen.
func (a *App) sessionCard(c *ui.Context, m locales.Messages, tok theme.Tokens, h assets.Host, s session.TmuxSession, run runprogress.Progress, has bool) {
	open := a.tmuxPane(h.ID, s) != nil
	name := a.pv(s.Name)
	b := ui.ButtonBase(c.Key("tmuxcard:"+s.ID)).Label(m.ShellAttach()+" "+name).Column().FillWidth().Padding(theme.Space(3)).Gap(theme.Space(2.5)).
		Radius(kit.GroupRadius).Background(tok.Inset).Border(1, tok.Inset).AlignItems(ui.Stretch).Justify(ui.Start).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Border(1, tok.Accent.Alpha(0.6))
	}
	b.Children(func() {
		ui.Row(c.Key("head")).Gap(theme.Space(2)).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, name).FontSize(theme.Title3).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
			if s.Idle() {
				kit.TintBadge(c, "state", nil, tok.TextMuted, m.ShellIdle())
			} else {
				kit.TintBadge(c, "state", icons.Resume, tok.Success, s.Command)
			}
			if open {
				kit.TintBadge(c, "open", nil, tok.Accent, m.ShellOpened())
			}
			ui.Spacer(c)
			if (kit.IconButton{Icon: icons.Rename, Label: m.TmuxRename(), Size: kit.Small}).Clicked(c, "rename") {
				a.shellTmuxForm(h.ID, &s)
			}
			if (kit.IconButton{Icon: icons.Delete, Label: m.TmuxKill(), Danger: true, Size: kit.Small}).Clicked(c, "kill") {
				a.killAsk, a.killHost, a.killID = true, h.ID, s.ID
			}
		})
		if has {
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
		a.sessionPreview(c, tok, s.Screen)
		ui.Row(c.Key("foot")).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
			parts := []string{m.TmuxWindowCount(s.Windows)}
			if s.Attached > 0 {
				parts = append(parts, m.TmuxAttachedCount(s.Attached))
			}
			if s.Path != "" {
				parts = append(parts, a.pv(s.Path))
			}
			ui.Text(c, strings.Join(parts, " · ")).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			if s.Idle() && !s.Activity.IsZero() {
				d := max(c.Now().Sub(s.Activity), 0)
				ui.Text(c, m.TmuxActiveAgo(fmtDur(m, d))).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(0)
			}
		})
	})
	a.ContextMenu(b, func() []kit.MenuEntry { return a.tmuxEntries(m, h.ID, s) })
	if b.Clicked() {
		a.openTmux(h.ID, s)
		a.winState.shellHost = h.ID
		c.Invalidate()
	}
}

// sessionPreview is the end of a session's screen, in the terminal's font
// and colors, always previewLines tall.
func (a *App) sessionPreview(c *ui.Context, tok theme.Tokens, screen []string) {
	if n := len(screen) - previewLines; n > 0 {
		screen = screen[n:]
	}
	pal := tok.Terminal
	fam := a.termFamily()
	ui.Column(c.Key("screen")).FillWidth().Height(previewLines*previewLine+theme.Space(4)).Shrink(0).Padding(theme.Space(2), theme.Space(3)).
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

// serverTerminals are the terminals open on the server that are in none
// of its tmux sessions.
func (a *App) serverTerminals(c *ui.Context, m locales.Messages, tok theme.Tokens, h assets.Host) {
	var rows []liveSession
	for _, s := range a.liveSessions(h.ID) {
		if s.s == nil {
			rows = append(rows, s)
		}
	}
	if len(rows) == 0 {
		return
	}
	a.sectionHead(c, m, tok, "terms", m.ShellOpenTerminals(), icons.Terminal, tok.Accent, len(rows), nil)
	for _, s := range rows {
		a.liveRow(c, m, tok, s)
	}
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
