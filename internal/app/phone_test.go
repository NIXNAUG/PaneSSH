package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/layout"
	"panessh/internal/data/settings"
	"panessh/internal/remote/session"
	"panessh/internal/remote/sshtest"
	"panessh/internal/secret/keychain"
	"panessh/internal/term/vt"
)

// newPhoneApp is the app in a window of a phone, w by h.
func newPhoneApp(t *testing.T, w, h int, change ...func(*Platform)) (*App, *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	p := Platform{Phone: true, DataDir: dir, Secrets: keychain.NewMemory(), QuietKeychain: true, HomeDir: dir, CacheDir: filepath.Join(dir, "cache")}
	for _, fn := range change {
		fn(&p)
	}
	a, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.Start()
	tt := ui.NewTester(a.View, w, h)
	tt.SetLocale("en")
	tt.Frame()
	waitFor(t, tt, "credential store unlocked", a.unlocked)
	return a, tt
}

// tap touches the control named name with a finger.
func tap(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for _, x := range tt.AccessAll() {
		if x.Name == name && x.Role != ui.RoleText {
			tapAt(tt, x.Bounds.X+x.Bounds.W/2, x.Bounds.Y+x.Bounds.H/2)
			return
		}
	}
	t.Fatalf("no control %q; texts %q", name, tt.Texts())
}

func tapAt(tt *ui.Tester, x, y float32) {
	tt.FingerDown(x, y)
	tt.Advance(20 * time.Millisecond)
	tt.FingerUp(x, y)
	for range 4 {
		tt.Frame()
	}
}

// back is Android's back: Escape, then Back, from no key of a keyboard.
func back(tt *ui.Tester) {
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	tt.Frame()
}

func phoneShell(t *testing.T, first string) (*App, *ui.Tester, *conn, *scriptShell) {
	t.Helper()
	srv, sh := startScript(t, first)
	a, tt := newPhoneApp(t, 360, 800)
	c := connected(t, a, tt, srv)
	tt.Frame()
	sh.take()
	return a, tt, c, sh
}

// TestPhoneTerminalKeys: the keys under a terminal go to its shell, Ctrl
// holding for the next one, typed or tapped, alone.
func TestPhoneTerminalKeys(t *testing.T) {
	a, tt, c, sh := phoneShell(t, "$ ")
	tap(t, tt, "Escape")
	expectRead(t, tt, sh, "\x1b")
	tap(t, tt, "Up")
	expectRead(t, tt, sh, "\x1b[A")
	tap(t, tt, "|")
	expectRead(t, tt, sh, "|")
	tap(t, tt, "Control C")
	expectRead(t, tt, sh, "\x03")

	tap(t, tt, "Show keyboard")
	if a.phoneKeyboardOn != c.id {
		t.Fatal("the terminal has no keyboard")
	}
	tap(t, tt, "Control")
	if !a.phone.term.ctrl {
		t.Fatal("Control does not hold")
	}
	tt.Type("rr")
	expectRead(t, tt, sh, "\x12r")
	tap(t, tt, "Control")
	tap(t, tt, "Left")
	expectRead(t, tt, sh, "\x1b[1;5D")
	tap(t, tt, "Alt")
	tt.Type("b")
	expectRead(t, tt, sh, "\x1bb")
	tap(t, tt, "Hide keyboard")
	if a.phoneKeyboardOn != 0 {
		t.Error("the keyboard stays")
	}
}

// TestPhoneControlComposed: a letter an input method composes goes with
// Ctrl once, and is not typed when the method ends.
func TestPhoneControlComposed(t *testing.T) {
	a, tt, _, sh := phoneShell(t, "$ ")
	tap(t, tt, "Show keyboard")
	tap(t, tt, "Control")
	tt.Compose("c", 1)
	expectRead(t, tt, sh, "\x03")
	tt.Compose("", 0)
	tt.Frame()
	tt.Type("ok")
	var got string
	waitFor(t, tt, "ok", func() bool { got += sh.take(); return strings.Contains(got, "ok") })
	if got != "ok" {
		t.Errorf("typed %q", got)
	}
	if a.phone.term.ctrl {
		t.Error("Control still holds")
	}
}

// TestPhoneTerminalFinger: a finger that moves scrolls, and brings no
// keyboard; a tap does; and a program reading the mouse gets the tap alone.
func TestPhoneTerminalFinger(t *testing.T) {
	a, tt, c, sh := phoneShell(t, strings.Repeat("line\r\n", 200)+"$ ")
	waitFor(t, tt, "output", func() bool { return strings.Contains(c.s.Term.ScreenText(), "$") })
	x, y := cellPoint(t, tt, c, 5, 5)
	tt.FingerDown(x, y)
	for i := range 20 {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(x, y+float32(i*10))
	}
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(x, y+190)
	tt.Frame()
	if c.tv.Offset == 0 {
		t.Error("the finger did not scroll")
	}
	if a.phoneKeyboardOn != 0 {
		t.Error("scrolling brought the keyboard")
	}
	tapAt(tt, x, y)
	if a.phoneKeyboardOn != c.id {
		t.Error("a tap did not bring the keyboard")
	}
	c.tv.Offset = 0
	sh.out <- "\x1b[?1000h\x1b[?1006h"
	waitFor(t, tt, "mouse mode", func() bool { return c.s.Term.Modes().Mouse != vt.MouseOff })
	tt.Frame()
	sh.take()
	tt.FingerDown(x, y)
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(x, y+4)
	tt.Frame()
	time.Sleep(20 * time.Millisecond)
	if got := sh.take(); got != "" {
		t.Errorf("a finger that has not lifted reported %q", got)
	}
	tt.FingerUp(x, y+4)
	tt.Frame()
	expectRead(t, tt, sh, "\x1b[<0;6;6m")
}

// TestPhoneSelect: holding a word chooses it, a finger then extends the
// choice, and back leaves it.
func TestPhoneSelect(t *testing.T) {
	a, tt, c, _ := phoneShell(t, "alpha beta gamma")
	waitFor(t, tt, "output", func() bool { return strings.Contains(c.s.Term.ScreenText(), "gamma") })
	x, y := cellPoint(t, tt, c, 7, 0)
	tt.FingerDown(x, y)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	tt.FingerUp(x, y)
	tt.Frame()
	if got := c.tv.SelectedText(); got != "beta" {
		t.Fatalf("held, chose %q", got)
	}
	x2, _ := cellPoint(t, tt, c, 15, 0)
	tt.FingerDown(x, y)
	for i := range 8 {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(x+(x2-x)*float32(i+1)/8, y)
		tt.Frame()
	}
	tt.FingerUp(x2, y)
	tt.Frame()
	if got := c.tv.SelectedText(); got != "beta gamma" {
		t.Errorf("extended to %q", got)
	}
	back(tt)
	if a.phone.term.selecting || c.tv.Selected {
		t.Error("back did not leave the choice")
	}
	if a.winState.shellView != shellViewContent {
		t.Error("back left the terminal too")
	}
	back(tt)
	if a.winState.shellView == shellViewContent {
		t.Error("back does not leave the terminal")
	}
}

// TestPhoneBackKeepsEscape: Android's back leaves a focused terminal and
// types nothing in it, while the Escape of a keyboard goes to the shell.
func TestPhoneBackKeepsEscape(t *testing.T) {
	a, tt, c, sh := phoneShell(t, "$ ")
	if taken, done := a.phoneTermInput(c, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEscape}, a.svc); taken || !done {
		t.Error("the terminal takes Android's back")
	}
	if _, done := a.phoneTermInput(c, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEscape, PhysicalKey: ui.KeyEscape}, a.svc); done {
		t.Error("a keyboard's Escape is not the terminal's")
	}
	tt.Frame()
	if got := sh.take(); got != "" {
		t.Errorf("typed %q", got)
	}
}

// TestPhoneFiles: a tap opens a folder, back goes up again, then leaves; and
// saving a file asks where its copy goes.
func TestPhoneFiles(t *testing.T) {
	skipWindowsSFTP(t)
	srv, err := sshtest.Start("127.0.0.1:0", "demo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	srv.SFTPRoot = t.TempDir()
	os.MkdirAll(filepath.Join(srv.SFTPRoot, "runs", "exp"), 0o755)
	os.WriteFile(filepath.Join(srv.SFTPRoot, "runs", "log.txt"), []byte("epoch 1"), 0o644)
	saved := make(chan string, 1)
	a, tt := newPhoneApp(t, 360, 800, func(p *Platform) {
		p.SaveCopy = func(path, name string) (string, error) {
			b, err := os.ReadFile(path)
			saved <- name + ": " + string(b)
			return "content://" + name, err
		}
	})
	h := addHost(t, a, srv, "box", "secret")
	a.known.Add(srv.Addr, srv.HostKey.PublicKey())
	a.shellGo(shellFilesTab)
	a.shellOpenFiles(h.ID)
	cn := a.focused()
	s := &cn.fs.remote
	waitFor(t, tt, "files", func() bool { return len(s.entries) > 0 })
	tt.Frame()
	start := s.dir
	tap(t, tt, "runs")
	waitFor(t, tt, "runs", func() bool { return strings.HasSuffix(s.dir, "/runs") && len(s.entries) == 2 })
	tt.Frame()
	a.phoneSave(cn, s.dir+"/log.txt")
	waitFor(t, tt, "the copy", func() bool { return len(saved) == 1 })
	if got := <-saved; got != "log.txt: epoch 1" {
		t.Errorf("saved %q", got)
	}
	back(tt)
	waitFor(t, tt, "back up", func() bool { return s.dir == start })
	back(tt)
	if a.winState.shellView != shellViewPage {
		t.Error("back does not leave the files")
	}
}

// TestPhoneEditor: a text file opens in place of the files, and back asks
// about its unsaved changes.
func TestPhoneEditor(t *testing.T) {
	skipWindowsSFTP(t)
	srv, err := sshtest.Start("127.0.0.1:0", "demo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	srv.SFTPRoot = t.TempDir()
	file := filepath.Join(srv.SFTPRoot, "a.py")
	os.WriteFile(file, []byte("x = 1\n"), 0o644)
	a, tt := newPhoneApp(t, 360, 800)
	h := addHost(t, a, srv, "box", "secret")
	a.known.Add(srv.Addr, srv.HostKey.PublicKey())
	a.shellOpenFiles(h.ID)
	cn := a.focused()
	waitFor(t, tt, "files", func() bool { return len(cn.fs.remote.entries) > 0 })
	tt.Frame()
	tap(t, tt, "a.py")
	waitFor(t, tt, "the editor", func() bool { return a.phoneEditorConn() != nil })
	ecn := a.phoneEditorConn()
	ed := ecn.ed.tabs[0]
	waitFor(t, tt, "the editor's connection", func() bool { return ecn.s.Status().State == session.Connected })
	tt.Frame()
	ed.st.Insert("y = 2\n")
	tt.Frame()
	back(tt)
	if a.phoneEditorConn() == nil || !ecn.ed.shutOpen {
		t.Fatal("back dropped the unsaved changes")
	}
	mustClick(t, tt, "Save")
	waitFor(t, tt, "saved and closed", func() bool { return a.phoneEditorConn() == nil })
	if b, _ := os.ReadFile(file); string(b) != "y = 2\nx = 1\n" {
		t.Errorf("saved %q", b)
	}
	if a.focused() != cn {
		t.Error("closing the file does not show the files")
	}
}

// TestPhoneTablet: a wide window has the pages at its side, and the
// assistant beside the terminal it is about; a narrow one shows it in the
// terminal's place, and back returns to the terminal.
func TestPhoneTablet(t *testing.T) {
	srv, _ := startScript(t, "$ ")
	a, tt := newPhoneApp(t, 1280, 800)
	c := connected(t, a, tt, srv)
	tt.Frame()
	mustFind(t, tt, "Metrics")
	tap(t, tt, "AI Assistant")
	tab := a.ws.ActiveTab()
	ai := a.tabPane(tab, layout.AI)
	if ai == nil || ai.ai.link != c.id {
		t.Fatal("no assistant on the terminal")
	}
	box := mustFind(t, tt, "Terminal box")
	if side := a.paneBounds[ai.id]; side.X < box.X+box.W {
		t.Errorf("the assistant at %v is not beside the terminal at %v", side, box)
	}
	tt.SetSize(400, 800)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Terminal box"); ok {
		t.Error("a phone shows the terminal under its assistant")
	}
	back(tt)
	mustFind(t, tt, "Terminal box")
	if a.tabPane(tab, layout.AI) != ai {
		t.Error("back closed the assistant")
	}
}

// TestPhoneOnItsSide: a phone on its side shows every page at its left, and
// with the keyboard up the terminal has lines to type in, in place of the bar,
// which comes back with the keyboard gone.
func TestPhoneOnItsSide(t *testing.T) {
	srv, _ := startScript(t, "$ ")
	a, tt := newPhoneApp(t, 800, 360)
	const status, keyboard = 42, 225
	tt.SetInsets(status, 0, 0, 36)
	c := connected(t, a, tt, srv)
	tt.Frame()
	if r := mustFind(t, tt, "More"); r.Y+r.H > 360-phoneGestureBar {
		t.Errorf("the last page is cut off at %v", r)
	}
	tap(t, tt, "Show keyboard")
	tt.SetInsets(status, 0, keyboard, 36)
	for range 3 {
		tt.Frame()
	}
	if a.phoneKeyboardOn != c.id {
		t.Fatal("the terminal lost the keyboard")
	}
	if b := a.paneBounds[c.id]; b.H < 40 {
		t.Errorf("the terminal is %v high over the keyboard", b.H)
	}
	if r := mustFind(t, tt, "HOME"); r.Y+r.H > 360-keyboard {
		t.Errorf("the keys are under the keyboard, at %v", r)
	}
	tt.SetInsets(status, 0, 0, 36)
	tt.Frame()
	tt.Frame()
	mustFind(t, tt, "Hide keyboard")
}

// TestPhoneOnItsSideBeside: what is typed in beside a terminal keeps the
// keyboard when it comes to show alone.
func TestPhoneOnItsSideBeside(t *testing.T) {
	srv, _ := startScript(t, "$ ")
	a, tt := newPhoneApp(t, 800, 360)
	c := connected(t, a, tt, srv)
	tt.Frame()
	tap(t, tt, "AI Assistant")
	ai := a.tabPane(a.ws.ActiveTab(), layout.AI)
	if ai == nil {
		t.Fatal("no assistant")
	}
	r := a.paneBounds[ai.id]
	tapAt(tt, r.X+r.W/2, r.Y+r.H-60)
	if a.focused() != ai {
		t.Fatal("the assistant does not take the focus")
	}
	tt.SetInsets(42, 0, 225, 0)
	for range 3 {
		tt.Frame()
	}
	tt.Type("hi")
	tt.Frame()
	if ai.ai.input != "hi" {
		t.Errorf("typed %q: the keyboard went", ai.ai.input)
	}
	if _, ok := tt.Find("HOME"); ok {
		t.Error("the terminal takes room from it")
	}
	tt.SetInsets(42, 0, 0, 0)
	tt.Frame()
	tt.Frame()
	if a.paneBounds[c.id].W == 0 {
		t.Error("the terminal does not come back")
	}
}

// TestPhoneLongError: a fingerprint in the text of a failure breaks inside
// the screen.
func TestPhoneLongError(t *testing.T) {
	srv, _ := startScript(t, "$ ")
	a, tt := newPhoneApp(t, 360, 800)
	h := addHost(t, a, srv, "box", "secret")
	a.shellOpenServer(h.ID)
	a.openWatch(h.ID)
	waitFor(t, tt, "the question about its key", func() bool { return a.hostKey != nil })
	a.askingKey = false
	text, _ := a.connectText(en, a.viewHost(h), time.Now())
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no error; texts %q", tt.Texts())
	}
	if r.X < 0 || r.X+r.W > 360 {
		t.Errorf("the error goes from %v to %v", r.X, r.X+r.W)
	}
}

// TestPhoneMenuHeld: holding a server opens its menu, and a tap beside the
// menu only closes it.
func TestPhoneMenuHeld(t *testing.T) {
	srv, _ := startScript(t, "$ ")
	a, tt := newPhoneApp(t, 360, 800)
	addHost(t, a, srv, "box", "secret")
	a.shellGo(shellFilesTab)
	tt.Frame()
	tt.Frame()
	r := mustFind(t, tt, "box")
	tt.FingerDown(r.X+5, r.Y+5)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	tt.FingerUp(r.X+5, r.Y+5)
	tt.Frame()
	tt.Frame()
	if menuOf(a) == nil {
		t.Fatal("no menu")
	}
	tapAt(tt, r.X-20, r.Y+5) // the row's icon, beside the menu
	if menuOf(a) != nil {
		t.Error("the menu stays")
	}
	if a.winState.shellView != shellViewPage {
		t.Error("the tap went through the menu")
	}
}

// TestPhoneTakesComputersBackup: a computer's backup brings its servers and
// preferences to a phone, not the sizes and programs that fit the computer.
func TestPhoneTakesComputersBackup(t *testing.T) {
	a, _ := newPhoneApp(t, 360, 800)
	in := settings.Default()
	in.TerminalFontSize, in.UIZoom, in.LocalKeys, in.KeepAliveSeconds = 22, 150, true, 77
	in.FileEditor = settings.FileEditorSystem
	in.Updates = settings.UpdateAuto
	encoded, err := json.Marshal(backupPayload{Settings: in})
	if err != nil {
		t.Fatal(err)
	}
	p, err := unpackBackup(encoded)
	if err != nil {
		t.Fatal(err)
	}
	want := a.settings
	if err := a.restoreBackup(en, p); err != nil {
		t.Fatal(err)
	}
	s := a.settings
	if s.KeepAliveSeconds != 77 {
		t.Errorf("keep-alive %d, want the computer's", s.KeepAliveSeconds)
	}
	if s.TerminalFontSize != want.TerminalFontSize || s.UIZoom != want.UIZoom || s.LocalKeys || s.FileEditor != want.FileEditor || s.Updates != want.Updates {
		t.Errorf("font %d, zoom %d, local keys %v, editor %q", s.TerminalFontSize, s.UIZoom, s.LocalKeys, s.FileEditor)
	}
}
