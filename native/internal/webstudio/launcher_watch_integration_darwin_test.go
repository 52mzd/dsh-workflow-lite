//go:build darwin && !ios && integration

package webstudio

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Turn markers use the wall clock even when resuming an older rollout. The
// existing binding and tool records alone must never make a project active.
func launcherCodexTurn(kind, id string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":%q,"turn_id":%q}}`+"\n",
		time.Now().UTC().Format(time.RFC3339Nano), kind, id)
}

func launcherDSHTurn(kind string, id int) string {
	return fmt.Sprintf(`{"type":%q,"time":%d,"data":{"turn":%d}}`+"\n", kind, time.Now().UnixMilli(), id)
}

// Run the original bundled host with both kinds of session store, without
// mounting any window, starting any client or making any interactive RPCs.
func TestLauncherWatchHeadlessCodexAndDSH(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	codex, dsh := filepath.Join(home, "one/Shared"), filepath.Join(home, "two/Shared")
	if err := seedFollow(home, codex); err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(dsh, ".specrune/workflow.md"), launcherGuide)
	bindingFile(t, filepath.Join(dsh, ".specrune/tasks/beta/task.json"), beta)
	if err := bindDSH(dsh); err != nil {
		t.Fatal(err)
	}
	// Hosts can launch inside a nested Git checkout of a SpecRune monorepo.
	// Neither project has a saved shortcut in the launcher.
	sub := filepath.Join(codex, "component")
	bindingFile(t, filepath.Join(sub, ".git"), "gitdir: elsewhere")
	codexFile, dshFile := filepath.Join(home, codexLog), dshLog(home, dsh)
	bindingFile(t, codexFile, fmt.Sprintf(`{"type":"session_meta","payload":{"id":"example","cwd":%q}}`+"\n", sub)+codexStep(sub, "2.1", 1))
	bindingFile(t, dshFile, fmt.Sprintf(`{"type":"session","id":"session-example","cwd":%q,"version":4}`+"\n", dsh))
	plain := filepath.Join(home, "Plain")
	if err := os.Mkdir(plain, 0700); err != nil {
		t.Fatal(err)
	}
	plainFile := filepath.Join(filepath.Dir(codexFile), "rollout-2026-12-20T03-00-00-plain.jsonl")
	bindingFile(t, plainFile, fmt.Sprintf(`{"type":"session_meta","payload":{"id":"plain","cwd":%q}}`+"\n", plain)+launcherCodexTurn("task_started", "plain-1"))

	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../.studio/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	p := paths{data: filepath.Join(home, "data")}
	host, err := upstream.Start(node, script, p.data)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 24*time.Second)
	registry := make(chan launcherRegistry, 1)
	registry <- launcherRegistry{}
	results := make(chan []launcher.Project, 8)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		watchActiveLauncher(ctx, p, host, registry, evidence.NewActivityReader(), func(s launcherSnapshot) {
			select {
			case results <- s.rows:
			case <-ctx.Done():
			}
		})
	}()
	defer func() { cancel(); <-stopped }()
	appendLog := func(path, events string) {
		t.Helper()
		if err := appendStep(path, events); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(description string, ready func([]launcher.Project) bool) []launcher.Project {
		t.Helper()
		var latest []launcher.Project
		for {
			select {
			case <-ctx.Done():
				t.Fatalf("expected %s, last snapshot %+v", description, latest)
			case latest = <-results:
				if ready(latest) {
					return latest
				}
			}
		}
	}
	workflow := func(first, second string) []launcher.Project {
		t.Helper()
		return expect(first+" and "+second, func(rows []launcher.Project) bool {
			return len(rows) == 2 && rows[0].Root == codex && rows[1].Root == dsh &&
				rows[0].Current == first && rows[1].Current == second
		})
	}
	// Both SpecRune projects already have a task pointer. Only the
	// unregistered, non-SpecRune conversation has an open turn.
	discovered := expect("only the temporary chat", func(rows []launcher.Project) bool {
		return len(rows) == 1 && rows[0].Root == plain
	})[0]
	if !discovered.Temporary || discovered.Host != "codex" || discovered.Ref != "" || len(discovered.Steps) != 0 {
		t.Fatal("unregistered chat acquired a workflow", discovered)
	}
	appendLog(plainFile, launcherCodexTurn("turn_aborted", "plain-1"))
	appendLog(codexFile, launcherCodexTurn("task_started", "codex-1"))
	appendLog(dshFile, launcherDSHTurn("turn/start", 1)+dshStep("2.2"))
	initial := workflow("2.1", "2.2")
	if !initial[0].Temporary || !initial[1].Temporary || initial[0].Host != "codex" || initial[1].Host != "dsh" || initial[0].Task != "Alpha" || initial[1].Task != "Beta" {
		t.Fatal(initial)
	}
	appendLog(codexFile, codexStep(codex, "2.2", 2)+codexStep(codex, "2.3", 3)+codexStep(codex, "2.2", 4))
	appendLog(dshFile, dshStep("2.3"))
	updated := workflow("2.2", "2.3")
	for _, p := range updated {
		if p.Diagram == nil || len(p.Diagram.Boxes) != len(p.Steps) || len(p.Diagram.Wires) != len(p.Edges) {
			t.Fatalf("%s lost its Workflow Lite diagram", p.Host)
		}
		for i, e := range p.Edges {
			wire := p.Diagram.Wires[i]
			if wire.From != e.From || wire.To != e.To || wire.Path == "" || e.Taken && !wire.OrderOnly && len(wire.Samples) < 2 {
				t.Fatalf("%s missing geometry for %s -> %s", p.Host, e.From, e.To)
			}
		}
	}
	var recent []string
	for _, step := range updated[0].Recent {
		recent = append(recent, step.ID)
	}
	if !slices.Equal(recent, []string{"2.1", "2.2", "2.3", "2.2"}) || !slices.Contains(updated[0].Edges, launcher.Edge{From: "2.3", To: "2.2", Taken: true}) {
		t.Fatal("lost review loop", updated[0])
	}
	appendLog(codexFile, launcherCodexTurn("task_complete", "codex-1"))
	expect("DSH remains after Codex finishes", func(rows []launcher.Project) bool {
		return len(rows) == 1 && rows[0].Root == dsh && rows[0].Current == "2.3"
	})
	appendLog(dshFile, launcherDSHTurn("turn/end", 1))
	expect("no active projects", func(rows []launcher.Project) bool { return len(rows) == 0 })
	appendLog(codexFile, launcherCodexTurn("task_started", "codex-2"))
	expect("resumed Codex workflow", func(rows []launcher.Project) bool {
		return len(rows) == 1 && rows[0].Root == codex && rows[0].Current == "2.2" && rows[0].Generation == initial[0].Generation
	})

	registry <- launcherRegistry{registeredOnly: true}
	expect("hide active unregistered project", func(rows []launcher.Project) bool { return len(rows) == 0 })
	registry <- launcherRegistry{roots: []string{codex, dsh}}
	expect("registered workflow", func(rows []launcher.Project) bool {
		return len(rows) == 1 && !rows[0].Temporary && rows[0].Root == codex && rows[0].Current == "2.2"
	})

	// An ordinary DSH conversation in Alpha's directory shares the project
	// row, but not the Codex task binding. Wait through the next scan and
	// asynchronous projection, rather than checking only the first chat row.
	chat := filepath.Join(filepath.Dir(filepath.Dir(dshLog(home, codex))), "session-plain", "session.v4.jsonl")
	bindingFile(t, chat, fmt.Sprintf(`{"type":"session","id":"session-plain","cwd":%q,"version":4}`+"\n", codex)+launcherDSHTurn("turn/start", 1))
	expect("one shared row for both hosts", func(rows []launcher.Project) bool {
		return len(rows) == 1 && rows[0].Root == codex && rows[0].Host == "both" && rows[0].Current == "2.2"
	})
	appendLog(codexFile, launcherCodexTurn("task_complete", "codex-2"))
	unbound := func(rows []launcher.Project) bool {
		if len(rows) == 0 || rows[0].Root != codex || rows[0].Host != "dsh" {
			return false
		}
		if p := rows[0]; p.Status != "chat" || p.Temporary || p.Task != "" || p.Ref != "" || p.Current != "" || len(p.Steps) != 0 {
			t.Fatal("unbound DSH chat inherited the old task", p)
		}
		return true
	}
	expect("DSH chat without a task", unbound)
	appendLog(chat, dshStep("2.1"))
	expect("DSH operation before binding", func(rows []launcher.Project) bool {
		return unbound(rows) && rows[0].SpecRune == "读取上下文"
	})
	appendLog(chat, launcherDSHTurn("turn/end", 1)+launcherDSHTurn("turn/start", 2))
	expect("ordinary next turn clears operation", func(rows []launcher.Project) bool {
		return unbound(rows) && rows[0].SpecRune == ""
	})
	appendLog(dshFile, launcherDSHTurn("turn/start", 2))
	expect("resumed DSH in Beta, plain chat in Alpha", func(rows []launcher.Project) bool {
		return unbound(rows) && len(rows) == 2 && rows[1].Root == dsh && rows[1].Current == "2.3"
	})
	if files, err := os.ReadDir(plain); err != nil || len(files) != 0 {
		t.Fatal("discovery wrote to an unregistered project", files, err)
	}
	for _, root := range []string{codex, dsh} {
		wanted := 1
		if root == codex {
			wanted++
		}
		if files, err := os.ReadDir(root); err != nil || len(files) != wanted || files[0].Name() != ".specrune" {
			t.Fatal("observation wrote to project", files, err)
		}
	}
}
