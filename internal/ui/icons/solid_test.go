package icons

import (
	"image/color"
	"testing"
)

func TestSolid(t *testing.T) {
	const box, hole, mark = "M0 0H10V10H0V0Z", "M2 2V8H8V2H2Z", "M4 4H6V6H4V4Z"
	for _, c := range []struct {
		name, d        string
		panes          bool
		shape, details string
	}{
		{"a hole is filled", box + hole, false, box, ""},
		{"what is in it is a detail", box + hole + mark, false, box, mark},
		{"beside it, a hole with nothing in it stays", "M0 0H20V10H0V0Z" + hole + mark + "M12 2V8H18V2H12Z", false, "M0 0H20V10H0V0ZM12 2V8H18V2H12Z", mark},
		{"panes", box + hole + mark, true, hole, mark},
		{"in the room an open shape leaves", "M0 0H2V8H8V0H10V10H0V0Z" + "M4 2H6V4H4V2Z", false, "M0 0H2V8H8V0H10V10H0V0Z" + "M4 2H6V4H4V2Z", ""},
	} {
		if shape, details := solid(c.d, c.panes); shape != c.shape || details != c.details {
			t.Errorf("%s: %q and %q, want %q and %q", c.name, shape, details, c.shape, c.details)
		}
	}
}

// Every icon has a shape that shows, and panes names only icons there are.
func TestEveryIconSolid(t *testing.T) {
	for name, ic := range all {
		shape, _ := ic.Solid()
		if shape == nil {
			t.Fatal(name, "has no shape")
		}
		drawn := 0
		img := shape.Image(48, 48, color.White)
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 200 {
				drawn++
			}
		}
		if drawn < 20 {
			t.Errorf("%s shows %d pixels", name, drawn)
		}
	}
	for name := range panes {
		if all[name] == nil {
			t.Errorf("no icon %s", name)
		}
	}
}
