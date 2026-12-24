package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// hostGroup is a group of servers as the pages list them.
type hostGroup struct {
	name  string // "" for the servers in none
	hosts []assets.Host
}

// byGroup parts hosts, keeping their order in each group, by the groups'
// names; the servers in none come last.
func byGroup(hosts []assets.Host) []hostGroup {
	at := map[string]int{}
	var out []hostGroup
	for _, h := range hosts {
		i, ok := at[h.Group]
		if !ok {
			i = len(out)
			at[h.Group] = i
			out = append(out, hostGroup{name: h.Group})
		}
		out[i].hosts = append(out[i].hosts, h)
	}
	slices.SortStableFunc(out, func(x, y hostGroup) int {
		switch {
		case x.name == "":
			return 1
		case y.name == "":
			return -1
		}
		return strings.Compare(strings.ToLower(x.name), strings.ToLower(y.name))
	})
	return out
}

// grouped reports whether the servers of groups are parted by name at all.
func grouped(groups []hostGroup) bool {
	return len(groups) > 1 || len(groups) == 1 && groups[0].name != ""
}

// eachGroup draws the servers of a page: what body draws of each group,
// under its name when any of them is in one.
func (a *App) eachGroup(c *ui.Context, m locales.Messages, tok theme.Tokens, hosts []assets.Host, body func(g hostGroup)) {
	groups := byGroup(hosts)
	ui.Column(c.Key("hostgroups")).FillWidth().Gap(theme.Space(4)).Children(func() {
		for _, g := range groups {
			ui.Column(c.Key("hostgroup:" + g.name)).FillWidth().Gap(theme.Space(2.5)).Children(func() {
				if grouped(groups) {
					a.groupHead(c, m, tok, g)
				}
				body(g)
			})
		}
	})
}

// groupHead names a group over its servers; its button and a right click
// open its menu.
func (a *App) groupHead(c *ui.Context, m locales.Messages, tok theme.Tokens, g hostGroup) {
	title := m.Ungrouped()
	if g.name != "" {
		title = strings.ReplaceAll(g.name, assets.GroupSep, " / ")
	}
	entries := func() []kit.MenuEntry {
		return []kit.MenuEntry{
			{Icon: icons.Edit, Label: m.EditGroup(), Do: func() { a.openGroupForm(g.name, "") }},
			{Icon: icons.Delete, Label: m.DeleteGroup(), Danger: true, Do: func() { a.groupDelete, a.groupDeleting = g.name, true }},
		}
	}
	row := ui.Row(c.Key("grouphead")).FillWidth().Height(28).Shrink(0).Padding(0, theme.Space(2), 0, theme.Space(4)).Gap(theme.Space(2)).AlignItems(ui.Center)
	row.Children(func() {
		groupGlyph(c, tok, a.store.GroupLook(g.name), 16)
		ui.Text(c, title).FontSize(theme.Body).FontWeight(600).TextColor(tok.TextMuted).SingleLine().Shrink(1).MinWidth(0)
		ui.Text(c, strconv.Itoa(len(g.hosts))).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine().Shrink(0)
		if g.name != "" {
			a.MenuButton(c, "group:"+g.name, kit.IconButton{Icon: icons.More, Label: m.GroupActions(title), Size: kit.Small}, entries)
		}
	})
	if g.name != "" {
		a.ContextMenu(row, entries)
	}
}

// groupForm is the group sheet: a new group or subgroup, or a group
// edited, its name and its look.
type groupForm struct {
	// old is the group renamed, "" for a new one
	old string
	// parent is the group of a subgroup, "" for a top-level group; name
	// is the group's own name, without it
	parent, name string
	// icon and color are the group's look (assets.GroupLook), "" for the
	// folder; emoji is the text typed for its icon
	icon, color, emoji string
	// host is moved into the new group once it is made, when the sheet
	// was opened from its menu
	host string
	err  string
}

func (a *App) openGroupForm(old, host string) {
	f := &groupForm{old: old, parent: assets.GroupParent(old), name: assets.GroupLeaf(old), host: host}
	if old != "" {
		look := a.store.GroupLook(old)
		f.icon, f.color = look.Icon, look.Color
		if !strings.HasPrefix(look.Icon, assets.IconPrefix) {
			f.emoji = look.Icon
		}
	}
	a.group, a.grouping = f, true
}

// look is the group's look as the sheet has it so far.
func (f *groupForm) look() assets.GroupLook { return assets.GroupLook{Icon: f.icon, Color: f.color} }

// SaveGroup makes or edits the group of the sheet.
func (a *App) SaveGroup(m locales.Messages) bool {
	f := a.group
	if f == nil {
		return false
	}
	if strings.Contains(f.name, assets.GroupSep) {
		f.err = m.GroupNameSlash()
		return false
	}
	path := f.name
	if f.parent != "" {
		path = assets.SubGroup(f.parent, strings.TrimSpace(f.name))
	}
	var err error
	if f.old == "" {
		err = a.store.AddGroupLook(path, f.look())
	} else {
		err = a.store.EditGroup(f.old, path, f.look())
	}
	if err != nil {
		var fe *assets.FieldError
		switch {
		case errors.As(err, &fe) && fe.Reason == "taken":
			f.err = m.GroupTaken()
		case errors.As(err, &fe) && fe.Reason == "inside":
			f.err = m.GroupIntoItself()
		case errors.As(err, &fe):
			f.err = m.RequiredField(m.FieldGroup())
		default:
			f.err = m.ErrGeneric(err.Error())
		}
		return false
	}
	name := assets.CleanGroup(path) // as the store saved it
	for _, g := range a.store.Groups() {
		if strings.EqualFold(g, name) {
			name = g
		}
	}
	if f.host != "" {
		a.store.SetGroup(f.host, name)
	}
	a.group, a.grouping = nil, false
	return true
}

func (a *App) groupView(c *ui.Context, m locales.Messages) {
	if f := a.group; f != nil {
		tok := kit.Tokens(c)
		kit.Sheet(kit.Modal(c, &a.grouping, func() {
			ui.Column(c).Gap(18).Width(kit.SheetWidth(c, 460)).Children(func() {
				title := m.NewGroup()
				switch {
				case f.old != "":
					title = m.EditGroup()
				case f.parent != "":
					title = m.NewSubgroup()
				}
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					// The group's icon as it will look.
					ui.Box(c).Size(36, 36).Shrink(0).Radius(theme.RadiusControl).Background(tok.Fill).Center().Children(func() {
						groupGlyph(c, tok, f.look(), 20)
					})
					ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
						kit.SheetTitle(c, title)
						if f.parent != "" {
							ui.Text(c, m.SubgroupOf(f.parent)).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
						}
					})
				})
				ui.Form(c, func() {
					ui.Field(c, m.FieldGroup(), func() {
						in := kit.TextInput(c.Key("g:name"), &f.name).Placeholder(m.GroupPlaceholder()).AutoFocus()
						a.groupHold.Apply(c, f, in)
						if in.Submitted() {
							a.SaveGroup(m)
						}
					})
					ui.Field(c, m.FieldAppearance(), func() {
						a.lookFields(c, m, tok, &f.icon, &f.emoji, &f.color, m.GroupFolderIcon(), m.GroupDefaultColor())
					})
				})
				if f.err != "" {
					ui.Text(c, f.err).FontSize(theme.Footnote).TextColor(tok.Danger)
				}
				ui.Row(c).Gap(8).Children(func() {
					ui.Spacer(c)
					if kit.Pill(c, m.Cancel(), false, false, false) {
						a.grouping = false
					}
					if kit.Pill(c, m.Save(), true, false, false) {
						a.SaveGroup(m)
					}
				})
			})
		}), tok)
		if !a.grouping {
			a.group = nil
		}
	}
	if a.groupDeleting {
		msg := m.DeleteGroupConfirm(a.groupDelete)
		if slices.ContainsFunc(a.store.Groups(), func(g string) bool { return assets.GroupParent(g) == a.groupDelete }) {
			msg = m.DeleteGroupTreeConfirm(a.groupDelete)
		}
		switch ui.AlertDialog(c, &a.groupDeleting, m.DeleteGroup(), msg, m.Cancel(), m.Delete()) {
		case 1:
			if err := a.store.DeleteGroup(a.groupDelete); err != nil {
				c.AddToast(ui.Toast{Title: m.ErrGeneric(err.Error()), Type: "error"})
			}
		}
	}
}
