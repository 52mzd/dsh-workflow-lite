//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package upstream

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Run after npm run build:host in desktop/. Exercise the same ESM entry,
// SQLite store and RPC dispatch that are shipped in the desktop bundle.
func TestWorkflowService(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "DSH_HOME", "CODEX_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv("NODE_OPTIONS", "--invalid-must-not-be-forwarded")
	project := filepath.Join(home, "项目 测试")
	data := filepath.Join(home, "app")
	spec := filepath.Join(project, ".specrune")
	task := filepath.Join(spec, "tasks", "example")
	if err := os.MkdirAll(task, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(task, "task.json"), []byte(`{"title":"任务","status":"in_progress"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spec, "workflow.md"), []byte("#### 1.1 Explore\n#### 2.1 Implement\n#### 2.2 Review\n"), 0600); err != nil {
		t.Fatal(err)
	}

	start := func() *Host {
		t.Helper()
		h, err := Start(node, script, data)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := h.Close(); err != nil {
				t.Error(err)
			}
		})
		return h
	}
	h := start()
	var sessions []Session
	rpc := func(target string, args, value any) {
		t.Helper()
		method, err := json.Marshal(map[string]string{"channel": "/api", "endpoint": "workflow-lite/" + target})
		if err != nil {
			t.Fatal(err)
		}
		message, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		raw, err := h.Call(ctx, Request{Method: "rpc", Target: method, Args: message, Root: project, Roots: []string{project}, Sessions: sessions})
		if err != nil {
			t.Fatal(target, err)
		}
		var reply struct {
			OK    bool
			Value json.RawMessage
			Error struct{ Message string }
		}
		if err := json.Unmarshal(raw, &reply); err != nil {
			t.Fatal(err)
		}
		if !reply.OK {
			t.Fatal(target, reply.Error.Message)
		}
		if value != nil {
			if err := json.Unmarshal(reply.Value, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	type params map[string]any
	type graph struct {
		Hash     string
		Document struct {
			Nodes []struct {
				ID   string
				Data struct{ Prompt string }
			}
		}
	}
	alpha := params{"name": "alpha"}
	rpc("graph/create", alpha, nil)
	var before graph
	rpc("graph/load", alpha, &before)
	if before.Hash == "" {
		t.Fatal("missing revision")
	}
	rpc("graph/save", params{"name": "alpha", "baseHash": before.Hash, "document": params{
		"nodes": []params{{"id": "work", "data": params{"prompt": "原版工作流"}}, {"id": "timer", "type": "wfTrigger", "data": params{
			"workspace": project, "source": params{"kind": "schedule", "schedule": params{"kind": "every", "seconds": 3600}}, "launch": params{}, "enabled": false,
		}}},
		"settings": params{"runState": true}, "edges": []params{},
	}}, nil)

	// The upstream queue must continue when a dispatch cannot be delivered.
	var fire struct{ Outcome, Reason string }
	rpc("trigger/fire", params{"workflow": "alpha", "node": "timer"}, &fire)
	if fire.Outcome != "failed" || fire.Reason != deliveryRefused {
		t.Fatal(fire)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	h = start()
	var saved graph
	rpc("graph/load", alpha, &saved)
	if saved.Hash == before.Hash || len(saved.Document.Nodes) != 2 || saved.Document.Nodes[0].Data.Prompt != "原版工作流" {
		t.Fatal(saved)
	}

	sessions = []Session{{ID: "a", Cwd: project, Host: "dsh", Task: "example", Steps: []string{"1.1", "2.1"}}}
	var list struct {
		Workflows []struct {
			Name      string
			Readonly  bool
			NodeCount int
		}
	}
	rpc("graph/list", params{}, &list)
	var found bool
	for _, w := range list.Workflows {
		if w.Name == "任务" && w.Readonly && w.NodeCount == 2 {
			found = true
		}
	}
	if !found {
		t.Fatal("missing initial DSH progress", list)
	}
	sessions = append(sessions, Session{ID: "b", Cwd: project, Host: "codex", Task: "example", Steps: []string{"2.2"}})
	var derived graph
	rpc("graph/load", params{"name": "任务"}, &derived)
	var ids []string
	for _, n := range derived.Document.Nodes {
		ids = append(ids, n.ID)
	}
	if !slices.Equal(ids, []string{"1.1", "2.1", "2.2"}) {
		t.Fatal("missing steps after handoff", ids)
	}
}
