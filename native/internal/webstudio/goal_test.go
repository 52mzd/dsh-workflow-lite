//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
)

func TestSharedGoalScopeAndFallback(t *testing.T) {
	ws, e := bindingProject(t)
	dir := t.TempDir()
	fixtureClient(t, dir, "specrune")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ws.tools = &studioTools{kit: hostkit.New(t.TempDir(), t.TempDir())}
	r := goalRequest{Root: ws.path, Task: e.ID, Generation: e.Generation, Op: "facts"}
	rt := func(r goalRequest) error {
		b, _ := json.Marshal(r)
		_, err := ws.decodeGoal(b)
		return err
	}
	if err := rt(r); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*goalRequest){
		func(x *goalRequest) { x.Root = t.TempDir() },
		func(x *goalRequest) { x.Task = "../demo" },
		func(x *goalRequest) { x.Generation = "" },
		func(x *goalRequest) { x.Session = "pi_fixture" },
		func(x *goalRequest) { x.Op = "run" },
		func(x *goalRequest) { x.Op = "preview"; x.Session = "codex_fixture" },
		func(x *goalRequest) { x.Plan = testGoalPlan(2); x.Op = "status"; x.Session = "1" },
	} {
		bad := r
		edit(&bad)
		if rt(bad) == nil {
			t.Fatalf("accepted malformed request %+v", bad)
		}
	}
	data, _ := json.Marshal(r)
	for _, field := range []string{`"contextKey":"other"`, `"executable":"/outside"`, `"op":"status"`, `"run":"unauthorized"`} {
		raw := append(append([]byte{}, data[:len(data)-1]...), []byte(","+field+"}")...)
		if _, err := ws.decodeGoal(raw); err == nil {
			t.Fatalf("accepted %s", field)
		}
	}
	call := func() (goalReply, error) { return ws.goalQuery(t.Context(), r, goalSession{}) }
	reply, err := call()
	if err != nil {
		t.Fatal(err)
	}
	if f := reply.view.(taskFacts); !f.Valid || f.Unavailable == "" || len(f.Sessions) != 0 || f.Problems == nil {
		t.Fatal("legacy build should retain task checks without Goal", f)
	}
	for _, invalid := range []string{`{}`, `{"ok":true}`, `{"ok":true,"problems":["conflict"]}`, `{"ok":true,"ok":false}`, `not-json`, `{"ok":false,"problems":["wrong exit"]}`} {
		t.Setenv("TEST_VALIDATION", invalid)
		if _, err := call(); !errors.Is(err, errTaskQuery) {
			t.Fatal("accepted invalid check", invalid, err)
		}
	}
	t.Setenv("TEST_VALIDATION", `{"ok":true,"problems":null}`)
	t.Setenv("TEST_INVALID", "yes")
	if _, err := call(); !errors.Is(err, errTaskQuery) {
		t.Fatal("trusted output despite failing status", err)
	}
	t.Setenv("TEST_VALIDATION", `{"ok":false,"problems":["bad manifest",".runtime/sessions/hidden"]}`)
	reply, err = call()
	if err != nil {
		t.Fatal(err)
	}
	f := reply.view.(taskFacts)
	if f.Valid || len(f.Problems) != 2 || f.Problems[0] != "bad manifest" || strings.Contains(f.Problems[1], "hidden") {
		t.Fatal(f)
	}
	r.Op, r.Session = "status", "forged"
	if _, err := call(); !errors.Is(err, errBinding) {
		t.Fatal("arbitrary selector", err)
	}
	r.Op, r.Session = "facts", ""
	bindingFile(t, filepath.Join(ws.path, ".specrune-disabled"), "")
	if _, err := call(); err == nil {
		t.Fatal("disabled project")
	}
}

func TestSharedGoalSelectionLifetime(t *testing.T) {
	ws, e := bindingProject(t)
	task, err := ws.goalTask(e.ID, e.Generation)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Open(filepath.Join(ws.path, e.Ref))
	if err != nil {
		t.Fatal(err)
	}
	taskID := evidence.WorkflowDirectoryID(dir)
	dir.Close()
	key := "codex_original"
	write := func(binding string) {
		bindingFile(t, filepath.Join(ws.path, ".specrune/.runtime/sessions", key+".json"),
			fmt.Sprintf(`{"current_task":%q,"platform":"codex","workflow_task_hash":%q,"context_key_hash":%q,"workflow_binding_id":%q}`,
				e.Ref, taskID, evidence.WorkflowHash(key), binding))
	}
	id := evidence.WorkflowHash("first")
	write(id)
	s := goalSession{task: task, target: sharedgoal.Target{Root: ws.path, Task: e.Ref, Host: "codex", Key: key}, session: "original", binding: id}
	r := goalRequest{Root: ws.path, Task: e.ID, Generation: e.Generation, Op: "current", Session: "choice"}
	if !s.current(ws, r) {
		t.Fatal("fixture identity")
	}
	if ws.program != nil {
		t.Fatal("current check selected an executable")
	}
	write(evidence.WorkflowHash("second"))
	if s.current(ws, r) {
		t.Fatal("same-name rebind inherited original observation")
	}
	write("")
	if s.current(ws, r) {
		t.Fatal("legacy pointer")
	}
	write(id)
	before := filepath.Join(ws.path, ".specrune/tasks/old")
	if err := os.Rename(filepath.Join(ws.path, e.Ref), before); err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(ws.path, e.Ref, "task.json"), bindingTask)
	if s.current(ws, r) {
		t.Fatal("recreated task")
	}
}

func TestSharedGoalLateReply(t *testing.T) {
	var q goalQueries
	r := goalRequest{Op: "facts"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	seq, _ := q.begin(r, cancel)
	fresh, _ := q.begin(r, func() {})
	old := goalReply{choices: map[string]goalSession{"stale": {}}, snapshot: &goalSnapshot{stamp: "stale"}}
	if ctx.Err() == nil || !q.publish(fresh, r, goalReply{}) || q.publish(seq, r, old) || q.last != nil || q.choices != nil {
		t.Fatal("late response was published")
	}
}
