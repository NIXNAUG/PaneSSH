package session

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestParseTmuxPane(t *testing.T) {
	want := TmuxPane{ID: "%3", History: 120, X: 0, Y: 1, Cols: 80, Rows: 23}
	p, ok, err := parseTmuxPane([]byte("@H %3 120 0 0 0 80 23 1\n"))
	if err != nil || !ok || p.Text != nil || p.ID != want.ID || p.History != want.History || p.Full || p.Y != 1 || p.Cols != 80 || p.Rows != 23 {
		t.Errorf("without text: %+v %v %v", p, ok, err)
	}
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	w.Write([]byte("@H %3 2 1 41 0 40 23 0\none\n\x1b[31mtwo\n"))
	w.Close()
	if p, ok, err = parseTmuxPane(z.Bytes()); err != nil || !ok || !p.Full || p.X != 41 || string(p.Text) != "one\n\x1b[31mtwo\n" {
		t.Errorf("packed: %+v %v %v", p, ok, err)
	}
	if _, ok, err = parseTmuxPane(nil); ok || err != nil {
		t.Errorf("in no session: %v %v", ok, err)
	}
	for _, s := range []string{"nonsense\n", "@H 3 1 0 0 0 80 23 0\n", "@H %3 x 0 0 0 80 23 0\n", "@H %3 1 0 0 0 0 23 0\n"} {
		if _, ok, err := parseTmuxPane([]byte(s)); ok || err == nil {
			t.Errorf("%q was taken", s)
		}
	}
}

// TestTmuxPaneReal reads the text above the panes of a real tmux: the
// active one, the one under a cell of the screen, of a session with its
// status line at the top, and of a program that draws the whole pane.
func TestTmuxPaneReal(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	tmp, err := os.MkdirTemp("", "tmux")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmp) })
	env := append(os.Environ(), "TMUX_TMPDIR="+tmp, "TMUX=", "SHELL=/bin/sh")
	run := func(args ...string) string {
		t.Helper()
		c := exec.Command("tmux", args...)
		c.Env = env
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() {
		k := exec.Command("tmux", "kill-server")
		k.Env = env
		k.Run()
	})
	srv := server(t)
	srv.Exec = func(ch ssh.Channel, cmd string) int {
		c := exec.Command("sh", "-c", cmd)
		c.Env, c.Stdout, c.Stderr = env, ch, ch.Stderr()
		var exit *exec.ExitError
		if err := c.Run(); errors.As(err, &exit) {
			return exit.ExitCode()
		} else if err != nil {
			return 1
		}
		return 0
	}
	client := dialClient(t, srv)
	ctx := context.Background()
	read := func(id string, x, y, lines int) TmuxPane {
		t.Helper()
		p, ok, err := TmuxPaneOf(ctx, client, "", id, x, y, lines)
		if err != nil || !ok {
			t.Fatalf("read %s: %v %v", id, ok, err)
		}
		return p
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("no %s", what)
			}
		}
	}

	if _, ok, err := TmuxPaneOf(ctx, client, "", "", -1, -1, 0); ok || err != nil {
		t.Errorf("a terminal in no session: %v %v", ok, err)
	}
	if _, _, err := TmuxPaneOf(ctx, client, "", "x; rm", -1, -1, 0); err == nil {
		t.Error("a bad session was taken")
	}
	id := run("new-session", "-d", "-P", "-F", "#{session_id}", "-x", "80", "-y", "24", `printf '\033[32m'; seq -f 'line %g' 100; exec sleep 60`)
	until("output", func() bool { return read(id, -1, -1, 0).History > 70 })
	p := read(id, -1, -1, 0)
	if p.Text != nil || p.Full || p.X != 0 || p.Y != 0 || p.Cols != 80 || p.Rows != 23 && p.Rows != 24 {
		t.Errorf("the pane is %+v", p)
	}
	p = read(id, -1, -1, 1000)
	text := string(p.Text)
	if n := strings.Count(text, "\n"); n != p.History+p.Rows || !strings.Contains(text, "\x1b[32mline 1\x1b") || !strings.Contains(text, "line 100") {
		t.Errorf("%d lines for %d above %d: %.80q", n, p.History, p.Rows, text)
	}
	if n := strings.Count(string(read(id, -1, -1, 5).Text), "\n"); n != 5+p.Rows {
		t.Errorf("5 lines above the screen read %d", n)
	}

	// A second pane to the right, under a status line at the top.
	run("set-option", "-g", "status-position", "top")
	run("split-window", "-h", "-t", id+":", "echo right; exec sleep 60")
	right := read(id, -1, -1, 0)
	if left := read(id, 3, 5, 10); left.ID != p.ID || left.X != 0 || left.Y != 1 || !strings.Contains(string(left.Text), "line 100") {
		t.Errorf("under a cell of the left pane: %+v", left)
	}
	if right.ID == p.ID || right.X == 0 || right.Y != 1 || right.History != 0 {
		t.Errorf("the active pane is %+v", right)
	}
	if on := read(id, right.X+2, 5, 0); on.ID != right.ID {
		t.Errorf("under a cell of the right pane: %+v", on)
	}
	run("resize-pane", "-Z", "-t", right.ID)
	if on := read(id, 3, 5, 0); on.ID != right.ID || on.X != 0 {
		t.Errorf("a pane taking the window: %+v", on)
	}
	run("new-window", "-t", id+":", `printf '\033[?1049h'; exec sleep 60`)
	until("full-screen program", func() bool { return read(id, -1, -1, 0).Full })
}
