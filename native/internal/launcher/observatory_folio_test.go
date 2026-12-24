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
	if app.Find("id:launcher-flow-round-label-1").Text != "初审" || app.Find("id:launcher-flow-round-label-3").Text != "复审" || !app.Exists("text:Private PRD") {
		t.Fatal("workflow and reader lost their confirmed labels")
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
	if opened != 0 || !app.Exists("id:launcher-visit-3") || !app.Exists("id:launcher-log-scroll") {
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

func TestFolioRoundPicksShowWholeVisits(t *testing.T) {
	base := time.Date(2026, 12, 24, 9, 2, 0, 0, time.Local).UnixMilli()
	for _, tc := range []struct {
		name, layout string
		width        core.Points
		millis       []int64
		selected     int
		minVisible   int
	}{
		{"distinct minutes", "15:04", 253, []int64{3000, 63000, 160000, 203000}, 3, 2},
		{"repeated minute", "15:04:05", 253, []int64{3000, 4000, 160000, 203000}, 3, 2},
		{"middle", "15:04:05", 253, []int64{3000, 4000, 63000, 64000, 123000}, 2, 2},
		{"narrow", "15:04:05", 130, []int64{3000, 4000, 63000}, 1, 1},
		{"same second across minutes", "15:04:05.000", 170, []int64{3000, 3001, 63000}, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := routedReviewProject()
			p.Recent, p.RecentAt = nil, nil
			for _, ms := range tc.millis {
				p.Recent = append(p.Recent, p.Steps[2], p.Steps[1])
				p.RecentAt = append(p.RecentAt, base+ms-1, base+ms)
			}
			var action string
			app := nsgotest.Start(t, func(*core.Scope) core.Node {
				o := observatory{hud: hud{View: View{
					State: func() State { return State{Projects: []Project{p}} },
					Act:   func(cmd, target string) { action = cmd + " " + target },
				}}}
				card := flowCard{Step: p.Steps[1], w: tc.width}
				picks := o.roundPicks(p, card, stepVisits(p, card.ID), 2*tc.selected+1).(core.Scroll)
				picks.TestID = "rounds"
				return core.Box("flex-row", picks)
			}, nsgotest.Size(tc.width, 40))
			viewport := app.Find("id:rounds").WindowFrame()
			left, right := viewport.Origin.X, viewport.Origin.X+viewport.Size.Width
			visible := 0
			for i, ms := range tc.millis {
				pos := strconv.Itoa(2*i + 1)
				picks := app.QueryMounted("id:launcher-flow-pick-" + pos)
				if len(picks) != 1 {
					t.Fatalf("missing visit %s", pos)
				}
				pick := picks[0]
				frame := pick.WindowFrame()
				x, end := frame.Origin.X, frame.Origin.X+frame.Size.Width
				if x < right && end > left {
					visible++
					if x < left || end > right {
						t.Errorf("visit %s clipped at [%g,%g] in [%g,%g]", pos, x, end, left, right)
					}
				} else if i == tc.selected {
					t.Errorf("selected visit %s is outside the viewport", pos)
				}
				stamp := time.UnixMilli(base + ms)
				label := app.QueryMounted("id:launcher-flow-round-label-" + pos)[0]
				if label.Text != stamp.Format(tc.layout) || !strings.Contains(pick.Props.Hint, stamp.Format("2006-01-02 15:04:05.000")) || pick.Props.Hint != pick.Props.Label {
					t.Errorf("visit %s has label %q and hint %q", pos, label.Text, pick.Props.Hint)
				}
			}
			if visible < tc.minVisible {
				t.Errorf("only %d visible visits, want at least %d", visible, tc.minVisible)
			}
			app.ScrollTo("id:rounds", core.Point{})
			app.Press("id:launcher-flow-pick-1")
			if action != "visit 1" {
				t.Fatalf("scrolled back to the first visit, got %q", action)
			}
		})
	}
}
