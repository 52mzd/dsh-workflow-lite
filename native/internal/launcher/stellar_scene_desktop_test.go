//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"testing"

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
		return h.desktopSky(diameter)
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
	app.Pan("id:launcher-stellar-field", core.Point{X: 8}, core.Point{X: 184})
	pick("2.1")
	app.Press("id:launcher-stellar-reset")
	pick("2.2")
	app.SetEnvironment(core.Environment{ReduceMotion: true})
	if app.Exists("id:launcher-stellar-pause") {
		t.Fatal("rotation should stop when Reduce Motion is enabled")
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
		if len(sky.steps) != 0 || sky.interactive || len(sky.targets) != 0 || sky.pick(core.Point{X: 250, Y: 450}) != "" {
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
