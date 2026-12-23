package app

import (
	"io"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"panessh/internal/data/layout"
	"panessh/internal/data/settings"
	"panessh/internal/remote/session"
	"panessh/internal/remote/sshtest"
	"panessh/internal/secret/keychain"
	"panessh/locales"
)

// watchServer is a server that answers the tmux scripts with one session
// training a model.
func watchServer(t *testing.T) *sshtest.Server {
	t.Helper()
	srv, err := sshtest.Start("127.0.0.1:0", "demo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	srv.Exec = func(ch ssh.Channel, cmd string) int {
		if !strings.Contains(cmd, "tmux") {
			return 127
		}
		io.WriteString(ch, "@V tmux 3.4\n@S $3\t1\t1\t1700000000\t1700000300\t/srv\tyolo_train\n@X $3\tpython3\t/srv/runs/\n"+
			"|     37/100      9.84G      1.1      1.4      1.0         57        640: 40% ━━━━╸─────── 162/405 9.8it/s 16.5s<24.8s\n")
		return 0
	}
	return srv
}

func trustServer(t *testing.T, a *App, srv *sshtest.Server) {
	t.Helper()
	if err := a.known.Add(srv.Addr, srv.HostKey.PublicKey()); err != nil {
		t.Fatal(err)
	}
}

// A server the app can log in to is connected with no pane open, and its
// tmux sessions are read; opening one attaches in a terminal, once, on
// the same connection.
func TestWatchOpensTmux(t *testing.T) {
	autoWatch = true
	defer func() { autoWatch = false }()
	srv := watchServer(t)
	a, tt := newTestApp(t)
	h := addHost(t, a, srv, "box", "secret")
	tt.Frame()
	if a.watches[h.ID] != nil {
		t.Fatal("connected to a server whose host key is unknown")
	}
	trustServer(t, a, srv)
	a.shellGo(shellTerminalsTab)
	waitFor(t, tt, "sessions read", func() bool { w := a.watches[h.ID]; return w != nil && w.read })
	w := a.watches[h.ID]
	if len(a.ws.Tabs) != 0 || srv.Logins() != 1 {
		t.Fatalf("%d tabs, %d logins", len(a.ws.Tabs), srv.Logins())
	}
	if p := w.runs["$3"]; p.Epoch != 37 || p.Epochs != 100 || p.Pct != 40 {
		t.Errorf("progress %+v", p)
	}
	s, ok := w.info.Session("$3")
	if !ok || s.Name != "yolo_train" || s.Command != "python3" {
		t.Fatalf("session %+v", s)
	}
	a.openTmux(h.ID, s)
	cn := a.focused()
	if cn == nil || cn.kind != layout.Terminal {
		t.Fatal("no terminal opened")
	}
	waitFor(t, tt, "attached", func() bool { return strings.Contains(cn.s.Term.ScreenText(), "attach-session -t '$3'") })
	// The files beside it follow the session, not the shell it is run from.
	if dir, in, _ := a.tmuxDir(cn, time.Now()); !in || dir != "/srv/runs" {
		t.Errorf("in the folder %q, %v", dir, in)
	}
	a.openTmux(h.ID, s)
	if len(a.ws.Tabs) != 1 || a.focused() != cn || srv.Logins() != 1 {
		t.Errorf("opened again: %d tabs, %d logins", len(a.ws.Tabs), srv.Logins())
	}
	// Disconnected from the dashboard, the terminal keeps the connection
	// and the watch stays away.
	a.closeWatch(h.ID)
	tt.Frame()
	tt.Frame()
	if w := a.watches[h.ID]; w == nil || w.c != nil || cn.s.Status().State != session.Connected {
		t.Error("closing the watch did not leave the terminal alone")
	}
}

// A watch that failed by itself asks nothing; opening the server asks.
func TestWatchFailureAsksOnlyUser(t *testing.T) {
	autoWatch = true
	defer func() { autoWatch = false }()
	srv := watchServer(t)
	a, tt := newTestApp(t)
	trustServer(t, a, srv)
	h := addHost(t, a, srv, "box", "wrong")
	waitFor(t, tt, "failed", func() bool { return a.watches[h.ID].status().State == session.Failed })
	tt.Frame()
	if a.prompt != nil {
		t.Fatal("a connection of its own asked for a password")
	}
	a.shellOpenServer(h.ID)
	waitFor(t, tt, "password asked", func() bool { return a.prompt != nil })
}

// The page the dashboard was left at is where it starts, unless told not
// to.
func TestDashboardStartsAtLastPage(t *testing.T) {
	dir := t.TempDir()
	a, _ := newTestAppIn(t, dir)
	a.shellGo(shellFilesTab)
	if s, err := settings.Load(a.p.DataDir + "/settings.json"); err != nil || s.LastPage != shellFilesTab {
		t.Fatalf("left at %d, %v", s.LastPage, err)
	}
	a.Close()
	b, err := New(Platform{DataDir: dir, Secrets: keychain.NewMemory(), HomeDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.main.shellTab != shellFilesTab {
		t.Errorf("started at %d", b.main.shellTab)
	}
}

// A server's GPUs are a ring of its card, between the memory and the disk:
// their average load, and the memory of all; none has no ring.
func TestCardGPU(t *testing.T) {
	a, _ := newTestApp(t)
	m := locales.In("en")
	if n := len(a.cardGauges(m, session.Reading{})); n != 3 {
		t.Fatalf("%d rings without a GPU", n)
	}
	one := session.GPU{Util: 90, UtilOK: true, MemUsed: 10240, MemTotal: 24576, MemOK: true}
	gs := a.cardGauges(m, session.Reading{GPUs: []session.GPU{one}})
	if len(gs) != 4 || gs[2].label != "GPU" || gs[2].text() != "90%" || gs[2].sub != "10.0/24 G" {
		t.Errorf("one GPU: %+v", gs)
	}
	// One that does not tell its load is left out of the average.
	idle, mute := session.GPU{UtilOK: true, MemTotal: 24576, MemOK: true}, session.GPU{}
	if g := gpuGauge([]session.GPU{one, idle, mute}); g.label != "GPU ×3" || g.pct != 45 || g.sub != "10.0/48 G" {
		t.Errorf("several: %+v", g)
	}
	if g := gpuGauge([]session.GPU{mute}); g.ok || g.text() != "—" || g.sub != "" {
		t.Errorf("unknown: %+v", g)
	}
}
