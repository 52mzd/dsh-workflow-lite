//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"crypto/rand"
	"encoding/json"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

type closeAttempt struct {
	id      string
	done    func(bool)
	claimed bool
}

func (w *Window) onQuit(q *desktop.QuitRequest) {
	if w.spring != nil {
		w.spring.dismiss()
	}
	if q.Forced() {
		return
	}
	// Bring back even a minimized editor before saving or asking to stop.
	desktop.CurrentWindow(w.cx).Focus()
	if w.closing != nil || w.launching {
		q.Cancel()
		return
	}
	attempt := &closeAttempt{id: rand.Text(), done: q.Defer()}
	w.closing = attempt
	var flush func(int)
	flush = func(left int) {
		if w.closing != attempt || attempt.claimed {
			return
		}
		if left == 0 {
			attempt.claimed = true
			w.cx.ShowAlert(core.AlertConfig{Title: "尚未确认保存", Message: "画布没有响应，退出可能丢失最后的编辑。", Cancelable: true,
				Actions: []core.AlertAction{{Label: "保留窗口", Role: core.AlertCancel}, {Label: "放弃更改并退出", Role: core.AlertDestructive}}},
				func(i int) { w.finishQuit(i == 1, func(any, error) {}) })
			return
		}
		data, _ := json.Marshal(map[string]string{"event": "workflow-close", "payload": attempt.id})
		w.view.PostMessage(string(data))
		w.cx.AfterFunc(time.Second, func() { flush(left - 1) })
	}
	flush(20)
}

func (w *Window) acknowledge(raw json.RawMessage, respond answer) {
	var ack struct {
		ID    string
		Saved bool
	}
	if json.Unmarshal(raw, &ack) != nil || w.closing == nil || w.closing.claimed || w.closing.id != ack.ID {
		respond(false, nil)
		return
	}
	w.closing.claimed = true
	w.finishQuit(ack.Saved, respond)
}

func (w *Window) finishQuit(saved bool, respond answer) {
	finish := func(ok bool) {
		done := w.closing.done
		w.closing = nil
		respond(ok, nil)
		done(ok)
	}
	if saved && w.goalLive != nil {
		w.cx.ShowAlert(core.AlertConfig{Title: "共享 Goal 仍在终端中执行", Message: "请先在终端结束操作，或在任务详情停止并核实状态，再退出工作台。"}, nil)
		finish(false)
		return
	}
	if saved && w.job != nil {
		w.cx.ShowAlert(core.AlertConfig{Title: "停止当前执行并退出？", Message: "已保存的工作流会保留。", Cancelable: true,
			Actions: []core.AlertAction{{Label: "继续执行", Role: core.AlertCancel}, {Label: "停止并退出", Role: core.AlertDestructive}}}, func(i int) { finish(i == 1) })
		return
	}
	finish(saved)
}
