package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ui/kit"
	"panessh/locales"
)

func TestRememberLayoutGeneralSwitch(t *testing.T) {
	a, _ := newTestApp(t)
	s, changed := a.Settings(), false
	m := locales.In("en")
	tt := ui.NewTester(func(c *ui.Context) {
		a.prefGeneral(c, m, kit.Tokens(c), &s, &changed)
	}, 900, 1400)
	tt.SetLocale("en")
	tt.Frame()
	if a.Settings().RememberLayout {
		t.Fatal("layout preference must default off")
	}
	label := mustFind(t, tt, m.RememberLayout())
	// The switch sits at the right edge of its row, level with the label.
	x, y := float32(900-14-18), label.Y+label.H/2
	tt.ClickAt(x, y)
	tt.Frame()
	if !s.RememberLayout || !changed {
		t.Fatal("layout switch did not turn on")
	}
	changed = false
	tt.ClickAt(x, y)
	tt.Frame()
	if s.RememberLayout || !changed {
		t.Fatal("layout switch did not turn back off")
	}
}
