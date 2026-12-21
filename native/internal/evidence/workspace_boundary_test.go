//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestCodexWorkspaceSwitch(t *testing.T) {
	q := workspace(t, "codex", "switch")
	q.Bound = 1000
	other := filepath.Join(canonical(t.TempDir()), "another project")
	cd := fmt.Sprintf("cd '%s' || exit 1; set -e; ", other)
	const start = "specrune task start .specrune/tasks/12-20-canvas"
	const create = "specrune task create 'other' --slug foreign"
	const phase = "specrune context --mode phase --step 2.1"
	for _, tc := range []struct {
		name, cwd, cmd string
		exit           int
		switched       bool
	}{
		{"same name", q.Root, cd + start + "; " + phase, 0, true},
		{"different name", q.Root, cd + create, 0, true},
		{"execution cwd", other, start, 0, true},
		{"relative cd", q.Root, "cd .. && " + start, 0, true},
		{"explicit repo", q.Root, start + " --repo=..", 0, true},
		{"explicit repo creation", q.Root, create + " --repo ..", 0, true},
		{"absolute task", q.Root, fmt.Sprintf("specrune task start '%s'", filepath.Join(other, q.Ref)), 0, true},
		{"relative task", q.Root, "specrune task start ../other/.specrune/tasks/12-20-canvas", 0, true},
		{"failed switch", q.Root, cd + start, 1, false},
		{"no start", q.Root, cd + create + " --no-start", 0, false},
		{"help", q.Root, cd + start + " --help", 0, false},
		{"query", q.Root, cd + "specrune task current", 0, false},
		{"unrelated writes", q.Root, cd + "echo x > main.go; git commit; " + phase, 0, false},
		{"quoted", q.Root, cd + "echo '" + start + "'", 0, false},
		{"unknown branch", q.Root, cd + "false && " + start, 0, false},
		{"pipe not a writer", q.Root, "echo text | " + start + " --repo ..", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := q
			command := func(ms int64, cwd, cmd string, exit int) string {
				return resultItem(t, ms, map[string]any{
					"type": "CommandExecution", "status": "completed", "exit_code": exit,
					"cwd": cwd, "command": []string{"/bin/zsh", "-lc", cmd},
				})
			}
			agent := func(ms int64) string {
				return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","arguments":{"agent_type":"specrune_research"}}}`+"\n",
					time.UnixMilli(ms).UTC().Format(time.RFC3339Nano))
			}
			home := t.TempDir()
			t.Setenv("CODEX_HOME", home)
			session := filepath.Join(home, "sessions", "switch.jsonl")
			header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"switch","cwd":%q}}`+"\n", q.Root)
			appendBytes(t, session, []byte(header+command(1000, q.Root, start, 0)+command(1100, q.Root, phase, 0)))
			reader := New()
			want := []int64{1000, 1100}
			check := func(r *Reader, detached bool) {
				t.Helper()
				out := r.Read(q)
				var got []int64
				for _, e := range out.Events {
					got = append(got, e.At)
				}
				if !slices.Equal(got, want) || out.Updated != want[len(want)-1] || out.Detached != detached {
					t.Fatalf("expected events %v, detached %t, got %+v", want, detached, out)
				}
			}
			check(reader, false)
			// A switch can change liveness without changing any retained event.
			appendBytes(t, session, []byte(command(1200, tc.cwd, tc.cmd, tc.exit)))
			check(reader, tc.switched)
			appendBytes(t, session, []byte(agent(1300)))
			if !tc.switched {
				want = append(want, 1300)
			}
			check(reader, tc.switched)
			check(New(), tc.switched)
			if tc.switched {
				// Only a strictly newer binding can recover an otherwise
				// pathless event without a local activation in the log.
				q.Bound = 1200
				check(reader, true)
				q.Bound = 1300
				want = append(want, 1300)
				check(reader, false)
				q.Bound = 1000
				want = want[:2]
				check(reader, true)
			}
			appendBytes(t, session, []byte(command(1400, q.Root, start, 0)+agent(1500)))
			want = append(want, 1400, 1500)
			check(reader, false)
			check(New(), false)
		})
	}
}

func TestWorkspaceSwitchPreservesBoundPrefix(t *testing.T) {
	q := workspace(t, "codex", "demo")
	q.Bound = 1000
	const command = "cd .. && specrune task start another-task; specrune task doc private prd --set --stdin"
	if got := WorkspaceCommands(command, q.Root, q.Root); len(got) > 0 {
		t.Fatal("exposed external operations", got)
	}
	events := []Event{{Tool: "specrune_implement", At: 1100}}
	events = appendInvocation(events, q.Root, q.Root, "exec", arguments{Cmd: command}, 1200, 0)
	events = append(events, Event{Tool: "specrune_research", At: 1300})
	if len(events) != 3 || events[1].Command != foreignTaskSwitch {
		t.Fatalf("expected only a redacted boundary: %#v", events)
	}
	if got, detached := forTask(events, q); !detached || !slices.Equal(got, events[:1]) {
		t.Fatalf("before rebind: %+v", got)
	}
	q.Bound = 1300
	if got, detached := forTask(events, q); detached || !slices.Equal(got, events[2:]) {
		t.Fatalf("after rebind: %+v", got)
	}
}

func TestDSHForeignSwitchRequiresSuccess(t *testing.T) {
	q := workspace(t, "dsh", "demo")
	for _, failed := range []bool{false, true} {
		l := sessionLog{cwd: q.Root}
		for _, line := range []string{
			dshRequest(10, 1, "a", "specrune task start canvas"), dshAnswer(1, "a", false),
			dshRequest(20, 2, "b", "cd .. && specrune task start canvas"),
			dshRequest(30, 2, "c", "specrune context --mode phase --step 2.2"),
			dshAnswer(2, "c", false), dshAnswer(2, "b", failed),
		} {
			l.readDSH([]byte(line), q.Root)
		}
		got, detached := forTask(l.events, q)
		if detached == failed || (!failed && len(got) != 1) || (failed && (len(got) != 2 || got[1].At != 30)) {
			t.Fatalf("failed=%v, detached=%v: %+v", failed, detached, got)
		}
	}
}
