package termview

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/term/highlight"
	"panessh/internal/term/vt"
	"panessh/internal/ui/theme"
)

// TestHighlightPaint: a frame colors the keywords of the output in the
// cells it draws, never the terminal's own, leaves the program's colors
// and, unless asked, full-screen programs as they are.
func TestHighlightPaint(t *testing.T) {
	term := vt.New(40, 4)
	term.WriteString("ERROR boom\r\n\x1b[32mERROR\x1b[0m green")
	v := New(paintTarget{term}, 13)
	v.Highlighter = highlight.New(nil, highlight.PresetIDs())
	tok := theme.DarkTokens()
	pal := &tok.Terminal
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c.Key("t")).Grow(1).FillWidth().Draw(func(p *ui.Painter, r ui.Rect) { v.Paint(p, r, pal, true) })
	}, 600, 200)
	tt.Frame()
	red := vt.Indexed(1)
	if c := v.Snap.Lines[0].Cells[0]; c.FG != red || c.Attr&vt.Bold == 0 {
		t.Errorf("ERROR drawn %+v", c)
	}
	if c := v.Snap.Lines[0].Cells[6]; !c.FG.IsDefault() {
		t.Errorf("boom drawn %+v", c)
	}
	if c := v.Snap.Lines[1].Cells[0]; c.FG != vt.Indexed(2) {
		t.Errorf("the program's green drawn %+v", c)
	}
	if c := term.Snapshot(0).Lines[0].Cells[0]; !c.FG.IsDefault() {
		t.Errorf("the terminal's own cell colored %+v", c)
	}
	v.HighlightOverride = true
	tt.Frame()
	if c := v.Snap.Lines[1].Cells[0]; c.FG != red {
		t.Errorf("override drawn %+v", c)
	}

	term.WriteString("\x1b[?1049h\x1b[HERROR full")
	tt.Frame()
	if c := v.Snap.Lines[0].Cells[0]; !c.FG.IsDefault() {
		t.Errorf("full-screen program colored %+v", c)
	}
	v.HighlightFullScreen = true
	tt.Frame()
	if c := v.Snap.Lines[0].Cells[0]; c.FG != red {
		t.Errorf("full screen asked for, drawn %+v", c)
	}
}
