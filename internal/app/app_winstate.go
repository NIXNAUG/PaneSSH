package app

import (
	"os"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/ui/kit"
)

// The app has one window for the workspace: the pages, and the tabs with
// their panes. Only the file editor opens windows of its own
// (edit_window.go).

// winState is what the window keeps of the workspace.
type winState struct {
	ws      *layout.Workspace
	tabKeys tabSysChar
	// page is what the window shows.
	page page
	// The dashboard shell (see page_frame.go): the page chosen, what shows in
	// its place, the server whose page is open or under the content, and the
	// filter of the search field.
	shellTab  int
	shellView shellView
	shellHost string
	// lastServer is the server whose page the window showed last, which the
	// Terminal tab opens again, and fromMetrics whether the page was opened
	// from the metrics, where Back leads then.
	lastServer  string
	fromMetrics bool
	// tabNames are the servers last in the top bar (serverTabs), and
	// tabsWidth how wide they are, 0 until drawn.
	tabNames  string
	tabsWidth float32
	// soleShown is set once the page of the only server was opened by itself.
	soleShown   bool
	shellSearch string
	// searchFocus gives the keys to that search's field at the next frame
	searchFocus bool
	// The local files page: its folder, and what was read of it.
	shellLocalDir      string
	shellLocalCacheDir string
	shellLocalEntries  []os.DirEntry
	shellLocalErr      error

	kit.Menus

	// finding shows the find bar of the focused terminal, query and match
	// what it looks for and the match shown.
	finding bool
	query   string
	match   int
	// focusReq is the session whose terminal takes the focus next frame
	focusReq int
	// paneBounds are where the panes were last frame, by session
	paneBounds map[int]ui.Rect
	// dropPreview is where a drag in progress would land, nil for none
	dropPreview *dropTarget
	// win is the window's buttons where the app draws them (see
	// WindowControls), maximized whether the window is
	win       *WindowControls
	maximized bool
}

// initWindow gives the app its window's state.
func (a *App) initWindow() { a.winState = newWinState(layout.New()) }

func newWinState(ws *layout.Workspace) *winState {
	return &winState{ws: ws, paneBounds: map[int]ui.Rect{}}
}

// focusMain brings the window to the front, off the frame.
func (a *App) focusMain() {
	if a.p.Post != nil && a.p.ActivateMainWindow != nil {
		a.p.Post(a.p.ActivateMainWindow)
	}
}

// SetQuitting says the app is quitting (on), or that the quit was
// canceled.
func (a *App) SetQuitting(on bool) {
	a.quitting.Store(on)
	if !on {
		a.extQuitApproved = false
	}
}

// paneToNewTab moves the pane showing id out of its tab to a tab of its
// own, which it shows.
func (a *App) paneToNewTab(id int) bool {
	t, p := a.ws.Locate(id)
	if t == nil || t.Root == p {
		return false
	}
	a.ws.Detach(id)
	a.showSplitOff(a.ws.ActiveTab())
	return true
}

// separateTab splits the tab of ID tabID into a tab for each of its panes,
// and shows the one of the pane that was focused.
func (a *App) separateTab(tabID int) bool {
	if !a.ws.Ungroup(tabID) {
		return false
	}
	a.showSplitOff(a.ws.ActiveTab())
	return true
}

// showSplitOff shows tab t, just split off, with the keyboard on its
// focused pane.
func (a *App) showSplitOff(t *layout.Tab) {
	a.settleFocus(t)
	a.page = pageWorkspace
	a.focusReq = t.Focused().ID
	a.saveLayout()
	a.invalidate()
}
