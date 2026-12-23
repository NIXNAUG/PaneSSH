package app

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"

	"panessh/internal/ai/console"
	"panessh/internal/remote/session"
)

type busyTestWriter func([]byte) (int, error)

func (w busyTestWriter) Write(p []byte) (int, error) { return w(p) }

func TestBusyTerminalInputDoesNotRetryAfterCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	attempts := 0
	w := busyWriter{ctx: ctx, w: busyTestWriter(func(p []byte) (int, error) {
		attempts++
		if attempts == 1 {
			cancel()
			return 0, session.ErrInputBusy
		}
		return len(p), nil
	})}
	if n, err := w.Write([]byte("show run\r")); n != 0 || err != context.Canceled || attempts != 1 {
		t.Fatalf("bytes=%d error=%v attempts=%d", n, err, attempts)
	}
}

func TestTerminalToolCancellationKeepsResultAndStopCause(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	tools := &termTools{}
	res := console.Result{Status: console.AtPrompt, Output: "finished"}
	if out, code, err := tools.result(ctx, res, nil); code != 0 || err != nil || !strings.Contains(out, "finished") {
		t.Fatalf("completed result lost: %q %d %v", out, code, err)
	}
	cleanup := errors.Join(context.Canceled, console.ErrStopUnconfirmed)
	if out, code, err := tools.result(ctx, console.Result{Status: console.Timeout}, cleanup); code != -1 || !errors.Is(err, console.ErrStopUnconfirmed) || !errors.Is(err, context.Canceled) || out != "status: timeout" {
		t.Fatalf("unconfirmed stop lost: %q %d %v", out, code, err)
	}
}

// fakeSwitch is a Telnet switch on ln that answers a few commands; lines
// is what was typed into it, a line at a time.
func fakeSwitch(t *testing.T, ln net.Listener) (lines func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.Write([]byte("switch#"))
		var line []byte
		// iac is the Telnet command being skipped: 0 none, 1 its command
		// byte, 2 its option byte, 3 inside a subnegotiation, 4 an IAC there.
		iac := 0
		buf := make([]byte, 256)
		for {
			n, err := c.Read(buf)
			if err != nil {
				return
			}
			for _, b := range buf[:n] {
				switch {
				case iac == 1 && b == 250:
					iac = 3
				case iac == 1 && b >= 251:
					iac = 2
				case iac == 1, iac == 2:
					iac = 0
				case iac == 3 && b == 255:
					iac = 4
				case iac == 3:
				case iac == 4:
					iac = 3
					if b == 240 {
						iac = 0
					}
				case b == 255:
					iac = 1
				case b == '\r' || b == '\n':
					if len(line) == 0 {
						continue
					}
					cmd := string(line)
					line = nil
					mu.Lock()
					got = append(got, cmd)
					mu.Unlock()
					switch cmd {
					case "show version":
						c.Write([]byte(cmd + "\r\nCisco IOS 15.2\r\n --More-- "))
					case "reload":
						c.Write([]byte(cmd + "\r\nProceed with reload? [confirm]"))
					default:
						c.Write([]byte(cmd + "\r\n% Invalid input\r\nswitch#"))
					}
				case b == ' ' && len(line) == 0:
					c.Write([]byte("\r          \ruptime is 3 days\r\nswitch#"))
				case b == 0:
				default:
					line = append(line, b)
				}
			}
		}
	}()
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), got...)
	}
}
