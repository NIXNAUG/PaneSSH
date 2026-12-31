package kit

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The room between two cards shows no line while the pointer is on it or
// drags it, and dragging it still gives the cards their share.
func TestGutter(t *testing.T) {
	for name, stacked := range map[string]bool{"sides": false, "stacked": true} {
		share := float32(50)
		tt := ui.NewTester(func(c *ui.Context) {
			GutterSplit(c, stacked, &share, func() {}, func() {}).Fill()
		}, 200, 200)
		tt.Frame()
		tt.Move(20, 20)
		before := bytes.Clone(tt.Image().Pix)
		tt.Move(100, 100)
		if tt.Cursor() == ui.CursorDefault {
			t.Fatalf("%s: the pointer is not on the divider", name)
		}
		if !bytes.Equal(before, tt.Image().Pix) {
			t.Errorf("%s: a line shows under the pointer", name)
		}
		tt.Press(100, 100)
		tt.Move(140, 140)
		if share < 60 {
			t.Errorf("%s: dragging left the share at %v", name, share)
		}
		if !bytes.Equal(before, tt.Image().Pix) {
			t.Errorf("%s: a line shows while dragging", name)
		}
		tt.Release(140, 140)
	}
}
