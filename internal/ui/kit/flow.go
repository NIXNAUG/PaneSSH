package kit

import (
	_ "embed"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

//go:embed flow.kage
var flowSource string

type flowShader struct {
	*shader.Shader
	phase, edge, radius shader.Uniform
}

// flowing is compiled as the first of it shows.
var flowing = sync.OnceValue(func() flowShader {
	s := shader.MustCompile(flowSource)
	return flowShader{s, s.Uniform("Phase"), s.Uniform("Edge"), s.Uniform("Radius")}
})

// flowRate is how many frames a second the light moves at: it is slow, and
// more would only cost power.
const flowRate = 30

// flowStart is when the light starts from, for its phase to stay small.
var flowStart = time.Now()

// Flow fills el, its corners rounded by radius, with flowing light. It
// stands still unless moving is true, while the window is not the one in
// use, and where the system asks for less motion.
func Flow(c *ui.Context, el ui.Element, radius float32, moving bool) ui.Element {
	return flow(c, el, radius, 0, moving)
}

// FlowEdge is Flow along the outline of el alone, over what is in it.
func FlowEdge(c *ui.Context, el ui.Element, radius, width float32) ui.Element {
	return flow(c, el, radius, width, true)
}

func flow(c *ui.Context, el ui.Element, radius, edge float32, moving bool) ui.Element {
	moving = moving && c.WindowActive() && !c.Preferences().ReduceMotion
	draw := func(p *ui.Painter, r ui.Rect) {
		if !p.Accelerated() {
			// Drawn by the processor, it would cost too much.
			if edge == 0 {
				p.FillGradient(r, flowStill, radius)
			}
			return
		}
		s := flowing()
		// The light at rest is where its colors lie well.
		phase := 2.0
		if moving {
			phase = math.Mod(p.Now().Sub(flowStart).Seconds(), 3600)
			p.AnimationFrameRate(flowRate)
		}
		corner := min(radius, r.H/2, r.W/2)
		s.Draw(p, r, shader.Options{Radius: corner,
			Values: s.NewValues().Float(s.phase, float32(phase)).Float(s.edge, edge).Float(s.radius, corner)})
	}
	if edge > 0 {
		return el.DrawOver(draw)
	}
	return el.Draw(draw)
}

// flowStill is the light where no graphics processor draws it.
var flowStill = ui.LinearGradient{Angle: 100, Stops: []ui.GradientStop{
	{Color: ui.Hex("#6B47E6"), At: 0}, {Color: ui.Hex("#7450EA"), At: 0.55}, {Color: ui.Hex("#B5A3FA"), At: 0.8}, {Color: ui.Hex("#F2AEDE"), At: 1},
}}
