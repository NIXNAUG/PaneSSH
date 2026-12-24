package app

import (
	"context"
	"net"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/crypto/ssh"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// cwdSnippet makes bash and zsh report their directory (OSC 7) at every
// prompt, for shells that do not already.
const cwdSnippet = `# bash: ~/.bashrc
PROMPT_COMMAND='printf "\033]7;file://%s%s\033\\" "$HOSTNAME" "$PWD"'"${PROMPT_COMMAND:+;$PROMPT_COMMAND}"
# zsh: ~/.zshrc
_panessh_cwd() { printf '\033]7;file://%s%s\033\\' "$HOST" "$PWD" }
precmd_functions+=(_panessh_cwd)`

// noReportAfter is how long a terminal is up without saying where it is
// before a following Files pane's switch says it cannot follow.
const noReportAfter = 3 * time.Second

// probeEvery is how often the directory of a shell that does not report
// it is read from the server, while a Files pane follows it.
const probeEvery = 2 * time.Second

// probeQuiet is how often it is read, once found, while no Files pane
// follows it: kept only for the cd back after a reconnect
// (returnDirWanted). An Enter typed into the shell reads it sooner.
const probeQuiet = 10 * time.Second

// probeAfterEnter is how soon after an Enter typed into a shell that does
// not report its directory it is read again: the time a cd takes, not
// the wait for the next probeEvery.
const probeAfterEnter = 150 * time.Millisecond

// probeTries is how many reads in a row may find nothing before the
// server is taken not to tell: a shell just started may not run yet.
const probeTries = 3

// probeState is how far reading a shell's directory from its server went.
type probeState int

const (
	probeIdle probeState = iota
	probeRunning
	probeFailed // for this connect: not Linux, or the tag was refused
)

// following reports whether the Files pane cn follows the terminal: its
// host allows it and the pane did not stop.
func (a *App) following(cn *conn) bool {
	h, ok := a.host(cn.host.ID)
	if !ok {
		h = cn.host
	}
	return cn.kind == layout.Files && h.CwdFollow && !cn.fs.noFollow && !a.settings.FilesFromHome
}

// followDir is the folder a shell reported, cleaned ("/a/b/../c/" is
// "/a/c"), or "" if it is not an absolute path (nothing to list).
func followDir(d string) string {
	if !path.IsAbs(d) || strings.ContainsRune(d, 0) {
		return ""
	}
	return path.Clean(d)
}

// followCwd sends each following Files pane to the directory the
// terminal of its tab, on the same host, last reported (OSC 7), or its tmux
// session is in. With several such terminals, the one used last leads (see
// followed). While the
// server is read for a shell that does not report (probeCwd), it asks
// for a frame then, notice or none.
func (a *App) followCwd(c *ui.Context) {
	now := c.Now()
	for _, t := range a.ws.Tabs {
		items := t.Items()
		for _, it := range items {
			tc := a.conns[it.ID]
			if tc == nil || tc.kind != layout.Terminal || tc.s == nil {
				continue
			}
			if tc.s.Status().State != session.Connected {
				tc.up = time.Time{}
			} else if tc.up.IsZero() {
				tc.up = now
			}
			if d := followDir(tc.s.Term.Cwd()); d != "" && d != tc.cwd && a.cwdOnHost(tc, tc.s.Term.CwdHost()) {
				a.cwdSeq++
				tc.cwd, tc.cwdSeq = d, a.cwdSeq
				tc.noteCwd(d, tc.s.Status().Connects)
			}
			if (a.settings.ReturnToFolder || a.settings.NewTerminalHere) && tc.keepsDir() {
				if wait := a.probeCwd(tc, now, false); wait > 0 {
					c.After(wait)
				}
			}
		}
		for _, it := range items {
			fc := a.conns[it.ID]
			if fc == nil || !a.following(fc) {
				continue
			}
			lead := a.followed(t, fc, now)
			if lead == nil {
				continue
			}
			dir, inTmux, wait := a.tmuxDir(lead, now)
			if !inTmux {
				wait = a.probeCwd(lead, now, true)
				dir = lead.cwd
			}
			if wait > 0 {
				c.After(wait)
			}
			if dir == "" {
				continue
			}
			s := &fc.fs.remote
			if s.client == nil {
				// Not connected yet: it lists there when it is.
				s.dir = dir
				continue
			}
			if fc.fs.followed != dir {
				fc.fs.followed = dir
				if s.dir != dir {
					a.listRemote(s, dir)
				}
			}
		}
	}
}

// tmuxDir is the folder of the tmux session terminal tc is attached to, as
// the server's watch read it last (readSessions), and how soon it wants a
// frame to read it again. The shell tmux was started from stays where it
// was, so neither its reports nor probeCwd tell. in is false for a terminal
// in no session, or on a server without a watch.
func (a *App) tmuxDir(tc *conn, now time.Time) (dir string, in bool, wait time.Duration) {
	mark, w := tc.tmuxMark(), a.watches[tc.host.ID]
	if mark == nil || !w.connected() {
		return "", false, 0
	}
	wait = a.readSessions(w, now)
	s, ok := mark.find(w.info.Sessions)
	if !ok || s.Attached == 0 || s.Dir == "" {
		return "", false, wait
	}
	return followDir(s.Dir), true, wait
}

// tmuxMark is the tmux session terminal cn is in, nil when it is in none
// it was opened in.
func (cn *conn) tmuxMark() *tmuxMark {
	if cn.start == nil {
		return nil
	}
	cn.start.mu.Lock()
	defer cn.start.mu.Unlock()
	return cn.start.mark
}

// probeCwd reads the directory of tc's shell from its server, for a shell
// that does not report it (OSC 7): the server finds the shell by the tag
// of its environment, or as the connection's one terminal when it took
// no tag (session.ProbeCwd). It runs every probeEvery while a Files pane
// follows the shell (follow), else every probeQuiet once found, and
// probeAfterEnter after an Enter typed into the shell, which may have
// changed it; not again on a connection where probeTries reads in a row
// failed. It returns how soon it wants a frame again, 0 for never.
func (a *App) probeCwd(tc *conn, now time.Time, follow bool) time.Duration {
	if tc.up.IsZero() || tc.s.Term.Cwd() != "" {
		return 0
	}
	connects := tc.s.Status().Connects
	if tc.probeConn != connects {
		tc.probeConn, tc.probe, tc.probeAt, tc.probeMiss = connects, probeIdle, time.Time{}, 0
		tc.probeOK = 0
	}
	if tc.probe == probeFailed {
		return 0
	}
	if n := tc.s.Enters(); n != tc.enterSeen {
		tc.enterSeen, tc.enterAt = n, now
	}
	if tc.probe != probeIdle {
		return probeEvery
	}
	every := probeEvery
	if !follow && tc.probeOK > 0 {
		every = probeQuiet
	}
	wait := every - now.Sub(tc.probeAt)
	if tc.enterSeen != tc.probeEnters {
		wait = min(wait, probeAfterEnter-now.Sub(tc.enterAt))
	}
	if wait > 0 {
		return wait
	}
	if tc.s.Client() == nil {
		tc.probe = probeFailed
		return 0
	}
	tc.probe, tc.probeEnters = probeRunning, tc.enterSeen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), hostnameTimeout)
		d, err := tc.s.ProbeCwd(ctx)
		cancel()
		a.post(func() {
			if tc.probeConn != connects || tc.probe != probeRunning {
				return
			}
			tc.probe, tc.probeAt = probeIdle, now
			if err != nil {
				if tc.probeMiss++; tc.probeMiss >= probeTries {
					tc.probe = probeFailed
				}
				return
			}
			tc.probeMiss = 0
			tc.probeOK++
			if tc.s.Term.Cwd() == "" && d != tc.cwd {
				a.cwdSeq++
				tc.cwd, tc.cwdSeq = d, a.cwdSeq
				tc.noteCwd(d, connects)
			}
		})
	}()
	return probeEvery
}

// leadTerminal is the terminal of items on fc's host that reported its
// directory last, else any terminal on it, else nil.
func (a *App) leadTerminal(items []layout.Item, fc *conn) *conn {
	var lead *conn
	for _, it := range items {
		tc := a.conns[it.ID]
		if tc == nil || tc.kind != layout.Terminal || tc.host.ID != fc.host.ID {
			continue
		}
		if lead == nil || tc.cwdSeq > lead.cwdSeq {
			lead = tc
		}
	}
	return lead
}

// followed is the terminal of tab t that files pane fc follows: the one
// used last when it is on fc's host and its folder is known, else
// leadTerminal.
func (a *App) followed(t *layout.Tab, fc *conn, now time.Time) *conn {
	if n := a.sideAnchor(t); n != nil {
		tc := a.conns[n.Item.ID]
		if tc.kind == layout.Terminal && tc.host.ID == fc.host.ID {
			if _, in, _ := a.tmuxDir(tc, now); in || tc.cwd != "" {
				return tc
			}
		}
	}
	return a.leadTerminal(t.Items(), fc)
}

// followAction is the Files pane header's follow switch, there (ok)
// when the host lets its Files panes follow the terminal. While the
// terminal does not say where it is it tells why, and leads to the snippet
// that makes the shell say.
func (a *App) followAction(c *ui.Context, t *layout.Tab, n *layout.Node, cn *conn, m locales.Messages) (act kit.BarAction, ok bool) {
	h, ok := a.host(cn.host.ID)
	if !ok {
		h = cn.host
	}
	if !h.CwdFollow || a.settings.FilesFromHome {
		return kit.BarAction{}, false
	}
	if why := a.noReport(c, t, cn, m); why != "" {
		return kit.BarAction{Key: "follow", Button: kit.IconButton{Icon: icons.Follow, Label: why, Size: kit.Small}, Do: func() {
			t.Focus = n.ID
			cn.fs.snippetOpen = true
		}}, true
	}
	on := !cn.fs.noFollow
	return kit.BarAction{Key: "follow", Button: kit.IconButton{Icon: icons.Follow, On: icons.FollowOn, Label: m.FollowTerminal(), Active: on, Toggle: true, Size: kit.Small}, Do: func() {
		t.Focus = n.ID
		cn.fs.noFollow = on
		cn.fs.followed = ""
	}}, true
}

// noReport says why files pane cn does not follow its terminal: that has
// been up a while without saying where it is, and the server could not tell
// either; "" when it follows, or may yet.
func (a *App) noReport(c *ui.Context, t *layout.Tab, cn *conn, m locales.Messages) string {
	if !a.following(cn) {
		return ""
	}
	lead := a.followed(t, cn, c.Now())
	if lead == nil || lead.up.IsZero() || lead.s.Term.Cwd() != "" || lead.probe != probeFailed || lead.cwd != "" {
		return ""
	}
	if _, in, _ := a.tmuxDir(lead, c.Now()); in {
		return ""
	}
	if wait := noReportAfter - c.Now().Sub(lead.up); wait > 0 {
		c.After(wait)
		return ""
	}
	return m.FollowNoReport()
}

// snippetView is the sheet with the snippet that makes a shell report
// its directory.
func (a *App) snippetView(c *ui.Context, cn *conn, tok theme.Tokens, m locales.Messages) {
	fs := cn.fs
	if !fs.snippetOpen {
		return
	}
	kit.Sheet(kit.Modal(c, &fs.snippetOpen, func() {
		ui.Column(c).Gap(14).Width(kit.SheetWidth(c, 540)).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				kit.Tile(c, icons.Follow, theme.Brand, 36)
				kit.SheetTitle(c, m.FollowHowTo())
			})
			ui.Text(c, m.FollowHowToText()).FontSize(theme.Body).TextColor(tok.TextMuted)
			ui.Box(c).FillWidth().Padding(10, 12).Radius(theme.RadiusCard - 2).Background(tok.Fill).Children(func() {
				code := ui.Text(c, cwdSnippet).FontSize(theme.Caption).Selectable()
				if a.fonts.term != "" {
					code.Font(a.fonts.term)
				}
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.Spacer(c)
				if kit.Pill(c, m.CopySnippet(), false, false, false) {
					c.WriteClipboard(cwdSnippet)
					c.AddToast(ui.Toast{Title: m.Copied(), Type: "success"})
				}
				if kit.Pill(c, m.Close(), true, false, false) {
					fs.snippetOpen = false
				}
			})
		})
	}), tok)
}

// nameState is how far asking a terminal's server its hostname went.
type nameState int

const (
	nameUnasked nameState = iota
	nameAsking
	nameKnown
	nameFailed // pinned: name is the first host reported
)

// hostnameTimeout is how long asking the server its hostname may take.
var hostnameTimeout = 10 * time.Second

// cwdOnHost says a directory report naming host is from the terminal's
// own server, not one reached from it (ssh to another host inside the
// terminal): Files panes then follow it. A report naming no host, or
// localhost, counts as the server's own, as does one naming the host's
// address in its settings. Otherwise it is matched against the server's
// hostname, asked once per connection by running "hostname" on it (while
// it is asked, the report waits); should that fail, the first host the
// terminal reports is taken as the server's. Short and full names match
// ("web1" and "web1.example.com").
func (a *App) cwdOnHost(tc *conn, host string) bool {
	if host == "" || strings.EqualFold(host, "localhost") || sameHostName(host, tc.host.Address) {
		return true
	}
	connects := tc.s.Status().Connects
	if tc.nameConn != connects {
		tc.nameConn, tc.name, tc.nameAsk = connects, "", nameUnasked
	}
	switch tc.nameAsk {
	case nameUnasked:
		tc.nameAsk = nameAsking
		a.askHostname(tc, connects)
		return false
	case nameAsking:
		return false
	case nameFailed:
		if tc.name == "" {
			tc.name = host
		}
	}
	return sameHostName(host, tc.name)
}

// askHostname runs "hostname" on the terminal's connection.
func (a *App) askHostname(tc *conn, connects int) {
	client := tc.s.Client()
	go func() {
		name, err := "", error(context.Canceled)
		if client != nil {
			var sess *ssh.Session
			if sess, err = client.NewSession(); err == nil {
				t := time.AfterFunc(hostnameTimeout, func() { sess.Close() })
				var out []byte
				out, err = sess.Output("hostname")
				t.Stop()
				sess.Close()
				name = strings.TrimSpace(string(out))
			}
		}
		if err == nil && (name == "" || strings.ContainsAny(name, " \t\r\n/")) {
			err = context.Canceled
		}
		a.post(func() {
			if tc.nameConn != connects || tc.nameAsk != nameAsking {
				return
			}
			if err != nil {
				tc.nameAsk = nameFailed
				return
			}
			tc.name, tc.nameAsk = name, nameKnown
		})
	}()
}

// sameHostName says a and b name the same host, in any case, a short
// name matching a full one that starts with it.
func sameHostName(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if strings.EqualFold(a, b) {
		return true
	}
	if net.ParseIP(a) != nil || net.ParseIP(b) != nil {
		return false
	}
	sa, _, fa := strings.Cut(a, ".")
	sb, _, fb := strings.Cut(b, ".")
	return fa != fb && strings.EqualFold(sa, sb)
}
