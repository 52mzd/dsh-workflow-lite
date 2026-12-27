//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"fmt"
	"testing"
)

func TestMonitorTrailKeepsConfirmedSession(t *testing.T) {
	h := new(mockHost)
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	e := db.known[item.ID].entry
	q := StepRequest{Root: scope.Current, Generation: e.Generation, Ref: e.Ref, Temporary: true}
	active := Target{Path: q.Root, Generation: e.Generation}
	scope.Active = func(context.Context) []Target { return []Target{active} }
	selectSession := func(id string) {
		active.Sessions = []string{"codex_" + id}
		h.result = []byte(fmt.Sprintf(`{"steps":[{"id":"2.2"}],"owners":["codex_%s"],"visits":[{"id":"2.2","at":30}],"canvas":{}}`, id))
	}
	for _, id := range []string{"s", "other"} {
		putDocument(t, dir, ".runtime/sessions/codex_"+id+".json", `{"current_task":"12-22-data"}`)
		codexLog(t, scope.Current, id, 20)
	}
	rows := []MonitorVisit{{ID: "2.2", At: 30}}
	check := func(want TrailExcerpt) {
		t.Helper()
		out, err := db.ReadMonitorTrail(t.Context(), scope, q, rows)
		if err != nil || len(out) != 1 || out[0] != want {
			t.Fatalf("history for %s: got %+v, %v, want %+v", active.Sessions, out, err, want)
		}
	}
	visible := TrailExcerpt{ID: "2.2", At: 30, Host: "codex", Text: "visible"}
	selectSession("s")
	check(visible)
	check(visible)
	selectSession("other")
	check(TrailExcerpt{})
	check(TrailExcerpt{})
	active.Sessions = []string{"codex_s", "codex_other"}
	h.result = []byte(`{"steps":[{"id":"2.2"}],"owners":["codex_s","codex_other"],"visits":[{"id":"2.2","at":30},{"id":"2.2","at":30}],"canvas":{}}`)
	check(TrailExcerpt{})
	selectSession("s")
	check(visible)
}

func TestMonitorTrailOneProjectionAndLiveOwnersOnly(t *testing.T) {
	h := &mockHost{result: []byte(`{"steps":[{"id":"2.2"}],"owners":["codex_s","codex_idle"],"visits":[{"id":"2.2","at":30},{"id":"2.2","at":40}],"canvas":{}}`)}
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	e := db.known[item.ID].entry
	for _, id := range []string{"s", "idle"} {
		putDocument(t, dir, ".runtime/sessions/codex_"+id+".json", `{"current_task":"12-22-data"}`)
		codexLog(t, scope.Current, id, 20)
	}
	q := StepRequest{Root: scope.Current, Generation: e.Generation, Ref: e.Ref, Temporary: true}
	active := Target{Path: q.Root, Generation: e.Generation, Sessions: []string{"codex_s"}}
	scope.Active = func(context.Context) []Target { return []Target{active} }
	rows := []MonitorVisit{{ID: "2.2", At: 30}, {ID: "2.2", At: 40}, {ID: "2.2", At: 31}, {ID: "2.3", At: 30}, {ID: "2.2"}}
	if _, err := db.ReadMonitorTrail(t.Context(), scope, q, make([]MonitorVisit, 13)); err != ErrInactive || len(h.requests) > 0 {
		t.Fatal("unbounded read", err)
	}
	out, err := db.ReadMonitorTrail(t.Context(), scope, q, rows)
	if err != nil || len(out) != len(rows) || len(h.requests) != 1 || out[0] != (TrailExcerpt{ID: "2.2", At: 30, Host: "codex", Text: "visible"}) {
		t.Fatal(out, err, len(h.requests))
	}
	for _, row := range out[1:] {
		if row != (TrailExcerpt{}) {
			t.Fatal("unowned or stale visit exposed", row)
		}
	}
	active.Sessions = nil
	if got, err := db.ReadMonitorTrail(t.Context(), scope, q, rows); err != ErrInactive || got != nil {
		t.Fatal("expired history remained available", got, err)
	}
}
