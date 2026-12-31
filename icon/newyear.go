//go:build ignore

// newyear draws the New Year edition's logo: the mark of logo.jpg on
// flowing colored light, over "Happy New Year". Run it from the repository
// root, then gen.go and traygen.go:
//
//	go run icon/newyear.go
//	go run icon/gen.go -newyear
//	go run icon/traygen.go
//
// It writes icon/newyear.png, and icon/newyear-small.png without the words,
// for the sizes too small to read them. To go back to the usual icon, run
// gen.go without -newyear, then traygen.go.
package main

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"os"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const size = 1024

type rgb [3]float64

func hex(v uint32) rgb {
	return rgb{float64(v >> 16), float64(v >> 8 & 0xFF), float64(v & 0xFF)}
}

func mix(a, b rgb, t float64) rgb {
	for i := range a {
		a[i] += (b[i] - a[i]) * t
	}
	return a
}

func smooth(lo, hi, x float64) float64 {
	t := min(max((x-lo)/(hi-lo), 0), 1)
	return t * t * (3 - 2*t)
}

// light is the color at u, v, each from 0 to 1: the flowing light of
// internal/ui/kit/flow.kage with more colors, held still.
func light(u, v float64) rgb {
	x := u + 0.13*math.Sin(v*4.2+0.6) + 0.05*math.Sin(v*9+u*3)
	y := v + 0.15*math.Sin(u*3.8+1.1) + 0.04*math.Sin(u*8-v*4)
	near := func(cx, cy, r float64) float64 {
		dx, dy := x-cx, y-cy
		return math.Exp(-(dx*dx + dy*dy) / (r * r))
	}
	c := mix(hex(0x6A3DF0), hex(0x8E3BEA), smooth(0, 1, y))
	c = mix(c, hex(0x2F7BFF), 0.95*near(0.02, 0.10, 0.42))
	c = mix(c, hex(0x18C5E8), 0.80*near(-0.05, 0.62, 0.30))
	c = mix(c, hex(0xFF5FB0), 0.95*near(0.98, 0.42, 0.40))
	c = mix(c, hex(0xFF9A4D), 0.95*near(1.05, 0.00, 0.36))
	c = mix(c, hex(0xF23F8E), 0.80*near(0.55, 1.15, 0.36))
	// Streaks of light across it.
	d := x*0.75 + y*0.65
	c = mix(c, hex(0xFFD9F2), 0.42*math.Exp(-math.Pow((d-0.44)/0.045, 2)))
	c = mix(c, hex(0xD8D2FF), 0.30*math.Exp(-math.Pow((d-1.02)/0.07, 2)))
	return c
}

func main() {
	f, err := os.Open("icon/logo.jpg")
	check(err)
	logo, err := jpeg.Decode(f)
	f.Close()
	check(err)
	check(save("icon/newyear.png", compose(mark(logo, -0.075), words("Happy New Year"))))
	check(save("icon/newyear-small.png", compose(mark(logo, 0), image.NewAlpha(image.Rect(0, 0, size, size)))))
}

// mark is how much of each pixel is logo's white mark, moved down by dy of
// the side.
func mark(logo image.Image, dy float64) *image.Alpha {
	art := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(art, art.Bounds(), logo, logo.Bounds(), draw.Src, nil)
	out := image.NewAlpha(art.Bounds())
	move := int(math.Round(dy * size))
	for y := range size {
		// The background only changes from top to bottom.
		b := float64(art.NRGBAAt(4, y).G)
		for x := range size {
			a := (float64(art.NRGBAAt(x, y).G) - b) / (255 - b)
			if a >= 0.06 { // less is the picture's noise
				out.SetAlpha(x, y+move, color.Alpha{A: uint8(math.Round(255 * min(a, 1)))})
			}
		}
	}
	return out
}

func words(s string) *image.Alpha {
	f, err := opentype.Parse(gobold.TTF)
	check(err)
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 102, DPI: 72})
	check(err)
	out := image.NewAlpha(image.Rect(0, 0, size, size))
	d := font.Drawer{Dst: out, Src: image.Opaque, Face: face}
	d.Dot = fixed.Point26_6{X: (fixed.I(size) - d.MeasureString(s)) / 2, Y: fixed.I(848)}
	d.DrawString(s)
	return out
}

// compose draws layers in white over the light, with a soft shadow.
func compose(layers ...*image.Alpha) *image.NRGBA {
	white := make([]float64, size*size)
	for _, l := range layers {
		for i, a := range l.Pix {
			white[i] = max(white[i], float64(a)/255)
		}
	}
	shade := append([]float64(nil), white...)
	for range 3 {
		blur(shade, 9)
	}
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			c := light(float64(x)/size, float64(y)/size)
			if y >= 6 {
				c = mix(c, hex(0x2A0A5E), 0.45*shade[(y-6)*size+x])
			}
			c = mix(c, hex(0xFFFFFF), white[y*size+x])
			out.SetNRGBA(x, y, color.NRGBA{uint8(math.Round(c[0])), uint8(math.Round(c[1])), uint8(math.Round(c[2])), 255})
		}
	}
	return out
}

// blur is one box blur of radius r over a, across and then down.
func blur(a []float64, r int) {
	line := make([]float64, size)
	for _, step := range [][2]int{{1, size}, {size, 1}} {
		for k := range size {
			sum := 0.0
			for i := range r {
				sum += a[k*step[1]+i*step[0]]
			}
			for i := range size {
				if j := i + r; j < size {
					sum += a[k*step[1]+j*step[0]]
				}
				if j := i - r - 1; j >= 0 {
					sum -= a[k*step[1]+j*step[0]]
				}
				line[i] = sum / float64(2*r+1)
			}
			for i := range size {
				a[k*step[1]+i*step[0]] = line[i]
			}
		}
	}
}

func save(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
