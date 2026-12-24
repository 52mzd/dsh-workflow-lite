//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestRingHoverPreviewAndPin(t *testing.T) {
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Skin: SkinRing, Page: "compact"})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, arg string) {
			next := *state.Get()
			next.Page = cmd
			state.Set(&next)
		}}.Content(cx)
	}, nsgotest.Size(Size("list")))
	const bar = "id:launcher-toggle"
	page := func(want string) {
		t.Helper()
		if got := state.Get().Page; got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
	// The transparent space between the top bar and the panel must not
	// receive hover, even if the window itself is still at expanded size.
	app.HoverAt("id:launcher", core.Point{X: 200, Y: 83})
	app.Advance(hoverOpen + menuOpen)
	page("compact")
	app.HoverOut()
	app.Hover(bar)
	app.Advance(hoverOpen / 2)
	app.HoverOut()
	app.Advance(hoverOpen)
	page("compact")
	app.Hover(bar)
	app.Advance(hoverOpen + menuOpen)
	page("list")
	app.HoverOut()
	app.Advance(hoverClose / 2)
	app.Hover("id:launcher-settings")
	app.Advance(hoverClose)
	page("list")
	app.HoverOut()
	app.Advance(hoverClose + menuClose)
	page("compact")
	app.Hover(bar)
	app.Advance(hoverOpen + menuOpen)
	app.Press(bar)
	app.HoverOut()
	app.Advance(hoverClose + menuClose)
	page("list")
	app.Press(bar)
	app.Advance(menuClose)
	page("compact")
	for _, s := range []State{{Page: "compact", Skin: SkinRing, ManualExpand: true}, {Page: "compact", Skin: SkinOriginal}} {
		app.HoverOut()
		state.Set(&s)
		app.Settle()
		app.Hover(bar)
		app.Advance(time.Second)
		page("compact")
	}
}

func TestRingGraphAndVisitButtons(t *testing.T) {
	p := reviewProject()
	p.Generation, p.Temporary, p.Name = "v1", true, "project"
	p.RecentAt = []int64{10, 20, 30, 40}
	p.Steps = append(p.Steps, Step{"3.4", "汇总", "pending"})
	var state *core.Signal[*State]
	var got [2]string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Skin: SkinRing, Page: "list", Projects: []Project{p}})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, arg string) {
			got = [2]string{cmd, arg}
		}}.Content(cx)
	}, nsgotest.Size(Size("list")))
	verify := func(id, cmd, arg string) {
		t.Helper()
		got = [2]string{}
		app.Press("id:launcher-" + id)
		if got != [2]string{cmd, arg} {
			t.Fatalf("%s dispatched %q, want %s %q", id, got, cmd, arg)
		}
	}
	set := func(page string, d Dialogue) {
		state.Set(&State{Page: page, Skin: SkinRing, Projects: []Project{p}, Dialogue: d})
		app.Settle()
	}
	verify("project-0", "orbit", "")
	verify("visit-1", "visit", "1")
	verify("visit-3", "visit", "3")
	verify("open", "graph", "")
	set("graph", Dialogue{})
	for _, step := range p.Steps {
		verify("step-"+step.ID, "step", step.ID)
	}
	d := Dialogue{StepID: "2.2", Host: "codex", Round: 2, Total: 2, At: 40, Messages: []DialogueMessage{{Role: "assistant", Text: "确认复审记录"}}}
	set("dialogue", d)
	if !app.Exists("确认复审记录") || !app.Find("id:launcher-round-2").Props.Selected {
		t.Fatalf("lost message or round %v", app.Texts())
	}
	verify("round-1", "round", "1")
	verify("adjacent--1", "visit", "2")
	verify("back", "back", "")
	d.At = 15
	set("dialogue", d)
	if app.Exists("id:launcher-adjacent--1") {
		t.Fatal("unrelated visit in truncated trail")
	}
	set("dialogue", Dialogue{StepID: "2.1", Issue: "暂无记录"})
	if app.Exists("确认复审记录") || !app.Exists("暂无记录") {
		t.Fatal("stale transcript")
	}
	set("settings", Dialogue{})
	verify("hover", "hover", "")
	p.Temporary = false
	set("graph", Dialogue{})
	verify("open", "open", p.Root)
	set("settings", Dialogue{})
	verify("skin-arc-ring", "skin", string(SkinRing))
}

func TestRingAdjacentVisitRechecksTrail(t *testing.T) {
	p := folioProject()
	current := p
	var action string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h := hud{View: View{
			State: func() State {
				return State{Projects: []Project{current}, Dialogue: Dialogue{StepID: "2.2", Round: 1, Total: 2, At: 2000}}
			},
			Act: func(cmd, target string) { action = cmd + " " + target },
		}}
		return h.dialoguePanel()
	}, nsgotest.Size(360, 320))
	// A recovered record shifts the target after render but before the click.
	current.Recent = append([]Step{p.Recent[0]}, p.Recent...)
	current.RecentAt = append([]int64{900}, p.RecentAt...)
	app.Press("id:launcher-adjacent-1")
	if action != "visit 3" {
		t.Errorf("after insertion got %q, want visit 3", action)
	}
	action = ""
	current.Generation = "replaced"
	app.Press("id:launcher-adjacent-1")
	if action != "" {
		t.Errorf("opened %q after task replacement", action)
	}
}
