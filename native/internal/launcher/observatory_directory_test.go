//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func directoryApp(t *testing.T, size core.Size, initial State, options ...nsgotest.Option) (*nsgotest.App, *core.Signal[*State]) {
	t.Helper()
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &initial)
		return View{State: func() State { return *state.Get() },
			Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p>orbit</p>", "")} },
			Act: func(cmd, arg string) {
				next := *state.GetUntracked()
				switch cmd {
				case "select":
					for i, p := range next.Projects {
						if p.Root == arg {
							next.Selected = i
						}
					}
				case "visit":
					next.Page = "dialogue"
				default:
					next.Page = cmd
				}
				state.Set(&next)
			}}.Content(cx)
	}, append([]nsgotest.Option{nsgotest.Size(size.Width, size.Height), nsgotest.ManualFrames()}, options...)...)
	app.PostMessage(lunarSurface, `{"type":"ready"}`)
	app.Advance(time.Second)
	return app, state
}

func TestDirectoryProjectsAndTaskSubject(t *testing.T) {
	codex := Project{Root: "/private/code", Name: "dsh-workflow-lite", Host: "codex", Status: "chat"}
	dsh := Project{Root: "/private/temp", Name: "yy", Host: "dsh", Status: "chat", Temporary: true}
	for _, size := range []core.Size{{Width: 1120, Height: 640}, {Width: 3440, Height: 1304}} {
		t.Run(fmt.Sprint(size.Width), func(t *testing.T) {
			app, state := directoryApp(t, size, State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{codex, dsh}, Selected: 1})
			web := app.Find(lunarSurface)
			scene := func() orbitScene {
				t.Helper()
				commands := app.Find(lunarSurface).WebCommands
				for i := len(commands) - 1; i >= 0; i-- {
					var msg orbitScene
					if strings.Contains(commands[i].Value, "private") {
						t.Fatal("leaked a native project path")
					}
					if json.Unmarshal([]byte(commands[i].Value), &msg) == nil && msg.Type == "scene" {
						return msg
					}
				}
				t.Fatal("no scene sent")
				return orbitScene{}
			}
			current := scene()
			if current.Mode == replay || len(current.Rows) != 2 || current.Rows[1].Detail != "DSH · 对话中" || current.Rows[0].Title != codex.Name {
				t.Fatalf("active conversations projected as empty workflow: %+v", current)
			}
			app.Press("id:launcher-directory")
			app.Advance(time.Second)
			idx := app.Find("id:launcher-directory-index")
			box := idx.Bounds()
			now := app.Find("id:launcher-directory-now").Bounds()
			if box.Size.Width > 334 || box.Size.Height > 280 || box.Origin.X+box.Size.Width >= size.Width/2 || now.Origin.X <= size.Width/2 ||
				idx.Props.PointerEvents != core.PointerEventsBoxNone || app.Exists("id:launcher-arc-count") || app.Exists("id:launcher-open") ||
				app.Exists("id:launcher-directory-open") || app.Exists("id:launcher-directory") || !app.Exists("text:PROJECT INDEX") ||
				app.Find("id:launcher-index-name-1").Text != dsh.Name {
				t.Fatalf("directory not transparent, compact and separated: %v / %v", box, now)
			}
			// The projection can already be live when a chat opens its index.
			circle := func(n int, r float64) []orbitCoord {
				pts := make([]orbitCoord, n)
				for i := range pts {
					s, c := math.Sincos(2 * math.Pi * float64(i) / float64(n))
					pts[i] = orbitCoord{.5 + r*c, .5 + r*s}
				}
				return pts
			}
			coords := circle(48, .46)
			sendProjection := func(i int) {
				t.Helper()
				raw, _ := json.Marshal(orbitReply{Type: "projection", Rev: scene().Rev, Points: []orbitCoord{coords[6], coords[i]}, HitPoints: coords[:14], Outline: coords})
				app.PostMessage(lunarSurface, string(raw))
				wire := app.Find("id:launcher-projected-project")
				if len(wire.Ops) == 0 || wire.Props.PointerEvents != core.PointerEventsNone {
					t.Fatalf("missing or interactive refraction at slot %d", i)
				}
			}
			sendProjection(0)
			const name = "id:launcher-index-name-0"
			initial := app.Find(name).TextStyle.Color
			app.Hover("id:launcher-project-0")
			var highlight orbitHighlight
			commands := app.Find(lunarSurface).WebCommands
			if json.Unmarshal([]byte(commands[len(commands)-1].Value), &highlight) != nil || highlight.Type != "focus" || highlight.Index != 0 ||
				app.Find(name).TextStyle.Color == initial || state.Get().Selected != 1 || app.Find(lunarSurface).ID != web.ID {
				t.Fatalf("hover changed project or missed the ring: %+v", highlight)
			}
			app.HoverOut()
			if app.Find(name).TextStyle.Color != initial {
				t.Fatal("stuck highlight")
			}
			app.Press("id:launcher-project-0")
			if state.Get().Current().Root != codex.Root || app.Exists("id:launcher-directory-index") || scene().Mode == replay {
				t.Fatal("unbound selection lost the active projects")
			}
			p := reviewProject()
			p.Root, p.Host, p.Name, p.Generation = codex.Root, codex.Host, codex.Name, "g"
			next := *state.Get()
			next.Projects = []Project{p, dsh}
			state.Set(&next)
			app.Settle()
			if scene().Mode != replay || len(scene().Rows) != len(p.Steps) || !app.Exists("id:launcher-flow-step-2.2") {
				t.Fatal("binding did not bring up the task")
			}
			app.Press("id:launcher-directory")
			app.Advance(time.Second)
			if scene().Mode == replay || len(scene().Rows) != 2 || app.Exists("id:launcher-flow-step-2.2") || !app.Exists("id:launcher-directory-open") {
				t.Fatal("index retained task contents")
			}
			app.Press(orbitField)
			app.PostMessage(lunarSurface, fmt.Sprintf(`{"type":"pick","rev":%d,"index":1}`, scene().Rev))
			app.Advance(time.Second)
			if state.Get().Current().Root != dsh.Root || app.Exists("id:launcher-visit-1") || app.Exists("id:launcher-manage") || app.Find(lunarSurface).ID != web.ID {
				t.Fatal("engraving entered the wrong project or left task actions")
			}
		})
	}
}

func TestDirectoryOverflowAndModes(t *testing.T) {
	s := State{Page: "directory", Skin: SkinDesktop, CanDesktop: true}
	for i := 0; i < 20; i++ {
		s.Projects = append(s.Projects, Project{Root: fmt.Sprint("/", i), Name: fmt.Sprint("Project ", i), Status: "chat", Host: "codex"})
	}
	s.Selected = len(s.Projects) - 1
	app, state := directoryApp(t, core.Size{Width: 1120, Height: 640}, s)
	const id = "id:launcher-projects-scroll"
	scroll := app.Find(id)
	if scroll.Offset.Y <= 0 || scroll.Offset.Y+scroll.Frame.Size.Height < scroll.Content.Height-1 {
		t.Fatalf("last project not reachable: %v / %v", scroll.Offset, scroll.Content)
	}
	app.ScrollTo(id, core.Point{})
	s.Notice = "updated"
	state.Set(&s)
	app.Settle()
	if app.Find(id).Offset.Y != 0 {
		t.Fatal("live refresh scrolled away from first project")
	}
	app.Press("id:launcher-mode-ambient")
	app.Advance(time.Second)
	if state.Get().Page != "list" || !app.Exists("id:launcher-now") || app.Exists(id) {
		t.Fatal("index trapped the mode switch")
	}
	app.Press("id:launcher-directory")
	app.Press("id:launcher-list")
	app.Advance(time.Second)
	if !app.Exists("id:launcher-now") {
		t.Fatal("exiting index lost companion layout")
	}
}

func TestDirectorySelectionDoesNotSaveMode(t *testing.T) {
	flow := reviewProject()
	app, _ := directoryApp(t, core.Size{Width: 1280, Height: 800}, State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{flow}})
	app.Press("id:launcher-mode-ambient")
	app.Press("id:launcher-directory")
	app.Press("id:launcher-project-0")
	if mode, _ := app.Storage().GetItem(modeKey); mode != ambient || !app.Exists("id:launcher-flow-step-2.2") {
		t.Fatalf("navigation replaced preferred layout with %q", mode)
	}
}

func TestDirectoryNativeExpandPreview(t *testing.T) {
	for _, choice := range []string{"none", "project", "visit"} {
		t.Run(choice, func(t *testing.T) {
			a, b := reviewProject(), reviewProject()
			b.Root, b.Generation, b.Name = "/second", "g", "Second"
			b.RecentAt = []int64{1, 2, 3, 4}
			var target, page, visit string
			selected := 0
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return View{State: func() State {
					return State{Page: preview, CanDesktop: true, Skin: SkinDesktop, Projects: []Project{a, b}, Selected: selected}
				},
					Act: func(cmd, arg string) {
						switch cmd {
						case "select":
							target = arg
							if target == b.Root {
								selected = 1
							}
						case "visit":
							visit = arg
						default:
							page = cmd
						}
					}}.Content(cx)
			}, nsgotest.Size(1440, 900), nsgotest.ManualFrames())
			if choice != "none" {
				app.Hover("id:launcher-tag-1")
				app.Advance(150 * time.Millisecond)
			}
			if choice == "visit" {
				app.Hover("id:launcher-peek-visit-1")
				app.Advance(130 * time.Millisecond)
			}
			app.DoublePress(orbitField)
			if choice == "none" && (page != "directory" || target != "") || choice != "none" && (page != "list" || target != b.Root) || choice == "visit" && visit != "1" {
				t.Fatalf("expanded to page %q project %q visit %q", page, target, visit)
			}
		})
	}
}

func TestPreviewMenuReadability(t *testing.T) {
	p := reviewProject()
	p.Name, p.Generation, p.RecentAt = "Desktop", "g", []int64{1, 2, 3, 4}
	app, _ := directoryApp(t, core.Size{Width: 1440, Height: 900}, State{Page: preview, Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}},
		nsgotest.Storage(map[string]string{panelMaterialKey: "clear"}))
	app.Hover("id:launcher-tag-0")
	app.Advance(450 * time.Millisecond)
	for _, menu := range []struct{ id, label string }{
		{"projects", "id:launcher-tag-0 >> Desktop"},
		{"trail", "id:launcher-peek-visit-1 >> 2.2"},
	} {
		column := app.Find("id:launcher-peek-" + menu.id).Parent
		for _, view := range append([]*nsgotest.View{column}, column.Children...) {
			if view.Drawing != nil || view.Style.Background != 0 || view.Style.Effects != nil {
				t.Errorf("%s menu has a backdrop on %q", menu.id, view.Props.TestID)
			}
		}
		label := app.Find(menu.label)
		if label.Style.Background != 0 || label.TextShadow.Color != core.RGB(0) || label.TextShadow.Radius <= 0 {
			t.Errorf("%s should have a black text shadow on a transparent background", menu.label)
		}
	}
	app.Press("id:launcher-anchor")
	if app.Exists("id:launcher-peek-projects") || !app.Exists("id:launcher-directory-index") {
		t.Fatal("expanding the preview did not replace the menu with the project index")
	}
}

func TestPreviewMenuIconContrast(t *testing.T) {
	for _, contrast := range []bool{false, true} {
		s := State{Page: preview, Skin: SkinDesktop, CanDesktop: true, Projects: []Project{folioProject()}}
		app, state := directoryApp(t, core.Size{Width: 1440, Height: 900}, s, nsgotest.Storage(map[string]string{panelMaterialKey: "clear"}))
		app.SetEnvironment(core.Environment{IncreaseContrast: contrast})
		app.Advance(time.Second)
		checkIcon := func(id string) {
			t.Helper()
			button := app.Find("id:launcher-" + id)
			i := slices.IndexFunc(button.Children, func(v *nsgotest.View) bool { return v.Kind == nsgotest.KindCanvas })
			if i < 0 || button.Style.Effects != nil || button.Style.Background != 0 {
				t.Fatalf("%s lost its icon or gained a button backdrop", id)
			}
			effects := button.Children[i].Style.Effects
			if contrast {
				if effects != nil {
					t.Errorf("%s has icon effects in enhanced contrast", id)
				}
			} else if effects == nil || len(effects.Filters) == 0 || effects.Filters[0].Kind != core.FilterDropShadow || effects.Filters[0].Shadow.Color != core.RGB(0) {
				t.Errorf("%s needs a black shadow on the icon strokes", id)
			}
		}
		for _, id := range []string{"pin", "anchor", "settings", "compact", "tag-0"} {
			checkIcon(id)
		}
		s.Projects = nil
		state.Set(&s)
		app.Settle()
		checkIcon("standby")
	}
}
