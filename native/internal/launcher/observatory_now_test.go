//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDirectoryNowFollowsOnlyVerifiedReplies(t *testing.T) {
	p := reviewProject()
	p.Generation, p.Name, p.Host, p.Task = "v1", "Project", "both", "Current task"
	p.RecentAt = []int64{1000, 2000, 3000, 4000}
	var state *core.Signal[*State]
	var reply *core.Signal[*Dialogue]
	var reads, closed int
	var selected string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Page: "directory", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}})
		reply = core.NewSignal(cx, &Dialogue{Loading: true})
		return View{
			State: func() State { return *state.Get() },
			Act: func(command, root string) {
				if command == "select" {
					selected = root
				}
			},
			PreviewVisit: func(cx *core.Scope, q Project, i int) func() Dialogue {
				if q.Root != p.Root || q.Generation != p.Generation || i != 3 || q.Temporary {
					t.Fatalf("unexpected preview %q visit %d", q.Root, i)
				}
				reads++
				cx.Cleanup(func() { closed++ })
				return func() Dialogue { return *reply.Get() }
			},
		}.Content(cx)
	}, nsgotest.Size(1120, 640), nsgotest.ManualFrames())
	const summary, open = "id:launcher-directory-summary", "id:launcher-directory-open"
	if reads != 0 || app.Find(summary).Text != p.Task || !app.Exists("id:launcher-trail-visit-3") {
		t.Fatal("default directory must show the task and visits without reading replies")
	}
	enabled := *state.GetUntracked()
	enabled.LivePreview = true
	state.Set(&enabled)
	app.Settle()
	if app.Find(summary).Text != p.Task || !app.Exists("text:Codex + DSH · 2.2 审查") {
		t.Fatal("loading preview lost the live task")
	}
	app.Press(open)
	if selected != p.Root {
		t.Fatal("flow link did not open the selected project")
	}
	last := strings.Repeat("核实本轮回复", 80)
	messages := []DialogueMessage{{Role: "assistant", Text: "earlier"}, {Role: "assistant", Text: last}, {Role: "user", Text: "question"}}
	reply.Set(&Dialogue{StepID: p.Current, At: 4000, Host: "dsh", Messages: messages})
	app.Settle()
	if app.Find(summary).Text != last || !app.Exists("text:DSH · 2.2 审查") || app.Find(summary).Frame.Size.Height > 110 {
		t.Fatal("missing or unbounded latest assistant reply")
	}
	chat := Project{Root: "/other", Name: "Chat", Host: "codex", Temporary: true, Status: "chat"}
	s := *state.Get()
	s.Projects = []Project{p, chat}
	state.Set(&s)
	app.Settle()
	if reads != 1 || closed != 0 || app.Find(summary).Text != last {
		t.Fatal("a different project's arrival restarted the preview")
	}
	for _, d := range []Dialogue{
		{StepID: p.Current, At: 2000, Messages: messages},
		{StepID: "2.3", At: 4000, Messages: messages},
		{StepID: p.Current, At: 4000, Issue: "unavailable", Messages: messages},
		{StepID: p.Current, At: 4000, Messages: messages[2:]},
	} {
		reply.Set(&d)
		app.Settle()
		if app.Find(summary).Text != p.Task || !app.Exists("text:Codex + DSH · 2.2 审查") {
			t.Fatal("an invalid preview replaced the current task or host")
		}
	}
	publish := func(q Project) {
		s := *state.Get()
		s.Projects = []Project{q}
		state.Set(&s)
		app.Settle()
	}
	publish(chat)
	if closed != 1 || !app.Exists("text:临时项目 · 只读") || !app.Exists("text:Codex · 对话中") || app.Exists(open) || app.Exists("id:launcher-trail-visit-3") {
		t.Fatal("unbound project inherited workflow access")
	}
	for _, change := range []func(*Project){
		func(q *Project) { q.RecentAt = nil },
		func(q *Project) { q.RecentAt = []int64{1000, 4000, 4000, 4000} },
		func(q *Project) { q.Current = "2.3" },
		func(q *Project) { q.Status = "offline" },
		func(q *Project) { q.Temporary, q.Generation = true, "" },
	} {
		q := p
		change(&q)
		publish(q)
		if reads != 1 {
			t.Fatal("previewed an ambiguous or unauthorized visit")
		}
	}
}
