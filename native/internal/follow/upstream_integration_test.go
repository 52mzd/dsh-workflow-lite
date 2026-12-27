//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package follow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Exercise the same native Feed and JSONL workflow service as the WebView.
// Requires npm run build:host in desktop/.
func feedRPC(t *testing.T, root string) func(string, map[string]string, any) {
	t.Helper()
	return feedRPCWith(t, root, NewFeed())
}

func feedRPCWith(t *testing.T, root string, feed *Feed) func(string, map[string]string, any) {
	t.Helper()
	home, data := t.TempDir(), t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, home)
	}
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	host, err := upstream.Start("node", script, data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Fatal(err)
		}
		files, err := os.ReadDir(filepath.Join(data, "projections"))
		if len(files) != 0 || (err != nil && !os.IsNotExist(err)) {
			t.Fatal("external sessions cannot persist projection history", files, err)
		}
	})
	return func(target string, args map[string]string, out any) {
		t.Helper()
		_, sessions, err := feed.Read(root)
		if err != nil {
			t.Fatal(err)
		}
		params, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := host.Call(t.Context(), upstream.Request{
			Method: "rpc", Target: json.RawMessage(strconv.Quote(target)), Args: params,
			Root: root, Roots: []string{root}, Sessions: sessions,
		})
		if err != nil {
			t.Fatal(err)
		}
		var reply struct {
			OK    bool
			Value json.RawMessage
		}
		if err := json.Unmarshal(raw, &reply); err != nil || !reply.OK {
			t.Fatal(target, string(raw), err)
		}
		if err := json.Unmarshal(reply.Value, out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFeedUpdatesUpstreamRun(t *testing.T) {
	root, step := feedProject(t)
	rpc := feedRPC(t, root)
	var graphs struct {
		Workflows []struct{ Workspace, SourceRef, SourceKey string }
	}
	rpc("graph/list", nil, &graphs)
	sources := map[string]string{}
	for _, graph := range graphs.Workflows {
		if graph.Workspace == root && graph.SourceKey != "" {
			sources[graph.SourceKey] = graph.SourceRef
		}
	}
	var runs struct {
		Instances []struct{ ID, Cwd, SourceKey, Session string }
	}
	rpc("run/list", nil, &runs)
	ids := map[string]string{}
	for _, item := range runs.Instances {
		if item.Cwd != root || item.Session != "" || sources[item.SourceKey] == "" {
			t.Fatal(item)
		}
		ids[sources[item.SourceKey]] = item.ID
	}
	alpha, beta := ids[".specrune/tasks/alpha"], ids[".specrune/tasks/beta"]
	if alpha == "" || beta == "" || alpha == beta {
		t.Fatal(graphs, runs)
	}
	type node struct{ Status string }
	load := func(id string) map[string]node {
		t.Helper()
		var result struct {
			State struct{ Nodes map[string]node }
		}
		rpc("run/load", map[string]string{"id": id}, &result)
		return result.State.Nodes
	}
	// The DSH snapshot also has an untimed 1.1 card. It belongs to the
	// graph but must not become a recorded completion or move the cursor.
	if a, b := load(alpha), load(beta); a["2.1"].Status != "running" || len(a) != 1 ||
		b["2.3"].Status != "running" || b["1.1"].Status != "pending" || len(b) != 2 {
		t.Fatal(a, b)
	}
	step("2.2")
	if a := load(alpha); a["2.1"].Status != "done" || a["2.2"].Status != "running" {
		t.Fatal(a)
	}
	if b := load(beta); len(b) != 2 || b["1.1"].Status != "pending" || b["2.3"].Status != "running" {
		t.Fatal(b)
	}
}
