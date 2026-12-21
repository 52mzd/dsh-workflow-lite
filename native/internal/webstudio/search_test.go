//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestNativeQuickOpenUsesExistingWebView(t *testing.T) {
	for _, platform := range []core.Environment{
		{OS: core.OSMacOS, Dark: true},
		{OS: core.OSWindows},
		{OS: core.OSLinux},
	} {
		platform.Idiom = core.IdiomDesktop
		platform.ReduceMotion = true
		t.Run(string(platform.OS), func(t *testing.T) {
			const ref = ".specrune/tasks/archive/old"
			w := &Window{ws: &workspace{}, tasks: []follow.Entry{{ID: "archive/old", Title: "检索归档", Archived: true, Ref: ref}}}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				w.cx = cx
				return w.shell(cx, core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}})
			}, nsgotest.Size(1200, 740), nsgotest.Environment(platform))
			id := app.Find("id:editor").ID
			app.Press("id:search")
			if !app.Find("role:textbox").Focused {
				t.Fatal("search field did not acquire focus")
			}
			app.Type("role:textbox", "检索归档")
			app.Key("enter")
			app.Settle()
			editor := app.Find("id:editor")
			if app.Exists("id:quick-open") || id != editor.ID {
				t.Fatal("search stayed open or unmounted the editor")
			}
			messages := editor.WebCommands
			if len(messages) != 1 || messages[0].Command != nsgotest.WebPostMessage {
				t.Fatalf("expected one navigation intent, got %+v", messages)
			}
			var action struct{ Event, Action, Value string }
			if err := json.Unmarshal([]byte(messages[0].Value), &action); err != nil || action.Event != "studio-action" || action.Action != "task" || action.Value != ref {
				t.Fatalf("wrong destination: %s", messages[0].Value)
			}
		})
	}
}

func TestQuickOpenKeepsTaskIdentityAndProjectGuard(t *testing.T) {
	const path = `C:\work\studio`
	state := chromeState{Running: true, Templates: []string{"review:v2"}, Recent: []string{path}}
	rows := []follow.Entry{
		{Title: "同名任务", ID: "current", Ref: ".specrune/tasks/current", Host: "codex"},
		{Title: "同名任务", ID: "archive/old", Ref: ".specrune/tasks/archive/old", Archived: true},
	}
	items := searchItems(state, rows)
	rows[1].Title = "任务在搜索期间被重命名"
	for _, test := range []struct {
		query, id string
		disabled  bool
	}{
		{"宿主安装", "hosting", false},
		{"项目管理", "projects", false},
		{"workflow.md", "guide", true},
		{"archive/old", "task:.specrune/tasks/archive/old", false},
		{"codex", "task:.specrune/tasks/current", false},
		{"review", "template:review:v2", false},
		{"studio", "project:" + path, true},
		{"打开工作区", "choose", true},
	} {
		matches := base.FilterCommands(items, test.query)
		if len(matches) != 1 || matches[0].ID != test.id || matches[0].Disabled != test.disabled {
			t.Errorf("query %q expected %q disabled=%v, got %+v", test.query, test.id, test.disabled, matches)
		}
	}
	if got := base.FilterCommands(items, "同名任务"); len(got) != 2 || got[0].ID == got[1].ID {
		t.Errorf("quick-open snapshot lost a distinct task: %+v", got)
	}
}
