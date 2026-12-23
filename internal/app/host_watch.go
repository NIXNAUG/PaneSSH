package app

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/crypto/ssh"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/runprogress"
	"panessh/internal/remote/session"
	"panessh/internal/secret/keychain"
	"panessh/locales"
)

// The dashboard shows servers with no pane open: their metrics, and the
// tmux sessions on them with what each shows. For that it keeps one
// connection per server, a watch: no shell, on the pool's connection the
// panes on that server share, so opening a terminal or the files of a
// watched server dials nothing, and a watch on a server with a terminal
// costs it no login either.
//
// A watch starts when the user opens a server (openWatch), which may ask
// for a password or to trust a host key, or by itself for a server the app
// can log in to without asking (autoWatchable), unless the settings leave
// servers alone until opened (settings.ConnectOnDemand). One started by
// itself never asks: it fails, its card says why, and a click tries again
// with the user watching. What it reads stops while no page shows it.

// kindWatch is the kind of a watch's conn, which is in no pane.
const kindWatch layout.Kind = -1

// autoWatch has watches start by themselves. The tests, which count the
// connections they make, turn it off.
var autoWatch = true

// peekEvery is how often the tmux sessions of a watched server are read
// while a page shows them.
const peekEvery = 3 * time.Second

// hostWatch is the watch of one server.
type hostWatch struct {
	c *conn // nil once the user disconnected the server
	// The tmux sessions as last read (read) or why they could not be
	// (err), of connect number connects. gen drops an answer of before.
	connects, gen int
	reading, read bool
	at            time.Time
	info          session.TmuxInfo
	err           error
	// runs is what the screens tell of the jobs running, by session ID.
	runs map[string]runprogress.Progress
	// jobs is what runs in each session, and done what ended in one since
	// it was last opened (term_jobdone.go), both by session ID.
	jobs map[string]job
	done map[string]string
}

// status is how the watch's connection is.
func (w *hostWatch) status() session.Status {
	if w == nil || w.c == nil {
		return session.Status{State: session.Closed}
	}
	return w.c.s.Status()
}

// connected reports a watch that can read its server now.
func (w *hostWatch) connected() bool { return w.status().State == session.Connected }

// autoWatchable reports whether h may be connected to with no one asked
// anything: its secrets are at hand, or it logged in before with a key of
// this computer, its host key is known, and no command of the user's runs
// on this computer first.
func (a *App) autoWatchable(h assets.Host) bool {
	if isLocal(h.ID) || isTemp(h.ID) || h.PreConnect || !a.knowsHostKey(h) || a.connectionNeedsSecrets(h) {
		return false
	}
	path, err := a.store.JumpPath(h.ID)
	if err != nil {
		return false
	}
	for _, hop := range append(path, h) {
		if !a.loginKept(hop) {
			return false
		}
	}
	return true
}

// loginKept reports whether logging in to h needs nothing typed, as far as
// can be told without reading a secret.
func (a *App) loginKept(h assets.Host) bool {
	switch h.Auth {
	case assets.AuthAsk:
		a.mu.Lock()
		typed := a.typed["ask/"+h.ID] != ""
		a.mu.Unlock()
		return typed || a.lkOn.Load() && a.lk.Last(h.ID) != ""
	case assets.AuthKey:
		return !h.AskPassphrase
	case assets.AuthCredential:
		cr, ok := a.store.Credential(h.CredentialID)
		return ok && !cr.AskPassphrase
	}
	return true
}

// syncWatches starts the watches that start by themselves and ends those
// of servers gone. It runs each frame of the main window, on the UI
// thread.
func (a *App) syncWatches() {
	for id, w := range a.watches {
		if h, ok := a.host(id); !ok || isLocal(h.ID) {
			a.dropWatch(id)
		} else if w.c != nil {
			w.c.host = h
		}
	}
	if !autoWatch || a.settings.ConnectOnDemand || a.restoring || a.page != pageWorkspace {
		return
	}
	for _, h := range a.store.List() {
		if a.watches[h.ID] == nil && a.autoWatchable(h) {
			a.startWatch(h, false)
		}
	}
}

// startWatch connects a watch to h; attended is set when the user asked
// for it and is there to answer what the login asks.
func (a *App) startWatch(h assets.Host, attended bool) {
	if a.watches == nil {
		a.watches = map[string]*hostWatch{}
	}
	a.nextConn++
	c := &conn{id: a.nextConn, kind: kindWatch, host: h, unattended: !attended}
	if isTemp(h.ID) {
		c.temp = h.ID
	}
	cfg := a.hostConfig(h, c, func(context.Context) (session.Credentials, error) { return a.credentials(c, h) })
	c.s = session.New(cfg, session.Options{
		KeepAlive:     time.Duration(a.settings.KeepAliveSeconds) * time.Second,
		AutoReconnect: a.settings.AutoReconnect,
		NoShell:       true,
	}, 80, 24)
	c.s.OnChange = a.invalidate
	a.conns[c.id] = c
	a.watches[h.ID] = &hostWatch{c: c}
	if attended {
		a.startConn(c)
	} else {
		c.s.Start()
	}
}

// openWatch is the user opening server id: its watch connects, again when
// it failed, asking what the login needs.
func (a *App) openWatch(id string) {
	h, ok := a.host(id)
	if !ok || isLocal(h.ID) || !a.ready() {
		return
	}
	switch w := a.watches[id]; w.status().State {
	case session.Connected, session.Connecting, session.Idle:
		if w.c != nil && w.c.unattended && w.status().State != session.Connected {
			break // it could not ask: start one that can
		}
		return
	case session.Reconnecting:
		w.c.s.Reconnect()
		return
	}
	a.dropWatch(id)
	a.startWatch(h, true)
}

// closeWatch is the user disconnecting server id from the dashboard: its
// watch ends, and the empty one left in its place keeps it from starting by
// itself again this run. The panes open on the server keep the connection.
func (a *App) closeWatch(id string) {
	a.dropWatch(id)
	if a.watches == nil {
		a.watches = map[string]*hostWatch{}
	}
	a.watches[id] = &hostWatch{}
}

// dropWatch ends the watch of server id, which may start again, as after
// an edit of how to reach it.
func (a *App) dropWatch(id string) {
	w := a.watches[id]
	if w == nil {
		return
	}
	delete(a.watches, id)
	if w.c != nil {
		delete(a.conns, w.c.id)
		go w.c.close()
	}
}

// retryWatches connects again the watches that could not reach their
// server, told that the network changed: a laptop back on the network its
// servers are on.
func (a *App) retryWatches() {
	for _, w := range a.watches {
		if st := w.status(); w.c != nil && (st.State == session.Failed || st.State == session.Disconnected) {
			switch session.Classify(st.Err) {
			case session.KindNetwork, session.KindTimeout:
				w.c.s.Reconnect()
			}
		}
	}
}

// watchShown reports whether a page of window w shows the metrics of
// server id: the metrics page, or the server's own.
func watchShown(w *winState, id string) bool {
	switch w.shellView {
	case shellViewPage:
		return w.shellTab == shellMetricsTab
	case shellViewServer:
		return w.shellHost == id
	}
	return false
}

// peekTmux reads the tmux sessions of w's server when it is time, and asks
// for the frame of the next reading. A page showing them calls it.
func (a *App) peekTmux(c *ui.Context, w *hostWatch) {
	if wait := a.readSessions(w, c.Now()); wait > 0 {
		c.After(wait)
	}
}

// readSessions reads the tmux sessions of w's server unless it did within
// peekEvery: it returns how long that leaves then, else 0.
func (a *App) readSessions(w *hostWatch, now time.Time) time.Duration {
	if !w.connected() || w.c.s == nil {
		return 0
	}
	if n := w.status().Connects; n != w.connects {
		w.gen++
		w.connects, w.reading, w.read, w.err, w.at = n, false, false, nil, time.Time{}
	}
	if w.reading || errors.Is(w.err, session.ErrNoTmux) {
		return 0 // asked, or no use asking again
	}
	if wait := peekEvery - now.Sub(w.at); !w.at.IsZero() && wait > 0 {
		return wait
	}
	client := w.c.s.Client()
	if client == nil {
		return 0
	}
	w.reading, w.at = true, now
	gen := w.gen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), tmuxTimeout)
		info, err := session.TmuxPeek(ctx, client)
		cancel()
		runs := map[string]runprogress.Progress{}
		for _, s := range info.Sessions {
			if s.Idle() {
				continue // what it left on the screen is over
			}
			if p, ok := runprogress.Parse(s.Screen); ok {
				runs[s.ID] = p
			}
		}
		a.post(func() {
			if w.gen != gen {
				return
			}
			w.reading, w.err = false, err
			if err == nil {
				a.noteJobs(w, info, now)
				w.info, w.runs, w.read = info, runs, true
			}
		})
	}()
	return 0
}

// peekAgain has the sessions read at the next frame. The user changed
// them: what ran is no news.
func (w *hostWatch) peekAgain() {
	w.gen++
	w.reading, w.at, w.jobs = false, time.Time{}, nil
	if errors.Is(w.err, session.ErrNoTmux) {
		w.err = nil
	}
}

// watchRun runs fn on w's server, then reads its sessions again: done
// follows on the UI thread when it worked, a toast when it did not.
func (a *App) watchRun(w *hostWatch, fn func(context.Context, *ssh.Client) error, done func()) {
	if !w.connected() {
		return
	}
	client := w.c.s.Client()
	if client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), tmuxTimeout)
		err := fn(ctx, client)
		cancel()
		a.post(func() {
			w.peekAgain()
			if err != nil {
				a.toast(func(m locales.Messages) ui.Toast { return ui.Toast{Title: tmuxErrText(m, err), Type: "error"} })
				return
			}
			if done != nil {
				done()
			}
		})
	}()
}

// tmuxPane is the open terminal that is in the tmux session s of server
// hostID, nil when none is.
func (a *App) tmuxPane(hostID string, s session.TmuxSession) *conn {
	var best *conn
	for _, cn := range a.conns {
		if cn.kind != layout.Terminal || cn.host.ID != hostID || cn.start == nil {
			continue
		}
		cn.start.mu.Lock()
		k := cn.start.mark
		cn.start.mu.Unlock()
		if k == nil {
			continue
		}
		if in, ok := k.find([]session.TmuxSession{s}); ok && in.ID == s.ID && (best == nil || cn.id < best.id) {
			best = cn
		}
	}
	return best
}

// openTmux shows the tmux session s of server hostID in a terminal: the
// one already in it, else a new tab that attaches to it, and again after
// a reconnect.
func (a *App) openTmux(hostID string, s session.TmuxSession) {
	if w := a.watches[hostID]; w != nil {
		delete(w.done, s.ID)
	}
	if cn := a.tmuxPane(hostID, s); cn != nil {
		a.showPane(cn)
		return
	}
	mark := markOf(s, time.Now())
	if _, err := a.openTerminal(hostID, func(cn *conn) {
		if cn.start != nil {
			cn.start.mark = mark
		}
	}); err != nil {
		a.shellError(err)
	}
}

// watchCollector is the collector of server id's metrics: its watch's, or
// that of a terminal open on it.
func (a *App) watchCollector(id string) (col *session.Collector, connected bool) {
	if w := a.watches[id]; w.connected() {
		return a.metricsCollector(w.c), true
	}
	if tc := a.shellTerminalConn(id); tc != nil && tc.s.Status().State == session.Connected {
		return a.metricsCollector(tc), true
	}
	return nil, false
}

// shellError tells of what an action of the dashboard could not do.
func (a *App) shellError(err error) {
	if errors.Is(err, keychain.ErrLocked) {
		a.withSecrets(nil)
		return
	}
	a.toast(func(m locales.Messages) ui.Toast { return ui.Toast{Title: m.ErrGeneric(err.Error()), Type: "error"} })
}
