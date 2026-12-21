//go:build (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Only the two disposable command fixtures installed by executionHarness
// emit these events. Prompt text on its own must never become a phase.
func simulatePhaseRead(source string) string {
	command := `const command = lastPrompt.match(/^specrune context --mode phase --step \d+\.\d+$/m)?.[0]
      if (command) {
        if (dsh) {
          event('tool/call', {turn:1, step:1, name:'bash', callId:'s', arguments:{command}})
          event('tool/result', {turn:1, step:1, message:{role:'tool', toolCallId:'s', isError:false, content:[{type:'text',text:'ok'}]}})
        } else {
          const item = {type:'commandExecution', id:'s', command}
          notify('item/started', {item})
          notify('item/completed', {item:{...item, status:'completed', exitCode:0}})
        }
      }
      `
	const before = "if (lastPrompt === 'phase') {"
	return strings.ReplaceAll(source, before, command+before)
}

func TestRelayGuide(t *testing.T) {
	for _, change := range []string{"confirmation", "handoff", "unchanged"} {
		t.Run(change, func(t *testing.T) {
			var fixture func(string) string
			if change == "unchanged" {
				fixture = simulatePhaseRead
			}
			c := executionHarnessWithClient(t, fixture)
			c.window.ws.setHistoryDir(t.TempDir())
			guidePath := filepath.Join(c.root, ".specrune/workflow.md")
			const original = "#### 2.1 Implement\n#### 2.2 Review\nRead the source.\n"
			update := func() { bindingFile(t, guidePath, original+"Also check tests.\n") }
			bindingFile(t, guidePath, original)
			v, err := c.invoke("studio_workflow_doc", map[string]any{"root": c.root, "withRevision": true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			guide := v.(relayGuide)
			if guide.Markdown != original || guide.Revision == "" {
				t.Fatal(guide)
			}
			rows, err := c.window.ws.entries()
			if err != nil || len(rows) != 1 {
				t.Fatal(rows, err)
			}
			p := c.relay()
			p.GuideRevision = guide.Revision
			if _, err := c.invoke("studio_relay", p, nil); err == nil || !strings.Contains(err.Error(), "关联") {
				t.Fatal("missing task", err)
			}
			p.Task, p.Generation = rows[0].ID, rows[0].Generation
			p.Stages[0].Role = "implement"
			p.Stages[0].Prompt = "specrune context --mode phase --step 2.1"
			p.Stages[1].Prompt = "specrune context --mode phase --step 2.2"
			_, err = c.invoke("studio_relay", p, func(string) int {
				if change == "confirmation" {
					update()
				}
				return 0
			})
			if change == "confirmation" {
				if err == nil || !strings.Contains(err.Error(), "工作流已变更") {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(c.root, "sent")); !os.IsNotExist(err) {
					t.Fatal("started after guide change", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			approval := c.waiting("approval")
			if !strings.Contains(c.sent(), p.Stages[0].Prompt) || !strings.Contains(c.sent(), "compiled fixture") {
				t.Fatal(c.sent())
			}
			if err := c.reply(approval.ID, true); err != nil {
				t.Fatal(err)
			}
			handoff := c.waiting("handoff")
			checkGraph := func(host, cursor string, count int) {
				t.Helper()
				progress, err := c.window.ws.managedSessions(rows, nil)
				if err != nil || len(progress) != 1 || progress[0].Host != host {
					t.Fatal("expected one managed task", progress, err)
				}
				var o observation
				if json.Unmarshal(progress[0].External, &o) != nil || o.Cursor != cursor || len(o.Steps) != count {
					t.Fatalf("unexpected graph data: %s", progress[0].External)
				}
			}
			if change == "unchanged" {
				checkGraph("codex", "2.1", 1)
			} else if progress, err := c.window.ws.managedSessions(rows, nil); err != nil || len(progress) != 0 {
				t.Fatal("prompt alone advanced the graph", err, progress)
			}
			if change == "handoff" {
				update()
			}
			if err := c.reply(handoff.ID, true); err != nil {
				t.Fatal(err)
			}
			if change == "handoff" {
				c.completed("failed")
				if strings.Contains(c.sent(), p.Stages[1].Prompt) {
					t.Fatal("dispatched after guide change")
				}
				return
			}
			review := c.waiting("approval")
			if !strings.Contains(c.sent(), p.Stages[1].Prompt) || !strings.Contains(c.sent(), "compiled fixture") || !strings.HasSuffix(c.sent(), "hello") {
				t.Fatal(c.sent())
			}
			if err := c.reply(review.ID, false); err != nil {
				t.Fatal(err)
			}
			report := c.completed("finished")
			checkGraph("dsh", "2.2", 2)
			if len(report.Steps) != 2 || report.Steps[1].Session == "" || report.Generation != p.Generation {
				t.Fatal(report)
			}
		})
	}
}
