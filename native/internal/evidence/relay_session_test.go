//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	testOC = "ses_abcdef0123456789ABCDEF"
	testPi = "9977c5e3-6a21-4d98-8d58-349b19442bba"
)

func checkRelayVisits(t *testing.T, r *Reader, q Query, want ...string) {
	t.Helper()
	var got []string
	for _, step := range r.Read(q).Steps {
		got = append(got, step.ID)
	}
	if !slices.Equal(got, want) {
		t.Errorf("visits = %v, want %v", got, want)
	}
}

// The final pointer is back on test. An aggregate exit code cannot prove
// the individual invocations in a compound command, including a switch.
func relayTaskSwitches(emit func(command string, success bool) int64) {
	const start = "specrune task start test"
	const other = "specrune task start neighbor"
	const phase = "specrune context --mode phase --step "
	emit(start, true)
	emit(other+" && pwd", true)
	emit(phase+"2.3", true)
	emit(start, true)
	emit(phase+"1.1", true)
	emit(other+" && false", false)
	emit(phase+"1.2", true)
	emit(start, true)
	emit("false || "+other, true)
	emit(phase+"1.3", true)
	emit(start, true)
	emit(phase+"3.1 && pwd", true)
	emit(phase+"3.2", true)
}

func TestOpenCodeNativeStore(t *testing.T) {
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			root := canonical(t.TempDir())
			q := Query{Root: root, Dir: filepath.Join(root, ".specrune", "tasks", "test"), Host: "opencode", Session: testOC, Bound: 1000}
			name := openCodePath()
			if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
				t.Fatal(err)
			}
			inspect := func(want error) ResumeProof {
				t.Helper()
				p, err := InspectResume(root, q.Host, q.Session)
				if !errors.Is(err, want) {
					t.Fatalf("inspection returned %v, want %v", err, want)
				}
				return p
			}
			inspect(ErrSessionUnknown)
			if _, err := os.Stat(name); !os.IsNotExist(err) {
				t.Fatal("inspection created a database")
			}
			db, err := sql.Open("sqlite", name)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			exec := func(stmt string, args ...any) {
				t.Helper()
				if _, err := db.Exec(stmt, args...); err != nil {
					t.Fatal(err)
				}
			}
			session, msg, part := "session", "message", "part"
			if version == 2 {
				session, msg, part = "session_v2", "session_message", "session_part"
			}
			exec("CREATE TABLE " + session + "(id TEXT PRIMARY KEY,directory TEXT,time_created INT,time_updated INT,parent_id TEXT,time_archived INT,revert TEXT,time_compacting INT,time_suspended INT,idle_outcome TEXT,time_busy INT,time_idle INT)")
			exec("CREATE TABLE " + msg + "(id TEXT PRIMARY KEY,session_id TEXT,type TEXT,seq INT,time_created INT,time_updated INT,data TEXT)")
			exec("CREATE TABLE " + part + "(id TEXT PRIMARY KEY,session_id TEXT,message_id TEXT,type TEXT,ordinal INT,call_id TEXT,time_created INT,data TEXT)")
			exec("INSERT INTO "+session+" VALUES(?,?,1000,7000,NULL,NULL,NULL,NULL,NULL,'succeeded',1500,7001)", testOC, root)
			addMsg := func(id, role string, at int64) {
				data, _ := json.Marshal(map[string]any{"role": role, "time": map[string]int64{"completed": at}, "finish": "stop", "path": map[string]string{"cwd": root}})
				exec("INSERT INTO "+msg+" VALUES(?,?,?,?,?,?,?)", id, testOC, role, at, at, at, string(data))
			}
			addMsg("m1", "assistant", 7000)
			const prefix = "specrune context --mode phase --step "
			insert := func(n int, command, workdir, status, output string, exit int, cwd ...string) {
				call := fmt.Sprintf("call%02d", n)
				input := map[string]any{"command": command}
				if workdir != "" {
					input["workdir"] = workdir
				}
				if len(cwd) > 0 {
					input["cwd"] = cwd[0]
				}
				state := map[string]any{"input": input, "output": output, "content": []any{map[string]any{"type": "text", "text": output}}, "status": status, "metadata": map[string]int{"exit": exit}, "time": map[string]int{"end": 2000 + n}}
				raw, _ := json.Marshal(map[string]any{"id": call, "type": "tool", "callID": call, "name": "shell", "tool": "bash", "state": state, "time": map[string]int{"completed": 2000 + n}})
				exec("INSERT INTO "+part+" VALUES(?,?,'m1','tool',?,?,?,?)", call, testOC, n, call, 2000+n, string(raw))
			}
			insert(1, prefix+"2.1", "", "completed", "ok", 0)
			insert(2, prefix+"1.2", "", "completed", "ok", 1)
			insert(3, prefix+"1.3", t.TempDir(), "completed", "ok", 0)
			insert(4, prefix+"1.4", "", "running", "ok", 0)
			insert(5, prefix+"1.5", "", "completed", "workflow.md 里找不到该步骤", 0)
			insert(6, prefix+"3.1 --context-key other", "", "completed", "ok", 0)
			insert(7, prefix+"2.2", root, "completed", "ok", 0)
			foreign := t.TempDir()
			insert(8, prefix+"1.1", "", "completed", "ok", 0, foreign)
			insert(9, prefix+"1.2", root, "completed", "ok", 0, foreign)
			insert(10, prefix+"1.3", foreign, "completed", "ok", 0, root)
			insert(11, prefix+"3.1", root, "completed", "ok", 0, root)
			before := inspect(nil)
			if _, err := InspectResume(t.TempDir(), q.Host, q.Session); !errors.Is(err, ErrSessionUnknown) {
				t.Error("wrong directory accepted")
			}
			if _, err := InspectResume(root, q.Host, q.Session[:10]); !errors.Is(err, ErrSessionUnknown) {
				t.Error("partial ID accepted")
			}
			r := New()
			checkRelayVisits(t, r, q, "2.1", "2.2", "3.1")
			checkRelayVisits(t, r, q, "2.1", "2.2", "3.1")
			unbound := q
			unbound.Bound = 0
			checkRelayVisits(t, r, unbound)
			n := 11
			record := func(command string, success bool) int64 {
				n++
				exit := 0
				if !success {
					exit = 1
				}
				insert(n, command, "", "completed", "ok", exit)
				return int64(2000 + n)
			}
			relayTaskSwitches(record)
			checkRelayVisits(t, r, q, "1.4", "1.4", "1.1", "1.4", "1.4", "3.2")
			insert(n+1, "specrune task start neighbor", "", "completed", "", 0)
			insert(n+2, prefix+"2.3", "", "completed", "ok", 0)
			insert(n+3, "specrune task start test", "", "completed", "ok", 0, foreign)
			insert(n+4, prefix+"2.2", "", "completed", "ok", 0)
			insert(n+5, "specrune task start test", "", "completed", "ok", 0)
			checkRelayVisits(t, r, q, "1.4", "1.4", "1.1", "1.4", "1.4", "3.2", "1.4")
			n += 5
			checkRelaySwitchCases(t, r, q, record)
			scope := q
			scope.Created = record("specrune task start test", true)
			insert(n+1, prefix+"1.3", "", "error", "failed", 0)
			insert(n+2, "command specrune task start neighbor && false", "", "error", "failed", 1)
			insert(n+3, prefix+"2.3", "", "completed", "ok", 0)
			insert(n+4, "specrune task start test", "", "completed", "ok", 0)
			checkRelayVisits(t, r, scope, "1.4", "1.4")
			n += 4
			checkIncompleteRelayCalls(t, r, q, record, func(command, kind string) {
				at := record(command, true)
				id := fmt.Sprintf("interrupted%d", at)
				addMsg(id, "assistant", at)
				exec("UPDATE "+part+" SET message_id=? WHERE time_created=?", id, at)
				switch kind {
				case "unfinished":
					exec("UPDATE "+part+" SET data=json_remove(json_set(data,'$.state.status','running'),'$.time.completed','$.state.time.end','$.state.output','$.state.content','$.state.metadata') WHERE message_id=?", id)
				case "missing status":
					exec("UPDATE "+part+" SET data=json_remove(data,'$.state.metadata.exit') WHERE message_id=?", id)
				case "ambiguous status":
					exec("UPDATE "+part+" SET data=json_set(data,'$.state.metadata.exit','0') WHERE message_id=?", id)
				case "parent error":
					exec("UPDATE "+msg+" SET data=json_set(data,'$.error',json_object('name','MessageAbortedError')) WHERE id=?", id)
				case "unknown call":
					exec("UPDATE "+part+" SET data=json_remove(data,'$.callID','$.id') WHERE message_id=?", id)
				case "invalid time":
					exec("UPDATE "+part+" SET data=json_set(data,'$.time.completed',0,'$.state.time.end',0) WHERE message_id=?", id)
				}
			})
			t.Run("overlapping receipts", func(t *testing.T) {
				const start = "specrune task start test"
				scope := q
				scope.Created = record("specrune task create Test --slug test", true)
				record(prefix+"2.1", true)
				change := record("specrune task start neighbor", true)
				during := record(prefix+"2.3", true)
				scope.Bound = record(start, true)
				record(prefix+"2.2", true)
				// Both neighboring receipts finish after the confirmed return.
				exec("UPDATE "+part+" SET data=json_set(data,'$.time.completed',time_created+4,'$.state.time.end',time_created+4) WHERE time_created IN (?,?)", change, during)
				checkRelayVisits(t, r, scope, "1.0", "2.1", "1.4", "2.2")
			})
			for _, suffix := range []string{"-wal", "-shm", "-journal"} {
				if _, err := os.Stat(name + suffix); !os.IsNotExist(err) {
					t.Errorf("created %s", suffix)
				}
			}
			addMsg("m2", "user", 8000)
			inspect(ErrSessionBusy)
			addMsg("m3", "assistant", 9000)
			if version == 2 {
				inspect(ErrSessionBusy)
				exec("UPDATE session_v2 SET time_idle=9001,time_suspended=8500")
				inspect(ErrSessionBusy)
				exec("UPDATE session_v2 SET time_suspended=NULL")
			}
			if before.Matches(inspect(nil)) {
				t.Fatal("a new turn reused old consent")
			}
			exec("UPDATE " + session + " SET time_archived=10000")
			inspect(ErrSessionUnknown)
			exec("UPDATE " + session + " SET time_archived=NULL")
			other := "session_v2"
			if version == 2 {
				other = "session"
			}
			exec("CREATE TABLE " + other + " AS SELECT * FROM " + session)
			inspect(ErrSessionUnknown)
			checkRelayVisits(t, r, q)
		})
	}
}

func TestPiNativeStore(t *testing.T) {
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	root := canonical(t.TempDir())
	dir := filepath.Join(piHome(), piFolder(root))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "2026-12-25_"+testPi+".jsonl")
	q := Query{Root: root, Dir: filepath.Join(root, ".specrune", "tasks", "test"), Host: "pi", Session: testPi, Bound: 1000}
	var log strings.Builder
	at := 1000
	timeStr := func() string { return time.UnixMilli(int64(at)).UTC().Format(time.RFC3339Nano) }
	line := func(e any) {
		t.Helper()
		data, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		log.Write(data)
		log.WriteByte('\n')
	}
	line(map[string]any{"type": "session", "version": 3, "cwd": root, "id": testPi, "timestamp": timeStr()})
	prev := ""
	sequence := 0
	message := func(m map[string]any) {
		at++
		sequence++
		id := fmt.Sprint(sequence)
		line(map[string]any{"type": "message", "id": id, "parentId": prev, "timestamp": timeStr(), "message": m})
		prev = id
	}
	save := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	call := func(id, command string) map[string]any {
		return map[string]any{"type": "toolCall", "id": id, "name": "bash", "arguments": map[string]string{"command": command}}
	}
	tool := func(blocks ...any) {
		message(map[string]any{"role": "assistant", "stopReason": "toolUse", "content": blocks})
	}
	reply := func(id string, fail bool) {
		message(map[string]any{"role": "toolResult", "toolCallId": id, "toolName": "bash", "isError": fail, "content": []any{map[string]string{"type": "text", "text": "ok"}}})
	}
	finish := func() { message(map[string]any{"role": "assistant", "stopReason": "stop"}) }
	inspect := func(want error) ResumeProof {
		t.Helper()
		p, err := InspectResume(root, "pi", testPi)
		if !errors.Is(err, want) {
			t.Fatalf("inspection returned %v, want %v", err, want)
		}
		return p
	}
	const prefix = "specrune context --mode phase --step "
	message(map[string]any{"role": "user", "content": prefix + "3.4"})
	tool(call("bad", prefix+"1.1"), call("other", "export SPECRUNE_CONTEXT_ID='pi_wrong'; "+prefix+"1.2"), call("first", prefix+"2.1"))
	reply("other", false)
	reply("bad", true)
	save(file, log.String())
	inspect(ErrSessionBusy)
	r := New()
	checkRelayVisits(t, r, q)
	reply("first", false)
	save(file, log.String())
	checkRelayVisits(t, r, q, "2.1")
	reply("first", false)
	tool(call("second", prefix+"2.2"))
	reply("second", false)
	finish()
	save(file, log.String())
	checkRelayVisits(t, r, q, "2.1", "2.2")
	before := inspect(nil)
	if before.File != file || !before.Matches(inspect(nil)) {
		t.Fatal("incorrect file identity")
	}
	if _, err := InspectResume(t.TempDir(), q.Host, q.Session); !errors.Is(err, ErrSessionUnknown) {
		t.Fatal("other directory accepted")
	}
	message(map[string]any{"role": "user"})
	save(file, log.String())
	inspect(ErrSessionBusy)
	finish()
	save(file, log.String())
	if before.Matches(inspect(nil)) {
		t.Fatal("new turn reused old approval")
	}
	save(file, log.String()+"{")
	inspect(ErrSessionUnknown)
	save(file, strings.Replace(log.String(), root, t.TempDir(), 1))
	inspect(ErrSessionUnknown)
	save(file, log.String())
	duplicate := filepath.Join(dir, "other_"+testPi+".jsonl")
	save(duplicate, log.String())
	inspect(ErrSessionUnknown)
	checkRelayVisits(t, r, q)
	if err := os.Remove(duplicate); err != nil {
		t.Fatal(err)
	}
	record := func(command string, success bool) int64 {
		id := fmt.Sprint(at)
		tool(call(id, command))
		reply(id, !success)
		save(file, log.String())
		return int64(at)
	}
	relayTaskSwitches(record)
	finish()
	save(file, log.String())
	checkRelayVisits(t, r, q, "1.4", "1.4", "1.1", "1.4", "1.4", "3.2")
	tool(call("empty", "specrune task start neighbor"))
	message(map[string]any{"role": "toolResult", "toolCallId": "empty", "toolName": "bash", "isError": false, "content": []any{}})
	tool(call("after", prefix+"2.3"))
	reply("after", false)
	tool(call("back", "specrune task start test"))
	reply("back", false)
	save(file, log.String())
	checkRelayVisits(t, r, q, "1.4", "1.4", "1.1", "1.4", "1.4", "3.2", "1.4")
	checkRelaySwitchCases(t, r, q, record)
	checkIncompleteRelayCalls(t, r, q, record, func(command, kind string) {
		block := call("interrupted", command)
		if kind == "parent error" {
			message(map[string]any{"role": "assistant", "stopReason": "error", "content": []any{block}})
			reply("interrupted", false)
		} else {
			tool(block)
			switch kind {
			case "missing status":
				message(map[string]any{"role": "toolResult", "toolCallId": "interrupted", "toolName": "bash", "content": []any{map[string]string{"type": "text", "text": "ok"}}})
			case "ambiguous status":
				message(map[string]any{"role": "toolResult", "toolCallId": "interrupted", "toolName": "bash", "isError": "false", "content": []any{map[string]string{"type": "text", "text": "ok"}}})
			case "unknown call":
				reply("unrelated", false)
			case "invalid time":
				at -= 3
				reply("interrupted", false)
				at += 3
			}
		}
		save(file, log.String())
		message(map[string]any{"role": "user", "content": "continue"})
	})
	t.Run("pending switch and sibling result", func(t *testing.T) {
		const start = "specrune task start test"
		scope := q
		scope.Created = record(start, true)
		scope.Bound = scope.Created
		record(prefix+"2.1", true)
		tool(call("neighbor", "specrune task start neighbor"), call("sibling", prefix+"2.3"))
		save(file, log.String())
		checkRelayVisits(t, r, scope, "1.4", "2.1")
		reply("sibling", false)
		save(file, log.String())
		checkRelayVisits(t, r, scope, "1.4", "2.1")
		tool(call("restore", start), call("afterRestore", prefix+"2.2"))
		save(file, log.String())
		checkRelayVisits(t, r, scope, "1.4", "2.1")
		reply("restore", false)
		scope.Bound = int64(at)
		reply("afterRestore", false)
		save(file, log.String())
		checkRelayVisits(t, r, scope, "1.4", "2.1", "1.4", "2.2")
		checkRelayVisits(t, New(), scope, "1.4", "2.1", "1.4", "2.2")
	})
	t.Run("same millisecond create and competing switches", func(t *testing.T) {
		const start = "specrune task start test"
		scope := q
		tool(call("create", "specrune task create Test --slug test"))
		scope.Created = int64(at)
		scope.Bound = scope.Created
		at--
		reply("create", false)
		record(prefix+"2.1", true)
		tool(call("other", "specrune task start neighbor"), call("local", start), call("phase", prefix+"2.3"))
		reply("local", false)
		reply("phase", false)
		save(file, log.String())
		checkRelayVisits(t, r, scope, "1.0", "2.1")
		scope.Bound = record(start, true)
		reply("other", false)
		record(prefix+"2.2", true)
		checkRelayVisits(t, r, scope, "1.0", "2.1", "1.4", "2.2")
	})
	tool(call("duplicate", "pwd"), call("duplicate", prefix+"1.3"))
	reply("duplicate", false)
	finish()
	save(file, log.String())
	checkRelayVisits(t, r, q)
	if err := os.Rename(file, duplicate+".original"); err != nil {
		t.Fatal(err)
	}
	save(file, log.String())
	if err := os.Link(file, duplicate+".link"); err == nil {
		inspect(ErrSessionUnknown)
	}
}

// A missing or ambiguous result cannot establish a new owner. Preserve the
// previous interval but exclude later phases until a new confirmed start.
func checkIncompleteRelayCalls(t *testing.T, r *Reader, q Query, record func(string, bool) int64, interrupt func(string, string)) {
	t.Helper()
	const start = "specrune task start test"
	const other = "specrune task start neighbor"
	const wrapped = "command " + other + " && pwd"
	const phase = "specrune context --mode phase --step "
	for _, tc := range []struct {
		name, command, kind string
		switches            bool
	}{
		{"unfinished direct", other, "unfinished", true},
		{"unfinished wrapped", wrapped, "unfinished", true},
		{"unfinished long", wrapped + " # " + strings.Repeat("x", 4096), "unfinished", true},
		{"missing exit", other, "missing status", true},
		{"ambiguous exit", other, "ambiguous status", true},
		{"missing exit on rebind", start, "missing status", true},
		{"unconfirmed create", "specrune task create Test --slug test", "unfinished", true},
		{"failed direct", other, "failed", true},
		{"parent error wrapped", wrapped, "parent error", true},
		{"parent error direct", start, "parent error", true},
		{"unknown call", other, "unknown call", true},
		{"invalid time", other, "invalid time", true},
		{"ordinary unfinished", "pwd", "unfinished", false},
		{"ordinary failed", "pwd", "failed", false},
		{"unfinished no start", "specrune task create Other --slug neighbor --no-start", "unfinished", false},
		{"unfinished phase", phase + "1.3", "unfinished", false},
		{"missing exit phase", phase + "1.3", "missing status", false},
		{"parent error phase", phase + "1.3", "parent error", false},
		{"unknown call phase", phase + "1.3", "unknown call", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := q
			scope.Created = record(start, true)
			scope.Bound = scope.Created
			record(phase+"2.1", true)
			if tc.kind == "failed" {
				record(tc.command, false)
			} else {
				interrupt(tc.command, tc.kind)
			}
			want := []string{"1.4", "2.1"}
			checkRelayVisits(t, r, scope, want...)
			if got := r.Read(scope).Detached; got != tc.switches {
				t.Errorf("detached = %t before rebind, want %t", got, tc.switches)
			}
			record(phase+"2.3", true)
			if !tc.switches {
				want = append(want, "2.3")
			}
			checkRelayVisits(t, r, scope, want...)
			scope.Bound = record(start, true)
			record(phase+"2.2", true)
			want = append(want, "1.4", "2.2")
			checkRelayVisits(t, r, scope, want...)
			checkRelayVisits(t, New(), scope, want...)
			if r.Read(scope).Detached {
				t.Error("confirmed rebind remained detached")
			}
		})
	}
}

// Read through both SQLite layouts and the incremental Pi log. A potential
// switch can end an interval but only an explicit start can restore it.
func checkRelaySwitchCases(t *testing.T, r *Reader, q Query, record func(command string, success bool) int64) {
	t.Helper()
	const start = "specrune task start test"
	const phase = "specrune context --mode phase --step "
	t.Run("command provenance", func(t *testing.T) {
		scope := q
		scope.Created = record("specrune task create Test --no-start --slug test", true)
		scope.Bound = record(start, true)
		want := []Step{
			{ID: "1.0", Via: "main", At: scope.Created, Signal: true},
			{ID: "1.4", Via: "main", At: scope.Bound, Signal: true},
			{ID: "1.4", Via: "main", At: record(phase+"1.4", true)},
			{ID: "3.4", Via: "main", At: record("specrune task finish", true), Signal: true},
		}
		if got := r.Read(scope).Steps; !slices.Equal(got, want) {
			t.Fatalf("steps = %+v, want %+v", got, want)
		}
	})
	body := "cat <<'EOF'\n" + strings.Repeat("x", 4096) + "\nEOF\n"
	for _, tc := range []struct {
		name, command  string
		fail, switches bool
	}{
		{"command", "command specrune task start neighbor && pwd", false, true},
		{"mixed case", "SpecRune task start neighbor && pwd", false, true},
		{"nested failure", "env -i /bin/bash -ec 'command -- /opt/bin/SpecRune task start neighbor && false'", true, true},
		{"conditional", "if true; then exec env MODE=local specrune task start neighbor; fi", false, true},
		{"ambiguous return", "command " + start, false, true},
		{"start before heredoc", "specrune task start neighbor && " + body, false, true},
		{"start after heredoc", body + "specrune task start neighbor", false, true},
		{"mixed case create", body + "SpecRune\ttask create other --slug neighbor", false, true},
		{"long wrapped failure", body + "command SpecRune.EXE task start neighbor && false", true, true},
		{"long quoted words", body + "command 'Spec'Rune task 'sta'rt neighbor && pwd", false, true},
		{"ordinary heredoc", body, false, false},
		{"padded phase", phase + "1.1" + strings.Repeat(" ", 4096), false, false},
		{"printed example", "command printf '%s' 'SpecRune task start neighbor'", false, false},
		{"wrapped help", "command SpecRune task start --help", false, false},
		{"no start", "command env MODE=local specrune task create other --slug neighbor --no-start", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := q
			scope.Created = record(start, true)
			record(tc.command, !tc.fail)
			record(phase+"2.3", true)
			record(start, true)
			record(phase+"2.2", true)
			if tc.switches {
				checkRelayVisits(t, r, scope, "1.4", "1.4", "2.2")
			} else {
				checkRelayVisits(t, r, scope, "1.4", "2.3", "1.4", "2.2")
			}
		})
	}
}

func TestRelayUncertainSwitch(t *testing.T) {
	root := t.TempDir()
	q := Query{Host: "pi", Session: testPi, Root: root}
	const start = "specrune task start neighbor"
	for _, command := range []string{
		start + " && pwd", "pwd; " + start, "false || " + start,
		"specrune task create other --slug neighbor && pwd",
		"specrune task start \"$TASK\"",
		"/bin/sh -lc '" + start + " && pwd'",
		"bash -lc '" + start + "'", "zsh -lc 'pwd && " + start + "'",
		"env MODE=local " + start, "/usr/local/bin/" + start,
		"command -p -- " + start, "timeout 10 env -i /usr/bin/SpecRune task start neighbor",
		"nohup /opt/bin/specrune task start neighbor &",
		"env -u OLD /bin/dash -c 'command " + start + "'",
		"bash -o pipefail -c 'sh -c \"command " + start + "\"'",
		"echo \"$(command " + start + ")\"",
		"eval 'command " + start + "'",
		"pwsh -NoProfile -Command 'SpecRune.PS1 task create other --slug neighbor'",
		`cmd.exe /s /c "C:\Tools\SpecRune.CMD task start neighbor"`,
		`& 'C:\Program Files\SpecRune.exe' task start neighbor`,
		`"$HOME/bin/specrune" task start neighbor`,
		"command 'spec'rune task 'sta'rt neighbor && pwd",
		"sh <<'EOF'\n" + start + "\nEOF",
		"sh <<< 'command " + start + "'",
		"bash --norc -ce 'command " + start + "'",
		"env EXAMPLE=/bin/echo /opt/bin/specrune task start neighbor",
		"env -S 'specrune task start neighbor'",
		"printf '%s' 'command " + start + "' | /bin/sh",
		`command spec\rune task sta\rt neighbor`,
	} {
		if got := relayCommand(q, root, "bash", command); got != foreignTaskSwitch {
			t.Errorf("%q: expected only a task boundary, got %q", command, got)
		}
	}
	for _, command := range []string{
		"echo '" + start + "'", start + " --help",
		"specrune task create other --no-start --slug neighbor && pwd",
		"specrune context --mode phase --step 2.1 && pwd",
		"bash -lc 'echo specrune task start neighbor'",
		"command echo " + start, "command -v " + start,
		"command -- /bin/sh -ec 'printf \"%s\" \"SpecRune task start neighbor\"'",
		"git commit -m 'command " + start + "'",
		"rg 'specrune task start' README.md", "pwd # command " + start,
		"cat <<'EOF'\ncommand " + start + "\nEOF",
		"command myspecrune task start neighbor", "command specrune task show start",
		"command specrune context --mode phase --step 2.1",
	} {
		if got := relayCommand(q, root, "bash", command); got != "" {
			t.Errorf("%q: unexpected step or task boundary %q", command, got)
		}
	}
}
