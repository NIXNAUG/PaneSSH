package session

import (
	"bytes"
	"context"
	"io"
	"sync"
	"testing"
	"time"
)

// fakeStream is the other end of a Telnet connection or serial port:
// say writes its output, typed is what was sent to it.
type fakeStream struct {
	r *io.PipeReader
	w *io.PipeWriter

	mu     sync.Mutex
	in     bytes.Buffer
	breaks int
}

func newFakeStream() *fakeStream {
	r, w := io.Pipe()
	return &fakeStream{r: r, w: w}
}

func (f *fakeStream) Read(p []byte) (int, error) { return f.r.Read(p) }

func (f *fakeStream) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.in.Write(p)
}

func (f *fakeStream) Close() error          { f.w.Close(); return nil }
func (f *fakeStream) Resize(int, int) error { return nil }

func (f *fakeStream) say(s string) { f.w.Write([]byte(s)) }

func (f *fakeStream) typed() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.in.String()
}

// breakStream can send a break, as a serial port.
type breakStream struct{ *fakeStream }

func (b breakStream) Break(time.Duration) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.breaks++
	return nil
}

// probeStream answers probes with answer.
type probeStream struct {
	*fakeStream
	answer func(ctx context.Context) (time.Duration, error)
}

func (p probeStream) Probe(ctx context.Context) (time.Duration, error) { return p.answer(ctx) }

func waitTyped(t *testing.T, f *fakeStream, want string) {
	t.Helper()
	waitFor(t, "typed "+want, func() bool { return f.typed() == want })
}

// TestLoginFeed: prompts match through colors and split writes, a
// password is answered once, and nothing after the login window.
func TestLoginFeed(t *testing.T) {
	now := time.Now()
	l := newLogin("pi", "pw", "\r\n", now)
	if got := l.feed([]byte("Last login: Mon Nov  2 10:00\r\n"), now); got != nil {
		t.Fatalf("answered a banner: %q", got)
	}
	if got := l.feed([]byte("raspberry log"), now); got != nil {
		t.Fatalf("answered half a prompt: %q", got)
	}
	if got := string(l.feed([]byte("in: "), now)); got != "pi\r\n" {
		t.Fatalf("user answer %q", got)
	}
	if got := string(l.feed([]byte("\x1b[33mPassword for pi:\x1b[0m "), now)); got != "pw\r\n" {
		t.Fatalf("password answer %q", got)
	}
	if got := l.feed([]byte("Password: "), now); got != nil {
		t.Fatalf("answered twice: %q", got)
	}

	late := newLogin("pi", "pw", "", now)
	if got := late.feed([]byte("login: "), now.Add(loginFor+time.Second)); got != nil {
		t.Fatalf("answered late: %q", got)
	}
	nouser := newLogin("", "pw", "", now)
	if got := nouser.feed([]byte("login: "), now); got != nil {
		t.Fatalf("answered with no user: %q", got)
	}
	if got := string(nouser.feed([]byte("Password: "), now)); got != "pw\r" {
		t.Fatalf("password answer %q", got)
	}
}
