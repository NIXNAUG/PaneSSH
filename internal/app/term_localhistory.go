package app

import (
	"os"
	"runtime"
	"time"

	"panessh/internal/remote/session"
	"panessh/internal/remote/shellhist"
)

// historyEvery is how often the panel reads the files again; historyTimeout
// bounds one read; historyPage is how many commands the list shows before
// the button showing more.
const (
	historyTimeout = 20 * time.Second
)

// readLocalHistory reads this computer's history for the local shell sh;
// a variable so that tests can stand in.
var readLocalHistory = func(sh session.Shell) shellhist.History {
	home, _ := os.UserHomeDir()
	return shellhist.ReadLocal(shellhist.LocalCandidates(runtime.GOOS, home, os.Getenv), shellhist.LoginShell(sh.Path))
}
