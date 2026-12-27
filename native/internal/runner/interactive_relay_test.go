//go:build windows || (darwin && !ios) || (linux && !android)

package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func runInteractiveRelay(t *testing.T, stages ...Stage) (*Job, chan Run) {
	t.Helper()
	events := make(chan Run, 64)
	req := Relay{
		Name: "测试接力", Workspace: stages[0].Turn.Workspace, WorkspaceID: "isolated",
		HistoryDir: t.TempDir(), Stages: stages,
		Bind: func(_ context.Context, i int, id string) error {
			if id == "" || stages[i].Turn.Resume != "" && stages[i].Turn.Resume != id {
				return errors.New("wrong session")
			}
			return nil
		},
	}
	j, err := StartRelay(req, func(r Run) { events <- r })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(j.Cancel)
	return j, events
}

func TestInteractiveRelayHandoffApprovalAndSession(t *testing.T) {
	t.Parallel()
	first := interactiveFixture(t, "dsh", "prepare")
	first.Resume = ""
	second := first
	second.Engine, second.Prompt = "codex", "verify"
	j, events := runInteractiveRelay(t, Stage{Title: "分析", Turn: first}, Stage{Title: "检查", Turn: second})
	for _, choice := range []struct {
		kind  string
		index int
		allow bool
	}{{"approval", 0, false}, {"handoff", 0, true}, {"approval", 1, true}} {
		run := until(t, events, func(r Run) bool { return r.Question != nil })
		q := run.Question
		if q.Kind != choice.kind || run.Index != choice.index || run.Status != "waiting" {
			t.Fatalf("expected %+v, got %+v", choice, run)
		}
		if err := j.Answer(q.ID, Reply{Allow: choice.allow}); err != nil {
			t.Fatal(err)
		}
		if err := j.Answer(q.ID, Reply{Allow: true}); err == nil {
			t.Fatal("accepted a duplicate reply")
		}
	}
	done := final(t, j, events)
	if done.Status != "finished" || !strings.HasPrefix(done.Steps[0].Session, "session-") || done.Steps[1].Session != "original" || done.Question != nil {
		t.Fatalf("incomplete relay: %+v", done)
	}
	body, err := os.ReadFile(filepath.Join(first.Workspace, "sent"))
	if err != nil || !strings.HasPrefix(string(body), "verify") || !strings.HasSuffix(string(body), "hello") {
		t.Fatalf("incorrect handoff %q (%v)", body, err)
	}
}

func TestInteractiveRelayWithdrawOrStop(t *testing.T) {
	t.Parallel()
	for _, host := range []string{"dsh", "codex"} {
		for _, prompt := range []string{"withdraw-question", "question"} {
			t.Run(host+"/"+prompt, func(t *testing.T) {
				turn := interactiveFixture(t, host, prompt)
				j, events := runInteractiveRelay(t, Stage{Title: "询问", Turn: turn})
				want := "finished"
				if prompt == "question" {
					r := until(t, events, func(r Run) bool { return r.Question != nil })
					if r.Status != "waiting" || r.Question.Kind != "input" {
						t.Fatalf("unexpected state: %+v", r)
					}
					j.Cancel()
					want = "stopped"
				}
				done := final(t, j, events)
				j.mu.Lock()
				pending := j.pending
				j.mu.Unlock()
				if done.Status != want || pending != nil || done.Question != nil {
					t.Fatalf("stale input or incorrect state: %+v", done)
				}
				if _, err := os.Stat(filepath.Join(turn.Workspace, "response")); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("posted an answer for withdrawn/stopped input")
				}
			})
		}
	}
}

func TestDSHHandshakePreservesCancellationAndTimeout(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	r := newTurnRPC(canceled, Turn{Engine: "dsh"}, Hooks{})
	if _, err := r.handshake("initialize", object{}); !errors.Is(err, context.Canceled) {
		t.Fatal("lost handshake cancellation", err)
	}
	expired, stop := context.WithTimeout(t.Context(), 0)
	defer stop()
	r = newTurnRPC(expired, Turn{Engine: "dsh"}, Hooks{})
	if _, err := r.handshake("session/resume", object{}); err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatal("lost handshake timeout", err)
	}
}

func TestDSHHandshakeErrorsStayOutOfHistory(t *testing.T) {
	for _, tc := range []struct{ method, stage, advice string }{
		{"initialize", "初始化", "模型"},
		{"session/resume", "恢复会话", "原会话"},
		{"session/working-directory/get", "工作目录", "工作区"},
	} {
		t.Run(tc.method, func(t *testing.T) {
			turn := interactiveFixture(t, "dsh", "private task")
			turn.Executable = sdkTestClient(t, t.TempDir(), `
  if (method === 'initialize' || params.sessionId) {
    fs.appendFileSync('wire', method + '\n')
    if (method === '`+tc.method+`') return send({id,error:{code:-32603,message:'PRIVATE-CONTENT'}})
  }`)
			events := make(chan Run, 8)
			history := t.TempDir()
			job, err := StartRelay(Relay{
				Workspace: turn.Workspace, WorkspaceID: "isolated", HistoryDir: history,
				Stages: []Stage{{Turn: turn}},
				Bind: func(context.Context, int, string) error {
					t.Error("bound before completing the handshake")
					return errors.New("unexpected binding")
				},
			}, func(r Run) { events <- r })
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(job.Cancel)
			run := final(t, job, events)
			wire, err := os.ReadFile(filepath.Join(turn.Workspace, "wire"))
			if err != nil || !strings.HasSuffix(string(wire), tc.method+"\n") || strings.Contains(string(wire), "session/prompt") {
				t.Fatal("unexpected handshake or dispatch", string(wire), err)
			}
			data, err := os.ReadFile(filepath.Join(history, run.ID+".json"))
			if err != nil || run.Status != "failed" || run.Steps[0].Session != "" {
				t.Fatal(run, err)
			}
			if strings.Contains(run.Error, "PRIVATE-CONTENT") || strings.Contains(string(data), "PRIVATE-CONTENT") {
				t.Fatal("SDK error leaked into the run or history", run.Error)
			}
			if !strings.Contains(run.Error, tc.stage) || !strings.Contains(run.Error, tc.advice) || !strings.Contains(run.Error, "未发送") {
				t.Fatal("missing handshake diagnostic", run.Error)
			}
		})
	}
}

func TestInteractiveManagedPhaseCheckpoints(t *testing.T) {
	workspace, dir := t.TempDir(), t.TempDir()
	events := make(chan Run, 32)
	req := Relay{Workspace: workspace, HistoryDir: dir, WorkspaceID: "root", Task: "demo", Generation: "one",
		Stages: []Stage{{Turn: Turn{Engine: "codex", Workspace: workspace, Prompt: "run"}}},
		Bind:   func(context.Context, int, string) error { return nil },
	}
	checks := 0
	req.VerifyPhase = func(i int, id string) error {
		checks++
		if i != 0 || id != "thread" || checks > 3 {
			return errors.New("changed binding")
		}
		return nil
	}
	j, err := startRelay(req, func(r Run) { events <- r }, func(ctx context.Context, turn Turn, h Hooks) error {
		h.Phase("1.1") // unbound
		if err := h.Session("thread"); err != nil {
			return err
		}
		h.Phase("2.1")
		rows, err := SessionHistory(dir, workspace)
		if err != nil || len(rows) != 1 || len(rows[0].Steps[0].Phases) != 1 {
			return errors.New("missing live checkpoint")
		}
		h.Phase("2.2")
		time.Sleep(2 * time.Millisecond) // distinct completion time for the second 2.1
		h.Phase("2.1")
		h.Phase("3.1") // pointer moved
		for i := range 100 {
			h.Activity(strings.Repeat("x", i+1))
		}
		return errors.New("later failure")
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(j.Cancel)
	done := final(t, j, events)
	if done.Error != "later failure" || checks != 4 || len(done.Steps[0].Activities) != 80 {
		t.Fatalf("unexpected end: %+v", done)
	}
	done.Steps[0].Phases[0].ID = "mutated"
	saved, err := WorkspaceRun(dir, workspace, j.ID())
	if err != nil {
		t.Fatal(err)
	}
	s := saved.Steps[0]
	if s.SessionAt == 0 || s.EndedAt < s.SessionAt || len(s.Phases) != 3 ||
		s.Phases[0].ID != "2.1" || s.Phases[1].ID != "2.2" || s.Phases[2].ID != "2.1" || s.Phases[2].At <= s.Phases[0].At {
		t.Errorf("wrong history: %+v", s.Phases)
	}
}

func TestRecordPhaseTimestampsAndReplay(t *testing.T) {
	var history []Phase
	for _, tt := range []struct {
		p      Phase
		latest bool
	}{
		{Phase{"2.3", 0}, false},
		{Phase{"", 10}, false},
		{Phase{"2.2", 30}, true},
		{Phase{"2.3", 10}, false},
		{Phase{"2.1", 20}, false},
		{Phase{"2.1", 30}, true},
		{Phase{"2.2", 30}, false},
	} {
		var latest bool
		history, latest = RecordPhase(history, tt.p)
		if latest != tt.latest {
			t.Fatalf("latest %v for %+v", latest, tt.p)
		}
	}
	want := []Phase{{"2.3", 10}, {"2.1", 20}, {"2.2", 30}, {"2.1", 30}}
	if !slices.Equal(history, want) {
		t.Fatalf("timestamps or tie changed: %+v", history)
	}
}

func TestRecordPhaseBoundsPreserveReviewReturn(t *testing.T) {
	input := []Phase{{"1.1", 1}, {"1.3", 2}, {"2.3", 3}, {"2.1", 4}, {"2.2", 5}}
	for i := range 2 * phaseHistoryLimit {
		input = append(input, Phase{[]string{"2.2", "2.1"}[i%2], int64(i + 6)})
	}
	var history []Phase
	for _, p := range input {
		history, _ = RecordPhase(history, p)
	}
	if len(history) != phaseHistoryLimit || !slices.Equal(history[:4], input[:4]) ||
		!slices.Equal(history[4:], input[len(input)-phaseHistoryLimit+4:]) {
		t.Fatalf("lost early steps, return target or latest completions: %+v", history)
	}
	before := slices.Clone(history)
	for _, p := range input {
		var latest bool
		history, latest = RecordPhase(history, p)
		if latest {
			t.Fatalf("replay advanced to %+v", p)
		}
	}
	if !slices.Equal(history, before) {
		t.Fatal("replayed snapshots changed retained evidence")
	}
}

func TestRelayCodexResumeOwnership(t *testing.T) {
	for _, mode := range []string{"busy", "cancelBeforeReceipt", "accepted"} {
		t.Run(mode, func(t *testing.T) {
			workspace := t.TempDir()
			req := Relay{Workspace: workspace, WorkspaceID: "root", HistoryDir: t.TempDir(),
				Stages: []Stage{{Turn: Turn{Engine: "codex", Resume: "same", Workspace: workspace, Prompt: "continue"}}},
				Bind:   func(context.Context, int, string) error { return nil },
			}
			events := make(chan Run, 16)
			submitted := make(chan struct{})
			j, err := startRelay(req, func(r Run) { events <- r }, func(ctx context.Context, turn Turn, h Hooks) error {
				if err := h.Session("same"); err != nil {
					return err
				}
				close(submitted)
				switch mode {
				case "busy":
					return errors.New("busy")
				case "cancelBeforeReceipt":
					<-ctx.Done()
					return errSharedTurnUnconfirmed
				default:
					return h.Accepted()
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(j.Cancel)
			if mode == "cancelBeforeReceipt" {
				select {
				case <-submitted:
					j.Cancel()
				case <-time.After(3 * time.Second):
					t.Fatal("no preflight")
				}
			}
			final := until(t, events, func(r Run) bool { return !r.Active() })
			saved, err := WorkspaceRun(req.HistoryDir, workspace, final.ID)
			if err != nil {
				t.Fatal(err)
			}
			step := saved.Steps[0]
			if mode == "accepted" {
				if saved.Status != "finished" || step.Session != "same" || step.SessionAt == 0 || step.EndedAt < step.SessionAt {
					t.Fatal(saved)
				}
				return
			}
			if saved.Status != "failed" || step.Session != "" || step.SessionAt != 0 || step.EndedAt != 0 {
				t.Fatal("claimed external run", saved)
			}
			if mode == "cancelBeforeReceipt" && !strings.Contains(saved.Error, "原客户端") {
				t.Fatal("missing warning", saved)
			}
		})
	}
}
