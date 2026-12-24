package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// View builds the main window.
func (a *App) View(c *ui.Context) { a.frameView(c, a.main) }

// frameView builds workspace window w (see app_winstate.go): the main one, or
// another without the sidebar and the settings.
func (a *App) frameView(c *ui.Context, w *winState) {
	a.mu.Lock()
	if w == a.main {
		a.svc, a.live = c.Services(), true
	} else {
		if a.wsSvc == nil {
			a.wsSvc = map[int]ui.Services{}
		}
		a.wsSvc[w.id] = c.Services()
	}
	a.mu.Unlock()
	a.frame++
	// Native callbacks run between frames and use the real clock; the Tester
	// uses its frame clock so clipboard snapshots and toast Undo expire together.
	if a.p.Post == nil {
		a.clip.now = func() time.Time { return c.Now() }
	}
	// What was posted runs in the window last focused, as between frames.
	a.drain()
	if !slices.Contains(a.wins, w) {
		return
	}
	a.winState = w
	if c.WindowActive() {
		a.focusWin = w
	}
	defer a.settle()
	defer a.noteHeld()
	defer a.markShown(w)
	a.closeEmpty(w)
	a.applyZoom(c, w == a.main)
	c.Root().ObserveInput(func(ev ui.InputEvent) { a.focusWin = w })
	sheets := w == a.sheetWin()
	m := locales.In(c.Locale())
	if sheets {
		for _, t := range a.toasts {
			c.AddToast(t(m))
		}
		a.toasts = nil
	}
	w.tabKeys.digits = [10]bool{}
	if !a.ready() {
		if w == a.main {
			a.unlockView(c)
		}
		return
	}
	if w == a.main {
		a.commitAgentSocket()
		a.commitPrompt()
	}
	a.commitMetricsMount()
	if w == a.main {
		a.syncWatches()
	}
	a.syncMetrics()
	a.wakeUndo(c)
	a.followCwd(c)
	a.watchTmux(c)

	base := *c.Theme()
	base.Font = a.fonts.ui
	tok := theme.For(a.settings.Theme, base.Dark)
	c.SetTheme(tok.Apply(base))
	a.localName = m.LocalTerminal()
	a.nameTools(m)
	a.fontToasts(c, m)
	a.shortcuts(c)
	a.watchCommands(c)
	// The bar at the top (clear) and the content (clearContent) show the
	// window's material as the appearance settings say, through a lighter
	// fill of their own.
	a.ensureBackground()
	imageBackground := a.hasBackground()
	vibrant := c.Vibrancy()
	clear := vibrant && a.settings.ChromeMaterial != settings.MaterialOpaque
	a.clearContent = imageBackground || vibrant && a.settings.ContentMaterial == settings.MaterialTranslucent
	if vibrant {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(tok.Sidebar)
	}
	a.drawBackground(c, tok)
	workspace := a.shellFrame(c, m, tok, clear)
	// A sheet has its own focus outside the workspace. Leave its keys
	// alone, while a workspace with no focused control keeps its shortcuts.
	if w.tabKeys.digits != [10]bool{} && c.Root().FocusWithin() && !workspace.FocusWithin() {
		w.tabKeys.digits = [10]bool{}
	}
	a.observeLayout(c)
	a.closeAskView(c, m, w)

	if !sheets {
		a.ContextMenuView(c)
		return
	}
	a.editorView(c, m)
	a.groupView(c, m)
	a.tabRenameView(c, m)
	a.credView(c, m)
	a.proxyView(c, m)
	a.backupView(c, m)
	a.highlightView(c, m)
	a.installView(c, m)
	a.quickView(c, m)
	a.importView(c, m)
	a.promptsView(c, m)
	a.oscAskView(c, m)
	a.xferAskView(c, m)
	a.xferDropView(c, m)
	a.aiSheets(c, m)
	a.aiAttachmentPreviewView(c, m, tok)
	a.ContextMenuView(c)
	a.costView(c, m)
	a.unlockModal(c, m, tok)
	a.masterPasswordView(c, m)
	a.updateSheet(c, m)
}
