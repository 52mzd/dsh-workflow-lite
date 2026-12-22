//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestStellarSceneOpensDistinctVisitsAndClearsExpiredData(t *testing.T) {
	p := reviewProject()
	p.Generation, p.Temporary = "g", true
	next := func() *State { return &State{Page: "orbit", Skin: SkinRing, Projects: []Project{p}} }
	var state *core.Signal[*State]
	var got [2]string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, next())
		return View{
			State: func() State { return *state.Get() },
			Act:   func(cmd, target string) { got = [2]string{cmd, target} },
		}.Content(cx)
	}, nsgotest.Size(Size("orbit")), nsgotest.ManualFrames())
	for _, i := range []string{"1", "3"} {
		app.Press("id:launcher-stellar-visit-" + i)
		if got != [2]string{"visit", i} {
			t.Fatalf("wrong review round %v", got)
		}
	}
	field := "id:launcher-stellar-field"
	b := app.Find(field).Bounds().Size
	if b.Height < 190 || b.Width < 310 {
		t.Fatalf("field clipped %+v", b)
	}
	app.PressAt(field, core.Point{X: b.Width / 2, Y: b.Height * .91})
	if got != [2]string{"step", "2.2"} {
		t.Fatalf("dial did not open the matching step %v", got)
	}
	p.Recent = nil
	state.Set(next())
	app.Settle()
	if app.Exists("id:launcher-stellar-visit-1") || !app.Exists("等待会话执行步骤") {
		t.Fatalf("inferred executions %v", app.Texts())
	}
	p.Status = "offline"
	state.Set(next())
	app.Settle()
	if app.Exists(field) {
		t.Fatal("expired conversation still accessible")
	}
	state.Set(&State{Page: "orbit", Skin: SkinRing})
	app.Settle()
	if app.Exists(field) || !app.Exists("暂无活跃项目") {
		t.Fatalf("stale orbit %v", app.Texts())
	}
}

func TestStellarSceneCameraPlayback(t *testing.T) {
	p := reviewProject()
	p.Generation = "g"
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Skin: SkinRing, Page: "orbit", Projects: []Project{p}})
		return View{State: func() State { return *state.Get() }, Act: func(string, string) { t.Fatal("drag dispatched a conversation") }}.Content(cx)
	}, nsgotest.Size(Size("orbit")), nsgotest.ManualFrames())
	const pause = "id:launcher-stellar-pause"
	spin := func() float32 {
		for _, op := range app.Find("id:launcher-stellar-stars").Ops {
			if op.Kind == core.DrawRotate {
				return op.A
			}
		}
		t.Fatal("missing camera")
		return 0
	}
	check := func(moving bool) {
		t.Helper()
		before := spin()
		app.Advance(190 * time.Millisecond)
		if (spin() != before) != moving {
			t.Fatalf("expected moving=%v, camera %v → %v", moving, before, spin())
		}
	}
	check(true)
	app.Press(pause)
	check(false)
	pre := spin()
	app.Pan("id:launcher-stellar-field", core.Point{X: 10}, core.Point{X: 90, Y: 23})
	if spin() == pre {
		t.Fatal("drag did not rotate paused mesh")
	}
	post := spin()
	p.Current = "2.3"
	state.Set(&State{Skin: SkinRing, Page: "orbit", Projects: []Project{p}})
	app.Settle()
	if spin() != post {
		t.Fatal("live step reset the camera")
	}
	check(false)
	app.Press(pause)
	check(true)
	for _, env := range []core.Environment{{ReduceMotion: true}, {Minimized: true}, {Lifecycle: core.LifecycleBackground}} {
		app.SetEnvironment(env)
		check(false)
	}
}

func TestStellarProjectedHitTargets(t *testing.T) {
	p := reviewProject()
	for i := 3; i < previewLimit; i++ {
		p.Steps = append(p.Steps, Step{ID: strconv.Itoa(i)})
	}
	sky := newStellarSky(p)
	size := core.Size{Width: 358, Height: 238}
	for _, cam := range []stellarCamera{{}, {spin: 1.9, tilt: .93}, {spin: 3.1, tilt: -1.21}, {spin: -7.2, tilt: 1.22}} {
		sky.draw(&core.Drawing{}, size, cam, 0)
		for i, q := range sky.targets {
			hit := sky.pick(core.Point{X: core.Points(q.x), Y: core.Points(q.y)})
			if want := sky.clusters[i].step; hit != want {
				t.Errorf("tilt %f hit %q, want %q", cam.tilt, hit, want)
			}
		}
	}
}
