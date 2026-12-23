package app

import (
	"errors"
	"io"
	"os"
	"testing"

	"panessh/internal/remote/session"
)

// TestMain keeps the tests off the SSH agent of the machine running them:
// hosts that ask for their password try the agent's keys first. A test
// that needs an agent serves its own. It also keeps the dashboard from
// connecting to servers by itself: the tests count connections.
func TestMain(m *testing.M) {
	session.DialAgent = func() (io.ReadWriteCloser, error) { return nil, errors.New("no agent in tests") }
	autoWatch = false
	os.Exit(m.Run())
}
