//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMonitorDialogueOversizedPolls(t *testing.T) {
	h := &mockHost{result: []byte(`{"steps":[{"id":"2.2"}],"owners":["codex_s"],"visits":[{"id":"2.2","at":30}],"canvas":{}}`)}
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	e := db.known[item.ID].entry
	putDocument(t, dir, ".runtime/sessions/codex_s.json", `{"current_task":"12-22-data"}`)
	codexLog(t, scope.Current, "s", 20)
	path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions", "s.jsonl")
	appendLog := func(text string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	const extra = 8192
	appendLog(strings.Repeat(visibleMessage("one", "review", 32, false), extra))
	scope.Active = func(context.Context) []Target {
		return []Target{{Path: scope.Current, Sessions: []string{"codex_s"}}}
	}
	q := StepRequest{Root: scope.Current, Generation: e.Generation, Ref: e.Ref, Temporary: true, StepID: "2.2", At: 30}
	if ready, err := db.WarmMonitor(t.Context(), scope, q); ready || err != nil {
		t.Fatal("oversized dialogue marked ready", ready, err)
	}
	// Each parser loop checks cancellation once per line. With the events
	// already prepared, a second full pass would exceed this by two orders.
	read := func(name string, automatic bool) StepDialogue {
		t.Helper()
		checks := 0
		ctx := watchWarmRead{t.Context(), func() { checks++ }}
		q.Automatic = automatic
		got, err := db.ReadStep(ctx, scope, q)
		if err != nil {
			t.Fatal(err)
		}
		if automatic && (checks >= 128 || len(got.Messages) != 0) {
			t.Errorf("%s rescanned oversized dialogue: checks=%d messages=%d", name, checks, len(got.Messages))
		}
		if !automatic && (checks < extra || checks >= 2*extra) {
			t.Errorf("%s expected one explicit scan, checks=%d", name, checks)
		}
		t.Logf("%s: checks=%d messages=%d unchanged=%v", name, checks, len(got.Messages), got.Unchanged)
		q.Token, q.Previous = got.Token, got.Version
		return got
	}
	for range 2 {
		if got := read("preview", true); got.Unchanged || got.Note == "" {
			t.Fatal("preview claimed a previous selection")
		}
	}
	first := read("click", false)
	if len(first.Messages) != extra+1 || first.Messages[extra].Text != "review" {
		t.Fatalf("explicit selection missed the current turn, messages=%d", len(first.Messages))
	}
	for range 2 {
		if got := read("refresh", true); !got.Unchanged || got.Version != first.Version {
			t.Fatal("unchanged file dropped the selected turn")
		}
	}
	appendLog(visibleMessage("one", "addition", 33, false))
	if got := read("append", true); got.Unchanged || got.Version != nil {
		t.Fatal("retained a stale selection after append")
	}
	next := read("reopen", false)
	if len(next.Messages) != extra+2 || next.Messages[extra+1].Text != "addition" {
		t.Fatalf("reopen missed the suffix, messages=%d", len(next.Messages))
	}
	// Change only the projection. A file match alone cannot authorize
	// reuse when a late record closes the visit or makes it ambiguous.
	for _, tc := range []struct{ name, visits string }{
		{"step boundary", `{"id":"2.3","at":32}`},
		{"ambiguous", `{"id":"2.2","at":30}`},
	} {
		h.result = []byte(`{"steps":[{"id":"2.2"},{"id":"2.3"}],"owners":["codex_s","codex_s"],"visits":[{"id":"2.2","at":30},` + tc.visits + `],"canvas":{}}`)
		putDocument(t, dir, docTask+"/prd.md", tc.name)
		q.Token, q.Previous = next.Token, next.Version
		if got := read(tc.name, true); got.Unchanged || got.Version != nil || got.Note == "" {
			t.Fatalf("retained oversized selection after %s", tc.name)
		}
	}
}

func TestMonitorDialogueNineBindings(t *testing.T) {
	for _, kind := range []string{"oversized", "ordinary"} {
		t.Run(kind, func(t *testing.T) {
			h := &mockHost{result: []byte(`{"steps":[{"id":"2.2"}],"owners":["codex_a","codex_b","codex_h","codex_i"],"visits":[{"id":"2.2","at":30},{"id":"2.2","at":31},{"id":"2.2","at":37},{"id":"2.2","at":38}],"canvas":{}}`)}
			db, scope := fixture(t, h)
			dir, item := documentFixture(t, db, &scope)
			e := db.known[item.ID].entry
			q := StepRequest{Root: scope.Current, Generation: e.Generation, Ref: e.Ref, Temporary: true, StepID: "2.2", At: 38}
			var keys []string
			appendLog := func(id, body string) {
				t.Helper()
				path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions", id+".jsonl")
				f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if _, err := f.WriteString(strings.ReplaceAll(body, `"thread_id":"s"`, `"thread_id":"`+id+`"`)); err != nil {
					t.Fatal(err)
				}
			}
			for i, name := range "abcdefghi" {
				id := string(name)
				keys = append(keys, "codex_"+id)
				putDocument(t, dir, ".runtime/sessions/codex_"+id+".json", `{"current_task":"12-22-data"}`)
				codexLog(t, q.Root, id, int64(20+i))
				if id == "a" || id == "h" || id == "i" && kind == "oversized" {
					appendLog(id, strings.Repeat(visibleMessage("one", id, 40, false), 8192))
				} else {
					appendLog(id, strings.Repeat("\n", 1024))
				}
			}
			scope.Active = func(context.Context) []Target { return []Target{{Path: q.Root, Sessions: keys}} }
			// Prime all nine event cursors without loading any dialogue.
			missing := q
			missing.At = 99
			if d, err := db.ReadStep(t.Context(), scope, missing); err != nil || d.Token != "" || d.Total != 4 {
				t.Fatal("invalid projection fixture", d.Total, err)
			}
			if _, err := db.WarmMonitor(t.Context(), scope, q); err != nil {
				t.Fatal(err)
			}
			var checks int
			ctx := watchWarmRead{t.Context(), func() { checks++ }}
			bounded := func(label string) {
				t.Helper()
				if checks >= 512 {
					t.Errorf("%s rescanned a log, checks=%d", label, checks)
				}
				t.Logf("%s: checks=%d", label, checks)
				checks = 0
			}
			warm := func() {
				t.Helper()
				if _, err := db.WarmMonitor(ctx, scope, q); err != nil {
					t.Fatal(err)
				}
				bounded("warm A-H")
			}
			trail := func() {
				t.Helper()
				history, err := db.ReadMonitorTrail(ctx, scope, q, []MonitorVisit{{ID: q.StepID, At: 30}, {ID: q.StepID, At: 37}, {ID: q.StepID, At: 38}})
				if err != nil || len(history) != 3 || history[0].Text != "" || history[1].Text != "" {
					t.Fatal("unexpected history", history, err)
				}
				bounded("history A/H/I")
			}
			q.Automatic = true
			for range 2 {
				hover, err := db.ReadStep(ctx, scope, q)
				if err != nil || len(hover.Messages) != 0 || !strings.Contains(hover.Note, "查看") {
					t.Errorf("ninth hover should defer to a click, messages=%d note=%q err=%v", len(hover.Messages), hover.Note, err)
				}
				bounded("hover I")
				warm()
				trail()
			}
			q.Automatic = false
			click, err := db.ReadStep(ctx, scope, q)
			want := 1
			if kind == "oversized" {
				want = 8193
			}
			if err != nil || click.Token == "" || len(click.Messages) != want || (kind == "oversized") != (click.Version != nil) {
				t.Fatal("click could not select I", len(click.Messages), err)
			}
			if checks < 1024 || checks >= 2*max(want, 1024) {
				t.Errorf("expected exactly one scan on click, checks=%d", checks)
			}
			t.Logf("click I: checks=%d messages=%d", checks, len(click.Messages))
			checks = 0
			q.Automatic, q.Token, q.Previous = true, click.Token, click.Version
			for range 2 {
				warm()
				poll, err := db.ReadStep(ctx, scope, q)
				if err != nil || poll.Token != click.Token || (kind == "oversized" && !poll.Unchanged) ||
					(kind == "ordinary" && (len(poll.Messages) != 1 || poll.Messages[0].Text != "visible")) {
					t.Errorf("poll lost I: unchanged=%v messages=%d err=%v", poll.Unchanged, len(poll.Messages), err)
				}
				q.Previous = poll.Version
				bounded("poll I")
				trail()
			}
			appendLog("i", visibleMessage("one", "addition", 41, false))
			poll, err := db.ReadStep(ctx, scope, q)
			if err != nil || poll.Unchanged || (kind == "oversized" && len(poll.Messages) != 0) ||
				(kind == "ordinary" && (len(poll.Messages) != 2 || poll.Messages[1].Text != "addition")) {
				t.Errorf("wrong suffix handling: unchanged=%v messages=%d err=%v", poll.Unchanged, len(poll.Messages), err)
			}
			bounded("append I")
			keys = keys[:8]
			if revoked, err := db.ReadStep(ctx, scope, q); err != nil || revoked.Unchanged || revoked.Token != "" || len(revoked.Messages) != 0 {
				t.Fatalf("revoked I retained access: unchanged=%v messages=%d err=%v", revoked.Unchanged, len(revoked.Messages), err)
			}
		})
	}
}
