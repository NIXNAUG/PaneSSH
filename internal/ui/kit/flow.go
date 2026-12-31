package kit

import (
	_ "embed"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The light itself, and after it what it is drawn as: Kage has no imports.
//
//go:embed flow.kage
var flowLight string

//go:embed flow_fill.kage
var flowFill string

//go:embed flow_ink.kage
var flowInk string

//go:embed flow_gauge.kage
var flowGauge string

type flowShader struct {
	*shader.Shader
	light                                      lightUniforms
	edge, radius, strength, pale, origin, area shader.Uniform
}

// flowing is compiled as the first of it shows.
var flowing = sync.OnceValue(func() flowShader {
	s := shader.MustCompile(flowLight + flowFill)
	return flowShader{s, lightOf(s), s.Uniform("Edge"), s.Uniform("Radius"), s.Uniform("Strength"), s.Uniform("Pale"), s.Uniform("Origin"), s.Uniform("Area")}
})

type inkShader struct {
	*shader.Shader
	light lightUniforms
	tone  shader.Uniform
}

var flowingInk = sync.OnceValue(func() inkShader {
	s := shader.MustCompile(flowLight + flowInk)
	return inkShader{s, lightOf(s), s.Uniform("Tone")}
})

type gaugeShader struct {
	*shader.Shader
	light              lightUniforms
	share, width, pale shader.Uniform
}

var flowingGauge = sync.OnceValue(func() gaugeShader {
	s := shader.MustCompile(flowLight + flowGauge)
	return gaugeShader{s, lightOf(s), s.Uniform("Share"), s.Uniform("Width"), s.Uniform("Pale")}
})

// flowRate is how many frames a second the light moves at: it is slow, and
// more would only cost power.
const flowRate = 20

// flowAt is one drawing of the light.
type flowAt struct {
	radius, edge, strength, pale float32
	area                         ui.Rect // what it flows over, the rectangle drawn unless set
	roam                         roaming
	colors                       palette
	moving                       bool
}

// flowMoves reports whether light may move in the window: it stands still
// while the window is not the one in use, and where the system asks for less
// motion.
func flowMoves(c *ui.Context) bool { return c.WindowActive() && !c.Preferences().ReduceMotion }

// Flow fills el, its corners rounded by radius, with flowing light. It
// stands still unless moving is true and the window lets it (flowMoves).
func Flow(c *ui.Context, el ui.Element, radius float32, moving bool) ui.Element {
	at := flowAt{radius: radius, strength: 1, roam: roamOf(el), colors: lightFill, moving: moving && flowMoves(c)}
	return el.Draw(func(p *ui.Painter, r ui.Rect) { at.draw(p, r) })
}

// FlowEdge is Flow along the outline of el alone, over what is in it.
func FlowEdge(c *ui.Context, el ui.Element, radius, width float32) ui.Element {
	at := flowAt{radius: radius, edge: width, strength: 1, roam: roamOf(el), colors: lightFill, moving: flowMoves(c)}
	return el.DrawOver(func(p *ui.Painter, r ui.Rect) { at.draw(p, r) })
}

// FlowUnder washes el with the light, faintly, under what is in it: strength
// is how much of its background the light covers, and pale how much white is
// in it, or below 0 how much black. All the elements washed in a window
// share one light, which flows over the window as a whole. still keeps it
// where it is.
func FlowUnder(c *ui.Context, el ui.Element, strength, pale float32, still bool) ui.Element {
	w, h := c.Size()
	at := flowAt{strength: strength, pale: pale, area: ui.Rect{W: w, H: h}, roam: roamShared, colors: lightUnder, moving: !still && flowMoves(c)}
	return el.Draw(func(p *ui.Painter, r ui.Rect) { at.draw(p, r) })
}

// FlowFill is the light as Accents.Fill.
func FlowFill(c *ui.Context, el ui.Element) func(p *ui.Painter, r ui.Rect, radius, strength float32) {
	moving, roam := flowMoves(c), roamOf(el)
	return func(p *ui.Painter, r ui.Rect, radius, strength float32) {
		flowAt{radius: radius, strength: strength, roam: roam, colors: lightFill, moving: moving}.draw(p, r)
	}
}

// FlowMark is the light as what a Mark is painted with, moving as Flow.
func FlowMark(c *ui.Context, track ui.Element, moving bool) func(p *ui.Painter, r ui.Rect, radius float32) {
	roam, moves := roamOf(track), moving && flowMoves(c)
	return func(p *ui.Painter, r ui.Rect, radius float32) {
		flowAt{radius: radius, strength: 1, roam: roam, colors: lightFill, moving: moves}.draw(p, r)
	}
}

// FlowGauge is the light as Accents.Gauge: pale, and redder the fuller.
func FlowGauge(c *ui.Context, el ui.Element, g Gauge) {
	pale := float32(0.34)
	if c.Theme().Dark {
		pale = 0.12
	}
	soft := ui.Animation{Duration: 600 * time.Millisecond}
	share, heat := el.AnimateTo("share", float32(g.Share), soft), el.AnimateTo("heat", float32(g.Heat), soft)
	moving, roam := flowMoves(c), roamOf(el)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if !p.Accelerated() {
			g.draw(p, r)
			return
		}
		s := flowingGauge()
		s.Draw(p, r, shader.Options{Values: s.light.set(s.NewValues(), roam, lightGauge(float64(heat)), flowTime(p, moving)).
			Float(s.share, share).Float(s.width, g.Width).Float(s.pale, pale)})
	})
}

// FlowCurve is the light as Accents.Curve: hues on both sides of color's own
// run along the curve.
func FlowCurve(c *ui.Context, el ui.Element, color ui.Color) func(p *ui.Painter) ui.LinearGradient {
	moving, roam := flowMoves(c), roamOf(el)
	return func(p *ui.Painter) ui.LinearGradient {
		t := flowTime(p, moving)
		const steps = 8
		g := ui.LinearGradient{Angle: 90, Stops: make([]ui.GradientStop, steps+1)}
		for i := range g.Stops {
			at := float64(i) / steps
			wave := math.Sin(2*math.Pi*(at*0.9-t*0.16) + 3*roam.wander(30, t, 5))
			g.Stops[i] = ui.GradientStop{Color: turnHue(color, 34*wave, 0.05*wave), At: float32(at)}
		}
		return g
	}
}

// FlowInk is the light as Accents.Ink.
func FlowInk(c *ui.Context, el ui.Element) ui.Element {
	tone := float32(-0.20)
	if c.Theme().Dark {
		tone = 0.30
	}
	return el.Effect(flowingText{tone, roamOf(el), flowMoves(c)})
}

// flowingText draws an element in the light, whatever its colors.
type flowingText struct {
	tone   float32
	roam   roaming
	moving bool
}

func (flowingText) EffectMargin() ui.Point { return ui.Point{} }

func (e flowingText) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	s := flowingInk()
	v := s.light.set(s.NewValues(), e.roam, lightFill, flowTime(p, e.moving && p.Accelerated()))
	s.Effect(shader.Options{Values: v.Float(s.tone, e.tone)}).
		PaintEffect(p, box, content, inset)
}

func (at flowAt) draw(p *ui.Painter, r ui.Rect) {
	if at.strength <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	area := at.area
	if area.W <= 0 || area.H <= 0 {
		area = r
	}
	corner := min(at.radius, r.H/2, r.W/2)
	if !p.Accelerated() {
		// Drawn by the processor, it would cost too much.
		if at.edge == 0 && at.strength == 1 {
			p.FillGradient(r, flowStill, corner)
		}
		return
	}
	s := flowing()
	s.Draw(p, r, shader.Options{Radius: corner, Values: s.light.set(s.NewValues(), at.roam, at.colors, flowTime(p, at.moving)).
		Float(s.edge, at.edge).Float(s.radius, corner).Float(s.strength, at.strength).Float(s.pale, at.pale).
		Vec2(s.origin, r.X-area.X, r.Y-area.Y).Vec2(s.area, area.W, area.H)})
}

// flowStill is the light where no graphics processor draws it.
var flowStill = ui.LinearGradient{Angle: 100, Stops: []ui.GradientStop{
	{Color: ui.Hex("#5778F5"), At: 0}, {Color: ui.Hex("#8769F2"), At: 0.4}, {Color: ui.Hex("#BF66D1"), At: 0.75}, {Color: ui.Hex("#E36B9E"), At: 1},
}}
