package runner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"time"
)

// Returned only for the matching private thread/resume response, before
// any callbacks or user input. Keep the original message for run history.
type codexWriterBusy struct{ error }

// The server might have received the prompt even when this client stopped
// waiting for its receipt. Never describe this as a confirmed interruption.
var errSharedTurnUnconfirmed = errors.New("无法确认共享 Codex 会话中的新一轮，请在原客户端检查消息是否已发送，原会话可能仍在执行。")

func continueSharedCodex(ctx context.Context, t Turn, h Hooks, conn io.ReadWriteCloser, busy *codexWriterBusy) error {
	life, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newTurnRPC(ctx, t, h)
	r.shared = true
	done := make(chan struct{})
	go r.read(life, conn)
	go func() {
		defer close(done)
		r.write(life, conn)
	}()
	defer func() {
		close(r.writes)
		// Flush a possible interrupt, but never stop the shared app-server.
		select {
		case <-done:
		case <-time.After(500 * time.Millisecond):
			_ = conn.Close()
		}
	}()
	if err := r.attachSharedCodex(t, busy); err != nil {
		return r.finish(err)
	}
	r.activity("已连接本机共享 Codex 服务，继续原会话")
	return r.finish(r.runCodexTurn(t, t.Resume))
}

func (r *turnRPC) attachSharedCodex(t Turn, busy *codexWriterBusy) error {
	parent := r.ctx
	setup, cancel := context.WithTimeout(parent, 10*time.Second)
	r.ctx = setup
	defer func() { cancel(); r.ctx = parent }()
	if err := r.initializeCodex(); err != nil {
		return busy
	}
	// A socket can belong to a different instance. Never ask an unrelated
	// daemon to load a thread from disk or supply a replacement workspace.
	loaded, err := r.sharedThreadLoaded(t.Resume)
	if err != nil || !loaded {
		return busy
	}
	if err := r.checkSharedIdle(t); err != nil {
		return err
	}
	// Subscribe without changing the original client's model or permissions.
	result, err := r.handshake("thread/resume", object{"threadId": t.Resume, "excludeTurns": true})
	if err != nil {
		return busy
	}
	if err := checkSharedThread(t, result.get("thread")); err != nil {
		return err
	}
	if result.str("approvalsReviewer") != "user" {
		return errors.New("共享 Codex 会话的审批方式不兼容，请在原客户端继续。")
	}
	if t.Model != "" && result.str("model") != t.Model || t.Provider != "" && result.str("modelProvider") != t.Provider {
		return errors.New("当前模型设置与共享 Codex 会话不符，请核对后重试。")
	}
	return nil
}

func (r *turnRPC) sharedThreadLoaded(id string) (bool, error) {
	params := object{"limit": 100}
	for page := 0; page < 32; page++ {
		response, err := r.handshake("thread/loaded/list", params)
		if err != nil {
			return false, err
		}
		data, _ := response["data"].([]any)
		if slices.Contains(data, any(id)) {
			return true, nil
		}
		cursor := response.str("nextCursor")
		if cursor == "" || cursor == params["cursor"] {
			break
		}
		params["cursor"] = cursor
	}
	return false, nil
}

func (r *turnRPC) checkSharedIdle(t Turn) error {
	result, err := r.handshake("thread/read", object{"threadId": t.Resume, "includeTurns": false})
	if err != nil {
		return errors.New("无法确认共享 Codex 会话是否空闲，请稍后重试。")
	}
	return checkSharedThread(t, result.get("thread"))
}

func checkSharedThread(t Turn, thread object) error {
	if thread.str("id") != t.Resume || !sameWorkspace(t.Workspace, thread.str("cwd")) {
		return errors.New("共享 Codex 会话或工作目录不匹配。")
	}
	if thread.get("status").str("type") != "idle" || thread["canAcceptDirectInput"] == false {
		return errors.New("Codex 会话尚未空闲，请在原客户端结束当前轮次后重试。")
	}
	return nil
}

// turn/start can also steer a concurrent turn. Require the response, a
// fresh turn/started and our own first user message before taking control.
// Until then ignore all approval requests, output and cancellation targets.
func (r *turnRPC) confirmSharedTurn(thread string, sent json.Number, message string) (string, error) {
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	type start struct {
		started bool
		first   string
	}
	seen := map[string]start{}
	var turn string
	for {
		f, err := r.next(ctx)
		if err != nil {
			return "", errSharedTurnUnconfirmed
		}
		if f.Method == "" && f.ID == sent {
			turn = f.Result.get("turn").str("id")
			if turn == "" {
				return "", errSharedTurnUnconfirmed
			}
		} else if f.Params.str("threadId") == thread && f.ID == nil {
			id := codexTurnID(f.Params)
			if id == "" || turn != "" && id != turn {
				continue
			}
			info := seen[id]
			switch f.Method {
			case "turn/started":
				info.started = true
			case "item/started", "item/completed":
				if item := f.Params.get("item"); item.str("type") == "userMessage" && info.first == "" {
					info.first = item.str("clientId")
					if info.first == "" {
						return "", errSharedTurnUnconfirmed
					}
				}
			case "turn/completed":
				if id == turn {
					return "", errSharedTurnUnconfirmed
				}
			}
			seen[id] = info
			if len(seen) > 32 {
				return "", errSharedTurnUnconfirmed
			}
		}
		info := seen[turn]
		if info.first != "" {
			if !info.started || info.first != message {
				return "", errSharedTurnUnconfirmed
			}
			return turn, nil
		}
	}
}
