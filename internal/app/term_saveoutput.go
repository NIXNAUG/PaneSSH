package app

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"panessh/internal/term/vt"
	"panessh/locales"
)

// bufferText is all of a terminal's text, scrolled away or not.
func bufferText(t *vt.Terminal) string {
	text := t.Text(vt.Pos{}, vt.Pos{Line: math.MaxInt32, Col: math.MaxInt32})
	return strings.TrimRight(text, " \n") + "\n"
}

// fileStem is name as a part of a file's name on every system.
func fileStem(name string) string {
	s := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) || r == unicode.ReplacementChar {
			return '_'
		}
		return r
	}, name)
	s = strings.Trim(s, " .")
	if r := []rune(s); len(r) > 60 {
		s = strings.TrimRight(string(r[:60]), " .")
	}
	if s == "" {
		return "terminal"
	}
	return s
}

// saveOutput saves what terminal cn holds to a file asked for.
func (a *App) saveOutput(cn *conn, m locales.Messages) {
	if a.p.SaveFile == nil || cn.s == nil {
		return
	}
	text, title := bufferText(cn.s.Term), m.LogSaveOutput()
	dir := a.settings.DownloadDir
	if dir == "" {
		dir = a.localHome()
	}
	name := fileStem(a.liveHost(cn.host).Label()) + "_" + time.Now().Format("2006-01-02_150405") + ".txt"
	go func() {
		path, err := a.p.SaveFile(title, filepath.Join(dir, name))
		if err == nil && path != "" {
			err = os.WriteFile(path, []byte(text), 0o600)
		}
		a.post(func() {
			switch {
			case err != nil:
				a.toast(func(m locales.Messages) ui.Toast { return ui.Toast{Title: m.LogSaveFailed(err.Error()), Type: "error"} })
			case path != "":
				a.toast(func(m locales.Messages) ui.Toast { return ui.Toast{Title: m.LogSaved(path)} })
			}
		})
	}()
}
