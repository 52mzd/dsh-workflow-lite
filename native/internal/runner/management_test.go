//go:build windows || (darwin && !ios) || (linux && !android)

package runner

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func managedFixture(t *testing.T) Relay {
	t.Helper()
	root := t.TempDir()
	req := Relay{Name: "验证", Task: "demo", Generation: "gen", Workspace: root, WorkspaceID: "project", HistoryDir: t.TempDir(),
		Auto: true, Management: &Management{MaxRepairs: 2},
		Bind:        func(context.Context, int, string) error { return nil },
		Prepare:     func(_ context.Context, i int) (string, error) { return fmt.Sprint("role=", i), nil },
		VerifyPhase: func(int, string) error { return nil },
	}
	for _, s := range []struct{ host, session string }{{"dsh", "B"}, {"codex", "C"}, {"codex", "A"}} {
		req.Stages = append(req.Stages, Stage{Turn: Turn{Prompt: "原始目标", Workspace: root, Engine: s.host, Resume: s.session}})
	}
	return req
}

type managedResponse struct{ session, phase, answer string }

func exerciseManagement(t *testing.T, r Relay, fn func(int, Turn, Hooks) error) (*Job, chan Run) {
	t.Helper()
	events := make(chan Run, 128)
	n := 0
	job, err := startRelay(r, func(s Run) { events <- s }, func(ctx context.Context, turn Turn, h Hooks) error {
		i := n
		n++
		return fn(i, turn, h)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(job.Cancel)
	return job, events
}
func (v managedResponse) send(h Hooks) error {
	if err := h.Session(v.session); err != nil {
		return err
	}
	if err := h.Accepted(); err != nil {
		return err
	}
	if v.phase != "" {
		h.Phase(v.phase)
	}
	h.Output("检查证据 " + v.phase + "\nWL_RESULT: " + v.answer)
	return nil
}

func TestManagementReturnsToSameClients(t *testing.T) {
	for _, newSession := range []bool{false, true} {
		req := managedFixture(t)
		if newSession {
			req.Stages[0].Turn.Resume = ""
			req.Stages[1].Turn.Resume = ""
		}
		visits := []managedResponse{{"B", "2.1", "READY"}, {"C", "2.2", "REVISE"}, {"B", "2.3", "READY"}, {"C", "2.2", "PASS"}, {"A", "3.4", "DONE"}}
		j, events := exerciseManagement(t, req, func(i int, s Turn, h Hooks) error {
			if i >= len(visits) {
				return errors.New("unexpected visit")
			}
			v := visits[i]
			want := v.session
			if newSession && i < 2 {
				want = ""
			}
			if s.Resume != want || !strings.Contains(s.Prompt, "--step "+v.phase) || !strings.Contains(s.Prompt, fmt.Sprint("role=", []int{0, 1, 0, 1, 2}[i])) {
				return fmt.Errorf("wrong session or role at %d: %v", i, s)
			}
			if i > 0 && !strings.Contains(s.Prompt, "检查证据 "+visits[i-1].phase) || i == 4 && !strings.Contains(s.Prompt, "检查证据 2.3") {
				return errors.New("handoff lost")
			}
			return v.send(h)
		})
		done := final(t, j, events)
		if done.Status != "finished" || done.Round != 2 || done.Summary == "" || len(done.Steps) != 5 || !done.Managed {
			t.Fatal(done)
		}
		stored, err := WorkspaceRun(req.HistoryDir, req.Workspace, j.ID())
		if err != nil || stored.Summary != done.Summary || stored.Index != 4 {
			t.Fatal(stored, err)
		}
		for i, v := range visits {
			step := stored.Steps[i]
			if step.Session != v.session || len(step.Phases) != 1 || step.Phases[0].ID != v.phase || step.ID != fmt.Sprintf("stage-%d", i+1) {
				t.Fatal(i, step)
			}
		}
	}
}

func TestManagementRequiresEvidenceAndBudget(t *testing.T) {
	for _, tc := range []struct {
		phase, answer string
		limit, visits int
	}{
		{"", "PASS", 2, 2}, {"2.1", "PASS", 2, 2}, {"2.2", "approve", 2, 2}, {"2.2", "BLOCKED", 2, 2},
		{"2.2", "REVISE\nWL_RESULT: PASS", 2, 2}, {"2.2", "REVISE", 0, 2}, {"2.2", "REVISE", 1, 4}, {"2.2", "REVISE", 2, 6},
	} {
		r := managedFixture(t)
		r.Management.MaxRepairs = tc.limit
		j, events := exerciseManagement(t, r, func(i int, s Turn, h Hooks) error {
			v := managedResponse{"C", tc.phase, tc.answer}
			if i == 0 {
				v = managedResponse{"B", "2.1", "READY"}
			} else if i%2 == 0 {
				v = managedResponse{"B", "2.3", "READY"}
			}
			return v.send(h)
		})
		done := final(t, j, events)
		if done.Status != "failed" || len(done.Steps) != tc.visits || done.Error == "" || done.Summary == "" {
			t.Fatal(tc, done)
		}
	}
}

func TestManagementControlBoundaries(t *testing.T) {
	for _, action := range []string{"pause", "return", "cancel", "deny", "handoff"} {
		t.Run(action, func(t *testing.T) {
			r := managedFixture(t)
			r.Auto = action != "handoff"
			j, events := exerciseManagement(t, r, func(i int, s Turn, h Hooks) error {
				if i == 0 {
					if _, err := h.Ask(t.Context(), Question{Kind: "approval"}); err != nil {
						return err
					}
				}
				return []managedResponse{{"B", "2.1", "READY"}, {"C", "2.2", "PASS"}, {"A", "3.4", "DONE"}}[i].send(h)
			})
			q := until(t, events, func(r Run) bool { return r.Question != nil }).Question
			if q.Kind != "approval" {
				t.Fatal(q)
			}
			if action == "pause" || action == "cancel" {
				if err := j.Control("pause"); err != nil {
					t.Fatal(err)
				}
			} else if action == "return" {
				if err := j.Control("return"); err != nil {
					t.Fatal(err)
				}
			}
			if err := j.Answer(q.ID, Reply{Allow: action != "deny"}); err != nil {
				t.Fatal(err)
			}
			if action == "pause" || action == "cancel" {
				paused := until(t, events, func(r Run) bool { return r.Paused })
				if paused.Status != "waiting" || paused.Question != nil || len(paused.Steps) != 1 {
					t.Fatal(paused)
				}
				if action == "cancel" {
					j.Cancel()
				} else if err := j.Control("resume"); err != nil {
					t.Fatal(err)
				}
			} else if action == "handoff" {
				handoff := until(t, events, func(r Run) bool { return r.Question != nil }).Question
				if handoff.Kind != "handoff" || j.Control("return") != nil || j.Answer(handoff.ID, Reply{Allow: true}) == nil {
					t.Fatal(handoff)
				}
			}
			done := final(t, j, events)
			want := "stopped"
			if action == "pause" {
				want = "finished"
			} else if action == "deny" {
				want = "failed"
			}
			if done.Status != want || done.Paused || j.Control("resume") == nil || want != "finished" && len(done.Steps) != 1 {
				t.Fatal(done)
			}
		})
	}
}

func TestInvalidManagementPlans(t *testing.T) {
	for _, mutate := range []func(*Relay){
		func(r *Relay) { r.Management.MaxRepairs = 3 }, func(r *Relay) { r.Stages[2].Turn.Resume = "" },
		func(r *Relay) { r.Stages[1] = r.Stages[0] }, func(r *Relay) { r.Stages[1] = r.Stages[2] },
		func(r *Relay) { r.Management = nil }, func(r *Relay) { r.Stages = slices.Clone(r.Stages[:2]) },
	} {
		req := managedFixture(t)
		mutate(&req)
		if j, err := startRelay(req, nil, func(context.Context, Turn, Hooks) error { return nil }); err == nil {
			j.Cancel()
			t.Fatal("invalid plan accepted")
		}
	}
}
