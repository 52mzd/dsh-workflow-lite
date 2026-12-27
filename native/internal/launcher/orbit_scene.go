//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// Project labels are content within replay, independent of window layout.
const projectScene = "projects"

// Keep the routing data native. Only the text engraved on the dial and its
// state are sent to the renderer. In particular keys may be absolute paths.
type orbitRow struct {
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Info     string `json:"info"`
	Status   string `json:"status"`
	Current  bool   `json:"current"`
	Live     bool   `json:"live"`
	Complete bool   `json:"complete"`
}

type orbitScene struct {
	Inks                  []string     `json:"inks,omitempty"`
	Trail                 []orbitStamp `json:"trail,omitempty"`
	Type                  string       `json:"type"`
	Mode                  string       `json:"mode"`
	Rev                   int          `json:"rev"`
	Paused                bool         `json:"paused"`
	Rows                  []orbitRow   `json:"rows"`
	Pulse                 []int        `json:"pulse,omitempty"`
	Visit                 int          `json:"visit"`
	lastAt                int64
	visits                int
	keys                  []string
	root, ref, generation string
}

func sceneFor(s State, mode string, paused bool) orbitScene {
	scene := orbitScene{Type: "scene", Mode: mode, Paused: paused}
	var sectors []stellarSector
	p := s.Current()
	scene.root, scene.ref, scene.generation = p.Root, p.Ref, p.Generation
	if mode != replay {
		sectors = projectSectors(s)
	} else if hasStepSectors(p) {
		sectors = stepSectors(p)
	}
	scene.Rows = make([]orbitRow, 0, len(sectors))
	for _, c := range sectors {
		scene.keys = append(scene.keys, c.key)
		scene.Rows = append(scene.Rows, orbitRow{c.title, c.detail, c.info, c.status, c.current, c.live, c.complete})
	}
	// A return to review is a second visit, not a new sector. Only observed
	// neighbors may produce an animated edge. Never infer one from row order.
	if n := len(p.Recent); mode == replay && n > 0 && len(scene.keys) > 0 {
		from, to := -1, slices.Index(scene.keys, p.Recent[n-1].ID)
		if n > 1 {
			from = slices.Index(scene.keys, p.Recent[n-2].ID)
		}
		if to >= 0 {
			scene.Pulse = []int{from, to}
			scene.visits = n
			if len(p.RecentAt) == n {
				scene.lastAt = p.RecentAt[n-1]
			}
		}
	}
	scene.Trail = scene.trailFor(s)
	return scene
}

func (s orbitScene) equal(next orbitScene) bool {
	return s.Mode == next.Mode && s.Paused == next.Paused && s.root == next.root && s.ref == next.ref &&
		s.generation == next.generation && s.lastAt == next.lastAt && s.visits == next.visits &&
		slices.Equal(s.Trail, next.Trail) && slices.Equal(s.Pulse, next.Pulse) && slices.Equal(s.keys, next.keys) && slices.Equal(s.Rows, next.Rows)
}

// The page can only answer a click by index in the displayed generation.
// Reread the binding in case the event arrived between an observation and paint.
func (s orbitScene) pick(o observatory, index int, rank *int, mode string) {
	current := o.State()
	if !s.equal(sceneFor(current, mode, s.Paused)) || index < -1 || index >= len(s.keys) {
		return
	}
	if rank != nil {
		source, ok := s.stamp(index, *rank)
		if !ok {
			return
		}
		for _, v := range activityVisits(current.Projects) {
			p := current.Projects[v.project]
			if sourceOf(p, v) != source {
				continue
			}
			switch mode {
			case preview:
				o.choosePeek(p.Root)
				o.peekVisit.Set(source)
			case replay:
				o.inspectVisit(p, v)
			default:
				o.openVisit(p, v)
			}
			return
		}
		return
	}
	if mode == preview {
		if index >= 0 && o.peekChoice != nil {
			o.choosePeek(s.keys[index])
		}
		return
	}
	if mode == replay {
		if index >= 0 && inspectable(current.Current(), s.keys[index]) {
			o.Act("step", s.keys[index])
		}
		return
	}
	if index >= 0 {
		o.enter(s.keys[index])
	} else if s.root != "" {
		o.enter(s.root)
	} else {
		o.Act("directory", "")
	}
}

type orbitReply struct {
	Type                       string
	Rev                        int
	Index, Rank                *int
	Points, HitPoints, Outline []orbitCoord
}

type orbitCoord [2]float64

type orbitProjection struct {
	keys                  []string
	points, outline, hits []orbitCoord
	bands                 orbitRegions
}

func (s orbitScene) projected(reply orbitReply) *orbitProjection {
	if reply.Rev != s.Rev || len(reply.Points) != len(s.keys) || len(reply.HitPoints) > previewLimit ||
		len(reply.Outline) < 16 || len(reply.Outline) > 128 {
		return nil
	}
	for _, pts := range [][]orbitCoord{reply.Points, reply.HitPoints, reply.Outline} {
		for _, p := range pts {
			if p[0] < -1 || p[0] > 2 || p[1] < -1 || p[1] > 2 {
				return nil
			}
		}
	}
	// Secondary sectors can show separate visits to a single project.
	// Their hit areas do not change the one-to-one leader anchors.
	hits := reply.HitPoints
	if len(hits) == 0 {
		hits = reply.Points
	}
	return &orbitProjection{keys: s.keys, points: reply.Points, outline: reply.Outline, hits: hits, bands: projectedRegions(reply.Outline, hits)}
}

func (o observatory) orbitPoint(key string, f orbitFrame, x, y core.Points) (core.Points, core.Points) {
	if o.projection != nil {
		if p := o.projection.Get(); p != nil {
			if i := slices.Index(p.keys, key); i >= 0 {
				pt := p.points[i]
				return f.x + core.Points(pt[0]-.5)*f.d, f.y + core.Points(pt[1]-.5)*f.d
			}
		}
	}
	return x, y
}

// Retain one WebView as the preview expands and the replay subject changes.
func (o observatory) orbitLayer(cx *core.Scope, mode func() string, now func() orbitFrame, size core.Size, failed *core.Signal[bool]) core.Node {
	var ref core.Ref
	var last orbitScene
	ready := core.NewSignal(cx, false)
	paused := core.NewSignal(cx, false)
	fail := func() {
		failed.Set(true)
		o.projection.Set(nil)
		o.menu.previewReady.Set(true)
	}
	send := func(payload any) {
		if !failed.GetUntracked() && ready.GetUntracked() {
			if raw, err := json.Marshal(payload); err == nil {
				ref.PostMessage(string(raw))
			}
		}
	}
	// WebView2 and WebKit may defer the first frame when hidden. Only
	// count visible startup time, and never turn OS hiding into a user pause.
	projected := core.NewSignal(cx, false)
	visible := true
	cx.Effect(func() {
		if failed.Get() {
			return
		}
		shown := sceneVisible(cx)
		if !projected.Get() {
			if shown {
				cx.AfterFunc(8*time.Second, fail)
			}
			return
		}
		if shown != visible {
			visible = shown
			send(map[string]any{"type": "visibility", "visible": shown})
		}
	})
	pending := 0
	receive := func(data string) {
		if len(data) > 12288 || failed.GetUntracked() {
			return
		}
		var msg orbitReply
		if json.Unmarshal([]byte(data), &msg) != nil {
			return
		}
		switch msg.Type {
		case "ready":
			if ready.GetUntracked() {
				send(last)
				if !visible {
					send(map[string]any{"type": "visibility", "visible": false})
				}
			} else {
				ready.Set(true)
			}
		case "error":
			fail()
		case "projection":
			if last.Rev > 0 {
				if p := last.projected(msg); p != nil {
					if !projected.GetUntracked() {
						projected.Set(true)
						// Projection is sent immediately before WebGL draws.
						// Hand off on the next native display frame.
						cx.RequestAnimationFrame(func(time.Time) { o.menu.previewReady.Set(true) })
					}
					o.projection.Set(p)
				}
			}
		case "hover":
			if msg.Rev == last.Rev && msg.Index != nil && *msg.Index >= -1 && *msg.Index < len(last.keys) {
				key := ""
				if *msg.Index >= 0 {
					key = last.keys[*msg.Index]
				}
				o.rimFocus.Set(key)
			}
		case "pick":
			if pending != 0 && pending == msg.Rev && msg.Rev == last.Rev && msg.Index != nil {
				pending = 0
				snapshot, chosen, id := last, *msg.Index, mode()
				o.deferOrbitPick(func() {
					if snapshot.Rev == last.Rev && mode() == id {
						snapshot.pick(o, chosen, msg.Rank, id)
					}
				})
			}
		}
	}
	cx.Effect(func() {
		if failed.Get() || !ready.Get() {
			return
		}
		scene := sceneFor(o.State(), mode(), paused.Get() || cx.Env().ReduceMotion())
		if !scene.equal(last) {
			scene.Inks = o.sceneInks(scene)
			if scene.Mode != last.Mode || scene.Mode == replay && (scene.root != last.root || scene.generation != last.generation) {
				o.menuFocus.Set(orbitTarget{})
				o.choosePeek("")
			}
			o.rimFocus.Set("")
			scene.Rev = last.Rev + 1
			scene.Visit = last.Visit
			if scene.root != last.root || scene.ref != last.ref || scene.visits != last.visits || scene.lastAt != last.lastAt {
				scene.Visit++
			}
			pending = 0
			last = scene
			send(scene)
			if target := o.menuFocus.GetUntracked(); target.key != "" {
				send(scene.highlight(target))
			}
		}
	})
	cx.Effect(func() {
		target := o.menuFocus.Get()
		if last.Rev > 0 {
			send(last.highlight(target))
		}
	})
	// The chrome and native hit chords are siblings of the non-interactive
	// web surface. A transparent WebView alone would still eat corner clicks.
	frame := orbitAt(replay, size, o.origin(size))
	page := core.Dynamic(func(scope *core.Scope) core.Node {
		v := o.Orbit(scope)
		v.Ref = &ref
		v.TestID = "launcher-orbit-surface"
		v.Class = "absolute inset-0"
		v.OnError = func(error) { fail() }
		v.OnMessage = receive
		return v
	})
	screen := core.View{Class: "absolute inset-0", PointerEvents: core.PointerEventsNone, Children: []core.Node{page}}
	post := func(input orbitInput) {
		input.Rev = last.Rev
		if input.Type == "click" {
			pending = last.Rev
		}
		if input.Type == "leave" {
			o.rimFocus.Set("")
		}
		send(input)
	}
	bounds := func() orbitRegions {
		if p := o.projection.Get(); p != nil {
			return p.bands
		}
		var regions orbitRegions
		bands := stellarBands(1)
		copy(regions[:], bands[:])
		return regions
	}
	controls := o.revealControls(o.orbitControls(cx, size, paused, post), nil)
	sky := core.Box("flex-1", screen, core.Dynamic(func(cx *core.Scope) core.Node {
		return o.orbitGestures(cx, frame.d, bounds, o.hover.target(cx), post)
	}))
	sky.PointerEvents = core.PointerEventsBoxNone
	return instrumentLayer(o.movingOrbit(sky, frame, now), controls)
}
