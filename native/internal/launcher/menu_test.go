//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMenuReducedMotionInterruptsAnActiveTransition(t *testing.T) {
	var target *core.Signal[string]
	var m menuMotion
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		target = core.NewSignal(cx, "compact")
		m = newMenuMotion(cx, target.Get, func() Skin { return SkinOriginal })
		return core.View{}
	}, nsgotest.Environment(env))
	target.Set("list")
	app.Settle()
	app.Advance(40 * time.Millisecond)
	if f := m.progress.GetUntracked(); f <= 0 || f >= 1 {
		t.Fatalf("no intermediate phase: %v", f)
	}
	env.ReduceMotion = true
	app.SetEnvironment(env)
	app.Settle()
	if m.progress.GetUntracked() != 1 {
		t.Fatal("did not finish on motion preference change")
	}
	target.Set("compact")
	app.Settle()
	if m.shown.GetUntracked() != "compact" || m.progress.GetUntracked() != 0 {
		t.Fatal("reduced motion waited before folding")
	}
	app.Advance(time.Second)
	if m.progress.GetUntracked() != 0 {
		t.Fatal("superseded animation resumed")
	}
}
