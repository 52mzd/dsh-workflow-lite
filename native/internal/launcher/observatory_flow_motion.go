//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// The diagram owns the entrance clock. A second clock is restarted only when
// the actual incoming visit changes, never by hover or a transcript refresh.
const (
	flowStagger     = 107
	flowWireDelay   = 95
	flowTrace       = 460
	flowFade        = 180
	flowArrival     = flowTrace + flowFade
	flowStreakIntro = 8*flowStagger + 430
	flowStreakFade  = 260
)

type flowMotion struct {
	cx             *core.Scope
	all, arrival   *core.AnimatedValue
	duration       int
	still, started bool
	last           flowSelection
}

func flowWireEnd(i int) int {
	return i*flowStagger + flowWireDelay + flowTrace
}

func flowDuration(cards, edges int) int {
	// The clock must cover the final fade, even with more links than cards.
	return max(flowStreakIntro, flowWireEnd(max(cards, edges)-1)) + flowStreakFade
}

func newFlowMotion(cx *core.Scope, cards, edges int, paused bool) *flowMotion {
	ms := flowDuration(cards, edges)
	m := &flowMotion{cx: cx, duration: ms, still: paused || cx.Env().ReduceMotion(),
		all: core.NewAnimatedValue(cx, float64(ms)), arrival: core.NewAnimatedValue(cx, flowArrival)}
	m.redraw()
	return m
}

func (m *flowMotion) start(clock *core.AnimatedValue, ms int) {
	clock.Stop()
	clock.Set(0)
	// A redraw may originate from a transient button or selection scope.
	m.cx.Run(func() {
		m.cx.StartAnimation(core.Timing(clock, float64(ms), core.TimingConfig{
			Duration: time.Duration(ms) * time.Millisecond, Easing: core.BezierEasing(core.Linear),
		}), nil)
	})
}

func (m *flowMotion) redraw() {
	if m.still {
		return
	}
	m.arrival.Stop()
	m.arrival.Set(flowArrival)
	m.start(m.all, m.duration)
}

func (m *flowMotion) selectVisit(s flowSelection, chart flowMap) bool {
	// Earlier records can enter or leave the trail while this visit stays put.
	changed := !m.started || m.last.flowCursor != s.flowCursor || m.last.at != s.at
	// SpecRune may append later phases to the same task. A clock capped at
	// the original length would permanently hide the last few connections.
	duration := flowDuration(len(chart.cards), len(chart.links))
	if !m.still && m.started && (changed || duration > m.duration) {
		m.duration = max(duration, m.duration)
		m.all.Stop()
		m.all.Set(float64(m.duration))
		if changed {
			m.start(m.arrival, flowArrival)
		}
	}
	m.started, m.last = true, s
	return changed
}

func flowTween(clock core.AnimatedNode, start, length, a, b float64, curve core.Curve) core.AnimatedNode {
	return core.Interpolate(clock, core.Interpolation{
		Input: []float64{start, start + length}, Output: []float64{a, b}, Easing: core.BezierEasing(curve),
	})
}

func (m *flowMotion) card(i int) *core.AnimatedStyle {
	if m.still {
		return nil
	}
	start := float64(i * flowStagger)
	ease := core.Curve{X1: .22, Y1: 1, X2: .32, Y2: 1}
	return &core.AnimatedStyle{
		Opacity:    flowTween(m.all, start, 240, .12, 1, ease),
		TranslateY: flowTween(m.all, start, 240, 3, 0, ease),
	}
}

type wireMotion struct{ dash, tip core.AnimatedNode }

func (m *flowMotion) wire(i int, length float64, current bool) wireMotion {
	if m.still {
		return wireMotion{}
	}
	start := float64(i * flowStagger)
	draw := core.Curve{X1: .2, Y1: .06, X2: .26, Y2: 1}
	w := wireMotion{
		dash: flowTween(m.all, start+flowWireDelay, flowTrace, length, 0, draw),
		tip:  flowTween(m.all, start+405, flowFade, 0, 1, core.EaseInOut),
	}
	if current {
		w.dash = core.Add(w.dash, flowTween(m.arrival, 0, flowTrace, length, 0, draw))
		w.tip = core.Mul(w.tip, flowTween(m.arrival, 320, flowFade, 0, 1, core.EaseInOut))
	}
	return w
}

func (m *flowMotion) streak(i int, current bool) (halo, reveal core.AnimatedNode) {
	// The prototype's layer delay is a minimum. A late wire must finish
	// tracing before the moving highlight can travel anywhere on its path.
	end := flowWireEnd(i)
	halo = flowTween(m.all, float64(end), flowStreakFade, 0, 1, core.EaseInOut)
	reveal = flowTween(m.all, float64(max(end, flowStreakIntro)), flowStreakFade, 0, 1, core.EaseInOut)
	if current {
		arrived := flowTween(m.arrival, flowTrace, flowFade, 0, 1, core.EaseInOut)
		halo, reveal = core.Mul(halo, arrived), core.Mul(reveal, arrived)
	}
	return halo, reveal
}
