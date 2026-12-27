//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

func TestObservedBindingsDistinguishPeerRuns(t *testing.T) {
	p := newReceiptProject(t)
	first := p.bind(t, "pi_first", "alpha")
	second := p.bind(t, "pi_second", "alpha")
	generation := p.feed.LiveBindings(p.root, []string{"pi_first"})["pi_first"].Generation
	owners := func() map[string]ObservedBinding {
		t.Helper()
		_, bindings, err := p.feed.EntriesWithBindings(t.Context(), p.root)
		if err != nil {
			t.Fatal(err)
		}
		byKey := make(map[string]ObservedBinding)
		for _, b := range bindings[generation] {
			byKey[b.Key] = b
		}
		return byKey
	}
	before := owners()
	if len(before) != 2 || before["pi_first"].Host != "pi" || before["pi_second"].Host != "pi" {
		t.Fatal("missing distinct sessions on one host")
	}
	first.Kind = "stop"
	p.add(first)
	p.add(second)
	if after := owners(); len(after) != 1 || after["pi_second"] != before["pi_second"] {
		t.Fatal("stop or heartbeat changed the surviving run")
	}
	p.bind(t, "pi_first", "alpha")
	if after := owners(); len(after) != 2 || after["pi_first"] == before["pi_first"] || after["pi_second"] != before["pi_second"] {
		t.Fatal("replacement matched the retired run or displaced its peer")
	}
}

func stopDuringLiveRead(p *receiptProject, owner receipts.Event) *Feed {
	reads := 0
	return NewObservedFeed(receiptReaderFunc(func(ctx context.Context, root string) (receipts.Window, error) {
		reads++
		if reads == 2 {
			owner.Kind = "stop"
			p.add(owner)
		}
		return p.read(ctx, root)
	}))
}

func TestLiveSelectionRequiresSurvivingOwner(t *testing.T) {
	for _, hosts := range [][2]string{{"pi", "dsh"}, {"opencode", "codex"}} {
		t.Run(hosts[0], func(t *testing.T) {
			p := newReceiptProject(t)
			key := hosts[0] + "_live"
			owner := p.bind(t, key, "alpha")
			p.visit(owner, "2.1", "succeeded", "", 0)
			p.write(pointer+hosts[1]+"_idle.json", fmt.Sprintf(`{"current_task":%q}`, owner.TaskRef))
			feed := stopDuringLiveRead(p, owner)
			entries, rows, err := feed.ReadLive(p.root, "", []string{key})
			if err != nil || len(entries)+len(rows) != 0 {
				t.Fatalf("idle %s kept stopped %s selected: entries=%d rows=%d err=%v", hosts[1], hosts[0], len(entries), len(rows), err)
			}
		})
	}
}

func TestLiveSelectionPreservesExplicitScope(t *testing.T) {
	for _, mode := range []string{"managed", "temporary", "another receipt", "ordinary live", "unselected receipt"} {
		t.Run(mode, func(t *testing.T) {
			p := newReceiptProject(t)
			owner := p.bind(t, "pi_main", "alpha")
			p.visit(owner, "2.1", "succeeded", "", 0)
			ctx := t.Context()
			entry := p.feed.LiveBindings(p.root, []string{"pi_main"})["pi_main"]
			sessions := []string{"pi_main"}
			generation, wantHost, wantRows := "", "", 0
			wantCount := 1
			switch mode {
			case "managed":
				generation = entry.Generation
			case "temporary", "unselected receipt":
				wantCount = 0
				if mode == "temporary" {
					generation = entry.Generation
				}
				p.bind(t, "opencode_alt", "alpha")
			case "another receipt":
				oc := p.bind(t, "opencode_alt", "alpha")
				p.visit(oc, "2.3", "succeeded", "", 0)
				sessions = append(sessions, "opencode_alt")
				wantHost, wantRows = "opencode", 1
				p.write(pointer+"codex_idle.json", `{"current_task":"alpha"}`)
			case "ordinary live":
				p.write(pointer+"codex_live.json", `{"current_task":"alpha","last_seen_at":"2026-01-01T00:00:00Z"}`)
				p.write(pointer+"dsh_idle.json", `{"current_task":"alpha"}`)
				sessions = append(sessions, "codex_live")
				wantHost = "codex"
			}
			feed := stopDuringLiveRead(p, owner)
			read := feed.ReadLiveContext
			if mode == "temporary" {
				read = feed.ReadLiveBoundContext
			}
			entries, rows, err := read(ctx, p.root, generation, sessions, nil)
			if err != nil || len(entries) != wantCount || len(rows) != wantRows || len(entries) > 0 && entries[0].Host != wantHost {
				t.Fatalf("wrong surviving owner: entries=%d rows=%d err=%v want %d/%d host=%q", len(entries), len(rows), err, wantCount, wantRows, wantHost)
			}
		})
	}
}

func TestLiveSelectionRechecksOrdinaryPeer(t *testing.T) {
	for _, mode := range []string{"redirect", "recreate", "restricted"} {
		t.Run(mode, func(t *testing.T) {
			p := newReceiptProject(t)
			pi := p.bind(t, "pi_live", "alpha")
			p.write(pointer+"codex_peer.json", `{"current_task":"alpha"}`)
			keys := []string{"pi_live", "codex_peer"}
			var only []string
			if mode == "restricted" {
				only = keys[:1]
			}
			changed := false
			bound := func(Entry) {
				changed = true
				switch mode {
				case "redirect":
					p.write(pointer+"codex_peer.json", `{"current_task":"beta"}`)
				case "recreate":
					dir := filepath.Join(p.root, pi.TaskRef)
					if err := os.Rename(dir, dir+"-old"); err != nil {
						t.Fatal(err)
					}
					p.write("tasks/alpha/task.json", `{"status":"in_progress"}`)
				case "restricted":
					only[0] = "codex_peer" // a caller mutation cannot widen a preview
				}
			}
			feed := stopDuringLiveRead(p, pi)
			entries, rows, err := feed.readLive(t.Context(), p.root, "", keys, only, bound, nil)
			if err != nil || !changed || len(entries)+len(rows) > 0 {
				t.Fatalf("a stale or unauthorized peer took over: entries=%d rows=%d bound=%t err=%v", len(entries), len(rows), changed, err)
			}
		})
	}
}

func TestLiveSelectionKeepsRegisteredHistorySeparate(t *testing.T) {
	p := newReceiptProject(t)
	pi := p.bind(t, "pi_live", "alpha")
	p.visit(pi, "2.1", "succeeded", "", 0)
	p.write(pointer+"dsh_idle.json", `{"current_task":"alpha"}`)
	dir := filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite", "projections")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprintf(`{"task":{"repoRoot":%q,"taskRef":%q},"savedAt":%q,"session":"session-idle","cursor":{"seq":1,"time":1000},"steps":[{"id":"1.1","at":1000}],"document":{"nodes":[],"edges":[]}}`, p.root, pi.TaskRef, time.Now().UTC().Add(time.Second).Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(dir, "alpha.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	keys := []string{"pi_live"}
	entries, rows, err := p.feed.ReadLive(p.root, "", keys)
	if err != nil || len(entries) != 1 || entries[0].Host != "pi" || len(rows) != 2 || rows[0].Host != "dsh" || rows[1].Host != "pi" {
		t.Fatal("registered read must retain DSH history while Pi is live", err, entries, len(rows))
	}
	gen := entries[0].Generation
	_, rows, err = p.feed.ReadSnapshot(t.Context(), p.root, gen, keys, nil)
	if err != nil || len(rows) != 1 || rows[0].Host != "pi" {
		t.Fatal("temporary snapshot widened to DSH history", err, len(rows))
	}
	feed := stopDuringLiveRead(p, pi)
	entries, rows, err = feed.ReadSnapshot(t.Context(), p.root, gen, nil, nil)
	if err != nil || len(entries) != 1 || entries[0].Generation != gen || len(rows) != 1 || rows[0].Host != "dsh" {
		t.Fatal("explicit registered snapshot lost DSH history after Pi stopped", err, entries, len(rows))
	}
}
