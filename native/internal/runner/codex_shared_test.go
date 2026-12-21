package runner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// Exercise the complete shared protocol over a private duplex stream.
// A foreign approval is intentionally sent during setup and again mid-turn.
type sharedTest struct {
	t                 *testing.T
	ctx               context.Context
	cancel            context.CancelFunc
	in                *json.Decoder
	out               *json.Encoder
	done              chan error
	thread            object
	session, accepted int
	asked             chan Question
	output            string
}

func newSharedTest(t *testing.T) *sharedTest {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	client, peer := net.Pipe()
	t.Cleanup(func() { cancel(); _ = peer.Close() })
	deadline, _ := ctx.Deadline()
	_ = peer.SetDeadline(deadline)
	turn := Turn{Workspace: t.TempDir(), Engine: "codex", Resume: "same", Prompt: "continue", Model: "model"}
	s := &sharedTest{t: t, ctx: ctx, cancel: cancel, in: json.NewDecoder(peer), out: json.NewEncoder(peer), done: make(chan error, 1), asked: make(chan Question, 2),
		thread: object{"id": "same", "cwd": turn.Workspace, "status": object{"type": "idle"}}}
	hooks := Hooks{
		Session: func(id string) error {
			if id != "same" {
				return errors.New("session changed")
			}
			s.session++
			return nil
		},
		Accepted: func() error { s.accepted++; return nil },
		Output:   func(text string) { s.output = text },
		Ask: func(ctx context.Context, q Question) (Reply, error) {
			s.asked <- q
			<-ctx.Done()
			return Reply{}, ctx.Err()
		},
	}
	go func() { s.done <- continueSharedCodex(ctx, turn, hooks, client, &codexWriterBusy{errors.New("busy")}) }()
	s.respond("initialize", object{})
	s.receive("initialized")
	s.send(object{"id": 41, "method": "item/fileChange/requestApproval", "params": object{"threadId": "other", "turnId": "foreign", "reason": "foreign"}})
	s.respond("thread/loaded/list", object{"data": []string{"other"}, "nextCursor": "page-2"})
	return s
}

func (s *sharedTest) receive(method string) frame {
	s.t.Helper()
	var f frame
	if err := s.in.Decode(&f); err != nil || f.Method != method {
		s.t.Fatalf("expected %s, got %+v: %v", method, f, err)
	}
	return f
}

func (s *sharedTest) send(data object) {
	s.t.Helper()
	if err := s.out.Encode(data); err != nil {
		s.t.Fatal(err)
	}
}

func (s *sharedTest) respond(method string, result object) object {
	s.t.Helper()
	f := s.receive(method)
	s.send(object{"id": f.ID, "result": result})
	return f.Params
}

func (s *sharedTest) resume(status, model, reviewer string) {
	s.t.Helper()
	s.list()
	s.respond("thread/read", object{"thread": s.thread})
	s.thread["status"] = object{"type": status}
	params := s.respond("thread/resume", object{"thread": s.thread, "model": model, "approvalsReviewer": reviewer})
	if len(params) != 2 || params["threadId"] != "same" || params["excludeTurns"] != true {
		s.t.Fatal("overrides on shared connection", params)
	}
}

func (s *sharedTest) list() {
	s.t.Helper()
	if p := s.respond("thread/loaded/list", object{"data": []string{"same"}}); p["cursor"] != "page-2" {
		s.t.Fatal(p)
	}
}

func (s *sharedTest) finish(want string) {
	s.t.Helper()
	var f frame
	if err := s.in.Decode(&f); !errors.Is(err, io.EOF) {
		s.t.Fatalf("unexpected outgoing message %+v: %v", f, err)
	}
	err := <-s.done
	if (want == "" && err != nil) || (want != "" && (err == nil || !strings.Contains(err.Error(), want))) {
		s.t.Fatalf("wanted %q, got %v", want, err)
	}
}

func TestSharedCodexRejectsUnsafeResume(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"unloaded", "busy"}, {"id", "不匹配"}, {"workspace", "不匹配"}, {"busy", "空闲"}, {"resumedActive", "空闲"},
		{"reviewer", "审批"}, {"model", "模型"}, {"busyDuringBinding", "空闲"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSharedTest(t)
			switch tc.name {
			case "unloaded":
				s.respond("thread/loaded/list", object{"data": []string{}})
			case "id", "workspace", "busy":
				s.list()
				switch tc.name {
				case "id":
					s.thread["id"] = "another"
				case "workspace":
					s.thread["cwd"] = t.TempDir()
				default:
					s.thread["status"] = object{"type": "active"}
				}
				s.respond("thread/read", object{"thread": s.thread})
			case "resumedActive":
				s.resume("active", "model", "user")
			case "reviewer":
				s.resume("idle", "model", "auto")
			case "model":
				s.resume("idle", "different", "user")
			case "busyDuringBinding":
				s.resume("idle", "model", "user")
				s.thread["status"] = object{"type": "active"}
				s.respond("thread/read", object{"thread": s.thread})
			}
			s.finish(tc.want)
			if s.accepted != 0 || s.output != "" || len(s.asked) != 0 || (s.session != 0 && tc.name != "busyDuringBinding") {
				t.Fatal("claimed a foreign turn")
			}
		})
	}
}

func (s *sharedTest) start(foreign bool) {
	s.t.Helper()
	s.resume("idle", "model", "user")
	s.respond("thread/read", object{"thread": s.thread})
	start := s.receive("turn/start")
	msg := start.Params.str("clientUserMessageId")
	if msg == "" || len(start.Params) != 3 || start.Params.str("threadId") != "same" {
		s.t.Fatal("invalid turn", start)
	}
	if foreign {
		msg = "racing-client"
	}
	turn := object{"id": "turn"}
	s.send(object{"method": "turn/started", "params": object{"threadId": "same", "turn": turn}})
	s.send(object{"id": start.ID, "result": object{"turn": turn}})
	s.send(object{"method": "item/started", "params": object{"threadId": "same", "turnId": "turn", "item": object{"type": "userMessage", "clientId": msg}}})
}

func TestSharedCodexOnlyControlsOwnTurn(t *testing.T) {
	s := newSharedTest(t)
	s.start(false)
	s.send(object{"method": "turn/started", "params": object{"threadId": "same", "turn": object{"id": "other"}}})
	s.send(object{"method": "item/agentMessage/delta", "params": object{"threadId": "same", "turnId": "other", "itemId": "x", "delta": "other"}})
	ask := func(id int, turn string) {
		s.send(object{"id": id, "method": "item/fileChange/requestApproval", "params": object{"threadId": "same", "turnId": turn, "reason": turn}})
	}
	ask(1, "other")
	ask(2, "turn")
	select {
	case q := <-s.asked:
		if !strings.Contains(q.Message, "turn") {
			t.Fatal(q)
		}
	case <-s.ctx.Done():
		t.Fatal("missing approval")
	}
	ask(3, "other")
	s.send(object{"method": "serverRequest/resolved", "params": object{"threadId": "same", "requestId": 2}})
	s.send(object{"method": "item/agentMessage/delta", "params": object{"threadId": "same", "turnId": "turn", "itemId": "text", "delta": "ours"}})
	s.send(object{"method": "turn/completed", "params": object{"threadId": "same", "turn": object{"id": "turn", "status": "completed"}}})
	s.finish("")
	if s.output != "ours" || s.session != 1 || s.accepted != 1 || len(s.asked) != 0 {
		t.Fatal(s.output, s.session, s.accepted, len(s.asked))
	}
}

func TestSharedCodexConcurrentInputIsNotOwned(t *testing.T) {
	s := newSharedTest(t)
	s.start(true)
	s.finish("检查消息是否已发送")
	if s.accepted != 0 || s.output != "" {
		t.Fatal("claimed racing input")
	}
}

func TestSharedCodexStopOnlyAcknowledgedTurn(t *testing.T) {
	s := newSharedTest(t)
	s.start(false)
	s.send(object{"id": 2, "method": "item/fileChange/requestApproval", "params": object{"threadId": "same", "turnId": "turn", "reason": "test"}})
	select {
	case <-s.asked:
	case <-s.ctx.Done():
		s.t.Fatal("missing approval")
	}
	s.cancel()
	if p := s.receive("turn/interrupt").Params; p.str("threadId") != "same" || p.str("turnId") != "turn" {
		t.Fatal(p)
	}
	s.finish(context.Canceled.Error())
}

func TestWriterConflictOnlyOnExactResumeResponse(t *testing.T) {
	for _, tc := range []struct {
		method, id, thread string
		want               bool
	}{
		{"thread/resume", "1", "same", true}, {"thread/resume", "2", "same", false},
		{"thread/resume", "1", "other", false}, {"turn/start", "1", "same", false}, {"thread/start", "1", "same", false},
	} {
		r := newTurnRPC(t.Context(), Turn{Engine: "codex"}, Hooks{})
		r.frames <- packet{data: []byte(`{"id":` + tc.id + `,"error":{"code":-32600,"message":"thread ` + tc.thread + ` already has an active writer"}}`)}
		_, err := r.handshake(tc.method, object{"threadId": "same"})
		var busy *codexWriterBusy
		if err == nil || errors.As(err, &busy) != tc.want {
			t.Errorf("%v: %T %v", tc, err, err)
		}
	}
}

func TestSharedCodexCanceledBeforeReceipt(t *testing.T) {
	s := newSharedTest(t)
	s.resume("idle", "model", "user")
	s.respond("thread/read", object{"thread": s.thread})
	s.receive("turn/start")
	s.cancel()
	s.finish("原会话可能仍在执行")
	if s.accepted != 0 {
		t.Fatal("claimed unconfirmed turn")
	}
}
