package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/ui/fileicons"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// The files page: this computer and every server, each a row that opens
// its files; and the page of this computer's own.

func (a *App) shellFilesPage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	a.shellPage(c, "shellfiles", m.Sftp(), func() {
		hosts := slices.DeleteFunc(a.shellHosts(), func(h assets.Host) bool { return isLocal(h.ID) })
		if a.winState.shellSearch != "" && len(hosts) == 0 {
			a.shellEmptyHosts(c, m, tok)
			return
		}
		parted := grouped(byGroup(hosts))
		rows := func(hosts []assets.Host, line bool) {
			for i, h := range hosts {
				if line || i > 0 {
					kit.RowLine(c, tok, h.ID, 70)
				}
				a.filesRow(c, m, tok, h)
			}
		}
		kit.Group(c, tok, "files", func() {
			if a.p.Phone { // its own files are other apps'
				rows(hosts, false)
				return
			}
			local := kit.ListRow(c, tok, "shell:localfiles", m.Local()+" "+m.ShellLocalHint())
			local.Children(func() {
				if kit.OwnTiles() {
					kit.Tile(c, icons.LocalDisk, tok.Accent, 38)
				} else {
					ui.Box(c).Size(38, 38).Shrink(0).Radius(10).Background(tok.Fill).Center().Children(func() {
						ui.Icon(c, icons.LocalDisk.SVG).Size(20, 20).TextColor(tok.Accent)
					})
				}
				kit.RowTexts(c, tok, m.Local(), m.ShellLocalHint(), nil)
				ui.Icon(c, icons.OpenWith.SVG).Size(20, 20).Shrink(0).TextColor(tok.TextMuted)
			})
			if local.Clicked() {
				a.shellOpenLocalFiles()
				c.Invalidate()
			}
			if !parted {
				rows(hosts, true)
			}
		})
		if parted {
			ui.Box(c.Key("gap")).Height(theme.Space(4)).Shrink(0)
			a.eachGroup(c, m, tok, hosts, func(g hostGroup) {
				kit.Group(c, tok, "servers", func() { rows(g.hosts, false) })
			})
		}
	})
}

// filesRow is a server of the page: a click shows its files.
func (a *App) filesRow(c *ui.Context, m locales.Messages, tok theme.Tokens, h assets.Host) {
	v := a.viewHost(h)
	b := kit.ListRow(c, tok, "files:"+h.ID, a.shellHostLabel(h)+" "+a.pv(h.Target()))
	a.drags(b, dragHost{h.ID})
	b.Children(func() {
		hostBadge(c, tok, h, 38, v.st.State, v.known)
		kit.RowTexts(c, tok, a.shellHostLabel(h), a.pv(h.Target()), func() {
			favoriteMark(c, tok, h)
			if a.filesPaneOf(h.ID) != nil {
				kit.TintBadge(c, "open", nil, tok.Accent, m.ShellOpened())
			}
		})
		kit.Chevron(c, tok)
	})
	a.ContextMenu(b, func() []kit.MenuEntry { return a.shellHostEntries(m, h) })
	if b.Clicked() {
		a.shellOpenFiles(h.ID)
		c.Invalidate()
	}
}

// filesPaneOf is the files pane open in this window on server hostID, nil
// for none. Those beside a terminal are the terminal's, and do not count.
func (a *App) filesPaneOf(hostID string) *conn {
	for _, t := range a.ws.Tabs {
		if !manyFiles(t) {
			continue
		}
		for _, it := range t.Items() {
			if cn := a.conns[it.ID]; cn != nil && cn.kind == layout.Files && cn.host.ID == hostID {
				return cn
			}
		}
	}
	return nil
}

func (a *App) shellOpenLocalFiles() {
	w := a.winState
	w.shellTab, w.shellView, w.shellHost, w.shellSearch = shellFilesTab, shellViewLocal, "", ""
	w.shellLocalCacheDir = "" // read it again: it may have changed
	if w.shellLocalDir == "" {
		w.shellLocalDir = shellDownloadsDir()
	}
}

// shellDownloadsDir is where the local files page starts: Downloads when it
// exists, else the user's home folder.
func shellDownloadsDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	if d := filepath.Join(home, "Downloads"); func() bool {
		st, err := os.Stat(d)
		return err == nil && st.IsDir()
	}() {
		return d
	}
	return home
}

func shellFileSize(n int64) string {
	const k = 1024
	switch {
	case n >= k*k*k:
		return fmt.Sprintf("%.1f GB", float64(n)/(k*k*k))
	case n >= k*k:
		return fmt.Sprintf("%.1f MB", float64(n)/(k*k))
	case n >= k:
		return fmt.Sprintf("%.1f KB", float64(n)/k)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func (a *App) shellLoadLocal(w *winState, dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		// The folder moved or cannot be read: fall back to the start.
		if fresh := shellDownloadsDir(); fresh != dir {
			if e2, err2 := os.ReadDir(fresh); err2 == nil {
				dir, entries, err = fresh, e2, nil
				w.shellLocalDir = dir
			}
		}
	}
	if err == nil {
		sort.SliceStable(entries, func(i, j int) bool {
			di, dj := entries[i].IsDir(), entries[j].IsDir()
			if di != dj {
				return di
			}
			return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
		})
	}
	w.shellLocalCacheDir, w.shellLocalEntries, w.shellLocalErr = dir, entries, err
}

func (a *App) shellLocalPage(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	w := a.winState
	if w.shellLocalDir == "" {
		w.shellLocalDir = shellDownloadsDir()
	}
	if w.shellLocalCacheDir != w.shellLocalDir {
		a.shellLoadLocal(w, w.shellLocalDir)
	}
	dir := w.shellLocalDir
	entries, err := w.shellLocalEntries, w.shellLocalErr
	if q := strings.ToLower(strings.TrimSpace(w.shellSearch)); q != "" {
		var found []os.DirEntry
		for _, e := range entries {
			if strings.Contains(strings.ToLower(e.Name()), q) {
				found = append(found, e)
			}
		}
		entries = found
	}
	parent := filepath.Dir(dir)
	shellPageWith(c, "shelllocal:"+dir, func() {
		ui.Column(c.Key("shelllocaltitle")).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, m.Local()).FontSize(theme.Large).FontWeight(700).SingleLine()
			ui.Text(c, dir).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
		})
		if (kit.IconButton{Icon: icons.GoUp, Label: m.LocalUp(), Size: shellIcon, Disabled: parent == dir}).Clicked(c, "shelllocal:up") {
			w.shellLocalDir = parent
			c.Invalidate()
		}
		if (kit.IconButton{Icon: icons.Refresh, Label: m.LocalRefresh(), Size: shellIcon}).Clicked(c, "shelllocal:refresh") {
			w.shellLocalCacheDir = ""
			c.Invalidate()
		}
	}, func() {
		if err != nil {
			ui.Text(c, m.ErrGeneric(err.Error())).FontSize(theme.Body).TextColor(tok.Danger)
			return
		}
		if len(entries) == 0 {
			ui.Text(c, m.ShellEmptyFolder()).FontSize(theme.Body).TextColor(tok.TextMuted).Margin(theme.Space(6), 0, 0, theme.Space(4))
			return
		}
		kit.Group(c, tok, "entries", func() {
			for i, e := range entries {
				if i > 0 {
					kit.RowLine(c, tok, e.Name(), 62)
				}
				a.localRow(c, m, tok, dir, e)
			}
		})
	})
}

func (a *App) localRow(c *ui.Context, m locales.Messages, tok theme.Tokens, dir string, e os.DirEntry) {
	name, isDir, full := e.Name(), e.IsDir(), filepath.Join(dir, e.Name())
	b := kit.ListRow(c, tok, "shelllocal:"+full, name).MinHeight(54).PaddingY(theme.Space(2))
	b.Children(func() {
		fileImage(c, fileicons.Lookup(name, isDir), 28)
		detail := ""
		if info, err := e.Info(); err == nil {
			detail = info.ModTime().Format("2006-01-02 15:04")
			if !isDir {
				detail = shellFileSize(info.Size()) + " · " + detail
			}
		}
		kit.RowTexts(c, tok, name, detail, nil)
		if isDir {
			kit.Chevron(c, tok)
		}
	})
	if !b.Clicked() {
		return
	}
	switch {
	case isDir:
		a.winState.shellLocalDir = full
	case a.p.OpenPath != nil:
		if err := a.p.OpenPath(full); err != nil {
			a.shellError(err)
		}
	}
	c.Invalidate()
}
