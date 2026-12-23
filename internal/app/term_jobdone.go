package app

import (
	"context"
	"log"
	"strconv"
	"time"

	"github.com/egoist/mygo/i18n"
	"panessh/internal/remote/session"
	"panessh/locales"
)

// Work that ends while no one watches is told of once, in a system
// notification, and marked in the list of sessions until looked at: a
// command of a terminal (term_cmdwatch.go), and what ran in a tmux session,
// whose list is read now and then for it while something runs in one.

// jobsEvery is how often the tmux sessions of a watched server are read
// with no page showing them.
const jobsEvery = 15 * time.Second

// job is what runs in a tmux session: the program in the foreground and
// since when it was seen to. quiet is set once the session was read back at
// its prompt: a script is there for a moment between two of its steps, so
// only a second reading in a row tells the end.
type job struct {
	name  string
	since time.Time
	quiet bool
}

// attended are the programs a person works in: leaving one is no news.
var attended = map[string]bool{
	"vi": true, "vim": true, "nvim": true, "nano": true, "emacs": true, "less": true, "more": true, "man": true,
	"top": true, "htop": true, "btop": true, "nvtop": true, "watch": true, "ssh": true, "mosh": true, "su": true, "sudo": true,
}

// startJobWatch reads the sessions of the watched servers every jobsEvery
// until the app closes.
func (a *App) startJobWatch() {
	ctx := a.life
	go func() {
		tick := time.NewTicker(jobsEvery)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				a.post(func() { a.readJobs(time.Now()) })
			}
		}
	}()
}

// readJobs has the sessions of each watched server read unless a page did
// lately.
func (a *App) readJobs(now time.Time) {
	if !a.settings.CommandDoneNotify {
		return
	}
	for _, w := range a.watches {
		if now.Sub(w.at) >= jobsEvery-time.Second {
			a.readSessions(w, now)
		}
	}
}

// noteJobs compares the sessions of w just read with what ran in them
// before, and tells of each whose program ended.
func (a *App) noteJobs(w *hostWatch, info session.TmuxInfo, now time.Time) {
	if !a.settings.CommandDoneNotify {
		w.jobs, w.done = nil, nil
		return
	}
	jobs, done := map[string]job{}, map[string]string{}
	least := time.Duration(a.settings.CommandDoneMinSeconds) * time.Second
	for _, s := range info.Sessions {
		was, ran := w.jobs[s.ID]
		if text, ok := w.done[s.ID]; ok && s.Idle() {
			done[s.ID] = text
		}
		switch {
		case !s.Idle():
			if !ran {
				was.since = now
			}
			jobs[s.ID] = job{name: s.Command, since: was.since}
		case ran && !was.quiet:
			was.quiet = true
			jobs[s.ID] = was
		case ran:
			if attended[was.name] || now.Sub(was.since) < least || a.sessionSeen(w.c.host.ID, s) {
				continue
			}
			done[s.ID] = was.name
			a.notifyDone(s.Name, a.liveHost(w.c.host).Label(), was.name, func() { a.openTmux(w.c.host.ID, s) })
		}
	}
	w.jobs, w.done = jobs, done
}

// sessionSeen reports whether the user looks at a terminal that is in the
// tmux session s of server id.
func (a *App) sessionSeen(id string, s session.TmuxSession) bool {
	cn := a.tmuxPane(id, s)
	return cn != nil && a.paneVisible(cn.id) && !a.inBackground()
}

// inBackground reports whether the user is at another program.
func (a *App) inBackground() bool {
	return a.p.MainWindowBackground != nil && a.p.MainWindowBackground()
}

// jobDone is what ended in the session of row s that was not looked at
// since: ok is false for nothing.
func (a *App) jobDone(s liveSession) bool {
	if s.cn != nil && s.cn.cmd.done {
		return true
	}
	if s.s == nil {
		return false
	}
	w := a.watches[s.h.ID]
	return w != nil && w.done[s.s.ID] != ""
}

// commandDone tells of the command of terminal cn that just ended.
func (a *App) commandDone(cn *conn) {
	name := a.liveHost(cn.host).Label()
	if t, _ := a.ws.Locate(cn.id); t != nil && t.Title != "" {
		name = t.Title
	}
	detail := ""
	if cw := &cn.cmd; cw.hasExitCode && cw.exitCode != 0 {
		detail = strconv.Itoa(cw.exitCode)
	}
	a.notifyDone(name, a.liveHost(cn.host).Label(), detail, func() { a.showPane(cn) })
}

// notifyDone shows that what, a program or for a terminal's command the
// code it failed with, ended in the session name of a server; a click shows
// the session.
func (a *App) notifyDone(name, server, what string, show func()) {
	notify := a.p.Notify
	if notify == nil {
		return
	}
	m := locales.In(i18n.Locale())
	body := m.JobDoneBody(what, a.pv(server))
	switch _, err := strconv.Atoi(what); {
	case what == "":
		body = m.JobDoneCommand(a.pv(server))
	case err == nil:
		body = m.JobDoneFailed(a.pv(server), what)
	}
	note := Notification{Title: m.JobDoneTitle(a.pv(name)), Body: body, OnClick: func() {
		a.post(func() {
			show()
			a.activateMainWindow()
			a.invalidate()
		})
	}}
	go func() {
		if _, err := notify(context.Background(), note); err != nil {
			log.Printf("show the notification of a command's end: %v", err)
		}
	}()
}
