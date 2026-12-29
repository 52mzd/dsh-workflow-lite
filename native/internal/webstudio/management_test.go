//go:build (darwin && !ios) || (linux && !android)

package webstudio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

const managementGuide = "#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix\n#### 3.4 Wrap-up\n"

// Only the SDK and SpecRune executables are fixtures. Resolve and recheck
// the sessions through the normal task, pointer and client header readers.
func managementHarness(t *testing.T) (executionScreen, managementRequest) {
	t.Helper()
	c := executionHarness(t)
	tasks, err := c.window.ws.entries()
	if err != nil || len(tasks) != 1 {
		t.Fatal(tasks, err)
	}
	bindingFile(t, filepath.Join(c.root, ".specrune/workflow.md"), managementGuide)
	for _, id := range []string{"original", "reviewer"} {
		bindingFile(t, filepath.Join(c.root, ".specrune/.runtime/sessions/codex_"+id+".json"), `{"current_task":"demo"}`)
		bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20", id+".jsonl"),
			fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}`+"\n", id, c.root))
	}
	bindingFile(t, filepath.Join(c.root, ".specrune/.runtime/sessions/dsh_worker.json"), `{"current_task":"demo"}`)
	key := evidence.DSHProjectKey(c.root)
	bindingFile(t, filepath.Join(os.Getenv("DSH_HOME"), "sessions", key, "session-worker/session.v4.jsonl"),
		fmt.Sprintf(`{"type":"session","id":"session-worker","cwd":%q}`+"\n", c.root))
	return c, managementRequest{Root: c.root, Task: tasks[0].ID, Generation: tasks[0].Generation, Goal: "核实任务进展",
		Origin: participant{"codex", "original"}, Implement: participant{"dsh", "session-worker"}, Review: participant{"codex", "reviewer"},
		MaxRepairs: 2, Auto: true}
}

func TestManagementDelegation(t *testing.T) {
	c, m := managementHarness(t)
	ws, dir := c.window.ws, t.TempDir()
	p := m.plan()
	if err := p.resolve(ws, dir); err != nil {
		t.Fatal(err)
	}
	if err := p.load(t.Context(), ws, nil); err != nil {
		t.Fatal(err)
	}
	r := p.build(ws, dir, nil, map[string]clientInfo{"codex": {Path: "cx"}, "dsh": {Path: "ds"}})
	if !r.Auto || r.Management == nil || r.Management.MaxRepairs != 2 || len(r.Stages) != 3 ||
		r.Generation != m.Generation || r.Task != m.Task || r.Workspace != c.root {
		t.Fatal(r)
	}
	for i, person := range []participant{m.Implement, m.Review, m.Origin} {
		s := r.Stages[i]
		if s.Turn.Resume != person.Session || s.Turn.Engine != person.Host || s.Role != []string{"implement", "check", "research"}[i] ||
			s.Turn.Executable != []string{"ds", "cx", "cx"}[i] || !strings.Contains(s.Turn.Prompt, m.Goal) {
			t.Fatal(i, s)
		}
		if text, err := r.Prepare(t.Context(), i); err != nil || !strings.Contains(text, "compiled fixture") {
			t.Fatal(text, err)
		}
		if err := r.Bind(t.Context(), i, person.Session); err != nil {
			t.Fatal(err)
		}
		if err := r.VerifyPhase(i, person.Session); err != nil {
			t.Fatal(err)
		}
		if r.Bind(t.Context(), i, "different") == nil || r.VerifyPhase(i, "different") == nil {
			t.Fatal("accepted wrong session", i)
		}
	}
	// A reviewer that switched tasks must block both the next worker turn
	// and the final hand-back, even though those two pointers are unchanged.
	bindingFile(t, filepath.Join(c.root, ".specrune/.runtime/sessions/codex_reviewer.json"), `{"current_task":"other"}`)
	if _, err := r.Prepare(t.Context(), 0); err == nil {
		t.Fatal("prepared with an unbound sender")
	}
	if r.Bind(t.Context(), 2, m.Origin.Session) == nil || r.VerifyPhase(0, m.Implement.Session) == nil {
		t.Fatal("continued after review switched tasks")
	}
}

func TestManagementRequiresDefinedSteps(t *testing.T) {
	c, m := managementHarness(t)
	dir := t.TempDir()
	for _, tc := range []struct {
		name, guide string
		valid       bool
	}{
		{"third-level heading", strings.Replace(managementGuide, "#### 2.1", "### 2.1", 1), false},
		{"missing title", strings.Replace(managementGuide, "2.2 Review", "2.2", 1), false},
		{"marker only", strings.Replace(managementGuide, "2.3 Fix", "2.3 [required]", 1), false},
		{"attached title for display only", strings.Replace(managementGuide, "2.2 Review", "2.2审查", 1), false},
		{"no implicit presets", "# Workflow\n", false},
		{"title with marker", strings.Replace(managementGuide, "2.3 Fix", "2.3 修复 `[required · repeatable]`", 1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bindingFile(t, filepath.Join(c.root, ".specrune/workflow.md"), tc.guide)
			p := m.plan()
			err := p.resolve(c.window.ws, dir)
			if (err == nil) != tc.valid {
				t.Fatalf("managed workflow accepted=%v, want %v: %v", err == nil, tc.valid, err)
			}
		})
	}
}

func TestManagementOptions(t *testing.T) {
	c, m := managementHarness(t)
	ws, dir := c.window.ws, t.TempDir()
	for reason, change := range map[string]func(*managementRequest){
		"origin":        func(m *managementRequest) { m.Origin.Session = "" },
		"unbound":       func(m *managementRequest) { m.Review.Session = "absent" },
		"worker review": func(m *managementRequest) { m.Review = m.Implement },
		"origin review": func(m *managementRequest) { m.Review = m.Origin },
		"unknown host":  func(m *managementRequest) { m.Review = participant{Host: "unknown"} },
		"generation":    func(m *managementRequest) { m.Generation = "other" },
		"goal":          func(m *managementRequest) { m.Goal = "  " },
		"negative":      func(m *managementRequest) { m.MaxRepairs = -1 },
		"unbounded":     func(m *managementRequest) { m.MaxRepairs = 3 },
	} {
		wrong := m
		change(&wrong)
		p := wrong.plan()
		if p.resolve(ws, dir) == nil {
			t.Error("accepted invalid request", reason)
		}
	}
	guide := filepath.Join(c.root, ".specrune/workflow.md")
	bindingFile(t, guide, strings.ReplaceAll(managementGuide, "#### 2.3 Fix\n", ""))
	p := m.plan()
	if p.resolve(ws, dir) == nil {
		t.Fatal("scheduled repairs without a repair step")
	}
	m.Auto, m.MaxRepairs = false, 0
	m.Implement, m.Review = m.Origin, participant{Host: "dsh"}
	p = m.plan()
	if err := p.resolve(ws, dir); err != nil {
		t.Fatal(err)
	}
	if err := p.load(t.Context(), ws, nil); err != nil {
		t.Fatal(err)
	}
	r := p.build(ws, dir, nil, nil)
	if r.Auto || r.Management == nil || r.Management.MaxRepairs != 0 || r.Stages[0].Turn.Resume != m.Origin.Session || r.Stages[1].Turn.Resume != "" {
		t.Fatal(r)
	}
	if r.Bind(t.Context(), 1, "session-worker") == nil {
		t.Fatal("overwrote existing binding")
	}
	if err := r.Bind(t.Context(), 1, "session-new"); err != nil {
		t.Fatal(err)
	}
	if err := r.Bind(t.Context(), 1, "session-new"); err != nil {
		t.Fatal("could not reuse reviewer", err)
	}
	if r.Bind(t.Context(), 1, "session-other") == nil {
		t.Fatal("switched reviewer after launch")
	}
	bindingFile(t, filepath.Join(c.root, ".specrune/.runtime/sessions/dsh_new.json"), `{"current_task":"other"}`)
	if r.VerifyPhase(0, m.Origin.Session) == nil {
		t.Fatal("lost new reviewer binding")
	}
}

func TestManagementRechecksConfirmation(t *testing.T) {
	for name, file := range map[string][2]string{
		"guide":    {".specrune/workflow.md", managementGuide + "Changed instructions."},
		"disabled": {".specrune-disabled", ""},
		"parent":   {".specrune/tasks/demo/task.json", `{"status":"in_progress","children":["child"]}`},
		"planning": {".specrune/tasks/demo/task.json", `{"status":"planning","decompose_reason":"leaf"}`},
		"origin":   {".specrune/.runtime/sessions/codex_original.json", `{"current_task":"elsewhere"}`},
	} {
		t.Run(name, func(t *testing.T) {
			c, m := managementHarness(t)
			_, err := c.invoke("studio_manage", m, func(message string) int {
				for _, text := range []string{m.Goal, m.Origin.Session, m.Implement.Session, m.Review.Session, "自动交接", "最多回修 2 次"} {
					if !strings.Contains(message, text) {
						t.Fatalf("confirmation missing %q: %s", text, message)
					}
				}
				bindingFile(t, filepath.Join(c.root, file[0]), file[1])
				return 0
			})
			if err == nil || c.window.job != nil {
				t.Fatal("accepted changed project")
			}
			for _, name := range []string{"resumed", "sent"} {
				if _, err := os.Stat(filepath.Join(c.root, name)); !os.IsNotExist(err) {
					t.Fatal("contacted a client after project changed", name, err)
				}
			}
		})
	}
}

func TestManagementControlStaysWithJob(t *testing.T) {
	c, m := managementHarness(t)
	m.Implement = m.Origin
	if _, err := c.invoke("studio_manage", m, func(string) int { return 0 }); err != nil {
		t.Fatal(err)
	}
	q := c.waiting("approval")
	id := c.window.run.ID
	control := func(root, job, action string) error {
		_, err := c.invoke("studio_manage_control", map[string]string{"root": root, "id": job, "action": action}, nil)
		return err
	}
	if control(c.root, "old", "return") == nil || control("outside", id, "pause") == nil {
		t.Fatal("accepted stale control")
	}
	if err := control(c.root, id, "pause"); err != nil || !c.window.run.PauseRequested {
		t.Fatal(c.window.run, err)
	}
	if err := control(c.root, id, "resume"); err != nil || c.window.run.PauseRequested {
		t.Fatal(c.window.run, err)
	}
	if err := control(c.root, id, "return"); err != nil || !c.window.run.Returning {
		t.Fatal(c.window.run, err)
	}
	if c.window.run.Question == nil || c.window.run.Question.ID != q.ID {
		t.Fatal("control answered an SDK approval")
	}
	if err := c.reply(q.ID, true); err != nil {
		t.Fatal(err)
	}
	end := c.completed("stopped")
	if len(end.Steps) != 1 || !end.Managed || end.Returning || end.Summary == "" || control(c.root, id, "resume") == nil {
		t.Fatal(end)
	}
}

func TestManagementMonitor(t *testing.T) {
	root := t.TempDir()
	prefs := launcherPrefs{Roots: []string{root}}
	rows := []launcher.Project{{Root: root, Generation: "g", Ref: "task", Host: "codex", Status: "managed", Current: "2.2"}}
	run := &output{ID: "job", Generation: "g", State: "running", Steps: []runner.Result{{Host: "dsh"}},
		ManagedStatus: runner.ManagedStatus{Managed: true, Round: 2, Phase: "独立审查", PauseRequested: true}}
	project := func() launcher.Project {
		t.Helper()
		visible := prefs.visibleProjects(rows, root, run)
		if len(visible) != 1 {
			t.Fatal(visible)
		}
		return visible[0]
	}
	if p := project(); !p.Managed || p.JobID != run.ID || p.Paused || p.Round != 2 || p.Host != "both" || p.Current != "2.2" || !strings.Contains(p.Phase, "将暂停") {
		t.Fatal(p)
	}
	run.State, run.PauseRequested, run.Paused = "waiting", false, true
	if p := project(); p.Status != "waiting" || !p.Paused || p.Phase != run.Phase {
		t.Fatal(p)
	}
	run.Paused, run.Returning = false, true
	if p := project(); !strings.Contains(p.Phase, "将交还") {
		t.Fatal(p)
	}
	run.Generation = "new"
	if p := project(); p.Current != "" || p.Ref != "" || p.JobID != run.ID {
		t.Fatal("leaked prior generation", p)
	}
	run.State = "finished"
	if visible := prefs.visibleProjects(rows, root, run); len(visible) != 0 {
		t.Fatal("stale controls", visible)
	}
}
