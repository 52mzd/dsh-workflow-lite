//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiResumeMetadataChain(t *testing.T) {
	root := canonical(t.TempDir())
	turn := fmt.Sprintf(`{"type":"session","version":3,"id":%q,"cwd":%q,"timestamp":"2026-12-25T00:00:00Z"}
{"type":"message","id":"11111111","parentId":null,"timestamp":"2026-12-25T00:00:01Z","message":{"role":"user"}}
{"type":"message","id":"22222222","parentId":"11111111","timestamp":"2026-12-25T00:00:02Z","message":{"role":"assistant","stopReason":"stop"}}
`, testPi, root)
	model := func(parent string) string {
		return fmt.Sprintf(`{"type":"model_change","id":"33333333","parentId":%q,"timestamp":"2026-12-25T00:00:03Z","provider":"local","modelId":"test"}`, parent)
	}
	info := func(id, name string) string {
		return fmt.Sprintf("\n"+`{"type":"session_info","id":%q,"parentId":"33333333","timestamp":"2026-12-25T00:00:04Z","name":%q}`, id, name)
	}
	for _, tc := range []struct {
		name, tail string
		allow      bool
	}{
		{"same assistant", model("22222222"), true},
		{"same assistant through metadata", model("22222222") + info("44444444", "test"), true},
		{"reparented to user", model("11111111"), false},
		{"reparented below leaf", model("11111111") + info("44444444", "test"), false},
		{"missing parent", `{"type":"model_change","id":"33333333"}`, false},
		{"missing id", `{"type":"model_change","parentId":"22222222"}`, false},
		{"duplicate id", model("22222222") + info("22222222", "test"), false},
		{"outside bounded tail", model("22222222") + info("44444444", strings.Repeat("x", 1<<20)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
			path := filepath.Join(piHome(), piFolder(root), "2026-12-25_"+testPi+".jsonl")
			appendBytes(t, path, []byte(turn))
			before, err := InspectResume(root, "pi", testPi)
			if err != nil {
				t.Fatal(err)
			}
			appendBytes(t, path, []byte(tc.tail+"\n"))
			after, err := InspectResume(root, "pi", testPi)
			if tc.allow {
				if err != nil || !before.Matches(after) {
					t.Fatalf("lost approval for the same assistant: %v", err)
				}
			} else if !errors.Is(err, ErrSessionUnknown) || before.Matches(after) {
				t.Fatalf("unverified branch: matched=%t, err=%v", before.Matches(after), err)
			}
		})
	}
}
