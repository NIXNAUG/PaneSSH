package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// What scrolls fades at an edge only while there is more past it.
func TestFadeScroll(t *testing.T) {
	st := &ui.ScrollState{}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(0, 0, 0)).Children(func() {
			FadeScroll(c, ui.Scroll(c).Scrollbars(false).Fill(), st).Children(func() {
				ui.Box(c).FillWidth().Height(1000).Shrink(0).Background(ui.RGB(255, 255, 255))
			})
		})
	}, 100, 300)
	light := func(y int) uint8 { return tt.Image().RGBAAt(50, y).R }
	check := func(at string, top, bottom bool) {
		t.Helper()
		tt.Frame()
		tt.Frame()
		if faded := light(1) < 60; faded != top {
			t.Errorf("%s: the top shows %d", at, light(1))
		}
		if faded := light(298) < 60; faded != bottom {
			t.Errorf("%s: the bottom shows %d", at, light(298))
		}
		if light(150) != 255 {
			t.Errorf("%s: the middle shows %d", at, light(150))
		}
	}
	check("start", false, true)
	st.Y = 300
	check("middle", true, true)
	st.Y = 700
	check("end", true, false)
}

// A table's rows fade under its header, which does not.
func TestFadeList(t *testing.T) {
	st := &ui.ListState{}
	var head float32
	tt := ui.NewTester(func(c *ui.Context) {
		head = c.Theme().Space(8)
		white := ui.RGB(255, 255, 255)
		ui.Box(c).Fill().Background(ui.RGB(0, 0, 0)).Children(func() {
			tb := ui.Table(c, st, []ui.TableColumn{{Title: "", Width: 100}}, 100, func(row, col int) {
				ui.Box(c).Fill().Background(white)
			}).Fill().Background(white)
			FadeList(tb, st, head)
		})
	}, 100, 300)
	light := func(y int) uint8 { return tt.Image().RGBAAt(50, y).R }
	settle := func() {
		for range 12 {
			tt.Frame()
			tt.Advance(40e6)
		}
	}
	settle()
	if light(int(head)+6) < 200 || light(298) > 60 {
		t.Errorf("at the start: %d under the header, %d at the end", light(int(head)+6), light(298))
	}
	st.ScrollTo(50, ui.Start)
	settle()
	if light(int(head)/2) < 200 {
		t.Errorf("the header shows %d", light(int(head)/2))
	}
	if light(int(head)+2) > 60 || light(298) > 60 {
		t.Errorf("in the middle: %d under the header, %d at the end", light(int(head)+2), light(298))
	}
}
