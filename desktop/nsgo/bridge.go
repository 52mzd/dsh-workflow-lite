package main

import (
	"encoding/json"
	"strconv"
	"time"

	webui "github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

type webRequest = webui.Request

type webReply struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error,omitempty"`
}

type editorLocation struct {
	Page, Workflow, Host string
}

type bridge struct {
	location editorLocation
	host     *host
	web      *webui.Actions
	post     func(string)
	closing  *quitAttempt
	sequence uint64
}

func (b *bridge) message(data string) {
	var r webRequest
	if json.Unmarshal([]byte(data), &r) != nil || r.ID == "" {
		return
	}
	respond := func(result json.RawMessage, err string) {
		msg, _ := json.Marshal(webReply{ID: r.ID, Result: result, Error: err})
		b.post(string(msg))
	}
	switch r.Cmd {
	case "editor_location":
		var next editorLocation
		if json.Unmarshal(r.Args, &next) != nil || (next.Host != "codex" && next.Host != "dsh") {
			respond(nil, "无效的编辑位置")
			return
		}
		b.location.Workflow, b.location.Host = next.Workflow, next.Host
		respond(json.RawMessage("true"), "")
	case "open_external", "pick_import", "read_import":
		b.web.Handle(r, respond)
	case "workflow_close_result":
		var ack struct {
			ID    string `json:"id"`
			Saved bool   `json:"saved"`
		}
		if json.Unmarshal(r.Args, &ack) != nil || b.closing == nil || b.closing.id != ack.ID || b.closing.claimed {
			respond(json.RawMessage("false"), "")
			return
		}
		b.closing.claimed = true
		if !ack.Saved || b.closing.back {
			b.finish(ack.Saved, "", respond)
			return
		}
		b.prepare(respond)
	case "prepare_quit":
		respond(nil, "退出只能由系统窗口发起。")
	default:
		// Re-encode instead of forwarding page JSON to the private dialog channel.
		b.host.request(r.Cmd, r.Args, respond)
	}
}

type quitAttempt struct {
	id      string
	claimed bool
	back    bool
	done    func(bool)
}

// NSGo runs this for both the window close button and the application menu.
// Acknowledgements belong to one attempt only, including after a timeout.
func (b *bridge) onQuit(cx *core.Scope, q *desktop.QuitRequest) {
	if q.Forced() {
		return
	}
	if b.closing != nil {
		q.Cancel()
		return
	}
	b.awaitSave(cx, false, q.Defer())
}

func (b *bridge) leave(cx *core.Scope, back func()) {
	if b.closing == nil {
		b.awaitSave(cx, true, func(ok bool) {
			if ok {
				back()
			}
		})
	}
}

func (b *bridge) awaitSave(cx *core.Scope, back bool, done func(bool)) {
	b.sequence++
	attempt := &quitAttempt{id: strconv.FormatUint(b.sequence, 10), done: done, back: back}
	b.closing = attempt
	var ask func(int)
	ask = func(left int) {
		if b.closing != attempt || attempt.claimed {
			return
		}
		if left > 0 {
			b.post(`{"event":"workflow-close","payload":"` + attempt.id + `"}`)
			cx.AfterFunc(time.Second, func() { ask(left - 1) })
			return
		}
		attempt.claimed = true
		if back {
			b.finish(false, "", nil)
			cx.ShowAlert(core.AlertConfig{Title: "画布没有响应", Message: "请确认保存完成后再返回工作台。"}, nil)
			return
		}
		cx.ShowAlert(core.AlertConfig{
			Title: "画布没有响应", Message: "无法确认工作流已保存，退出可能丢失最后的编辑。", Cancelable: true,
			Actions: []core.AlertAction{
				{Label: "保留窗口", Role: core.AlertCancel},
				{Label: "放弃更改并退出", Role: core.AlertDestructive},
			},
		}, func(index int) {
			if index != 1 {
				b.finish(false, "", nil)
				return
			}
			b.prepare(func(_ json.RawMessage, err string) {
				if err != "" {
					cx.ShowAlert(core.AlertConfig{Title: "无法退出", Message: err}, nil)
				}
			})
		})
	}
	ask(20)
}

func (b *bridge) prepare(cb reply) {
	if b.host.pending == nil {
		// There is no live worker left to stop.
		b.finish(true, "", cb)
		return
	}
	b.host.request("prepare_quit", nil, func(result json.RawMessage, err string) {
		b.finish(err == "" && string(result) == "true", err, cb)
	})
}

func (b *bridge) finish(exit bool, err string, cb reply) {
	done := b.closing.done
	b.closing = nil
	if cb != nil {
		cb(json.RawMessage(strconv.FormatBool(exit)), err)
	}
	done(exit)
}
