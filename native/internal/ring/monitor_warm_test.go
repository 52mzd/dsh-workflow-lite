//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestWarmMonitorUsesOnlyLiveBindings(t *testing.T) {
	h := &mockHost{result: []byte(`{"steps":[{"id":"2.2"}],"owners":["codex_s","codex_idle"],"visits":[{"id":"2.2","at":30},{"id":"2.2","at":40}],"canvas":{}}`)}
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	e := db.known[item.ID].entry
	for _, id := range []string{"s", "idle"} {
		putDocument(t, dir, ".runtime/sessions/codex_"+id+".json", `{"current_task":"12-22-data"}`)
		codexLog(t, scope.Current, id, 20)
	}
	q := StepRequest{Root: scope.Current, Generation: e.Generation, Ref: e.Ref}
	// Even this registered project can prepare only an actual bound client.
	active := Target{Path: q.Root, Generation: e.Generation, Sessions: []string{"codex_unbound"}}
	scope.Active = func(context.Context) []Target { return []Target{active} }
	inactive := func(q StepRequest) {
		t.Helper()
		if ok, err := db.WarmMonitor(t.Context(), scope, q); ok || err != ErrInactive {
			t.Fatal("prepared an invalid or expired binding", ok, err)
		}
	}
	inactive(q)
	active.Sessions = []string{"codex_s"}
	wrong := q
	wrong.Ref += "-old"
	inactive(wrong)
	wrong = q
	wrong.Generation += "-old"
	inactive(wrong)
	if ok, err := db.WarmMonitor(t.Context(), scope, q); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if len(h.requests) != 0 || len(db.cache) != 0 || len(db.known) != 1 {
		t.Fatal("preparation projected a graph or granted a new task")
	}
	reject(t, db, scope, request{Route: "warm", ID: item.ID}, invalid)
	q.Temporary, q.StepID, q.At = true, "2.2", 40
	if out, err := db.ReadStep(t.Context(), scope, q); err != nil || out.Total != 1 || len(out.Messages) != 0 {
		t.Fatal("temporary preview borrowed an idle owner", out, err)
	}
	q.At = 30
	if out, err := db.ReadStep(t.Context(), scope, q); err != nil || len(out.Messages) != 1 || out.Messages[0].Text != "visible" {
		t.Fatal("prepared visit no longer readable", out, err)
	}
	// Lose the first binding in the middle of preparation, keeping another
	// conversation on this exact task. The former scope must not be reused.
	scope.Active = func(context.Context) []Target {
		target := active
		active.Sessions = []string{"codex_idle"}
		return []Target{target}
	}
	inactive(q)
}

type watchWarmRead struct {
	context.Context
	onCheck func()
}

func (c watchWarmRead) Err() error {
	c.onCheck()
	return c.Context.Err()
}

func TestWarmMonitorRechecksBetweenLogs(t *testing.T) {
	db, scope := fixture(t, nil)
	dir, item := documentFixture(t, db, &scope)
	s := db.known[item.ID]
	q := StepRequest{Root: scope.Current, Generation: s.entry.Generation, Ref: s.entry.Ref}
	scope.Monitor = &MonitorFeed{Root: q.Root, Identity: scope.Identity, Events: s.project.feed}
	for _, id := range []string{"a", "b"} {
		putDocument(t, dir, ".runtime/sessions/codex_"+id+".json", `{"current_task":"12-22-data"}`)
		codexLog(t, q.Root, id, 20)
	}
	checks := 0
	scope.Active = func(context.Context) []Target {
		checks++
		return []Target{{Path: q.Root, Sessions: []string{"codex_a", "codex_b"}}}
	}
	// A cold reader installs each cursor after opening its log and before the
	// first parser cancellation check. Observe that point synchronously so
	// even a later cache eviction cannot conceal a read of B.
	cursors := func() int { return reflect.ValueOf(db.chats).FieldByName("files").Len() }
	opened := 0
	ctx := watchWarmRead{t.Context(), func() {
		if opened == 0 && cursors() == 1 {
			putDocument(t, dir, ".runtime/sessions/codex_b.json", `{}`)
		}
		opened = max(opened, cursors())
	}}
	ok, err := db.WarmMonitor(ctx, scope, q)
	if opened != 1 {
		t.Errorf("opened %d dialogue logs, want only A after B unbound", opened)
	}
	if ok || err != ErrInactive || cursors() != 0 {
		t.Fatalf("invalidated preparation: ready=%v, err=%v, cached=%d", ok, err, cursors())
	}
	checks = 0
	if ok, err = db.WarmMonitor(t.Context(), scope, q); !ok || err != nil || cursors() != 1 || checks != 3 {
		t.Fatalf("single binding: ready=%v, err=%v, cached=%d, checks=%d", ok, err, cursors(), checks)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	q.StepID = "2.2"
	if _, err := db.ReadStep(canceled, scope, q); err != ErrInactive || cursors() != 1 {
		t.Fatal("canceling a preview discarded a valid warm reader")
	}
	// B rejoins. If it unbinds during the last log, the final check must
	// discard both the old cursor and the new one before releasing the lock.
	putDocument(t, dir, ".runtime/sessions/codex_b.json", `{"current_task":"12-22-data"}`)
	ctx.onCheck = func() {
		if cursors() == 2 && opened == 1 {
			opened++
			putDocument(t, dir, ".runtime/sessions/codex_b.json", `{}`)
		}
	}
	if ok, err = db.WarmMonitor(ctx, scope, q); ok || err != ErrInactive || opened != 2 || cursors() != 0 {
		t.Fatalf("revoked during last log: ready=%v, err=%v, opened=%d, cached=%d", ok, err, opened, cursors())
	}
}

func TestWarmMonitorRechecksBetweenEventScans(t *testing.T) {
	db, scope := fixture(t, nil)
	dir, item := documentFixture(t, db, &scope)
	e := db.known[item.ID].entry
	q := StepRequest{Root: scope.Current, Generation: e.Generation, Ref: e.Ref}
	scope.Active = func(context.Context) []Target {
		return []Target{{Path: q.Root, Sessions: []string{"codex_a", "codex_b"}}}
	}
	// Without a shared event cursor, the reader scans events before messages.
	// Equal timestamps put A first. Each complete scan checks ctx once per line.
	const lines = 64
	var paths []string
	for _, id := range []string{"a", "b"} {
		putDocument(t, dir, ".runtime/sessions/codex_"+id+".json", `{"current_task":"12-22-data","last_seen_at":"2026-01-01T00:00:00Z"}`)
		header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}`, id, q.Root)
		path := putDocument(t, os.Getenv("CODEX_HOME"), "sessions/"+id+".jsonl", header+strings.Repeat("\n", lines))
		paths = append(paths, path)
	}
	checks := 0
	ctx := watchWarmRead{t.Context(), func() {
		checks++
		if checks == lines/2 {
			putDocument(t, dir, ".runtime/sessions/codex_b.json", `{}`)
		}
	}}
	if ok, err := db.WarmMonitor(ctx, scope, q); ok || err != ErrInactive || checks < lines || checks >= 2*lines {
		t.Fatalf("expected only A's event scan: ready=%v, err=%v, checks=%d", ok, err, checks)
	}

	// Both event and dialogue cursors must survive a pass over the other
	// client. A single full rescan would already exceed the line budget.
	putDocument(t, dir, ".runtime/sessions/codex_b.json", `{"current_task":"12-22-data"}`)
	if ok, err := db.WarmMonitor(t.Context(), scope, q); !ok || err != nil {
		t.Fatal("failed to warm both clients after recovery", err)
	}
	for _, path := range paths {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.WriteString("{}\n")
		if closeErr := f.Close(); err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
	}
	checks = 0
	ctx.onCheck = func() { checks++ }
	if ok, err := db.WarmMonitor(ctx, scope, q); !ok || err != nil || checks >= lines {
		t.Fatalf("lost an incremental cursor: ready=%v, err=%v, checks=%d", ok, err, checks)
	}
}
