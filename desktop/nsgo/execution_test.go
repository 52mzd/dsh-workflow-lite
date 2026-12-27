package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestWorkflowClient(t *testing.T) {
	for _, tt := range []struct{ document, want string }{
		{`{}`, "codex"},
		{`{"settings":{"model":{"provider":"dsh","model":"dsh"}}}`, "dsh"},
		{`{"nodes":[{"type":"wfInput"}]}`, ""},
		{`{"settings":{"permission":"custom"}}`, ""},
		{`{"settings":{"preset":"custom"}}`, ""},
		{`{"settings":{"model":{"provider":"dsh","model":"other"}}}`, ""},
		{`{"settings":{"model":{"provider":"other","model":"other"}}}`, ""},
		{`{"settings":{"model":{"provider":"codex","model":"codex","effort":"extra"}}}`, ""},
	} {
		var g graph
		if err := json.Unmarshal([]byte(tt.document), &g.document); err != nil {
			t.Fatal(err)
		}
		got, err := g.launchHost("codex")
		if got != tt.want || (tt.want == "") != (err != nil) || err != nil && !strings.Contains(err.Error(), "完整画布") {
			t.Errorf("document %s: got %q, %v", tt.document, got, err)
		}
	}
}

func recordedClient(t *testing.T) (client, func(string, string, string) map[string]any) {
	t.Helper()
	h := &host{out: make(chan any, 8), pending: make(map[uint64]reply)}
	t.Cleanup(func() {
		if len(h.pending) > 0 {
			t.Error("unanswered host request")
		}
	})
	return client{h}, func(cmd, result, problem string) map[string]any {
		t.Helper()
		if len(h.out) == 0 {
			t.Fatalf("missing host request %s", cmd)
		}
		req := (<-h.out).(hostRequest)
		var args map[string]any
		if req.Cmd != cmd || json.Unmarshal(req.Args, &args) != nil {
			t.Fatalf("wanted %s, got %s %s", cmd, req.Cmd, req.Args)
		}
		h.receive(hostMessage{ID: req.ID, Result: json.RawMessage(result), Error: problem})
		return args
	}
}

func TestRejectChangedWorkflowBeforeLaunch(t *testing.T) {
	api, reply := recordedClient(t)
	var problem error
	api.launch("/a", &graph{Name: "review", Hash: "old"}, "codex", func(id string, err error) { problem = err })
	reply("workflow_request", `{"ok":true,"value":{"name":"review","hash":"new","document":{"nodes":[],"edges":[]}}}`, "")
	if problem == nil || !strings.Contains(problem.Error(), "已更改") {
		t.Fatalf("expected conflict, got %v", problem)
	}
}

func TestRejectedPlanRemovesNewInstance(t *testing.T) {
	api, reply := recordedClient(t)
	var problem error
	api.dispatchRun("/a", "review", "dsh", "instance-A", "compiled", func(id string, err error) { problem = err })
	request := reply("start_run", "", "workspace busy")
	plan := request["plan"].(map[string]any)
	stage := plan["stages"].([]any)[0].(map[string]any)
	if plan["instance"] != "instance-A" || stage["host"] != "dsh" || stage["prompt"] != "compiled" || stage["role"] != "implement" || plan["auto"] != false {
		t.Fatal(plan)
	}
	deletion := reply("workflow_request", `{"ok":true}`, "")
	rpc := deletion["request"].(map[string]any)
	args := rpc["args"].(map[string]any)
	if deletion["root"] != "/a" || rpc["target"] != "run/delete" || args["id"] != "instance-A" || args["withState"] != true || problem == nil || problem.Error() != "workspace busy" {
		t.Fatal(deletion, problem)
	}
}

func TestAcceptedPlanWithoutIDKeepsInstance(t *testing.T) {
	api, reply := recordedClient(t)
	var problem error
	api.dispatchRun("/a", "review", "dsh", "instance-A", "compiled", func(id string, err error) { problem = err })
	reply("start_run", `{}`, "")
	if problem == nil || !strings.Contains(problem.Error(), "运行记录") {
		t.Fatalf("expected a warning to check the run monitor, got %v", problem)
	}
}

func TestNativeRunSummary(t *testing.T) {
	api, reply := recordedClient(t)
	live := `[3,[
		{"id":"active","status":"waiting","started":90,"plan":{"root":"/a","name":"flow","instance":"X","stages":[{"host":"codex"},{"host":"dsh"}]},
		"index":1,"outputs":[{},{"text":"output","activities":["first","last"],"inputWarning":"warning"}],
		"question":{"kind":"input","id":"k","items":[{"question":"Which?"}]}},
		{"id":"other","plan":{"root":"/b"}}
	]]`
	var records []nativeRun
	got := func(_ uint64, rows []nativeRun, err error) {
		if err != nil {
			t.Fatal(err)
		}
		records = rows
	}
	revision := uint64(3)
	api.runs("/a", &revision, got)
	reply("live_runs", live, "")
	if len(records) != 1 || records[0].ID != "active" {
		t.Fatal(records)
	}
	revision = 2 // a job finished between polls
	api.runs("/a", &revision, got)
	reply("live_runs", live, "")
	reply("run_history", `[
		{"id":"active","status":"interrupted","plan":{"root":"/a"}},
		{"id":"older","started":5,"status":"finished","plan":{"root":"/a"},"instanceStatus":"failed"},
		{"id":"recent","started":12,"status":"stopped","plan":{"root":"/a"}}
	]`, "")
	if len(records) != 3 || records[1].ID != "recent" || records[2].statusLabel() != "执行失败" {
		t.Fatal(records)
	}
	r := records[0]
	if !r.active() || r.Host != "dsh" || r.Instance != "X" || r.Activity != "last" || r.Text != "output" || r.Warning != "warning" || r.Question == nil || !strings.Contains(r.Question.Message, "Which?") || !strings.Contains(r.Question.Message, "完整画布") {
		t.Fatal(r)
	}
	api.stop(r.ID, func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	})
	if req := reply("stop_run", "null", ""); req["id"] != r.ID {
		t.Fatal(req)
	}
}

// Use only a private HOME, a temporary project and the existing deterministic
// stdio fixture. Never launch an installed Codex or DSH binary during tests.
func workflowFixture(t *testing.T) (client, string, func()) {
	t.Helper()
	if testing.Short() || runtime.GOOS == "windows" {
		t.Skip("requires the desktop Unix host")
	}
	resources, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(resources, "src-tauri", "target", "nsgo", "debug", "workflow-lite")
	for _, p := range []string{binary, filepath.Join(resources, "runtime", "workflow.mjs")} {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			t.Skip("build the NSGo host and workflow service for integration tests")
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, "project")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(filepath.Join(resources, "src-tauri", "src", "engine", "fixtures", "client.cjs"))
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(home, "client.cjs")
	if err := os.WriteFile(program, fixture, 0700); err != nil {
		t.Fatal(err)
	}
	prefs, err := json.Marshal(map[string]any{"tools": map[string]string{"node": node, "dsh": program, "codex": program}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "preferences.json"), prefs, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, home, resources, home, root)
	cmd.Env = []string{"HOME=" + home, "PATH=" + filepath.Dir(node) + ":/usr/bin:/bin", "TMPDIR=" + home}
	queue := make(chan func(), 16)
	h, err := startHost(cmd, func(f func()) { queue <- f }, func(req dialogRequest, reply func(any, error)) { t.Fatalf("unexpected dialog: %s", req.Kind) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.close)
	drain := func() {
		t.Helper()
		for len(h.pending) > 0 {
			select {
			case f := <-queue:
				f()
			case <-time.After(12 * time.Second):
				t.Fatal("host request timed out")
			}
		}
	}
	api := client{h}
	var settings struct{ Tools map[string]string }
	api.call("preferences", nil, &settings, func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	})
	drain()
	if settings.Tools["dsh"] != program || settings.Tools["codex"] != program {
		t.Fatal("fixture not selected, refusing to launch")
	}
	return api, root, drain
}

func TestNativeWorkflowWithOfflineClient(t *testing.T) {
	for _, tt := range []struct{ name, selected, wantHost, wantStatus string }{
		{"approve", "codex", "codex", "finished"},
		{"decline", "dsh", "dsh", "finished"},
		{"override-and-stop", "codex", "dsh", "stopped"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api, root, drain := workflowFixture(t)
			check := func(err error) {
				if err != nil {
					t.Fatal(err)
				}
			}
			var g *graph
			api.createGraph(root, "离线验收", func(created *graph, err error) { check(err); g = created })
			drain()
			check(g.Append("步骤", "offline-only-marker"))
			if tt.selected != tt.wantHost {
				g.document["settings"] = map[string]any{
					"model": map[string]string{"provider": tt.wantHost, "model": tt.wantHost},
				}
			}
			api.saveGraph(root, g, check)
			drain()
			var id string
			api.launch(root, g, tt.selected, func(run string, err error) { check(err); id = run })
			drain()
			if id == "" {
				t.Fatal("missing run ID")
			}
			answered := false
			for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
				var rows []nativeRun
				api.runs(root, nil, func(_ uint64, records []nativeRun, err error) { check(err); rows = records })
				drain()
				if len(rows) != 1 || rows[0].ID != id || rows[0].Host != tt.wantHost || rows[0].Instance == "" {
					t.Fatal(rows)
				}
				run := rows[0]
				if run.Question != nil && !answered {
					if run.Question.Kind != "approval" {
						t.Fatal(run.Question)
					}
					if tt.wantStatus == "stopped" {
						api.stop(id, check)
					} else {
						api.answer(id, run.Question.ID, tt.wantHost == "codex", check)
					}
					drain()
					answered = true
				}
				if !run.active() {
					if !answered || run.Status != tt.wantStatus || run.Text != "hello" {
						t.Fatalf("%+v", run)
					}
					sent, err := os.ReadFile(filepath.Join(root, "sent"))
					check(err)
					if !strings.Contains(string(sent), "offline-only-marker") {
						t.Fatalf("missing workflow step in compiled prompt: %s", sent)
					}
					return
				}
			}
			t.Fatal("offline client did not finish")
		})
	}
}
