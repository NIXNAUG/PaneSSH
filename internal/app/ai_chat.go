package app

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ai/brands"
	"panessh/internal/ai/policy"
	"panessh/internal/data/layout"
	"panessh/internal/data/settings"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The assistant shows in two places: alone in a tab it is a page of the
// dashboard, opened from the More page, with its buttons in the top bar and
// the model and the server in the middle; beside a terminal it is a pane at
// its right (aiPane). Both have the same timeline and composer.

// chatWidth is the widest the conversation and the composer of the chat
// page get, in its middle.
const chatWidth float32 = 900

// chatConn is the assistant showing as a page of its own, nil for none.
func (a *App) chatConn() *conn {
	if a.winState == nil || a.inSettings() || a.winState.shellView != shellViewContent {
		return nil
	}
	t := a.ws.ActiveTab()
	if t == nil {
		return nil
	}
	panes := t.Panes()
	if len(panes) != 1 {
		return nil
	}
	if cn := a.conns[panes[0].Item.ID]; cn != nil && cn.kind == layout.AI {
		return cn
	}
	return nil
}

// openChatPage shows the chat page: the assistant already in a tab of its
// own, else a new one on the server last asked about.
func (a *App) openChatPage() {
	for _, t := range a.ws.Tabs {
		if panes := t.Panes(); len(panes) == 1 {
			if cn := a.conns[panes[0].Item.ID]; cn != nil && cn.kind == layout.AI {
				a.showPane(cn)
				return
			}
		}
	}
	id := a.chatHost()
	if id == "" {
		a.toast(func(m locales.Messages) ui.Toast { return ui.Toast{Title: m.AiChatNoServer()} })
		a.editHost(nil)
		return
	}
	if _, err := a.OpenAI(id, openAt{}, 0); err != nil {
		a.shellError(err)
	}
}

// chatHost is the server a new chat is about: the one last asked about,
// else one that is connected, else the first; "" while there is none.
func (a *App) chatHost() string {
	if _, ok := a.store.Get(a.settings.AIChatHost); ok {
		return a.settings.AIChatHost
	}
	hosts := a.store.List()
	for _, h := range hosts {
		if a.watches[h.ID].connected() {
			return h.ID
		}
	}
	if len(hosts) == 0 {
		return ""
	}
	return hosts[0].ID
}

// chatOn has the chat cn go on about server hostID, in a new conversation.
func (a *App) chatOn(cn *conn, hostID string) {
	if cn.host.ID == hostID {
		return
	}
	a.shellSet(func(s *settings.Settings) { s.AIChatHost = hostID })
	provider, model, effort, plan, input, attach := cn.ai.provider, cn.ai.model, cn.ai.effort, cn.ai.plan, cn.ai.input, cn.ai.attach
	id, err := a.reuse(cn, hostID, 0)
	if err != nil {
		return
	}
	if next := a.conns[id]; next != nil && next != cn && next.ai != nil {
		next.ai.provider, next.ai.model, next.ai.effort, next.ai.plan = provider, model, effort, plan
		next.ai.input, next.ai.attach = input, attach
	}
}

// aiReady brings the state of the assistant of pane n up to date before it
// is drawn.
func (a *App) aiReady(c *ui.Context, t *layout.Tab, n *layout.Node, cn *conn) {
	a.refreshMode(cn)
	a.syncLink(t, cn)
	if wait := a.watchTermUser(cn, c.Now()); wait > 0 {
		c.After(wait)
	}
	if t.Focus == n.ID {
		a.aiRecent[cn.host.ID] = cn.id
	}
	if cn.ai.md == nil {
		cn.ai.md = a.aiMarkdown(cn)
	}
}

// chatPage is the page of the assistant cn: the model it asks over the
// server it works on, the conversation, and the composer.
func (a *App) chatPage(c *ui.Context, m locales.Messages, tok theme.Tokens, t *layout.Tab, cn *conn) {
	n := t.Panes()[0]
	a.aiReady(c, t, n, cn)
	if t.Focus != n.ID {
		t.Focus = n.ID
	}
	page := ui.Column(c.Key("chat:" + strconv.Itoa(cn.id))).Fill().MinHeight(0)
	a.paneBounds[cn.id] = page.Bounds()
	page.Children(func() {
		ui.Column(c.Key("chathead")).FillWidth().Shrink(0).Padding(theme.Space(1), theme.Space(4), theme.Space(2), theme.Space(4)).Gap(1).AlignItems(ui.Center).Children(func() {
			a.chatModel(c, cn, tok, m, theme.Title3)
			a.chatStatus(c, cn, tok, m)
		})
		a.chatConfirm(c, cn, m)
		a.aiTimeline(c, cn, tok, m, true)
		ui.Row(c.Key("chatfoot")).FillWidth().Shrink(0).Justify(ui.Center).Padding(0, theme.Space(3)).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(chatWidth + 120).Children(func() { a.aiComposer(c, cn, tok, m, true) })
		})
	})
}

// chatStatus is the server an assistant works on, with how it is
// connected.
func (a *App) chatStatus(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages) {
	ui.Row(c.Key("chatstatus")).Gap(theme.Space(1.5)).AlignItems(ui.Center).MinWidth(0).Children(func() {
		col := tok.TextMuted
		if st, ok := a.hostState(cn.host.ID); ok {
			col = stateColor(tok, st)
		} else if a.watches[cn.host.ID].connected() {
			col = stateColor(tok, session.Connected)
		}
		kit.Dot(c, col)
		ui.Text(c, a.shellHostLabel(a.liveHost(cn.host))).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine().Shrink(1).MinWidth(0)
	})
}

// chatModel names what answers, the model or the agent of this computer,
// and opens the models.
func (a *App) chatModel(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages, size float32) {
	key := "aimodel:" + strconv.Itoa(cn.id)
	if cn.ai.agent != "builtin" {
		a.agentTitle(c, cn, tok, m, size)
		return
	}
	p := a.paneProvider(cn)
	label, cur, col := m.AiNoProvider(), "", tok.Warning
	if p != nil {
		cur = paneModel(cn, p)
		label, col = cur, tok.Text
	}
	open := a.MenuOpen(key)
	el := titleButton(c, tok, key, label, m.AiModel(), col, size, open)
	a.modelMenu(c, cn, tok, m, key, el, p, cur)
}

// titleButton is a title that opens something: its text and an arrow.
func titleButton(c *ui.Context, tok theme.Tokens, key, label, tip string, col ui.Color, size float32, open bool) ui.Element {
	b := ui.ButtonBase(c.Key("title:"+key)).Label(tip).Tooltip(tip).Padding(theme.Space(0.5), theme.Space(1.5), theme.Space(0.5), theme.Space(2)).Gap(theme.Space(1)).
		Radius(theme.RadiusSmall).AlignItems(ui.Center).Shrink(1).MinWidth(0).Cursor(ui.CursorPointer)
	switch {
	case b.Pressed():
		b.Background(tok.Press)
	case b.Hovered() || open:
		b.Background(tok.Hover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(size).FontWeight(600).TextColor(col).SingleLine().Shrink(1).MinWidth(0)
		ui.Icon(c, icons.Collapse.SVG).Size(size, size).Shrink(0).TextColor(tok.TextMuted)
	})
	return b
}

// agentTitle names the agent of this computer that answers, and chooses
// another.
func (a *App) agentTitle(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages, size float32) {
	label, col := m.AiBackendUnavailable(), tok.Warning
	if cfg, ok := a.settings.ACP(cn.ai.agent); ok {
		label, col = acpName(cfg), tok.Text
	}
	key := "aiagent:" + strconv.Itoa(cn.id)
	el := titleButton(c, tok, key, label, m.AiBackend(), col, size, a.MenuOpen(key))
	a.DropDown(c, key, el, false, func() []kit.MenuEntry { return a.agentEntries(cn, m) })
}

// agentEntries choose who answers: the built-in assistant, or an agent of
// this computer.
func (a *App) agentEntries(cn *conn, m locales.Messages) []kit.MenuEntry {
	builtin := cn.ai.agent == "builtin"
	out := []kit.MenuEntry{{Icon: icons.Robot, Label: m.AiBuiltin(), Checked: builtin, Disabled: !builtin && cn.ai.interrupting,
		Do: func() { a.setAIAgent(cn, "builtin") }}}
	cur, curOK := a.settings.ACP(cn.ai.agent)
	names := acpNames(a.settings.AIACPAgents)
	for i, cfg := range a.settings.AIACPAgents {
		on := curOK && cur.ID == cfg.ID
		backend := "acp:" + cfg.ID
		// An external agent's tools reach SSH hosts only.
		e := kit.MenuEntry{Icon: icons.Robot, Label: names[i], Checked: on, Disabled: !on && (isLocal(cn.host.ID) || cn.ai.interrupting), Do: func() {
			if !on {
				a.setAIAgent(cn, backend)
			}
		}}
		if icon := brands.Agent(cfg.Agent); icon != nil {
			e.Image, e.DarkImage = icon.Light(), icon.Dark()
		}
		out = append(out, e)
	}
	return append(out, kit.MenuSep, kit.MenuEntry{Icon: icons.Settings, Label: m.AiACPConfigure(), Do: a.openACP})
}

// chatBarLead and chatBarTrail are the chat page's buttons in the top bar:
// the conversations kept, a new one, and everything else.
func (a *App) chatBarLead(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	if a.keepsChats(cn) {
		a.historyButton(c, cn, tok, m, func(open bool) ui.Element {
			b := kit.Glass(ui.ButtonBase(c.Key("chat:history")).Label(m.AiChatHistory()).Tooltip(m.AiChatHistory()).Size(kit.BarButton, kit.BarButton).Shrink(0).
				Radius(theme.Capsule).Center().Cursor(ui.CursorPointer), tok)
			kit.HoverFill(b, tok)
			return b.Children(func() { kit.Ink(c, ui.Icon(c, icons.History.SVG).Size(22, 22).TextColor(tok.Accent)) })
		})
	}
}

func (a *App) chatBarTrail(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	kit.Glass(ui.Row(c.Key("chatbtns")).Shrink(0).Height(kit.BarButton).Padding(0, theme.Space(1)).Gap(theme.Space(1)).Radius(theme.Capsule).AlignItems(ui.Center), tok).Children(func() {
		if (kit.IconButton{Icon: icons.Compose, Label: m.AiNewChat(), Disabled: cn.ai.running || len(cn.ai.items) == 0}).Clicked(c, "chat:new") {
			a.NewChat(cn.id)
		}
		a.MenuButton(c, "chat:more", kit.IconButton{Icon: icons.More, Label: m.ShellMore(), Prominent: true}, func() []kit.MenuEntry { return a.chatEntries(cn, m) })
	})
}

// aiReportURL is where the user tells the developer of an answer that should
// not have been given. Nothing of the conversation is in it.
const aiReportURL = "https://github.com/NIXNAUG/PaneSSH/issues/new?title=AI%20content%20report"

// openChatSheet shows settings page p as a sheet over the chat.
func (a *App) openChatSheet(p prefPage) func() {
	return func() { a.chatSheet, a.chatSheetOpen = p, true }
}

// chatEntries are what the menu of an assistant offers.
func (a *App) chatEntries(cn *conn, m locales.Messages) []kit.MenuEntry {
	empty := len(cn.ai.items) == 0
	out := []kit.MenuEntry{{Icon: icons.NewChat, Label: m.AiNewChat(), Disabled: cn.ai.running || empty, Do: func() { a.NewChat(cn.id) }}}
	var open []kit.MenuEntry
	for _, id := range slices.Sorted(maps.Keys(a.conns)) {
		o := a.conns[id]
		if o.kind != layout.AI || o.ai == nil {
			continue
		}
		title := o.ai.title
		if title == "" {
			title = m.AiNewChat()
		}
		open = append(open, kit.MenuEntry{Icon: icons.Message, Label: title, Note: a.shellHostLabel(o.host), Checked: o == cn, Do: func() { a.showPane(o) }})
	}
	out = append(out, kit.MenuEntry{Icon: icons.ChatOpen, Label: m.AiOpenChats(), Sub: open, SubWidth: 260}, kit.MenuSep)
	if a.keepsChats(cn) {
		out = append(out, kit.MenuEntry{Icon: icons.History, Label: m.AiChatHistory(), Disabled: cn.ai.running, Do: func() { a.openHistory(cn) }})
	}
	var sent []kit.MenuEntry
	for i := len(cn.ai.items) - 1; i >= 0 && len(sent) < 20; i-- {
		if it := cn.ai.items[i]; it.kind == "user" && it.text != "" {
			sent = append(sent, kit.MenuEntry{Label: firstLine(it.text), Do: func() { cn.ai.input, a.focusReq = it.text, cn.id }})
		}
	}
	if len(sent) > 0 {
		out = append(out, kit.MenuEntry{Icon: icons.Message, Label: m.AiSentMessages(), Sub: sent, SubWidth: 320})
	} else {
		out = append(out, kit.MenuEntry{Icon: icons.Message, Label: m.AiSentMessages(), Disabled: true})
	}
	out = append(out, kit.MenuSep,
		kit.MenuEntry{Icon: icons.Chip, Label: m.AiModelsPage(), Do: a.openChatSheet(prefAI)},
		kit.MenuEntry{Icon: icons.Sliders, Label: m.AiChatSettings(), Do: a.openChatSheet(prefChat)},
		kit.MenuEntry{Icon: icons.Magic, Label: m.AiSkillsPage(), Do: a.openChatSheet(prefSkills)},
		kit.MenuEntry{Icon: icons.Robot, Label: m.AiBackend(), Sub: a.agentEntries(cn, m), SubWidth: 240})
	out = append(out, kit.MenuEntry{Icon: icons.Flag, Label: m.AiReport(), Do: func() { a.svc.OpenURL(aiReportURL) }})
	return append(out, kit.MenuSep, kit.MenuEntry{Icon: icons.Clear, Label: m.AiClearChat(), Danger: true, Disabled: cn.ai.running || empty, Do: func() {
		if cn.ai.conv == "" {
			a.ClearChat(cn.id)
			return
		}
		cn.ai.drop = cn.ai.conv
	}})
}

// chatSheetView is the settings page open as a sheet over a chat.
func (a *App) chatSheetView(c *ui.Context, m locales.Messages) {
	if !a.chatSheetOpen {
		return
	}
	p := a.chatSheet
	kit.NavSheet(c, "chatsheet", &a.chatSheetOpen, 640, true, prefItemOf(prefGroups(m), p).title, func(tok theme.Tokens) {
		if kit.TextButton(c, tok, "cs:done", m.Done()) {
			a.chatSheetOpen = false
		}
	}, func(tok theme.Tokens) {
		if label, add := a.prefAdd(m, p); add != nil && kit.RoundButton(c, tok, "cs:add", icons.Add, label, true) {
			add()
		}
	}, func(tok theme.Tokens) { a.prefBody(c, m, tok, p) })
}

// sparkleTile is the assistant's mark: sparkles on purple fading to blue, or
// as the theme shows it.
func (a *App) sparkleTile(c *ui.Context, size float32) ui.Element {
	if show := a.skin().emblem; show != nil {
		return show(c.Key("sparkle"), size, icons.Sparkle.SVG, 0.56)
	}
	el := ui.Box(c.Key("sparkle")).Size(size, size).Shrink(0).Radius(size * 0.27).
		LinearGradient(ui.LinearGradient{From: ui.Hex("#C04CE8"), To: ui.Hex("#4C7DF8"), Angle: 135}).Center()
	el.Shadow(0, size*0.1, size*0.5, 0, ui.Hex("#A24CF0").Alpha(0.35))
	return el.Children(func() { ui.Icon(c, icons.Sparkle.SVG).Size(size*0.56, size*0.56).TextColor(ui.Hex("#FFFFFF")) })
}

// suggestion is a question an empty chat offers.
type suggestion struct {
	ic   *icons.Icon
	tint int
	text string
}

func suggestions(m locales.Messages) []suggestion {
	return []suggestion{
		{icons.Drive, 7, m.AiAskDisk()},
		{icons.Meter, 1, m.AiAskLoad()},
		{icons.GPU, 2, m.AiAskGPU()},
		{icons.Tmux, 3, m.AiAskTmux()},
	}
}

// chatEmpty is what shows before the first question: what the assistant
// does, the server it works on, questions to start with, and the latest
// conversations. page has the room of the chat page.
func (a *App) chatEmpty(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages, page bool) {
	size, title := float32(48), theme.Body
	if page {
		size, title = 64, theme.Title2
	}
	kit.FadeScroll(c, ui.Scroll(c.Key("aiempty")), nil).Grow(1).Shrink(1).MinHeight(0).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(theme.Space(5), theme.Space(4)).Gap(theme.Space(2)).AlignItems(ui.Center).Justify(ui.Center).Grow(1).Children(func() {
			a.sparkleTile(c, size).Margin(0, 0, theme.Space(2), 0)
			ui.Text(c, m.AiEmptyAsk()).FontSize(title).FontWeight(700).TextAlign(ui.Center).MaxWidth(520)
			if page {
				key := "chat:server"
				b := ui.ButtonBase(c.Key(key)).Label(m.AiChooseServer()).Tooltip(m.AiChooseServer()).Height(40).Padding(0, theme.Space(3), 0, theme.Space(4)).Gap(theme.Space(2)).Margin(theme.Space(2), 0).
					Radius(theme.Capsule).AlignItems(ui.Center).Background(tok.Inset).Border(1, tok.GlassEdge).Cursor(ui.CursorPointer)
				kit.HoverFill(b, tok)
				b.Children(func() {
					ui.Icon(c, icons.Host.SVG).Size(20, 20).TextColor(tok.TintAt(2))
					ui.Text(c, a.shellHostLabel(a.liveHost(cn.host))).FontSize(theme.Body).SingleLine().MaxWidth(320)
					ui.Icon(c, icons.Submenu.SVG).Size(18, 18).TextColor(tok.TextMuted)
				})
				a.DropDown(c, key, b, cn.ai.running, func() []kit.MenuEntry { return a.chatServers(cn, m) })
			}
			cols, width := 1, float32(360)
			if page {
				cols, width = 2, 560
			}
			ui.Grid(c.Key("ask")).Columns(cols).Gap(theme.Space(2.5)).FillWidth().MaxWidth(width).Margin(theme.Space(2), 0, 0, 0).Children(func() {
				for i, q := range suggestions(m) {
					b := ui.ButtonBase(c.Key("ask:"+strconv.Itoa(i))).Label(q.text).FillWidth().Padding(theme.Space(3)).Gap(theme.Space(2.5)).Radius(theme.RadiusCard).
						Background(tok.Inset).Border(1, tok.Line).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
					if page {
						b.Column().AlignItems(ui.Start).MinHeight(96).Gap(theme.Space(2))
					}
					kit.HoverFill(b, tok)
					b.Children(func() {
						kit.SoftTile(c, q.ic, tok.TintAt(q.tint), 30)
						t := ui.Text(c, q.text).FontSize(theme.Footnote)
						if !page {
							t.Grow(1).Shrink(1).MinWidth(0)
						}
					})
					if b.Clicked() && !cn.ai.running {
						a.SendAI(cn.id, q.text)
					}
				}
			})
			a.recentChats(c, cn, tok, m, width)
		})
	})
}

// chatServers choose the server the chat page works on.
func (a *App) chatServers(cn *conn, m locales.Messages) []kit.MenuEntry {
	var out []kit.MenuEntry
	for _, h := range a.store.List() {
		out = append(out, kit.MenuEntry{Icon: icons.Host, Label: a.shellHostLabel(h), Note: a.pv(h.Target()), Checked: h.ID == cn.host.ID,
			Do: func() { a.chatOn(cn, h.ID) }})
	}
	return out
}

// skillEntries are the prompts the composer's / offers: the user's, then
// the built-in ones; one chosen is written into the question.
func (a *App) skillEntries(cn *conn, m locales.Messages) []kit.MenuEntry {
	var out []kit.MenuEntry
	add := func(ic *icons.Icon, list []settings.AISkill) {
		for _, k := range list {
			out = append(out, kit.MenuEntry{Icon: ic, Label: k.Name, Do: func() {
				text := strings.TrimRight(cn.ai.input, "\n")
				if text != "" {
					text += "\n"
				}
				cn.ai.input, a.focusReq = text+k.Prompt, cn.id
			}})
		}
	}
	add(icons.Magic, a.settings.AISkills)
	if len(out) > 0 {
		out = append(out, kit.MenuSep)
	}
	add(icons.SparkleLine, builtinSkills(m))
	return append(out, kit.MenuSep, kit.MenuEntry{Icon: icons.Settings, Label: m.AiSkillsManage(), Do: a.openChatSheet(prefSkills)})
}

// roundTool is a round button of the composer, lit in tint while on.
func roundTool(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label string, tint ui.Color, on, disabled bool) ui.Element {
	b := ui.ButtonBase(c.Key("tool:"+key)).Label(label).Tooltip(label).Checked(on).Size(32, 32).Shrink(0).Radius(16).Center().Background(tok.Fill)
	fg := tok.TextMuted
	if on {
		b.Background(tint.Alpha(0.18))
		fg = tint
	}
	switch {
	case disabled:
		b.Opacity(0.4).Disabled(true)
	case b.Pressed():
		b.Background(tok.Press)
	case b.Hovered():
		fg = tok.Text
		if on {
			fg = tint
		}
		b.Border(1, tok.GlassEdge)
	}
	if !disabled {
		b.Cursor(ui.CursorPointer)
	}
	return b.Children(func() { ui.Icon(c, ic.SVG).Size(17, 17).TextColor(fg) })
}

// capsuleTool is roundTool with its name beside its icon.
func capsuleTool(c *ui.Context, tok theme.Tokens, key string, ic *icons.Icon, label, tip string, tint ui.Color, on, more bool) ui.Element {
	b := ui.ButtonBase(c.Key("tool:"+key)).Label(tip).Tooltip(tip).Checked(on).Height(32).Padding(0, theme.Space(3), 0, theme.Space(2.5)).Gap(theme.Space(1.5)).Shrink(0).
		Radius(theme.Capsule).AlignItems(ui.Center).Background(tok.Fill).Cursor(ui.CursorPointer)
	fg := tok.TextMuted
	if on {
		b.Background(tint.Alpha(0.18))
		fg = tint
	}
	switch {
	case b.Pressed():
		b.Background(tok.Press)
	case b.Hovered():
		b.Border(1, tok.GlassEdge)
	}
	return b.Children(func() {
		ui.Icon(c, ic.SVG).Size(17, 17).Shrink(0).TextColor(fg)
		ui.Text(c, label).FontSize(theme.Footnote).FontWeight(500).TextColor(fg).SingleLine().MaxWidth(170)
		if more {
			ui.Icon(c, icons.Collapse.SVG).Size(14, 14).Shrink(0).TextColor(fg)
		}
	})
}

// composerTools are the buttons under the question: files, prompts, a plan
// first, the permission, the server or the terminal it works in, and at the
// end how hard to think, and send or stop.
func (a *App) composerTools(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages, page bool) {
	steering := cn.ai.steer != nil
	key := strconv.Itoa(cn.id)
	w := a.paneBounds[cn.id].W
	wide := page && (w == 0 || w >= 720)
	if roundTool(c, tok, "attach", icons.Add, m.AiAttach(), tok.Accent, false, steering || a.p.PickFiles == nil).Clicked() {
		a.pickAttach(cn, m)
	}
	skills := roundTool(c, tok, "skills", icons.Slash, m.AiSkillsPage(), tok.Accent, a.MenuOpen("aiskills:"+key), steering)
	a.DropDown(c, "aiskills:"+key, skills, steering, func() []kit.MenuEntry { return a.skillEntries(cn, m) })
	var plan ui.Element
	if wide {
		plan = capsuleTool(c, tok, "plan", icons.Plan, m.AiPlan(), m.AiPlanNote(), tok.Accent, cn.ai.plan, false)
	} else {
		plan = roundTool(c, tok, "plan", icons.Plan, m.AiPlan()+": "+m.AiPlanNote(), tok.Accent, cn.ai.plan, false)
	}
	if plan.Clicked() && !cn.ai.running {
		cn.ai.plan = !cn.ai.plan
		a.refreshMode(cn)
	}
	a.modeTool(c, cn, tok, m, wide)
	if page {
		server := capsuleTool(c, tok, "server", icons.Host, a.shellHostLabel(a.liveHost(cn.host)), m.AiChooseServer(), tok.TintAt(2), true, true)
		a.DropDown(c, "aiserver:"+key, server, cn.ai.running, func() []kit.MenuEntry { return a.chatServers(cn, m) })
	}
	if cn.ai.agent == "builtin" && !isLocal(cn.host.ID) && cn.ai.link != 0 {
		if roundTool(c, tok, "interm", icons.Terminal, m.AiRunInTerminal(), tok.Success, cn.ai.inTerm, cn.ai.running).Clicked() {
			a.SetAITerminal(cn.id, !cn.ai.inTerm)
		}
	}
	ui.Spacer(c).Shrink(1)
	fit := aiFull
	if !wide {
		fit = aiIcons
	}
	if cn.ai.agent == "builtin" {
		a.effortChip(c, cn, tok, m, fit)
	} else {
		a.acpOptionChips(c, cn, tok, m, fit)
	}
	empty := strings.TrimSpace(cn.ai.input) == "" && len(cn.ai.attach) == 0
	label := m.AiSend()
	if cn.ai.running {
		if roundTool(c, tok, "stop", icons.Halt, m.StopAI(), tok.Danger, true, false).Clicked() {
			a.StopAI(cn.id)
			return
		}
		if empty {
			return
		}
		label = m.AiSendNow()
	}
	off := empty || cn.ai.sendBlocked() || a.unlistedModel(cn) != nil
	b := ui.ButtonBase(c.Key("tool:send")).Label(label).Tooltip(label).Size(34, 34).Shrink(0).Radius(17).Center().Disabled(off)
	fg := tok.AccentText
	switch {
	case off:
		b.Background(tok.Fill)
		fg = tok.TextMuted
	case b.Pressed():
		b.Background(tok.AccentPressed).Cursor(ui.CursorPointer)
	case b.Hovered():
		b.Background(tok.AccentHover).Cursor(ui.CursorPointer)
	default:
		b.Background(tok.Accent).Cursor(ui.CursorPointer)
	}
	if !off {
		kit.AccentFill(c, b, 17)
	}
	b.Children(func() { ui.Icon(c, icons.ArrowUp.SVG).Size(20, 20).TextColor(fg) })
	if b.Clicked() && !off {
		a.sendAI(cn)
	}
}

// modeTool is what the assistant may do without asking, in its color, and
// chooses another. Full access asks to be confirmed first.
func (a *App) modeTool(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages, wide bool) {
	cur := a.modeOf(cn)
	ic := icons.ModeAsk
	for _, md := range aiModes {
		if md.mode == cur {
			ic = md.icon
		}
	}
	name, _ := modeName(m, cur)
	var el ui.Element
	if wide {
		el = capsuleTool(c, tok, "mode", ic, name, m.AiPermission(), modeTint(tok, cur), true, true)
	} else {
		el = roundTool(c, tok, "mode", ic, m.AiChipValue(m.AiPermission(), name), modeTint(tok, cur), true, false)
	}
	a.DropDown(c, "aimode:"+strconv.Itoa(cn.id), el, false, func() []kit.MenuEntry {
		out := make([]kit.MenuEntry, 0, len(aiModes))
		for _, md := range aiModes {
			mode := md.mode
			name, note := modeName(m, mode)
			out = append(out, kit.MenuEntry{Icon: md.icon, Tint: modeTint(tok, mode), Label: name, Note: note,
				Checked: mode == cur, Danger: mode == policy.ModeFull, Disabled: cn.ai.plan && mode != policy.ModeAsk,
				Do: func() { a.setPaneMode(cn, string(mode)) }})
		}
		return out
	})
}
