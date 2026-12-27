//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

func TestActiveTargetsJoinReadOnlyClients(t *testing.T) {
	root, temporary := t.TempDir(), t.TempDir()
	for _, dir := range []string{root, temporary} {
		bindingFile(t, filepath.Join(dir, ".specrune", "workflow.md"), launcherGuide)
	}
	reg := launcherRegistry{roots: []string{root}}
	input := []evidence.Activity{
		{Host: "pi", Session: "p", Cwd: root},
		{Host: "opencode", Session: "session-o", Cwd: root},
		{Host: "pi", Session: "invalid/path", Cwd: root},
		{Host: "opencode", Session: "temp", Cwd: temporary},
	}
	rows := activeTargets(reg, nil, input)
	if len(rows) != 2 || rows[0].temporary || !slices.Equal(rows[0].sessions, []string{"opencode_session-o", "pi_p"}) ||
		!rows[1].temporary || rows[1].host != "opencode" || !slices.Equal(rows[1].sessions, []string{"opencode_temp"}) {
		t.Fatal("read-only clients do not identify their own roots", rows)
	}
	reg.registeredOnly = true
	if rows := activeTargets(reg, nil, input); len(rows) != 1 || rows[0].root != root {
		t.Fatal("registered-only monitor followed temporary activity", rows)
	}
	// Even a well-formed relay session ID is not evidence of a live
	// conversation or permission to open an unregistered workspace.
	reg.registeredOnly = false
	if got := activeTargets(reg, input); len(got) != 0 {
		t.Fatal("native client activity bypassed receipt verification", got)
	}
	if got := reg.discover(t.Context(), input, nil); len(got) != 0 {
		t.Fatal("relay identifiers bypassed receipt verification", got)
	}
}

// An active Pi turn in a subdirectory can locate the root for workflow.read.
// The only confirmed binding in this project belongs to OpenCode.
func TestNativeTurnOnlyDiscoversReceiptRoot(t *testing.T) {
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ws, win := receiptProject(t, "opencode")
	child := filepath.Join(ws.path, "src")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	const id = "12345678-1234-1234-1234-123456789abc"
	at := time.Now().UTC().Format(time.RFC3339Nano)
	folder := "--" + strings.NewReplacer("/", "-", ":", "-").Replace(strings.TrimPrefix(filepath.ToSlash(child), "/")) + "--"
	file := filepath.Join(os.Getenv("PI_CODING_AGENT_DIR"), "sessions", folder, "turn_"+id+".jsonl")
	bindingFile(t, file, fmt.Sprintf(`{"type":"session","version":3,"id":%q,"cwd":%q,"timestamp":%q}
{"type":"message","id":"1","timestamp":%q,"message":{"role":"user"}}
`, id, child, at, at))
	reader := evidence.NewActivityReader()
	reg := launcherRegistry{receipts: &receiptStub{read: func(_ context.Context, root string) (receipts.Window, error) {
		if root != ws.path {
			t.Error("read outside the independently discovered project")
		}
		return win, nil
	}}}
	discover := func() []launcherTarget {
		t.Helper()
		chats := reader.Scan(t.Context(), time.Now())
		return reg.discover(t.Context(), chats, reg.receiptRoots(chats))
	}
	if rows := discover(); len(rows) != 1 || !rows[0].temporary || rows[0].root != ws.path || rows[0].host != "opencode" ||
		!slices.Equal(rows[0].sessions, []string{"opencode_session-private"}) {
		t.Fatal("temporary discovery did not isolate the verified binding")
	}
	reg.registeredOnly = true
	if len(discover()) != 0 {
		t.Fatal("temporary project escaped the registered-only scope")
	}
	reg.registeredOnly = false
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if len(discover()) != 0 {
		t.Fatal("receipt retained its own grant after the native turn left")
	}
}
