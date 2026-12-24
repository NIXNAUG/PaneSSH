package app

import (
	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// WindowControls are the window's buttons, for a window whose view draws
// them itself (Linux, Windows, where the system's are hidden): main hands
// them over once the window is made. On macOS the traffic lights stay and
// there are none.
type WindowControls struct {
	Minimize, Maximize, Unmaximize, Close func()
}

// windowButtons minimize, maximize or restore, and close the window of w,
// where the app draws them (WindowControls).
func windowButtons(c *ui.Context, m locales.Messages, tok theme.Tokens, w *WindowControls, maximized bool) {
	if w == nil {
		return
	}
	barLine(c, "winbtns").Gap(theme.Space(1)).Padding(0, 10, 0, 0).Children(func() {
		ui.Box(c).Width(1).Height(20).Shrink(0).Margin(0, 6, 0, 0).Background(tok.Line)
		if kit.ClickIcon(c, "winmin", icons.WinMinimize, m.WindowMinimize()) {
			w.Minimize()
		}
		if maximized {
			if kit.ClickIcon(c, "winmax", icons.WinRestore, m.WindowRestore()) {
				w.Unmaximize()
			}
		} else if kit.ClickIcon(c, "winmax", icons.WinMaximize, m.WindowMaximize()) {
			w.Maximize()
		}
		if (kit.IconButton{Icon: icons.Close, Label: m.WindowClose(), Danger: true}).Clicked(c, "winclose") {
			w.Close()
		}
	})
}

// barLine is a row of the title bar's controls, centered on the band's
// middle, where the traffic lights are and a tab's title is.
func barLine(c *ui.Context, key string) ui.Element {
	return ui.Row(c.Key(key)).FillHeight().Shrink(0).AlignItems(ui.Center)
}

// SetWindow gives the main window's buttons, where the app draws them.
func (a *App) SetWindow(w WindowControls) { a.post(func() { a.winState.win = &w }) }

// SetMaximized says whether the main window is maximized, for the button
// that maximizes or restores it.
func (a *App) SetMaximized(on bool) { a.post(func() { a.maximized = on }) }

// toolbarHeight is the height of the unified title and toolbar band.
const toolbarHeight = 40

// bandHeight is the toolbar band's height, at least what the window
// controls take.
func bandHeight(c *ui.Context) float32 {
	return max(c.TitleBar().Height, toolbarHeight)
}
