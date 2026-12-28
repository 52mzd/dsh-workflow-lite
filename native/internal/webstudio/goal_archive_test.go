//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSharedGoalPendingArchiveAfterRebind(t *testing.T) {
	g, r, _ := goalActionsFixture(t)
	const key = "codex_original"
	g.spec(key, "task", "finish")
	owner := func() (string, goalSession) {
		t.Helper()
		for id, s := range g.query(r).choices {
			if s.target.Key == key {
				return id, s
			}
		}
		t.Fatal("missing original session")
		return "", goalSession{}
	}
	_, before := owner()
	other := g.create("other")
	g.spec(key, "task", "set-decompose", other, "Another leaf")
	g.spec(key, "task", "start", other, "--allow-empty-context")
	g.spec(key, "task", "start", g.ref)
	id, after := owner()
	if before.binding == after.binding || before.target != after.target || after.task.entry.Status != "completed" {
		t.Fatal("expected a new binding to the same completed task")
	}

	// local.18 can still report the previous run for this key and task path.
	g.control(`{"run":"fixture-run","revision":7,"reason":"active","next":"archive","step":"3.4","round":1,"pending":"archive","operation":"0123456789abcdef0123456789abcdef","recovery":"inspect"}`)
	r.Op, r.Session = "status", id
	reply := g.query(r)
	view := reply.view.(*goalStatusView)
	if view.Pending != "archive" || view.Reason != "active" {
		t.Fatal("lost the status observation")
	}
	var w Window
	w.qualifyGoal(reply)
	if view.ActionBlock != view.StopBlock || !strings.Contains(view.StopBlock, "原终端") {
		t.Error("unverified run offered for control")
	}
	h := goalHandle{r.Root, r.Task, r.Generation, id, view.Stamp}
	a := goalAction{goalHandle: h, Op: "cancel"}
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := g.ws.decodeGoalAction(raw); err == nil {
		t.Error("accepted cancellation on the new binding")
	}
	if _, err := g.ws.prepareGoal(t.Context(), reply.snapshot, a); err == nil {
		t.Error("prepared cancellation on the new binding")
	}
}
