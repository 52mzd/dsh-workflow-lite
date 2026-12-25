//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPeekColumnsKeepTheirAnchors(t *testing.T) {
	size := core.Size{Width: 1280, Height: 720}
	right := placePeek(size, orbitFrame{260, 333, 328}, 3, 9, 4)
	left := placePeek(size, orbitFrame{1020, 333, 328}, 3, 9, 4)
	if right.list.Origin != (core.Point{X: 442, Y: 211}) || right.list.Size != (core.Size{Width: 222, Height: 221}) ||
		right.trail.Origin != (core.Point{X: 690, Y: 158.5}) || right.trail.Size != (core.Size{Width: 205, Height: 326}) ||
		right.detail.Origin.X != 919 || right.detail.Size.Width != 254 {
		t.Fatalf("misaligned preview: %+v", right)
	}
	for i, a := range []core.Bounds{right.list, right.trail, right.dialogue(225, 0)} {
		b := []core.Bounds{left.list, left.trail, left.dialogue(225, 0)}[i]
		if a.Size != b.Size || a.Origin.Y != b.Origin.Y || a.Origin.X+b.Origin.X+a.Size.Width != size.Width {
			t.Fatalf("menus didn't mirror: %v %v", a, b)
		}
	}
	for _, size := range []core.Size{{Width: 1120, Height: 640}, {Width: 1280, Height: 720}, {Width: 1440, Height: 900}} {
		for _, x := range []core.Points{32, 396, size.Width / 2, size.Width - 396, size.Width - 32} {
			for _, y := range []core.Points{32, size.Height / 2, size.Height - 32} {
				frame := previewFrame(size, orbitFrame{x, y, 60})
				l := placePeek(size, frame, 36, 40, 0)
				last := placePeek(size, frame, 36, 40, 39)
				if l.list != placePeek(size, frame, 36, 0, 0).list || l.trail != last.trail {
					t.Fatalf("opening a child displaced the preceding level: %+v", l)
				}
				for _, b := range []core.Bounds{l.list, l.trail, l.dialogue(800, 0), last.dialogue(165, 0)} {
					if b.Origin.X < 12 || b.Origin.Y < 12 || b.Origin.X+b.Size.Width > size.Width-12 ||
						b.Origin.Y+b.Size.Height > size.Height-12 || b.Size.Height < 66 {
						t.Fatalf("unusable menu on %v at %v: %v", size, frame, b)
					}
				}
				if l.stacked() && l.list.Origin.Y+l.list.Size.Height >= l.trail.Origin.Y ||
					l.detail.Origin.X == l.trail.Origin.X && l.detail.Origin.Y < l.trail.Origin.Y+l.trail.Size.Height && l.detail.Origin.Y+l.detail.Size.Height > l.trail.Origin.Y {
					t.Fatalf("overlapping menus: %+v", l)
				}
			}
		}
	}
}

func TestPeekFollowsVisibleVisitAndMeasuredMessages(t *testing.T) {
	p := reviewProject()
	p.Name, p.Task, p.Host, p.Generation = "Orbit", "当前任务", "both", "g1"
	p.Recent, p.RecentAt = make([]Step, 35), make([]int64, 35)
	p.RecentMeta = make([]VisitMeta, len(p.Recent))
	for i := range p.Recent {
		p.Recent[i], p.RecentAt[i] = p.Steps[1], int64(i+1)*1000
	}
	p.RecentAt[3] = 0 // A filtered row must not count towards the anchor.
	p.RecentMeta[23] = VisitMeta{Host: "dsh", Review: 1}
	p.RecentMeta[24] = VisitMeta{Host: "codex", Review: 2}
	var reply *core.Signal[*Dialogue]
	var state *core.Signal[*State]
	reads := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		reply = core.NewSignal(cx, &Dialogue{Loading: true})
		state = core.NewSignal(cx, &State{Page: preview, CanDesktop: true, Skin: SkinDesktop, LivePreview: true, Projects: []Project{p}})
		return View{
			State: func() State { return *state.Get() },
			PreviewVisit: func(_ *core.Scope, project Project, i int) func() Dialogue {
				if i != 24 || project.Root != p.Root {
					t.Fatalf("unexpected selection %s/%d", project.Root, i)
				}
				reads++
				return func() Dialogue { return *reply.Get() }
			},
		}.Content(cx)
	}, nsgotest.Size(1280, 720), nsgotest.ManualFrames())
	const list, trail = "id:launcher-tag-0", "id:launcher-peek-trail"
	const row, detail, open = "id:launcher-peek-visit-24", "id:launcher-peek-detail", "id:launcher-peek-open"
	app.Hover(list)
	app.Advance(150 * time.Millisecond)
	if x := app.Find("id:launcher-peek-trail-column").Style.Transform.TranslateX; x <= 0 {
		t.Fatal("left-opening trail did not animate out from the project", x)
	}
	app.Advance(300 * time.Millisecond)
	if !app.Exists("id:launcher-peek-visit-23 >> 初审") || !app.Exists("id:launcher-peek-visit-23 >> DSH") ||
		!app.Exists(row+" >> 复审") || !app.Exists(row+" >> Codex") || app.Exists(row+" >> "+visitTime(p, 24)) ||
		!app.Exists("id:launcher-peek-visit-25 >> "+visitTime(p, 25)) {
		t.Fatal("trail lost client, review or time fallback")
	}
	before := app.Find(row + " >> 复审").TextStyle.Color
	app.Hover(row)
	app.Advance(400 * time.Millisecond)
	if before == app.Find(row+" >> 复审").TextStyle.Color || app.Find(row+" >> 2.2").TextStyle.Color != core.RGB(orbitInks[0]) {
		t.Fatal("hover did not illuminate the selected visit")
	}
	if !app.Exists(detail+" >> 2.2 复审") || !app.Exists(detail+" >> "+visitTime(p, 24)) || app.Find("id:launcher-peek-task").Text != p.Task {
		t.Fatal("missing step, time or task header")
	}
	button := app.Find(open).ID
	check := func(last string) {
		t.Helper()
		app.Settle()
		b, r := app.Find(detail).Bounds(), app.Find(row).Bounds()
		if math.Abs(float64(b.Origin.Y+b.Size.Height/2-r.Origin.Y-r.Size.Height/2)) > 1 {
			t.Fatalf("detail %v missed row %v at offset %v", b, r, app.Find(trail).Offset)
		}
		body, action := app.Find(detail+" >> "+last).Bounds(), app.Find(open).Bounds()
		gap := action.Origin.Y - body.Origin.Y - body.Size.Height
		if gap < 8 || gap > 14 || action.Origin.Y+action.Size.Height > b.Origin.Y+b.Size.Height+1 {
			t.Fatalf("dialogue button detached from %v: %v in %v", body, action, b)
		}
		if reads != 1 || app.Find(open).ID != button {
			t.Fatal("layout change restarted the preview", reads)
		}
	}
	check("正在读取步骤对话…")
	app.HoverOut()
	app.ScrollTo(trail, core.Point{Y: 320})
	check("正在读取步骤对话…")
	next := *state.Get()
	p.Name = "Renamed"
	next.Projects = []Project{p}
	state.Set(&next)
	check("正在读取步骤对话…")
	if app.Find(trail).Offset.Y != 320 || app.Find("id:launcher-peek-trail-column").Style.Opacity != 1 {
		t.Fatal("monitor refresh displaced a manually scrolled visit or restarted the entrance")
	}
	if app.Find(row+" >> 复审").TextStyle.Color != before {
		t.Fatal("expanded row retained hover colour")
	}
	long := strings.Repeat("本轮回答", 150)
	reply.Set(&Dialogue{StepID: "2.2", At: p.RecentAt[24], Host: "codex", Messages: []DialogueMessage{
		{Role: "user", Text: "问题"}, {Role: "assistant", Text: "过程"}, {Role: "assistant", Text: long},
	}})
	check(long)
	if !app.Exists(detail+" >> 问题") || app.Exists(detail+" >> 过程") ||
		app.Find(detail+" >> 用户").TextStyle.Color != core.RGB(orbitInks[0]) ||
		app.Find(detail+" >> Codex").TextStyle.Color != core.RGB(orbitInks[0]) {
		t.Fatal("latest question/answer pair or role colours missing")
	}
	reply.Set(&Dialogue{})
	check("本轮没有可显示的对话。")
	reply.Set(&Dialogue{StepID: "2.2", At: p.RecentAt[23], Messages: []DialogueMessage{{Role: "assistant", Text: "错误轮次"}}})
	check("该轮执行记录已变化，请重新选择。")
	if app.Exists("text:错误轮次") {
		t.Fatal("different visit became visible")
	}
}

func TestPeekPendingDoesNotFlashOrRestart(t *testing.T) {
	p := reviewProject()
	p.Generation, p.RecentAt = "g", []int64{1, 2, 3, 4}
	var reply *core.Signal[*Dialogue]
	var opened string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		reply = core.NewSignal(cx, &Dialogue{Loading: true})
		return View{
			State: func() State {
				return State{Page: preview, CanDesktop: true, Skin: SkinDesktop, LivePreview: true, Projects: []Project{p}}
			},
			PreviewVisit: func(_ *core.Scope, _ Project, i int) func() Dialogue {
				if i == 1 {
					return func() Dialogue { return *reply.Get() }
				}
				return func() Dialogue { return Dialogue{Loading: true} }
			},
			Act: func(key, value string) {
				if key == "visit" {
					opened = value
				}
			},
		}.Content(cx)
	}, nsgotest.Size(1280, 720), nsgotest.ManualFrames())
	const pending, detail, open = "id:launcher-peek-pending", "id:launcher-peek-detail", "id:launcher-peek-open"
	const loading = "text:正在读取步骤对话…"
	app.Hover("id:launcher-tag-0")
	app.Advance(350 * time.Millisecond)
	app.Hover("id:launcher-peek-visit-1")
	app.Advance(195 * time.Millisecond) // 105ms intent, then a 90ms warm read.
	if !app.Exists(pending) || app.Exists(loading) || !app.Exists(open) {
		t.Fatal("missing pending state or premature loading message")
	}
	pane, opacity := app.Find(detail).ID, app.Find(detail).Style.Opacity
	reply.Set(&Dialogue{StepID: "2.2", At: 2, Messages: []DialogueMessage{{Role: "assistant", Text: "当轮答复"}}})
	app.Settle()
	if app.Exists(pending) || app.Find(detail).ID != pane || app.Find(detail).Style.Opacity < opacity {
		t.Fatal("a warm read restarted the reveal animation")
	}
	app.Advance(200 * time.Millisecond)
	if app.Exists(loading) || !app.Exists("text:当轮答复") {
		t.Fatal("a late loading message displaced a ready reply")
	}
	app.Hover("id:launcher-peek-visit-3")
	app.Advance(290 * time.Millisecond)
	if !app.Exists(pending) || !app.Exists(loading) || app.Exists("text:当轮答复") {
		t.Fatal("slow visit did not replace the previous dialogue with a loading hint")
	}
	app.Press(open)
	if opened != "3" {
		t.Fatal("pending visit did not remain actionable")
	}
}

func TestPeekStackCanScrollToTheConversation(t *testing.T) {
	p := reviewProject()
	long := strings.Repeat("较长的对话内容", 40)
	p.Name, p.Task, p.Generation, p.RecentAt = "Project", long, "g", []int64{1, 2, 3, 4}
	projects := []Project{p, {Root: "/b", Name: "B"}, {Root: "/c", Name: "C"}}
	var opened string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{
			State: func() State {
				return State{Page: preview, Skin: SkinDesktop, CanDesktop: true, LivePreview: true, Projects: projects}
			},
			placement: &placement{cx: cx, anchor: anchor{X: 528, Y: 288}},
			PreviewVisit: func(*core.Scope, Project, int) func() Dialogue {
				return func() Dialogue {
					return Dialogue{StepID: "2.2", At: 4, Messages: []DialogueMessage{{Role: "user", Text: long}, {Role: "assistant", Text: long}}}
				}
			},
			Act: func(key, value string) {
				if key == "visit" {
					opened = value
				}
			},
		}.Content(cx)
	}, nsgotest.Environment(core.Environment{ReduceMotion: true}), nsgotest.Size(1120, 640), nsgotest.ManualFrames())
	const row, open = "id:launcher-tag-0", "id:launcher-peek-open"
	before := app.Find(row).Bounds()
	app.Hover(row)
	app.Advance(150 * time.Millisecond)
	app.Hover("id:launcher-peek-visit-3")
	app.Advance(120 * time.Millisecond)
	pane := app.Find("id:launcher-peek-dialogue")
	b := pane.Bounds()
	if b.Origin.X != before.Origin.X || b.Origin.Y+b.Size.Height > 628 || pane.Content.Height <= b.Size.Height ||
		app.Find("id:launcher-peek-detail").Style.Transform.TranslateX != 0 {
		t.Fatalf("stacked content escaped the work area or could not scroll: %v in %v", pane.Content, b)
	}
	app.ScrollIntoView(open)
	action := app.Find(open).Bounds()
	if app.Find(row).Bounds() != before || action.Origin.Y+action.Size.Height > b.Origin.Y+b.Size.Height {
		t.Fatalf("scroll displaced the list or clipped the action: %v in %v", action, b)
	}
	app.Press(open)
	if opened != "3" {
		t.Fatal("the stacked action did not open its own visit")
	}
}

func TestPeekHoverAcrossRefresh(t *testing.T) {
	const retained, removed = "id:launcher-tag-0", "id:launcher-tag-1"
	for _, tc := range []struct {
		name, target       string
		leaveFirst, pinned bool
	}{
		{"retained row", retained, false, false},
		{"removed row", removed, false, false},
		{"list after exit", removed, true, false},
		{"ring", orbitField, false, false},
		{"ring after exit", orbitField, true, false},
		{"pinned", removed, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := reviewProject()
			p.Generation = "v1"
			q := p
			q.Root, q.Temporary = "/temporary", true
			var state *core.Signal[*State]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				state = core.NewSignal(cx, &State{Skin: SkinDesktop, CanDesktop: true, Page: preview,
					PreviewPinned: tc.pinned, Projects: []Project{p, q}})
				return View{State: func() State { return *state.Get() }, Act: func(cmd, _ string) {
					s := *state.GetUntracked()
					s.Page = cmd
					state.Set(&s)
				}}.Content(cx)
			}, nsgotest.Size(1440, 900), nsgotest.ManualFrames())
			app.Hover(tc.target)
			remaining := hoverClose
			if tc.leaveFirst {
				app.HoverOut()
				app.Advance(hoverClose / 4)
				remaining -= hoverClose / 4
			}
			next := *state.GetUntracked()
			p.Name = "Renamed"
			next.Projects = []Project{p}
			state.Set(&next)
			app.Settle()
			if app.Exists(removed) {
				t.Fatal("temporary project still visible")
			}
			if !tc.leaveFirst && tc.target != removed {
				app.Advance(time.Second)
				if state.GetUntracked().Page != preview {
					t.Fatal("content refresh lost hover")
				}
			}
			if !tc.leaveFirst {
				app.HoverOut()
			}
			app.Advance(remaining)
			if s := state.GetUntracked(); s.Page != s.RestingPage() {
				t.Fatalf("wrong page after refresh and exit: %s", s.Page)
			}
		})
	}
}

func TestPeekRendererUnmountReleasesHover(t *testing.T) {
	const camera = "id:launcher-stellar-camera"
	for _, tc := range []struct{ target, next string }{
		{orbitField, ""}, {camera, ""}, {orbitField, "id:launcher-pin"}, {camera, orbitField},
	} {
		t.Run(tc.target+" to "+tc.next, func(t *testing.T) {
			app, page := orbitPreviewApp(t, true)
			app.Hover(tc.target)
			app.PostMessage(lunarSurface, `{"type":"error"}`)
			if tc.next != "" {
				app.Hover(tc.next)
				app.Advance(time.Second)
				if page() != preview {
					t.Fatal("removed WebView control closed the new hover target")
				}
				app.HoverOut()
			}
			app.Advance(hoverClose)
			if page() != "compact" {
				t.Fatal("removed WebView control retained hover")
			}
		})
	}
}
