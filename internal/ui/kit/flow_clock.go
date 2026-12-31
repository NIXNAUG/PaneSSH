package kit

import (
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"
)

// flowRate is how many frames a second the light moves at: it is slow, and
// more would only cost power.
const flowRate = 20

// The seconds the light takes to come to rest, and to flow again.
const (
	flowStops  = 2.5
	flowStarts = 1.2
)

// flowClock counts the seconds a light has flowed for. It slows down to a
// stop and picks up again rather than jump.
type flowClock struct {
	mu     sync.Mutex
	last   time.Time
	at     float64
	pace   float64 // from 0, at rest, to 1
	moving bool    // where the pace is heading
}

// head has the light flow or come to rest, at once where nothing may move.
func (k *flowClock) head(moving, still bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.moving = moving && !still
	if still {
		k.pace = 0
	}
}

// step is the time of the light at now, and whether it changes after.
func (k *flowClock) step(now time.Time) (at float64, more bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.moving && k.pace == 0 {
		return k.at, false
	}
	if d := min(now.Sub(k.last).Seconds(), 0.1); d > 0 {
		k.last = now
		if k.moving {
			k.pace = min(k.pace+d/flowStarts, 1)
		} else {
			k.pace = max(k.pace-d/flowStops, 0)
		}
		k.at += d * k.pace * k.pace * (3 - 2*k.pace)
	}
	return k.at, k.moving || k.pace > 0
}

// time is the time for a drawing of the light, and has p drawn again while
// it moves. A nil clock stands still.
func (k *flowClock) time(p *ui.Painter) float64 {
	if k == nil {
		return 0
	}
	at, more := k.step(p.Now())
	if more {
		p.AnimationFrameRate(flowRate)
	}
	return at
}

// windowLight is the light of one window: what it flows in, and the outline
// of what the assistant works in, which moves while the rest is held.
type windowLight struct {
	all, work flowClock
	held      bool
}

var windowLights struct {
	sync.Mutex
	of map[weak.Pointer[ui.Context]]*windowLight
}

func lightIn(c *ui.Context) *windowLight {
	windowLights.Lock()
	defer windowLights.Unlock()
	k := weak.Make(c)
	l := windowLights.of[k]
	if l == nil {
		for old := range windowLights.of {
			if old.Value() == nil { // its window is gone
				delete(windowLights.of, old)
			}
		}
		if windowLights.of == nil {
			windowLights.of = map[weak.Pointer[ui.Context]]*windowLight{}
		}
		l = &windowLight{}
		windowLights.of[k] = l
	}
	return l
}

// HoldLight has the light in the window come to rest, or flow again. It is
// said before the window's elements are built.
func HoldLight(c *ui.Context, on bool) { lightIn(c).held = on }

// clockOf returns the clock of the window's light, which flows while the
// window is the one in use, unless the light is held or the system asks for
// less motion.
func clockOf(c *ui.Context) *flowClock {
	l := lightIn(c)
	l.all.head(windowInUse(c) && !l.held, c.Preferences().ReduceMotion)
	return &l.all
}

// workClockOf is clockOf for what tells of work going on, which HoldLight
// leaves moving.
func workClockOf(c *ui.Context) *flowClock {
	l := lightIn(c)
	l.work.head(windowInUse(c), c.Preferences().ReduceMotion)
	return &l.work
}

func windowInUse(c *ui.Context) bool { return c.WindowActive() }
