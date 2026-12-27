//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"path/filepath"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

func TestRingManagedVisitsThroughWorkflowHost(t *testing.T) {
	for _, key := range []string{"HOME", "DSH_HOME", "CODEX_HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	h, err := upstream.Start("node", script, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	checkRingManagedVisits(t, h)
}
