package app

import (
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The page adding or editing an SSH server: the few fields a server
// needs, then its options in folded groups. It edits the same draft
// (hostForm) as the editor's sheet, and saves it the same way; the sheet
// has every option, and all there is for the other protocols.

// hostPage is what the page keeps of its own with the draft.
type hostPage struct {
	on bool // the draft shows in the page, not in the sheet
	// showPassword draws the password typed; more and start unfold the
	// advanced options and the startup commands
	showPassword, more, start bool
}

// shellFormOpen reports whether the page of the form shows.
func (a *App) shellFormOpen() bool {
	return a.form != nil && a.form.page.on
}

// editHost is the user adding a server (h nil) or editing h: in the page
// where it can show, else in the editor's sheet.
func (a *App) editHost(h *assets.Host) {
	if h != nil && (h.Auth == assets.AuthKey || (h.Startup || h.PreConnect)) && !a.unlocked() {
		a.withSecrets(func() { a.editHost(h) }) // as openEditor waits
		return
	}
	a.openEditor(h)
	f := a.form
	if f == nil {
		return
	}
	m := locales.In(i18n.Locale())
	f.page = hostPage{on: true, start: f.startup != ""}
	if f.isNew && f.from == "" && f.promote == "" {
		f.auth = m.CredKindPassword()
	}
}

func (a *App) shellHostForm(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	f := a.form
	title := m.ShellAdd()
	switch {
	case f.promote != "":
		title = m.SaveAsHost()
	case !f.isNew:
		title = m.EditHost()
	}
	if f.auth == "" {
		f.auth = a.authLabel(m, f.orig)
	}
	head := func() {
		ui.Text(c, title).FontSize(theme.Title2).FontWeight(600).SingleLine().Grow(1).Shrink(1).MinWidth(0).TextAlign(ui.Center)
	}
	if a.p.Phone {
		head = nil // the top bar has it
	}
	shellPageWith(c, "hostform", head, func() {
		ui.Column(c.Key("formbody")).Gap(theme.Space(3)).FillWidth().Children(func() {
			for i, text := range []string{f.err, f.secret.err} {
				if text != "" {
					kit.Notice(c, []string{"form:err", "form:secreterr"}[i], icons.Warning, tok.Danger, text)
				}
			}
			kit.Group(c, tok, "form:main", func() {
				in := a.formLine(c, m, tok, "name", m.FieldName(), "gpu-server", &f.name)
				a.editorHold.Apply(c, f, in)
				kit.RowLine(c, tok, "address", 18)
				a.formLine(c, m, tok, "address", m.FieldHost(), m.ShellAddressHint(), &f.address)
				kit.RowLine(c, tok, "port", 18)
				a.formLine(c, m, tok, "port", m.FieldPort(), "22", &f.port)
				kit.RowLine(c, tok, "user", 18)
				a.formLine(c, m, tok, "user", m.FieldUser(), "root", &f.user)
				kit.RowLine(c, tok, "auth", 18)
				a.formAuth(c, m, tok, f)
			})
			if formFold(c, tok, "form:adv", m.Advanced(), &f.page.more) {
				a.formAdvanced(c, m, tok, f)
			}
			if formFold(c, tok, "form:start", m.StartupCommands(), &f.page.start) {
				kit.Group(c, tok, "form:startup", func() {
					ui.Column(c).FillWidth().Padding(theme.Space(4)).Gap(theme.Space(2)).Children(func() {
						kit.TextArea(c.Key("f:startup"), &f.startup).Label(m.StartupCommands()).
							Placeholder("source ~/.venv/bin/activate").Font(a.termFamily()).FillWidth().Height(120)
					})
				})
			}
			ui.Row(c.Key("form:end")).FillWidth().Gap(theme.Space(2)).Margin(theme.Space(2), 0, 0, 0).Children(func() {
				if !f.isNew && kit.Pill(c, m.Delete(), false, true, false) {
					a.deleteID, a.deleting = f.orig.ID, true
					a.editing = false
				}
				ui.Spacer(c)
				if kit.Pill(c, m.Cancel(), false, false, false) {
					a.editing = false
				}
				if kit.Pill(c, m.Save(), true, false, false) {
					a.SaveForm(m)
				}
			})
		})
	})
}

// formRow is a line of the form: its label, and its control at the end.
func formRow(c *ui.Context, key, label string, control func()) {
	ui.Row(c.Key("form:"+key)).FillWidth().Shrink(0).MinHeight(52).Padding(theme.Space(1.5), theme.Space(4), theme.Space(1.5), theme.Space(4.5)).Gap(theme.Space(4)).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(theme.Body).SingleLine().Shrink(0)
		ui.Row(c.Key("control")).Grow(1).Shrink(1).MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Gap(theme.Space(2)).Children(control)
	})
}

// formInput is a borderless input against the end of its row.
func formInput(c *ui.Context, key, label, hint string, value *string) ui.Element {
	return kit.Literal(ui.TextInputBase(c.Key("f:"+key), value)).Label(label).Placeholder(hint).FontSize(theme.Body).
		TextAlign(ui.End).Grow(1).Shrink(1).MinWidth(80).Height(34)
}

// formLine is a row with a text input, which Enter saves from.
func (a *App) formLine(c *ui.Context, m locales.Messages, tok theme.Tokens, key, label, hint string, value *string) (in ui.Element) {
	formRow(c, key, label, func() {
		in = formInput(c, key, label, hint, value)
		if in.Submitted() {
			a.SaveForm(m)
		}
	})
	return in
}

// formFold is the head of a group of options that opens under it.
func formFold(c *ui.Context, tok theme.Tokens, key, title string, open *bool) bool {
	b := ui.ButtonBase(c.Key(key)).Label(title).Expanded(*open).FillWidth().Height(44).Shrink(0).Padding(0, theme.Space(4), 0, theme.Space(4.5)).
		Radius(theme.RadiusControl).AlignItems(ui.Center).Justify(ui.SpaceBetween).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(tok.Hover)
	}
	b.Children(func() {
		kit.Ink(c, ui.Text(c, title).FontSize(theme.Body).FontWeight(500).TextColor(tok.Accent).SingleLine())
		ic := icons.Submenu
		if *open {
			ic = icons.Collapse
		}
		ui.Icon(c, ic.SVG).Size(22, 22).TextColor(tok.Text)
	})
	if b.Clicked() {
		*open = !*open
	}
	return *open
}

// formAuth is how the server is logged in to: with a password or a
// private key saved for it, or another way, asked each time unless the
// login row chose one.
func (a *App) formAuth(c *ui.Context, m locales.Messages, tok theme.Tokens, f *hostForm) {
	other := a.askLabel(m)
	i := 2
	switch f.auth {
	case m.CredKindPassword():
		i = 0
	case m.CredKindKey():
		i = 1
	default:
		other = f.auth
	}
	labels := []string{m.CredKindPassword(), m.CredKindKey(), other}
	ui.Column(c.Key("form:auth")).FillWidth().Padding(theme.Space(2.5), theme.Space(4)).Children(func() {
		wide := segmentedWide(c, tok, "f:authkind", &i, labels)
		if wide.Changed() {
			f.auth = labels[i]
		}
	})
	s := &f.secret
	switch f.auth {
	case m.CredKindPassword():
		kit.RowLine(c, tok, "password", 18)
		hint := m.ShellPasswordHint()
		if f.orig.Auth == assets.AuthPassword {
			hint = m.PasswordUnchanged()
		}
		formRow(c, "password", m.FieldPassword(), func() {
			in := formInput(c, "password", m.FieldPassword(), hint, &s.password)
			if !f.page.showPassword {
				in.Password()
			}
			if in.Submitted() {
				a.SaveForm(m)
			}
			ic, label := icons.ShowHidden, m.ShellShowPassword()
			if f.page.showPassword {
				ic, label = icons.Privacy, m.ShellHidePassword()
			}
			if (kit.IconButton{Icon: ic, Label: label, Size: 20, Prominent: true}).Clicked(c, "f:eye") {
				f.page.showPassword = !f.page.showPassword
			}
		})
	case m.CredKindKey():
		kit.RowLine(c, tok, "key", 18)
		ui.Column(c.Key("form:key")).FillWidth().Padding(theme.Space(3), theme.Space(4)).Children(func() { a.keyPicker(c, m, tok, s) })
		if s.encrypted() || s.genKey != nil {
			kit.RowLine(c, tok, "passphrase", 18)
			formRow(c, "passphrase", m.FieldPassphrase(), func() {
				formInput(c, "passphrase", m.FieldPassphrase(), m.PasswordUnchanged(), &s.passphrase).Password()
			})
		}
	}
}

// segmentedWide is a segmented choice as wide as its row.
func segmentedWide(c *ui.Context, tok theme.Tokens, key string, selected *int, labels []string) ui.Element {
	parts := ui.SegmentedBase(c.Key(key), selected, len(labels))
	kit.Pointer(parts.Track).FillWidth().AlignItems(ui.Stretch).Height(36).Padding(2).Radius(theme.Capsule).Background(tok.Fill).Children(func() {
		for i, label := range labels {
			el := kit.Pointer(parts.Segment(i)).Label(label).Grow(1).Shrink(1).Basis(0).MinWidth(0).Radius(theme.Capsule).Center()
			col := tok.TextMuted
			switch {
			case i == *selected:
				el.Background(tok.Text.Alpha(0.22))
				col = tok.Text
			case el.Hovered():
				el.Background(tok.Hover)
			}
			el.Children(func() { ui.Text(c, label).FontSize(theme.Footnote).FontWeight(500).TextColor(col).SingleLine() })
		}
	})
	return parts.Track
}

// formAdvanced are the options most servers do without.
func (a *App) formAdvanced(c *ui.Context, m locales.Messages, tok theme.Tokens, f *hostForm) {
	kit.Group(c, tok, "form:advanced", func() {
		formRow(c, "login", m.FieldAuth(), func() {
			var labels []string

			labels = append(labels, m.NewCredentialChoice())
			prev := f.auth
			if kit.Select(c.Key("f:auth"), &f.auth, labels).Label(m.FieldAuth()).Changed() && f.auth == m.NewCredentialChoice() {
				// The credential's sheet comes over the page, and hands back
				// the one it saved.
				f.auth = prev
				a.openCredForm(nil, f)
				a.editing = false
			}
		})
		kit.RowLine(c, tok, "tmux", 18)
		a.formLine(c, m, tok, "tmux", m.ShellAutoTmux(), m.TmuxAutoAttachPlaceholder(), &f.tmux)
		kit.RowLine(c, tok, "remotedir", 18)
		a.formLine(c, m, tok, "remotedir", m.ShellFilesDir(), "~", &f.remoteDir)
		kit.RowLine(c, tok, "termdir", 18)
		a.formLine(c, m, tok, "termdir", m.ShellTerminalDir(), "~", &f.termDir)
		kit.RowLine(c, tok, "metrics", 18)
		formRow(c, "metrics", m.ShellEnableMetrics(), func() {
			on := f.metricsIdx != 2
			if kit.Switch(c.Key("f:metrics"), &on).Label(m.ShellEnableMetrics()).Changed() {
				f.metricsIdx = map[bool]int{true: 0, false: 2}[on]
			}
		})
		kit.RowLine(c, tok, "group", 18)
		formRow(c, "group", m.FieldGroup(), func() {
			opts := append([]string{m.NoGroup()}, a.store.Groups()...)
			cur := f.group
			if cur == "" {
				cur = opts[0]
			}
			if kit.Select(c.Key("f:group"), &cur, opts).Label(m.FieldGroup()).Changed() {
				if f.group = cur; cur == opts[0] {
					f.group = ""
				}
			}
		})
		if len(f.jumps) < 2 {
			// A chain of jump hosts is put in order in the sheet.
			kit.RowLine(c, tok, "jump", 18)
			formRow(c, "jump", m.ShellJumpHost(), func() { a.formJump(c, m, f) })
		}
		kit.RowLine(c, tok, "proxy", 18)
		formRow(c, "proxy", m.FieldProxy(), func() {
			a.proxySelect(c.Key("f:proxy"), m, &f.proxy, proxyPick{owner: f,
				leave: func() { a.editing = false },
				back: func(id string) {
					a.form, a.editing = f, true
					if id != "" {
						f.proxy = id
					}
				}})
		})
		kit.RowLine(c, tok, "look", 18)
		ui.Column(c.Key("form:look")).FillWidth().Padding(theme.Space(3), theme.Space(4), theme.Space(3), theme.Space(4.5)).Gap(theme.Space(2)).Children(func() {
			ui.Text(c, m.FieldAppearance()).FontSize(theme.Body).SingleLine()
			a.lookFields(c, m, hostTint(tok, f.look()), &f.icon, &f.color, m.AutoIcon(), m.AutoColor())
		})
		kit.RowLine(c, tok, "all", 18)
		b := kit.ListRow(c, tok, "form:all", m.ShellAllOptions()).MinHeight(52)
		b.Children(func() {
			kit.Ink(c, ui.Text(c, m.ShellAllOptions()).FontSize(theme.Body).TextColor(tok.Accent).SingleLine())
			ui.Spacer(c)
			kit.Chevron(c, tok)
		})
		if b.Clicked() {
			f.page.on = false // the sheet takes the draft from here
		}
	})
}

// formJump chooses the host the server is reached through, or none.
func (a *App) formJump(c *ui.Context, m locales.Messages, f *hostForm) {
	_, ids := a.hostChoices()
	opts := []string{""}
	for _, id := range ids {
		if id != f.orig.ID {
			opts = append(opts, id)
		}
	}
	cur := ""
	if len(f.jumps) > 0 {
		cur = f.jumps[0]
	}
	if kit.SelectWith(c.Key("f:jump"), &cur, opts, a.hostSelectContent(c, m.ProxyNone())).Label(m.ShellJumpHost()).Changed() {
		if f.jumps = nil; cur != "" {
			f.jumps = []string{cur}
		}
	}
}
