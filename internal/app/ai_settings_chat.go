package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// How the assistant answers and what it may do: the page of the chat's
// settings, and the prompts the user keeps to ask with.

// prefChat is the page of the chat's settings, also a sheet over a chat.
func (a *App) prefChat(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.systemPrompt(c, m, tok, s, changed)
	a.temperatureCard(c, m, tok, s, changed)
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		names := make([]string, len(settings.AIMaxOutputs))
		for i, n := range settings.AIMaxOutputs {
			names[i] = m.AiTokens(strconv.Itoa(n))
			if n == 0 {
				names[i] = m.AiNoLimit()
			}
		}
		g.pick("aimaxout", m.AiMaxOutput(), "", names, slices.Index(settings.AIMaxOutputs, s.AIMaxOutput), func(i int) {
			s.AIMaxOutput, *changed = settings.AIMaxOutputs[i], true
		})
		efforts := make([]string, len(effortLevels))
		for i, e := range effortLevels {
			efforts[i] = effortName(m, e)
		}
		g.choice("aieffort", m.AiEffortDefault(), "", effortLevels, efforts, &s.AIEffort, changed)
	})
	a.settingsSection(c, tok, m.AiPermissionSection(), func(g *settingsGroup) {
		modes := []string{"ask", "review", "full"}
		g.pick("aimodedef", m.AiDefaultMode(), "", []string{m.AiModeAsk(), m.AiModeReview(), m.AiModeFull()}, modeIndex(s.AIDefaultMode), func(i int) {
			if modes[i] == "full" && a.settings.AIDefaultMode != "full" {
				a.openFull("settings", 0)
				return
			}
			s.AIDefaultMode, *changed = modes[i], true
		})
		a.reviewSettings(c, m, g, s, changed)
	})
	a.settingsSection(c, tok, m.AiRequestSection(), func(g *settingsGroup) { a.requestRows(g, m, s, changed) })
	a.settingsSection(c, tok, m.AiAgentSection(), func(g *settingsGroup) {
		n := ""
		if len(s.AISkills) > 0 {
			n = m.CountOf(len(s.AISkills))
		}
		if g.open(m.AiSkillsPage(), "", n) {
			if a.chatSheetOpen {
				a.chatSheet = prefSkills
			} else {
				a.openSettings(prefSkills)
			}
		}
		a.agentRows(g, m, s, changed)
	})
	a.settingsSection(c, tok, m.AiConsentSection(), func(g *settingsGroup) {
		if len(s.AIConsentHosts) == 0 {
			g.empty(m.AiConsentEmpty())
		}
		for _, id := range s.AIConsentHosts {
			label, mark := id, func() { kit.TintTile(c, icons.Host, tok.TintAt(3), tileSize) }
			if h, ok := a.host(id); ok {
				label, mark = a.shellHostLabel(h), func() { hostGlyph(c, tok, h, tileSize) }
			}
			g.row(label, "", func() {
				if (kit.IconButton{Icon: icons.Delete, Label: m.AiForgetConsent(), Danger: true}).Clicked(c, "consent:"+id) {
					a.forgetConsent(id)
				}
			}, mark)
		}
	})
}

// systemPrompt is the card of what the user asks in every conversation; it
// is saved once the field is left.
func (a *App) systemPrompt(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.settingsSection(c, tok, m.AiSystemPrompt(), func(g *settingsGroup) {
		if !a.promptFocus {
			a.promptText = s.AISystemPrompt
		}
		ui.Box(c.Key("prompt")).FillWidth().Padding(theme.Space(1)).Children(func() {
			in := ui.TextAreaBase(c.Key("aisystem"), &a.promptText).Label(m.AiSystemPrompt()).Placeholder(m.AiSystemPromptHint()).
				FontSize(theme.Body).Padding(theme.Space(2), theme.Space(3)).FillWidth().Lines(4, 12)
			focused := in.Focused()
			if a.promptFocus && !focused || in.FocusLeft() {
				if text := strings.TrimSpace(a.promptText); text != s.AISystemPrompt {
					s.AISystemPrompt, *changed = text, true
				}
			}
			a.promptFocus = focused
		})
	})
}

// commitPrompt saves the system prompt being written when its page goes
// before the field was left.
func (a *App) commitPrompt() {
	if !a.promptFocus || a.inSettings() && a.prefNow() == prefChat || a.chatSheetOpen && a.chatSheet == prefChat {
		return
	}
	a.promptFocus = false
	if text := strings.TrimSpace(a.promptText); text != a.settings.AISystemPrompt {
		a.shellSet(func(s *settings.Settings) { s.AISystemPrompt = text })
	}
}

// defaultTemperature is what the slider starts at once it is turned on.
const defaultTemperature = 0.8

// temperatureCard is the sampling temperature: a switch beside its title,
// and while on a slider with what the value means.
func (a *App) temperatureCard(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	ui.Column(c.Key("sec:temperature")).Gap(theme.Space(2)).FillWidth().Children(func() {
		head := ui.Row(c.Key("title")).FillWidth().Padding(0, theme.Space(4)).AlignItems(ui.Center)
		a.revealRow(c, tok, m.AiTemperature(), head, head)
		head.Children(func() {
			ui.Text(c, m.AiTemperature()).FontSize(theme.Footnote).FontWeight(600).TextColor(tok.TextMuted).SingleLine().Grow(1)
			on := s.AITemperature != nil
			if kit.Switch(c.Key("aitempon"), &on).Label(m.AiTemperature()).Changed() {
				s.AITemperature, *changed = nil, true
				if on {
					v := defaultTemperature
					s.AITemperature = &v
				}
			}
		})
		v, off := defaultTemperature, s.AITemperature == nil
		if !off {
			v = *s.AITemperature
		}
		if a.tempHeld {
			v = a.tempValue
		}
		card := kit.Group(c, tok, "card", func() {
			ui.Row(c.Key("slider")).FillWidth().MinHeight(kit.RowHeight).Padding(0, theme.Space(4)).Gap(theme.Space(3)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "0").FontSize(theme.Footnote).TextColor(tok.TextMuted)
				sl := kit.Disable(ui.Slider(c.Key("aitemp"), &v, 0, 1).Label(m.AiTemperature()).Grow(1), off)
				if sl.Changed() {
					a.tempValue = float64(int(v*20+0.5)) / 20
				}
				held := sl.Pressed() || sl.Dragging()
				if !held && (a.tempHeld || sl.Changed()) && !off {
					// Saved once let go, not at each step.
					next := a.tempValue
					s.AITemperature, *changed = &next, true
				}
				if held && !a.tempHeld && !sl.Changed() {
					a.tempValue = v
				}
				a.tempHeld = held && !off
				ui.Text(c, "1").FontSize(theme.Footnote).TextColor(tok.TextMuted)
			})
			ui.Row(c.Key("line")).FillWidth().Padding(0, theme.Space(4)).Children(func() { ui.Box(c).Grow(1).Height(1).Background(tok.Line) })
			ui.Row(c.Key("value")).FillWidth().MinHeight(44).Padding(0, theme.Space(4)).AlignItems(ui.Center).Children(func() {
				name := m.AiTempPrecise()
				switch {
				case v > 0.85:
					name = m.AiTempCreative()
				case v > 0.35:
					name = m.AiTempBalanced()
				}
				ui.Text(c, name).FontSize(theme.Footnote).TextColor(tok.TextMuted).Grow(1)
				ui.Text(c, fmt.Sprintf("%.2f", v)).FontSize(theme.Footnote).TextColor(tok.TextMuted)
			})
		})
		if off {
			card.Opacity(0.55)
		}
	})
}

// requestRows are what goes with a question and how long an answer may
// take.
func (a *App) requestRows(g *settingsGroup, m locales.Messages, s *settings.Settings, changed *bool) {
	c := g.c
	g.row(m.AiContextLines(), "", func() {
		if kit.NumberInput(c.Key("ailines"), &a.aiLines, 50, 2000, 10, m.AiContextLines(), false) {
			s.AIContextLines = int(a.aiLines)
			*changed = true
		}
	})
	g.row(m.AiMaxToolCalls(), m.AiMaxToolCallsNote(), func() {
		in := kit.TextInput(c.Key("aicalls"), &a.aiCalls).Label(m.AiMaxToolCalls()).
			Placeholder(strconv.Itoa(settings.DefaultMaxToolCalls)).Width(88)
		focused := in.Focused()
		focusLeft := in.FocusLeft()
		cur := maxToolCallsText(s.AIMaxToolCalls)
		switch {
		case in.Submitted() || focusLeft || (a.aiCallsFocus && !focused):
			if v, ok := maxToolCallsCommit(a.aiCalls); ok {
				a.aiCalls = maxToolCallsText(v)
				if !sameIntPtr(s.AIMaxToolCalls, v) {
					s.AIMaxToolCalls = v
					*changed = true
				}
			} else {
				a.aiCalls = cur
			}
		case focused && a.aiCalls != cur && in.Shortcut(0, ui.KeyEscape):
			a.aiCalls = cur
		case !focused && a.aiCalls != cur:
			a.aiCalls = cur
		}
		a.aiCallsFocus = focused
	})
	g.row(m.AiRequestTimeout(), "", func() {
		if kit.NumberInput(c.Key("aiwait"), &a.aiWait, settings.AIRequestTimeoutMin, settings.AIRequestTimeoutMax, 10, m.AiRequestTimeout(), false) {
			s.AIRequestTimeout = int(a.aiWait)
			*changed = true
		}
	})
	g.toggle("airedact", m.AiRedact(), "", &s.AIRedact, changed)
	g.row(m.AiAuditDays(), "", func() {
		if kit.NumberInput(c.Key("aidays"), &a.aiDays, 1, 3650, 1, m.AiAuditDays(), false) {
			s.AIAuditRetentionDays = int(a.aiDays)
			*changed = true
		}
	})
}

// agentRows are who answers a new conversation, the built-in assistant or
// an agent of this computer, and those agents.
func (a *App) agentRows(g *settingsGroup, m locales.Messages, s *settings.Settings, changed *bool) {
	// A backend the file names but this build lacks shows as it is.
	names := append([]string{m.AiBuiltin()}, acpNames(s.AIACPAgents)...)
	codes := []string{"builtin"}
	for _, cfg := range s.AIACPAgents {
		codes = append(codes, "acp:"+cfg.ID)
	}
	cur := slices.Index(codes, s.AIDefaultAgent)
	if cfg, ok := s.ACP(s.AIDefaultAgent); ok {
		cur = 1 + slices.IndexFunc(s.AIACPAgents, func(o settings.ACPConfig) bool { return o.ID == cfg.ID })
	} else if cur < 0 && s.AIDefaultAgent != "" {
		cur, names, codes = len(names), append(names, s.AIDefaultAgent), append(codes, s.AIDefaultAgent)
	}
	g.pick("aiagentdef", m.AiDefaultAgent(), "", names, cur, func(i int) { s.AIDefaultAgent, *changed = codes[i], true })
	if g.open(m.AiACP(), a.acpSummary(m), "") {
		a.openACP()
	}
}

// chatDefaults gives cl what the chat's settings ask for that provider p
// does not say itself.
func (a *App) chatDefaults(p *settings.AIProvider, temp **float64, maxTokens *int) {
	if p == nil {
		return
	}
	if p.Temperature == nil {
		*temp = a.settings.AITemperature
	}
	if p.MaxTokens == nil && a.settings.AIMaxOutput > 0 {
		*maxTokens = a.settings.AIMaxOutput
	}
}

// builtinSkills are the prompts every install has, by what they ask.
func builtinSkills(m locales.Messages) []settings.AISkill {
	return []settings.AISkill{
		{Name: m.AiAskDisk(), Prompt: m.AiAskDisk()},
		{Name: m.AiAskLoad(), Prompt: m.AiAskLoad()},
		{Name: m.AiAskGPU(), Prompt: m.AiAskGPU()},
		{Name: m.AiAskTmux(), Prompt: m.AiAskTmux()},
	}
}

// skillForm is the sheet of a prompt being written, at its place in the
// settings, -1 for a new one.
type skillForm struct {
	at           int
	name, prompt string
	err          string
	open         bool
	hold         kit.FocusHold
}

func (a *App) openSkillForm(at int) {
	f := &skillForm{at: at, open: true}
	if at >= 0 && at < len(a.settings.AISkills) {
		f.name, f.prompt = a.settings.AISkills[at].Name, a.settings.AISkills[at].Prompt
	}
	a.skillForm = f
}

// saveSkill keeps the prompt of the sheet, or says what it lacks.
func (a *App) saveSkill(m locales.Messages) {
	f := a.skillForm
	k := settings.AISkill{Name: strings.TrimSpace(f.name), Prompt: strings.TrimSpace(f.prompt)}
	switch {
	case k.Name == "":
		f.err = m.RequiredField(m.FieldName())
		return
	case k.Prompt == "":
		f.err = m.RequiredField(m.AiSkillPrompt())
		return
	}
	s := a.settings
	s.AISkills = slices.Clone(s.AISkills)
	if f.at >= 0 && f.at < len(s.AISkills) {
		s.AISkills[f.at] = k
	} else {
		s.AISkills = append(s.AISkills, k)
	}
	if err := a.ApplySettings(s); err != nil {
		f.err = m.ErrGeneric(err.Error())
		return
	}
	f.open = false
}

// prefSkills lists the prompts the composer's / button offers.
func (a *App) prefSkills(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		if len(s.AISkills) == 0 {
			g.empty(m.AiSkillsEmpty())
		}
		for i, k := range s.AISkills {
			key := strconv.Itoa(i)
			g.row(k.Name, firstLine(k.Prompt), func() {
				if (kit.IconButton{Icon: icons.Edit, Label: m.Edit(), Size: kit.Small}).Clicked(c, "skill:edit:"+key) {
					a.openSkillForm(i)
				}
				if (kit.IconButton{Icon: icons.Delete, Label: m.Delete(), Danger: true, Size: kit.Small}).Clicked(c, "skill:del:"+key) {
					s.AISkills, *changed = slices.Delete(slices.Clone(s.AISkills), i, i+1), true
				}
			}, func() { kit.TintTile(c, icons.Magic, tok.TintAt(3), tileSize) })
		}
		if g.act(icons.AddCircle, m.AiSkillAdd(), false, len(s.AISkills) >= settings.MaxAISkills) {
			a.openSkillForm(-1)
		}
	})
	a.settingsSection(c, tok, m.AiSkillsBuiltin(), func(g *settingsGroup) {
		for _, k := range builtinSkills(m) {
			g.row(k.Name, "", nil, func() { kit.TintTile(c, icons.SparkleLine, tok.TintAt(7), tileSize) })
		}
	})
}

// firstLine is the first line of s that says something.
func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// skillSheet is the sheet of the prompt being written.
func (a *App) skillSheet(c *ui.Context, m locales.Messages) {
	f := a.skillForm
	if f == nil {
		return
	}
	title := m.AiSkillAdd()
	if f.at >= 0 {
		title = m.AiSkillEdit()
	}
	kit.NavSheet(c, "aiskill", &f.open, 540, false, title, func(tok theme.Tokens) {
		if kit.TextButton(c, tok, "sk:cancel", m.Cancel()) {
			f.open = false
		}
	}, func(tok theme.Tokens) {
		if kit.TextButton(c, tok, "sk:save", m.Save()) {
			a.saveSkill(m)
		}
	}, func(tok theme.Tokens) {
		if f.err != "" {
			ui.Text(c, f.err).FontSize(theme.Footnote).TextColor(tok.Danger).Padding(0, theme.Space(4))
		}
		a.settingsSection(c, tok, "", func(g *settingsGroup) {
			in := g.fieldRow(m.FieldName(), &f.name, m.AiSkillNameHint(), nil)
			f.hold.Apply(c, f, in)
		})
		a.settingsSection(c, tok, m.AiSkillPrompt(), func(g *settingsGroup) {
			ui.Box(c.Key("prompt")).FillWidth().Padding(theme.Space(1)).Children(func() {
				ui.TextAreaBase(c.Key("text"), &f.prompt).Label(m.AiSkillPrompt()).Placeholder(m.AiSkillPromptHint()).
					FontSize(theme.Body).Padding(theme.Space(2), theme.Space(3)).FillWidth().Lines(6, 16)
			})
		})
	})
	if !f.open {
		a.skillForm = nil
	}
}
