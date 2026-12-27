//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

// A1 and A2 have the same session, task and generation. The public window
// still describes A2 when the original pointer (or its parent) returns.
func TestReceiptBindingIntegrity(t *testing.T) {
	for _, mode := range []string{"restored", "preserved time", "old directory", "clipped directory"} {
		t.Run(mode, func(t *testing.T) {
			const key = "pi_main"
			p := newReceiptProject(t)
			first := p.bind(t, key, "alpha")
			p.visit(first, "2.1", "succeeded", "", 0)
			path := filepath.Join(p.root, ".specrune", pointer+key+".json")
			sessions := filepath.Dir(path)
			read := func() receiptPointer {
				t.Helper()
				data, err := os.ReadFile(path)
				var v receiptPointer
				if err != nil || json.Unmarshal(data, &v) != nil || v.Binding == "" {
					t.Fatal("missing pointer", err)
				}
				return v
			}
			old := read()
			target := path
			if strings.HasSuffix(mode, "directory") {
				target = sessions
			}
			if err := os.Rename(target, target+".old"); err != nil {
				t.Fatal(err)
			}
			middle := p.bind(t, key, "beta")
			p.visit(middle, "2.3", "succeeded", "", 0)
			current := p.bind(t, key, "alpha")
			if mode == "clipped directory" || mode == "preserved time" {
				// Retain the active event and completion but none of the binds.
				p.window.First = p.window.Seq
				p.window.Events = p.window.Events[len(p.window.Events)-1:]
			}
			p.visit(current, "1.1", "succeeded", "", 0)
			keys := []string{key}
			before := p.feed.LiveBindings(p.root, keys)[key]
			if before.ReceiptStep != "1.1" || current.Generation != first.Generation || current.Run == first.Run || read().Binding == old.Binding {
				t.Fatal("expected a distinct second binding on the same task")
			}

			// Make the change observable even on filesystems with coarse ticks.
			time.Sleep(20 * time.Millisecond)
			switch mode {
			case "preserved time":
				stamp, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				p.write(pointer+key+".json", strings.Replace(string(data), read().Binding, old.Binding, 1))
				if err := os.Chtimes(path, stamp.ModTime(), stamp.ModTime()); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.Rename(target, target+".new"); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(target+".old", target); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "old directory" {
				// Another session updates directory metadata, leaving the
				// intermediate bind as the visible contradiction for Pi.
				p.bind(t, "opencode_peer", "beta")
			}
			for _, feed := range []*Feed{p.feed, NewObservedFeed(p.read)} {
				entries, rows, err := feed.Read(p.root)
				if err != nil || len(entries) != 2 || len(rows) != 0 || len(feed.LiveBindings(p.root, keys)) != 0 ||
					feed.ReceiptsCurrent(t.Context(), p.root, before, key) {
					t.Fatalf("restored pointer inherited another binding: entries=%d rows=%d err=%v", len(entries), len(rows), err)
				}
			}
			live := ReceiptActivity(t.Context(), p.read, p.root)
			if mode == "old directory" {
				if len(live) != 1 || live[0].Host != "opencode" {
					t.Fatal("lost independent peer")
				}
			} else if len(live) != 0 {
				t.Fatal("reported stale activity")
			}
			next := first
			next.Run = evidence.WorkflowHash("fresh run")
			p.add(next)
			if entries := p.feed.LiveBindings(p.root, keys); len(entries) != 1 || entries[key].ReceiptStep != "" {
				t.Fatal("fresh heartbeat did not select an empty run")
			}
			p.visit(next, "2.3", "succeeded", "", 0)
			_, rows, err := p.feed.Read(p.root)
			var report observation
			if err != nil || len(rows) != 1 || json.Unmarshal(rows[0].External, &report) != nil ||
				len(report.Steps) != 1 || report.Steps[0].ID != "2.3" {
				t.Fatal("wrong history after reconnection")
			}
		})
	}
}
