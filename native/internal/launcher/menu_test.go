//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMenuStaggersAndReversesWithoutReplayingOnUpdates(t *testing.T) {
	var page *core.Signal[string]
	var tick *core.Signal[int]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page = core.NewSignal(cx, "compact")
		tick = core.NewSignal(cx, 0)
		return View{
			State: func() State { return State{Page: page.Get(), Selected: tick.Get(), Skin: SkinRing} },
			Drag:  DragHandle, Act: func(cmd, root string) { page.Set(cmd) },
		}.Content(cx)
	}, nsgotest.Size(Size("list")))
	alpha := func(id string) float32 {
		return app.Find("id:launcher-motion-" + id).Style.Opacity
	}
	tap := func() { app.Press("id:launcher-toggle") }
	tap()
	app.Advance(70 * time.Millisecond)
	if a, b := alpha("orb-0"), alpha("orb-5"); a <= 0 || a >= 1 || b != 0 {
		t.Fatalf("expected staggered arrival, first %v last %v", a, b)
	}
	before := alpha("panel")
	tick.Set(1)
	page.Set("graph")
	app.Settle()
	if got := alpha("panel"); got != before {
		t.Fatalf("project or tab change reset phase: %v -> %v", before, got)
	}
	app.Advance(menuOpen)
	if alpha("orb-5") != 1 || alpha("panel") != 1 {
		t.Fatal("menu did not fully open")
	}
	tap()
	app.Advance(65 * time.Millisecond)
	fold := alpha("orb-5")
	if fold <= 0 || fold >= 1 || alpha("orb-0") <= fold {
		t.Fatalf("unexpected exit order: %v %v", alpha("orb-0"), fold)
	}
	tap()
	if page.GetUntracked() != "graph" || alpha("orb-5") != fold {
		t.Fatal("reverse dropped the page or reset its opacity")
	}
	app.Advance(menuOpen + menuClose)
	if alpha("orb-5") != 1 {
		t.Fatal("interrupted close hid the menu")
	}
	tap()
	app.Advance(menuClose + time.Millisecond)
	if app.Exists("id:launcher-motion-panel") {
		t.Fatal("closed view still mounted")
	}
}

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
