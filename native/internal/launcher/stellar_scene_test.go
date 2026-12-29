//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestStellarSceneCameraPlayback(t *testing.T) {
	p := reviewProject()
	p.Generation = "g"
	snapshot := func() *State { return &State{Projects: []Project{p}} }
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, snapshot())
		h := hud{View: View{
			State: func() State { return *state.Get() },
			Act:   func(string, string) { t.Fatal("drag dispatched a conversation") },
		}}
		return h.observatorySky(760, false, false, nil, nil)
	}, nsgotest.Size(760, 760), nsgotest.ManualFrames())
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
	drift := func() float32 { return app.Find("id:launcher-stellar-stars").Style.Transform.Rotate }
	check := func(moving bool) {
		t.Helper()
		before := drift()
		app.Advance(190 * time.Millisecond)
		if (drift() != before) != moving {
			t.Fatalf("expected moving=%v, camera %v → %v", moving, before, drift())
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
	state.Set(snapshot())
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
	p.Generation = "g"
	for i := 3; i < previewLimit; i++ {
		p.Steps = append(p.Steps, Step{ID: strconv.Itoa(i)})
	}
	sky := newDesktopSky(p)
	if !sky.interactive || len(sky.targets) < len(p.Steps) {
		t.Fatal("missing projected step targets")
	}
	size := core.Size{Width: 760, Height: 760}
	for _, cam := range []stellarCamera{{}, {spin: 1.9, tilt: .93}, {spin: 3.1, tilt: -1.21}, {spin: -7.2, tilt: 1.22}} {
		sky.draw(&core.Drawing{}, size, cam)
		for i, q := range sky.targets {
			hit := sky.pick(core.Point{X: core.Points(q.x), Y: core.Points(q.y)})
			if want := sky.clusters[i].key; hit != want {
				t.Errorf("tilt %f hit %q, want %q", cam.tilt, hit, want)
			}
		}
	}
}
