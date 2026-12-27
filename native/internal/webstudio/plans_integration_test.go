//go:build upstream && ((darwin && !ios) || (linux && !android))

package webstudio

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Drive the real bundled Workflow Lite across both sides of the native
// confirmation and a second SDK turn. Only the CLI endpoint is a fixture.
func TestCanvasExecutionAndResume(t *testing.T) {
	c := executionHarness(t)
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	h, err := upstream.Start(node, script, c.window.data)
	if err != nil {
		t.Fatal(err)
	}
	c.window.host = h
	type params map[string]any
	rpc := func(key string, args params, out any) {
		t.Helper()
		data, _ := json.Marshal(args)
		target, _ := json.Marshal(map[string]string{"channel": "/api", "endpoint": "workflow-lite/" + key})
		raw, err := c.window.ws.request(t.Context(), h, upstream.Request{Method: "rpc", Target: target, Args: data})
		if err != nil {
			t.Fatal(err)
		}
		var reply struct {
			OK    bool
			Value json.RawMessage
		}
		if json.Unmarshal(raw, &reply) != nil || !reply.OK {
			t.Fatalf("%s: %s", key, raw)
		}
		if out != nil {
			if err := json.Unmarshal(reply.Value, out); err != nil {
				t.Fatal(err)
			}
		}
	}
	rpc("graph/create", params{"name": "studio"}, nil)
	var graph struct{ Hash string }
	rpc("graph/load", params{"name": "studio"}, &graph)
	rpc("graph/save", params{"name": "studio", "baseHash": graph.Hash, "document": params{"nodes": []params{{"id": "step", "data": params{"prompt": "可信画布指令"}}}, "edges": []params{}, "settings": params{"runState": true}}}, nil)
	var start struct{ Instance struct{ ID string } }
	rpc("run/start", params{"workflow": "studio", "session": "temporary", "cwd": c.root}, &start)
	in := launch{Interactive: true, Root: c.root, Session: "temporary", Instance: start.Instance.ID, Workflow: "studio", Prompt: "不可信的替代文本", Host: "codex"}
	if _, err := c.invoke("studio_launch", params{"input": in}, func(string) int { return 0 }); err != nil {
		t.Fatal(err)
	}
	q := c.waiting("approval")
	if strings.Contains(c.sent(), in.Prompt) || !strings.Contains(c.sent(), "可信画布指令") {
		t.Fatalf("unexpected prompt: %q", c.sent())
	}
	if err := c.reply(q.ID, true); err != nil {
		t.Fatal(err)
	}
	first := c.completed("finished")
	if first.InstanceStatus != "waiting" || first.Failure != "" || first.Steps[0].Session != "original" {
		t.Fatalf("unexpected state %+v", first)
	}
	next := continuation{Root: c.root, Report: first.ID, Stage: 0, Prompt: "继续核对"}
	if _, err := c.invoke("studio_continue", next, func(string) int { return 0 }); err != nil {
		t.Fatal(err)
	}
	q = c.waiting("approval")
	if !strings.Contains(c.sent(), next.Prompt) || !strings.Contains(c.sent(), in.Instance) {
		t.Fatal("missed latest plan on resume", c.sent())
	}
	if err := c.reply(q.ID, true); err != nil {
		t.Fatal(err)
	}
	resumed := c.completed("finished")
	if resumed.ID == first.ID || resumed.Instance != in.Instance || resumed.InstanceStatus != "waiting" || resumed.Failure != "" {
		t.Fatal(resumed)
	}
	rpc("run/bind", params{"id": in.Instance, "session": "moved"}, nil)
	if _, err := c.invoke("studio_continue", next, func(string) int { return 0 }); err == nil || c.window.job != nil {
		t.Fatal("reclaimed an instance that moved to another session")
	}
}
