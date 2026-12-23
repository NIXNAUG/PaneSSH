package app

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/settings"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The metrics page: a card for each server, live while the server is
// connected, that opens the server's page.

// metricCardWidth is the least width of a card; the page shows as many
// columns as fit.
const metricCardWidth = 450

// hostView is what the pages show of a server: how it is connected and
// its metrics.
type hostView struct {
	h      assets.Host
	st     session.Status
	known  bool // st says something: the server is, or was asked to be, connected
	up     bool
	rd     session.Reading
	reason string // why there are no metrics, a session.Reason
}

// viewHost gathers what is known of h now.
func (a *App) viewHost(h assets.Host) hostView {
	v := hostView{h: h}
	if w := a.watches[h.ID]; w != nil && w.c != nil {
		v.st, v.known = w.status(), true
	}
	if st, ok := a.hostState(h.ID); ok && (!v.known || st == session.Connected) {
		v.st.State, v.known = st, true
	}
	col, up := a.watchCollector(h.ID)
	v.up = up
	if col != nil && up {
		v.rd, v.reason = col.View()
	}
	return v
}

// connectText says how the server is connected when it has no metrics to
// show, and whether that is a failure.
func (a *App) connectText(m locales.Messages, v hostView, now time.Time) (string, bool) {
	switch {
	case v.up:
		return "", false
	case !v.known || v.st.State == session.Closed:
		return m.ShellTapToConnect(), false
	}
	failed := v.st.State == session.Failed || v.st.State == session.Disconnected
	return a.statusText(m, v.h, v.st, now), failed
}

func (a *App) shellMetricsPage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	if w := a.winState; a.settings.SoleServerOpen && !w.soleShown {
		// Once: back from it is the page.
		w.soleShown = true
		if all := a.store.List(); len(all) == 1 {
			a.shellOpenServer(all[0].ID)
			c.Invalidate()
			return
		}
	}
	// The cards read the collectors, which sample on their own; ask for a
	// frame at the same interval while the page is open.
	c.After(time.Duration(session.MetricsInterval(a.settings.MetricsInterval)) * time.Second)
	a.shellPage(c, "shellmetrics", m.ShellMetrics(), func() {
		hosts := a.metricHosts()
		if len(hosts) == 0 {
			a.shellEmptyHosts(c, m, tok)
			return
		}
		if a.settings.SummaryCards {
			a.summaryCards(c, m, tok, hosts)
		}
		width, _ := c.Size()
		cols := max(int((width-2*theme.Space(5)+theme.Space(3))/(metricCardWidth+theme.Space(3))), 1)
		a.eachGroup(c, m, tok, hosts, func(g hostGroup) {
			grid := ui.Grid(c.Key("cards")).Columns(cols).Gap(theme.Space(3)).FillWidth()
			if len(g.hosts) < cols {
				// Few cards keep their width rather than stretch across.
				grid.MaxWidth(float32(cols)*460 + float32(cols-1)*theme.Space(3))
			}
			grid.Children(func() {
				for _, h := range g.hosts {
					a.shellMetricCard(c, m, tok, h)
				}
			})
		})
	})
}

func (a *App) shellMetricCard(c *ui.Context, m locales.Messages, tok theme.Tokens, h assets.Host) {
	v := a.viewHost(h)
	compact := a.settings.MetricCard == settings.MetricCardCompact
	name := a.shellHostLabel(h)
	tint := hostTint(tok, h)
	b := ui.ButtonBase(c.Key("shell:metric:" + h.ID)).Label(name + " " + a.pv(h.Target())).Column().FillWidth().
		Padding(theme.Space(3)).Gap(theme.Space(2.5)).Radius(theme.RadiusCard).AlignItems(ui.Stretch).Justify(ui.Start).
		Cursor(ui.CursorPointer).Drag(dragHost{h.ID})
	// The card fades from the server's color to the page's.
	b.LinearGradient(ui.LinearGradient{From: kit.Mix(tok.Deep, tint, 0.2), To: tok.Deep, Angle: 115, End: 0.45}).Border(1, tok.GlassEdge)
	if b.Hovered() {
		b.Border(1, tint.Alpha(0.5))
	}
	b.Children(func() {
		if compact {
			a.compactCard(c, m, tok, v, name)
		} else {
			a.fullCard(c, m, tok, v, name)
		}
	})
	a.ContextMenu(b, func() []kit.MenuEntry { return a.shellHostEntries(m, h) })
	if b.Clicked() {
		a.shellOpenServer(h.ID)
		c.Invalidate()
	}
}

// fmtTemp is a temperature of celsius degrees in the unit the settings
// choose, with digits after the point.
func (a *App) fmtTemp(celsius float64, digits int) string {
	if a.settings.TempUnit == settings.TempFahrenheit {
		return strconv.FormatFloat(celsius*9/5+32, 'f', digits, 64) + "°F"
	}
	return strconv.FormatFloat(celsius, 'f', digits, 64) + "°C"
}

// tempText is the temperature a card shows: the CPU's, else the GPU's.
func (a *App) tempText(rd session.Reading) (string, bool) {
	if rd.TempOK {
		return a.fmtTemp(rd.Temp, 1), true
	}
	for _, g := range rd.GPUs {
		if g.TempOK {
			return a.fmtTemp(float64(g.Temp), 0), true
		}
	}
	return "", false
}

// latency is the round trip to server id, as the connection its metrics
// are read on, or a terminal on it, last measured it.
func (a *App) latency(id string) (time.Duration, bool) {
	if w := a.watches[id]; w != nil && w.c != nil && w.c.s != nil {
		if d, ok := w.c.s.Latency(); ok {
			return d, true
		}
	}
	if cn := a.shellTerminalConn(id); cn != nil && cn.s != nil {
		return cn.s.Latency()
	}
	return 0, false
}

// metricHosts are the servers of the metrics page: those not connected
// after the others, unless the settings leave them in place.
func (a *App) metricHosts() []assets.Host {
	hosts := a.shellHosts()
	if a.settings.OfflineInPlace {
		return hosts
	}
	up := map[string]bool{}
	for _, h := range hosts {
		_, ok := a.watchCollector(h.ID)
		up[h.ID] = ok
	}
	slices.SortStableFunc(hosts, func(x, y assets.Host) int {
		switch {
		case up[x.ID] == up[y.ID]:
			return 0
		case up[x.ID]:
			return -1
		}
		return 1
	})
	return hosts
}

// summaryCards are all the servers together: how many are up, the load of
// their CPUs, and their memory and GPUs used of what they have.
func (a *App) summaryCards(c *ui.Context, m locales.Messages, tok theme.Tokens, hosts []assets.Host) {
	var up, jobs int
	var cores, busy, memUsed, memTotal, gpus, gpuBusy, vramUsed, vramTotal float64
	for _, h := range hosts {
		v := a.viewHost(h)
		if !v.up {
			continue
		}
		up++
		rd := v.rd
		if rd.CPUOK {
			n := float64(max(rd.CPUCount, 1))
			cores += n
			busy += n * rd.CPU / 100
		}
		if rd.MemOK {
			memUsed += float64(rd.MemUsedKB) * 1024
			memTotal += float64(rd.MemTotalKB) * 1024
		}
		for _, g := range rd.GPUs {
			gpus++
			if g.UtilOK {
				gpuBusy += float64(g.Util) / 100
			}
			if g.MemOK {
				vramUsed += float64(g.MemUsed) * (1 << 20)
				vramTotal += float64(g.MemTotal) * (1 << 20)
			}
		}
		if w := a.watches[h.ID]; w != nil {
			for _, s := range w.info.Sessions {
				if !s.Idle() {
					jobs++
				}
			}
		}
	}
	card := func(ic *icons.Icon, tint int, label, value, sub string, share float64) {
		ui.Row(c.Key("sum:"+label)).Grow(1).Shrink(1).Basis(190).MinWidth(170).Padding(theme.Space(3), theme.Space(3.5)).Gap(theme.Space(3)).AlignItems(ui.Center).
			Radius(theme.RadiusCard).Background(tok.Inset).Children(func() {
			kit.TintTile(c, ic, tok.TintAt(tint), 34)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(theme.Space(1)).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Baseline).Gap(theme.Space(2)).Children(func() {
					ui.Text(c, label).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine().Grow(1).Shrink(1).MinWidth(0)
					ui.Text(c, value).FontSize(theme.Title3).FontWeight(700).SingleLine()
				})
				if share >= 0 {
					kit.ThinBar(c, share, kit.GaugeColor(tok, share*100, true), 5).FillWidth()
				}
				if sub != "" {
					ui.Text(c, sub).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
				}
			})
		})
	}
	of := func(x, y float64) float64 {
		if y <= 0 {
			return 0
		}
		return x / y
	}
	ui.Row(c.Key("summary")).Wrap().Gap(theme.Space(2.5)).FillWidth().AlignItems(ui.Stretch).Margin(0, 0, theme.Space(3), 0).Children(func() {
		card(icons.Host, 0, m.MetricSummaryUp(), fmt.Sprintf("%d / %d", up, len(hosts)), "", -1)
		card(icons.CPU, 7, "CPU", fmtPct(of(busy, cores)*100), m.CpuCores(int(cores)), of(busy, cores))
		card(icons.Memory, 3, m.MemorySection(), fmtPct(of(memUsed, memTotal)*100), a.fmtBytes(memUsed)+" / "+a.fmtBytes(memTotal), of(memUsed, memTotal))
		if gpus > 0 {
			card(icons.GPU, 1, fmt.Sprintf("GPU ×%d", int(gpus)), fmtPct(gpuBusy/gpus*100), m.ShellVRAM()+" "+a.fmtBytes(vramUsed)+" / "+a.fmtBytes(vramTotal), of(vramUsed, vramTotal))
		}
		if jobs > 0 {
			card(icons.Tmux, 2, m.MetricSummaryJobs(), strconv.Itoa(jobs), "", -1)
		}
	})
}

// diskOf is the volume a card shows: the root's.
func diskOf(rd session.Reading) (session.VolUse, bool) {
	if v, ok := rootVol(rd.Vols); ok {
		return v, true
	}
	if len(rd.Vols) > 0 {
		return rd.Vols[0], true
	}
	return session.VolUse{}, false
}

// gauge is what a ring shows.
type gauge struct {
	label, sub string
	pct        float64
	ok         bool
	// calm keeps the color of a normal reading however full it is: a busy
	// GPU is what a training wants.
	calm bool
}

func (g gauge) color(tok theme.Tokens) ui.Color {
	if g.calm {
		return kit.GaugeColor(tok, 0, g.ok)
	}
	return kit.GaugeColor(tok, g.pct, g.ok)
}

func (g gauge) text() string {
	if !g.ok {
		return "—"
	}
	return fmtPct(g.pct)
}

// cardGauges are the rings of a card: the CPU or its load, the memory or
// the swap, as chosen, the GPUs of a server that has some, and the disk.
func (a *App) cardGauges(m locales.Messages, rd session.Reading) []gauge {
	cpu := gauge{label: "CPU", pct: rd.CPU, ok: rd.CPUOK}
	if a.settings.CardLoad {
		cpu.label = m.ShellLoad()
		cpu.pct, cpu.ok = loadPct(rd)
	}
	if rd.CPUCount > 0 {
		cpu.sub = m.CpuCores(rd.CPUCount)
	}
	mem := gauge{label: m.MemorySection(), pct: rd.MemPct, ok: rd.MemOK}
	total := rd.MemTotalKB
	if a.settings.CardSwap {
		mem.label, mem.pct, mem.ok, total = "Swap", rd.SwapPct, rd.SwapOK, rd.SwapTotalKB
	}
	if mem.ok {
		mem.sub = a.fmtBytes(float64(total) * 1024)
	}
	disk := gauge{label: m.DisksSection()}
	if v, ok := diskOf(rd); ok {
		disk.pct, disk.ok, disk.sub = v.Pct, true, a.fmtBytes(float64(v.TotalKB)*1024)
	}
	if len(rd.GPUs) == 0 {
		return []gauge{cpu, mem, disk}
	}
	return []gauge{cpu, mem, gpuGauge(rd.GPUs), disk}
}

// gpuGauge is the load of all the GPUs together, their average, over the
// memory used of what they have.
func gpuGauge(gpus []session.GPU) gauge {
	g := gauge{label: "GPU", calm: true}
	if len(gpus) > 1 {
		g.label = fmt.Sprintf("GPU ×%d", len(gpus))
	}
	var loads, load, used, total int64
	for _, u := range gpus {
		if u.UtilOK {
			loads++
			load += u.Util
		}
		if u.MemOK {
			used += u.MemUsed
			total += u.MemTotal
		}
	}
	if loads > 0 {
		g.pct, g.ok = float64(load)/float64(loads), true
	}
	if total > 0 {
		g.sub = fmt.Sprintf("%.1f/%.0f G", float64(used)/1024, float64(total)/1024)
	}
	return g
}

// fullCard is the card with tiles: the server's name, system, temperature
// and uptime over its rings and the curves of its network and disks.
func (a *App) fullCard(c *ui.Context, m locales.Messages, tok theme.Tokens, v hostView, name string) {
	rd := v.rd
	ui.Row(c.Key("head")).Gap(theme.Space(2.5)).AlignItems(ui.Center).FillWidth().Children(func() {
		tint := hostTint(tok, v.h)
		ui.Box(c).Size(40, 40).Shrink(0).Radius(20).Background(tint.Alpha(0.25)).Border(1, tint.Alpha(0.35)).Center().Children(func() {
			ui.Box(c).Size(28, 28).Radius(14).Background(tint).Center().Children(func() {
				if ic, text := hostIcon(v.h); ic != nil {
					ui.Icon(c, ic.SVG).Size(18, 18).TextColor(ui.Hex("#FFFFFF"))
				} else {
					ui.Text(c, text).FontSize(theme.Footnote).SingleLine()
				}
			})
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c.Key("name")).Gap(theme.Space(1.5)).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, name).FontSize(theme.Body).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				favoriteMark(c, tok, v.h)
			})
			ui.Row(c).Gap(theme.Space(1.5)).AlignItems(ui.Center).MinWidth(0).Children(func() {
				text, failed := a.connectText(m, v, c.Now())
				col := tok.TextMuted
				if v.known {
					kit.Dot(c, stateColor(tok, v.st.State))
				}
				if v.up {
					text = rd.OSName
					if text == "" {
						text = a.pv(v.h.Target())
					}
				} else if failed {
					col = tok.Danger
				}
				ui.Text(c, text).FontSize(theme.Caption).TextColor(col).SingleLine().Shrink(1).MinWidth(0)
			})
		})
		if v.up {
			ui.Column(c.Key("facts")).AlignItems(ui.End).Gap(2).Shrink(0).Children(func() {
				if t, ok := a.tempText(rd); ok {
					temperature(c, tok, t)
				}
				if rd.Uptime > 0 {
					ui.Text(c, m.ShellUptime(fmtUptime(rd.Uptime))).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
				}
				a.latencyText(c, m, tok, v)
			})
		}
		ui.Box(c.Key("go")).Size(22, 22).Shrink(0).Radius(11).Background(tok.Fill).Center().Children(func() {
			ui.Icon(c, icons.Submenu.SVG).Size(16, 16).TextColor(tok.TextMuted)
		})
	})
	gs := a.cardGauges(m, rd)
	ui.Row(c.Key("tiles")).Gap(theme.Space(2)).FillWidth().Height(132).AlignItems(ui.Stretch).Children(func() {
		for i, g := range gs {
			a.gaugeTile(c, m, tok, i, len(gs), g)
		}
		ui.Column(c.Key("rates")).Grow(1.9).Shrink(1).Basis(0).MinWidth(0).Gap(theme.Space(2)).Children(func() {
			h := a.rates(v.h.ID, rd, c.Now())
			a.rateTile(c, tok, m.NetworkSection(), rd.NetDown, rd.NetUp, rd.NetOK, h.down, h.up)
			a.rateTile(c, tok, "I/O", rd.DiskRead, rd.DiskWrite, rd.DiskIOOK, h.read, h.write)
		})
	})
	if len(rd.GPUs) == 1 {
		a.vramLine(c, m, tok, rd.GPUs[0]) // its load is a ring
	} else {
		for i, g := range rd.GPUs {
			a.gpuLine(c, tok, i, g)
		}
	}
	a.metricsReasonLine(c, m, tok, v)
}

// metricsReasonLine says why a connected server shows no metrics.
func (a *App) metricsReasonLine(c *ui.Context, m locales.Messages, tok theme.Tokens, v hostView) {
	text := ""
	switch {
	case !v.up:
	case !a.metricsWanted(v.h):
		text = m.ShellMetricsOff()
	case v.reason != "":
		text = m.MetricsUnavailable()
		if why := metricsReason(m, v.reason); why != "" {
			text = m.MetricsUnavailableReason(text, why)
		}
	}
	if text != "" {
		ui.Text(c.Key("reason"), text).FontSize(theme.Caption).TextColor(tok.TextMuted)
	}
}

// latencyText is the round trip to a connected server, when the settings
// show it: green while a terminal on it feels quick.
func (a *App) latencyText(c *ui.Context, m locales.Messages, tok theme.Tokens, v hostView) {
	if !a.settings.ShowLatency || !v.up {
		return
	}
	d, ok := a.latency(v.h.ID)
	if !ok {
		return
	}
	col := tok.Success
	switch {
	case d > 250*time.Millisecond:
		col = tok.Danger
	case d > 100*time.Millisecond:
		col = tok.Warning
	}
	ui.Row(c.Key("latency")).Gap(3).AlignItems(ui.Center).Shrink(0).Label(m.MetricLatency()).Children(func() {
		ui.Icon(c, icons.Gauge.SVG).Size(13, 13).TextColor(col)
		ui.Text(c, fmt.Sprintf("%d ms", max(d.Milliseconds(), 1))).FontSize(theme.Caption).FontWeight(600).TextColor(col).SingleLine()
	})
}

func temperature(c *ui.Context, tok theme.Tokens, text string) {
	ui.Row(c.Key("temp")).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Icon(c, icons.Temperature.SVG).Size(16, 16).TextColor(tok.Warning)
		ui.Text(c, text).FontSize(theme.Footnote).FontWeight(600).TextColor(tok.Warning).SingleLine()
	})
}

// gaugeTile is ring i of the n of a card, in its tile. The first two
// switch what they show at a click on their corner.
func (a *App) gaugeTile(c *ui.Context, m locales.Messages, tok theme.Tokens, i, n int, g gauge) {
	size, width := float32(64), float32(7)
	if n > 3 {
		size, width = 56, 6
	}
	ui.Column(c.Key(fmt.Sprintf("gauge:%d", i))).Grow(1).Shrink(1).Basis(0).MinWidth(0).Padding(theme.Space(1.5), theme.Space(1)).
		Radius(theme.RadiusControl).Background(tok.Tile).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Text(c, g.label).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
		kit.Ring(c, size, width, theme.Footnote, g.pct, g.ok, g.color(tok), g.text())
		sub := g.sub
		if sub == "" {
			sub = " "
		}
		ui.Text(c, sub).FontSize(theme.Caption).SingleLine()
		if i > 1 {
			return
		}
		label := m.ShellSwitchGauge()
		sw := ui.ButtonBase(c.Key("switch")).Label(label).Tooltip(label).Absolute().Top(3).Right(3).Size(18, 18).Radius(9).Center().Cursor(ui.CursorPointer)
		fg := tok.TextMuted.Alpha(0.7)
		if sw.Hovered() {
			sw.Background(tok.Press)
			fg = tok.Text
		}
		sw.Children(func() { ui.Icon(c, icons.Forward.SVG).Size(12, 12).TextColor(fg) })
		if sw.Clicked() {
			a.shellSet(func(s *settings.Settings) {
				if i == 0 {
					s.CardLoad = !s.CardLoad
				} else {
					s.CardSwap = !s.CardSwap
				}
			})
		}
	})
}

// rateTile is two rates, in and out, with their recent curves.
func (a *App) rateTile(c *ui.Context, tok theme.Tokens, title string, in, out float64, ok bool, ins, outs []float64) {
	ui.Row(c.Key("rate:"+title)).Grow(1).Shrink(1).Basis(0).MinHeight(0).FillWidth().Padding(theme.Space(1.5), theme.Space(2)).Gap(theme.Space(2)).
		Radius(theme.RadiusControl).Background(tok.Tile).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Shrink(0).Width(74).Justify(ui.Center).Gap(0).Children(func() {
			ui.Text(c, title).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
			line := func(key string, ic *icons.Icon, col ui.Color, v float64) {
				ui.Row(c.Key(key)).Gap(3).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, ic.SVG).Size(11, 11).Shrink(0).TextColor(col)
					text := "—"
					if ok {
						text = a.fmtBytes(v) + "/s"
					}
					ui.Text(c, text).FontSize(11).FontWeight(600).SingleLine()
				})
			}
			line("in", icons.Received, tok.Success, in)
			line("out", icons.Sent, tok.Accent, out)
		})
		kit.Curves(c, ins, outs, tok.Success, tok.Accent)
	})
}

// cardLine is a line under the rings of a card: a name, a bar of share
// in col with its percentage, and facts, the last in the color of a
// temperature.
func (a *App) cardLine(c *ui.Context, tok theme.Tokens, key, name string, pct float64, ok bool, col ui.Color, mem string, g session.GPU) {
	ui.Row(c.Key(key)).Height(30).Shrink(0).FillWidth().Padding(0, theme.Space(2.5)).Gap(theme.Space(2.5)).AlignItems(ui.Center).
		Radius(theme.RadiusControl).Background(tok.Tile).Children(func() {
		ui.Icon(c, icons.GPU.SVG).Size(15, 15).Shrink(0).TextColor(tok.TextMuted)
		ui.Text(c, name).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(0)
		text := "—"
		if ok {
			text = fmtPct(pct)
		} else {
			pct = 0
		}
		kit.ThinBar(c, pct/100, col, 5).Grow(1).MinWidth(20)
		ui.Text(c, text).FontSize(theme.Caption).FontWeight(700).TextColor(col).SingleLine().Shrink(0)
		if mem != "" {
			ui.Text(c, mem).FontSize(theme.Caption).SingleLine().Shrink(0)
		}
		if g.TempOK {
			ui.Text(c, a.fmtTemp(float64(g.Temp), 0)).FontSize(theme.Caption).FontWeight(600).TextColor(tok.Warning).SingleLine().Shrink(0)
		}
	})
}

// gpuMem is the memory of g used and in all, and its percentage.
func gpuMem(g session.GPU) (text string, pct float64) {
	if !g.MemOK {
		return "", 0
	}
	if g.MemTotal > 0 {
		pct = float64(g.MemUsed) / float64(g.MemTotal) * 100
	}
	return fmt.Sprintf("%.1f / %.1f G", float64(g.MemUsed)/1024, float64(g.MemTotal)/1024), pct
}

// vramLine is the memory of a server's one GPU, and its temperature.
func (a *App) vramLine(c *ui.Context, m locales.Messages, tok theme.Tokens, g session.GPU) {
	mem, pct := gpuMem(g)
	a.cardLine(c, tok, "vram", m.ShellVRAM(), pct, g.MemOK, kit.GaugeColor(tok, pct, g.MemOK), mem, g)
}

// gpuLine is GPU i of the several of a server: its load, memory and
// temperature.
func (a *App) gpuLine(c *ui.Context, tok theme.Tokens, i int, g session.GPU) {
	mem, _ := gpuMem(g)
	a.cardLine(c, tok, fmt.Sprintf("gpu:%d", i), fmt.Sprintf("GPU %d", i), float64(g.Util), g.UtilOK, kit.GaugeColor(tok, 0, g.UtilOK), mem, g)
}

// compactCard is the card on one line of rings, with the totals of its
// network and disks beside their rates.
func (a *App) compactCard(c *ui.Context, m locales.Messages, tok theme.Tokens, v hostView, name string) {
	rd := v.rd
	ui.Row(c.Key("head")).Gap(theme.Space(2)).AlignItems(ui.Center).FillWidth().Children(func() {
		hostGlyph(c, tok, v.h, 20)
		ui.Text(c, name).FontSize(theme.Body).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
		favoriteMark(c, tok, v.h)
		if v.known {
			kit.Dot(c, stateColor(tok, v.st.State))
		}
		ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Justify(ui.End).Children(func() {
			if text, failed := a.connectText(m, v, c.Now()); text != "" {
				col := tok.TextMuted
				if failed {
					col = tok.Danger
				}
				ui.Text(c, text).FontSize(theme.Caption).TextColor(col).SingleLine().Shrink(1).MinWidth(0)
			}
		})
		if t, ok := a.tempText(rd); ok {
			temperature(c, tok, t)
		}
		a.latencyText(c, m, tok, v)
		if rd.Uptime > 0 {
			ui.Row(c.Key("up")).Height(24).Padding(0, theme.Space(2)).Gap(theme.Space(1)).Radius(theme.Capsule).AlignItems(ui.Center).Background(tok.Fill).Shrink(0).Children(func() {
				part := func(ic *icons.Icon, s string) {
					ui.Icon(c, ic.SVG).Size(12, 12).TextColor(tok.TextMuted)
					ui.Text(c, s).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
				}
				part(icons.Disconnect, fmtUptime(rd.Uptime))
				if rd.LoadOK {
					part(icons.Monitor, fmt.Sprintf("%.1f", rd.Load1))
				}
			})
		}
	})
	ui.Box(c.Key("line")).FillWidth().Height(1).Shrink(0).Background(tok.Line)
	ui.Row(c.Key("cols")).FillWidth().Gap(theme.Space(1)).AlignItems(ui.Stretch).Children(func() {
		col := func(key string, grow float32, fn func()) {
			ui.Column(c.Key(key)).Grow(grow).Shrink(1).Basis(0).MinWidth(0).Gap(theme.Space(1)).AlignItems(ui.Center).Children(fn)
		}
		for i, g := range a.cardGauges(m, rd) {
			col(fmt.Sprintf("g%d", i), 1, func() {
				ui.Text(c, g.label).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
				kit.Ring(c, 46, 5, 11, g.pct, g.ok, g.color(tok), g.text())
				sub := g.sub
				if sub == "" {
					sub = " "
				}
				ui.Text(c, sub).FontSize(theme.Footnote).SingleLine()
			})
		}
		rate := func(title string, up, upTotal, down, downTotal float64, ok bool) {
			col(title, 1.15, func() {
				ui.Text(c, title).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
				line := func(key string, ic *icons.Icon, hue ui.Color, v, total float64) {
					now, all := "—", " "
					if ok {
						now, all = a.fmtBytes(v), a.fmtBytes(total)
					}
					ui.Row(c.Key(key)).Gap(2).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, ic.SVG).Size(12, 12).TextColor(hue)
						ui.Text(c, now).FontSize(theme.Caption).SingleLine()
					})
					ui.Text(c.Key(key+"t"), all).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
				}
				line("up", icons.Sent, tok.Accent, up, upTotal)
				line("down", icons.Received, tok.Success, down, downTotal)
			})
		}
		rate(m.NetworkSection(), rd.NetUp, float64(rd.NetUpTotal), rd.NetDown, float64(rd.NetDownTotal), rd.NetOK)
		rate("I/O", rd.DiskWrite, float64(rd.DiskWriteTotal), rd.DiskRead, float64(rd.DiskReadTotal), rd.DiskIOOK)
	})
	a.metricsReasonLine(c, m, tok, v)
}

// hostGlyph is a server's icon in white on a disc of its color.
func hostGlyph(c *ui.Context, tok theme.Tokens, h assets.Host, size float32) {
	ui.Box(c.Key("hostglyph")).Size(size, size).Shrink(0).Radius(size / 2).Background(hostTint(tok, h)).Center().Children(func() {
		if ic, text := hostIcon(h); ic != nil {
			ui.Icon(c, ic.SVG).Size(size*0.66, size*0.66).TextColor(ui.Hex("#FFFFFF"))
		} else {
			ui.Text(c, text).FontSize(size * 0.6).SingleLine()
		}
	})
}

func (a *App) shellEmptyHosts(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	searching := a.winState.shellSearch != "" && len(a.store.List()) > 0
	ui.Column(c.Key("shell:empty")).FillWidth().Gap(theme.Space(3)).Padding(theme.Space(12), theme.Space(6)).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icons.Host.SVG).Size(48, 48).TextColor(tok.TextMuted)
		if searching {
			ui.Text(c, m.ShellNoMatch()).FontSize(theme.Body).TextColor(tok.TextMuted)
			return
		}
		ui.Text(c, m.ShellNoHosts()).FontSize(theme.Body).TextColor(tok.TextMuted).Wrap().TextAlign(ui.Center)
		ui.Row(c).Gap(theme.Space(2)).Children(func() {
			if kit.Pill(c, m.ShellAdd(), true, false, false) {
				a.editHost(nil)
			}
			if kit.Pill(c, m.ImportSSHConfig(), false, false, false) {
				a.OpenImport(m, "")
			}
		})
	})
}
