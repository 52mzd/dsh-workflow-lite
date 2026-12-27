package runner

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner/testclient"
)

// Opt in with absolute WL_TEST_OPENCODE and/or WL_TEST_PI executable paths.
// Set WL_TEST_PI_EXTENSION to the unpacked specrune-pi package/src/extension.ts
// to repeat the Pi scenario with the user's host extension loaded as well.
// Neither client may read normal user sessions or contact a provider.
func TestInteractiveInstalledClients(t *testing.T) {
	for _, name := range []string{"opencode", "pi", "pi-extension"} {
		t.Run(name, func(t *testing.T) {
			host, _, withExtension := strings.Cut(name, "-")
			extension := os.Getenv("WL_TEST_PI_EXTENSION")
			if withExtension && extension == "" {
				t.Skip("set WL_TEST_PI_EXTENSION to include the SpecRune Pi plugin")
			}
			key := "WL_TEST_" + strings.ToUpper(host)
			exe := os.Getenv(key)
			if exe == "" {
				t.Skip("set " + key + " to run the installed CLI")
			}
			if !filepath.IsAbs(exe) {
				t.Fatal("expected full path to client")
			}
			if _, err := exec.LookPath("specrune"); err != nil {
				t.Fatal("installed client integration requires the SpecRune CLI")
			}
			root := testclient.Isolate(t)
			m := testclient.New(t)
			m.Configure(t, host)
			if withExtension {
				if !filepath.IsAbs(extension) {
					t.Fatal("expected full path to Pi extension")
				}
				source, err := os.ReadFile(extension)
				if err != nil {
					t.Fatal(err)
				}
				dir := filepath.Join(os.Getenv("PI_CODING_AGENT_DIR"), "extensions")
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "specrune.ts"), source, 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
			project := filepath.Join(root, "workspace")
			if err := os.MkdirAll(filepath.Join(project, ".specrune"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(project, ".specrune", "workflow.md"), []byte("#### 2.1 Implement\n\nVerify this step.\n"), 0600); err != nil {
				t.Fatal(err)
			}
			token := rand.Text()
			turn := Turn{Engine: host, Executable: exe, Workspace: project, Prompt: "Remember " + token, Model: testclient.ModelID}
			var id, text, phases string
			var accepted, approved int
			allow := true
			const phase = "specrune context --mode phase --step 2.1"
			h := Hooks{
				Session: func(s string) error {
					if id != "" && id != s {
						return errors.New("wrong resumed id")
					}
					id = s
					return nil
				},
				Accepted: func() error { accepted++; return nil },
				Output:   func(s string) { text = s },
				Phase:    func(step string) { phases += step },
				Ask: func(_ context.Context, q Question) (Reply, error) {
					if q.Kind != "approval" || !strings.Contains(q.Message, phase) {
						return Reply{}, errors.New("wrong approval")
					}
					approved++
					return Reply{Allow: allow}, nil
				},
			}
			m.Reply("first-result", phase)
			if err := interact(ctx, turn, h); err != nil {
				t.Fatalf("new: %v, requests=%d approved=%d accepted=%d", err, len(m.Requests()), approved, accepted)
			}
			if id == "" || text != "first-result" || accepted != 1 || approved != 1 || phases != "2.1" {
				t.Fatalf("first turn: id=%q text=%q accepted=%d approved=%d steps=%q", id, text, accepted, approved, phases)
			}
			turn.Resume = id
			if host == "pi" {
				files, err := filepath.Glob(filepath.Join(os.Getenv("PI_CODING_AGENT_DIR"), "sessions", "*", "*_"+id+".jsonl"))
				if err != nil || len(files) != 1 {
					t.Fatalf("Pi session file not found %v", err)
				}
				turn.SessionFile = files[0]
			}
			turn.Prompt = "Read prior result"
			m.Reply("second-result", "")
			if err := interact(ctx, turn, h); err != nil {
				t.Fatal("resume:", err)
			}
			requests := m.Requests()
			if len(requests) != 3 || !strings.Contains(requests[2], token) || !strings.Contains(requests[2], "first-result") || text != "second-result" || accepted != 2 || approved != 1 || phases != "2.1" {
				t.Fatalf("session history or approval mismatch: %d requests, answer=%q accepted=%d approved=%d steps=%q", len(requests), text, accepted, approved, phases)
			}
			if withExtension {
				for _, i := range []int{0, 2} {
					if !strings.Contains(requests[i], "</specrune-context>") || !strings.Contains(requests[i], "<specrune-dispatch>") {
						t.Fatalf("Pi plugin did not inject the project context on request %d", i+1)
					}
				}
			}
			allow = false
			turn.Prompt = "Do not run"
			m.RequestOnly(phase)
			if err := interact(ctx, turn, h); !errors.Is(err, errToolDeclined) || approved != 2 || phases != "2.1" {
				t.Fatalf("denied: %v, approved=%d steps=%q", err, approved, phases)
			}
			// Use a shell builtin and an inert marker in the disposable project.
			// A private argument must be refused before it can reach any UI hook,
			// even when the user would otherwise approve the request.
			asked, exposed := false, false
			h.Ask = func(context.Context, Question) (Reply, error) {
				asked = true
				return Reply{Allow: true}, nil
			}
			h.Output = func(s string) { exposed = exposed || strings.Contains(s, "SYNTHETIC") }
			turn.Prompt = "Check private argument handling"
			m.RequestOnly("printf '%s' --user demo:SYNTHETIC > approval-marker")
			err := interact(ctx, turn, h)
			_, statErr := os.Stat(filepath.Join(project, "approval-marker"))
			if !errors.Is(err, errToolDeclined) || asked || exposed || !errors.Is(statErr, os.ErrNotExist) || phases != "2.1" {
				t.Fatalf("private request: declined=%t asked=%t exposed=%t marker absent=%t", errors.Is(err, errToolDeclined), asked, exposed, errors.Is(statErr, os.ErrNotExist))
			}
			t.Log("verified original session, single-use approval, explicit denial and private request refused before UI")
		})
	}
}
