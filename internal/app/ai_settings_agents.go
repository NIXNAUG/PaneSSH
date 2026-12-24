package app

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ai/acp"
	"panessh/internal/ai/acp/detect"
	"panessh/internal/ai/brands"
	"panessh/internal/data/settings"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// scanACPAgents finds the ACP agents on this computer; tests replace it.
var scanACPAgents = detect.Scan

// probeACP starts an agent only to read its model and thinking selectors;
// tests replace it.
var probeACP = acp.Probe

// acpProbeTimeout bounds a probe, which may first download the agent's
// adapter.
const acpProbeTimeout = 2 * time.Minute

type acpForm struct {
	// saved is the configuration as the sheet opened; added are the ids
	// of the detected agents kept, customs the commands the user typed.
	saved   []settings.ACPConfig
	added   map[string]bool
	customs []settings.ACPConfig
	// adding shows the fields of a new custom command.
	adding             bool
	command, args, err string
	agents             []detect.Agent
	scanning           bool
	hold               kit.FocusHold
}

func (a *App) openACP() {
	f := &acpForm{saved: slices.Clone(a.settings.AIACPAgents), added: map[string]bool{}}
	for _, cfg := range f.saved {
		if cfg.Agent != "" {
			f.added[cfg.Agent] = true
		} else {
			f.customs = append(f.customs, cfg)
		}
	}
	a.acpForm = f
	a.acpOpen = true
	a.scanACP(f, false)
}

// scanACP detects the agents off the UI thread; refresh reads the login
// shell again.
func (a *App) scanACP(f *acpForm, refresh bool) {
	if f.scanning {
		return
	}
	f.scanning = true
	a.acpWG.Add(1)
	go func() {
		defer a.acpWG.Done()
		agents := scanACPAgents(context.Background(), refresh)
		a.post(func() {
			if a.acpForm != f {
				return
			}
			f.agents, f.scanning = agents, false
			// Nothing configured yet: the first agent that can run is offered.
			if len(f.saved) == 0 && len(f.added) == 0 && len(f.customs) == 0 {
				for _, ag := range agents {
					if !ag.Missing {
						f.added[ag.ID] = true
						break
					}
				}
			}
		})
	}()
}

// addCustom keeps the command typed in the form.
func (f *acpForm) addCustom(m locales.Messages) bool {
	command := strings.TrimSpace(f.command)
	if command == "" || strings.ContainsRune(command, 0) || strings.ContainsRune(f.args, 0) {
		f.err = m.AiACPCommandRequired()
		return false
	}
	var args []string
	if f.args != "" {
		args = strings.Split(strings.ReplaceAll(f.args, "\r\n", "\n"), "\n")
	}
	f.customs = append(f.customs, settings.ACPConfig{Command: command, Args: args})
	f.command, f.args, f.adding, f.err = "", "", false, ""
	return true
}

func (a *App) saveACP(m locales.Messages) bool {
	f := a.acpForm
	if f.adding && strings.TrimSpace(f.command) != "" && !f.addCustom(m) {
		return false
	}
	prev := map[string]settings.ACPConfig{}
	for _, cfg := range f.saved {
		if cfg.Agent != "" {
			if _, ok := prev[cfg.Agent]; !ok {
				prev[cfg.Agent] = cfg
			}
		}
	}
	var list []settings.ACPConfig
	keep := func(id string) {
		cfg, ok := prev[id]
		if ok && cfg.Command != "" {
			list = append(list, cfg)
		}
		delete(prev, id)
	}
	for _, ag := range f.agents {
		if !f.added[ag.ID] {
			delete(prev, ag.ID)
			continue
		}
		if ag.Missing {
			keep(ag.ID)
			continue
		}
		cfg := prev[ag.ID]
		if cfg.ID == "" {
			cfg.ID = ag.ID
		}
		cfg.Agent, cfg.Command, cfg.Args = ag.ID, ag.Command, ag.Args
		list = append(list, cfg)
		delete(prev, ag.ID)
	}
	// An agent kept before that this scan did not find stays as it was.
	for _, cfg := range f.saved {
		if cfg.Agent != "" && f.added[cfg.Agent] {
			keep(cfg.Agent)
		}
	}
	list = append(list, f.customs...)
	s := a.settings
	s.AIACPAgents, s.AIACP = list, nil
	s.Normalize()
	if _, ok := s.ACP(s.AIDefaultAgent); settings.IsACP(s.AIDefaultAgent) && !ok {
		s.AIDefaultAgent = "builtin"
	}
	if err := a.ApplySettings(s); err != nil {
		f.err = m.AiSettingsSaveFailed()
		return false
	}
	// A changed command line may offer other models.
	a.stopACPProbes()
	a.acpOpen = false
	return true
}

// acpName names a configured agent: the detected agent, or the program a
// command the user typed runs.
func acpName(cfg settings.ACPConfig) string {
	if name := detect.Name(cfg.Agent); name != "" {
		return name
	}
	return filepath.Base(cfg.Command)
}

// acpNames are the configured agents' names, told apart by their ids
// where two share a name.
func acpNames(list []settings.ACPConfig) []string {
	count := map[string]int{}
	for _, cfg := range list {
		count[acpName(cfg)]++
	}
	out := make([]string, len(list))
	for i, cfg := range list {
		out[i] = acpName(cfg)
		if count[out[i]] > 1 {
			out[i] += " (" + cfg.ID + ")"
		}
	}
	return out
}

// acpSummary describes the configured ACP agents in a settings row.
func (a *App) acpSummary(m locales.Messages) string {
	if len(a.settings.AIACPAgents) == 0 {
		return m.AiACPConfigNote()
	}
	return strings.Join(acpNames(a.settings.AIACPAgents), ", ")
}

// commandLine shows an executable by its name, then its arguments.
func commandLine(command string, args []string) string {
	return strings.Join(append([]string{filepath.Base(command)}, args...), " ")
}

func (a *App) acpSheet(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	if a.acpForm == nil {
		return
	}
	f := a.acpForm
	kit.Sheet(kit.Modal(c.Key("acpconfig"), &a.acpOpen, func() {
		ui.Column(c).Gap(theme.Space(3)).Width(kit.SheetWidth(c, 480)).Children(func() {
			kit.SheetTitle(c, m.AiACPConfigure())
			ui.Text(c, m.AiACPConfigNote()).FontSize(theme.Footnote).FillWidth().TextColor(tok.TextMuted)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, m.AiACPDetected()).FontSize(theme.Footnote).FontWeight(600).TextColor(tok.TextMuted)
				ui.Spacer(c)
				if (kit.IconButton{Icon: icons.Refresh, Label: m.AiACPDetectAgain(), Disabled: f.scanning, Size: kit.Small}).Clicked(c, "acp:rescan") {
					a.scanACP(f, true)
				}
			})
			kit.Card(c, tok).FillWidth().Padding(theme.Space(1)).Gap(theme.Space(0.5)).Children(func() {
				switch {
				case f.scanning && len(f.agents) == 0:
					ui.Row(c).Padding(theme.Space(2)).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
						ui.Spinner(c).Size(14, 14)
						ui.Text(c, m.AiACPDetecting()).FontSize(theme.Footnote).TextColor(tok.TextMuted)
					})
				case len(f.agents) == 0:
					ui.Text(c, m.AiACPNoneDetected()).FontSize(theme.Footnote).FillWidth().TextColor(tok.TextMuted).Padding(theme.Space(2))
				}
				for _, ag := range f.agents {
					a.acpAgentRow(c, m, tok, f, ag)
				}
			})
			ui.Text(c, m.AiACPCustom()).FontSize(theme.Footnote).FontWeight(600).TextColor(tok.TextMuted)
			if len(f.customs) > 0 {
				kit.Card(c, tok).FillWidth().Padding(theme.Space(1)).Gap(theme.Space(0.5)).Children(func() {
					for i, cfg := range f.customs {
						a.acpCustomRow(c, m, tok, f, i, cfg)
					}
				})
			}
			if f.adding {
				ui.Field(c, m.AiACPCommand(), func() {
					in := kit.TextInput(c.Key("acpcommand"), &f.command).Label(m.AiACPCommand()).AutoFocus()
					f.hold.Apply(c, f, in)
				})
				ui.Field(c, m.AiACPArgs(), func() { kit.TextArea(c.Key("acpargs"), &f.args).Label(m.AiACPArgs()).FillWidth().Height(100) })
				ui.Text(c, m.AiACPArgsNote()).FontSize(theme.Caption).FillWidth().TextColor(tok.TextMuted)
				ui.Row(c).Gap(theme.Space(2)).Children(func() {
					if kit.Pill(c, m.AiACPAddCommand(), false, false, false) {
						f.addCustom(m)
					}
				})
			} else {
				ui.Row(c).Gap(theme.Space(2)).Children(func() {
					if kit.Pill(c, m.AiACPAddCustom(), false, false, false) {
						f.adding, f.err = true, ""
					}
				})
			}
			if f.err != "" {
				ui.Text(c, f.err).FontSize(theme.Footnote).TextColor(tok.Danger)
			}
			ui.Row(c).Gap(theme.Space(2)).Children(func() {
				ui.Spacer(c)
				if kit.Pill(c, m.Cancel(), false, false, false) {
					a.acpOpen = false
				}
				if kit.Pill(c, m.Save(), true, false, false) {
					a.saveACP(m)
				}
			})
		})
	}), tok)
	if !a.acpOpen {
		a.acpForm = nil
	}
}

func (a *App) acpAgentRow(c *ui.Context, m locales.Messages, tok theme.Tokens, f *acpForm, ag detect.Agent) {
	detail, tint := commandLine(ag.Command, ag.Args), ui.Color{}
	switch {
	case ag.Missing:
		detail, tint = m.AiACPNeedsAdapter(ag.Package), tok.Warning
	case ag.Fetch:
		detail = m.AiACPViaNpx()
	}
	on := f.added[ag.ID]
	// An agent missing its adapter can be taken off, not added.
	acpChoiceRow(c, tok, "acp:agent:"+ag.ID, ag.Name, ag.Version, detail, tint, on, ag.Missing && !on, func() {
		if icon := brands.Agent(ag.ID); icon != nil {
			brandImage(c, icon, 20)
		} else {
			kit.SoftTile(c, icons.Robot, tok.TextMuted, 20)
		}
	}, func() { f.added[ag.ID], f.err = !on, "" })
}

func (a *App) acpCustomRow(c *ui.Context, m locales.Messages, tok theme.Tokens, f *acpForm, i int, cfg settings.ACPConfig) {
	ui.Row(c.Key("acp:custom:" + strconv.Itoa(i))).FillWidth().Padding(theme.Space(2)).Gap(theme.Space(2.5)).AlignItems(ui.Center).Children(func() {
		kit.SoftTile(c, icons.Terminal, tok.TextMuted, 20)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(theme.Space(0.5)).Children(func() {
			ui.Text(c, acpName(cfg)).FontSize(theme.Body).FontWeight(600).SingleLine()
			ui.Text(c, commandLine(cfg.Command, cfg.Args)).FontSize(theme.Caption).TextColor(tok.TextMuted).FillWidth()
		})
		if (kit.IconButton{Icon: icons.Delete, Label: m.AiACPRemove(acpName(cfg)), Size: kit.Small, Danger: true}).Clicked(c, "acp:remove:"+strconv.Itoa(i)) {
			f.customs = slices.Delete(slices.Clone(f.customs), i, i+1)
		}
	})
}

// acpChoiceRow is one agent of the ACP sheet's list: its icon, name,
// version and a line below; a click adds or takes it off.
func acpChoiceRow(c *ui.Context, tok theme.Tokens, key, name, version, detail string, tint ui.Color, on, disabled bool, lead, toggle func()) {
	row := ui.ButtonBase(c.Key(key)).Label(name).Checked(on).Disabled(disabled).FillWidth().
		Padding(theme.Space(2)).Gap(theme.Space(2.5)).AlignItems(ui.Center).Justify(ui.Start).Radius(theme.RadiusControl)
	switch {
	case on:
		row.Background(tok.Accent.Alpha(kit.AccentWash(tok)))
	case disabled:
		row.Opacity(0.7)
	case row.Hovered():
		row.Background(tok.Hover)
	}
	if !disabled {
		row.Cursor(ui.CursorPointer)
	}
	if tint == (ui.Color{}) {
		tint = tok.TextMuted
	}
	row.TextColor(tok.Text).Children(func() {
		lead()
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(theme.Space(0.5)).Children(func() {
			ui.Row(c).Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).FontSize(theme.Body).FontWeight(600).SingleLine()
				if version != "" {
					ui.Text(c, version).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
				}
			})
			if detail != "" {
				ui.Text(c, detail).FontSize(theme.Caption).TextColor(tint).FillWidth()
			}
		})
		if on {
			ui.Icon(c, icons.Check.SVG).Size(16, 16).Shrink(0).TextColor(tok.Accent)
		}
	})
	if row.Clicked() && !disabled {
		toggle()
	}
}

// acpProbe is what a probe of one configured agent found: its selectors
// as the agent starts, before any choice is applied.
type acpProbe struct {
	opts    []acp.Option
	running bool
	failed  bool
	cancel  context.CancelFunc
}

// acpOptions are the selectors an ACP pane shows: its session's while it
// has one, else the agent's as last seen with the choices kept for it.
// The probe is nil while the session's are shown or nothing is known.
func (a *App) acpOptions(cn *conn, cfg settings.ACPConfig) ([]acp.Option, *acpProbe) {
	if (cn.ai.acp != nil || cn.ai.acpRefused.category != "") && cn.ai.acpOpts != nil {
		return cn.ai.acpOpts, nil
	}
	p := a.acpProbes[cfg.ID]
	if p == nil {
		return nil, nil
	}
	out := make([]acp.Option, len(p.opts))
	for i, o := range p.opts {
		if v, ok := cfg.Options[o.ID]; ok {
			if _, offered := o.Value(v); offered {
				o.Current = v
			}
		}
		out[i] = o
	}
	return out, p
}

// setACPOptions takes the selectors a pane's session reports, which are
// also what a new pane of that agent shows until its session starts.
func (a *App) setACPOptions(c *conn, opts []acp.Option) {
	if opts == nil {
		opts = []acp.Option{}
	}
	c.ai.acpOpts = opts
	cfg, ok := a.settings.ACP(c.ai.agent)
	if !ok {
		return
	}
	if p := a.acpProbes[cfg.ID]; p != nil && p.cancel != nil {
		p.cancel()
	}
	if a.acpProbes == nil {
		a.acpProbes = map[string]*acpProbe{}
	}
	a.acpProbes[cfg.ID] = &acpProbe{opts: opts}
}

// startACPProbe reads an agent's selectors off the UI thread.
func (a *App) startACPProbe(cfg settings.ACPConfig) {
	ctx, cancel := context.WithTimeout(context.Background(), acpProbeTimeout)
	p := &acpProbe{running: true, cancel: cancel}
	if a.acpProbes == nil {
		a.acpProbes = map[string]*acpProbe{}
	}
	a.acpProbes[cfg.ID] = p
	a.acpWG.Add(1)
	go func() {
		defer a.acpWG.Done()
		defer cancel()
		options := acp.Config{Command: cfg.Command, Args: slices.Clone(cfg.Args), Type: detect.Type(cfg.Agent), Redact: true}
		locateACP(ctx, cfg.Agent, &options)
		opts, err := probeACP(ctx, options)
		a.post(func() {
			if a.acpProbes[cfg.ID] == p {
				p.opts, p.running, p.failed, p.cancel = opts, false, err != nil, nil
			}
		})
	}()
}

// stopACPProbes forgets every agent's selectors and stops the probes
// still running.
func (a *App) stopACPProbes() {
	for _, p := range a.acpProbes {
		if p.cancel != nil {
			p.cancel()
		}
	}
	a.acpProbes = nil
}

// acpOptionChips asks for the model and thinking level as soon as the
// pane is shown. Panes share the probe, including a failure until retry.
func (a *App) acpOptionChips(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages, fit aiFit) {
	cfg, ok := a.settings.ACP(cn.ai.agent)
	if !ok {
		return
	}
	opts, probe := a.acpOptions(cn, cfg)
	if probe == nil && cn.ai.acp == nil && cn.ai.acpRefused.category == "" {
		a.startACPProbe(cfg)
	}
	model, hasModel := firstOption(opts, acp.CategoryModel)
	ch := kit.Chip{Icon: icons.Model, Tip: m.AiModel(), Label: m.AiACPAgentDefault()}
	if hasModel {
		ch.Label = optionName(model)
		if mark := acpModelBrand(model.Current); mark != nil {
			ch.Lead = func(size float32) { brandImage(c, mark, size) }
		}
	}
	if cn.ai.acpRefused.category != "" {
		ch.Tint, ch.Tip = tok.Warning, m.AiACPModelFailed()
		if cn.ai.acpRefused.category == acp.CategoryThought {
			ch.Tip = m.AiACPThoughtFailed()
		}
	}
	a.MenuChip(c, "acpmodel:"+strconv.Itoa(cn.id), fitChip(ch, m, fit, 110), func() []kit.MenuEntry {
		return a.acpModelEntries(cn, cfg, m)
	})
	if thought, ok := firstOption(opts, acp.CategoryThought); ok {
		tc := fitChip(effortMeter(kit.Chip{Icon: icons.Thinking, Tip: m.AiThinkingLevel(), Label: optionName(thought)}, tok, thought.Current), m, fit, 0)
		a.MenuChip(c, "acpeffort:"+strconv.Itoa(cn.id), tc, func() []kit.MenuEntry {
			out := a.acpOptionEntries(cn, cfg, thought, false)
			if cn.ai.acpRefused.category == acp.CategoryThought {
				out = append(out, kit.MenuSep, a.clearACPChoiceEntry(cn, cfg, m))
			}
			return out
		})
	}
}

func (a *App) acpModelEntries(cn *conn, cfg settings.ACPConfig, m locales.Messages) []kit.MenuEntry {
	opts, probe := a.acpOptions(cn, cfg)
	model, hasModel := firstOption(opts, acp.CategoryModel)
	if cn.ai.acpChanging() {
		return []kit.MenuEntry{{Label: m.AiACPChanging(), Disabled: true}}
	}
	if hasModel {
		out := a.acpOptionEntries(cn, cfg, model, true)
		if cn.ai.acpRefused.category != "" {
			out = append(out, kit.MenuSep, a.clearACPChoiceEntry(cn, cfg, m))
		}
		return out
	}
	switch {
	case cn.ai.acpRefused.category != "" || cn.ai.acp != nil && cn.ai.acpOpts != nil:
	case probe == nil || probe.running:
		return []kit.MenuEntry{{Label: m.AiACPLoadingOptions(), Disabled: true}}
	case probe.failed:
		return []kit.MenuEntry{{Label: m.AiACPOptionsFailed(), Disabled: true}, {Icon: icons.Refresh, Label: m.AiACPRetryOptions(), Do: func() { a.startACPProbe(cfg) }}}
	}
	out := []kit.MenuEntry{{Label: m.AiACPNoOptions(), Disabled: true}}
	if cn.ai.acpRefused.category != "" || acp.ModelOptionID(cfg.ModelOptionID, cfg.Options, opts) != "" {
		out = append(out, a.clearACPChoiceEntry(cn, cfg, m))
	}
	return out
}

func (a *App) clearACPChoiceEntry(c *conn, cfg settings.ACPConfig, m locales.Messages) kit.MenuEntry {
	label := m.AiACPClearModel()
	if c.ai.acpRefused.category == acp.CategoryThought {
		label = m.AiACPClearThought()
	}
	return kit.MenuEntry{Label: label, Disabled: a.acpOptionBusy(c, cfg.ID), Do: func() { a.clearACPChoice(c, cfg.ID) }}
}

func (a *App) acpOptionEntries(cn *conn, cfg settings.ACPConfig, o acp.Option, marks bool) []kit.MenuEntry {
	out := make([]kit.MenuEntry, 0, len(o.Values))
	busy := a.acpOptionBusy(cn, cfg.ID)
	for _, v := range o.Values {
		e := kit.MenuEntry{Label: v.Name, Note: v.Description, Disabled: busy, Checked: v.Value == o.Current, Do: func() { a.chooseACPOption(cn, cfg.ID, o.ID, v.Value) }}
		if marks {
			if icon := acpModelBrand(v.Value); icon != nil {
				e.Image, e.DarkImage = icon.Light(), icon.Dark()
			}
		}
		out = append(out, e)
	}
	return out
}

func firstOption(opts []acp.Option, category string) (acp.Option, bool) {
	for _, o := range opts {
		if o.Category == category {
			return o, true
		}
	}
	return acp.Option{}, false
}

// optionName is the name of the option's current value.
func optionName(o acp.Option) string {
	if v, ok := o.Value(o.Current); ok {
		return v.Name
	}
	return o.Current
}

// acpModelBrand is the brand of a model an agent names, if its name has one.
func acpModelBrand(model string) *brands.Icon {
	if icon := brands.Model(model, settings.AIProvider{}); icon != brands.Provider(settings.AIProvider{}) {
		return icon
	}
	return nil
}
