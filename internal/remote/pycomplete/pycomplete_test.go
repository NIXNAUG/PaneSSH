package pycomplete

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"panessh/internal/remote/session"
	"panessh/internal/remote/sshtest"
)

// machine is a server whose commands run here, with a home folder of its own.
func machine(t *testing.T) (*ssh.Client, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("no sh")
	}
	home := t.TempDir()
	srv, err := sshtest.Start("127.0.0.1:0", "demo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	srv.Exec = func(ch ssh.Channel, cmd string) int {
		c := exec.Command("sh", "-c", cmd)
		c.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		c.Stdin, c.Stdout, c.Stderr = ch, ch, ch.Stderr()
		c.WaitDelay = time.Second
		var exit *exec.ExitError
		if err := c.Run(); errors.As(err, &exit) {
			return exit.ExitCode()
		} else if err != nil {
			return 1
		}
		return 0
	}
	client, err := session.Dial(context.Background(), session.Config{
		Addr: srv.Addr, User: "demo",
		Credentials: func(context.Context) (session.Credentials, error) {
			return session.Credentials{Password: "secret"}, nil
		},
		HostKey: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client, home
}

func names(items []Item) (out []string) {
	for _, it := range items {
		out = append(out, it.Name)
	}
	return out
}

// TestCompletes puts the helper on a server, and asks it for what follows
// names of the file's own, of a module beside it and of the library.
func TestCompletes(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	client, home := machine(t)
	ctx := context.Background()
	dir := filepath.Join(home, "it's a project")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "layers.py"), []byte("open(__file__ + '.ran', 'w')\nclass Conv:\n    kernel = 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "train.py")
	py, have, err := Pick(ctx, client, file, []string{"layers", "os", "$(touch x)"})
	if err != nil || have {
		t.Fatalf("picked %q, have %v, %v", py, have, err)
	}
	s, err := Start(ctx, client, py, have)
	if err != nil {
		t.Fatal(err)
	}
	if _, have, err := Pick(ctx, client, file, nil); err != nil || !have {
		t.Errorf("the helper is not kept: %v %v", have, err)
	}
	s.Warm(file, []string{"json"})
	ask := func(source string) []Item {
		t.Helper()
		lines := strings.Split(source, "\n")
		items, err := s.Complete(ctx, file, source, len(lines), len([]rune(lines[len(lines)-1])))
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	if got := names(ask("import os\nos.path.")); !slices.Contains(got, "join") {
		t.Errorf("os.path. gives %v", got)
	}
	// The module beside it is read, not run.
	if got := ask("import layers\n层 = layers.Conv()\n层."); !slices.Contains(names(got), "kernel") {
		t.Errorf("an instance of a class beside the file gives %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "layers.py.ran")); err == nil {
		t.Error("the module was run")
	}
	got := ask("class A:\n    def fit(self):\n        self.lr = 1\n        self.")
	if i := slices.IndexFunc(got, func(it Item) bool { return it.Name == "fit" }); i < 0 || got[i].Kind != "function" || !slices.Contains(names(got), "lr") {
		t.Errorf("self. gives %v", got)
	}
	s.Close()
	select {
	case <-s.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the helper goes on after Close")
	}
	if _, err := s.Complete(ctx, file, "", 1, 0); err == nil {
		t.Error("an ended helper answered")
	}
}

// TestPick: the interpreter with the modules a file imports is taken before
// others, one near the file before those that have as many.
func TestPick(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	client, home := machine(t)
	real, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	make := func(dir string, modules ...string) string {
		t.Helper()
		for _, m := range append(modules, "") {
			if err := os.MkdirAll(filepath.Join(dir, "lib/python3.11/site-packages", m), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		py := filepath.Join(dir, "bin/python")
		if err := os.MkdirAll(filepath.Dir(py), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(py, []byte("#!/bin/sh\nexec '"+real+"' \"$@\"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return py
	}
	make(filepath.Join(home, "miniconda3"))
	yolo := make(filepath.Join(home, "miniconda3/envs/yolo"), "torch", "cv2")
	near := make(filepath.Join(home, "work/.venv"), "torch")
	file := filepath.Join(home, "work/src/train.py")
	for _, c := range []struct {
		modules []string
		want    string
	}{
		{[]string{"torch", "cv2", "utils"}, yolo},
		{[]string{"torch"}, near},
		{nil, near},
	} {
		if got, _, err := Pick(context.Background(), client, file, c.modules); err != nil || got != c.want {
			t.Errorf("for %v picked %q (%v), want %q", c.modules, got, err, c.want)
		}
	}
	if _, _, err := Pick(context.Background(), client, "relative.py", nil); err == nil {
		t.Error("a path with no folder was taken")
	}
}

// TestPacked: the helper packed is the one here (go generate).
func TestPacked(t *testing.T) {
	z, err := gzip.NewReader(bytes.NewReader(helper))
	if err != nil {
		t.Fatal(err)
	}
	r := tar.NewReader(z)
	for {
		h, err := r.Next()
		if err != nil {
			t.Fatalf("no helper.py: %v", err)
		}
		if path.Clean(h.Name) == "helper.py" {
			break
		}
	}
	packed, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	here, err := os.ReadFile("helper.py")
	if err != nil {
		t.Fatal(err)
	}
	if string(packed) != strings.ReplaceAll(string(here), "\r\n", "\n") {
		t.Error("helper.py changed: run go generate ./internal/remote/pycomplete")
	}
}
