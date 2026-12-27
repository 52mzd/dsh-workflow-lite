//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestOrbitProjectionHitRegions(t *testing.T) {
	for _, rx := range []float64{.18, .47, .7} {
		pts := make([]orbitCoord, 48)
		for i := range pts {
			s, c := math.Sincos(2 * math.Pi * float64(i) / float64(len(pts)))
			pts[i] = orbitCoord{.5 + rx*c + .14*s, .5 + .48*s}
		}
		bands := projectedBands(pts)
		for _, b := range bands {
			for _, x := range []core.Points{b.Origin.X, b.Origin.X + b.Size.Width} {
				for _, y := range []core.Points{b.Origin.Y, b.Origin.Y + b.Size.Height} {
					dy := (float64(y) - .5) / .48
					if x < 0 || y < 0 || x > 1.00001 || y > 1 || math.Hypot((float64(x)-.5-.14*dy)/rx, dy) > 1.00001 {
						t.Fatalf("band intercepts desktop on tilted rim: %+v", b)
					}
				}
			}
		}
		if b := bands[stellarBandCount/2]; b.Size.Width < core.Points(min(.90, 1.8*rx)) {
			t.Fatalf("missing central hit region: %+v", b)
		}
		scene := orbitScene{Rev: 9, keys: []string{"step"}}
		reply := orbitReply{Rev: 9, Points: []orbitCoord{{.25, .6}}, Outline: pts}
		if scene.projected(reply) == nil {
			t.Fatal("valid projection rejected")
		}
		reply.Rev--
		if scene.projected(reply) != nil {
			t.Fatal("stale projection accepted")
		}
		reply.Rev++
		reply.Points[0][0] = 999
		if scene.projected(reply) != nil {
			t.Fatal("invalid projection accepted")
		}
	}
}

func TestOrbitSceneRoutesOnlyRenderedVisits(t *testing.T) {
	p := reviewProject()
	p.Generation, p.Ref, p.Root, p.JobID = "private-session", "private-ref", "/private/root", "private-job"
	p.RecentAt = []int64{1, 2, 3, 4}
	s := State{Page: "list", CanDesktop: true, Skin: SkinDesktop, Projects: []Project{p}}
	for _, mode := range []string{preview, projectScene, replay} {
		scene := sceneFor(s, mode, false)
		encoded, _ := json.Marshal(scene)
		if strings.Contains(string(encoded), "private") {
			t.Fatalf("private identifiers sent to %s renderer", mode)
		}
		if mode == replay && !slices.Equal(scene.Pulse, []int{2, 1}) {
			t.Fatalf("review after repair should pulse 2.3 -> 2.2, got %v", scene.Pulse)
		}
	}
	var state *core.Signal[*State]
	var target string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &s)
		return View{State: func() State { return *state.Get() }, Act: func(cmd, arg string) { target = cmd + " " + arg },
			Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p>orbit</p>", "")} }}.Content(cx)
	}, nsgotest.Size(1440, 900), nsgotest.ManualFrames())
	const surface = "id:launcher-orbit-surface"
	app.PostMessage(surface, `{"type":"ready"}`)
	page := app.Find(surface)
	if len(page.WebCommands) != 1 || !strings.Contains(page.WebCommands[0].Value, `"pulse":[2,1]`) {
		t.Fatalf("missing pulse: %+v", page.WebCommands)
	}
	const reply = `{"type":"pick","rev":1,"index":1}`
	app.PostMessage(surface, reply)
	if target != "" {
		t.Fatal("unsolicited pick")
	}
	app.Press("id:launcher-stellar-field")
	app.PostMessage(surface, reply)
	app.Advance(430 * time.Millisecond)
	if target != "step 2.2" {
		t.Fatalf("pick: %q", target)
	}
	for _, tc := range []struct{ rank, want string }{
		{"1", "visit 1"}, {"0", "visit 3"}, {"2", ""}, {"-1", ""},
	} {
		target = ""
		app.Press("id:launcher-stellar-field")
		app.PostMessage(surface, `{"type":"pick","rev":1,"index":1,"rank":`+tc.rank+`}`)
		app.Advance(430 * time.Millisecond)
		if target != tc.want {
			t.Fatalf("picked rank %s: got %q, want %q", tc.rank, target, tc.want)
		}
	}
	target = ""
	app.Press("id:launcher-stellar-field")
	app.Post(func() {
		p.Generation = "another-session"
		next := s
		next.Projects = []Project{p}
		state.Set(&next)
	})
	app.Settle()
	app.PostMessage(surface, reply)
	if target != "" {
		t.Fatal("delayed pick opened another session")
	}
	for _, pageName := range []string{"directory", "list", preview, "directory", "list"} {
		next := *state.GetUntracked()
		next.Page = pageName
		state.Set(&next)
		app.Advance(time.Second / 2)
		if page.ID != app.Find(surface).ID {
			t.Fatal("navigation remounted orbit")
		}
		requireReplayOnly(t, app)
	}
	app.Press("id:launcher-stellar-camera")
	app.Press("id:launcher-stellar-reset")
	app.Press("id:launcher-stellar-pause")
	commands := app.Find(surface).WebCommands
	for i, v := range []string{`"camera"`, `"reset"`, `"paused":true`} {
		if !strings.Contains(commands[len(commands)-3+i].Value, v) {
			t.Errorf("missing %s", v)
		}
	}
	app.PostMessage(surface, `{"type":"error"}`)
	if app.Exists(surface) || !app.Exists("id:launcher-stellar-stars") {
		t.Fatal("broken renderer did not fall back")
	}
}

func TestOrbitSlantedLabelsRemainClickable(t *testing.T) {
	// A freely rotated rim is sheared in screen space. A horizontal strip
	// that fits at both ends can miss the centre of a visible label.
	for _, slope := range []float64{.3, -.3} {
		point := func(i, n int, r float64) orbitCoord {
			s, c := math.Sincos(2 * math.Pi * float64(i) / float64(n))
			return orbitCoord{.5 + r*(.2*c+slope*s), .5 + r*.4*s}
		}
		scene := orbitScene{Rev: 1, keys: make([]string, 13)}
		reply := orbitReply{Rev: 1, Outline: make([]orbitCoord, 48), Points: make([]orbitCoord, len(scene.keys))}
		for i := range reply.Outline {
			reply.Outline[i] = point(i, len(reply.Outline), 1)
		}
		for i := range reply.Points {
			reply.Points[i] = point(i, len(reply.Points), 2.52/2.81)
		}
		projected := scene.projected(reply)
		for i, p := range reply.Points {
			if !slices.ContainsFunc(projected.bands[:], func(b core.Bounds) bool {
				x, y := core.Points(p[0])-b.Origin.X, core.Points(p[1])-b.Origin.Y
				return x > 0 && x < b.Size.Width && y > 0 && y < b.Size.Height
			}) {
				t.Fatalf("slot %d at %v passes through the ring", i, p)
			}
		}
		for _, b := range projected.bands {
			if b.Size.Width == 0 {
				continue
			}
			for _, x := range []core.Points{b.Origin.X, b.Origin.X + b.Size.Width} {
				for _, y := range []core.Points{b.Origin.Y, b.Origin.Y + b.Size.Height} {
					dy := (float64(y) - .5) / .4
					if math.Hypot((float64(x)-.5-slope*dy)/.2, dy) > 1.00001 {
						t.Fatalf("hit region outside the rim: %+v", b)
					}
				}
			}
		}
	}
}

func TestOrbitDragHoldsPreviewUntilRelease(t *testing.T) {
	var inside bool
	var events []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return observatory{}.orbitGestures(cx, 600, func() orbitRegions {
			var areas orbitRegions
			areas[stellarBandCount/2] = core.Bounds{Size: core.Size{Width: 1, Height: 1}}
			return areas
		}, func(in bool) { inside = in }, func(event orbitInput) { events = append(events, event.Type) })
	}, nsgotest.Size(600, 600), nsgotest.ManualFrames())
	const center = "id:launcher-stellar-field"
	app.Hover(center)
	finger := app.Touch(center, core.Point{X: 300, Y: 300})
	finger.Move(core.Point{X: 345, Y: 330})
	app.HoverOut()
	finger.Move(core.Point{X: 640, Y: 330})
	if !inside || !slices.Contains(events, "down") {
		t.Fatalf("left before drag finished: %v", events)
	}
	finger.Lift()
	if inside || len(events) < 2 || !slices.Equal(events[len(events)-2:], []string{"up", "leave"}) {
		t.Fatalf("did not leave after drag: %v", events)
	}
}

func TestOrbitSecondaryLabelsHaveHitRegions(t *testing.T) {
	// A single project anchors one leader, but its visit labels occupy
	// several independent sectors on the same tilted rim.
	ring := func(n int, r float64) []orbitCoord {
		points := make([]orbitCoord, n)
		for i := range points {
			s, c := math.Sincos(2 * math.Pi * float64(i) / float64(n))
			points[i] = orbitCoord{.5 + r*(.2*c+.3*s), .5 + r*.4*s}
		}
		return points
	}
	sectors := ring(13, 2.52/2.81)
	primary := sectors[3:4]
	outline := ring(48, 1)
	scene := orbitScene{Rev: 2, keys: []string{"project"}}
	project := func(hits []orbitCoord) *orbitProjection {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"type": "projection", "rev": 2, "outline": outline, "points": primary, "hitPoints": hits})
		if err != nil {
			t.Fatal(err)
		}
		var reply orbitReply
		if err := json.Unmarshal(raw, &reply); err != nil {
			t.Fatal(err)
		}
		return scene.projected(reply)
	}
	p := project(sectors)
	if p == nil || !slices.Equal(p.points, primary) {
		t.Fatal("secondary labels displaced the project leader")
	}
	for i, pt := range sectors {
		if !slices.ContainsFunc(p.bands[:], func(b core.Bounds) bool {
			x, y := core.Points(pt[0])-b.Origin.X, core.Points(pt[1])-b.Origin.Y
			return x > 0 && x < b.Size.Width && y > 0 && y < b.Size.Height
		}) {
			t.Fatalf("secondary sector %d at %v passes through", i, pt)
		}
	}
	if project(ring(previewLimit+1, .8)) != nil || project([]orbitCoord{{99, 0}}) != nil {
		t.Fatal("invalid hit points accepted")
	}
}

func TestOrbitWindowVisibility(t *testing.T) {
	env := core.Environment{OS: core.OSWindows, OSVersion: core.OSVersion{Major: 10}}
	app, _ := directoryApp(t, core.Size{Width: 1280, Height: 672}, State{Page: "list", Skin: SkinDesktop, CanDesktop: true}, nsgotest.Environment(env))
	id := app.Find(lunarSurface).ID
	commands := func() []bool {
		var visible []bool
		for _, cmd := range app.Find(lunarSurface).WebCommands {
			var msg struct {
				Type    string
				Visible bool
			}
			if json.Unmarshal([]byte(cmd.Value), &msg) == nil && msg.Type == "visibility" {
				visible = append(visible, msg.Visible)
			}
		}
		return visible
	}
	// The WebView may defer its very first frame when the OS hides it.
	env.Minimized = true
	app.SetEnvironment(env)
	app.Advance(10 * time.Second)
	if !app.Exists(lunarSurface) || len(commands()) > 0 {
		t.Fatal("hidden startup must not time out or suppress first projection")
	}
	env.Minimized = false
	app.SetEnvironment(env)
	app.PostMessage(lunarSurface, firstProjection(1))
	app.Advance(time.Second)
	app.Press("id:launcher-stellar-pause")
	for _, lc := range []core.Lifecycle{core.LifecycleInactive, core.LifecycleBackground, core.LifecycleActive} {
		env.Lifecycle = lc
		app.SetEnvironment(env)
		app.Advance(time.Second)
	}
	if got := commands(); !slices.Equal(got, []bool{false, true}) {
		t.Fatalf("visibility changes %v", got)
	}
	if app.Find(lunarSurface).ID != id || app.Find("id:launcher-stellar-pause").Props.Label != "继续星环动画" {
		t.Fatal("visibility lost the renderer or the user's pause")
	}
}
