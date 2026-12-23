package termview

import (
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/term/vt"
)

// TestTerminalWheelFont: the wheel with FontMods held steps the font a
// point a notch (up larger), a touchpad by the distance it scrolls but
// not its glide, a pinch by how far it opens; without the modifiers the
// wheel scrolls and leaves the font alone, even for a program reading the
// mouse.
func TestTerminalWheelFont(t *testing.T) {
	term := vt.New(20, 4)
	v := New(paintTarget{term}, 13)
	v.CellH = 16
	var steps []int
	v.ZoomFont = func(n int) { steps = append(steps, n) }
	scroll := func(dy float32, mods ui.Modifiers, precise, momentum bool) {
		t.Helper()
		if !v.Input(ui.InputEvent{Kind: ui.InputScroll, DY: dy, Mods: mods, Precise: precise, Momentum: momentum}, nil) {
			t.Fatalf("scroll %v with %v not taken", dy, mods)
		}
	}

	scroll(-1, ui.Ctrl, false, false)
	scroll(-1, ui.Ctrl, false, false)
	scroll(3, ui.Ctrl, false, false)
	scroll(-1, LinkMods(), false, false)
	if want := []int{1, 1, -1, 1}; !slices.Equal(steps, want) {
		t.Fatalf("wheel notches stepped %v, want %v", steps, want)
	}

	steps = nil
	scroll(-FontScrollStep/2, ui.Ctrl, true, false)
	if len(steps) != 0 {
		t.Fatalf("half a step of a touchpad stepped %v", steps)
	}
	scroll(-FontScrollStep/2, ui.Ctrl, true, false)
	scroll(-5*FontScrollStep, ui.Ctrl, true, true)
	scroll(2*FontScrollStep, ui.Ctrl, true, false)
	if want := []int{1, -2}; !slices.Equal(steps, want) {
		t.Fatalf("touchpad stepped %v, want %v", steps, want)
	}

	steps = nil
	pinch := func(scale float32) {
		t.Helper()
		if !v.Input(ui.InputEvent{Kind: ui.InputZoom, Scale: scale}, nil) {
			t.Fatalf("pinch %v not taken", scale)
		}
	}
	pinch(float32(math.Exp(FontPinchStep / 2)))
	pinch(float32(math.Exp(FontPinchStep/2 + 0.001)))
	pinch(float32(math.Exp(-3 * FontPinchStep)))
	if want := []int{1, -2}; !slices.Equal(steps, want) {
		t.Fatalf("pinches stepped %v, want %v", steps, want)
	}

	// A program reading the mouse gets the plain wheel, the font stays.
	var out []byte
	v.target = recordTarget{term, &out}
	term.WriteString("\x1b[?1000h\x1b[?1006h")
	steps = nil
	scroll(-1, 0, false, false)
	if len(steps) != 0 || len(out) == 0 {
		t.Fatalf("plain wheel: stepped %v, reported %q", steps, out)
	}
	out = out[:0]
	scroll(-1, ui.Ctrl, false, false)
	if !slices.Equal(steps, []int{1}) || len(out) != 0 {
		t.Fatalf("Ctrl+wheel: stepped %v, reported %q", steps, out)
	}
}

type recordTarget struct {
	Term *vt.Terminal
	Out  *[]byte
}

func (r recordTarget) Terminal() *vt.Terminal { return r.Term }

func (r recordTarget) Resize(cols, rows int) { r.Term.Resize(cols, rows) }

func (r recordTarget) Write(b []byte) (int, error) {
	*r.Out = append(*r.Out, b...)
	return len(b), nil
}

type fakeClipboard struct{}

func (fakeClipboard) ReadClipboard() string { return "" }

func (fakeClipboard) WriteClipboard(string) {}
