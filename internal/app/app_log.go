package app

import (
	"log"
	"os"

	"panessh/internal/platform/applog"
)

func (a *App) openAppLog() {
	if a.p.LogsDir == "" {
		return
	}
	a.appLogMu.Lock()
	defer a.appLogMu.Unlock()
	if a.appLog != nil {
		return
	}
	lg, err := applog.Open(a.p.LogsDir, applog.Options{})
	if err != nil {
		log.Printf("panessh: runtime log unavailable: %v", err)
		return
	}
	a.appLog = lg
	if a.p.InstallStdLog {
		log.SetOutput(applog.Tee(lg, os.Stderr))
		a.stdLogInstalled = true
	}
}

func (a *App) closeAppLog() {
	a.appLogMu.Lock()
	lg := a.appLog
	installed := a.stdLogInstalled
	a.appLog = nil
	a.stdLogInstalled = false
	a.appLogMu.Unlock()
	if installed {
		log.SetOutput(os.Stderr)
	}
	if lg != nil {
		_ = lg.Close()
	}
}

func (a *App) logEvent(level, component, message string, fields map[string]any) {
	a.appLogMu.Lock()
	lg := a.appLog
	a.appLogMu.Unlock()
	if lg != nil {
		lg.Event(level, component, message, fields)
	}
}
