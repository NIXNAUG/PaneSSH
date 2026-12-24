package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The assistant on a phone fills the page: opened from the bar at the
// bottom it is a chat about a server, and from a terminal one about that
// terminal, whose tab it shares as the desktop's pane does, so that it reads
// the terminal's screen and types into it. Only the built-in assistant is
// there: a phone runs no other agents.

// phoneChatBar is the top bar over the assistant cn: the model it asks over
// the server it works on, a new conversation, and the rest.
func (a *App) phoneChatBar(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	ui.Column(c.Key("title")).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Start).Children(func() {
		a.chatModel(c, cn, tok, m, theme.Body)
		ui.Row(c).Padding(0, theme.Space(2)).MinWidth(0).Children(func() { a.chatStatus(c, cn, tok, m) })
	})
	idle := !cn.ai.running && len(cn.ai.items) > 0
	if idle && phoneButtonEl(c, tok, "phone:newchat", icons.Compose, m.AiNewChat(), false).Clicked() {
		a.NewChat(cn.id)
	}
	a.phoneMenu(c, m, tok, "phone:chat", func() []kit.MenuEntry {
		out := slices.DeleteFunc(a.chatEntries(cn, m), func(e kit.MenuEntry) bool {
			return e.Label == m.AiBackend()
		})
		for i := range out {
			// The settings are pages here, not sheets over the chat.
			switch out[i].Label {
			case m.AiModelsPage():
				out[i].Do = func() { a.openSettings(prefAI) }
			case m.AiChatSettings():
				out[i].Do = func() { a.openSettings(prefChat) }
			case m.AiSkillsPage():
				out[i].Do = func() { a.openSettings(prefSkills) }
			}
		}
		return out
	})
}

// phoneChat is the assistant cn, pane n of tab t.
func (a *App) phoneChat(c *ui.Context, m locales.Messages, tok theme.Tokens, t *layout.Tab, n *layout.Node, cn *conn) {
	a.aiReady(c, t, n, cn)
	if cn.ai.agent != "builtin" {
		a.setAIAgent(cn, "builtin")
	}
	if a.focusReq == cn.id {
		a.focusReq = 0 // the keyboard waits for a tap
	}
	alone := a.tabPane(t, layout.Terminal) == nil
	page := ui.Column(c.Key("phonechat")).Fill().MinHeight(0)
	a.paneBounds[cn.id] = page.Bounds()
	page.Children(func() {
		a.chatConfirm(c, cn, m)
		a.aiTimeline(c, cn, tok, m, alone)
		a.aiComposer(c, cn, tok, m, false)
	})
}
