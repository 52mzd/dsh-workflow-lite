//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestOrbitSignalsReplayMatchingReview(t *testing.T) {
	a := reviewProject()
	a.Name, a.Host, a.Generation = "Arc", "codex", "v1"
	minute := time.Minute.Milliseconds()
	a.RecentAt = []int64{minute, minute * 2, minute * 3, minute * 4}
	b := a
	b.Name, b.Host, b.Root, b.Temporary = "Lite", "dsh", "/lite", true
	b.RecentAt = []int64{minute, minute*3 + 1, minute*4 + 1, minute*4 + 2}
	var state *core.Signal[*State]
	var opened []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Skin: SkinDesktop, Page: "list", CanDesktop: true, Projects: []Project{a, b}})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, value string) {
			s := *state.GetUntracked()
			switch cmd {
			case "select":
				s.Selected = slices.IndexFunc(s.Projects, func(p Project) bool { return p.Root == value })
			case "visit":
				opened = append(opened, s.Current().Name+"/"+value)
			}
			state.Set(&s)
		}}.Content(cx)
	}, nsgotest.Size(1120, 640), nsgotest.ManualFrames())
	for _, id := range []string{"signal-0", "activity-0-13", "activity-1-15"} {
		app.Press("id:launcher-mode-atlas")
		app.Advance(time.Second)
		if app.Find("id:launcher-projected-tags").Props.PointerEvents != core.PointerEventsNone {
			t.Fatal("decorative connector blocked the desktop")
		}
		app.Press("id:launcher-" + id)
	}
	if !slices.Equal(opened, []string{"Lite/3", "Arc/1", "Lite/3"}) {
		t.Fatalf("wrong project or review selected: %q", opened)
	}
}

func TestOrbitSignalsRejectUncertainObservation(t *testing.T) {
	p := reviewProject()
	p.Generation = "g"
	p.RecentAt = []int64{1, 2, 3, 4}
	v := activityVisits([]Project{p})[0]
	for _, reason := range []string{"replaced", "ambiguous", "untimed", "inactive", "unbound", "stale"} {
		t.Run(reason, func(t *testing.T) {
			q := p
			switch reason {
			case "replaced":
				q.Generation = "new"
			case "ambiguous":
				q.RecentAt = []int64{1, 4, 3, 4}
			case "untimed":
				q.RecentAt = nil
			case "inactive":
				q.Status = "offline"
			case "unbound":
				q.Generation = ""
			case "stale":
				q.RecentAt = []int64{1, 2, 3, 5}
			}
			o := observatory{switchTo: func(string) {}, hud: hud{View: View{
				State: func() State { return State{Projects: []Project{q}} },
				Act: func(command, value string) {
					if command == "visit" {
						t.Fatal("stale conversation opened")
					}
				},
			}}}
			o.openVisit(p, v)
			if reason == "untimed" || reason == "inactive" || reason == "unbound" {
				if len(activityVisits([]Project{q})) != 0 {
					t.Fatal("forged signal")
				}
			}
		})
	}
}

func TestOrbitLabelsStayInWorkArea(t *testing.T) {
	for _, size := range []core.Size{{Width: 1120, Height: 640}, {Width: 1440, Height: 900}, {Width: 3440, Height: 1440}} {
		for _, origin := range []orbitFrame{{32, 32, 60}, {size.Width - 32, 68, 60}, {32, size.Height - 74, 60}} {
			for _, native := range []bool{true, false} {
				for _, mode := range []string{preview, atlas} {
					f := orbitAt(mode, size, origin)
					count := 6
					if mode == preview {
						count = 4
					}
					for i := range count {
						_, b := tagPosition(size, f, origin, i, count, mode == preview, native)
						x, y := b.Origin.X, b.Origin.Y
						end, bottom := x+b.Size.Width, y+b.Size.Height
						if x < 0 || y < 0 || end > size.Width || bottom > size.Height {
							t.Fatalf("off-screen label %+v on %v", b, size)
						}
						if mode == preview && origin.x > x-22 && origin.x < end+22 && origin.y > y-22 && origin.y < bottom+22 {
							t.Fatalf("label %+v covers dial %+v", b, origin)
						}
					}
				}
			}
		}
	}
}
