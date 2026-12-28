//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner/testclient"
	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
)

type goalFixture struct {
	ws  *workspace
	cli string
	ref string
	t   *testing.T
}

func (g goalFixture) run(binary string, args ...string) []byte {
	g.t.Helper()
	cmd := exec.CommandContext(g.t.Context(), binary, args...)
	cmd.Dir = g.ws.path
	var diag bytes.Buffer
	cmd.Stderr = &diag
	b, err := cmd.Output()
	if err != nil {
		g.t.Fatalf("%s: %v %s", args[0], err, diag.String())
	}
	return b
}

func (g goalFixture) spec(key string, args ...string) []byte {
	g.t.Helper()
	return g.run(g.cli, append(args, "--json", "--context-key", key)...)
}

func (g goalFixture) create(slug string, more ...string) string {
	g.t.Helper()
	args := []string{"task", "create", slug, "--slug", slug, "--description", "Check delivery", "--base-branch", "main", "--no-start"}
	var created struct{ TaskRef string }
	if err := json.Unmarshal(g.spec("pi_fixture", append(args, more...)...), &created); err != nil || created.TaskRef == "" {
		g.t.Fatal(err)
	}
	return created.TaskRef
}

func (g goalFixture) request(ref string) goalRequest {
	g.t.Helper()
	rows, err := g.ws.entries()
	if err != nil {
		g.t.Fatal(err)
	}
	for _, entry := range rows {
		if entry.Ref == ref && !entry.Archived {
			return goalRequest{Root: g.ws.path, Task: entry.ID, Generation: entry.Generation, Op: "facts"}
		}
	}
	g.t.Fatal("missing active task", ref)
	return goalRequest{}
}

func newGoalFixture(t *testing.T) goalFixture {
	t.Helper()
	panelDir := os.Getenv("WL_TEST_ENHANCED_PANEL")
	if panelDir == "" {
		t.Skip("set WL_TEST_ENHANCED_PANEL to the staged enhanced panel")
	}
	if !filepath.IsAbs(panelDir) {
		t.Fatal("expected absolute staged panel")
	}
	testclient.Isolate(t)
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("DSH_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("SPECRUNE_NO_UPDATE", "1")
	root := filepath.Join(t.TempDir(), "工作台 fixture")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	ws, err := openWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	ws.tools = &studioTools{kit: hostkit.New(panelDir, t.TempDir()), node: node}
	p, err := ws.taskProgram(t.Context())
	if err != nil || !p.bundled {
		t.Fatal("expected verified CLI", err)
	}
	g := goalFixture{ws: ws, t: t, cli: p.exe}
	g.run("git", "init", "-q", "-b", "trial")
	g.spec("pi_fixture", "init", "--developer", "fixture", "--tracker", "local")
	g.ref = g.create("demo")
	bindingFile(t, filepath.Join(ws.path, g.ref, "prd.md"), "# 交付\n\n## 验收标准\n- [ ] 交付 result.txt 并写入检查结果。\n")
	g.spec("pi_fixture", "task", "set-decompose", g.ref, "Single delivery")
	for _, role := range []string{"implement", "check"} {
		g.spec("pi_fixture", "task", "add-context", g.ref, role, ".specrune/spec/backend/index.md", "Fixture")
	}
	bindingFile(t, filepath.Join(ws.path, "check.mjs"), `import { writeFileSync } from 'node:fs'; writeFileSync('unexpected-run','1')`)
	g.run("git", "add", "--", "check.mjs")
	g.run("git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.org", "commit", "-qm", "fixture")
	return g
}

func (g goalFixture) bindHosts() {
	t := g.t
	now := time.Now().UnixMilli()
	root := g.ws.path
	bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/original.jsonl"),
		fmt.Sprintf(`{"type":"session_meta","payload":{"id":"original","cwd":%q}}`+"\n", root))
	bindingFile(t, filepath.Join(os.Getenv("DSH_HOME"), "sessions", evidence.DSHProjectKey(root), "session-worker/session.v4.jsonl"),
		fmt.Sprintf(`{"type":"session","id":"session-worker","cwd":%q}`+"\n", root))
	pi, oc := "9977c5e3-6a21-4d98-8d58-349b19442bba", "ses_abcdef0123456789ABCDEF"
	resumeStore(t, root, "pi", pi, now-2000)(now - 1000)
	resumeStore(t, root, "opencode", oc, now-2000)(now - 1000)
	for _, key := range []string{"codex_original", "dsh_worker", "pi_" + pi, "opencode_" + oc, "pi_missing"} {
		g.spec(key, "task", "start", g.ref)
	}
}

func testGoalPlan(repairs int) *sharedgoal.Plan {
	return &sharedgoal.Plan{Files: []string{"result.txt"}, Read: []string{"check.mjs"}, Tests: []string{}, Verify: `["node","check.mjs"]`, Repairs: &repairs}
}

func (g goalFixture) query(r goalRequest) goalReply {
	g.t.Helper()
	raw, _ := json.Marshal(r)
	in, err := g.ws.decodeGoal(raw)
	if err != nil {
		g.t.Fatal(err)
	}
	n, s := g.ws.goals.begin(in, func() {})
	reply, err := g.ws.goalQuery(g.t.Context(), in, s)
	if err != nil || !g.ws.goals.publish(n, in, reply) {
		g.t.Fatalf("%s %s: %v", r.Op, s.target.Host, err)
	}
	b, err := json.Marshal(reply.view)
	if err != nil {
		g.t.Fatal(err)
	}
	for _, private := range []string{"pi_missing", "9977c5e3", "ses_abcdef", "dsh_worker", "codex_original", "session-worker", "check.mjs\\\"", "contextKey", "\"scope\"", "initial", "\"operation\"", "\"run\"", "\"revision\"", g.ws.path} {
		if bytes.Contains(b, []byte(private)) {
			g.t.Fatalf("private data in %s", r.Op)
		}
	}
	return reply
}

func TestSharedGoalFourDrivers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("manual platform")
	}
	g := newGoalFixture(t)
	g.bindHosts()
	t.Setenv("SPECRUNE_BIN_APP", "/nonexistent")
	t.Setenv("SPECRUNE_CONTEXT_ID", "pi_unrelated")
	t.Setenv("NODE_OPTIONS", "--invalid-option")
	r := g.request(g.ref)
	reply := g.query(r)
	f := reply.view.(taskFacts)
	if !f.Valid || f.Unavailable != "" || f.Block != "" || len(f.Sessions) != 4 {
		t.Fatalf("want four real sessions, got %+v", f)
	}
	for i, c := range f.Sessions {
		r.Op, r.Session, r.Plan = "status", c.ID, nil
		if s := g.query(r).snapshot.status; s == nil || s.Reason != "idle" {
			t.Fatal("not idle before preview")
		}
		r.Op, r.Plan = "preview", testGoalPlan(i%3)
		if i == 3 {
			r.Plan.Commit = true
			r.Plan.Finish = true
			r.Plan.Archive = true
		}
		preview := g.query(r)
		data, _ := json.Marshal(preview.view)
		var view sharedgoal.Preview
		if err := json.Unmarshal(data, &view); err != nil || view.Rounds != i%3+1 || view.Criteria != 1 || strings.Join(view.Deliverables["AC1"], "") != "result.txt" ||
			(i == 3) != (view.Endpoint == "archive") || len(view.Materials) == 0 {
			t.Fatalf("preview %s: %s", c.Host, data)
		}
		r.Op, r.Plan = "status", nil
		if s := g.query(r).snapshot.status; s == nil || s.Reason != "idle" {
			t.Fatal("preview occupied a run")
		}
		r.Op = "current"
		if g.query(r).view != true {
			t.Fatal("stale owner")
		}
	}
	if _, err := os.Stat(filepath.Join(g.ws.path, "unexpected-run")); !os.IsNotExist(err) {
		t.Fatal("preview ran verification")
	}
	other := g.create("other")
	g.spec("pi_fixture", "task", "set-decompose", other, "Second independent fixture")
	for _, role := range []string{"implement", "check"} {
		g.spec("pi_fixture", "task", "add-context", other, role, ".specrune/spec/backend/index.md", "Fixture")
	}
	s := reply.choices[r.Session]
	g.spec(s.target.Key, "task", "start", other)
	if g.query(r).view != false {
		t.Fatal("old choice survived rebind")
	}
	r.Op = "status"
	if _, err := g.ws.goalQuery(t.Context(), r, s); err == nil {
		t.Fatal("status accepted stale binding")
	}
}

func TestSharedGoalCompletedStatusOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("manual platform")
	}
	g := newGoalFixture(t)
	g.bindHosts()
	g.spec("codex_original", "task", "finish")
	r := g.request(g.ref)
	reply := g.query(r)
	f := reply.view.(taskFacts)
	if f.Unavailable != "" || f.Block == "" || len(f.Sessions) != 4 {
		t.Fatalf("completed task should offer status only for four bound sessions: %+v", f)
	}
	if rows, err := g.ws.boundSessions(); err != nil || len(rows) != 0 {
		t.Fatal("completed task offered for relay", rows, err)
	}
	if _, err := g.ws.relayTask(r.Task, r.Generation); err == nil {
		t.Fatal("completed task accepted for relay")
	}
	for _, c := range f.Sessions {
		s := reply.choices[c.ID]
		r.Op, r.Session, r.Plan = "status", c.ID, nil
		if status := g.query(r).snapshot.status; status == nil || status.Reason != "idle" {
			t.Fatal("task completion was mistaken for a completed Goal", c.Host)
		}
		r.Op, r.Plan = "preview", testGoalPlan(0)
		if _, err := g.ws.goalQuery(t.Context(), r, s); err == nil || err.Error() != f.Block {
			t.Fatal("completed task should reject preview before the driver", c.Host, err)
		}
		if err := g.ws.verifyExternal(s.task.entry, c.Host, s.session); err == nil {
			t.Fatal("status choice granted control", c.Host)
		}
		if rows := follow.NewObservedFeed(nil).LiveBindings(g.ws.path, []string{s.target.Key}); len(rows) != 0 {
			t.Fatal("completed task selected for live preview", c.Host)
		}
	}
	// Keep the real CLI and ownership checks. Only substitute the driver's
	// status output so no actual run or private checkpoint is needed.
	g.ws.tools.node = filepath.Join(t.TempDir(), "status-fixture")
	if err := os.WriteFile(g.ws.tools.node, []byte(`#!/usr/bin/env node
if (process.argv[3] !== "status") process.exit(1)
process.stdout.write(process.env.TEST_GOAL_STATUS)
`), 0700); err != nil {
		t.Fatal(err)
	}
	r.Op, r.Plan = "status", nil
	const run = `{"run":"fixture-run","revision":8,"round":1,`
	for _, sample := range []struct{ body, next, completed, recovery string }{
		{`"reason":"done","next":"done","completed":"finish"}`, "done", "finish", ""},
		{`"reason":"active","next":"archive","step":"3.4","completed":"finish","recovery":"resume"}`, "archive", "finish", "resume"},
		{`"reason":"active","next":"finish","step":"3.4","pending":"finish","operation":"0123456789abcdef0123456789abcdef","recovery":"reconcile"}`, "finish", "", "reconcile"},
	} {
		t.Setenv("TEST_GOAL_STATUS", run+sample.body)
		s := g.query(r).snapshot.status
		if s == nil || s.Next != sample.next || s.Completed != sample.completed || s.Recovery != sample.recovery {
			t.Fatalf("unexpected finish status: %+v", s)
		}
	}
	g.spec("codex_original", "task", "archive", g.ref, "--no-commit")
	r.Op, r.Plan = "current", nil
	if g.query(r).view != false {
		t.Fatal("status choice survived archive")
	}
}

func TestSharedGoalDependencies(t *testing.T) {
	g := newGoalFixture(t)
	first := g.create("first", "--parent", g.ref)
	next := g.create("second", "--parent", g.ref, "--depends-on", first)
	get := func(ref string) taskFacts { return g.query(g.request(ref)).view.(taskFacts) }
	a, b := get(g.ref), get(next)
	if !b.Valid || b.Parent == nil || a.Children == nil || len(a.Children.Blocked) != 1 ||
		len(b.Parent.Blocked) != 1 || strings.Join(b.Parent.Blocked[0].WaitingOn, "") != filepath.Base(first) || b.Unavailable == "" {
		t.Fatalf("valid dependent must wait: %+v %+v", a, b)
	}
	g.spec("pi_fixture", "task", "archive", first, "--no-commit")
	a, b = get(g.ref), get(next)
	if !b.Valid || b.Parent == nil || len(b.Parent.Warnings) != 0 || len(b.Parent.Ready) != 1 ||
		b.Parent.Ready[0].Ref != filepath.Base(next) || b.Parent.Ready[0].Status != "planning" || len(a.Children.Blocked) != 0 ||
		len(b.Sessions) != 0 {
		t.Fatalf("archived dependency: %+v %+v", a, b)
	}
	bindingFile(t, filepath.Join(g.ws.path, ".specrune/workflow.md"), "# Broken\n")
	if f := get(next); f.Valid || len(f.Problems) == 0 {
		t.Fatal("CLI validation failures must be visible")
	}
}
