//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner/testclient"
	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
)

// Malformed requests are rejected before any program, file picker, alert,
// terminal, or external client can be invoked.
func TestSharedGoalActionBoundary(t *testing.T) {
	ws, e := bindingProject(t)
	owner := goalSession{task: goalTask{entry: e}, binding: "bound", session: "original",
		target: sharedgoal.Target{Root: ws.path, Task: e.Ref, Host: "codex", Key: "codex_original"}}
	h := goalHandle{ws.path, e.ID, e.Generation, "choice", "seen"}
	a := goalAction{goalHandle: h, Op: "copy"}
	snap := &goalSnapshot{stamp: h.Stamp, session: h.Session, owner: owner, plan: testGoalPlan(0)}
	q := &ws.goals
	q.choices = map[string]goalSession{h.Session: owner}
	q.last = snap
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.decodeGoalAction(raw); runtime.GOOS == "windows" {
		if err == nil {
			t.Fatal("manual platform accepted action")
		}
		return
	} else if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	for k, v := range map[string]any{
		"root": "elsewhere", "task": "elsewhere", "generation": "2", "session": "other", "stamp": "previous",
		"run": "private", "revision": 1, "host": "opencode", "path": "executable", "plan": testGoalPlan(2),
		"op": "cancel", "resume": map[string]any{}, "command": "arbitrary", "contextKey": "codex_original",
	} {
		fields = nil
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		fields[k] = v
		altered, _ := json.Marshal(fields)
		if _, _, err := ws.decodeGoalAction(altered); err == nil {
			t.Fatal("accepted", k)
		}
	}
	duplicates := strings.Replace(string(raw), `"op":`, `"op":"open","op":`, 1)
	if _, _, err := ws.decodeGoalAction([]byte(duplicates)); err == nil {
		t.Fatal("duplicate op")
	}
	for _, method := range []string{"preview", "run", "resume", "shell"} {
		a.Op = method
		data, _ := json.Marshal(a)
		if _, _, err := ws.decodeGoalAction(data); err == nil {
			t.Fatal("unexpected operation", method)
		}
	}
	if ws.program != nil {
		t.Fatal("selected program while decoding input")
	}
	ticket := &fakeGoalTicket{}
	a.Op = "copy"
	job := &goalHandoff{snapshot: snap, action: a, ticket: ticket}
	if !q.offer(job) {
		t.Fatal("failed to install ticket")
	}
	// A current check is observation only. An actual requery supersedes a prior command.
	q.begin(goalRequest{Op: "current", Session: h.Session}, func() {})
	if ticket.closed {
		t.Fatal("poll revoked ticket")
	}
	q.begin(goalRequest{Op: "status", Session: h.Session}, func() {})
	if !ticket.closed || q.claim(job) {
		t.Fatal("pending ticket survived query")
	}
}

func TestSharedGoalClientEligibility(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("manual platform")
	}
	testclient.Isolate(t)
	root, bin := t.TempDir(), t.TempDir()
	selected := fixtureClient(t, bin, "codex")
	valid := clientInfo{Host: "codex", Path: selected, Available: true}
	if _, err := resolveGoalClient(root, "codex", valid); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "codex", fixtureClient(t, bin, "different-name"), fixtureClient(t, root, "codex")} {
		c := valid
		c.Path = path
		if _, err := resolveGoalClient(root, "codex", c); !errors.Is(err, errGoalClient) {
			t.Fatal("client path accepted", path)
		}
	}
	if _, err := resolveGoalClient(root, "pi", valid); err == nil {
		t.Fatal("different host accepted")
	}
}

func TestSharedGoalActionUncertainStop(t *testing.T) {
	g, r, choices := goalActionsFixture(t)
	log := g.control(goalActive)
	h := g.transfer(r, choices[0], nil, &sharedgoal.Resume{})
	a := h.action
	a.Op = "cancel"
	a.Resume = nil
	t.Setenv("WL_STOP", goalUnknown)
	if result, err := g.ws.stopGoal(t.Context(), a, h.snapshot, false); err == nil || result.Message != "" || strings.Contains(err.Error(), "another-run") {
		t.Fatal("unconfirmed stop was reported", err)
	}
	if _, err := g.ws.stopGoal(t.Context(), a, h.snapshot, false); !errors.Is(err, errGoalChanged) {
		t.Fatal("repeated unknown outcome", err)
	}
	if b, err := os.ReadFile(log); err != nil || string(b) != "cancel\n" {
		t.Fatal("cancel sent more than once")
	}
}

func TestSharedGoalCompletedRecovery(t *testing.T) {
	g, _, _ := goalActionsFixture(t)
	g.spec("codex_original", "task", "finish")
	r := g.request(g.ref)
	facts := g.query(r).view.(taskFacts)
	if len(facts.Sessions) == 0 || facts.Block == "" {
		t.Fatal("completed leaf should block new previews")
	}
	c := facts.Sessions[0]
	const common = `{"run":"fixture-run","revision":7,"reason":"active","round":1,"rounds":2,"requiredFlags":[],`
	for _, state := range []string{
		common + `"next":"archive","step":"3.4","completed":"finish","recovery":"resume"}`,
		common + `"next":"finish","step":"3.4","pending":"finish","operation":"0123456789abcdef0123456789abcdef","recovery":"reconcile"}`,
	} {
		g.control(state)
		h := g.transfer(r, c, nil, &sharedgoal.Resume{})
		cmd, err := g.ws.prepareGoal(t.Context(), h.snapshot, h.action)
		if err != nil || cmd.args[0] != "resume" {
			t.Fatal("closing handoff lost", err)
		}
	}
	g.control(goalActive)
	r.Op, r.Session = "status", c.ID
	bad := g.query(r).snapshot
	if _, err := bad.args(goalAction{Op: "copy", Resume: &sharedgoal.Resume{}}); !errors.Is(err, errGoalChanged) {
		t.Fatal("restarted earlier operation", err)
	}
}

func TestSharedGoalMaterialRead(t *testing.T) {
	root := t.TempDir()
	const ref = ".specrune/tasks/test"
	for _, name := range []string{".specrune/workflow.md", ref + "/task.json", ref + "/implement.jsonl", ref + "/check.jsonl", ref + "/prd.md"} {
		bindingFile(t, filepath.Join(root, name), "fixture")
	}
	read := func() ([32]byte, error) { return goalMaterials(t.Context(), root, ref, []string{ref + "/prd.md"}) }
	before, err := read()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, ref, "check.jsonl")
	bindingFile(t, p, "changed reason")
	after, err := read()
	if err != nil || before == after {
		t.Fatal("material manifest change missed", err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if _, err := read(); err == nil {
		t.Fatal("missing material")
	}
}
