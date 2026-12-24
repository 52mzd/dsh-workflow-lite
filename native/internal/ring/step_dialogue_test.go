//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

func TestMonitorDialogueRequiresActiveTaskAndBoundOwner(t *testing.T) {
	h := &mockHost{result: []byte(`{"steps":[{"id":"2.2"}],"owners":["codex_s","codex_idle"],"visits":[{"id":"2.2","at":30},{"id":"2.2","at":40}],"canvas":{}}`)}
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	entry := db.known[item.ID].entry
	for _, id := range []string{"s", "idle"} {
		putDocument(t, dir, ".runtime/sessions/codex_"+id+".json", `{"current_task":"12-22-data"}`)
		codexLog(t, scope.Current, id, 20)
	}
	active := []Target{{Path: scope.Current, Sessions: []string{"codex_s"}}}
	scope.Active = func(context.Context) []Target { return active }
	q := StepRequest{Root: scope.Current, Ref: entry.Ref, Generation: entry.Generation, Temporary: true, StepID: "2.2"}
	assertInactive := func(query StepRequest) {
		t.Helper()
		result, err := db.ReadStep(t.Context(), scope, query)
		if err != ErrInactive || len(result.Messages) != 0 {
			t.Fatalf("read from an inactive binding: %+v %v", result, err)
		}
	}

	wrong := q
	wrong.Generation = "other"
	assertInactive(wrong)
	wrong = q
	wrong.Ref += "-other"
	assertInactive(wrong)
	if len(h.requests) > 0 {
		t.Fatal("read before confirming identity")
	}
	// The workspace has studio authority but was discovered automatically
	// on this surface. Its idle session must never become a second round.
	result, err := db.ReadStep(t.Context(), scope, q)
	if err != nil || result.Round != 1 || result.Total != 1 || result.Host != "codex" ||
		len(result.Messages) != 1 || result.Messages[0].Text != "visible" {
		t.Fatal(result, err)
	}
	if rows := h.requests[0].Sessions; len(rows) != 1 || rows[0].ID != "external:codex_s" {
		t.Fatalf("unbound history read: %+v", rows)
	}
	wrong = q
	wrong.At = 40
	if noGrant, err := db.ReadStep(t.Context(), scope, wrong); err != nil || noGrant.Round != 0 || noGrant.Note == "" || len(noGrant.Messages) > 0 {
		t.Fatal("substituted an accessible visit for an unbound one", noGrant, err)
	}
	active = nil
	assertInactive(q)
	q.Temporary = false
	assertInactive(q)
	for _, temp := range []bool{true, false} {
		q.Temporary = temp
		active = []Target{{Path: scope.Current, Sessions: []string{"codex_s"}}}
		h.beforeReturn = func() { active = nil }
		putDocument(t, dir, docTask+"/prd.md", "refresh")
		assertInactive(q)
	}
}

func TestMonitorDialogueRoundResolution(t *testing.T) {
	s := mockSession(t, turnMarker("task_started", "one", 10)+
		visibleMessage("one", "review 1", 22, false)+visibleMessage("one", "fix", 32, false)+
		visibleMessage("one", "review 2", 42, false),
		mockVisit("a", "2.2", 20), mockVisit("fix", "2.3", 30), mockVisit("b", "2.2", 40))
	logs := new(evidence.DialogueReader)
	query := func(round int, token string) StepDialogue {
		return s.stepDialogue(t.Context(), logs, StepRequest{StepID: "2.2", Round: round, Token: token})
	}
	check := func(n int, token string, want int, message string) {
		t.Helper()
		out := query(n, token)
		if out.Round != want || len(out.Messages) != 1 || out.Messages[0].Text != message {
			t.Fatal(n, token, out)
		}
	}
	check(0, "", 2, "review 2")
	check(-1, "", 1, "review 1")
	check(1, "", 1, "review 1")
	byTime := func(token string) StepDialogue {
		return s.stepDialogue(t.Context(), logs, StepRequest{StepID: "2.2", At: 20, Token: token})
	}
	observed := byTime("")
	if observed.Round != 1 || observed.At != 20 || observed.Token != "a" || len(observed.Messages) != 1 || observed.Messages[0].Text != "review 1" {
		t.Fatal("the observed visit did not override the last round", observed)
	}
	for _, input := range []StepDialogue{query(3, ""), query(-2, ""), query(1, "gone")} {
		if input.Round != 0 || input.Note == "" || len(input.Messages) != 0 || input.Total != 2 {
			t.Fatalf("guessed an unavailable round: %+v", input)
		}
	}
	s.Visits = append([]visit{mockVisit("extra", "2.2", 15)}, s.Visits...)
	check(2, "b", 3, "review 2")
	if out := byTime(observed.Token); out.Round != 2 || out.Token != observed.Token || len(out.Messages) != 1 || out.Messages[0].Text != "review 1" {
		t.Fatal("earlier record changed the selected visit", out)
	}
	if out := byTime("b"); out.Round != 0 || out.Token != "" || out.Note == "" || len(out.Messages) != 0 {
		t.Error("accepted the token of another timestamp", out)
	}
	s.Visits[0].Key = "codex_other"
	s.Visits[0].At = 20
	for _, token := range []string{"", observed.Token} {
		if out := byTime(token); out.Round != 0 || out.Token != "" || out.Note == "" || len(out.Messages) != 0 {
			t.Errorf("guessed a repeated visit with the same timestamp (token %q): %+v", token, out)
		}
	}
	check(0, observed.Token, 2, "review 1")
}

// Arm at the end of projection so event scanning cannot trigger cancellation.
// A small log with many lines exercises the parser without timing a disk read.
type cancelDuringDialogue struct {
	context.Context
	cancel    context.CancelFunc
	remaining atomic.Int32
}

func (c *cancelDuringDialogue) Err() error {
	if c.remaining.Add(-1) == 0 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestMonitorDialogueColdReadCancellation(t *testing.T) {
	h := &mockHost{result: []byte(`{"steps":[{"id":"2.2"}],"owners":["codex_s"],"visits":[{"id":"2.2","at":30}],"canvas":{}}`)}
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	e := db.known[item.ID].entry
	putDocument(t, dir, ".runtime/sessions/codex_s.json", `{"current_task":"12-22-data"}`)
	codexLog(t, scope.Current, "s", 20)
	path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions", "s.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const extra = 64
	putDocument(t, filepath.Dir(path), "s.jsonl", string(data)+strings.Repeat(visibleMessage("one", "suffix", 32, false), extra))
	scope.Active = func(context.Context) []Target {
		return []Target{{Path: scope.Current, Sessions: []string{"codex_s"}}}
	}
	q := StepRequest{Root: scope.Current, Generation: e.Generation, Ref: e.Ref, Temporary: true, StepID: "2.2", At: 30}
	base, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := &cancelDuringDialogue{Context: base, cancel: cancel}
	h.beforeReturn = func() { ctx.remaining.Store(16) }
	out, err := db.ReadStep(ctx, scope, q)
	if base.Err() != context.Canceled || err != ErrInactive || len(out.Messages) != 0 || out.Token != "" {
		t.Fatalf("cold read ignored cancellation after projection: canceled=%v, err=%v, messages=%d", base.Err(), err, len(out.Messages))
	}
	if checks := -ctx.remaining.Load(); checks >= extra/2 {
		t.Fatalf("continued scanning after cancellation (%d more context checks)", checks)
	}
	out, err = db.ReadStep(t.Context(), scope, q)
	if err != nil || len(out.Messages) != extra+1 || out.Messages[0].Text != "visible" || out.Messages[extra].Text != "suffix" || len(h.requests) != 1 {
		t.Fatalf("retry lost part of the log or reprojected: err=%v, messages=%d, calls=%d", err, len(out.Messages), len(h.requests))
	}
}
