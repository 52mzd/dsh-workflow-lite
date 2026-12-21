package runner

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// The test binary doubles as a deterministic local CLI. It does not launch
// Codex, DSH or a shell, and receives exactly their production arguments.
func TestMain(m *testing.M) {
	if engine := os.Getenv("TEST_NATIVE_RUNNER_FIXTURE"); engine != "" {
		args := []string{"exec", "--sandbox", "read-only", "--color", "never", "--skip-git-repo-check", "-"}
		if engine == "dsh" {
			args = []string{"--profile", "headless", "--permission-mode", "read-only", "-"}
		} else if model := os.Getenv("TEST_NATIVE_RUNNER_MODEL"); model != "" {
			args = append(args[:len(args)-1], "--model", model, "-")
		}
		if !slices.Equal(os.Args[1:], args) {
			fmt.Fprint(os.Stderr, "wrong flags")
			os.Exit(1)
		}
		prompt, err := io.ReadAll(os.Stdin)
		if err != nil {
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "diagnostic")
		switch {
		case strings.HasPrefix(string(prompt), "fail"):
			os.Exit(7)
		case strings.HasPrefix(string(prompt), "block"):
			fmt.Println("started")
			time.Sleep(30 * time.Second)
		case strings.HasPrefix(string(prompt), "first"):
			if !strings.Contains(string(prompt), "--input-value") {
				os.Exit(3)
			}
			if err := os.WriteFile("first.txt", []byte("ok"), 0600); err != nil {
				os.Exit(4)
			}
			fmt.Println("first answer")
		default:
			fmt.Print(string(prompt))
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestModelAndInstanceWithFixtureCLI(t *testing.T) {
	req := fixture(t, "codex", Step{ID: "plan", Name: "计划", Prompt: "sample"})
	req.Instance, req.Model = "wf-instance-2026", "provider/model-mini:1.2"
	t.Setenv("TEST_NATIVE_RUNNER_MODEL", req.Model)
	job, events := launch(t, req)
	done := final(t, job, events)
	if done.Status != "finished" || done.ID != job.ID() || done.Model != req.Model || done.Instance != req.Instance {
		t.Fatalf("model selected or identity incorrectly saved: %+v", done)
	}
	saved, err := WorkspaceRun(req.HistoryDir, req.Workspace, done.ID)
	if err != nil || saved.Instance != req.Instance || saved.Model != req.Model || !strings.Contains(saved.Output, "sample") {
		t.Fatal(saved, err)
	}
	for _, bad := range []string{"--sandbox", "a b", "a;b", "x\n", strings.Repeat("x", 129)} {
		req.Model = bad
		if j, err := Start(req, nil); err == nil {
			j.Cancel()
			t.Fatalf("accepted model %q", bad)
		}
	}
	if ValidateModel("dsh", "unavailable") == nil {
		t.Fatal("headless must not accept an SDK override")
	}
}

func fixture(t *testing.T, engine string, steps ...Step) Request {
	t.Helper()
	if !Available() {
		t.Skip("desktop-only")
	}
	t.Setenv("TEST_NATIVE_RUNNER_FIXTURE", engine)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Request{Name: "test", Engine: engine, Workspace: t.TempDir(), HistoryDir: t.TempDir(), Executable: exe, Steps: steps}
}

func launch(t *testing.T, req Request) (*Job, chan Run) {
	t.Helper()
	events := make(chan Run, 64)
	j, err := Start(req, func(r Run) { events <- r })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(j.Cancel)
	return j, events
}

func until(t *testing.T, events chan Run, match func(Run) bool) Run {
	t.Helper()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for {
		select {
		case r := <-events:
			if match(r) {
				return r
			}
			if !r.Active() {
				t.Fatalf("early termination: %+v", r)
			}
		case <-timer.C:
			t.Fatal("timed out waiting for run event")
		}
	}
}

func final(t *testing.T, j *Job, events chan Run) Run {
	t.Helper()
	r := until(t, events, func(r Run) bool { return !r.Active() })
	select {
	case <-j.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("job did not stop")
	}
	return r
}

func TestSequenceAndPause(t *testing.T) {
	for _, engine := range []string{"codex", "dsh"} {
		t.Run(engine, func(t *testing.T) {
			req := fixture(t, engine, Step{ID: "a", Name: "读", Prompt: "first", Pause: true, DependsOn: []string{"q"}}, Step{ID: "b", Name: "写", Prompt: "second", DependsOn: []string{"a"}})
			req.Inputs = []Input{{ID: "q", Name: "scope", Value: "--input-value"}}
			j, events := launch(t, req)
			req.Steps[1].Prompt = "changed"
			req.Steps[1].DependsOn[0] = "changed"
			req.Inputs[0].Value = "changed"
			waiting := until(t, events, func(r Run) bool { return r.Status == "waiting" })
			if waiting.Steps[1].Status != "pending" || waiting.Index != 0 || waiting.Steps[0].Output != "first answer" {
				t.Fatal(waiting)
			}
			if _, err := os.Stat(filepath.Join(req.Workspace, "first.txt")); err != nil {
				t.Fatal(err)
			}
			records, err := History(req.HistoryDir)
			if err != nil || len(records) != 1 || records[0].Status != "waiting" {
				t.Fatal(records, err)
			}
			j.Continue()
			done := final(t, j, events)
			if done.Status != "finished" || done.Index != 1 || !strings.HasPrefix(done.Steps[1].Output, "second") || !strings.Contains(done.Steps[1].Output, "first answer") || !strings.Contains(done.Steps[1].Output, "--input-value") || strings.Contains(done.Output, "diagnostic") {
				t.Fatal(done)
			}
			if waiting.Steps[1].Status != "pending" {
				t.Fatal("snapshot mutated after delivery")
			}
			records, err = History(req.HistoryDir)
			if err != nil || len(records) != 1 || records[0].Output != done.Output || records[0].Status != "finished" {
				t.Fatal(records, err)
			}
		})
	}
}

func TestBranchIsolationAndJoin(t *testing.T) {
	req := fixture(t, "codex",
		Step{ID: "left", Name: "left", Prompt: "output-L", DependsOn: []string{"a"}},
		Step{ID: "right", Name: "right", Prompt: "output-R", DependsOn: []string{"b"}},
		Step{ID: "both", Name: "join", Prompt: "together", DependsOn: []string{"left", "right"}})
	req.Inputs = []Input{{ID: "a", Name: "scope A", Value: "answer-A"}, {ID: "b", Name: "scope B", Value: "answer-B"}}
	j, events := launch(t, req)
	done := final(t, j, events)
	left, right, join := done.Steps[0].Output, done.Steps[1].Output, done.Steps[2].Output
	if !strings.Contains(left, "answer-A") || strings.Contains(left, "answer-B") || !strings.Contains(right, "answer-B") || strings.Contains(right, "answer-A") || strings.Contains(right, "output-L") {
		t.Fatalf("unexpected sibling context %q, %q", left, right)
	}
	for _, part := range []string{"output-L", "output-R", "answer-A", "answer-B"} {
		if !strings.Contains(join, part) {
			t.Fatal("missing join context", part, join)
		}
	}
}

func TestBoundedJoinKeepsBothBranches(t *testing.T) {
	full := strings.Repeat("中", 40000)
	text := upstream([]Result{{Name: "first", Output: full + "first-end"}, {Name: "last", Output: full + "last-end"}})
	if len(text) > 64<<10 || !utf8.ValidString(text) || !strings.Contains(text, "first-end") || !strings.Contains(text, "last-end") {
		t.Fatal("invalid context or lost a branch", len(text))
	}
}

func TestCancellationAndFailure(t *testing.T) {
	for _, tt := range []struct {
		prompt, status string
		pause          bool
	}{
		{"block", "stopped", false}, {"ask", "stopped", true}, {"fail", "failed", false},
	} {
		t.Run(tt.prompt, func(t *testing.T) {
			req := fixture(t, "codex", Step{Name: "A", Prompt: tt.prompt, Pause: tt.pause}, Step{Name: "B", Prompt: "never"})
			j, events := launch(t, req)
			if tt.status == "stopped" {
				until(t, events, func(r Run) bool {
					if tt.pause {
						return r.Status == "waiting"
					}
					return strings.Contains(r.Output, "started")
				})
				j.Cancel()
				j.Cancel()
			}
			done := final(t, j, events)
			if done.Status != tt.status || done.Steps[1].Status != "pending" {
				t.Fatal(done)
			}
			if tt.status == "failed" && !strings.Contains(done.Error, "diagnostic") {
				t.Fatal(done.Error)
			}
		})
	}
}

func TestInvalidRequests(t *testing.T) {
	if !Available() {
		if _, err := Start(Request{}, nil); err != ErrUnavailable {
			t.Fatal(err)
		}
		return
	}
	req := fixture(t, "codex", Step{Name: "A", Prompt: "first"})
	for _, modify := range []func(*Request){
		func(r *Request) { r.HistoryDir = "" },
		func(r *Request) { r.Workspace = "." },
		func(r *Request) { r.Engine = "other" },
		func(r *Request) { r.Executable = "relative" },
		func(r *Request) { r.Steps = nil },
		func(r *Request) { r.Steps = []Step{{Prompt: "  "}} },
	} {
		bad := req
		modify(&bad)
		if j, err := Start(bad, nil); err == nil {
			j.Cancel()
			t.Fatal("accepted invalid request", bad)
		}
	}
}

func TestAbandonedHistoryAndBoundedOutput(t *testing.T) {
	dir := t.TempDir()
	for i, status := range []string{"finished", "running", "waiting"} {
		r := Run{ID: "run-" + status, Status: status, Started: int64(i), Steps: []Result{{Status: status}}}
		if err := save(dir, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "run-bad.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	records, err := History(dir)
	if err != nil || len(records) != 3 || records[0].ID != "run-waiting" || records[1].Status != "interrupted" || records[2].Status != "finished" {
		t.Fatal(records, err)
	}
	c := capture{limit: 8}
	c.Write([]byte("中文中文"))
	c.Write([]byte("末"))
	if !utf8.ValidString(c.text()) || !strings.HasPrefix(c.text(), clipped) || !strings.HasSuffix(c.text(), "末") || c.buf.Len() > 8 {
		t.Fatal(c.text())
	}
}
