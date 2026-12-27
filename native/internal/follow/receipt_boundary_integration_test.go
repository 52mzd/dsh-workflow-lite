//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package follow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

// Native logs can still support an explicit relay. Neither an active client
// nor a verified pointer entitles an observer to use those logs as receipts.
func TestObservedFeedNeedsReceipts(t *testing.T) {
	for _, client := range []struct{ host, id, version string }{
		{"pi", "9977c5e3-6a21-4d98-8d58-349b19442bba", "v3"},
		{"opencode", "ses_abcdef0123456789ABCDEF", "v1"},
		{"opencode", "ses_abcdef0123456789ABCDEF", "v2"},
	} {
		t.Run(client.host+"/"+client.version, func(t *testing.T) {
			p := newReceiptProject(t)
			key := client.host + "_" + client.id
			at := time.Now().UnixMilli()
			p.write(pointer+key+".json", fmt.Sprintf(`{"current_task":".specrune/tasks/alpha","last_seen_at":%q,"platform":%q,"current_run":null}`, time.UnixMilli(at).UTC().Format(time.RFC3339), client.host))
			if client.host == "pi" {
				piReceipt(t, p.root, client.id, at, at+10, "2.3")
			} else {
				openCodeReceipt(t, p.root, client.id, client.version, at, at+10, "2.3")
			}
			candidates, err := BindingCandidates(p.root)
			if err != nil || len(candidates) != 1 || candidates[0].Session != client.id || candidates[0].Entry.ID != "alpha" {
				t.Fatal("manual candidate missing", len(candidates), err)
			}
			manual := NewFeed()
			_, rows, err := manual.Read(p.root)
			if err != nil || len(rows) != 1 || !strings.Contains(string(rows[0].External), "2.3") {
				t.Fatal("native relay did not read the fixture", len(rows), err)
			}
			if len(manual.LiveBindings(p.root, []string{key})) != 0 {
				t.Error("manual history activated the session")
			}
			generation := candidates[0].Entry.Generation
			static := func(reason string, f *Feed) {
				t.Helper()
				entries, rows, err := f.Read(p.root)
				if err != nil || len(entries) != 2 || len(rows) != 0 {
					t.Errorf("%s: got %d tasks, %d reports, %v, want two static tasks", reason, len(entries), len(rows), err)
				}
				list, err := f.EntriesContext(t.Context(), p.root)
				if err != nil || len(list) != 2 {
					t.Errorf("%s: lost tasks in workspace, %v", reason, err)
				}
				for _, e := range append(entries, list...) {
					if e.Active || e.Host != "" || e.ReceiptSource != "" || e.ReceiptVersion != "" || e.ReceiptStep != "" {
						t.Errorf("%s: selected a native turn", reason)
					}
				}
				keys := []string{key}
				if len(f.LiveBindings(p.root, keys)) != 0 {
					t.Errorf("%s: selected a native binding", reason)
				}
				if live, rows, err := f.ReadLive(p.root, "", keys); err != nil || len(live)+len(rows) != 0 {
					t.Errorf("%s: followed a native session", reason)
				}
				if preview, rows, err := f.ReadBound(p.root, generation, keys); err != nil || len(preview)+len(rows) != 0 {
					t.Errorf("%s: granted a temporary preview", reason)
				}
				if history, rows, err := f.ReadSnapshot(t.Context(), p.root, generation, nil, nil); err != nil || len(history) != 1 || history[0].Generation != generation || len(rows) != 0 {
					t.Errorf("%s: registered snapshot returned %d tasks, %d reports, %v", reason, len(history), len(rows), err)
				}
			}
			static("no reader", NewObservedFeed(nil))
			var issue error
			feed := NewObservedFeed(receiptReaderFunc(func(ctx context.Context, root string) (receipts.Window, error) {
				if issue != nil {
					return receipts.Window{}, issue
				}
				return p.read(ctx, root)
			}))
			initial := p.window
			p.window.Epoch, p.window.Events = "", []receipts.Event{}
			static("empty window", feed)
			p.window = initial
			for _, err := range []error{receipts.ErrMissing, receipts.ErrUnavailable, receipts.ErrInvalid} {
				issue = err
				static(issue.Error(), feed)
			}
			issue = nil
			owner := p.bind(t, key, "alpha")
			p.visit(owner, "2.1", "succeeded", "", 0)
			saved := p.window
			p.window.Repo = ""
			static("missing repository", feed)
			p.window = saved
			p.window.Epoch = ""
			static("missing epoch", feed)
			p.window = saved
			current := feed.LiveBindings(p.root, []string{key})[key]
			_, rows, err = feed.Read(p.root)
			var report observation
			if !current.Active || current.Generation != generation || current.ReceiptSource == "" || err != nil || len(rows) != 1 ||
				json.Unmarshal(rows[0].External, &report) != nil || report.Receipt != "succeeded" || len(report.Steps) != 1 || report.Steps[0].ID != "2.1" {
				t.Fatal("valid receipt was lost or mixed with native history", len(rows), err)
			}
			issue = receipts.ErrMissing
			static("signal lost", feed)
			if feed.ReceiptsCurrent(t.Context(), p.root, current) {
				t.Error("receipt survived loss of its source")
			}
		})
	}
}

// F16. A session switches to beta through a project link, repeats that
// binding directly, then returns to alpha. Removing the link cannot move
// beta's repair to alpha or create any other progress from the native log.
func TestObservedProjectLinkHistory(t *testing.T) {
	p := newReceiptProject(t)
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	link := filepath.Join(p.root, "here")
	if err := os.Symlink(p.root, link); err != nil {
		t.Skip("project symlinks unavailable", err)
	}
	const id = "9977c5e3-6a21-4d98-8d58-349b19442bba"
	const key = "pi_" + id
	const start = "specrune task start .specrune/tasks/"
	const phase = "specrune context --mode phase --step "
	folder := "--" + strings.NewReplacer("/", "-", ":", "-").Replace(strings.TrimPrefix(filepath.ToSlash(p.root), "/")) + "--"
	file := filepath.Join(os.Getenv("PI_CODING_AGENT_DIR"), "sessions", folder, "session_"+id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Format(time.RFC3339Nano)
	var log strings.Builder
	fmt.Fprintf(&log, `{"type":"session","version":3,"id":%q,"cwd":%q,"timestamp":%q}
{"type":"message","id":"1","timestamp":%q,"message":{"role":"user"}}
`, id, p.root, at, at)
	for i, command := range []string{start + "alpha", phase + "2.1", start + "beta --repo ./here --json", phase + "2.3", start + "beta", start + "alpha", phase + "2.2"} {
		if command == start+"alpha" {
			p.write(pointer+key+".json", fmt.Sprintf(`{"current_task":".specrune/tasks/alpha","last_seen_at":%q,"platform":"pi","current_run":null}`, time.Now().UTC().Format(time.RFC3339)))
		}
		at = time.Now().UTC().Format(time.RFC3339Nano)
		index := 2*i + 2
		output := "ok"
		if strings.HasSuffix(command, "--json") {
			output = `{"taskRef":".specrune/tasks/beta","degraded":false}`
		}
		fmt.Fprintf(&log, `{"type":"message","id":"%d","parentId":"%d","timestamp":%q,"message":{"role":"assistant","stopReason":"toolUse","content":[{"type":"toolCall","id":"op%d","name":"bash","arguments":{"command":%q}}]}}
{"type":"message","id":"%d","parentId":"%d","timestamp":%q,"message":{"role":"toolResult","toolCallId":"op%d","toolName":"bash","isError":false,"content":[{"type":"text","text":%q}]}}
`, index, index-1, at, index, command, index+1, index, at, index, output)
	}
	if err := os.WriteFile(file, []byte(log.String()), 0600); err != nil {
		t.Fatal(err)
	}
	missing := receiptReaderFunc(func(context.Context, string) (receipts.Window, error) {
		return receipts.Window{}, receipts.ErrMissing
	})
	warm := NewObservedFeed(missing)
	check := func(stage string) {
		t.Helper()
		for _, f := range []*Feed{warm, NewObservedFeed(missing)} {
			entries, rows, err := f.Read(p.root)
			if err != nil || len(entries) != 2 {
				t.Fatalf("%s: missing static tasks, %v", stage, err)
			}
			for _, row := range rows {
				var report observation
				if err := json.Unmarshal(row.External, &report); err != nil {
					t.Fatal(err)
				}
				var steps []string
				for _, step := range report.Steps {
					steps = append(steps, step.ID)
				}
				t.Errorf("%s: native log supplied %s steps %v without a receipt", stage, row.Task, steps)
			}
		}
	}
	check("original")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	check("removed")
	if err := os.Symlink(p.root, link); err != nil {
		t.Fatal(err)
	}
	check("recreated")
}

// The same session can return to the same physical task. Reuse the
// workflow service across the switch to catch stale progress in both layers.
func TestObservedReceiptReturnsToTask(t *testing.T) {
	for _, host := range []string{"pi", "opencode"} {
		t.Run(host, func(t *testing.T) {
			p := newReceiptProject(t)
			key := host + "_fixture"
			rpc := feedRPCWith(t, p.root, p.feed)
			check := func(slug, step string) Entry {
				t.Helper()
				entry := p.feed.LiveBindings(p.root, []string{key})[key]
				ids := observedRuns(t, rpc)
				if !entry.Active || entry.ID != slug || entry.ReceiptStep != step || len(ids) != 1 {
					t.Fatal("wrong active run", entry.ID, entry.ReceiptStep, len(ids))
				}
				if got := loadObservedState(t, rpc, ids[entry.Ref]).starts(); len(got) != 1 || got[0] != step {
					t.Fatalf("%s inherited visits %v, want only %s", slug, got, step)
				}
				return entry
			}
			alpha := p.bind(t, key, "alpha")
			p.visit(alpha, "2.1", "succeeded", "", 0)
			first := check("alpha", "2.1")
			beta := p.bind(t, key, "beta")
			p.visit(beta, "2.3", "succeeded", "", 0)
			second := check("beta", "2.3")
			repeat := beta
			repeat.Kind, repeat.Source = "bind", "cli"
			p.add(repeat)
			if current := check("beta", "2.3"); current.ReceiptSource != second.ReceiptSource {
				t.Fatal("repeat bind changed runs")
			}
			back := p.bind(t, key, "alpha")
			p.visit(back, "2.2", "succeeded", "green", 1)
			last := check("alpha", "2.2")
			if first.Generation != last.Generation || first.ReceiptSource == last.ReceiptSource ||
				p.feed.ReceiptsCurrent(t.Context(), p.root, first) || p.feed.ReceiptsCurrent(t.Context(), p.root, second) {
				t.Fatal("a former run still owns the current task")
			}
		})
	}
}
