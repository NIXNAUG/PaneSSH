package kit

import (
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The light moves at random: every place it is in comes from numbers drawn
// as it first shows, and each control has its own.

// roaming is a source of numbers that wander.
type roaming uint64

// roamShared is the light of a whole window.
var roamShared = roaming(rand.Uint64())

// roamOf is el's own.
func roamOf(el ui.Element) roaming {
	return *ui.Local(el, "flow", func() roaming { return roaming(rand.Uint64()) })
}

// at is a random number from 0 to 1, the nth of channel ch.
func (r roaming) at(ch, n int64) float64 {
	return rand.New(rand.NewPCG(uint64(r)+uint64(ch)*0x9E3779B97F4A7C15, uint64(n))).Float64()
}

// wander moves smoothly from one random number to the next, one every step
// seconds, around 0: mostly within -0.5 and 0.5.
func (r roaming) wander(ch int64, t, step float64) float64 {
	t = t/step + r.at(ch, -1) // no two turn at once
	n := math.Floor(t)
	f, i := t-n, int64(n)
	a, b, c, d := r.at(ch, i), r.at(ch, i+1), r.at(ch, i+2), r.at(ch, i+3)
	// Catmull-Rom, for it not to stop at each.
	return b + 0.5*f*(c-a+f*(2*a-5*b+4*c-d+f*(3*(b-c)+d-a))) - 0.5
}

// lightUniforms are the variables of flow.kage.
type lightUniforms struct{ hues, currents, tides, gleams shader.Uniform }

func lightOf(s *shader.Shader) lightUniforms {
	return lightUniforms{s.Uniform("Hues"), s.Uniform("Currents"), s.Uniform("Tides"), s.Uniform("Gleams")}
}

type rgb [3]float64

func hexRGB(v uint32) rgb {
	return rgb{float64(v>>16) / 255, float64(v>>8&0xFF) / 255, float64(v&0xFF) / 255}
}

func (c rgb) to(d rgb, t float64) rgb {
	for i := range c {
		c[i] += (d[i] - c[i]) * t
	}
	return c
}

// hues are the colors of a light, as flow.kage lays them over each other.
type hues [6]rgb

func huesOf(v ...uint32) (h hues) {
	for i := range h {
		h[i] = hexRGB(v[i])
	}
	return h
}

func (h hues) to(d hues, t float64) hues {
	for i := range h {
		h[i] = h[i].to(d[i], t)
	}
	return h
}

// palette is two sets of colors: a light is somewhere between them, each of
// its colors for itself, and wanders there.
type palette struct{ from, to hues }

var (
	// lightUnder is for what is washed with the light.
	lightUnder = palette{
		huesOf(0x7B3FF0, 0xB93BE8, 0x2F7BFF, 0x18BDE6, 0xFF5FB0, 0xFF8A4A),
		huesOf(0x5A4BF5, 0xD63FD0, 0x2A9BFF, 0x20D0D0, 0xF9507F, 0xFFB03A),
	}
	// lightFill is deeper, for white text on it.
	lightFill = palette{
		huesOf(0x7638EA, 0xB035E0, 0x2B70F5, 0x0FA0DA, 0xF54FA2, 0xF97A3C),
		huesOf(0x5544EE, 0xCC38C6, 0x2488F0, 0x12AFD0, 0xF04474, 0xF58A28),
	}

	// Those of a gauge, by how full it is.
	gaugeLow  = huesOf(0x5B6CF5, 0x6F7BF7, 0x3F8CFF, 0x2CC5E0, 0x8F5CF6, 0xB46CF2)
	gaugeHalf = huesOf(0xA855F0, 0xC45BEA, 0x8B6CF8, 0xA070FF, 0xF062B8, 0xF77FA0)
	gaugeHigh = huesOf(0xF2405A, 0xF2508C, 0xE8364F, 0xFF5A4A, 0xFF7A45, 0xFF9A4D)
)

// lightGauge is for a gauge: blue and violet, over pink to red with heat,
// from 0 to 1.
func lightGauge(heat float64) palette {
	h := gaugeLow.to(gaugeHalf, min(heat*2, 1))
	if heat > 0.5 {
		h = gaugeHalf.to(gaugeHigh, min(heat*2-1, 1))
	}
	return palette{h, h}
}

// phase is how far current ch has come at t, at a pace of its own and never
// evenly.
func (r roaming) phase(ch int64, t, pace float64) float32 {
	return float32(math.Mod(2*math.Pi*r.at(100+ch, 0)+pace*t+3*r.wander(ch, t, 6), 2*math.Pi))
}

// set puts the light where r has it at t, in colors of from.
func (u lightUniforms) set(v *shader.Values, r roaming, from palette, t float64) *shader.Values {
	var colors [18]float32
	for i := range from.from {
		c := from.from[i].to(from.to[i], min(max(0.5+r.wander(int64(40+i), t, 9), 0), 1))
		for k := range c {
			colors[3*i+k] = float32(c[k])
		}
	}
	return v.Floats(u.hues, colors[:]...).
		Floats(u.currents, r.phase(0, t, 0.45), r.phase(1, t, -0.39), r.phase(2, t, 0.63), r.phase(3, t, -0.57)).
		Floats(u.tides, r.phase(10, t, 0.32), r.phase(11, t, -0.28), r.phase(12, t, 0.25), r.phase(13, t, 0.39), r.phase(14, t, -0.36)).
		Floats(u.gleams, r.phase(20, t, 0.36), r.phase(21, t, 0.45))
}

// flowClock counts the seconds the light has moved for: it stops with the
// light, which goes on from where it was.
var flowClock struct {
	sync.Mutex
	last time.Time
	at   float64
}

// flowTime is the time for a drawing of the light, and has p drawn again
// while it moves.
func flowTime(p *ui.Painter, moving bool) float64 {
	k := &flowClock
	k.Lock()
	defer k.Unlock()
	if moving {
		p.AnimationFrameRate(flowRate)
		now := p.Now()
		if d := now.Sub(k.last).Seconds(); d > 0 {
			k.at += min(d, 0.1)
			k.last = now
		}
	}
	return k.at
}
