//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestDirectoryOrbitReplaysMatchingReview(t *testing.T) {
	a := reviewProject()
	a.Name, a.Host, a.Generation = "Arc", "codex", "v1"
	minute := time.Minute.Milliseconds()
	a.RecentAt = []int64{minute, minute * 2, minute * 3, minute * 4}
	b := a
	b.Name, b.Host, b.Root, b.Temporary = "Lite", "dsh", "/lite", true
	b.RecentAt = []int64{minute, minute*3 + 1, minute*4 + 1, minute*4 + 2}
	state := State{Skin: SkinDesktop, Page: "directory", CanDesktop: true, Projects: []Project{a, b}}
	var opened []string
	o := observatory{hud: hud{View: View{State: func() State { return state }, Act: func(cmd, value string) {
		switch cmd {
		case "select":
			state.Selected = slices.IndexFunc(state.Projects, func(p Project) bool { return p.Root == value })
		case "visit":
			opened = append(opened, state.Current().Name+"/"+value)
		}
	}}}}
	for _, pick := range []struct{ index, rank int }{{1, 0}, {0, 2}, {1, 0}} {
		scene := sceneFor(state, projectScene, false)
		scene.pick(o, pick.index, &pick.rank, projectScene)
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
			o := observatory{hud: hud{View: View{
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
		for _, origin := range []orbitFrame{{32, 32, 60}, {size.Width - 32, 68, 60}, {32, size.Height - 74, 60}, {size.Width / 2, size.Height / 2, 60}} {
			peek := placePeek(size, previewFrame(size, origin), 6, 12, 11)
			boxes := []core.Bounds{peek.list, peek.trail, peek.detail}
			for _, b := range boxes {
				if b.Origin.X < 0 || b.Origin.Y < 0 || b.Origin.X+b.Size.Width > size.Width || b.Origin.Y+b.Size.Height > size.Height || b.Size.Width <= 0 || b.Size.Height <= 0 {
					t.Fatalf("off-screen label %+v on %v", b, size)
				}
			}
		}
	}
}
