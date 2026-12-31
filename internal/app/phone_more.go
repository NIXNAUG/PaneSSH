package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// phonePrefs are the pages of the settings that a phone has, in their order
// on the More page.
var phonePrefs = []prefPage{prefAI, prefChat, prefServers, prefCredentials, prefKnownHosts, prefProxies, prefBackup, prefAbout}

// phoneMore is the More page: what a phone lets one set, and the pages of
// the settings it has.
func (a *App) phoneMore(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	s, changed := a.settings, false
	a.pageScroll(c, "phonemore", func() {
		a.settingsSection(c, tok, m.ShellApp(), func(g *settingsGroup) {
			codes := append([]string{""}, settings.Languages...)
			names := make([]string, len(codes))
			for i, l := range codes {
				names[i] = languageNames[l]
			}
			names[0] = m.LanguageAuto()
			g.choice("phone:lang", m.Language(), "", codes, names, &s.Language, &changed)
			modes, labels := []string{}, []string{m.ThemeAuto(), m.ThemeLight(), m.ThemeDark()}
			for _, md := range theme.Modes {
				modes = append(modes, string(md))
			}
			md := string(s.Theme)
			g.choice("phone:theme", m.ThemeMode(), "", modes, labels, &md, &changed)
			s.Theme = theme.Mode(md)
			g.toggleNot("phone:autoconnect", m.ShellAutoConnect(), "", &s.ConnectOnDemand, &changed)
			g.toggle("phone:privacy", m.PrivacyMode(), "", &s.Privacy, &changed)
		})
		a.settingsSection(c, tok, m.Terminal(), func(g *settingsGroup) {
			g.row(m.FontSize(), "", func() {
				step := func(key string, ic *icons.Icon, label string, by int) {
					n := s.TerminalFontSize + by
					off := n < settings.MinFontSize || n > settings.MaxFontSize
					if (kit.IconButton{Icon: ic, Label: label, Size: 24, Disabled: off}).Clicked(c, key) {
						s.TerminalFontSize, changed = n, true
					}
				}
				step("phone:smaller", icons.ZoomOut, m.PhoneTextSmaller(), -1)
				ui.Textf(c, "%d", s.TerminalFontSize).FontSize(theme.Body).MinWidth(24).TextAlign(ui.Center)
				step("phone:larger", icons.ZoomIn, m.PhoneTextLarger(), 1)
			})
			g.row(m.PhoneScreenOn(), "", func() {
				if kit.Switch(c.Key("phone:screenon"), &s.PhoneScreenOn).Label(m.PhoneScreenOn()).Changed() {
					changed = true
				}
			}, func() { kit.TintTile(c, icons.Light, tok.TintAt(4), tileSize) })
			g.toggle("phone:reconnect", m.AutoReconnect(), "", &s.AutoReconnect, &changed)
		})
		for _, gr := range prefGroups(m) {
			items := slices.DeleteFunc(slices.Clone(gr.items), func(it prefItem) bool { return !slices.Contains(phonePrefs, it.page) })
			if len(items) == 0 {
				continue
			}
			a.settingsSection(c, tok, gr.title, func(g *settingsGroup) {
				for _, it := range items {
					if g.open(it.title, "", a.prefSummary(m, it.page), func() { kit.TintTile(c, it.icon, tok.TintAt(it.tint), tileSize) }) {
						a.openSettings(it.page)
						c.Invalidate()
					}
				}
			})
		}
	})
	if changed {
		if err := a.ApplySettings(s); err != nil {
			a.shellError(err)
		}
	}
}
