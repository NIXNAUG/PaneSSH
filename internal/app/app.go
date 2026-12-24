// Package app is PaneSSH's interface: the host sidebar, the tabs and split
// panes (native terminals and files browsers alike) and the settings, built with
// MyGo's immediate-mode ui package. Everything platform-specific (the
// window's theme and language, the keychain, the updater, file dialogs)
// comes in through Platform, so the whole interface runs in ui.Tester.
package app

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	appicon "panessh/icon"
	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/data/localkeys"
	"panessh/internal/data/settings"
	"panessh/internal/platform/applog"
	"panessh/internal/platform/awake"
	"panessh/internal/remote/session"
	"panessh/internal/secret/keychain"
	"panessh/internal/secret/vault"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// Platform is what the app needs from the system, including an explicit
// system keychain and a persistent data directory for encrypted secrets.
type Platform struct {
	// Post asynchronously schedules a callback on the application UI thread,
	// even with every window hidden; it must never run the callback inline.
	// When nil, queued callbacks run before the next View frame (ui.Tester).
	Post func(func())
	// SetTrayIcon changes the system tray icon immediately; an error leaves it unchanged.
	SetTrayIcon func(style string) error
	// SetRememberLayout changes native geometry persistence; errors leave it unchanged.
	// A successful change returns an undo that restores its exact previous state.
	SetRememberLayout func(bool) (undo func() error, err error)
	// CopySecret puts a secret on the clipboard marked as confidential, so
	// clipboard histories and other devices leave it out; nil copies it as
	// any text.
	CopySecret func(text string) error
	// OpenPath opens a file in its default app; nil can't.
	OpenPath func(path string) error
	// Notify shows a system notification and returns how to withdraw it.
	// The context cancels delivery, including any wait for permission. This
	// hook runs off the UI thread. A nil hook means notifications are unavailable.
	Notify func(context.Context, Notification) (withdraw func(), err error)
	// MainWindowBackground and ActivateMainWindow run on the UI thread.
	MainWindowBackground func() bool
	ActivateMainWindow   func()
	// HideMainWindow hides only the main window from the welcome page.
	// Nil disables closing an empty workspace with the close-pane action.
	HideMainWindow func()
	// MainWindowPosition is where the main window's top-left corner is on
	// the screen, for a tab torn out of it; nil can't tell.
	MainWindowPosition func() (x, y int)

	// CacheDir is where files opened in another app are copied, the
	// user's cache folder when "".
	CacheDir string
	// Storage is where the data may move, nil where it cannot (macOS,
	// installed copies, a data folder set from outside).
	Storage *Storage
	// DataDir holds application metadata and encrypted credentials; it is required
	// unless ResolveStorage supplies the persistent storage paths.
	DataDir string
	// LogsDir holds the local runtime diagnostic log when non-empty.
	LogsDir string
	// InstallStdLog routes Go's default logger to LogsDir as well as stderr
	// while the app is open. Tests leave it false.
	InstallStdLog bool
	Version       string
	// Secrets stores only the random master key; failures keep the secrets locked.
	Secrets        keychain.Backend
	SecretLockPath string
	SecretScope    string
	// QuietKeychain is that the system keychain never asks the user, so
	// that PaneSSH unlocks what it saved by itself as it starts.
	QuietKeychain  bool
	StartupError   error
	ResolveStorage func() (StoragePaths, error)

	// SetTheme and SetLocale apply the user's choice to the window.
	SetTheme  func(theme.Mode)
	SetLocale func(tag string)
	// PickFile shows the system's open dialog; it may block. Optional
	// extensions limit selectable file types; none accepts all files.
	PickFile func(title string, extensions ...string) (string, error)
	// PickFiles is PickFile choosing several files.
	PickFiles func(title string, extensions ...string) ([]string, error)
	// SaveFile shows the system's save dialog, at path to begin with; it
	// may block. "" with no error is a cancel.
	SaveFile func(title, path string) (string, error)
	// PickFolder shows the system's open dialog for a folder, in start to
	// begin with; it may block. "" with no error is a cancel.
	PickFolder func(title, start string) (string, error)
	// OpenWith lets the user choose the app that opens path, then opens
	// it there. It may block and can report context.Canceled. nil can't.
	OpenWith func(path, title string) error
	// OpenWindow opens a window of its own showing spec's view, for the
	// file editor; it may block, and is never called on a frame. nil
	// can't.
	OpenWindow func(spec WindowSpec) Window
	// Dial replaces net.Dialer, for tests.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// HomeDir overrides the user's home for tests, including where the
	// app looks for Downloads and .ssh/config.
	HomeDir string
	// LocalUser is the login name a host without one defaults to, as ssh
	// does; "" is the user running the app.
	LocalUser string
	// WatchNetwork calls changed, on any goroutine, each time this
	// computer's network changes or it wakes from sleep, until ctx ends
	// (netwatch.Watch); nil tells nothing.
	WatchNetwork func(ctx context.Context, changed func())
	// Awake is the system's hold that keeps the computer from sleeping
	// while files transfer (awake.System); nil holds nothing.
	Awake awake.Backend

	// Updates finds and installs newer versions; nil in a copy that no
	// release updates, as a build from source.
	Updates Updater
	// Quit quits the app, once every window agrees.
	Quit func()

	// OpenAtLogin reports whether the system starts the app as the user
	// logs in, and SetOpenAtLogin changes it; both run on the UI thread.
	// nil SetOpenAtLogin can't.
	OpenAtLogin    func() bool
	SetOpenAtLogin func(bool) error
}

// WindowSpec is a window the app opens beside the main one.
type WindowSpec struct {
	Title         string
	Width, Height int
	// StateKey remembers the window's size and place between launches.
	StateKey string
	View     func(*ui.Context)
	// Closing is asked when the user closes the window; false keeps it
	// open. It runs on no frame.
	Closing func() bool
	// Closed is told once the window is gone.
	Closed func()
	// Workspace makes it a window of the workspace, as the main one is:
	// its view draws the title bar, on the window's material, and the
	// window's buttons where the system's are hidden, which Controls
	// hands over; Maximized is told each time it is maximized or
	// restored.
	Workspace bool
	Controls  func(WindowControls)
	Maximized func(bool)
	// FullScreen receives the native state and the request function
	// when the window opens and when a transition completes.
	FullScreen func(on bool, set func(bool))
	// WatchTabKeys attaches the workspace's Windows menu-key handler on the UI thread.
	WatchTabKeys func(hwnd uintptr)
	// X and Y are where its top-left corner goes on the screen, when
	// Placed; else the system places it.
	X, Y   int
	Placed bool
}

// Window is a window OpenWindow opened. Its methods may be called on no
// frame only.
type Window interface {
	Focus()
	Close()
	SetTitle(string)
	// SetEdited marks the window as holding unsaved changes.
	SetEdited(bool)
}

type page int

const (
	// pageWorkspace is the tabs and their panes.
	pageWorkspace page = iota
	pageSettings
)

// App is the interface's state. Its View runs on the UI thread; work in
// the background posts its results with post.
type App struct {
	// winState is the workspace window being drawn, or between frames
	// the one last focused (see app_winstate.go): its tabs, its menus, its
	// focus.
	*winState
	p           Platform
	logo        *ui.Bitmap
	settings    settings.Settings
	background  backgroundState
	store       *assets.Store
	kc          *keychain.Keychain
	keychainOK  bool
	known       *session.KnownHosts
	sysDesktops map[string]int
	conns       map[int]*conn
	nextConn    int
	// pool shares one authenticated connection per host among its panes
	pool *session.Pool
	// netStop stops telling of network changes; probing is set while the
	// pool's connections are checked after one (see app_netchange.go)
	netStop context.CancelFunc
	probing atomic.Bool
	mu      sync.Mutex
	queue   []func()
	posted  bool
	closed  bool
	svc     ui.Services
	live    bool
	// clearContent is set while the content shows the window's material,
	// as the appearance settings ask (see contentFill)
	clearContent bool
	frame        uint64
	// toasts are shown at the next frame, said from outside one
	toasts []func(m locales.Messages) ui.Toast
	// winSvc are the services of the editor windows, by their conn,
	// which invalidate redraws too. Under mu.
	winSvc map[int]ui.Services
	// wins are the workspace windows, the main one first, which is main;
	// focusWin is the one last focused, nextWin the number of the last
	// one opened. wsSvc are the services of the others, by their id,
	// which invalidate redraws too. Under mu. quitting is set while the
	// app quits: the windows close without asking, keeping their tabs; the
	// system's thread reads it as a window closes.
	wins     []*winState
	main     *winState
	focusWin *winState
	nextWin  int
	wsSvc    map[int]ui.Services
	quitting atomic.Bool
	themeIdx int
	fonts    fontState
	zoom     zoomState
	// appLog is PaneSSH's local runtime diagnostic log when LogsDir is set.
	appLogMu        sync.Mutex
	appLog          *applog.Logger
	stdLogInstalled bool
	// Launch requests wait for startup. The UI thread owns this state.
	launchActions []func()
	launchReady   bool
	// life ends as the app closes
	life     context.Context
	stopLife context.CancelFunc

	// the state of each concern, declared where it is used
	connectPrompts
	hostSheets
	settingsState
	secretSheets
	assistants
	agentAccess
	dashboard
	updateState
	termShared
	filesShared
	layoutKeep
}

// New opens the app's data.
func New(p Platform) (*App, error) {
	a := &App{p: p, conns: map[int]*conn{}, pool: session.NewPool(), typed: map[string]string{}, typedGen: map[string]int{}, skipKeys: map[string]bool{}, rememberKeys: map[string]localkeys.Remembered{}, lk: localkeys.Open(""), temps: map[string]assets.Host{}, pct: map[int]*float32{}, metrics: map[string]*session.Collector{}, aiRecent: map[string]int{}, sysDesktops: map[string]int{}}
	a.initWindows()
	a.logo = appicon.Bitmap()
	a.awake = awake.New(p.Awake)
	a.settings = settings.Default()
	a.shells = detectShells()
	a.kdf = vault.DefaultParams
	a.life, a.stopLife = context.WithCancel(context.Background())
	a.kc = keychain.New(lockedSecrets{})

	err := a.prepareStorage()
	a.unlock.err = err
	a.syncChoices()
	a.resolveFonts(false, false, false)

	return a, err
}

func (a *App) loadData() error {
	p := a.p
	var errs []error
	path := func(name string) string {
		if p.DataDir == "" {
			return ""
		}
		return filepath.Join(p.DataDir, name)
	}
	if p.DataDir != "" {
		if err := os.MkdirAll(p.DataDir, 0o700); err != nil {
			errs = append(errs, err)
		}
		if s, err := settings.Load(path("settings.json")); err == nil {
			a.settings = s
		} else {
			errs = append(errs, err)
		}
	}
	if !a.settings.ForgetPage {
		a.main.shellTab = a.settings.LastPage
	}
	a.lk = localkeys.Open(path("localkeys.json"))
	st, err := assets.Open(path("hosts.json"))
	if err != nil {
		errs = append(errs, err)
		return errors.Join(errs...)
	}
	a.store = st
	if kh := path("known_hosts"); kh != "" {
		a.known, err = session.OpenKnownHosts(kh)
		if err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// copySecret puts the secret s on the clipboard, marked as confidential
// where the platform can (Platform.CopySecret), else as any text.
func (a *App) copySecret(c *ui.Context, s string) {
	if a.p.CopySecret == nil || a.p.CopySecret(s) != nil {
		c.WriteClipboard(s)
	}
}

// Store returns the host store.
func (a *App) Store() *assets.Store { return a.store }

// Keychain returns the keychain in use, and whether it is the system's.
func (a *App) Keychain() (*keychain.Keychain, bool) { return a.kc, a.keychainOK }

// Start applies the saved theme and language to the window.
func (a *App) Start() {
	a.reportStorageMove()
	a.loadFonts()
	a.probeDesktop()
	if a.p.SetTheme != nil {
		a.p.SetTheme(a.settings.Theme)
	}
	if a.p.SetLocale != nil && a.settings.Language != "" {
		a.p.SetLocale(a.settings.Language)
	}
	if !a.ready() {
		a.unlock.modal = true
		if a.login.inTray {
			// What keeps the app from starting is in its window.
			a.activateMainWindow()
		}
		return
	}
	a.startIndependent()
	a.startUpdates()
	a.probeUnlock()
	a.startJobWatch()
}

// post runs fn on the UI thread, without requiring a visible window.
func (a *App) post(fn func()) {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.queue = append(a.queue, fn)
	schedule := a.p.Post != nil && !a.posted
	if schedule {
		a.posted = true
	}
	a.mu.Unlock()
	if schedule {
		a.p.Post(func() {
			a.mu.Lock()
			a.posted = false
			a.mu.Unlock()
			a.drain()
			a.invalidate()
		})
	}
	a.invalidate()
}

func (a *App) invalidate() {
	a.mu.Lock()
	svc, live := a.svc, a.live
	wins := make([]ui.Services, 0, len(a.winSvc)+len(a.wsSvc))
	for _, w := range a.winSvc {
		wins = append(wins, w)
	}
	for _, w := range a.wsSvc {
		wins = append(wins, w)
	}
	a.mu.Unlock()
	if live {
		svc.Invalidate()
	}
	for _, w := range wins {
		w.Invalidate()
	}
}

func (a *App) drain() {
	a.mu.Lock()
	q := a.queue
	a.queue = nil
	a.mu.Unlock()
	for _, fn := range q {
		a.mu.Lock()
		closed := a.closed
		a.mu.Unlock()
		if closed {
			return
		}
		fn()
	}
}

// Close ends every session and port forward.
func (a *App) Close() {
	a.closeBackground()
	a.mu.Lock()
	a.closed = true
	a.queue = nil
	a.mu.Unlock()
	a.unlock.mu.Lock()
	defer a.unlock.mu.Unlock()
	a.unlock.closed = true
	a.unlock.after = nil
	a.stopLife()
	if a.netStop != nil {
		a.netStop()
	}

	a.stopCollectors()
	a.stopMCP()
	a.waitMCP()
	if !a.closing {
		a.closing = true
		a.flushLayout()
	}
	for _, c := range a.conns {
		if c.kind == layout.AI {
			a.saveChat(c)
		}
	}
	for id, c := range a.conns {
		a.clip.forget(id)
		if c.kind == layout.AI {
			a.StopAI(c.id)
		}
		c.close()
	}
	a.stopACPProbes()
	a.waitACP()
	a.awake.Close()
	a.clipAsk = nil
	a.xfer = xferState{}

	if a.kc != nil && (!a.unlock.busy || a.unlock.completed) {
		a.closeSecrets(a.kc)
	}
	a.unlock.ready.Store(false)
	a.closeAppLog()
}
