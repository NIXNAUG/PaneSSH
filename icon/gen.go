//go:build ignore

// gen renders the app icon from icon/logo.jpg. Run it from the repository
// root after changing the logo:
//
//	go run icon/gen.go
//
// With -newyear it renders the New Year edition's, drawn by newyear.go.
//
// It writes resources/icon.png, a rounded square nearly edge to edge, which
// mygo build turns into the Windows and Linux icons; icon/mac.icns, the
// macOS icon on Apple's grid (an 824px rounded square in 1024px, with its
// shadow); resources/icon-dev.png, the same grid for mygo dev, which does
// not ship; and icon/logo-ui.png, the logo the interface draws, which would
// take long to decode from the full source at every launch. mobile/icon.png is
// the layer Android's launchers crop to their own shape, and
// packaging/store/Assets has the pictures of the Microsoft Store's package.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

const size = 1024

// uiSize is the side of icon/logo-ui.png, as uiSize in logo.go.
const uiSize = 256

func main() {
	newYear := flag.Bool("newyear", false, "render the New Year edition's icon")
	flag.Parse()
	logo := read("icon/logo.jpg", jpeg.Decode)
	plain := logo // what the smallest sizes show
	if *newYear {
		logo, plain = read("icon/newyear.png", png.Decode), read("icon/newyear-small.png", png.Decode)
	}

	if err := writePNG("resources/icon.png", rounded(logo, 40, false)); err != nil {
		log.Fatal(err)
	}
	mac := rounded(logo, 100, true)
	if err := writePNG("resources/icon-dev.png", mac); err != nil {
		log.Fatal(err)
	}
	// The phone app has no New Year edition, nor has the store's package.
	if !*newYear {
		if err := writePNG("mobile/icon.png", adaptive(logo)); err != nil {
			log.Fatal(err)
		}
		if err := storeAssets("packaging/store/Assets", rounded(logo, 40, false)); err != nil {
			log.Fatal(err)
		}
	}
	small := image.NewRGBA(image.Rect(0, 0, uiSize, uiSize))
	draw.CatmullRom.Scale(small, small.Bounds(), plain, plain.Bounds(), draw.Src, nil)
	if err := writePNG("icon/logo-ui.png", small); err != nil {
		log.Fatal(err)
	}
	if err := writeICNS("icon/mac.icns", mac, rounded(plain, 100, true)); err != nil {
		log.Fatal(err)
	}
}

func read(path string, decode func(io.Reader) (image.Image, error)) image.Image {
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	img, err := decode(f)
	if err != nil {
		log.Fatal(err)
	}
	return img
}

// storeAssets writes to dir the pictures AppxManifest.xml names, each in the
// sizes Windows picks from: icon alone where it lists apps, and in the middle
// of a tile.
func storeAssets(dir string, icon image.Image) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	put := func(name string, w, h int, share float64) error {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		side := int(math.Round(float64(min(w, h)) * share))
		at := image.Pt((w-side)/2, (h-side)/2)
		draw.CatmullRom.Scale(img, image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}, icon, icon.Bounds(), draw.Src, nil)
		return writePNG(filepath.Join(dir, name+".png"), img)
	}
	for _, scale := range []int{100, 125, 150, 200, 400} {
		for _, a := range []struct {
			name  string
			w, h  int
			share float64
		}{
			{"StoreLogo", 50, 50, 1},
			{"Square44x44Logo", 44, 44, 1},
			{"SmallTile", 71, 71, 0.66},
			{"Square150x150Logo", 150, 150, 0.5},
			{"Wide310x150Logo", 310, 150, 0.5},
			{"LargeTile", 310, 310, 0.4},
		} {
			px := func(n int) int { return int(math.Round(float64(n*scale) / 100)) }
			if err := put(fmt.Sprintf("%s.scale-%d", a.name, scale), px(a.w), px(a.h), a.share); err != nil {
				return err
			}
		}
	}
	for _, n := range []int{16, 20, 24, 30, 32, 36, 40, 48, 60, 64, 72, 80, 96, 256} {
		for _, form := range []string{"", "_altform-unplated", "_altform-lightunplated"} {
			if err := put(fmt.Sprintf("Square44x44Logo.targetsize-%d%s", n, form), n, n, 1); err != nil {
				return err
			}
		}
	}
	return nil
}

// adaptive draws logo for Android's launchers, which show the middle 72/108 of
// it in a shape of theirs: its mark smaller, to stay inside a circle, on its
// background to the edges.
func adaptive(logo image.Image) *image.NRGBA {
	const side, scale = 864, 0.74
	art := image.NewNRGBA(image.Rect(0, 0, side, side))
	draw.CatmullRom.Scale(art, art.Bounds(), logo, logo.Bounds(), draw.Src, nil)
	// The background only changes from top to bottom: the left column has it.
	back := func(y int) color.NRGBA { return art.NRGBAAt(4, min(max(y, 0), side-1)) }
	mark := image.NewAlpha(art.Bounds()) // how much of each pixel is the mark
	for y := range side {
		b := float64(back(y).G)
		for x := range side {
			a := (float64(art.NRGBAAt(x, y).G) - b) / (255 - b)
			if a < 0.06 {
				a = 0 // the picture's noise
			}
			mark.SetAlpha(x, y, color.Alpha{A: uint8(math.Round(255 * min(a, 1)))})
		}
	}
	small := image.NewAlpha(art.Bounds())
	at := int(math.Round(side * (1 - scale) / 2))
	draw.CatmullRom.Scale(small, image.Rect(at, at, side-at, side-at), mark, mark.Bounds(), draw.Src, nil)
	out := image.NewNRGBA(art.Bounds())
	for y := range side {
		b := back(y)
		for x := range side {
			a := float64(small.AlphaAt(x, y).A) / 255
			mix := func(v uint8) uint8 { return uint8(math.Round(float64(v)*(1-a) + 255*a)) }
			out.SetNRGBA(x, y, color.NRGBA{mix(b.R), mix(b.G), mix(b.B), 255})
		}
	}
	return out
}

// rounded draws logo into a superellipse (Apple's continuous corners) inset
// px from each edge of a size×size canvas, with the macOS drop shadow when
// shadow is set.
func rounded(logo image.Image, inset int, shadow bool) *image.RGBA {
	s := size - 2*inset
	art := image.NewNRGBA(image.Rect(0, 0, s, s))
	draw.CatmullRom.Scale(art, art.Bounds(), logo, logo.Bounds(), draw.Src, nil)

	// Coverage of the superellipse |x|^5 + |y|^5 <= 1, 4×4 samples a pixel.
	const n, ss = 5.0, 4
	pow := make([]float64, s*ss)
	for i := range pow {
		pow[i] = math.Pow(math.Abs((float64(i)+0.5)/float64(s*ss)*2-1), n)
	}
	mask := make([]float64, s*s)
	for y := 0; y < s; y++ {
		for x := 0; x < s; x++ {
			in := 0
			for j := 0; j < ss; j++ {
				for i := 0; i < ss; i++ {
					if pow[x*ss+i]+pow[y*ss+j] <= 1 {
						in++
					}
				}
			}
			mask[y*s+x] = float64(in) / ss / ss
			art.Pix[(y*s+x)*4+3] = uint8(math.Round(mask[y*s+x] * 255))
		}
	}

	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	if shadow {
		// Apple's template: black at 30%, 10px down, blurred 10px.
		a := make([]float64, size*size)
		for y := 0; y < s; y++ {
			copy(a[(y+inset+10)*size+inset:], mask[y*s:(y+1)*s])
		}
		for range 3 {
			blur(a, 5)
		}
		for i, v := range a {
			dst.Pix[i*4+3] = uint8(math.Round(v * 0.3 * 255))
		}
	}
	stddraw.Draw(dst, art.Bounds().Add(image.Pt(inset, inset)), art, image.Point{}, stddraw.Over)
	return dst
}

// blur is one box blur of radius r over the size×size plane a, across and
// then down.
func blur(a []float64, r int) {
	line := make([]float64, size)
	for pass := 0; pass < 2; pass++ {
		for k := 0; k < size; k++ {
			at := func(i int) *float64 {
				if pass == 0 {
					return &a[k*size+i]
				}
				return &a[i*size+k]
			}
			sum := 0.0
			for i := -r; i <= r; i++ {
				if i >= 0 && i < size {
					sum += *at(i)
				}
			}
			for i := 0; i < size; i++ {
				line[i] = sum / float64(2*r+1)
				if j := i - r; j >= 0 {
					sum -= *at(j)
				}
				if j := i + r + 1; j < size {
					sum += *at(j)
				}
			}
			for i := 0; i < size; i++ {
				*at(i) = line[i]
			}
		}
	}
}

func writePNG(path string, img image.Image) error {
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

// writeICNS writes img at every macOS icon size, as PNGs in an .icns, with
// plain in its place at the smallest.
func writeICNS(path string, img, plain *image.RGBA) error {
	var body bytes.Buffer
	for _, e := range []struct {
		kind string
		px   int
	}{{"ic11", 32}, {"ic12", 64}, {"ic07", 128}, {"ic13", 256}, {"ic08", 256}, {"ic14", 512}, {"ic09", 512}, {"ic10", 1024}} {
		small := image.NewRGBA(image.Rect(0, 0, e.px, e.px))
		from := img
		if e.px <= 64 {
			from = plain
		}
		draw.CatmullRom.Scale(small, small.Bounds(), from, from.Bounds(), draw.Src, nil)
		var b bytes.Buffer
		if err := png.Encode(&b, small); err != nil {
			return err
		}
		body.WriteString(e.kind)
		binary.Write(&body, binary.BigEndian, uint32(b.Len()+8))
		body.Write(b.Bytes())
	}
	out := append([]byte("icns"), binary.BigEndian.AppendUint32(nil, uint32(body.Len()+8))...)
	return os.WriteFile(path, append(out, body.Bytes()...), 0o644)
}
