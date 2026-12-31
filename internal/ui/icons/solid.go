package icons

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Solid is the icon as a solid shape and, to draw on it in another color,
// the details inside: nil where there are none.
func (ic *Icon) Solid() (shape, details *ui.SVG) {
	ic.solidOnce.Do(func() {
		data, err := files.ReadFile("svg/" + ic.Name + ".svg")
		if err != nil {
			return
		}
		if strings.HasSuffix(ic.Name, "-fill") || ic.Name == "planet-line" || ic.Name == "file-forbid-line" {
			ic.shape = ic.SVG // solid as it is, or nothing without its lines
			return
		}
		shape, details := "", ""
		for _, d := range pathData.FindAllStringSubmatch(string(data), -1) {
			s, in := solid(d[1], panes[ic.Name])
			shape, details = shape+s, details+in
		}
		ic.shape = pathSVG(shape)
		if details != "" {
			ic.details = pathSVG(details)
		}
	})
	return ic.shape, ic.details
}

// panes are the icons told by the lines between their parts: the parts are
// filled, and not what is around them all.
var panes = map[string]bool{
	"global-line": true, "server-line": true, "database-2-line": true, "heart-pulse-line": true,
	"layout-column-line": true, "layout-row-line": true, "layout-grid-line": true, "windows-line": true, "save-line": true,
}

func pathSVG(d string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="` + d + `"/></svg>`))
}

var (
	pathData = regexp.MustCompile(` d="([^"]*)"`)
	number   = regexp.MustCompile(`-?\d*\.?\d+`)
	command  = regexp.MustCompile(`([A-Z])([^A-Z]*)`)
)

// contour is a closed line of a path.
type contour struct {
	d      string
	at     [][2]float64 // places it goes through
	area   float64      // of the box around it
	depth  int          // how many others go around it
	parent int          // the nearest of them, or -1
	holds  bool         // others are in it
}

// steps is how many numbers a command takes, the last two of which are where
// it ends.
var steps = map[string]int{"M": 2, "L": 2, "T": 2, "Q": 4, "S": 4, "C": 6, "A": 7}

// contours are the lines of path data d. Remix Icon's paths are in absolute
// coordinates, a contour starting at each M.
func contours(d string) []contour {
	var all []contour
	for _, part := range strings.Split(d, "M")[1:] {
		k := contour{d: "M" + part, parent: -1}
		var x, y float64
		lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
		for _, cmd := range command.FindAllStringSubmatch(k.d, -1) {
			step := max(steps[cmd[1]], 1)
			ns := number.FindAllString(cmd[2], -1)
			for i := step - 1; i < len(ns); i += step {
				n := func(back int) float64 {
					v, _ := strconv.ParseFloat(ns[i-back], 64)
					return v
				}
				x0, y0 := x, y
				switch cmd[1] {
				case "H":
					x = n(0)
				case "V":
					y = n(0)
				default:
					x, y = n(1), n(0)
				}
				if cmd[1] == "C" {
					for _, t := range []float64{0.2, 0.4, 0.6, 0.8} {
						a, b, c, d := (1-t)*(1-t)*(1-t), 3*(1-t)*(1-t)*t, 3*(1-t)*t*t, t*t*t
						k.at = append(k.at, [2]float64{a*x0 + b*n(5) + c*n(3) + d*x, a*y0 + b*n(4) + c*n(2) + d*y})
					}
				}
				k.at = append(k.at, [2]float64{x, y})
			}
			for _, p := range k.at {
				lo, hi = [2]float64{min(lo[0], p[0]), min(lo[1], p[1])}, [2]float64{max(hi[0], p[0]), max(hi[1], p[1])}
			}
		}
		k.area = (hi[0] - lo[0]) * (hi[1] - lo[1])
		all = append(all, k)
	}
	for i := range all {
		k := &all[i]
		for j, o := range all {
			if i == j || o.area <= k.area || !o.around(k.at[0]) {
				continue
			}
			k.depth++
			if k.parent < 0 || o.area < all[k.parent].area {
				k.parent = j
			}
		}
	}
	for _, k := range all {
		if k.parent >= 0 {
			all[k.parent].holds = true
		}
	}
	return all
}

// around reports whether p is inside the contour, its curves taken for
// a few straight lines each.
func (k contour) around(p [2]float64) bool {
	in := false
	for i, a := range k.at {
		b := k.at[(i+1)%len(k.at)]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < a[0]+(b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1]) {
			in = !in
		}
	}
	return in
}

// solid fills the shape path data d outlines, and returns what is drawn
// inside it apart. A hole with nothing in it stays one beside a hole with
// something in it: the shackle of a lock.
func solid(d string, panes bool) (shape, details string) {
	all := contours(d)
	filled := false
	for _, k := range all {
		filled = filled || k.depth == 1 && k.holds
	}
	for _, k := range all {
		switch {
		case panes && k.depth == 0:
		case panes && k.depth == 1, k.depth == 0, k.depth == 1 && !k.holds && filled:
			shape += k.d
		case k.depth >= 2:
			details += k.d
		}
	}
	return shape, details
}
