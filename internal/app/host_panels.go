package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The panes beside a terminal that tell of its server: the monitor, a card
// each for the system, the GPUs, CPU, memory, network, disks and who is
// logged in, and the server's details.

// panelCard is a card of a panel: its tile, its title and a muted note at
// the end, over what fn builds.
func panelCard(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, tint ui.Color, title, note string, fn func()) {
	ui.Column(c.Key(key)).FillWidth().Shrink(0).Radius(kit.GroupRadius).Background(tok.Inset).Padding(theme.Space(3.5)).Gap(theme.Space(3)).Children(func() {
		ui.Row(c).Gap(theme.Space(2.5)).AlignItems(ui.Center).FillWidth().Children(func() {
			kit.TintTile(c, ic, tint, 24)
			ui.Text(c, title).FontSize(theme.Body).FontWeight(600).Grow(1).Shrink(1).SingleLine()
			if note != "" {
				ui.Text(c, note).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
			}
		})
		fn()
	})
}

// fact is a muted label over its value, a cell of a card's grid.
func fact(c *ui.Context, tok theme.Tokens, label, value string) {
	ui.Column(c).Gap(2).Grow(1).Basis(0).Shrink(1).MinWidth(0).Children(func() {
		ui.Text(c, label).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
		ui.Text(c, value).FontSize(theme.Footnote).SingleLine()
	})
}

// facts lays out label, value pairs two to a row; an odd last pair takes
// the whole row, for a long value.
func facts(c *ui.Context, tok theme.Tokens, kv ...string) {
	ui.Column(c).Gap(theme.Space(2.5)).FillWidth().Children(func() {
		for i := 0; i+1 < len(kv); i += 4 {
			ui.Row(c).Gap(theme.Space(3)).FillWidth().Children(func() {
				fact(c, tok, kv[i], kv[i+1])
				if i+3 < len(kv) {
					fact(c, tok, kv[i+2], kv[i+3])
				}
			})
		}
	})
}

// meterRow is a gauge as a bar: its name and percentage over it, and what
// is used of how much under it.
func meterRow(c *ui.Context, tok theme.Tokens, g gauge) {
	ui.Column(c).Gap(theme.Space(1.5)).FillWidth().Children(func() {
		col := g.color(tok)
		ui.Row(c).Gap(theme.Space(2)).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, g.label).FontSize(theme.Footnote).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			ui.Text(c, g.text()).FontSize(theme.Footnote).FontWeight(600).TextColor(col).SingleLine()
		})
		kit.ThinBar(c, g.draw(tok, 0), 6).FillWidth()
		if g.sub != "" {
			ui.Text(c, g.sub).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
		}
	})
}

// panelRow is a row on a wash: a name over a muted detail, and what fn
// builds at its end.
func panelRow(c *ui.Context, tok theme.Tokens, name, detail string, fn func()) {
	ui.Row(c).Gap(theme.Space(2)).FillWidth().Padding(theme.Space(1.5), theme.Space(2.5)).Radius(theme.RadiusControl).Background(tok.Fill).
		AlignItems(ui.Center).Children(func() {
		ui.Column(c).Gap(1).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, name).FontSize(theme.Footnote).SingleLine()
			if detail != "" {
				ui.Text(c, detail).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
			}
		})
		fn()
	})
}

// monitorConn is the terminal whose server the monitor reads: the focused
// pane when it is one, else a terminal of its tab on its server.
func (a *App) monitorConn(cn *conn) *conn {
	if cn == nil {
		return nil
	}
	if cn.kind == layout.Terminal && cn.s != nil {
		return cn
	}
	if t := a.ws.ActiveTab(); t != nil {
		for _, p := range t.Panes() {
			if o := a.conns[p.Item.ID]; o != nil && o.kind == layout.Terminal && o.s != nil && o.host.ID == cn.host.ID {
				return o
			}
		}
	}
	return nil
}

// monitorPanel is the focused pane's server as its metrics read.
func (a *App) monitorPanel(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	cn := a.focused()
	if cn == nil {
		panelNote(c, tok, m.InspectorEmpty())
		return
	}
	h := a.liveHost(cn.host)
	if isLocal(h.ID) {
		panelNote(c, tok, m.MonitorLocal())
		return
	}
	tc := a.monitorConn(cn)
	col, connected := a.watchCollector(h.ID)
	if tc != nil && tc.s.Status().State == session.Connected {
		connected = true
		if own := a.metricsCollector(tc); own != nil {
			col = own
		}
	}
	var rd session.Reading
	reason := ""
	if col != nil {
		rd, reason = col.View()
	}
	a.systemCard(c, m, tok, h, tc, connected, rd)
	action := func(note, more, label string, do func()) {
		ui.Column(c.Key("why")).Gap(theme.Space(2)).AlignItems(ui.Start).Children(func() {
			panelNote(c, tok, note)
			if more != "" {
				panelNote(c, tok, more)
			}
			if kit.Pill(c, label, false, false, false) {
				do()
			}
		})
	}
	switch {
	case !a.metricsWanted(h):
		action(m.MonitorOff(), "", m.OpenSettings(), func() { a.openSettings(prefMonitoring) })
		return
	case !connected:
		panelNote(c, tok, m.MonitorNotConnected())
		return
	case reason != "":
		why := metricsReason(m, reason)
		if why == "" {
			why = m.MetricsUnavailable()
		}
		action(why, metricsDetail(m, col.Detail()), m.MetricsRetry(), func() { a.retryMetrics(col) })
		return
	case !rd.CPUOK && !rd.MemOK && !rd.NetOK && len(rd.Vols) == 0:
		ui.Row(c.Key("wait")).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			panelNote(c, tok, m.MonitorWaiting())
		})
		return
	}
	if len(rd.GPUs) > 0 {
		a.gpuCard(c, m, tok, rd)
	}
	a.cpuCard(c, m, tok, rd)
	a.memCard(c, m, tok, rd)
	a.netCard(c, m, tok, rd)
	a.diskCard(c, m, tok, rd)
	if rd.LoginsOK {
		a.loginCard(c, m, tok, rd)
	}
}

func (a *App) systemCard(c *ui.Context, m locales.Messages, tok theme.Tokens, h assets.Host, tc *conn, connected bool, rd session.Reading) {
	panelCard(c, tok, "sys", icons.Host, hostTint(tok, h), a.shellHostLabel(h), "", func() {
		dash := m.MetricsDash()
		osName, lat, up := dash, dash, dash
		if rd.OSName != "" {
			osName = rd.OSName
		} else if rd.OS != "" {
			osName = rd.OS
		}
		if connected {
			d, ok := a.latency(h.ID)
			lat = latencyValue(m, d, ok)
			if tc != nil && !tc.up.IsZero() {
				d := c.Now().Sub(tc.up)
				up = fmtDur(m, d)
				tickDur(c, d)
			}
		}
		kv := []string{m.SysOS(), osName, m.SysLatency(), lat, m.SysConnectedFor(), up}
		// A BSD release already names its kernel.
		if rd.Kernel != "" && !strings.Contains(osName, rd.Kernel) {
			kv = append(kv, m.SysKernel(), rd.Kernel)
		}
		facts(c, tok, append(kv, m.SysAddress(), a.pv(h.Target()))...)
	})
}

func (a *App) cpuCard(c *ui.Context, m locales.Messages, tok theme.Tokens, rd session.Reading) {
	note := ""
	if n := len(rd.Cores); n > 0 && rd.CPUCount > n {
		note = m.CpuCoresShown(strconv.Itoa(n), strconv.Itoa(rd.CPUCount))
	} else if n > 0 {
		note = m.CpuCores(n)
	}
	panelCard(c, tok, "cpu", icons.CPU, tok.TintAt(0), "CPU", note, func() {
		meterRow(c, tok, gauge{label: m.CpuUsage(), pct: rd.CPU, ok: rd.CPUOK})
		if len(rd.Cores) > 0 {
			// One bar per core, filled from the bottom; past 32 cores they
			// split into up to eight lower rows so each bar keeps some
			// width.
			lines := min(8, (len(rd.Cores)+31)/32)
			per := (len(rd.Cores) + lines - 1) / lines
			h := max(12, 32-8*float32(lines-1))
			ui.Column(c.Key("cores")).FillWidth().Gap(4).Children(func() {
				for l := range lines {
					ui.Row(c).Height(h).FillWidth().Gap(2).Children(func() {
						for i := l * per; i < min((l+1)*per, len(rd.Cores)); i++ {
							coreBar(c, m, tok, i, rd.Cores[i])
						}
					})
				}
			})
		}
		load := m.MetricsDash()
		if rd.LoadOK {
			load = fmtLoad(rd.Load1) + "  " + fmtLoad(rd.Load5) + "  " + fmtLoad(rd.Load15)
		}
		ui.Row(c).Gap(theme.Space(2)).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, m.LoadAverage()).FontSize(theme.Caption).TextColor(tok.TextMuted).Grow(1).Shrink(1).SingleLine()
			ui.Text(c, load).FontSize(theme.Footnote).SingleLine()
		})
	})
}

// coreBar is core i's bar in the CPU card, filled from the bottom.
func coreBar(c *ui.Context, m locales.Messages, tok theme.Tokens, i int, core session.Core) {
	p := m.MetricsDash()
	if core.OK {
		p = fmtPct(core.Pct)
	}
	tip := m.MetricsCore(strconv.Itoa(i), p)
	ui.Column(c).Grow(1).Basis(0).MinWidth(2).FillHeight().Radius(2).Background(tok.Fill).Clip().Justify(ui.End).
		Label(tip).Tooltip(tip).Children(func() {
		if core.OK && core.Pct > 0 {
			ui.Box(c).FillWidth().HeightPercent(float32(min(core.Pct, 100))).Background(kit.GaugeColor(tok, core.Pct, true))
		}
	})
}

func (a *App) memCard(c *ui.Context, m locales.Messages, tok theme.Tokens, rd session.Reading) {
	panelCard(c, tok, "mem", icons.Memory, tok.TintAt(3), m.MemorySection(), "", func() {
		if !rd.MemOK {
			panelNote(c, tok, m.NoData())
			return
		}
		of := func(used, total uint64) string {
			return a.fmtBytes(float64(used)*1024) + " / " + a.fmtBytes(float64(total)*1024)
		}
		meterRow(c, tok, gauge{label: m.MemRAM(), sub: of(rd.MemUsedKB, rd.MemTotalKB), pct: rd.MemPct, ok: true})
		if rd.SwapTotalKB > 0 {
			meterRow(c, tok, gauge{label: m.MemSwap(), sub: of(rd.SwapUsedKB, rd.SwapTotalKB), pct: rd.SwapPct, ok: true})
		}
	})
}

func (a *App) netCard(c *ui.Context, m locales.Messages, tok theme.Tokens, rd session.Reading) {
	panelCard(c, tok, "net", icons.Network, tok.TintAt(2), m.NetworkSection(), "", func() {
		if len(rd.NICs) == 0 {
			panelNote(c, tok, m.NoData())
			return
		}
		in, out := kit.RateColors(tok)
		ui.Column(c).Gap(theme.Space(1)).FillWidth().Children(func() {
			for _, n := range rd.NICs {
				up, down := m.MetricsDash(), m.MetricsDash()
				if n.OK {
					up, down = fmtRate(n.Up), fmtRate(n.Down)
				}
				panelRow(c, tok, n.Name, "", func() {
					for _, r := range []struct {
						ic   *icons.Icon
						col  ui.Color
						text string
					}{{icons.Sent, out, up}, {icons.Received, in, down}} {
						ui.Row(c).Gap(2).Shrink(0).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, r.ic.SVG).Size(12, 12).TextColor(r.col)
							ui.Text(c, r.text).FontSize(theme.Footnote).TextColor(r.col).SingleLine()
						})
					}
				})
			}
		})
	})
}

func (a *App) diskCard(c *ui.Context, m locales.Messages, tok theme.Tokens, rd session.Reading) {
	panelCard(c, tok, "disk", icons.Disk, tok.TintAt(1), m.DisksSection(), "", func() {
		if len(rd.Vols) == 0 {
			panelNote(c, tok, m.NoData())
			return
		}
		for _, v := range rd.Vols {
			meterRow(c, tok, gauge{label: v.Mount, sub: a.fmtBytes(float64(v.UsedKB)*1024) + " / " + a.fmtBytes(float64(v.TotalKB)*1024), pct: v.Pct, ok: true})
		}
	})
}

// gpuCard is the GPUs: how busy each is and its memory, then the processes
// holding memory of them.
func (a *App) gpuCard(c *ui.Context, m locales.Messages, tok theme.Tokens, rd session.Reading) {
	panelCard(c, tok, "gpu", icons.GPU, tok.TintAt(4), "GPU", m.CountOf(len(rd.GPUs)), func() {
		for i, g := range rd.GPUs {
			name := "GPU " + strconv.Itoa(i)
			if g.TempOK {
				name += " · " + a.fmtTemp(float64(g.Temp), 0)
			}
			meterRow(c, tok, gauge{label: name, pct: float64(g.Util), ok: g.UtilOK, calm: true})
			if mem, pct := gpuMem(g); mem != "" {
				meterRow(c, tok, gauge{label: vramName(m, g), sub: mem, pct: pct, ok: true})
			}
		}
		if !rd.GPUProcsOK {
			return
		}
		if rd.GPUProcCount == 0 {
			panelNote(c, tok, m.GpuProcsNone())
			return
		}
		ui.Text(c, m.GpuProcesses(rd.GPUProcCount)).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
		ui.Column(c).Gap(theme.Space(1)).FillWidth().Children(func() {
			for _, p := range rd.GPUProcs {
				name, mem := m.MetricsDash(), m.MetricsDash()
				if p.Name != "" {
					name = p.Name
				}
				if p.MemOK {
					mem = fmtKB(uint64(p.MemMiB) * 1024)
				}
				meta := fmt.Sprintf("PID %d", p.PID)
				if p.GPU >= 0 {
					meta = "GPU " + strconv.Itoa(p.GPU) + " · " + meta
				}
				panelRow(c, tok, name, meta, func() {
					ui.Text(c, mem).FontSize(theme.Footnote).FontWeight(600).SingleLine().Shrink(0)
				})
			}
		})
	})
}

// loginCard is who is logged in on the server: each session's user and
// line, where it came from and since when, as the server says.
func (a *App) loginCard(c *ui.Context, m locales.Messages, tok theme.Tokens, rd session.Reading) {
	panelCard(c, tok, "logins", icons.Logins, tok.TintAt(5), m.LoginSection(), m.CountOf(rd.LoginCount), func() {
		if len(rd.Logins) == 0 {
			panelNote(c, tok, m.LoginsNone())
			return
		}
		ui.Column(c).Gap(theme.Space(1)).FillWidth().Children(func() {
			for _, l := range rd.Logins {
				var detail []string
				if l.From != "" {
					detail = append(detail, a.pv(l.From))
				}
				if l.When != "" {
					detail = append(detail, l.When)
				}
				panelRow(c, tok, a.pv(l.User), strings.Join(detail, " · "), func() {
					ui.Text(c, l.Line).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(0)
				})
			}
		})
	})
}

// authText says how h logs in.
func (a *App) authText(m locales.Messages, h assets.Host) string {
	switch h.Auth {
	case assets.AuthPassword:
		return m.CredKindPassword()
	case assets.AuthKey:
		return m.CredKindKey()
	case assets.AuthAgent:
		return m.AuthAgent()
	case assets.AuthAsk:
		return a.askLabel(m)
	case assets.AuthCredential:
		if cr, ok := a.store.Credential(h.CredentialID); ok {
			return cr.Name
		}
	case assets.AuthNone:
		return m.AuthNone()
	}
	return m.MetricsDash()
}

// hostPanel is the server of the focused pane: who it is, how it is
// reached, and what to do with it.
func (a *App) hostPanel(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	cn := a.focused()
	if cn == nil {
		panelNote(c, tok, m.InspectorEmpty())
		return
	}
	h := a.liveHost(cn.host)
	temp, local := isTemp(h.ID), isLocal(h.ID)
	ui.Column(c.Key("hosthero")).FillWidth().Shrink(0).Radius(kit.GroupRadius).Background(tok.Inset).Padding(theme.Space(3.5)).Gap(theme.Space(3)).Children(func() {
		ui.Row(c).Gap(theme.Space(3)).AlignItems(ui.Center).FillWidth().Children(func() {
			hostAvatar(c, tok, h, 40)
			ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				ui.Row(c).Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.shellHostLabel(h)).FontSize(theme.Title3).FontWeight(600).SingleLine().Shrink(1)
					if temp {
						tempBadge(c, m, tok)
					}
				})
				ui.Text(c, a.pv(h.Target())).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
			})
		})
		if local {
			return
		}
		ui.Row(c.Key("do")).Gap(theme.Space(2)).AlignItems(ui.Center).FillWidth().Wrap().Children(func() {
			if kit.LabelButton(c, tok, "hterm", icons.Terminal, m.Terminal(), false) {
				a.Connect(h.ID, openAt{})
			}
			if kit.LabelButton(c, tok, "hfiles", icons.Folder, m.Sftp(), false) {
				a.OpenFiles(h.ID, openAt{})
			}
			if !temp && kit.LabelButton(c, tok, "hedit", icons.Edit, m.Edit(), false) {
				a.editHost(&h)
			}
		})
	})
	if local {
		return
	}
	or := func(s string) string {
		if s == "" {
			return m.MetricsDash()
		}
		return s
	}
	proxy := m.ProxyNone()
	if px, ok := a.proxyOf(h); ok {
		proxy = px.Name
	}
	var jumps []string
	path, _ := a.store.JumpPath(h.ID)
	for _, j := range path {
		jumps = append(jumps, a.hostLabel(j.ID))
	}
	panes := 0
	for _, o := range a.conns {
		if o.kind != kindWatch && o.host.ID == h.ID {
			panes++
		}
	}
	panelCard(c, tok, "hostinfo", icons.Proxy, tok.TintAt(7), m.ConnectionSection(), "", func() {
		facts(c, tok,
			m.SysAddress(), a.pv(h.Address), m.FieldPort(), strconv.Itoa(h.Port),
			m.FieldUser(), or(h.User), m.FieldAuth(), a.authText(m, h),
			m.FieldProxy(), proxy, m.OpenPanes(), strconv.Itoa(panes),
			m.FieldGroup(), or(h.Group), m.AntiIdle(), a.antiIdleText(m, h),
			m.JumpHosts(), or(strings.Join(jumps, " → ")))
	})
	if h.Note != "" {
		panelCard(c, tok, "hostnote", icons.FileText, tok.TintAt(2), m.FieldNote(), "", func() {
			ui.Text(c, a.pv(h.Note)).FontSize(theme.Footnote).FillWidth()
		})
	}
}
