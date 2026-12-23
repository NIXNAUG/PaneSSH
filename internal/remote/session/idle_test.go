package session

import (
	"strings"
	"testing"
	"time"
)

// idleQuiet is how long a test waits to see anti-idle input not sent:
// many times the interval the tests use.
const idleQuiet = 300 * time.Millisecond

// TestIdleSendSSH: over SSH the shell reads the Enter at its prompt,
// nothing goes while the user's text is on the line, and it goes again
// once the line is empty.
func TestIdleSendSSH(t *testing.T) {
	srv := server(t)
	s := New(Config{Addr: srv.Addr, User: "demo", Credentials: password("secret"), HostKey: trusted(t, srv).Callback()}, Options{}, 80, 24)
	defer s.Close()
	s.Start()
	waitState(t, s, Connected)
	waitText(t, s, "$")
	prompts := func() int { return strings.Count(s.Term.ScreenText(), "$") }
	s.SetIdleSend(IdleSend{Every: 20 * time.Millisecond})
	waitFor(t, "a prompt per Enter", func() bool { return prompts() >= 3 })
	if s.Enters() != 0 || s.UserEnters() != 0 {
		t.Fatalf("counted as Enters: %d, %d", s.Enters(), s.UserEnters())
	}

	s.SetIdleSend(IdleSend{})
	s.Write([]byte("ec"))
	waitText(t, s, "$ ec")
	n := prompts()
	s.SetIdleSend(IdleSend{Every: 20 * time.Millisecond})
	time.Sleep(idleQuiet)
	if got := prompts(); got != n {
		t.Fatalf("an Enter ran the typed line: %d prompts, then %d", n, got)
	}
	s.Write([]byte("\x7f\x7f"))
	waitFor(t, "a prompt after the line is empty", func() bool { return prompts() > n })
	if strings.Contains(s.Term.ScreenText(), "you said") {
		t.Fatal("the typed line ran")
	}
}
