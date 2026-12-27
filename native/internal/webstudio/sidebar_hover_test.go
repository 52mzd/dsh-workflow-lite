//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func sidebarWithRecent(t *testing.T) (*nsgotest.App, *Window) {
	t.Helper()
	w := &Window{ws: &workspace{}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		return w.shell(cx, core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}})
	}, nsgotest.Environment(dragEnvironment()), nsgotest.Size(1100, 860))
	w.chrome.Set(chromeState{Page: "home", Active: "核对提交", Templates: []string{"项目巡检"}, Recent: []string{"demo"}})
	app.Settle()
	return app, w
}

func TestSidebarButtonFeedback(t *testing.T) {
	app, _ := sidebarWithRecent(t)
	editor := app.Find("id:editor")
	for _, label := range []string{
		"显示或隐藏侧栏", "打开工作区", "切换项目", "快速打开",
		"工作台", "项目管理", "工作流", "SpecRune 任务", "多端接力", "运行记录", "客户端会话",
		"核对提交", "最近工作流", "项目巡检", "最近项目", "demo", "桌面监控", "设置",
	} {
		selector := "label:" + label
		button := app.Find(selector)
		rest, bounds := button.Style, button.Bounds()
		if rest.Glass != 0 || rest.CornerRadius == 0 {
			t.Fatalf("%s: unexpected resting button", label)
		}
		app.Hover(selector)
		hover := button.Style
		if hover.Glass == 0 || hover.Background == rest.Background || button.Bounds() != bounds {
			t.Fatalf("%s: hover did not highlight in place", label)
		}
		finger := app.Touch(selector, core.Point{X: bounds.Size.Width / 2, Y: bounds.Size.Height / 2})
		if button.Style.Glass == 0 || button.Style.Background == hover.Background {
			t.Fatalf("%s: no distinct press feedback", label)
		}
		finger.Cancel()
		if button.Style != hover {
			t.Fatalf("%s: cancelling the press did not restore hover", label)
		}
		app.HoverOut()
		if button.Style != rest || app.Find(selector).ID != button.ID {
			t.Fatalf("%s: leaving did not restore the original button", label)
		}
	}
	if app.Find("id:editor").ID != editor.ID || len(editor.WebCommands) > 0 {
		t.Fatal("moving across the sidebar replaced the editor or triggered a command")
	}
	app.Hover("label:执行客户端 Codex")
	if app.Find("label:执行客户端 Codex").Style.Glass != 0 {
		t.Fatal("sidebar hover leaked into the editor toolbar")
	}
}

func TestSidebarFeedbackKeepsNavigation(t *testing.T) {
	app, w := sidebarWithRecent(t)
	const home = "role:button 工作台"
	const list = "id:workspace-navigation"
	app.Focus(list)
	selected := app.Find(home)
	ring := selected.Style.Outline
	if !selected.Props.Selected || ring.Width == 0 {
		t.Fatal("the selected row must show keyboard focus")
	}
	app.Hover(home)
	if selected.Style.Outline != ring || !selected.Props.Selected {
		t.Fatal("hover obscured the selection or focus ring")
	}
	app.Hover("role:button 项目管理")
	if selected.Style.Glass != 0 || selected.Style.Background == 0 || selected.Style.Outline != ring {
		t.Fatal("the highlight did not leave the selected row")
	}
	app.HoverOut()
	app.Press("role:button 最近项目")
	state := w.chrome.GetUntracked()
	state.Templates = []string{"项目巡检", "发布检查"}
	w.chrome.Set(state)
	app.Settle()
	if app.Exists("role:button demo") || app.Find(home).ID != selected.ID {
		t.Fatal("a dynamic update lost the collapsed section or remounted the current row")
	}
	app.Resize(1100, 470)
	app.Key("end")
	sent := app.Find("id:editor").WebCommands
	if len(sent) != 1 || !strings.Contains(sent[0].Value, `"value":"发布检查"`) || app.Find(list).Offset.Y == 0 {
		t.Fatalf("End did not skip the collapsed section and reveal the last item: %+v", sent)
	}
	app.Hover("role:button 发布检查")
	if app.Find("role:button 发布检查").Style.Glass == 0 {
		t.Fatal("newly inserted row had no hover effect")
	}
}

func TestSidebarFeedbackFallback(t *testing.T) {
	app, _ := sidebarWithRecent(t)
	const item = "id:search"
	app.Hover(item)
	env := dragEnvironment()
	env.OSVersion.Major = 26
	env.Dark = true
	app.SetEnvironment(env)
	if !app.Exists("id:sidebar-glass") || app.Find(item).Style.Glass == 0 {
		t.Fatal("dark mode lost the sidebar glass or hover feedback")
	}
	env.IncreaseContrast = true
	app.SetEnvironment(env)
	if style := app.Find(item).Style; style.Glass != 0 || style.Outline.Width == 0 {
		t.Fatal("high contrast did not replace the glass under the pointer")
	}
	app.HoverOut()
	if app.Find(item).Style.Outline.Width != 0 {
		t.Fatal("high-contrast outline stayed after the pointer left")
	}
	env.IncreaseContrast = false
	env.OSVersion.Major = 15
	for _, os := range []core.OS{core.OSMacOS, core.OSLinux, core.OSWindows} {
		env.OS = os
		app.SetEnvironment(env)
		button := app.Find(item)
		rest := button.Style.Background
		app.Hover(item)
		hover := button.Style.Background
		if button.Style.Glass != 0 || button.Style.Outline.Width == 0 || hover == rest {
			t.Fatalf("no non-glass feedback on %v", os)
		}
		finger := app.Touch(item, core.Point{X: 10, Y: 10})
		if button.Style.Glass != 0 || button.Style.Background == hover {
			t.Fatalf("no press feedback on %v", os)
		}
		finger.Cancel()
		app.HoverOut()
		if button.Style.Background != rest {
			t.Fatalf("field fill not restored on %v", os)
		}
	}
}
