package app

import (
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/remote/sftpsvc"
	"panessh/internal/ui/fileicons"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The files of a server on a phone are a list of rows: a tap opens a
// folder or a file, and a hold, or the button at the end of a row, what can
// be done with it. The bar over them says where they are, each folder a tap
// away. What it opens, asks and transfers is the desktop's files pane's.

// phoneList is the list of the folder dir on a phone, and how far it is
// scrolled.
type phoneList struct {
	dir  string
	list ui.ListState
}

// phoneRowHeight is the height of a row of the files.
const phoneRowHeight = 58

// phoneFilesBack goes to the folder above the one files pane cn shows, up
// to where it started.
func (a *App) phoneFilesBack(cn *conn) bool {
	s := &cn.fs.remote
	if len(cn.fs.trail) == 0 || s.client == nil {
		return false
	}
	last := len(cn.fs.trail) - 1
	dir := cn.fs.trail[last]
	cn.fs.trail = cn.fs.trail[:last]
	a.goTo(cn, true, dir)
	return true
}

// phoneGo shows folder dir, which going back leaves for the one shown now.
func (a *App) phoneGo(cn *conn, dir string) {
	if s := &cn.fs.remote; s.dir != "" && s.dir != dir {
		cn.fs.trail = append(cn.fs.trail, s.dir)
	}
	a.goTo(cn, true, dir)
}

// phoneFilesActions are the actions of the top bar over files pane cn.
func (a *App) phoneFilesActions(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	s := &cn.fs.remote
	if phoneButtonEl(c, tok, "phone:upload", icons.Upload, m.UploadFiles(), false).Clicked() && s.client != nil {
		a.pickUpload(cn, s.dir, false, m)
	}
	a.phoneMenu(c, m, tok, "phone:files", func() []kit.MenuEntry {
		return append([]kit.MenuEntry{
			{Icon: icons.Search, Label: m.SearchRemoteFiles(), Disabled: s.client == nil, Do: s.toggleSearch},
			{Icon: icons.Transfers, Label: m.Transfers(), Do: func() { cn.fs.queueOpen = true }},
			kit.MenuSep}, a.folderEntries(cn, true, m)...)
	})
}

// phoneFiles is files pane cn.
func (a *App) phoneFiles(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	a.ensureSFTP(cn)
	a.refreshForTransfers(c, cn)
	a.phoneSaves(c, cn)
	s := &cn.fs.remote
	if a.focusReq == cn.id {
		a.focusReq = 0
	}
	ui.Column(c.Key("phonefiles:" + strconv.Itoa(cn.id))).Fill().MinHeight(0).Children(func() {
		if s.client == nil {
			a.phoneFilesWaiting(c, m, tok, cn)
			return
		}
		a.phoneCrumbs(c, tok, cn)
		a.unfinishedView(c, cn, tok, m)
		a.planningView(c, cn, tok, m)
		a.workingView(c, cn, tok, m)
		if s.err != "" {
			ui.Box(c.Key("err")).Shrink(0).Padding(0, pageEdge(c), theme.Space(2), pageEdge(c)).FillWidth().Children(func() {
				kit.Notice(c, "fileserr", icons.Warning, tok.Danger, m.ErrGeneric(securityText(m, s.err)))
			})
		}
		if s.search != nil {
			ui.Column(c.Key("search")).Grow(1).Shrink(1).MinHeight(0).FillWidth().Padding(0, pageEdge(c), theme.Space(2), pageEdge(c)).Children(func() {
				a.searchView(c, cn, true, tok, m)
			})
		} else {
			a.phoneRows(c, m, tok, cn)
		}
		a.phoneTransfers(c, m, tok, cn)
	})
	a.filesSheets(c, cn, tok, m)
}

// phoneFilesWaiting stands in for the files until the server gives them, or
// says why it does not.
func (a *App) phoneFilesWaiting(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	s, st := &cn.fs.remote, cn.s.Status()
	ui.Column(c.Key("waiting")).Grow(1).FillWidth().Center().Gap(theme.Space(3)).Padding(theme.Space(6)).Children(func() {
		text := a.pv(a.statusText(m, cn.host, st, c.Now()))
		failed := st.State == session.Failed || st.State == session.Disconnected || s.err != ""
		if failed {
			ui.Icon(c, icons.Warning.SVG).Size(32, 32).TextColor(tok.Danger)
		} else {
			ui.Spinner(c)
		}
		if s.err != "" {
			text = a.pv(m.ErrGeneric(securityText(m, s.err)))
		}
		ui.Text(c, text).FontSize(theme.Body).TextColor(tok.TextMuted).TextAlign(ui.Center).FillWidth().MinWidth(0)
		switch {
		case session.Classify(st.Err) == session.KindHostChanged:
			if kit.Pill(c, m.HostKeyReview(), true, false, false) {
				a.reviewHostKey(cn)
			}
		case s.sudoHeld:
			a.sudoHeldActions(c, cn, m)
		case a.canReconnect(cn):
			if kit.Pill(c, m.Reconnect(), true, false, false) {
				a.reconnectPane(cn)
			}
		}
	})
}

// phoneCrumbs is the path of the folder shown, each folder of it a tap away;
// the last ones stay in sight.
func (a *App) phoneCrumbs(c *ui.Context, tok theme.Tokens, cn *conn) {
	cs := crumbsOf(cn.fs.remote.dir, true)
	sc := ui.ScrollHorizontal(c.Key("crumbs")).Height(phoneButton).Shrink(0).FillWidth().Scrollbars(false)
	sc.Children(func() {
		ui.Row(c).FillHeight().Padding(0, theme.Space(2)).AlignItems(ui.Center).Children(func() {
			for i, cr := range cs {
				if i > 1 || i == 1 && cr.name != "" {
					ui.Text(c.Key("sep:"+cr.path), "/").FontSize(theme.Footnote).TextColor(tok.TextMuted)
				}
				last := i == len(cs)-1
				b := ui.ButtonBase(c.Key("crumb:"+cr.path)).Label(cr.path).Height(36).MinWidth(32).Padding(0, theme.Space(1.5)).Radius(theme.RadiusSmall).Center().Shrink(0)
				if b.Pressed() {
					b.Background(tok.Press)
				}
				col := tok.Accent
				if last {
					col = tok.Text
				}
				b.Children(func() {
					if i == 0 {
						ui.Icon(c, icons.Host.SVG).Size(18, 18).TextColor(col)
						return
					}
					ui.Text(c, shownName(cr.name)).FontSize(theme.Footnote).FontWeight(500).TextColor(col).SingleLine()
				})
				if last {
					if cn.fs.crumbShown != cr.path {
						cn.fs.crumbShown = cr.path
						b.ScrollIntoView()
					}
				} else if b.Clicked() {
					a.phoneGo(cn, cr.path)
					c.Invalidate()
				}
			}
		})
	})
	ui.Box(c.Key("crumbsline")).Height(1).Shrink(0).FillWidth().Background(tok.Line)
}

// phoneRows are the files of the folder shown.
func (a *App) phoneRows(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	s := &cn.fs.remote
	s.resort()
	es := s.entries
	if len(es) == 0 {
		ui.Column(c.Key("empty")).Grow(1).FillWidth().Center().Children(func() {
			ui.Text(c, m.ShellEmptyFolder()).FontSize(theme.Body).TextColor(tok.TextMuted)
		})
		return
	}
	menu := func(i int) func() []kit.MenuEntry {
		name := es[i].Name
		return func() []kit.MenuEntry {
			for j, e := range s.entries {
				if e.Name == name {
					if len(s.picked()) != 1 || s.picked()[0].Name != name {
						s.only(j)
					}
					return a.phoneFileEntries(cn, e, m)
				}
			}
			return nil
		}
	}
	st := &cn.fs.phoneList
	if st.dir != s.dir {
		*st = phoneList{dir: s.dir}
	}
	st.list.Key = func(i int) any { return es[i].Name }
	rows := ui.List(c.Key("rows:"+s.dir), &st.list, len(es), func(i int) {
		e := es[i]
		b := ui.ButtonBase(c.Key("file:"+e.Name)).Label(e.Name).Height(phoneRowHeight).FillWidth().Padding(0, theme.Space(1), 0, pageEdge(c)).Gap(theme.Space(3)).
			AlignItems(ui.Center).Justify(ui.Start)
		if b.Pressed() {
			b.Background(tok.Press)
		}
		b.Children(func() {
			fileImage(c, fileicons.Lookup(e.Name, e.IsDir), 28)
			detail := e.ModTime.Format("2006-01-02 15:04")
			if !e.IsDir {
				detail = humanSize(e.Size) + " · " + detail
			}
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, shownName(e.Name)).FontSize(theme.Body).SingleLine().Shrink(1).MinWidth(0)
				ui.Text(c, detail).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(1).MinWidth(0)
			})
			more := phoneButtonEl(c, tok, "more", icons.More, m.MoreActions(), false)
			if more.Clicked() {
				bb := more.Bounds()
				a.OpenContext(bb.X, bb.Y+bb.H/2, menu(i))
			}
		})
		a.ContextMenu(b, menu(i))
		if b.Clicked() {
			s.only(i)
			if e.IsDir {
				a.phoneGo(cn, sidePath(true, s.dir, e.Name))
			} else {
				a.openEntry(cn, true, e)
			}
			c.Invalidate()
		}
	}).Grow(1).Shrink(1).MinHeight(0).FillWidth()
	kit.FadeList(rows, &st.list, 0)
}

// phoneFileEntries is the menu of the entry e of files pane cn.
func (a *App) phoneFileEntries(cn *conn, e sftpsvc.Entry, m locales.Messages) []kit.MenuEntry {
	fs := cn.fs
	s := &fs.remote
	p, off := sidePath(true, s.dir, e.Name), s.client == nil
	es := []sftpsvc.Entry{e}
	var out []kit.MenuEntry
	if e.IsDir {
		out = append(out,
			kit.MenuEntry{Icon: icons.OpenFile, Label: m.OpenFolder(), Do: func() { a.phoneGo(cn, p) }},
			kit.MenuEntry{Icon: icons.Terminal, Label: m.OpenTerminalHere(), Do: func() {
				if _, err := a.openIn(cn.host.ID, layout.Terminal, openAt{}, p); err != nil {
					a.shellError(err)
				}
			}})
	} else {
		if isImage(e) {
			out = append(out, kit.MenuEntry{Icon: icons.Image, Label: m.PreviewItem(), Disabled: off, Do: func() { a.openPreview(cn, true, e.Name) }})
		} else {
			out = append(out, kit.MenuEntry{Icon: icons.EditFile, Label: m.EditInEditor(), Disabled: off, Do: func() { a.editFile(cn, true, p, e.Size, false) }})
		}
		out = append(out,
			kit.MenuEntry{Icon: icons.Download, Label: m.PhoneSaveFile(), Disabled: off || a.p.SaveCopy == nil, Do: func() { a.phoneSave(cn, p) }},
			kit.MenuEntry{Icon: icons.OpenWith, Label: m.PhoneShareFile(), Disabled: off || a.p.OpenPath == nil, Do: func() { a.openWith(cn, true, p, e.Size, false, m) }})
	}
	out = append(out, kit.MenuSep,
		kit.MenuEntry{Icon: icons.Rename, Label: m.RenameItem(), Disabled: off, Do: func() {
			fs.ask, fs.askOpen = &nameAsk{kind: askRename, remote: true, path: p, value: e.Name}, true
		}},
		kit.MenuEntry{Icon: icons.Copy, Label: m.Copy(), Do: func() { a.copyEntries(cn, true, []string{p}) }},
		kit.MenuEntry{Icon: icons.CopyPath, Label: m.CopyPath(), Do: func() { a.svc.WriteClipboard(p) }},
		kit.MenuEntry{Icon: icons.Info, Label: m.GetInfo(), Disabled: off, Do: func() { a.openInfo(cn, true, es) }})
	if !e.IsDir && sftpsvc.IsArchive(e.Name, true) {
		out = append(out, kit.MenuEntry{Icon: icons.Extract, Label: m.ExtractItem(), Disabled: off || fs.working != nil, Do: func() { a.extract(cn, true, e.Name) }})
	}
	return append(out, kit.MenuSep,
		kit.MenuEntry{Icon: icons.Delete, Label: m.DeleteItem(), Danger: true, Disabled: off, Do: func() { a.askDelete(cn, true, es) }})
}

// phoneSave downloads the file p of files pane cn, then asks where on the
// phone it goes.
func (a *App) phoneSave(cn *conn, p string) {
	name := path.Base(p)
	local, err := a.copyPath(&cn.fs.copies, name)
	if err != nil {
		a.openFailed(cn, name, err)
		return
	}
	if cn.fs.saves == nil {
		cn.fs.saves = map[int]string{}
	}
	cn.fs.saves[cn.fs.transfers.Add(sftpsvc.Download, p, local, name)] = local
}

// phoneSaves asks where the downloads of files pane cn that are done go.
func (a *App) phoneSaves(c *ui.Context, cn *conn) {
	if len(cn.fs.saves) == 0 {
		return
	}
	for _, t := range cn.fs.transfers.List() {
		local, ok := cn.fs.saves[t.ID]
		if !ok || t.State != sftpsvc.Done {
			continue
		}
		delete(cn.fs.saves, t.ID)
		go func() {
			to, err := a.p.SaveCopy(local, filepath.Base(local))
			os.RemoveAll(filepath.Dir(local))
			a.post(func() {
				switch {
				case err != nil:
					a.openFailed(cn, filepath.Base(local), err)
				case to != "":
					a.toast(func(m locales.Messages) ui.Toast {
						return ui.Toast{Title: m.PhoneSaved(shownName(filepath.Base(local))), Type: "success"}
					})
				}
			})
		}()
	}
}

// phoneTransfers is a line at the bottom of the files while some transfer,
// or failed: a tap shows them all.
func (a *App) phoneTransfers(c *ui.Context, m locales.Messages, tok theme.Tokens, cn *conn) {
	ts := cn.fs.transfers.List()
	n := countTransfers(ts)
	if n.active == 0 && n.failed == 0 {
		return
	}
	var now *sftpsvc.Transfer
	for i := range ts {
		if t := &ts[i]; t.Active() && (now == nil || t.State == sftpsvc.Running && now.State != sftpsvc.Running) || now == nil && t.State == sftpsvc.Failed {
			now = t
		}
	}
	if now == nil {
		return
	}
	b := ui.ButtonBase(c.Key("transfers")).Label(m.Transfers()).Shrink(0).FillWidth().Column().Gap(theme.Space(1.5)).Padding(theme.Space(2.5), pageEdge(c)).
		Background(tok.Inset).AlignItems(ui.Stretch)
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.Transfers.SVG).Size(18, 18).Shrink(0).TextColor(tok.Accent)
			ui.Text(c, shownName(now.Name)).FontSize(theme.Footnote).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			ui.Text(c, transferLabel(m, *now)).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine().Shrink(0)
		})
		if now.Total > 0 {
			kit.ThinBar(c, kit.Gauge{Share: float64(now.Bytes) / float64(now.Total), Color: tok.Accent}, 4).FillWidth()
		}
	})
	if b.Clicked() {
		cn.fs.queueOpen = true
	}
}
