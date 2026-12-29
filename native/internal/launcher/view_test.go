//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestLauncherViewLiveNavigation(t *testing.T) {
	review := Step{ID: "2.2", Title: "2.2 审查"}
	fix := Step{ID: "2.3", Title: "修复"}
	flow := Project{Root: "/flow", Name: "Workflow Lite", Task: "会话恢复", Host: "dsh", Ref: "plan", Status: "running",
		Current: "2.2", Steps: []Step{review, fix}, Recent: []Step{review, fix, review}}
	code := Project{Root: "/code", Name: "SpecRune", Host: "codex", Status: "active", Ref: "test", Current: "2.1"}
	initial := State{Page: "compact", Projects: []Project{flow, code}, CanLevel: true}
	var state *core.Signal[*State]
	var action [2]string
	var dropped []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &initial)
		return View{
			State: func() State { return *state.Get() },
			Drag:  func(n core.Node) core.Node { return n },
			Drop:  func(uris []string) { dropped = append(dropped, uris...) },
			Act: func(cmd, root string) {
				action = [2]string{cmd, root}
				s := *state.Get()
				switch cmd {
				case "list", "graph", "settings", "compact":
					s.Page = cmd
				case "select":
					s.Selected = slices.IndexFunc(s.Projects, func(p Project) bool { return p.Root == root })
				case "level":
					s.Desktop = !s.Desktop
				}
				state.Set(&s)
			},
		}.Content(cx)
	}, nsgotest.Size(Size(initial.Page)))
	press := func(id, cmd, root string) {
		t.Helper()
		action = [2]string{}
		app.Press("id:launcher-" + id)
		if action != [2]string{cmd, root} {
			t.Fatalf("button %q dispatched %q", id, action)
		}
	}
	checkStatus := func(status string) {
		t.Helper()
		if got := app.Find("id:launcher-status").Text; got != status {
			t.Fatalf("got %q, want %q", got, status)
		}
	}
	if !app.Exists(lunarImage) || app.Exists("id:launcher-add") || app.Exists("id:launcher-name") ||
		app.Exists("id:launcher-lunar-waiting") || !strings.Contains(app.Find(lunarButton).Props.Label, "DSH · 运行中 · 2.2 审查") {
		t.Fatal("expected only the moon with the current project status in its accessible label")
	}
	app.DropFiles(lunarButton, "file:///moon")
	press("toggle", "list", "")
	app.Resize(Size("list"))
	checkStatus("DSH · 运行中 · 2.2 审查")
	press("add", "add", "")
	app.DropFiles("id:launcher-name", "file:///first")
	app.DropFiles("id:launcher-project-1", "file:///second")
	if !slices.Equal(dropped, []string{"file:///moon", "file:///first", "file:///second"}) {
		t.Fatalf("folder drops %v", dropped)
	}
	if !app.Exists("id:launcher-project-0 >> DSH · 2.2") || !app.Exists("id:launcher-project-1 >> Codex · 2.1") {
		t.Fatalf("missing host or step %v", app.Texts())
	}
	if !strings.Contains(strings.Join(app.Texts(), " "), "2.2 审查 2.3 修复 2.2 审查") {
		t.Fatalf("history lost a repeated review %v", app.Texts())
	}
	press("project-1", "select", code.Root)
	checkStatus("Codex · 跟随中 · 2.1")
	code.Status = "waiting"
	code.Current = ""
	s := *state.Get()
	s.Selected, s.Waiting, s.Projects = 0, "待审批", []Project{code, flow}
	state.Set(&s)
	app.Settle()
	checkStatus("Codex · 待处理")
	if !app.Exists("id:launcher-project-0 >> Codex") || !app.Exists("id:launcher-project-1 >> DSH · 2.2") {
		t.Fatalf("stale row activity %v", app.Texts())
	}
	press("waiting", "waiting", "")
	press("open", "open", code.Root)
	press("project-1", "select", flow.Root)
	press("trail", "graph", "")
	press("open", "open", flow.Root)
	press("hide", "hide", "")
	press("home", "home", "")
	press("projects", "projects", "")
	press("settings", "settings", "")
	press("switch-level", "level", "")
	press("remove", "remove", flow.Root)
	press("hide-panel", "hide", "")
	press("quit", "quit", "")
	app.Key("escape")
	if state.Get().Page != "list" {
		t.Fatal("escape from settings should return to the list")
	}
	press("compact", "compact", "")
	app.Advance(menuClose)
	app.Resize(Size("compact"))
	if !app.Exists("id:launcher-lunar-waiting") || app.Exists("id:launcher-waiting") ||
		!strings.Contains(app.Find(lunarButton).Props.Label, "待审批") {
		t.Fatal("expected the lunar badge in place of the full waiting action")
	}
	press("toggle", "list", "")
	app.Resize(Size("list"))
	press("waiting", "waiting", "")
	checkStatus("DSH · 运行中 · 2.2 审查")
}

func TestLauncherViewEmptyAndUnavailable(t *testing.T) {
	var state *core.Signal[*State]
	var opened string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Page: "list"})
		return View{
			State: func() State { return *state.Get() },
			Drag:  func(n core.Node) core.Node { return n },
			Act: func(cmd, root string) {
				if cmd == "open" {
					opened = root
				}
			},
		}.Content(cx)
	}, nsgotest.Size(Size("list")))
	if app.Find("id:launcher-name").Text != "specrune" || !app.Exists("暂无活跃项目") || !app.Exists("0 个活跃项目") || app.Exists("id:launcher-level") {
		t.Fatalf("empty state %v", app.Texts())
	}
	projects := []Project{{Root: "/work/A", Name: "A", Status: "uninitialized"}, {Root: "/demo/A", Name: "A", Status: "idle"}}
	state.Set(&State{Page: "list", Projects: projects})
	app.Settle()
	if !app.Exists("text:项目管理中接入 SpecRune") || !app.Exists("接入项目") {
		t.Fatalf("missing setup guidance %v", app.Texts())
	}
	if !app.Exists("id:launcher-project-0 >> work/A") || !app.Exists("id:launcher-project-1 >> demo/A") {
		t.Fatalf("indistinguishable checkouts %v", app.Texts())
	}
	app.Press("id:launcher-open")
	if opened != "/work/A" {
		t.Fatalf("setup opened %q", opened)
	}
	state.Set(&State{Page: "list", Projects: projects, Selected: 1})
	app.Settle()
	app.Press("id:launcher-open")
	if !app.Exists("打开项目") || opened != "/demo/A" {
		t.Fatalf("idle project opened %q", opened)
	}
	state.Set(&State{Page: "graph", Projects: []Project{{Root: "/a", Name: "A", Status: "offline", Issue: "读取会话失败"}}})
	app.Settle()
	if !app.Exists("读取会话失败") {
		t.Fatalf("missing connection failure %v", app.Texts())
	}
}

func TestLauncherViewActiveChats(t *testing.T) {
	one := Project{Root: "/private/a/App", Name: "App", Host: "both", Status: "chat", Temporary: true}
	two := Project{Root: "/private/b/App", Name: "App", Host: "dsh", Status: "uninitialized", Temporary: true}
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Page: "list", Projects: []Project{one, two}})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, root string) {
			s := *state.Get()
			switch cmd {
			case "settings":
				s.Page = "settings"
			case "select":
				s.Selected = slices.IndexFunc(s.Projects, func(p Project) bool { return p.Root == root })
			case "scope":
				s.RegisteredOnly = !s.RegisteredOnly
			default:
				t.Errorf("unexpected command %q", cmd)
			}
			state.Set(&s)
		}}.Content(cx)
	}, nsgotest.Size(Size("list")))

	if !app.Exists("2 个活跃项目") || !app.Exists("id:launcher-project-0 >> Codex + DSH") ||
		app.Find("id:launcher-status").Text != "Codex + DSH · 对话中" ||
		app.Exists("id:launcher-trail") || !app.Find("id:launcher-open").Props.Disabled {
		t.Fatalf("temporary conversation presented as a workflow %v", app.Texts())
	}
	if strings.Contains(strings.Join(app.Texts(), ""), "/") || !app.Exists("App · 2") ||
		!app.Exists("id:launcher-project-0 >> 未绑定 SpecRune 任务") || !app.Exists("id:launcher-project-1 >> 未接入 SpecRune") {
		t.Fatalf("temporary project guidance or privacy %v", app.Texts())
	}
	app.Press("id:launcher-project-1")
	if state.Get().Current().Root != two.Root {
		t.Fatal("cannot select a temporary conversation")
	}
	app.Press("id:launcher-settings")
	if !app.Find("id:launcher-remove").Props.Disabled || !app.Exists("text:全部活跃项目") {
		t.Fatalf("invalid temporary project controls %v", app.Texts())
	}
	for _, id := range []string{"switch-level", "scope", "main", "remove", "hide-panel", "quit"} {
		if app.Find("id:launcher-"+id).Frame.Size.Height < 44 {
			t.Errorf("settings control %s too short", id)
		}
	}
	app.Press("id:launcher-scope")
	if !state.Get().RegisteredOnly || !app.Exists("text:仅已添加项目") || app.Find("id:launcher-scope").Props.Hint != "切换为全部活跃项目" {
		t.Fatal("scope controls did not update")
	}
	state.Set(&State{Page: "list", RegisteredOnly: true})
	app.Settle()
	if !app.Exists("text:仅显示已添加项目") || app.Exists("id:launcher-project-0") {
		t.Fatalf("missing scoped empty state %v", app.Texts())
	}
	state.Set(&State{Page: "graph", Projects: []Project{one}})
	app.Settle()
	if !app.Exists("未绑定 SpecRune 任务") || !app.Exists("text:自动显示工作流") || app.Exists("id:launcher-graph-canvas") {
		t.Fatalf("missing temporary hint %v", app.Texts())
	}
	one.Temporary = false
	state.Set(&State{Page: "graph", Projects: []Project{one}})
	app.Settle()
	if !app.Exists("未绑定 SpecRune 任务") || app.Find("id:launcher-open").Props.Disabled || !app.Exists("打开项目") {
		t.Fatalf("stale temporary state after adding a project %v", app.Texts())
	}
	one.Status, one.Ref, one.Task, one.Current = "active", "ref", "审查修改", "2.2"
	one.Steps = []Step{{ID: "2.2", Title: "审查", Status: "running"}}
	state.Set(&State{Page: "list", Projects: []Project{one}, Waiting: "待审批"})
	app.Settle()
	if !app.Exists("id:launcher-project-0 >> Codex + DSH · 2.2") || !app.Exists("id:launcher-waiting") ||
		!app.Exists("id:launcher-trail") || !app.Exists("查看工作流图") {
		t.Fatalf("workflow controls missing when the conversation binds %v", app.Texts())
	}
}

func TestLauncherTemporaryWorkflowFollowsLiveBinding(t *testing.T) {
	chat := Project{Root: "/private/a/App", Name: "App", Host: "codex", Status: "chat", Temporary: true}
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Page: "list", Projects: []Project{chat}})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, root string) {
			if root != "" || (cmd != "graph" && cmd != "list" && cmd != "settings") {
				t.Fatalf("temporary preview requested workspace action %q %q", cmd, root)
			}
			s := *state.Get()
			s.Page = cmd
			state.Set(&s)
		}}.Content(cx)
	}, nsgotest.Size(Size("list")))
	refresh := func(p Project) {
		t.Helper()
		s := *state.Get()
		s.Projects = []Project{p}
		state.Set(&s)
		app.Settle()
		if strings.Contains(strings.Join(app.Texts(), ""), "/private") {
			t.Fatal("temporary project path exposed")
		}
	}

	p := reviewProject()
	p.Root, p.Name, p.Host, p.Temporary, p.Task = chat.Root, chat.Name, chat.Host, true, "会话恢复"
	refresh(p)
	if !app.Exists("id:launcher-project-0 >> 会话恢复") || !app.Exists("Codex · 跟随中 · 2.2 审查") ||
		!strings.Contains(strings.Join(app.Texts(), " "), "2.1 实现 2.2 审查 2.3 修复 2.2 审查") ||
		!app.Exists("预览工作流") || app.Find("id:launcher-open").Props.Disabled {
		t.Fatalf("missing read-only workflow %v", app.Texts())
	}
	app.Press("id:launcher-open")
	runningY := func() float32 {
		t.Helper()
		for _, op := range app.Find("id:launcher-graph-canvas").Ops {
			if op.Kind == core.DrawFillText && op.Text == "运行中" {
				return op.Y
			}
		}
		t.Fatal("no running step on the canvas")
		return 0
	}
	if !app.Exists("会话恢复") || !app.Exists("返回项目列表") {
		t.Fatalf("missing preview controls %v", app.Texts())
	}
	reviewY := runningY()
	p.Current = "2.3"
	p.Steps = slices.Clone(p.Steps)
	p.Steps[1].Status, p.Steps[2].Status = "done", "running"
	p.Recent = append(p.Recent, p.Steps[2])
	refresh(p)
	if !app.Exists("Codex · 跟随中 · 2.3 修复") || runningY() <= reviewY {
		t.Fatalf("live preview did not follow the next step %v", app.Texts())
	}
	p.Status, p.Issue = "offline", "读取会话失败"
	refresh(p)
	if !app.Exists("最后已知进度 · 会话恢复") || !app.Exists("text:已断联") {
		t.Fatalf("stale preview presented as live %v", app.Texts())
	}
	refresh(chat)
	if !app.Exists("未绑定 SpecRune 任务") || app.Exists("id:launcher-graph-canvas") || app.Exists("text:会话恢复") {
		t.Fatalf("old task survived unbinding %v", app.Texts())
	}
	app.Press("id:launcher-open")
	if app.Exists("id:launcher-trail") || !app.Find("id:launcher-open").Props.Disabled {
		t.Fatalf("unbound workflow still actionable %v", app.Texts())
	}
	p.Host, p.Status, p.Issue = "dsh", "active", ""
	refresh(p)
	app.Press("id:launcher-trail")
	if !app.Exists("DSH · 跟随中 · 2.3 修复") || !app.Exists("id:launcher-graph-canvas") {
		t.Fatalf("trail did not open the DSH preview %v", app.Texts())
	}
	app.Press("id:launcher-settings")
	if !app.Find("id:launcher-remove").Props.Disabled {
		t.Fatal("a binding granted permission to remove a temporary project")
	}
}

func TestLauncherViewScrollingFollowsSelectionOnly(t *testing.T) {
	s := State{Page: "list", Selected: 7}
	for _, name := range []string{"A", "B", "C", "D", "E", "F", "G", "H"} {
		s.Projects = append(s.Projects, Project{Name: name, Root: "/" + name, Status: "active"})
	}
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &s)
		return View{
			State: func() State { return *state.Get() },
			Drag:  func(n core.Node) core.Node { return n },
			Act:   func(cmd, root string) {},
		}.Content(cx)
	}, nsgotest.Size(Size("list")))
	const scroll = "id:launcher-projects-scroll"
	if a := app.Find(scroll); a.Offset.Y <= 0 || a.Offset.Y+a.Frame.Size.Height < a.Content.Height {
		t.Fatalf("selected project below fold, offset %v, window %v, content %v", a.Offset, a.Frame, a.Content)
	}
	app.ScrollTo(scroll, core.Point{})
	fresh := s
	fresh.Projects = slices.Clone(s.Projects)
	fresh.Projects[7].Current = "2.2"
	state.Set(&fresh)
	app.Settle()
	if app.Find(scroll).Offset.Y != 0 {
		t.Fatal("progress update moved the scroll position")
	}
}

func TestLauncherFollowsSystemAccentIndependentlyOfSkin(t *testing.T) {
	for _, dark := range []bool{false, true} {
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			if dark {
				cx.SetAppearance(core.AppearanceDark)
			} else {
				cx.SetAppearance(core.AppearanceLight)
			}
			skin := core.DefaultTheme()
			skin.Light.Accent, skin.Dark.Accent = core.RGB(0x885006), core.RGB(0xffc85a)
			cx.SetTheme(skin)
			p := reviewProject()
			p.Name = "Sample"
			return View{State: func() State { return State{Page: "list", Projects: []Project{p}} }, Act: func(string, string) {}}.Content(cx)
		}, nsgotest.Size(Size("list")))
		for _, accent := range []core.Color{0, core.RGB(0xc83852), 0} {
			app.SetAccentColor(accent)
			action := app.Find("id:launcher-open >> 查看工作流图")
			if got, want := action.TextStyle.Color, glassAccent(accent, dark); got != want {
				t.Fatalf("dark %v, action accent = %08x, want %08x", dark, got, want)
			}
			row := app.Find("id:launcher-project-0").Style
			r, g, b, a := row.Background.Components()
			if a <= 0 || a > .2 || r != g || g != b || row.Effects != nil && len(row.Effects.Gradients) > 0 {
				t.Fatalf("dark %v, selected row should be translucent and neutral, got %08x", dark, row.Background)
			}
		}
	}
}
