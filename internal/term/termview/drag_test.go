package termview

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/term/vt"
	"panessh/internal/ui/theme"
)

// dragScrollFixture is a terminal view drawn in a window taller than its
// box, so that a drag can be taken past its bottom and its top.
type dragScrollFixture struct {
	v  *View
	tt *ui.Tester
}

func newDragScrollFixture(t *testing.T) *dragScrollFixture {
	t.Helper()
	term := vt.New(40, 6)
	var out strings.Builder
	for i := range 300 {
		fmt.Fprintf(&out, "line %d\r\n", i)
	}
	term.WriteString(out.String())
	f := &dragScrollFixture{v: New(paintTarget{term}, 13)}
	pal := theme.For(theme.Auto, false).Terminal
	f.tt = ui.NewTester(func(c *ui.Context) {
		ui.Box(c).FillWidth().Height(200).
			HandleInput(func(ev ui.InputEvent) bool { return f.v.Input(ev, fakeClipboard{}) }).
			Draw(func(p *ui.Painter, r ui.Rect) { f.v.Paint(p, r, &pal, true) })
	}, 300, 500)
	f.tt.Frame()
	return f
}

// TestTerminalDragScrollsSelection: a selection drag taken past the grid's
// bottom scrolls the view towards the live screen and its end covers the
// lines it goes by; past the top it scrolls back through the scrollback.
// Letting go stops it.
func TestTerminalDragScrollsSelection(t *testing.T) {
	f := newDragScrollFixture(t)
	v, tt := f.v, f.tt
	if v.Rows < 2 || v.CellH <= 0 || v.CellW <= 0 {
		t.Fatalf("no grid: %d rows, cells %vx%v", v.Rows, v.CellW, v.CellH)
	}
	v.Offset = 50
	tt.Frame()
	if v.Offset != 50 {
		t.Fatalf("the view starts scrolled to %d", v.Offset)
	}
	x := Pad + 5*v.CellW
	last := Pad + float32(v.Rows)*v.CellH

	// Past the bottom: the view follows the pointer down.
	tt.Press(x, Pad+v.CellH/2)
	before := v.Offset
	tt.Move(x, last+40)
	if v.dragScroll != 1 {
		t.Fatalf("a drag past the bottom scrolls the view %d", v.dragScroll)
	}
	tt.Frame()
	if v.Offset >= before {
		t.Fatalf("the drag did not scroll: offset %d, was %d", v.Offset, before)
	}
	scrolled, end := v.Offset, v.SelB.Line
	tt.Advance(300 * time.Millisecond)
	if v.Offset >= scrolled {
		t.Errorf("holding the drag did not scroll on: offset %d, was %d", v.Offset, scrolled)
	}
	if want := v.First + v.Rows - 1; v.SelB.Line != want || v.SelB.Line <= end {
		t.Errorf("the selection ends at line %d, want %d (%d before)", v.SelB.Line, want, end)
	}
	tt.Release(x, last+40)
	if v.Selecting || v.dragScroll != 0 {
		t.Fatalf("let go: selecting %v, scrolling %d", v.Selecting, v.dragScroll)
	}
	stopped := v.Offset
	tt.Advance(300 * time.Millisecond)
	if v.Offset != stopped {
		t.Errorf("the view scrolled to %d after the release, from %d", v.Offset, stopped)
	}

	// Past the top: back through the scrollback, the selection's end with it.
	tt.Press(x, Pad+float32(v.Rows-1)*v.CellH)
	before = v.Offset
	tt.Move(x, 0)
	if v.dragScroll != -1 {
		t.Fatalf("a drag past the top scrolls the view %d", v.dragScroll)
	}
	tt.Frame()
	if v.Offset <= before {
		t.Fatalf("the drag did not scroll back: offset %d, was %d", v.Offset, before)
	}
	tt.Advance(300 * time.Millisecond)
	if want := v.First; v.SelB.Line != want {
		t.Errorf("the selection ends at line %d, want the top row %d", v.SelB.Line, want)
	}
	tt.Release(x, 0)
	if v.Selecting || v.dragScroll != 0 {
		t.Fatalf("let go: selecting %v, scrolling %d", v.Selecting, v.dragScroll)
	}
}

// TestTerminalEdgeRowClickStaysClick: a click on the grid's first or last
// row that wobbles within its cell neither scrolls the view nor selects,
// so an Alt click there still moves the shell's cursor.
func TestTerminalEdgeRowClickStaysClick(t *testing.T) {
	f := newDragScrollFixture(t)
	v, tt := f.v, f.tt
	v.Offset = 50
	tt.Frame()
	x := Pad + 5*v.CellW + v.CellW/2
	for _, y := range []float32{
		Pad + v.CellH*0.1, // the first row's top
		Pad + float32(v.Rows)*v.CellH - v.CellH*0.1, // the last row's bottom
	} {
		tt.Press(x, y)
		tt.Move(x+1, y)
		tt.Frame()
		if v.dragScroll != 0 || v.Offset != 50 || v.Selected {
			t.Errorf("a click at y %v: scrolling %d, offset %d, selected %v", y, v.dragScroll, v.Offset, v.Selected)
		}
		tt.Release(x+1, y)
	}
}
