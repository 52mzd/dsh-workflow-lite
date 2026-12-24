//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFolioDocumentTitle(t *testing.T) {
	for _, test := range []struct{ src, want string }{
		{"\r\n# Task\r\n\r\n## Plan\r\nBody", "## Plan\r\nBody"},
		{"# Task\n\n# Task", "# Task"},
		{"# Task details", "# Task details"},
		{"    # Task", "    # Task"},
		{"## Task", "## Task"},
	} {
		if got := (TaskDocument{Text: test.src}).body("Task"); got != test.want {
			t.Fatalf("unexpected body %q", got)
		}
	}
}

func folioProject() Project {
	p := reviewProject()
	p.Generation, p.Name, p.Task, p.Host = "v1", "App", "Task", "both"
	p.RecentAt = []int64{1000, 2000, 3000, 4000}
	p.RecentMeta = []VisitMeta{{Host: "codex"}, {Host: "dsh", Review: 1}, {Host: "codex"}, {Host: "dsh", Review: 2}}
	return p
}

func TestDirectoryTextKeepsNeutralEdgeAcrossProjectColors(t *testing.T) {
	o := observatory{hud: hud{ink: core.RGB(0xffffff), sheet: core.RGB(0x05273c)}}
	for _, tone := range []core.Color{o.ink, o.muted, core.RGB(0x93e7fa)} {
		label := o.orbitText(folioProject(), "project", "Project", 13, 500, tone)
		if label.Style.TextShadowColor != core.RGB(0) || label.Style.TextShadowRadius <= 0 || label.Style.Background != 0 {
			t.Fatalf("expected a black edge and no panel behind project text with ink %v", tone)
		}
	}
	o.contrast = true
	label := o.lettering("Task", 12, 500, o.muted)
	if label.Style.Background != o.sheet || label.Style.Color != o.ink || label.Style.TextShadowRadius != 0 || len(label.Style.Filters) != 0 {
		t.Fatal("enhanced contrast should keep its solid background and plain text")
	}
}

func TestFolioKeepsConfirmedVisitAndDocument(t *testing.T) {
	p := folioProject()
	var action string
	var opened, closed int
	var s *core.Signal[*State]
	var rows *core.Signal[[]VisitExcerpt]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s = core.NewSignal(cx, &State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}})
		rows = core.NewSignalFunc(cx, []VisitExcerpt(nil), func(_, _ []VisitExcerpt) bool { return false })
		return View{
			State: func() State { return *s.Get() },
			Documents: func(*core.Scope, Project) func() []TaskDocument {
				return func() []TaskDocument {
					return []TaskDocument{{"PRD", "# Task\n\nPrivate PRD"}, {"设计", "# Design\n\nPrivate design"}}
				}
			},
			VisitHistory: func(cx *core.Scope, _ Project) func() []VisitExcerpt {
				opened++
				cx.Cleanup(func() { closed++ })
				return rows.Get
			},
			Act: func(cmd, target string) {
				action = cmd + " " + target
				state := *s.GetUntracked()
				switch cmd {
				case "visit":
					state.Page = "dialogue"
					state.Dialogue = Dialogue{StepID: "2.2", Host: "dsh", Round: 2, Total: 3, At: 4000, Messages: []DialogueMessage{{Role: "assistant", Text: "Private reply", At: 4100}}}
				case "list":
					state.Page, state.Dialogue = "list", Dialogue{}
				}
				s.Set(&state)
			},
		}.Content(cx)
	}, nsgotest.Size(1280, 720), nsgotest.ManualFrames())
	app.Advance(350 * time.Millisecond)
	if !app.Exists("id:launcher-flow-step-2.2 >> 审查") || app.Exists("id:launcher-flow-pick-1") || !app.Exists("text:Private PRD") {
		t.Fatal("flow card should stay compact beside the document")
	}
	app.Press("id:launcher-file-1")
	app.Press("id:launcher-doc-expand")
	app.Advance(250 * time.Millisecond)
	if !app.Exists("id:launcher-doc-reading") || !app.Exists("text:Private design") || opened != 0 {
		t.Fatal("opening a document started history, or lost the selected file")
	}
	app.Key("escape")
	if app.Exists("id:launcher-reading-window") || !app.Exists("text:Private design") || action != "" {
		t.Fatal("Escape must dismiss only the document", action)
	}
	app.Press("id:launcher-history")
	if opened != 0 || !strings.Contains(app.Find("id:launcher-visit-1").Props.Label, "2.2 初审") || !strings.Contains(app.Find("id:launcher-visit-3").Props.Label, "2.2 复审") || !app.Exists("id:launcher-log-scroll") {
		t.Fatal("default history must keep clickable visits without requesting messages")
	}
	enabled := *s.GetUntracked()
	enabled.LivePreview = true
	s.Set(&enabled)
	rows.Set([]VisitExcerpt{
		{StepID: "2.1", At: 1000, Host: "dsh", Text: "wrong host"},
		{StepID: "2.2", At: 2000, Host: "dsh", Text: "initial"},
		{StepID: "2.3", At: 3001, Host: "codex", Text: "wrong time"},
		{StepID: "2.2", At: 4000, Host: "dsh", Text: "recheck"},
	})
	app.Settle()
	if opened != 1 || app.Exists("text:wrong host") || app.Exists("text:wrong time") || app.Find("id:launcher-log-excerpt-1").Text != "initial" || app.Find("id:launcher-log-excerpt-3").Text != "recheck" {
		t.Fatal("history mixed or omitted visits")
	}
	// A recovered visit shifts the list, but it must not start a new
	// subscription and lose the confirmed identities in the open tab.
	earlier := p
	earlier.Recent = append([]Step{p.Recent[0]}, p.Recent...)
	earlier.RecentAt = append([]int64{900}, p.RecentAt...)
	earlier.RecentMeta = append([]VisitMeta{{Host: "codex"}}, p.RecentMeta...)
	before := s.GetUntracked()
	updated := *before
	updated.Projects = []Project{earlier}
	s.Set(&updated)
	app.Settle()
	if opened != 1 || closed != 0 || !app.Exists("id:launcher-visit-4") || app.Exists("text:recheck") {
		t.Fatal("history subscription did not survive a row insertion", opened, closed)
	}
	s.Set(before)
	app.Settle()
	app.Press("id:launcher-visit-3")
	if closed != 1 || action != "visit 3" || !app.Exists("text:Private reply") || !app.Exists("text:第 2 轮") || app.Exists("text:2/3") {
		t.Fatal("round and trail navigation disagree", closed, action)
	}
	speaker, stamp := app.Find("id:launcher-speaker-0").Bounds(), app.Find("id:launcher-time-0").Bounds()
	if speaker.Origin.X+speaker.Size.Width >= stamp.Origin.X || stamp.Origin.Y >= speaker.Origin.Y+speaker.Size.Height {
		t.Fatal(speaker, stamp)
	}
	app.Press("id:launcher-documents")
	if !app.Exists("text:Private design") || app.Exists("text:Private reply") {
		t.Fatal("did not restore selected document")
	}
}

func TestDirectoryPreviewTrailIsOptional(t *testing.T) {
	p := folioProject()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{
			State: func() State {
				return State{Page: "directory", Skin: SkinDesktop, CanDesktop: true, LivePreview: true, Projects: []Project{p}}
			},
			PreviewVisit: func(*core.Scope, Project, int) func() Dialogue { return func() Dialogue { return Dialogue{} } },
		}.Content(cx)
	}, nsgotest.Size(1280, 720), nsgotest.ManualFrames())
	if !app.Exists("text:DSH · 2.2 复审") || app.Exists("id:launcher-trail-visit-1") {
		t.Fatal("index did not lead with the current review")
	}
	app.Press("id:launcher-directory-trail")
	for _, it := range []struct{ id, title string }{{"1", "初审"}, {"3", "复审"}} {
		if !app.Exists("id:launcher-trail-visit-" + it.id + " >> 2.2 " + it.title) {
			t.Fatal(it)
		}
	}
	app.Press("id:launcher-directory-trail")
	if app.Exists("id:launcher-trail-visit-3") {
		t.Fatal("closing the trail retained visits")
	}
	p.RecentMeta = p.RecentMeta[1:]
	if strings.Contains(visitTitle(p, 1), "复审") || visitClient(p, 1) != "" {
		t.Fatal("guessed metadata for a partial sequence")
	}
}

func TestFolioDialogueOwnsConfirmedRounds(t *testing.T) {
	for _, tc := range []struct {
		name         string
		width        core.Points
		round, total int
	}{
		{"pair", 232, 2, 2},
		{"middle", 260, 3, 5},
		{"last", 360, 10, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := folioProject()
			var action string
			state := State{Projects: []Project{p}, Dialogue: Dialogue{
				StepID: "2.2", Host: "codex", At: 4000, Round: tc.round, Total: tc.total,
			}}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				o := observatory{}.panelInk(cx)
				o.State = func() State { return state }
				o.Act = func(cmd, target string) { action = cmd + " " + target }
				return o.replayConversation(p, tc.width)
			}, nsgotest.Size(tc.width, 320))
			id := func(n int) string { return "id:launcher-round-" + strconv.Itoa(n) }
			stamp := app.Find("id:launcher-conversation-at")
			if stamp.Text != "Codex · "+time.UnixMilli(4000).Format("15:04:05") || stamp.Props.Role == core.RoleButton {
				t.Fatal("expected a static timestamp with client", stamp.Text)
			}
			if !app.Find(id(tc.round)).Props.Selected || app.Find(id(tc.round)).Style.Background == 0 {
				t.Fatal("current round is not clearly selected")
			}
			end := core.Points(0)
			for n := 1; n <= tc.total; n++ {
				if !app.Exists(id(n)) {
					continue
				}
				b := app.Find(id(n))
				frame := b.WindowFrame()
				if frame.Origin.X < end || frame.Size.Width < 48 || frame.Origin.X+frame.Size.Width > tc.width || b.Props.Label != "第 "+strconv.Itoa(n)+" 轮" {
					t.Fatalf("round %d is truncated or ambiguous: %v %q", n, frame, b.Props.Label)
				}
				end = frame.Origin.X + frame.Size.Width
			}
			app.Press(id(tc.round - 1))
			if action != "round "+strconv.Itoa(tc.round-1) {
				t.Fatalf("switching rounds sent %q", action)
			}
		})
	}
}

func TestFolioRoundTimeAndMissingMessages(t *testing.T) {
	p := folioProject()
	at := time.Date(2026, 12, 24, 12, 41, 26, 782000000, time.Local).UnixMilli()
	p.RecentAt = []int64{at - 2000, at, at + 1, at + 2}
	var chat *core.Signal[*Dialogue]
	var action string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		chat = core.NewSignal(cx, &Dialogue{StepID: "2.2", Total: 2, Issue: "请重新选择轮次"})
		o := observatory{}.panelInk(cx)
		o.State = func() State { return State{Projects: []Project{p}, Dialogue: *chat.Get()} }
		o.Act = func(cmd, target string) { action = cmd + " " + target }
		return o.replayConversation(p, 232)
	}, nsgotest.Size(232, 320))
	if app.Find("id:launcher-round-1").Props.Selected || app.Find("id:launcher-round-2").Props.Selected || !app.Exists("text:请重新选择轮次") {
		t.Fatal("unconfirmed round must leave the choice to the user")
	}
	app.Press("id:launcher-round-1")
	if action != "round 1" {
		t.Fatal(action)
	}
	chat.Set(&Dialogue{StepID: "2.2", Host: "codex", At: at, Total: 2, Round: 1, Issue: "该次执行只有步骤信号"})
	app.Settle()
	stamp := app.Find("id:launcher-conversation-at")
	a, b := app.Find("id:launcher-conversation-title").WindowFrame(), stamp.WindowFrame()
	if stamp.Text != "Codex · 12:41:26.782" || !app.Exists("text:该次执行只有步骤信号") || a.Origin.X+a.Size.Width > b.Origin.X || b.Origin.X+b.Size.Width > 232 {
		t.Fatalf("missing or clipped visit details: %q %v %v", stamp.Text, a, b)
	}
	chat.Set(&Dialogue{StepID: "2.2", Host: "dsh", At: at + 2, Total: 2, Round: 2, Messages: []DialogueMessage{{Role: "assistant", Text: "复审通过"}}})
	app.Settle()
	if app.Find("id:launcher-conversation-at").Text != "DSH · 12:41:26.784" || app.Exists("id:launcher-dialogue-note") || !app.Exists("text:复审通过") {
		t.Fatal("previous visit details survived switching to the next one")
	}
}

// The host also knows about 2.1@60, filtered out of the recent trail.
// Counting back one occurrence would pick 2.1@20 instead of 2.1@40.
func filteredFolioProject() Project {
	p := folioProject()
	p.Steps = append(p.Steps, Step{ID: "1.4"})
	p.Recent = []Step{p.Steps[3], p.Steps[0], p.Steps[1], p.Steps[0], p.Steps[2]}
	p.RecentAt, p.RecentMeta = []int64{10, 20, 30, 40, 50}, nil
	return p
}

func TestFolioAdjacentVisitsRequireConfirmedRound(t *testing.T) {
	times := filteredFolioProject().RecentAt
	for _, tc := range []struct {
		name    string
		times   []int64
		at      int64
		loading bool
		issue   string
		want    string
	}{
		{"loading", times, 0, true, "", ""},
		{"timeout", times, 0, false, "读取超时", ""},
		{"missing time", times, 0, false, "", ""},
		{"partial trail", times[:4], 0, false, "", ""},
		{"filtered visit", times, 60, false, "", ""},
		{"ambiguous visit", []int64{10, 40, 40, 40, 50}, 40, false, "", ""},
		{"confirmed", times, 40, false, "", "visit 4"},
		{"signal only", times, 40, false, "该次执行只有步骤信号", "visit 4"},
		{"legacy loading", nil, 0, true, "", ""},
		{"legacy timeout", nil, 0, false, "读取超时", ""},
		{"legacy confirmed", nil, 0, false, "", "visit 4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filteredFolioProject()
			p.RecentAt = tc.times
			d := Dialogue{StepID: "2.1", Round: 2, Total: 3, At: tc.at, Loading: tc.loading, Issue: tc.issue}
			if tc.times == nil {
				d.Total = 2 // Legacy host with a complete ordered trail.
			}
			var action string
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				o := observatory{}.panelInk(cx)
				o.State = func() State { return State{Projects: []Project{p}, Dialogue: d} }
				o.Act = func(cmd, target string) { action = cmd + " " + target }
				return o.replayConversation(p, 260)
			}, nsgotest.Size(260, 320))
			const next = "id:launcher-adjacent-1"
			if app.Exists(next) {
				app.Press(next)
			}
			if action != tc.want || app.Exists("id:launcher-adjacent--1") != (tc.want != "") {
				t.Fatalf("adjacent navigation sent %q, want %q", action, tc.want)
			}
			app.Press("id:launcher-round-1")
			if action != "round 1" {
				t.Fatalf("lost round selector, sent %q", action)
			}
		})
	}
}

func TestFolioAdjacentVisitsAcrossModes(t *testing.T) {
	for _, mode := range []string{atlas, ambient, string(SkinRing)} {
		t.Run(mode, func(t *testing.T) {
			p := filteredFolioProject()
			start := State{Page: "dialogue", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p},
				Dialogue: Dialogue{StepID: "2.1", Round: 1, Total: 3, At: 20}}
			if mode == string(SkinRing) {
				start.Skin = SkinRing
			}
			var state *core.Signal[*State]
			var action string
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				state = core.NewSignal(cx, &start)
				return View{State: func() State { return *state.Get() }, Act: func(cmd, target string) {
					action = cmd + " " + target
				}}.Content(cx)
			}, nsgotest.Size(1280, 720), nsgotest.ManualFrames())
			app.Advance(time.Second)
			if start.Skin == SkinDesktop {
				if !app.Exists("id:launcher-dialogue-rounds") {
					t.Fatal("expected to start in replay")
				}
				app.Press("id:launcher-mode-" + mode)
				app.Advance(time.Second)
				if app.Exists("id:launcher-dialogue-rounds") || !app.Find("id:launcher-round-1").Props.Selected {
					t.Fatal("mode switch lost the open round")
				}
			}
			app.Press("id:launcher-round-2")
			if action != "round 2" {
				t.Fatal(action)
			}
			check := func(stage string, times []int64, at int64, loading bool, issue, want string) {
				t.Helper()
				s, project := start, p
				project.RecentAt = times
				s.Projects = []Project{project}
				s.Dialogue = Dialogue{StepID: "2.1", Round: 2, Total: 3, At: at, Loading: loading, Issue: issue}
				state.Set(&s)
				app.Settle()
				action = ""
				if app.Exists("id:launcher-adjacent-1") {
					app.Press("id:launcher-adjacent-1")
				}
				if action != want || !app.Find("id:launcher-round-2").Props.Selected || app.Exists("id:launcher-adjacent--1") != (want != "") {
					t.Errorf("%s: selected round 2, next sent %q, want %q", stage, action, want)
				}
			}
			check("loading", p.RecentAt, 0, true, "", "")
			check("timeout", p.RecentAt, 0, false, "读取超时", "")
			check("partial", p.RecentAt[:4], 40, false, "", "")
			check("ambiguous", []int64{10, 40, 40, 40, 50}, 40, false, "", "")
			check("confirmed", p.RecentAt, 40, false, "", "visit 4")
		})
	}
}
