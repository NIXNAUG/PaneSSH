package app

import (
	"cmp"
	"context"
	"slices"
	"sync/atomic"
	"time"

	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/remote/session"
	"panessh/internal/secret/keychain"
	"panessh/internal/term/termview"
	"panessh/internal/term/vt"
)

// conn is what one pane shows, a terminal or a files browser, with its
// session: a shell, or for files no shell, on the host's connection that
// the panes on the host share (see session.Pool). Each pane still lives,
// reconnects and closes on its own.
type conn struct {
	waitingSecrets bool
	restorePending bool
	restoredQuiet  bool
	unattended     bool // no one watches it start: a login asking questions fails
	noPreConnect   bool // dials without the host's pre-connect command; set before it starts
	id             int
	kind           layout.Kind
	host           assets.Host
	s              *session.Session
	tv             *termview.View // terminal panes

	fs *filesState // files and editor panes (its SFTP client)
	ed *edWin      // editor windows
	// wake is how a terminal's session asks for frames, drawn the main
	// window's frame (App.frame) that last drew it (see paneWake)
	wake  paneWake
	drawn uint64
	// wid is the id of the workspace window that last drew the pane, whose
	// frames its session asks for (0 for the main one).
	wid atomic.Int32
	// handled is the failure a prompt was already shown for
	handled error
	// tried is, by a.typed key, the generation of the secret the last
	// attempt used (one per hop of a jump chain), so that a failure with
	// a secret since replaced does not ask again. Under App.mu.
	tried map[string]int

	// cwd is the directory a terminal last reported, cwdSeq when (from
	// App.cwdSeq), and up since when it is connected
	cwd    string
	cwdSeq int
	up     time.Time
	// name is what the server says its hostname is, asked once per
	// connect (nameConn) when a report names a host; see cwdOnHost
	name     string
	nameAsk  nameState
	nameConn int
	// probe is how far reading the shell's directory from the server
	// went, for a terminal that does not report it, per connect
	// (probeConn), probeAt when it was last read and probeMiss how many
	// reads in a row found nothing; see probeCwd
	probe     probeState
	probeConn int
	probeAt   time.Time
	probeMiss int
	// enterSeen is the shell's Enters as last seen, at enterAt, and
	// probeEnters as the last read started: an Enter since is read again
	// soon (probeAfterEnter). probeOK is how many reads found the directory.
	enterSeen   uint64
	enterAt     time.Time
	probeEnters uint64
	probeOK     int
	// start is what an SSH terminal's shell is given each time it starts
	// (see shellStart); tmuxConn is the connect it was last seen at,
	// tmuxUp when, and tmuxAt when the tmux session the terminal is in
	// was last read (tmuxReading while it is); see watchTmux
	start     *shellStart
	container bool // a terminal running a container shell

	tmuxConn    int
	tmuxUp      time.Time
	tmuxAt      time.Time
	tmuxReading bool
	// temp is the ID of the temporary host the pane was opened on, kept
	// after it is saved as a host, so that what was typed for it goes
	// when its last pane closes
	temp string
	// termNo is this pane's number among the host's terminal panes, in
	// the order they were opened, from 1. It stays until the pane
	// closes. A freed number is not reused while any other terminal pane
	// of that host is open; the count starts over when the last one
	// closes. Files panes are not numbered. 0 is not a terminal pane.
	termNo int
	// metCPU, metDisk, metNet, metGPU and metLoad are this pane's metrics
	// popovers; metMore is the popover of the items the bar has no room
	// for, metMoreItem the key of the item whose details it shows.
	metCPU, metDisk, metNet, metGPU, metLoad, metMore bool
	metMoreItem                                       string
	// metCompact drops the words of the metrics bar, for a pane too
	// narrow for them (metricsCompact)
	metCompact bool
	// metW is the width each item of the metrics bar took when last
	// shown, by key, for laying out the bar before it is shown;
	// metShown is metCompact as the bar was last shown, the mode of the
	// widths the last frame measured
	metW     map[string]float32
	metShown bool
	// ai is set for an AI pane. It has no session of its own.
	ai *aiState

	// xfer is a terminal's ZMODEM and trzsz transfers (armTransfers).
	xfer *xferPane
	// cmd tracks command execution and background completion (watchCommands).
	cmd cmdWatch
}

func (c *conn) item() layout.Item { return layout.Item{Kind: c.kind, ID: c.id} }

// close ends the connection and what runs on it.
func (c *conn) close() {
	if c.fs != nil {
		c.fs.close()
	}

	if c.s != nil {
		c.s.Close()
	}
}

// keepsDir says whether c is a terminal whose folder is kept for the cd
// back after a reconnect, read from the server when its shell does not
// report it (probeCwd): an SSH shell with no tmux session to attach and
// not opened for a command (returnDirWanted).
func (c *conn) keepsDir() bool {
	st := c.start
	if st == nil || c.container {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.mark == nil && st.host == "" && !st.ran && st.once == ""
}

// noteCwd keeps dir, the folder c's terminal reported at its connect
// number connects, for its shell's next start (shellStart.backDir).
func (c *conn) noteCwd(dir string, connects int) {
	if st := c.start; st != nil {
		st.mu.Lock()
		if connects != st.cwdConn {
			st.prevCwd, st.prevConn = st.cwd, st.cwdConn
		}
		st.cwd, st.cwdConn = dir, connects
		st.mu.Unlock()
	}
}

type sessTarget struct{ s *session.Session }

func (t sessTarget) Terminal() *vt.Terminal { return t.s.Term }

func (t sessTarget) Resize(cols, rows int) { t.s.Resize(cols, rows) }

// ClearScreen tells a local console that the terminal cleared its screen.
func (t sessTarget) ClearScreen() { t.s.ClearScreen() }

// Write sends typed input without waiting for the connection.
func (t sessTarget) Write(p []byte) (int, error) {
	if err := t.s.Send(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Open where a new session goes.
type openAt struct {
	pane int // 0 for a new tab
	edge layout.Edge
	// tile adds it to the grid of pane's tab, wherever there is room
	tile bool
}

// Connect opens a terminal to a saved host, in a new tab or on a pane.
func (a *App) Connect(hostID string, at openAt) (int, error) {
	return a.open(hostID, layout.Terminal, at)
}

// OpenFiles opens a files pane on a saved host, in a new tab or beside a
// pane.
func (a *App) OpenFiles(hostID string, at openAt) (int, error) {
	return a.open(hostID, layout.Files, at)
}

func (a *App) open(hostID string, kind layout.Kind, at openAt) (int, error) {
	return a.openIn(hostID, kind, at, "")
}

// openIn is open, with dir the folder a local terminal starts in.
func (a *App) openIn(hostID string, kind layout.Kind, at openAt, dir string) (int, error) {
	if ex := a.singleAt(kind, at); ex != nil {
		return a.reuse(ex, hostID, 0)
	}
	c, err := a.makeConnIn(hostID, kind, 0, dir)
	if err != nil {
		return 0, err
	}
	a.place(c, at)
	return c.id, nil
}

// makeConn builds a pane and registers it. It does not place or start it.
// An AI pane gets no SSH session.
func (a *App) makeConn(hostID string, kind layout.Kind, link int) (*conn, error) {
	return a.makeConnIn(hostID, kind, link, "")
}

// hereDir is the folder a terminal opened on server hostID starts in when
// it is opened from another one there: that one's, if the settings say so;
// "" for the server's own.
func (a *App) hereDir(hostID string) string {
	if !a.settings.NewTerminalHere || a.restoring || a.winState == nil || a.winState.shellView != shellViewContent {
		return ""
	}
	cn := a.focused()
	if cn == nil || cn.kind != layout.Terminal || cn.host.ID != hostID || cn.container {
		return ""
	}
	return cn.cwd
}

// makeConnIn is makeConn, with dir the folder a local terminal starts in.
func (a *App) makeConnIn(hostID string, kind layout.Kind, link int, dir string) (*conn, error) {
	if !a.ready() {
		return nil, keychain.ErrLocked
	}
	h, ok := a.host(hostID)
	if !ok {
		return nil, assets.ErrNotFound
	}
	// An assistant opens on any host: on these it types into the terminal.
	if isLocal(h.ID) && kind != layout.Terminal && kind != layout.AI {
		return nil, errLocalTerminalOnly
	}
	a.nextConn++
	c := &conn{id: a.nextConn, kind: kind, host: h}
	if isTemp(h.ID) {
		c.temp = h.ID
	}

	if kind == layout.AI {
		agentName := a.settings.AIDefaultAgent
		if agentName == "" || isLocal(h.ID) {
			agentName = "builtin"
		}
		c.ai = &aiState{agent: agentName, link: link, provider: a.defaultProvider(), effort: a.settings.AIEffort}
		a.conns[c.id] = c
		return c, nil
	}
	opts := session.Options{
		KeepAlive:     time.Duration(a.settings.KeepAliveSeconds) * time.Second,
		AutoReconnect: a.settings.AutoReconnect,
		NoShell:       kind != layout.Terminal,
		Local:         isLocal(h.ID),
		Term:          cmp.Or(h.Term, a.settings.TerminalType),
	}
	var cfg session.Config
	switch {
	case !isLocal(h.ID):
		cfg = a.hostConfig(h, c, func(ctx context.Context) (session.Credentials, error) { return a.credentials(c, h) })
	}
	if opts.Local {
		opts.Shell = a.shell(h.ID)
	}
	if kind == layout.Terminal {
		opts.Dir = h.TerminalDir
		if isLocal(h.ID) {
			opts.Dir = dir
		} else if here := a.hereDir(h.ID); here != "" {
			opts.Dir = here
		}
		if !opts.Local {
			c.start = &shellStart{host: h.Tmux, dir: opts.Dir, startup: h.Startup}
			opts.Start = a.shellStartCmd(c)
		}
	}
	c.s = session.New(cfg, opts, 80, 24)
	c.s.OnChange = a.invalidate
	if kind == layout.Terminal {
		c.s.OnChange = func() { c.wake.ask(func() { a.invalidateWin(int(c.wid.Load())) }, afterFunc) }
	}
	if kind != layout.Terminal {
		c.fs = a.newFiles()
		c.fs.transfers.Client = a.transferClient(c)
		c.fs.transfers.SetConcurrency(a.settings.TransferConcurrency)
	} else {
		if h.Encoding != "" {
			// An encoding this version does not know stays UTF-8.
			_ = c.s.Term.SetOutputEncoding(vt.OutputEncoding(h.Encoding))
		}
		c.tv = termview.New(sessTarget{c.s}, float32(a.settings.TerminalFontSize))

		c.tv.Family = a.termFamily()
		a.spaceTerm(c.tv)
		a.armOSC52(c)
		a.armTransfers(c)
		a.armExitClose(c)
		c.s.SetIdleSend(idleSendFor(a.settings, h))
		if a.termSeq == nil {
			a.termSeq = map[string]int{}
		}
		a.termSeq[h.ID]++
		c.termNo = a.termSeq[h.ID]
	}
	a.conns[c.id] = c
	return c, nil
}

// place shows c in the workspace and starts its session, when it has one.
func (a *App) place(c *conn, at openAt) {
	if t := a.ws.TabOf(at.pane); at.tile && t != nil {
		a.addTile(t, c.item())
	} else if at.pane == 0 || !a.ws.Place(c.item(), at.pane, at.edge) {
		a.ws.Open(c.item())
	} else if t, n := a.ws.Locate(c.id); c.kind == layout.Files && manyFiles(t) {
		a.evenRow(rowOf(t, n)) // files beside files share the room
	} else if sidePane(c.kind) && (at.edge == layout.Left || at.edge == layout.Right) {
		a.fitSideWidth(c)
	}
	a.shown(c)
}

// shown starts c, now in a pane, and focuses it.
func (a *App) shown(c *conn) {
	a.focusReq = c.id
	a.page = pageWorkspace
	if !a.restoring {
		// Anything that opens a pane brings the shell's content view with
		// it, whatever page the dashboard was showing.
		a.shellShowContent(a.shellTabFor(c))
	}
	a.startConn(c)
	if !a.restoring {
		a.saveLayout()
	}
}

// startConn starts c's session, once the secrets it needs are unlocked.
func (a *App) startConn(c *conn) {
	if c.temp == "" {
		a.store.Touch(c.host.ID)
	}

	if c.s != nil {
		if a.connectionNeedsSecrets(c.host) {
			c.waitingSecrets = true
			a.withSecrets(func() {
				if a.conns[c.id] == c {
					c.waitingSecrets = false
					c.s.Start()
				}
			})
		} else {
			c.s.Start()
		}
	}
}

// closeSoon closes the pane on the next frame. Closing while the frame
// is still walking the split tree overwrites the parent it is walking.
func (a *App) closeSoon(id int) {
	a.post(func() { a.CloseSession(id) })
}

// CloseSession closes a pane, terminal or files, and its connection.
func (a *App) CloseSession(id int) {
	if c := a.conns[id]; c != nil {
		a.closeItems([]layout.Item{c.item()})
	}
}

func (a *App) closeSession(id int) {
	c := a.conns[id]
	if c == nil {
		return
	}
	if c.kind == layout.AI {
		a.StopAI(id)
		if err := a.saveChat(c); err != nil {
			return
		}
	}
	a.finishCloseSession(c)
}

// finishCloseSession removes a pane after its history has been saved.
func (a *App) finishCloseSession(c *conn) {
	id := c.id
	defer a.enterOf(id)()
	a.clip.forget(id)
	if a.clipAsk != nil && a.clipAsk.pane == id {
		a.clipAsk = nil
	}

	a.dropXferAsk(id)

	a.keepSideWidth(c)
	t, p := a.ws.Locate(id)
	active := t != nil && t == a.ws.ActiveTab()
	var rowWidth float32
	if active && sidePane(c.kind) {
		rowWidth = a.rowWidth(rowOf(t, p), 0)
	}
	held := active && t.Focused().ID == id
	a.ws.Close(id)
	delete(a.conns, id)
	if t != nil && t.Tiled && slices.Contains(a.ws.Tabs, t) {
		a.tileTab(t)
	} else if rowWidth > 0 {
		a.closedBeside(t, rowWidth)
	}
	if c.kind == layout.Files && active && a.ws.ActiveTab() == t {
		a.focusFirstTerminal(t)
	} else if held {
		a.refocusAfterClose(t)
	}

	a.releaseTermNo(c)
	a.syncMetrics()
	// Copies go here, not in the goroutine. RemoveAll unlinks the file
	// before the folder, and c.close waits on the session.
	if c.fs != nil {
		c.fs.stopExternalEdits()
		c.fs.copies.close()
	}
	if c.ed != nil {
		a.closeEditorWindow(c)
	}
	go c.close()
	a.dropTemp(c.temp)
	if !a.closing {
		a.saveLayout()
	}
}

// focusFirstTerminal gives tab t's focus, and the keyboard, to its
// terminal opened first, so typing reaches the shell again once the
// files pane closes. A tab without a terminal keeps its focus.
func (a *App) focusFirstTerminal(t *layout.Tab) {
	var first *layout.Node
	for _, p := range t.Panes() {
		if p.Item.Kind == layout.Terminal && a.conns[p.Item.ID] != nil && (first == nil || p.Item.ID < first.Item.ID) {
			first = p
		}
	}
	if first == nil {
		return
	}
	t.Focus = first.ID
	a.focusReq = first.Item.ID
}

// refocusAfterClose passes the keyboard on once the focused pane of the
// shown tab t closed, so typing goes on without a click: in t, to its
// terminal opened first unless t already falls back on a terminal; with
// t gone, to the focused pane of the tab shown in its place.
func (a *App) refocusAfterClose(t *layout.Tab) {
	nt := a.ws.ActiveTab()
	if nt == nil {
		return
	}
	if nt == t {
		if c := a.conns[t.Focused().ID]; c == nil || c.kind != layout.Terminal {
			a.focusFirstTerminal(t)
		}
	}
	a.focusReq = nt.Focused().ID
}

// releaseTermNo forgets a host's pane numbers once its last terminal
// pane has closed, so the next one is 1 again.
func (a *App) releaseTermNo(c *conn) {
	if c.termNo == 0 {
		return
	}
	for _, o := range a.conns {
		if o.termNo > 0 && o.host.ID == c.host.ID {
			return
		}
	}
	delete(a.termSeq, c.host.ID)
}

// focused is what the active tab's focused pane shows: a session, never
// a tool pane, which works on the sessions.
func (a *App) focused() *conn {
	if c := a.focusedPane(); c != nil && !isTool(c.kind) {
		return c
	}
	return nil
}

// focusedPane is the active tab's focused pane, a tool pane too.
func (a *App) focusedPane() *conn {
	if t := a.ws.ActiveTab(); t != nil {
		return a.conns[t.Focused().ID]
	}
	return nil
}
