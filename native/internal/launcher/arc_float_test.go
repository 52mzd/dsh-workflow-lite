//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestArcSkinPicker(t *testing.T) {
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Page: "settings"})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, target string) {
			if cmd != "skin" {
				t.Fatalf("unexpected action %s", cmd)
			}
			s := *state.Get()
			s.Skin = Skin(target)
			state.Set(&s)
		}}.Content(cx)
	}, nsgotest.Size(Size("settings")))
	const prefix = "id:launcher-skin-"
	if app.Exists(prefix + "arc") {
		t.Fatal("retired skin is still selectable")
	}
	if !app.Find(prefix + "original").Props.Selected {
		t.Fatal("legacy settings must start on the original skin")
	}
	if desktop := app.Find(prefix + "arc-desktop").Props; !desktop.Disabled || desktop.Hint == "" {
		t.Fatal("the desktop option requires a suitable display")
	}
	if !app.Exists(desktopUnavailable) {
		t.Fatal("the disabled option needs a visible explanation")
	}
	state.Set(&State{Page: "settings", CanDesktop: true})
	app.Settle()
	for _, choice := range []struct {
		id, title string
		skin      Skin
	}{{"arc-ring", "弧光 · 星环", SkinRing}, {"arc-desktop", "符文星环 · 全桌面", SkinDesktop}, {"original", "原版", SkinOriginal}} {
		id := prefix + choice.id
		if b := app.Find(id); b.Props.Disabled || b.Props.Label != choice.title || b.Frame.Size.Height < 44 {
			t.Fatalf("unusable picker %s", choice.title)
		}
		app.Press(id)
		if choice.skin == SkinDesktop {
			app.Resize(1440, 900)
		} else {
			app.Resize(Size("settings"))
		}
		if state.Get().Skin != choice.skin || !app.Find(id).Props.Selected {
			t.Fatalf("failed to select %s", choice.title)
		}
	}
}

func TestRingKeepsScrollDuringUpdates(t *testing.T) {
	current := reviewProject()
	current.Name = "Workflow Lite"
	s := State{Skin: SkinRing, Page: "list"}
	for _, name := range []string{"A", "B", "C", "D", "E"} {
		s.Projects = append(s.Projects, Project{Name: name, Root: "/" + name, Status: "chat"})
	}
	s.Selected = len(s.Projects)
	s.Projects = append(s.Projects, current)
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &s)
		return View{State: func() State { return *state.Get() }}.Content(cx)
	}, nsgotest.Size(Size("list")))
	const list = "id:launcher-projects-scroll"
	if v := app.Find(list); v.Offset.Y <= 0 || v.Offset.Y+v.Frame.Size.Height < v.Content.Height-1 {
		t.Fatalf("active project or trail clipped at %v of %v", v.Offset, v.Content)
	}
	app.ScrollTo(list, core.Point{})
	fresh := s
	fresh.Projects = slices.Clone(s.Projects)
	fresh.Projects[s.Selected].Status = "waiting"
	state.Set(&fresh)
	app.Settle()
	if app.Find(list).Offset.Y != 0 {
		t.Fatal("a status update pulled the list back to the current project")
	}
}

func TestRingProjectSelectionAndLiveTrail(t *testing.T) {
	flow := reviewProject()
	flow.Name, flow.Task, flow.Host = "Workflow Lite", "项目监控", "codex"
	chat := Project{Root: "/chat", Name: "SpecRune", Host: "dsh", Temporary: true, Status: "chat"}
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Skin: SkinRing, Page: "list", Projects: []Project{flow, chat}})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, target string) {
			s := *state.Get()
			switch cmd {
			case "select":
				s.Selected = slices.IndexFunc(s.Projects, func(p Project) bool { return p.Root == target })
			case "graph":
				s.Page = cmd
			default:
				t.Fatalf("unexpected action %s", cmd)
			}
			state.Set(&s)
		}}.Content(cx)
	}, nsgotest.Size(Size("list")))
	if app.Find("id:launcher-arc-count").Text != "2 / 3" ||
		!strings.Contains(strings.Join(app.Texts(), " "), "2.1 实现 2.2 审查 2.3 修复 2.2 审查") {
		t.Fatalf("repeated visits must not inflate completion %v", app.Texts())
	}
	app.Press("id:launcher-project-1")
	if app.Exists("id:launcher-arc-count") || app.Exists("id:launcher-trail") ||
		!app.Exists("id:launcher-project-1 >> DSH · 对话中") || !app.Find("id:launcher-open").Props.Disabled {
		t.Fatalf("an unbound chat inherited progress or access %v", app.Texts())
	}
	app.Press("id:launcher-project-0")
	flow.Steps = slices.Clone(flow.Steps)
	flow.Steps[1].Status = "done"
	flow.Current, flow.Status = "", "completed"
	s := *state.Get()
	s.Projects = []Project{flow, chat}
	state.Set(&s)
	app.Settle()
	if app.Find("id:launcher-arc-count").Text != "3 / 3" || !app.Exists("id:launcher-project-0 >> Codex · 已完成 · 最近 2.2 审查") {
		t.Fatalf("stale selected row %v", app.Texts())
	}
	app.Press("id:launcher-trail")
	if !app.Exists("id:launcher-graph-canvas") {
		t.Fatal("the arc trail did not open the current workflow")
	}
}
