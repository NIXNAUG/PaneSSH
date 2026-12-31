package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/settings"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The More page: the tools, what is changed most in place, and the pages
// of the settings, which open over it (settings_group.go).

func (a *App) shellMorePage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	ui.Column(c.Key("shellmore")).Fill().MinHeight(0).Children(func() {
		ui.Row(c.Key("shellhead")).FillWidth().Shrink(0).Padding(theme.Space(1), theme.Space(5), theme.Space(3), theme.Space(5)).Justify(ui.Center).Children(func() {
			ui.Row(c).FillWidth().MaxWidth(pageWidth).Padding(0, theme.Space(1)).Children(func() {
				ui.Text(c, m.ShellMore()).FontSize(theme.Large).FontWeight(700).SingleLine()
			})
		})
		a.pageScroll(c, "shellscroll", func() {
			if a.prefSearch.query != "" {
				a.settingsResults(c, m, tok, settingsMatches(m, a.prefSearch.query))
				return
			}
			a.moreTools(c, m, tok)
			a.moreQuick(c, m, tok)
			for _, g := range prefGroups(m) {
				if g.hidden {
					continue
				}
				a.settingsSection(c, tok, g.title, func(sg *settingsGroup) {
					for _, it := range g.items {
						if sg.open(it.title, "", a.prefSummary(m, it.page), func() { kit.TintTile(c, it.icon, tok.TintAt(it.tint), tileSize) }) {
							a.openSettings(it.page)
							c.Invalidate()
						}
					}
				})
			}
		})
	})
}

// moreTools are what the More page opens beside the settings.
func (a *App) moreTools(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	a.settingsSection(c, tok, m.ShellTools(), func(g *settingsGroup) {
		tile := func(ic *icons.Icon, tint int) func() {
			return func() { kit.TintTile(c, ic, tok.TintAt(tint), tileSize) }
		}
		if g.open(m.AiChatPage(), "", "", tile(icons.Sparkle, 3)) {
			a.openChatPage()
			c.Invalidate()
		}
		if g.open(m.LocalTerminal(), "", "", tile(icons.LocalShell, 4)) {
			a.shellOpenLocalTerminal()
			c.Invalidate()
		}
	})
}

// moreQuick are the settings changed most, in place.
func (a *App) moreQuick(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	s, changed := a.settings, false
	a.settingsSection(c, tok, m.ShellApp(), func(g *settingsGroup) {
		codes := append([]string{""}, settings.Languages...)
		names := make([]string, len(codes))
		for i, l := range codes {
			names[i] = languageNames[l]
		}
		names[0] = m.LanguageAuto()
		g.choice("more:lang", m.Language(), "", codes, names, &s.Language, &changed)
		g.skinRow("more:skin", m, &s, &changed)
		g.row(m.ThemeMode(), "", func() {
			if md, ok := a.themeSwitch(c, m); ok {
				s.Theme, changed = md, true
			}
		})
		g.row(m.ShellCardStyle(), "", func() {
			styles := []string{"", settings.MetricCardCompact}
			i := max(slices.Index(styles, s.MetricCard), 0)
			if kit.Segmented(c.Key("more:card"), &i, false, m.ShellCardFull(), m.ShellCardCompact()).Label(m.ShellCardStyle()).Changed() {
				s.MetricCard, changed = styles[i], true
			}
		})
		g.toggleNot("more:autoconnect", m.ShellAutoConnect(), "", &s.ConnectOnDemand, &changed)
		g.toggleNot("more:rememberpage", m.ShellRememberPage(), "", &s.ForgetPage, &changed)
	})
	if changed {
		if err := a.ApplySettings(s); err != nil {
			a.shellError(err)
		}
	}
}

// prefSummary is what the More page says of page p at the end of its row.
func (a *App) prefSummary(m locales.Messages, p prefPage) string {
	count := func(n int) string {
		if n == 0 {
			return ""
		}
		return m.CountOf(n)
	}
	switch p {
	case prefAI:
		if pr := a.providerByID(a.defaultProvider()); pr != nil {
			return pr.Model
		}
		return m.AiNoProviderShort()
	case prefAgents:
		if a.settings.MCPEnabled {
			return m.StateOn()
		}
		return m.StateOff()
	case prefServers:
		return count(len(a.store.List()))
	case prefCredentials:
		return count(len(a.store.Credentials()))
	case prefProxies:
		return count(len(a.store.Proxies()))
	case prefAbout:
		if r := a.updateOffered(); r != nil {
			return m.UpdateAvailable(r.Version)
		}
		return a.p.Version
	}
	return ""
}

// prefServers lists every server, to edit or remove it; its page and its
// terminals are the other pages' of the dashboard.
func (a *App) prefServers(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	hosts := slices.DeleteFunc(a.shellHosts(), func(h assets.Host) bool { return isLocal(h.ID) })
	a.settingsSection(c, tok, "", func(g *settingsGroup) {
		if len(hosts) == 0 {
			g.empty(m.ShellNoHosts())
		}
		for _, h := range hosts {
			name := a.shellHostLabel(h)
			g.row(name, a.pv(h.Target()), func() {
				if kit.ClickIcon(c, "server:edit:"+h.ID, icons.Edit, m.EditHost()) {
					a.editHost(&h)
				}
				if (kit.IconButton{Icon: icons.Delete, Label: m.Delete(), Danger: true}).Clicked(c, "server:del:"+h.ID) {
					a.deleteID, a.deleting = h.ID, true
				}
			}, func() { hostGlyph(c, tok, h, tileSize) })
		}
		if g.act(icons.AddCircle, m.ShellAdd(), false, false) {
			a.editHost(nil)
		}
		if !a.p.Phone && g.act(icons.Import, m.ImportSSHConfig(), false, false) {
			a.OpenImport(m, "")
		}
	})
}
