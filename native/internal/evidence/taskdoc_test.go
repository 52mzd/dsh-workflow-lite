//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func TestTaskDocWrite(t *testing.T) {
	root := canonical(t.TempDir())
	for _, tt := range []struct{ cmd, doc string }{
		{"set -e; task=12-20-canvas\nspecrune task doc \"$task\" prd --set --stdin <<'PRD'\nbody\nspecrune task start other\nPRD\n", "prd"},
		{"cat input | specrune task doc .specrune/tasks/12-20-canvas design --set --stdin", "design"},
		{"specrune task doc --repo . tasks/12-20-canvas implement --stdin --set --json", "implement"},
		{fmt.Sprintf("specrune task doc %q prd --set --stdin", filepath.Join(root, ".specrune/tasks/12-20-canvas")), "prd"},
		{"specrune task doc 12-20-canvas prd --show", ""},
		{"specrune task doc 12-20-canvas --refresh", ""},
		{"specrune task doc 12-20-canvas prd --stdin", ""},
		{"specrune task doc 12-20-canvas review --set --stdin", ""},
		{"specrune task doc 12-20-canvas prd --set --stdin --repo=..", ""},
		{"specrune task doc ../projects/.specrune/tasks/12-20-canvas prd --set --stdin", ""},
		{"specrune task doc $UNKNOWN prd --set --stdin", ""},
		{"echo 'specrune task doc 12-20-canvas prd --set --stdin'", ""},
	} {
		var want []string
		if tt.doc != "" {
			want = []string{"tee '.specrune/tasks/12-20-canvas/" + tt.doc + ".md'"}
		}
		if got := WorkspaceCommands(tt.cmd, root, root); !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", tt.cmd, got, want)
		}
	}
}

func TestTaskDocBeforeBinding(t *testing.T) {
	q := workspace(t, "codex", "demo")
	q.Bound = 3000
	path := filepath.Join(t.TempDir(), "example")
	t.Setenv("CODEX_HOME", path)
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"demo","cwd":%q}}`+"\n", q.Root)
	appendBytes(t, filepath.Join(path, "sessions/2026/12/20/rollout-2026-12-20T01-02-03-demo.jsonl"), []byte(header+
		codexCall(1000, "specrune task doc 12-20-other prd --set --stdin")+
		codexCall(2000, "specrune task doc 12-20-canvas prd --set --stdin")+
		codexCall(3000, "specrune task start 12-20-canvas")))
	got := New().Read(q)
	if len(got.Events) != 2 || got.Events[0].Command != "tee '.specrune/tasks/12-20-canvas/prd.md'" {
		t.Fatalf("task-scoped events: %#v", got.Events)
	}
}
