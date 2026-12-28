//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
)

func TestSharedGoalStatusRefreshesSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("manual platform")
	}
	g := newGoalFixture(t)
	const id = "9977c5e3-6a21-4d98-8d58-349b19442bba"
	now := time.Now().UTC()
	reply := resumeStore(t, g.ws.path, "pi", id, now.UnixMilli()-2000)
	reply(now.UnixMilli() - 1000)
	g.spec("pi_"+id, "task", "start", g.ref)
	r := g.request(g.ref)
	facts := g.query(r)
	choices := facts.view.(taskFacts).Sessions
	if len(choices) != 1 || choices[0].Host != "pi" {
		t.Fatal("missing Pi session")
	}
	r.Op, r.Session = "status", choices[0].ID
	original := facts.choices[r.Session]
	if original.unavailable != "" || original.proof == nil {
		t.Fatal("expected idle Pi session")
	}
	w := clientHarness(t).window
	w.ws = g.ws
	if err := w.cx.Storage().SetItem(clientPathKey("pi"), fixtureClient(t, t.TempDir(), "pi")); err != nil {
		t.Fatal(err)
	}

	// A user message arrives after the first owner check, during the status call.
	g.ws.tools.node = filepath.Join(t.TempDir(), "pi-status")
	t.Setenv("WL_PI_FILE", original.proof.File)
	t.Setenv("WL_PI_MESSAGE", fmt.Sprintf(`{"type":"message","id":"pending","timestamp":%q,"message":{"role":"user"}}`, now.Format(time.RFC3339Nano)))
	t.Setenv("WL_STATUS", goalActive)
	if err := os.WriteFile(g.ws.tools.node, []byte(`#!/bin/sh
[ "$2" = status ] || exit 1
printf '%s\n' "$WL_PI_MESSAGE" >> "$WL_PI_FILE" || exit 2
printf '%s' "$WL_STATUS"
`), 0700); err != nil {
		t.Fatal(err)
	}
	busy := g.query(r)
	w.qualifyGoal(busy)
	v := busy.view.(*goalStatusView)
	if v.Recovery != "resume" || v.ActionBlock != errGoalBusy.Error() || v.StopBlock != "" {
		t.Fatalf("busy session: recovery=%q actionBlock=%q stopBlock=%q", v.Recovery, v.ActionBlock, v.StopBlock)
	}
	g.control(goalActive)
	a := goalAction{goalHandle: goalHandle{r.Root, r.Task, r.Generation, r.Session, v.Stamp}, Op: "cancel"}
	if cmd, err := g.ws.prepareGoal(t.Context(), busy.snapshot, a); err != nil || cmd.args[0] != "cancel" {
		t.Fatal("busy session lost verified stop", err)
	}
	a.Op, a.Resume = "copy", &sharedgoal.Resume{}
	if _, err := g.ws.prepareGoal(t.Context(), busy.snapshot, a); !errors.Is(err, errGoalBusy) {
		t.Fatal("busy session allowed resume", err)
	}

	reply(now.UnixMilli() + 1)
	idle := g.query(r)
	w.qualifyGoal(idle)
	v = idle.view.(*goalStatusView)
	if v.ActionBlock != "" || v.StopBlock != "" {
		t.Fatalf("idle session: actionBlock=%q stopBlock=%q", v.ActionBlock, v.StopBlock)
	}
	a.Stamp = v.Stamp
	if cmd, err := g.ws.prepareGoal(t.Context(), idle.snapshot, a); err != nil || cmd.args[0] != "resume" {
		t.Fatal("idle session did not regain resume", err)
	}
	reply(now.UnixMilli() + 2)
	if _, err := g.ws.prepareGoal(t.Context(), idle.snapshot, a); !errors.Is(err, errBinding) {
		t.Fatal("a later reply reused the status proof", err)
	}
}
