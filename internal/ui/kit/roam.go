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
type lightUniforms struct{ spots, bend shader.Uniform }

func lightOf(s *shader.Shader) lightUniforms {
	return lightUniforms{s.Uniform("Spots"), s.Uniform("Bend")}
}

// set puts the light where r has it at t.
func (u lightUniforms) set(v *shader.Values, r roaming, t float64) *shader.Values {
	var spots [12]float32
	for i := range spots {
		spots[i] = float32(0.5 + 1.6*r.wander(int64(i), t, 3.5))
	}
	// The currents never stop, each at a pace that changes as it goes.
	bend := func(ch int64, pace float64) float32 {
		return float32(math.Remainder(pace*t+4*r.wander(ch, t, 5), 2*math.Pi))
	}
	return v.Floats(u.spots, spots[:]...).Vec4(u.bend, bend(20, 0.55), bend(21, -0.47), bend(22, -0.8), bend(23, 0.7))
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
