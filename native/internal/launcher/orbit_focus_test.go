//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestProjectInkSurvivesPolling(t *testing.T) {
	a, b, c := Project{Root: "a"}, Project{Root: "b"}, Project{Root: "c"}
	first := assignInks(nil, []Project{a, b})
	second := assignInks(first, []Project{c, b, a})
	if second["a"] != first["a"] || second["b"] != first["b"] || second["a"] == second["b"] || second["c"] == second["a"] || second["c"] == second["b"] {
		t.Fatal("project colour changed on reorder", first, second)
	}
	last := assignInks(second, []Project{a})
	if len(last) != 1 || last["a"] != first["a"] {
		t.Fatal("inactive project retained", last)
	}
}

func TestPeekTransientFocusIsIndependentOfSelection(t *testing.T) {
	p := reviewProject()
	p.Generation = "hidden-generation"
	p.Name = "Desktop"
	p.RecentAt = []int64{1, 2, 3, 4}
	q := p
	q.Root, q.Name = "/private/second", "Second"
	var enabled *core.Signal[bool]
	var actions []string
	read := -1
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		enabled = core.NewSignal(cx, true)
		return View{State: func() State {
			return State{CanDesktop: true, Page: preview, Skin: SkinDesktop, LivePreview: enabled.Get(), Projects: []Project{p, q}}
		}, Act: func(key, target string) { actions = append(actions, key) },
			Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p>orbit</p>", "")} },
			PreviewVisit: func(_ *core.Scope, project Project, i int) func() Dialogue {
				if project.Root != q.Root {
					t.Fatal("wrong project")
				}
				read = i
				return func() Dialogue {
					return Dialogue{StepID: project.Recent[i].ID, At: project.RecentAt[i], Messages: []DialogueMessage{{Text: "private dialogue"}}}
				}
			}}.Content(cx)
	}, nsgotest.Size(1440, 900), nsgotest.ManualFrames())
	const surface = "id:launcher-orbit-surface"
	app.PostMessage(surface, `{"type":"ready"}`)
	frame := app.Find(surface)
	check := func(index, rank int) {
		t.Helper()
		commands := app.Find(surface).WebCommands
		var msg orbitHighlight
		if len(commands) == 0 || json.Unmarshal([]byte(commands[len(commands)-1].Value), &msg) != nil || msg.Type != "focus" || msg.Index != index || msg.Rank != rank || msg.Rev != 1 {
			t.Fatalf("wrong highlight: %+v", msg)
		}
	}
	app.Hover("id:launcher-tag-1")
	app.Advance(150 * time.Millisecond)
	check(1, -1)
	app.Hover("id:launcher-peek-visit-1")
	app.Advance(120 * time.Millisecond)
	check(1, 2)
	if read != 1 || !app.Exists("id:launcher-peek-open") || !app.Exists("text:private dialogue") {
		t.Fatalf("wrong visit %d", read)
	}
	app.HoverOut()
	app.Advance(50 * time.Millisecond)
	check(-1, -1)
	if len(actions) > 0 || !app.Exists("id:launcher-peek-open") || app.Find(surface).ID != frame.ID {
		t.Fatal("hover changed selection or remounted scene", actions)
	}
	app.Hover("id:launcher-peek-visit-3")
	app.Advance(120 * time.Millisecond)
	check(1, 0)
	if read != 3 {
		t.Fatalf("review round not updated: %d", read)
	}
	enabled.Set(false)
	app.Settle()
	if app.Find(surface).ID != frame.ID || app.Exists("id:launcher-peek-detail") || !app.Exists("id:launcher-peek-visit-3") {
		t.Fatal("disabling preview kept dialogue details or replaced the orbit")
	}
	for _, cmd := range app.Find(surface).WebCommands {
		if strings.Contains(cmd.Value, "private") || strings.Contains(cmd.Value, p.Generation) {
			t.Fatal("native identifiers or dialogue escaped to renderer")
		}
	}
}
