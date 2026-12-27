//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func resultItem(t *testing.T, ms int64, item map[string]any) string {
	t.Helper()
	row := map[string]any{"type": "event_msg", "timestamp": time.UnixMilli(ms).UTC().Format(time.RFC3339Nano), "payload": map[string]any{"type": "item_completed", "item": item}}
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

func TestCodexPendingSpawnIsNotEvidence(t *testing.T) {
	q := workspace(t, "codex", "ack")
	path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/ack.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"ack","cwd":%q}}`+"\n", q.Root)
	const turn = `{"type":"event_msg","payload":{"type":"task_started"}}` + "\n"
	const done = `{"type":"event_msg","payload":{"type":"task_complete"}}` + "\n"
	spawn := func(ms int64, id, role string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","namespace":"multi_agent_v1","call_id":%q,"arguments":{"agent_type":%q}}}`+"\n",
			time.UnixMilli(ms).UTC().Format(time.RFC3339Nano), id, role)
	}
	result := func(ms int64, id, status string) string {
		return resultItem(t, ms, map[string]any{"type": "CollabAgentToolCall", "id": id, "tool": "spawn_agent", "status": status})
	}
	const impl, check = "specrune_implement", "specrune_check"
	first := Event{At: 1100, Via: "main", Tool: impl}
	r := New()
	poll := func(lines string, want ...Event) {
		t.Helper()
		appendBytes(t, path, []byte(lines))
		for _, reader := range []*Reader{r, New()} {
			if got := reader.Read(q); !slices.Equal(got.Events, want) {
				t.Fatalf("observed %+v, want only confirmed dispatches %+v", got.Events, want)
			}
		}
	}
	poll(header+turn+spawn(1100, "init", impl)+result(1150, "init", "completed")+spawn(1200, "review", check), first)
	poll(result(1300, "review", "failed")+spawn(1400, "check", check)+spawn(1500, "fix", impl), first)
	poll(result(1600, "fix", "completed"), first)
	confirmed := []Event{first, {At: 1400, Via: "main", Tool: check}, {At: 1500, Via: "main", Tool: impl}}
	poll(result(1700, "check", "completed"), confirmed...)
	poll(spawn(1800, "denied", check)+result(1900, "denied", "denied")+spawn(2000, "cancel", impl)+result(2100, "cancel", "cancelled")+done, confirmed...)
	poll(turn+spawn(2200, "unknown", check)+done, confirmed...)
}

func TestCodexCollaborationReceipts(t *testing.T) {
	q := workspace(t, "codex", "desktop")
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/desktop.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"desktop","cwd":%q}}`+"\n", q.Root)
	const turn = `{"type":"event_msg","payload":{"type":"task_started"}}` + "\n"
	const done = `{"type":"event_msg","payload":{"type":"task_complete"}}` + "\n"
	const impl, check = "specrune_implement", "specrune_check"
	const success = `{"task_name":"/root/review_session_auto"}`
	spawn := func(ms int64, id, role string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","namespace":"collaboration","call_id":%q,"arguments":{"agent_type":%q}}}`+"\n",
			time.UnixMilli(ms).UTC().Format(time.RFC3339Nano), id, role)
	}
	output := func(id, value string) string {
		return fmt.Sprintf(`{"type":"response_item","payload":{"type":"function_call_output","call_id":%q,"output":%q}}`+"\n", id, value)
	}
	r := New()
	poll := func(lines string, want ...Event) {
		t.Helper()
		appendBytes(t, file, []byte(lines))
		for _, reader := range []*Reader{r, New()} {
			if got := reader.Read(q); !slices.Equal(got.Events, want) {
				t.Fatalf("observed %+v, want %+v", got.Events, want)
			}
		}
	}
	const phase = "specrune context --mode phase --step 2.2"
	confirmed := []Event{{At: 1200, Via: "main", Tool: "exec", Command: phase}}
	command := resultItem(t, 1200, map[string]any{"type": "CommandExecution", "status": "completed", "exit_code": 0, "cwd": q.Root, "command": []string{"/bin/zsh", "-lc", phase}})
	poll(header+turn+spawn(1100, "missing", check)+output("missing", "agent type is currently not available")+command, confirmed...)
	poll(spawn(1300, "a", check)+spawn(1400, "b", impl)+output("other", success)+output("b", success), confirmed...)
	confirmed = append(confirmed, Event{At: 1300, Via: "main", Tool: check}, Event{At: 1400, Via: "main", Tool: impl})
	poll(output("a", success), confirmed...)
	poll(spawn(1500, "bad", check)+spawn(1600, "valid", impl)+output("bad", `{"task_name":"invalid"}`), confirmed...)
	confirmed = append(confirmed, Event{At: 1600, Via: "main", Tool: impl})
	poll(output("valid", success), confirmed...)
	poll(spawn(1700, "unresolved", check)+spawn(1750, "", impl)+done, confirmed...)
	// A desktop receipt must not change how older, request-only logs finish.
	confirmed = append(confirmed, Event{At: 1770, Via: "main", Tool: impl, Unconfirmed: true})
	poll(turn+strings.Replace(spawn(1770, "legacy", impl), `"namespace":"collaboration",`, "", 1)+done, confirmed...)
	// multi_agent_v1 only accepts CollabAgentToolCall, even when IDs match.
	poll(turn+strings.Replace(spawn(1800, "native", check), "collaboration", "multi_agent_v1", 1)+output("native", success), confirmed...)
	poll(resultItem(t, 1850, map[string]any{"type": "CollabAgentToolCall", "id": "native", "tool": "spawn_agent", "status": "failed"})+done, confirmed...)
}

func TestCodexLateReceiptPreservesPreviousSnapshot(t *testing.T) {
	q := workspace(t, "codex", "late")
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/late.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"late","cwd":%q}}`+"\n", q.Root)
	request := `{"timestamp":"1970-01-01T00:00:02Z","type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":"late","arguments":{"agent_type":"specrune_implement"}}}` + "\n"
	appendBytes(t, file, []byte(header+request))
	r := New()
	before := r.Read(q)
	committed := r.logs[sessionKey{q.Host, q.Root, q.Session}].events
	if len(before.Events) != 1 || !before.Events[0].Unconfirmed {
		t.Fatal("request-only history", before.Events)
	}
	receipt := resultItem(t, 2500, map[string]any{"type": "CollabAgentToolCall", "tool": "spawn_agent", "id": "late", "status": "completed"})
	appendBytes(t, file, []byte(receipt))
	after := r.Read(q)
	if len(after.Events) != 1 || after.Events[0].Unconfirmed || after.Events[0].At != 2000 ||
		!before.Events[0].Unconfirmed || !committed[0].Unconfirmed || !slices.Equal(after.Events, New().Read(q).Events) {
		t.Fatal("late receipt changed history or failed to update the cache", before, after, committed)
	}
}

func TestCodexSpawnFailuresPreserveDispatchOrder(t *testing.T) {
	q := workspace(t, "codex", "dispatch")
	path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/dispatch.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"dispatch","cwd":%q}}`+"\n", q.Root)
	const turn = `{"type":"event_msg","payload":{"type":"task_started"}}` + "\n"
	spawn := func(ms int64, id, role string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":%q,"arguments":%q}}`+"\n",
			time.UnixMilli(ms).UTC().Format(time.RFC3339Nano), id, fmt.Sprintf(`{"agent_type":%q}`, role))
	}
	result := func(ms int64, id, status string) string {
		return resultItem(t, ms, map[string]any{"type": "CollabAgentToolCall", "id": id, "tool": "spawn_agent", "status": status})
	}
	const impl, check = "specrune_implement", "specrune_check"
	appendBytes(t, path, []byte(header+turn+spawn(1000, "", impl)+spawn(1100, "previous", check)+turn+
		spawn(2000, "first", impl)+spawn(2100, "failed", check)+spawn(2200, "third", impl)))
	r := New()
	initial := r.Read(q)
	if len(initial.Events) != 2 {
		t.Fatalf("only the closed request-only turn should be visible: %+v", initial.Events)
	}
	// A failed review must not make the next implementation look like a fix.
	// Remove one and append one in the same poll to exercise cache invalidation.
	appendBytes(t, path, []byte(result(3000, "third", "completed")+result(3100, "failed", "failed")+
		result(3200, "first", "completed")+result(3300, "previous", "failed")+result(3400, "", "failed")+
		spawn(5100, "last", check)+result(5200, "last", "completed")))
	want := []Event{
		{At: 1000, Via: "main", Tool: impl, Unconfirmed: true}, {At: 1100, Via: "main", Tool: check, Unconfirmed: true},
		{At: 2000, Via: "main", Tool: impl}, {At: 2200, Via: "main", Tool: impl},
		{At: 5100, Via: "main", Tool: check},
	}
	for _, reader := range []*Reader{r, New()} {
		if got := reader.Read(q); !slices.Equal(got.Events, want) || got.Updated != 5100 {
			t.Fatalf("dispatches %+v, want %+v", got.Events, want)
		}
	}

	// An unrelated shell result may remove a speculative command before
	// either of two parallel, same-millisecond spawns has finished.
	appendBytes(t, path, []byte(turn+codexCall(6000, "specrune context --mode phase --step 1.1")+
		spawn(6100, "a", impl)+spawn(6100, "b", check)+spawn(6200, "c", impl)+
		resultItem(t, 6300, map[string]any{"type": "CommandExecution", "status": "failed"})+
		result(6400, "a", "failed")+result(6500, "c", "failed")+result(6600, "b", "completed")))
	want = append(want, Event{At: 6100, Via: "main", Tool: check})
	if got := r.Read(q); !slices.Equal(got.Events, want) {
		t.Fatalf("after concurrent failures %+v, want %+v", got.Events, want)
	}
}

func TestCodexExecutionResultsAndWorkspace(t *testing.T) {
	q := workspace(t, "codex", "commands")
	q.Bound = 2000
	path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/commands.jsonl")
	cwd := filepath.Join(q.Root, "子目录 1")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	dir := (&url.URL{Scheme: "file", Path: "/" + strings.TrimLeft(filepath.ToSlash(cwd), "/")}).String()
	exec := func(ms int64, cwd string, status string, exit int, cmd ...string) string {
		return resultItem(t, ms, map[string]any{"type": "CommandExecution", "status": status, "exit_code": exit, "cwd": cwd, "command": cmd, "aggregated_output": "specrune context --mode phase --step 3.4"})
	}
	command := func(step string) string { return "specrune context --mode phase --step " + step }
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"commands","cwd":%q}}`+"\n", q.Root)
	const turn = `{"type":"event_msg","payload":{"type":"task_started"}}` + "\n"
	appendBytes(t, path, []byte(header+codexCall(1000, "specrune task create base --slug canvas")+turn+
		codexCall(2100, command("2.4"))+
		exec(2200, dir, "failed", 1, "sh", "-c", command("2.4"))+
		exec(2210, dir, "completed", 1, "sh", "-c", command("3.4"))+
		exec(2300, dir, "completed", 0, "echo", "example; "+command("3.4"))+
		exec(2400, t.TempDir(), "completed", 0, "sh", "-lc", command("3.4"))+
		exec(2500, "file://other-host/workspace", "completed", 0, "sh", "-lc", command("3.4"))+
		exec(2600, dir, "completed", 0, "/bin/zsh", "-lc", "export LANG=C; set -e\nT=12-20-canvas\nspecrune task start \"$T\" && "+command("2.1")+"; "+command("2.2"))))
	r := New()
	out := r.Read(q)
	if len(out.Events) != 4 || out.Events[0].At != 1000 || out.Events[1].Command != "specrune task start 12-20-canvas" || out.Events[2].Command != command("2.1") || out.Events[3].Command != command("2.2") {
		t.Fatalf("results %+v", out.Events)
	}
	appendBytes(t, path, []byte(turn+codexCall(3000, command("2.4"))))
	if next := r.Read(q); len(next.Events) != 4 {
		t.Fatal("unconfirmed request", next.Events)
	}
	changes := map[string]any{"a.go": map[string]any{"unified_diff": command("3.4")}, filepath.Join(t.TempDir(), "x.go"): map[string]any{}, "b.go": map[string]any{"move_path": "c.go"}}
	appendBytes(t, path, []byte(exec(3100, dir, "failed", 1, "sh", "-c", command("2.4"))+
		resultItem(t, 3200, map[string]any{"type": "FileChange", "status": "failed", "changes": changes})+
		resultItem(t, 3300, map[string]any{"type": "FileChange", "status": "completed", "cwd": t.TempDir(), "changes": changes})+
		resultItem(t, 3400, map[string]any{"type": "FileChange", "status": "completed", "cwd": dir, "changes": changes})+
		exec(3500, dir, "completed", 0, "specrune", "context", "--mode", "phase", "--step", "2.3")))
	got := r.Read(q)
	if len(got.Events) != 7 || got.Events[4].Path != "子目录 1/a.go" || got.Events[5].Path != "子目录 1/c.go" || got.Events[6].Command != command("2.3") {
		t.Fatal(got.Events)
	}
	if replay := New().Read(q); !slices.Equal(replay.Events, got.Events) {
		t.Fatal("incremental/replay mismatch", replay.Events)
	}
}

func TestAllMatchingIntervalsRemainScoped(t *testing.T) {
	q := workspace(t, "codex", "resume")
	q.Bound = 6000
	const phase = "specrune context --mode phase --step "
	for _, test := range []struct {
		resume string
		want   []string
	}{
		{"specrune task start 12-20-canvas && ", []string{"specrune task start canvas", phase + "2.1", "specrune task start 12-20-canvas", phase + "2.3"}},
		{"", []string{"specrune task start canvas", phase + "2.1", phase + "2.3"}},
	} {
		var events []Event
		for i, cmd := range []string{phase + "1.2", "specrune task start canvas && " + phase + "2.1", "specrune task start canvas-extra; " + phase + "2.2", phase + "3.3", test.resume + phase + "2.3"} {
			events = appendInvocation(events, q.Root, q.Root, "exec", arguments{Cmd: cmd}, int64(i+2)*1000, 0)
		}
		var got []string
		scoped, _ := forTask(events, q)
		for _, e := range scoped {
			got = append(got, e.Command)
		}
		if !slices.Equal(got, test.want) {
			t.Fatalf("got %v want %v", got, test.want)
		}
	}
}

func TestExplicitPlanningBeforeActivation(t *testing.T) {
	q := workspace(t, "codex", "plan")
	q.Bound = 4000
	var events []Event
	for i, cmd := range []string{
		"specrune task start other; specrune task create 'Select' --slug canvas --no-start",
		"specrune task add-context canvas implement docs; echo text > .specrune/tasks/12-20-canvas/prd.md",
		"specrune context --mode phase --step 2.4",
		"specrune task start canvas && specrune task create 'Child' --slug child --no-start",
		"specrune context --mode phase --step 2.1",
	} {
		events = appendInvocation(events, q.Root, q.Root, "exec", arguments{Cmd: cmd}, int64(i+1)*1000, 0)
	}
	var got []string
	scoped, _ := forTask(events, q)
	for _, e := range scoped {
		got = append(got, e.Command)
	}
	if !slices.Equal(got, []string{"specrune task create --no-start --slug canvas", "specrune task add-context canvas", "tee '.specrune/tasks/12-20-canvas/prd.md'", "specrune task start canvas", "specrune context --mode phase --step 2.1"}) {
		t.Fatal(got)
	}
}
