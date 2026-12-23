package termview

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/term/vt"
	"panessh/internal/ui/theme"
)

type cursorBlinkFixture struct {
	term   *vt.Terminal
	v      *View
	tt     *ui.Tester
	pal    theme.Terminal
	paints int
}

func newCursorBlinkFixture() *cursorBlinkFixture {
	f := &cursorBlinkFixture{term: vt.New(20, 4), pal: theme.For(theme.Auto, false).Terminal}
	f.v = New(paintTarget{f.term}, 13)
	f.tt = ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			f.paints++
			f.v.Paint(p, r, &f.pal, true)
		})
	}, 300, 120)
	return f
}

func TestTerminalCursorBlinkPreferenceDisabled(t *testing.T) {
	for _, seq := range []string{"\x1b[0 q", "\x1b[1 q", "\x1b[5 q", "\x1b[3 q"} {
		f := newCursorBlinkFixture()
		f.v.CursorBlink = false
		f.term.WriteString(seq)
		f.tt.Frame()
		f.tt.Advance(750 * time.Millisecond)
		paints := f.paints
		f.tt.Advance(750 * time.Millisecond)
		if f.paints != paints || !f.v.Blink.At.IsZero() {
			t.Fatalf("%q: disabled cursor blinking kept scheduling repaints", seq)
		}
		f.v.CursorBlink = true
		f.tt.Frame()
		if f.v.Blink.At.IsZero() {
			t.Fatalf("%q: enabled cursor blinking did not start", seq)
		}
	}
}

func TestTerminalCursorBlinkPreferenceProgramSteady(t *testing.T) {
	for _, seq := range []string{"\x1b[2 q", "\x1b[4 q", "\x1b[6 q"} {
		f := newCursorBlinkFixture()
		f.term.WriteString(seq)
		f.v.CursorBlink = true
		f.tt.Frame()
		f.tt.Advance(750 * time.Millisecond)
		if f.term.Snapshot(0).CursorBlink || !f.v.Blink.At.IsZero() {
			t.Fatal("enabling blinking overrode the program's steady cursor")
		}
	}
}
