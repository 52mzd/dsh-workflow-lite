//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
)

func goalActionsFixture(t *testing.T) (goalFixture, goalRequest, []goalChoice) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("manual platform")
	}
	g := newGoalFixture(t)
	g.bindHosts()
	r := g.request(g.ref)
	choices := g.query(r).view.(taskFacts).Sessions
	if len(choices) != 4 {
		t.Fatal("expected four bound sessions")
	}
	return g, r, choices
}

func (g goalFixture) transfer(r goalRequest, c goalChoice, plan *sharedgoal.Plan, resume *sharedgoal.Resume) *goalHandoff {
	t := g.t
	t.Helper()
	r.Session, r.Op, r.Plan = c.ID, "preview", plan
	if plan == nil {
		r.Op = "status"
	}
	reply := g.query(r)
	reply.qualifyClient(clientInfo{Host: c.Host, Available: true, Path: fixtureClient(t, t.TempDir(), c.Host)})
	if reply.snapshot.client.file == nil {
		t.Fatal("fixture client unavailable")
	}
	h := goalHandle{r.Root, r.Task, r.Generation, c.ID, reply.snapshot.stamp}
	a := goalAction{goalHandle: h, Op: "copy", Resume: resume}
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	action, s, err := g.ws.decodeGoalAction(raw)
	if err != nil || s != reply.snapshot {
		t.Fatal(c.Host, err)
	}
	return &goalHandoff{action: action, snapshot: s}
}

// Use the actual driver up to its consent boundary, without ever sending
// terminal input. An absent TTY must not start a model, a check or a run.
func TestSharedGoalActionConsent(t *testing.T) {
	g, r, choices := goalActionsFixture(t)
	for i, c := range choices {
		plan := testGoalPlan(i % 3)
		if i == 3 {
			plan.Commit = true
			plan.Finish = true
			plan.Archive = true
		}
		h := g.transfer(r, c, plan, nil)
		if err := g.ws.handoff(t.Context(), h, func(cmd goalCommand) error {
			preview, err := h.snapshot.owner.target.PreviewArgs(*plan)
			if err != nil || cmd.args[0] != "run" || !slices.Equal(preview[1:], cmd.args[1:]) {
				t.Fatal("plan drift", err)
			}
			dirs := filepath.SplitList(cmd.driver.path)
			if len(dirs) < 2 || dirs[0] != filepath.Dir(g.cli) || dirs[1] != filepath.Dir(h.snapshot.client.exe) {
				t.Fatal("incorrect executable selection")
			}
			if _, err := lockWorkspace(g.ws.path); err == nil {
				t.Fatal("lost workspace lock")
			}
			_, diagnostic, _, err := boundedOutput(t.Context(), cmd.driver.command(t.Context(), cmd.args), 1<<20)
			if err == nil || !strings.Contains(diagnostic, "必须在用户终端确认") {
				t.Fatalf("%s did not stop at the consent boundary: %.120s", c.Host, diagnostic)
			}
			return nil
		}); err != nil {
			t.Fatal(c.Host, err)
		}
		r.Op, r.Session = "status", c.ID
		if status := g.query(r).snapshot.status; status.Reason != "idle" {
			t.Fatal("missing consent started a run")
		}
		if _, err := os.Stat(filepath.Join(g.ws.path, "unexpected-run")); !os.IsNotExist(err) {
			t.Fatal("verification ran")
		}
	}
}

func TestSharedGoalActionChanged(t *testing.T) {
	g, r, choices := goalActionsFixture(t)
	ctx := t.Context()
	h := g.transfer(r, choices[0], testGoalPlan(0), nil)
	if err := g.ws.handoff(ctx, h, nil); err != nil {
		t.Fatal(err)
	}
	lock, err := lockWorkspace(g.ws.path)
	if err != nil {
		t.Fatal(err)
	}
	if err = g.ws.handoff(ctx, h, nil); err == nil {
		t.Fatal("another writer already has the workspace")
	}
	lock.Close()
	called := false
	attempt := func(cmd goalCommand) error { called = true; return nil }
	source := filepath.Join(g.ws.path, ".specrune/spec/backend/index.md")
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, source, string(data)+"\nmodified material")
	if err := g.ws.handoff(ctx, h, attempt); !errors.Is(err, errGoalChanged) {
		t.Fatal("changed role source with identical preview JSON", err)
	}
	bindingFile(t, source, string(data))
	if err := g.ws.handoff(ctx, h, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.snapshot.client.exe, []byte("#!/bin/sh\nexit 45\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := g.ws.handoff(ctx, h, attempt); !errors.Is(err, errGoalClient) {
		t.Fatal("replaced client", err)
	}
	h = g.transfer(r, choices[1], testGoalPlan(0), nil)
	// Repeating start on the same task preserves its binding in local.18.
	// Move away and back to actually renew it.
	other := g.create("another")
	g.spec("pi_fixture", "task", "set-decompose", other, "Another leaf")
	for _, role := range []string{"check", "implement"} {
		g.spec("pi_fixture", "task", "add-context", other, role, ".specrune/spec/backend/index.md", "Fixture")
	}
	g.spec(h.snapshot.owner.target.Key, "task", "start", other)
	g.spec(h.snapshot.owner.target.Key, "task", "start", g.ref)
	if h.snapshot.owner.current(g.ws, h.snapshot.request()) {
		t.Fatal("old binding still current")
	}
	if err := g.ws.handoff(ctx, h, attempt); err == nil {
		t.Fatal("same-name rebinding")
	}
	if called {
		t.Fatal("dispatched despite changed preconditions")
	}
}
