package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"panessh/internal/remote/session"
)

// TestJobDone: what runs in a tmux session is told of once when it ends,
// read twice at its prompt, and marked until the session is opened; what a
// person works in, and what the user changed, is not.
func TestJobDone(t *testing.T) {
	a, _ := newTestApp(t)
	var mu sync.Mutex
	var notes []Notification
	a.p.Notify = func(_ context.Context, n Notification) (func(), error) {
		mu.Lock()
		notes = append(notes, n)
		mu.Unlock()
		return func() {}, nil
	}
	told := func() int {
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		return len(notes)
	}
	h := savedHost(t, a, "gpu", "10.0.0.8")
	w := &hostWatch{c: &conn{host: h, kind: kindWatch}}
	a.watches = map[string]*hostWatch{h.ID: w}
	now := time.Now()
	read := func(command string) {
		now = now.Add(jobsEvery)
		info := session.TmuxInfo{Sessions: []session.TmuxSession{{ID: "$1", Name: "train", Command: command}}}
		a.noteJobs(w, info, now)
		w.info = info
	}
	row := func() liveSession { return liveSession{h: h, s: &w.info.Sessions[0]} }

	read("python3")
	read("python3")
	read("bash") // between two steps of a script, for all that is known
	read("python3")
	if told() != 0 || a.jobDone(row()) {
		t.Fatal("a script between two steps was told of as over")
	}
	read("bash")
	read("bash")
	if told() != 1 || !a.jobDone(row()) {
		t.Fatalf("%d notices of the job's end, want 1", len(notes))
	}
	if n := notes[0]; n.Title != "train is done" || n.Body != "python3 has ended on gpu." {
		t.Fatalf("notice %q: %q", n.Title, n.Body)
	}
	read("bash")
	if told() != 1 || !a.jobDone(row()) {
		t.Fatal("told of again, or no longer marked before it was looked at")
	}
	delete(w.done, "$1") // as openTmux does

	read("vim")
	read("bash")
	read("bash")
	if told() != 1 || a.jobDone(row()) {
		t.Fatal("told of an editor being left")
	}

	read("python3")
	w.peekAgain() // the user renamed or closed a session here
	read("bash")
	read("bash")
	if told() != 1 {
		t.Fatal("told of what the user changed")
	}

	s := a.Settings()
	s.CommandDoneNotify = false
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	read("python3")
	read("bash")
	read("bash")
	if told() != 1 || a.jobDone(row()) {
		t.Fatal("told of with the setting off")
	}
}
