//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDesktopSkyStepPickingAndRotation(t *testing.T) {
	const diameter = 760
	project := reviewProject()
	project.Generation = "g"
	var action [2]string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h := hud{View: View{
			State: func() State { return State{Projects: []Project{project}} },
			Act:   func(cmd, target string) { action = [2]string{cmd, target} },
		}}
		return h.observatorySky(diameter, false, false, nil, nil)
	}, nsgotest.Size(diameter, diameter), nsgotest.ManualFrames())
	const canvas = "id:launcher-stellar-stars"
	if app.Find(canvas).Props.PointerEvents != core.PointerEventsNone {
		t.Fatal("transparent corners of the mesh capture clicks")
	}
	app.Press("id:launcher-stellar-pause")
	pick := func(want string) {
		t.Helper()
		action = [2]string{}
		app.PressAt(canvas, core.Point{X: diameter / 2, Y: diameter * .89})
		if action != [2]string{"step", want} {
			t.Fatalf("picked %v, expected %s", action, want)
		}
	}
	pick("2.2")
	const field = "id:launcher-stellar-field"
	scale := func() float32 { return app.Find("id:launcher-sky-zoom").Style.Transform.Scale }
	app.Wheel(field, core.Point{Y: -160}, core.Modifiers{})
	if scale() >= 1 || scale() < .68 {
		t.Fatalf("wheel zoom %v", scale())
	}
	pick("2.2")
	app.Pinch(field, 1, 1.3, 1.8)
	if scale() < 1 || scale() > 1.06 {
		t.Fatalf("pinch zoom %v", scale())
	}
	pick("2.2")
	app.Pan("id:launcher-stellar-field", core.Point{X: 8}, core.Point{X: 184})
	pick("2.1")
	app.Press("id:launcher-stellar-reset")
	pick("2.2")
	app.SetEnvironment(core.Environment{ReduceMotion: true})
	if app.Exists("id:launcher-stellar-pause") {
		t.Fatal("rotation should stop when Reduce Motion is enabled")
	}
}

func TestNativeOrbitDelayedStepChecksBinding(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Project)
		want   string
	}{
		{"same task", func(p *Project) { p.Updated++ }, "step 2.2"},
		{"other project", func(p *Project) { p.Root = "/other" }, ""},
		{"other task", func(p *Project) { p.Ref = "other" }, ""},
		{"rebound", func(p *Project) { p.Generation = "new" }, ""},
		{"downgraded", func(p *Project) { p.Temporary = true }, ""},
		{"offline", func(p *Project) { p.Status = "offline" }, ""},
		{"step removed", func(p *Project) { p.Steps = p.Steps[:1] }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := reviewProject()
			p.Generation = "bound"
			var action string
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return View{
					State: func() State { return State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}} },
					Act:   func(cmd, id string) { action = cmd + " " + id },
				}.Content(cx)
			}, nsgotest.Size(1440, 900), nsgotest.ManualFrames())
			const halo = "id:launcher-stellar-halo"
			r := app.Find(halo).Bounds().Size.Width / 2
			frame := obliqueFrame()
			app.PressAt(halo, core.Point{X: r + r*.78*core.Points(frame.shear), Y: r + r*.78*core.Points(frame.height)})
			app.Advance(orbitDoubleDelay / 2)
			if action != "" {
				t.Fatal("navigated before the double-click interval ended")
			}
			// The host can change the selected binding before the next paint.
			tc.change(&p)
			app.Advance(orbitDoubleDelay)
			if action != tc.want {
				t.Fatalf("got %q, want %q", action, tc.want)
			}
		})
	}
}

func TestDesktopSkyIdleHasNoStepTargets(t *testing.T) {
	p := reviewProject()
	p.Generation = "g"
	for _, status := range []string{"chat", "uninitialized", "offline"} {
		p.Status = status
		sky := newDesktopSky(p)
		var d core.Drawing
		sky.draw(&d, core.Size{Width: 500, Height: 500}, stellarCamera{}, 0)
		if len(sky.sectors) != 0 || sky.interactive || len(sky.targets) != 0 || sky.pick(core.Point{X: 250, Y: 450}) != "" {
			t.Fatalf("leaked workflow in %q", status)
		}
		if len(d.Ops) == 0 {
			t.Fatal("missing standby mesh")
		}
	}
}

func TestDesktopSkyInputBands(t *testing.T) {
	for _, diameter := range []core.Points{350, 538, 1024} {
		r := float64(diameter) / 2
		bands := stellarBands(diameter)
		for _, b := range bands {
			x := float64(b.Origin.X) - r
			top, bottom := float64(b.Origin.Y)-r, float64(b.Origin.Y+b.Size.Height)-r
			if math.Hypot(x, max(math.Abs(top), math.Abs(bottom))) > r+.001 {
				t.Fatal("input extends beyond painted circle")
			}
		}
		for angle := range 360 {
			s, c := math.Sincos(float64(angle) * math.Pi / 180)
			x, y := core.Points(r*(1+.84*c)), core.Points(r*(1+.84*s))
			covered := false
			for _, b := range bands {
				if x >= b.Origin.X && x <= b.Origin.X+b.Size.Width && y >= b.Origin.Y && y <= b.Origin.Y+b.Size.Height {
					covered = true
					break
				}
			}
			if !covered {
				t.Fatalf("step band gap at %d°", angle)
			}
		}
	}
}

func TestObservatoryOverviewSelectsProjectAndRefreshes(t *testing.T) {
	const diameter = 330
	const canvas = "id:launcher-stellar-stars"
	project := reviewProject()
	project.Name, project.Host, project.Generation = "演示", "codex", "g"
	other := Project{Name: "演示", Root: "/private/other", Host: "dsh", Temporary: true, Status: "chat"}
	var state *core.Signal[*State]
	var selected string
	var inside bool
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Projects: []Project{project, other}})
		h := hud{View: View{State: func() State { return *state.Get() }, Act: func(cmd, target string) { t.Fatal("unexpected step action", cmd, target) }}}
		return h.observatorySky(diameter, false, true, func(root string) { selected = root }, func(in bool) { inside = in })
	}, nsgotest.Size(diameter, diameter), nsgotest.ManualFrames())
	for _, name := range []string{"field", "reset", "pause"} {
		app.Hover("id:launcher-stellar-" + name)
		if !inside {
			t.Fatal("missing hover", name)
		}
		app.HoverOut()
		if inside {
			t.Fatal("missing exit", name)
		}
	}
	app.HoverAt(canvas, core.Point{X: 3, Y: 3})
	if inside {
		t.Fatal("transparent corners must stay free")
	}
	app.Press("id:launcher-stellar-pause")
	for _, op := range app.Find(canvas).Ops {
		if op.Text == project.Root || op.Text == other.Root {
			t.Fatal("project identity was painted")
		}
	}
	click := func(x core.Points, want string) {
		t.Helper()
		selected = "not selected"
		app.PressAt(canvas, core.Point{X: diameter * x, Y: diameter / 2})
		if selected != want {
			t.Fatalf("selected %q instead of %q", selected, want)
		}
	}
	click(.905, project.Root)
	click(.095, other.Root)
	app.Pan("id:launcher-stellar-field", core.Point{X: 6}, core.Point{X: 120})
	if selected != other.Root {
		t.Fatal("pan selected a project")
	}
	state.Set(&State{Projects: []Project{project}})
	app.Settle()
	click(.095, project.Root)
	state.Set(&State{})
	app.Settle()
	click(.5, "")
}

func TestObservatoryObliqueProjection(t *testing.T) {
	frame := obliqueFrame()
	const diameter = 672
	const r = diameter / 2
	for _, b := range frame.bands(diameter) {
		for _, x := range []core.Points{b.Origin.X, b.Origin.X + b.Size.Width} {
			for _, y := range []core.Points{b.Origin.Y, b.Origin.Y + b.Size.Height} {
				u, v := frame.unproject(float32(x)-r, float32(y)-r)
				if math.Hypot(float64(u), float64(v)) > r+.001 {
					t.Fatal("hit band projects beyond the oblique dial")
				}
			}
		}
	}
	p := reviewProject()
	p.Generation = "g"
	var selected string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h := hud{View: View{State: func() State { return State{Projects: []Project{p}} }, Act: func(cmd, id string) { selected = cmd + " " + id }}}
		return h.observatorySky(diameter, true, false, func(string) { t.Error("step called project action") }, nil)
	}, nsgotest.Size(diameter, diameter), nsgotest.ManualFrames())
	spin := func() float64 {
		return float64(app.Find("id:launcher-stellar-stars").Style.Transform.Rotate) * math.Pi / 180
	}
	for range 48 {
		app.Advance(85 * time.Millisecond)
	}
	drift := spin()
	if drift < .1 {
		t.Fatalf("idle rotation did not advance, got %.3f", drift)
	}
	app.Press("id:launcher-stellar-pause")
	app.Advance(95 * time.Millisecond)
	if drift != spin() {
		t.Fatal("dial moved while paused")
	}
	// Pick just inside each sector's trailing edge. Failing to include
	// the compositor rotation would open the adjacent step instead.
	sin, cos := math.Sincos(drift)
	for i, step := range p.Steps {
		s, c := math.Sincos((float64(i) + .975) * 2 * math.Pi / float64(len(p.Steps)))
		x, y := s*r*.81, -c*math.Cos(.26)*r*.81
		u, v := float32(x*cos-y*sin), float32(y*cos+x*sin)
		at := core.Point{X: core.Points(r + frame.width*u + frame.shear*v), Y: core.Points(r + frame.height*v)}
		app.PressAt("id:launcher-stellar-halo", at)
		if selected != "step "+step.ID {
			t.Fatalf("clicked %s, got %q", step.ID, selected)
		}
	}
}
