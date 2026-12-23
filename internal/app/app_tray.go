package app

import "panessh/internal/secret/keychain"

// TrayAction is what an entry of the tray icon's menu does.
type TrayAction int

const (
	TrayOpenMain TrayAction = iota
	TraySettings
	TrayNewHost
	TrayLocalTerminal
	TrayQuit
)

// RunTrayAction does action in the main window, which shows.
func (a *App) RunTrayAction(action TrayAction) {
	a.focusWin = a.main
	a.settle()
	if !a.ready() && (action == TrayNewHost || action == TrayLocalTerminal) {
		a.toastError(keychain.ErrLocked.Error())
		return
	}
	switch action {
	case TrayOpenMain:
		a.closeSettings()
	case TraySettings:
		a.openSettings(a.prefNow())
	case TrayNewHost:
		a.editHost(nil)
	case TrayLocalTerminal:
		if _, err := a.OpenLocalTerminal(); err != nil {
			a.toastError(err.Error())
		}
	}
	a.invalidate()
}
