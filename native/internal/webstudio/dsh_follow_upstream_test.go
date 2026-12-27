//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Install the actual bridge, run a real DSH SDK session against a loopback
// model and follow its on-disk receipts with the app's own workflow service.
// No in-process panel, synthetic pointer or cached projection is involved.
func TestDSHBridgeFollowCLI(t *testing.T) {
	sdk := installBridgeSDK(t)
	root := sdk.cwd
	t.Setenv("CODEX_HOME", t.TempDir())
	if err := exec.CommandContext(sdk.ctx, "git", "init", "--quiet", root).Run(); err != nil {
		t.Fatal(err)
	}
	workflow, err := os.ReadFile("../../../.specrune/workflow.md")
	if err != nil {
		t.Fatal(err)
	}
	const manifest = `{"file":".specrune/workflow.md","reason":"fixture"}`
	for name, value := range map[string]string{
		"workflow.md": string(workflow), ".developer": "tester",
		"tasks/example/task.json":       `{"id":"example","title":"Example","status":"planning","decompose_reason":"fixture"}`,
		"tasks/example/prd.md":          "Example",
		"tasks/example/implement.jsonl": manifest, "tasks/example/check.jsonl": manifest,
	} {
		bindingFile(t, filepath.Join(root, ".specrune", name), value)
	}

	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	host, err := upstream.Start("node", script, data)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	feed := follow.NewFeed()
	rpc := func(target string, args map[string]string, out any) {
		t.Helper()
		_, sessions, err := feed.Read(root)
		if err != nil || len(sessions) != 1 || sessions[0].Host != "dsh" || sessions[0].External == nil {
			t.Fatal("expected one observed session", len(sessions), err)
		}
		name, _ := json.Marshal(target)
		raw, _ := json.Marshal(args)
		reply, err := host.Call(sdk.ctx, upstream.Request{Method: "rpc", Target: name, Args: raw, Root: root, Roots: []string{root}, Sessions: sessions})
		var result struct {
			OK    bool
			Value json.RawMessage
		}
		if err != nil || json.Unmarshal(reply, &result) != nil || !result.OK || json.Unmarshal(result.Value, out) != nil {
			t.Fatal("workflow request failed", target, err)
		}
	}
	var run string
	sdk.prompt(t, []string{
		"specrune task start example",
		"specrune context --mode phase --step 2.1",
		"specrune context --mode phase --step 2.2",
	}, func(done int) {
		if done < 2 {
			return
		}
		var list struct {
			Instances []struct {
				ID, Session string
				Restored    bool
			}
		}
		rpc("run/list", nil, &list)
		if len(list.Instances) != 1 {
			t.Fatal("expected one instance", len(list.Instances))
		}
		item := list.Instances[0]
		if done == 2 {
			run = item.ID
		}
		if run == "" || item.ID != run || item.Session != "" || item.Restored {
			t.Fatal("not the same live read-only instance", item)
		}
		var result struct {
			State struct {
				Nodes map[string]struct{ Status string }
			}
		}
		rpc("run/load", map[string]string{"id": run}, &result)
		nodes := result.State.Nodes
		work, review := nodes["2.1"].Status, nodes["2.2"].Status
		t.Log("read-only run", run, "2.1", work, "2.2", review)
		if done == 2 && (work != "running" || review != "") || done == 3 && (work != "done" || review != "running") {
			t.Fatal("wrong cursor after command", done)
		}
	})
	for _, dir := range []string{filepath.Join(sdk.profile.root, "workflow-lite", "projections"), filepath.Join(data, "projections")} {
		if files, err := os.ReadDir(dir); len(files) != 0 || err != nil && !os.IsNotExist(err) {
			t.Fatal("unexpected projection", err)
		}
	}
}
