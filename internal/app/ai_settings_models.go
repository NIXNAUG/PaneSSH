package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ai/brands"
	"panessh/internal/ai/llm"
	"panessh/internal/data/settings"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The models the assistant asks: the page listing them by the service they
// come from, one of all in use, and the sheet of a service, with its
// address, its key and its models.

// modelRowsMax is how many models of a service a list shows; a search
// finds the others.
const modelRowsMax = 60

// modelsOf are the models of p: its default and those kept beside it.
func modelsOf(p settings.AIProvider) []string {
	var out []string
	seen := map[string]bool{"": true}
	for _, id := range append(append([]string(nil), p.Models...), p.Model) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// formatName is how a badge names the wire format of a service.
func formatName(format string) string {
	switch format {
	case settings.AIFormatAnthropic:
		return "Anthropic"
	case settings.AIFormatResponses:
		return "Responses"
	case settings.AIFormatTypeSafe:
		return "TypeSafe"
	}
	return "OpenAI"
}

// prefModels lists the services and their models; a click on a model has
// new conversations ask it.
func (a *App) prefModels(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	if len(s.AIProviders) == 0 {
		a.noModels(c, m, tok)
		return
	}
	def := s.AIDefaultProvider
	if p := providerIn(*s, def); p == nil || !p.CanChat() {
		def = firstChat(s.AIProviders)
	}
	for i := range s.AIProviders {
		p := s.AIProviders[i]
		ui.Column(c.Key("prov:" + p.ID)).FillWidth().Gap(theme.Space(2)).Children(func() {
			ui.Row(c.Key("head")).FillWidth().Padding(0, theme.Space(2), 0, theme.Space(4)).Gap(theme.Space(2.5)).AlignItems(ui.Center).Children(func() {
				brandTile(c, brands.Provider(p), 32)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
						ui.Text(c, providerName(p)).FontSize(theme.Body).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
						kit.TintBadge(c, "format", nil, tok.TextMuted, formatName(p.Format))
					})
					ui.Text(c, p.BaseURL).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
				})
				if kit.ClickIcon(c, "prov:edit:"+p.ID, icons.Edit, m.Edit()) {
					a.openProvider(&p)
				}
			})
			a.settingsSection(c, tok, "", func(g *settingsGroup) {
				all := modelsOf(p)
				shown := all[:min(len(all), modelRowsMax)]
				for _, id := range shown {
					on := p.ID == def && id == p.Model
					badge := ""
					switch {
					case on:
						badge = m.AiInUse()
					case !p.CanChat():
						badge = m.AiReviewOnly()
					}
					if modelRow(g, id, badge, on, p) && !on {
						a.useModel(s, p.ID, id)
						*changed = true
					}
				}
				if n := len(all) - len(shown); n > 0 {
					if g.open(m.AiMoreModels(n), "", "", func() { ui.Box(c).Size(22, 22).Shrink(0) }) {
						a.openProvider(&p)
					}
				}
				if len(all) == 0 {
					g.empty(m.AiNoModels())
				}
			})
		})
	}
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		if g.act(icons.AddCircle, m.AiAddProvider(), false, false) {
			a.openProvider(nil)
		}
	})
}

// useModel has new conversations ask model id of provider prov.
func (a *App) useModel(s *settings.Settings, prov, id string) {
	next := append([]settings.AIProvider{}, s.AIProviders...)
	for i := range next {
		if next[i].ID != prov {
			continue
		}
		if !next[i].CanChat() {
			return
		}
		next[i].Models = modelsOf(next[i]) // the one replaced stays listed
		next[i].Model = id
		s.AIDefaultProvider = prov
	}
	s.AIProviders = next
}

// modelRow is a model of a list: a check in a circle when it is the one in
// use, its id, and badge at the end. It reports a click.
func modelRow(g *settingsGroup, id, badge string, on bool, p settings.AIProvider) bool {
	c, tok := g.c, g.tok
	g.line(50)
	b := kit.PressRow(c, tok, "model:"+id, id).Checked(on)
	b.Children(func() {
		radioMark(c, tok, on)
		brandImage(c, brands.Model(id, p), 18)
		t := ui.Text(c, id).FontSize(theme.Body).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		if on {
			t.FontWeight(600)
		}
		if badge != "" {
			col := tok.TextMuted
			if on {
				col = tok.Accent
			}
			kit.TintBadge(c, "badge", nil, col, badge)
		}
	})
	return b.Clicked()
}

// radioMark is the circle of a choice, filled and checked when it is on.
func radioMark(c *ui.Context, tok theme.Tokens, on bool) {
	ic, col := icons.RadioOff, tok.TextMuted.Alpha(0.7)
	if on {
		ic, col = icons.RadioOn, tok.Accent
	}
	ui.Icon(c, ic.SVG).Size(22, 22).Shrink(0).TextColor(col)
}

// noModels stands for the list while there is no service: what one is for,
// and the known ones a click away.
func (a *App) noModels(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	ui.Column(c.Key("nomodels")).FillWidth().Padding(theme.Space(4), 0).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
		sparkleTile(c, 60)
		ui.Text(c, m.AiNoModelsTitle()).FontSize(theme.Title3).FontWeight(600).Margin(theme.Space(2), 0, 0, 0)
		ui.Text(c, m.AiNoModelsNote()).FontSize(theme.Footnote).TextColor(tok.TextMuted).TextAlign(ui.Center).MaxWidth(420)
	})
	a.settingsSection(c, tok, m.AiPickService(), func(g *settingsGroup) {
		for _, sv := range aiServices {
			p := settings.AIProvider{Name: sv.name, BaseURL: sv.base, Format: sv.format}
			if g.open(sv.name, "", "", func() {
				brandTile(c, brands.Provider(p), tileSize)
			}) {
				a.openProvider(nil)
				a.prov.service(sv)
			}
		}
		if g.act(icons.AddCircle, m.AiServiceOther(), false, false) {
			a.openProvider(nil)
		}
	})
}

// aiService is a service whose address is known.
type aiService struct{ name, base, format string }

var aiServices = []aiService{
	{"DeepSeek", "https://api.deepseek.com/v1", settings.AIFormatChat},
	{"OpenAI", "https://api.openai.com/v1", settings.AIFormatResponses},
	{"Anthropic", "https://api.anthropic.com/v1", settings.AIFormatAnthropic},
	{"Qwen", "https://dashscope.aliyuncs.com/compatible-mode/v1", settings.AIFormatChat},
	{"Kimi", "https://api.moonshot.cn/v1", settings.AIFormatChat},
	{"GLM", "https://open.bigmodel.cn/api/paas/v4", settings.AIFormatChat},
	{"SiliconFlow", "https://api.siliconflow.cn/v1", settings.AIFormatChat},
	{"OpenRouter", "https://openrouter.ai/api/v1", settings.AIFormatChat},
}

// service fills in the form of a new provider for sv.
func (f *providerForm) service(sv aiService) {
	f.name, f.base, f.format = sv.name, sv.base, formatIndex(sv.format)
	f.models, f.model, f.fetched, f.fetchErr = nil, "", -1, ""
}

// endpointOf is where the requests of format go at base.
func endpointOf(format, base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return ""
	}
	switch format {
	case settings.AIFormatResponses:
		return base + "/responses"
	case settings.AIFormatAnthropic:
		return base + "/messages"
	case settings.AIFormatTypeSafe:
		return base
	}
	return base + "/chat/completions"
}

// fieldRow is a row of a card with a field to type in: its name, then the
// field, which takes the rest of the row, its text at the end.
func (g *settingsGroup) fieldRow(label string, value *string, placeholder string, more func(in ui.Element)) ui.Element {
	c, tok := g.c, g.tok
	g.line(theme.Space(4))
	var in ui.Element
	ui.Row(c).MinHeight(kit.RowHeight).Padding(theme.Space(1), theme.Space(4)).Gap(theme.Space(3)).AlignItems(ui.Center).FillWidth().Children(func() {
		ui.Text(c, label).FontSize(theme.Body).SingleLine().Shrink(0)
		in = kit.Literal(ui.TextInputBase(c.Key("field:"+label), value)).Label(label).Placeholder(placeholder).FontSize(theme.Body).
			TextAlign(ui.End).Grow(1).Shrink(1).MinWidth(60).Height(36).TextColor(tok.Text)
		if more != nil {
			more(in)
		}
	})
	return in
}

// providerSheet is the sheet of a service, new or not.
func (a *App) providerSheet(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	f := a.prov
	if f == nil {
		return
	}
	title := strings.TrimSpace(f.name)
	if f.isNew || title == "" {
		title = m.AiAddProvider()
	}
	kit.NavSheet(c, "aiprov", &a.provOpen, 600, false, title, func(tok theme.Tokens) {
		if kit.TextButton(c, tok, "ap:cancel", m.Cancel()) {
			a.provOpen = false
		}
	}, func(tok theme.Tokens) {
		if kit.TextButton(c, tok, "ap:save", m.Save()) {
			a.saveProvider(m)
		}
	}, func(tok theme.Tokens) { a.providerFields(c, m, tok, f) })
	if !a.provOpen && !a.proxyKeeps(f) {
		if f.meta.cancel != nil {
			f.meta.cancel()
		}
		a.prov = nil
	}
}

// providerFields are the cards of the sheet: what the service is, how it is
// reached, its models, and the parameters most leave alone.
func (a *App) providerFields(c *ui.Context, m locales.Messages, tok theme.Tokens, f *providerForm) {
	format := providerFormats[f.format]
	typesafe := format == settings.AIFormatTypeSafe
	problem := func(text string, col ui.Color) {
		if text != "" {
			ui.Text(c.Key("note:"+text), text).FontSize(theme.Footnote).TextColor(col).Padding(0, theme.Space(4)).FillWidth()
		}
	}
	problem(f.err, tok.Danger)
	problem(f.warn, tok.Warning)
	if f.isNew {
		ui.Row(c.Key("services")).Wrap().Gap(theme.Space(2)).FillWidth().Children(func() {
			for _, sv := range aiServices {
				on := strings.TrimSpace(f.base) == sv.base && f.name == sv.name
				b := ui.ButtonBase(c.Key("sv:"+sv.name)).Label(sv.name).Checked(on).Height(34).Padding(0, theme.Space(3)).Gap(theme.Space(1.5)).
					Radius(theme.Capsule).AlignItems(ui.Center).Background(tok.Inset).Border(1, ui.Transparent).Cursor(ui.CursorPointer)
				switch {
				case on:
					b.Border(1, tok.Accent)
				case b.Hovered():
					b.Background(tok.SurfaceHover)
				}
				b.Children(func() {
					brandImage(c, brands.Provider(settings.AIProvider{Name: sv.name, BaseURL: sv.base, Format: sv.format}), 16)
					ui.Text(c, sv.name).FontSize(theme.Footnote).SingleLine()
				})
				if b.Clicked() {
					f.service(sv)
				}
			}
		})
	} else {
		kit.Group(c, tok, "who", func() {
			ui.Row(c).FillWidth().Padding(theme.Space(4)).Gap(theme.Space(3.5)).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(52, 52).Shrink(0).Radius(14).Background(tok.Fill).Center().Children(func() {
					brandImage(c, brands.Provider(f.provider(f.id)), 32)
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(theme.Space(1)).Children(func() {
					ui.Text(c, f.name).FontSize(theme.Title2).FontWeight(600).SingleLine()
					ui.Row(c).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
						kit.TintBadge(c, "format", nil, tok.Accent, formatName(format))
						ui.Text(c, m.AiModelCount(len(modelsOf(f.provider(f.id))))).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
					})
				})
			})
		})
	}
	a.settingsSection(c, tok, m.AiConnection(), func(g *settingsGroup) {
		in := g.fieldRow(m.FieldName(), &f.name, "DeepSeek", nil)
		if f.isNew {
			f.hold.Apply(c, f, in)
		}
		g.row(m.AiFormat(), "", func() {
			labels := []string{m.AiFormatChat(), m.AiFormatResponses(), m.AiFormatAnthropic(), m.AiFormatTypeSafe()}
			cur, old := labels[f.format], f.format
			if kit.ValueSelect(c.Key("ap:format"), &cur, labels).Label(m.AiFormat()).Changed() {
				for i, l := range labels {
					if l == cur {
						f.format = i
					}
				}
				if b := strings.TrimSpace(f.base); b == "" || b == providerURLHint(old) {
					f.base = providerURLHint(f.format)
				}
			}
		})
		hint := m.AiAPIKeyKeep()
		if f.isNew {
			hint = m.AiAPIKeyPlaceholder()
		}
		g.fieldRow(m.AiAPIKey(), &f.key, hint, func(in ui.Element) {
			if !f.showKey {
				in.Password()
			}
			eye := kit.IconButton{Icon: icons.ShowHidden, Label: m.AiShowKey(), Size: kit.Small, Disabled: f.key == ""}
			if f.showKey {
				eye.Icon, eye.Label = icons.Hide, m.AiHideKey()
			}
			if eye.Clicked(c, "ap:eye") {
				f.showKey = !f.showKey
			}
		})
		g.fieldRow(m.AiProviderURL(), &f.base, providerURLHint(f.format), nil)
		g.row(m.AiEndpoint(), "", func() {
			ui.Text(c, endpointOf(format, f.base)).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine().TruncateMiddle().MaxWidth(360)
		})
		g.row(m.FieldProxy(), "", func() {
			a.proxySelect(c.Key("ap:proxy"), m, &f.proxy, proxyPick{system: true, owner: f,
				leave: func() { a.provOpen = false },
				back: func(id string) {
					a.prov, a.provOpen = f, true
					if id != "" {
						f.proxy = id
					}
				}})
		})
	})
	if typesafe {
		problem(m.AiTypeSafeNote(), tok.TextMuted)
	}
	a.providerModels(c, m, tok, f, typesafe)
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		label := m.AiTestConnection()
		if f.testing {
			label = m.AiTesting()
		}
		if g.act(icons.Gauge, label, false, f.testing) {
			a.testProvider()
		}
		if !f.isNew && g.act(icons.Delete, m.AiDeleteProvider(), true, false) {
			a.provOpen = false
			a.provDeleteID, a.provDeleting = f.id, true
		}
	})
	switch f.test {
	case "":
	case "ok":
		problem(m.AiTestOK(), tok.Success)
	case "key":
		problem(m.AiNoKey(), tok.Danger)
	default:
		problem(m.AiTestFail(f.test), tok.Danger)
	}
	kit.Group(c, tok, "advanced", func() {
		ui.Column(c).FillWidth().Padding(theme.Space(3), theme.Space(4)).Gap(theme.Space(3)).Children(func() {
			ui.Collapsible(c.Key("ap:adv"), m.AiAdvanced(), &f.advanced, func() { a.providerAdvanced(c, m, tok, f) })
			if !typesafe {
				a.modelMetadataView(c, m, f)
			}
			if f.discardsModels() {
				confirmed := f.discardConfirmed()
				if kit.Checkbox(c.Key("ap:meta:discard"), &confirmed, m.AiMetaDiscard()).Changed() {
					f.meta.discardFor = nil
					if confirmed {
						key := f.modelKey()
						f.meta.discardFor = &key
					}
				}
			} else {
				f.meta.discardFor = nil
			}
		})
	})
}

// providerModels is the card of the service's models: the one asked by
// default checked, each other to choose or remove, and the ways to add one,
// typed or fetched from the service.
func (a *App) providerModels(c *ui.Context, m locales.Messages, tok theme.Tokens, f *providerForm, typesafe bool) {
	note := ""
	switch {
	case f.fetching:
		note = m.AiFetchingModels()
	case f.fetchErr == "key":
		note = m.AiNoKey()
	case f.fetchErr != "":
		note = m.AiFetchModelsFailed(f.fetchErr)
	case f.fetched >= 0:
		note = m.AiFetchedModels(f.fetched)
	}
	a.settingsSectionNote(c, tok, m.AiModelsPage(), note, func(g *settingsGroup) {
		p := f.provider(f.id)
		all := modelsOf(p)
		if typesafe && len(all) == 0 {
			all = append(all, jevModels...)
		}
		q := strings.ToLower(strings.TrimSpace(f.find))
		if len(all) > 12 {
			g.line(theme.Space(4))
			ui.Row(c.Key("find")).FillWidth().Padding(theme.Space(2), theme.Space(3)).Children(func() {
				kit.SearchField(c, m, tok, "ap:find", &f.find, m.AiSearchModels())
			})
		}
		n := 0
		for _, id := range all {
			if q != "" && !strings.Contains(strings.ToLower(id), q) {
				continue
			}
			if n++; n > modelRowsMax {
				continue
			}
			on := id == strings.TrimSpace(f.model)
			g.line(50)
			b := kit.PressRow(c, tok, "apm:"+id, id).Checked(on)
			b.Children(func() {
				radioMark(c, tok, on)
				brandImage(c, brands.Model(id, p), 18)
				ui.Text(c, id).FontSize(theme.Body).Font("monospace").SingleLine().Grow(1).Shrink(1).MinWidth(0)
				if on {
					kit.TintBadge(c, "badge", nil, tok.Accent, m.AiDefaultModel())
				} else if (kit.IconButton{Icon: icons.Close, Label: m.AiRemoveModel(), Size: kit.Small, Danger: true}).Clicked(c, "rm") {
					f.models = removeString(f.models, id)
				}
			})
			if b.Clicked() && !on {
				f.keepModel(strings.TrimSpace(f.model))
				f.model = id
			}
		}
		if n > modelRowsMax {
			g.empty(m.AiMoreModels(n - modelRowsMax))
		}
		in := g.fieldRow(m.AiAddModel(), &f.add, "deepseek-chat", func(ui.Element) {
			if (kit.IconButton{Icon: icons.AddCircle, Label: m.AiAddModel(), Size: kit.Small, Disabled: strings.TrimSpace(f.add) == ""}).Clicked(c, "ap:addmodel") {
				f.addModel()
			}
		})
		if in.Submitted() {
			f.addModel()
		}
		if !typesafe && g.act(icons.CloudDownload, m.AiFetchModels(), false, f.fetching) {
			a.fetchModels()
		}
	})
}

// addModel keeps the model typed, the default when it is the first.
func (f *providerForm) addModel() {
	id := strings.TrimSpace(f.add)
	if id == "" {
		return
	}
	f.keepModel(id)
	if strings.TrimSpace(f.model) == "" {
		f.model = id
	}
	f.add = ""
}

func (f *providerForm) keepModel(id string) {
	if id != "" {
		f.models = append(removeString(f.models, id), id)
	}
}

// removeString is a copy of list without s.
func removeString(list []string, s string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}

// providerAdvanced is the optional request parameters, each sent only
// while ticked, and the custom headers.
func (a *App) providerAdvanced(c *ui.Context, m locales.Messages, tok theme.Tokens, f *providerForm) {
	anthropic := providerFormats[f.format] == settings.AIFormatAnthropic
	param := func(key, label string, on *bool, v *float64, lo, hi, step float64) {
		ui.Row(c.Key(key)).Gap(theme.Space(3)).AlignItems(ui.Center).FillWidth().Children(func() {
			kit.Checkbox(c.Key("on"), on, label).Width(180)
			kit.NumberInput(c.Key("v"), v, lo, hi, step, label, !*on)
		})
	}
	ui.Column(c).Gap(theme.Space(2)).FillWidth().Padding(theme.Space(2), 0, 0, 0).Children(func() {
		// A decision model takes no sampling parameters.
		if providerFormats[f.format] != settings.AIFormatTypeSafe {
			if d := f.meta.drafts[f.modelKey()]; d != nil && d.useOutput {
				ui.Text(c, m.AiMetaOverride()).FontSize(theme.Caption).FillWidth().TextColor(tok.TextMuted)
			}
			hi := 2.0
			if anthropic {
				hi = 1
			}
			param("ap:temp", m.AiProviderTemp(), &f.useTemp, &f.temp, 0, hi, 0.1)
			param("ap:topp", m.AiProviderTopP(), &f.useTopP, &f.topP, 0, 1, 0.05)
			param("ap:tok", m.AiProviderTokens(), &f.useTokens, &f.tokens, 1, settings.AIMaxTokensMax, 256)
		}
		switch providerFormats[f.format] {
		case settings.AIFormatChat:
			kit.Checkbox(c.Key("ap:legacy"), &f.legacy, m.AiLegacyTokens())
		case settings.AIFormatAnthropic:
			if d := f.meta.drafts[f.modelKey()]; d == nil || !d.useOutput {
				ui.Text(c, m.AiAnthropicTokensNote(strconv.Itoa(llm.AnthropicMaxTokens))).FontSize(theme.Caption).FillWidth().TextColor(tok.TextMuted)
			}
		}
		ui.Field(c, m.AiHeaders(), func() {
			kit.TextArea(c.Key("ap:hdr"), &f.headers).Label(m.AiHeaders()).FillWidth().Height(72).Placeholder("X-Title: PaneSSH")
		})
		ui.Text(c, m.AiHeadersNote()).FontSize(theme.Caption).FillWidth().TextColor(tok.TextMuted)
	})
}
