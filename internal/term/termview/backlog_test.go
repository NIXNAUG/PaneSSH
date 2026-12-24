package termview

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/term/vt"
)

// muxed is a view of a program on the alternate screen whose panes the test
// answers for.
type muxed struct {
	t    *testing.T
	v    *View
	term *vt.Terminal
	out  []byte
	asks []ask
	now  time.Time
}

type ask struct {
	x, y   int
	text   bool
	answer func(Pane, error)
}

func newMuxed(t *testing.T) *muxed {
	m := &muxed{t: t, term: vt.New(20, 6), now: time.Unix(1000, 0)}
	m.v = New(recordTarget{m.term, &m.out}, 13)
	m.v.CellW, m.v.CellH, m.v.Cols, m.v.Rows, m.v.sized = 8, 16, 20, 6, true
	m.v.AskPane = func(x, y int, text bool, answer func(Pane, error)) {
		m.asks = append(m.asks, ask{x, y, text, answer})
	}
	m.term.WriteString("\x1b[?1049h\x1b[Hlive one\r\nlive two\x1b[6;1H[main] 0:sh")
	m.frame()
	return m
}

// frame does what a frame does before it draws.
func (m *muxed) frame() {
	v := m.v
	if alt := m.term.Modes().AltScreen; alt != v.back.alt {
		v.startBack(alt)
	}
	m.term.SnapshotInto(&v.Snap, v.Offset)
	v.paintBack(&v.Snap, m.now)
	v.Offset, v.First, v.w, v.h = v.Snap.Offset, v.Snap.First, 180, 116
}

func (m *muxed) wheel(notches float32) {
	m.t.Helper()
	if !m.v.Input(ui.InputEvent{Kind: ui.InputScroll, X: 20, Y: 20, DY: notches, Time: m.now}, fakeClipboard{}) {
		m.t.Fatal("the wheel was not taken")
	}
	m.frame()
}

// answer answers the one ask waiting.
func (m *muxed) answer(p Pane, err error) ask {
	m.t.Helper()
	if len(m.asks) != 1 {
		m.t.Fatalf("%d asks", len(m.asks))
	}
	q := m.asks[0]
	m.asks = nil
	q.answer(p, err)
	m.frame()
	return q
}

func (m *muxed) row(y int) string { return strings.TrimRight(m.v.Snap.Lines[y].String(), " ") }

// pane is a pane over the whole screen but its last row, with n lines above.
func pane(n int) Pane { return Pane{Cols: 20, Rows: 5, Lines: n} }

func withText(p Pane) Pane {
	var b strings.Builder
	for i := range p.Lines + p.Rows {
		fmt.Fprintf(&b, "old %d\n", i)
	}
	p.Text = []byte(b.String())
	return p
}

// TestBacklogWheel: the wheel goes through the text tmux keeps above its
// pane, the status line staying, and at the bottom the pane is live again;
// nothing goes to the program.
func TestBacklogWheel(t *testing.T) {
	m := newMuxed(t)
	if q := m.answer(pane(50), nil); q.text || q.x != -1 {
		t.Errorf("the first ask is %+v", q)
	}
	if _, _, ok := m.v.ScrollBar(); !ok {
		t.Error("no scrollbar in tmux")
	}
	m.wheel(1)
	if len(m.asks) != 0 || m.v.Offset != 0 {
		t.Errorf("down at the bottom: %d asks, offset %d", len(m.asks), m.v.Offset)
	}
	m.wheel(-1)
	m.wheel(-1)
	if m.row(0) != "live one" || m.v.Offset != 6 {
		t.Errorf("while it is read: %q, offset %d", m.row(0), m.v.Offset)
	}
	if q := m.answer(withText(pane(50)), nil); !q.text || q.x != 1 || q.y != 0 {
		t.Errorf("the ask for the text is %+v", q)
	}
	if m.row(0) != "old 44" || m.row(4) != "old 48" || m.row(5) != "[main] 0:sh" || m.v.Snap.CursorVisible {
		t.Errorf("scrolled back it shows %q … %q, %q", m.row(0), m.row(4), m.row(5))
	}
	// The program goes on beside it.
	m.term.WriteString("\x1b[1;1Hnew\x1b[6;1H[main] 1:vi")
	m.frame()
	if m.row(0) != "old 44" || m.row(5) != "[main] 1:vi" {
		t.Errorf("after output: %q, %q", m.row(0), m.row(5))
	}
	for range 40 {
		m.wheel(-1)
	}
	if m.v.Offset != 50 || m.row(0) != "old 0" {
		t.Errorf("at the top: offset %d, %q", m.v.Offset, m.row(0))
	}
	for range 40 {
		m.wheel(1)
	}
	if m.v.showing() || m.v.Offset != 0 || !strings.HasPrefix(m.row(0), "new") {
		t.Errorf("back at the bottom: offset %d, %q", m.v.Offset, m.row(0))
	}
	if len(m.out) != 0 || len(m.asks) != 0 {
		t.Errorf("sent %q, %d asks", m.out, len(m.asks))
	}
}

// TestBacklogKeys: a key goes to the program and brings its pane back, also
// before the text came.
func TestBacklogKeys(t *testing.T) {
	m := newMuxed(t)
	m.answer(pane(50), nil)
	m.wheel(-1)
	m.answer(withText(pane(50)), nil)
	m.v.Send([]byte("x"))
	m.frame()
	if m.v.showing() || m.row(0) != "live one" || string(m.out) != "x" {
		t.Errorf("after a key: %q, sent %q", m.row(0), m.out)
	}
	m.out = m.out[:0]
	m.wheel(-1)
	m.v.Send([]byte("y"))
	m.answer(withText(pane(50)), nil)
	if m.v.showing() || m.v.Offset != 0 || string(m.out) != "y" {
		t.Errorf("a key before the text: offset %d, sent %q", m.v.Offset, m.out)
	}
}

// TestBacklogFull: a program that draws the whole pane gets the wheel as
// arrows, and so does one that is not in tmux; the first lines wait for the
// answer that says so.
func TestBacklogFull(t *testing.T) {
	full := pane(50)
	full.Full = true
	m := newMuxed(t)
	m.answer(pane(50), nil)
	m.wheel(-1)
	if len(m.out) != 0 {
		t.Fatalf("sent %q before the answer", m.out)
	}
	m.answer(full, nil)
	if want := strings.Repeat("\x1b[A", 3); string(m.out) != want || m.v.Offset != 0 || m.v.showing() {
		t.Errorf("up in an editor sent %q, offset %d", m.out, m.v.Offset)
	}
	if _, _, ok := m.v.ScrollBar(); ok {
		t.Error("a scrollbar for an editor")
	}
	m.out = m.out[:0]
	m.wheel(1)
	if want := strings.Repeat("\x1b[B", 3); string(m.out) != want || len(m.asks) != 0 {
		t.Errorf("down in an editor sent %q, %d asks", m.out, len(m.asks))
	}
	// Long after, the pane may be at a prompt again: it is asked first.
	m.out, m.now = m.out[:0], m.now.Add(paneStale)
	m.wheel(1)
	if len(m.out) != 0 {
		t.Errorf("sent %q to a pane not known", m.out)
	}
	if m.answer(pane(50), nil); len(m.out) != 0 {
		t.Errorf("sent %q to a prompt", m.out)
	}

	m = newMuxed(t)
	m.answer(Pane{}, nil)
	m.wheel(-1)
	m.answer(Pane{}, nil)
	m.wheel(-1)
	if want := strings.Repeat("\x1b[A", 6); string(m.out) != want || len(m.asks) != 0 {
		t.Errorf("outside tmux sent %q, %d asks", m.out, len(m.asks))
	}
}

// TestBacklogFails: text that cannot be read leaves the view where it was.
func TestBacklogFails(t *testing.T) {
	m := newMuxed(t)
	m.answer(pane(50), nil)
	m.wheel(-1)
	m.answer(Pane{}, errors.New("gone"))
	if m.v.Offset != 0 || len(m.out) != 0 || len(m.asks) != 0 {
		t.Errorf("offset %d, sent %q, %d asks", m.v.Offset, m.out, len(m.asks))
	}
	// Leaving the alternate screen forgets the pane, and a late answer.
	m.wheel(-1)
	late := m.asks[0]
	m.term.WriteString("\x1b[?1049l")
	m.frame()
	late.answer(withText(pane(50)), nil)
	m.frame()
	if m.v.showing() || m.v.Offset != 0 {
		t.Error("the pane's text shows after tmux went")
	}
}

// TestBacklogBeside: the text of one pane of several shows where it is, and
// is selected by its own lines and columns.
func TestBacklogBeside(t *testing.T) {
	m := newMuxed(t)
	p := Pane{X: 10, Y: 1, Cols: 10, Rows: 4, Lines: 30}
	m.answer(p, nil)
	m.wheel(-1)
	m.answer(withText(p), nil)
	if m.row(0) != "live one" || m.row(1) != "live two  old 27" || m.row(4) != "          old 30" {
		t.Errorf("shows %q, %q, %q", m.row(0), m.row(1), m.row(4))
	}
	at := func(col, row int) (float32, float32) { return Pad + (float32(col)+0.5)*8, Pad + (float32(row)+0.5)*16 }
	press := func(kind ui.InputKind, col, row int) {
		x, y := at(col, row)
		m.v.Input(ui.InputEvent{Kind: kind, X: x, Y: y, Clicks: 1, Time: m.now}, fakeClipboard{})
	}
	press(ui.InputPointerDown, 10, 1)
	press(ui.InputPointerMove, 15, 2)
	press(ui.InputPointerUp, 15, 2)
	if got := m.v.SelectedText(); got != "old 27\nold 28" {
		t.Errorf("selected %q", got)
	}
	if from, to, _ := m.v.rowMarks(1, m.v.First+1, m.v.Snap.Lines[1]); from != 10 || to != 19 {
		t.Errorf("row 1 is marked %d–%d", from, to)
	}
	if from, to, _ := m.v.rowMarks(0, m.v.First, m.v.Snap.Lines[0]); from <= to {
		t.Errorf("a row beside the pane is marked %d–%d", from, to)
	}
}

// TestBacklogFind: a search goes through the text above the pane too.
func TestBacklogFind(t *testing.T) {
	m := newMuxed(t)
	m.answer(pane(50), nil)
	m.v.UpdateFind("old 7", true, m.now)
	m.frame()
	m.answer(withText(pane(50)), nil)
	m.v.UpdateFind("old 7", true, m.now)
	m.frame()
	if len(m.v.Matches) != 1 || !strings.Contains(m.row(0)+m.row(1)+m.row(2)+m.row(3)+m.row(4), "old 7") {
		t.Errorf("%d matches, shows %q", len(m.v.Matches), m.row(0))
	}
	m.v.UpdateFind("", false, m.now)
	m.v.Offset = 0
	m.frame()
	if m.v.showing() {
		t.Error("the text stays after the search")
	}
}
