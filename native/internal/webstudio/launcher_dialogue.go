//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
)

const monitorMessageLimit = 32

// Owned by the UI loop. Cancellation, timers and the visit identity belong to
// one selection, even when the next selection can reuse the task's reader.
type dialogueReader struct {
	query  ring.StepRequest
	reader *monitorSession
	cancel context.CancelFunc
	stop   func() bool
}

func (d *dialogueReader) clear() {
	if d.cancel != nil {
		d.cancel()
	}
	if d.stop != nil {
		d.stop()
	}
	*d = dialogueReader{}
}

func dialogueSelection(s launcher.State) ring.StepRequest {
	p, d := s.Current(), s.Dialogue
	q := monitorTask(p)
	if !s.Skin.Stellar() || s.Page != "dialogue" || d.StepID == "" || q.Root == "" ||
		p.Temporary && s.RegisteredOnly || !slices.ContainsFunc(p.Steps, func(step launcher.Step) bool { return step.ID == d.StepID }) {
		return ring.StepRequest{}
	}
	q.StepID, q.Round, q.At = d.StepID, d.Round, d.At
	return q
}

func (w *Window) bindLauncherDialogue() {
	l, cx := w.monitor, w.cx
	cx.Cleanup(l.dialogue.clear)
	cx.Effect(func() {
		s := l.state.Get()
		q := dialogueSelection(s)
		if q.Root != "" && q == l.dialogue.query {
			return
		}
		l.dialogue.clear()
		if s.Page == "dialogue" {
			l.setPage("list")
		}
	})
}

// Every explicit selection starts a fresh visit, even when the loading state
// is unchanged and won't notify the effect. Monitor updates only validate it.
func (w *Window) openLauncherDialogue(s launcher.State) {
	q := dialogueSelection(s)
	if q.Root == "" {
		return
	}
	l, cx := w.monitor, w.cx
	d := &l.dialogue
	reader := w.monitorDialogueReader(monitorTask(s.Current()))
	l.preview = nil
	d.clear()
	// The clicked row may unmount immediately. Own the read and its timer
	// on the window until a new selection or a monitor update cancels them.
	cx.Run(func() {
		ctx, cancel := context.WithCancel(cx.Context())
		d.query, d.cancel, d.reader = q, cancel, reader
		l.state.Set(s)
		w.refreshLauncherDialogue(ctx, q)
	})
}

// Schedule the next refresh only after the last one returns. The visit token
// stays on the worker side of the view model and pins the displayed round.
func (w *Window) refreshLauncherDialogue(ctx context.Context, q ring.StepRequest) {
	if ctx.Err() != nil {
		return
	}
	l, cx, ws, reg := w.monitor, w.cx, w.ws, w.ringRegistry()
	d := &l.dialogue
	reader := d.reader
	scope := reader.scope(ws, reg, filepath.Join(w.data, "runs"), w.engine)
	scope.Recent = w.recentProjects()
	request, cancel := context.WithCancel(ctx)
	stop := cx.AfterFunc(previewTimeout, func() {
		cancel()
		s := l.state.GetUntracked()
		if ctx.Err() != nil || dialogueSelection(s) != d.query {
			return
		}
		s.Dialogue.Loading, s.Dialogue.Messages, s.Dialogue.Issue = false, nil, dialogueTimeoutIssue
		l.state.Set(s)
	})
	d.stop = stop
	go func() {
		defer cancel()
		var result ring.StepDialogue
		var err error
		reader.read(request, func() {
			result, err = reader.service.ReadStep(request, scope, q)
		})
		if ctx.Err() != nil {
			return
		}
		next := launcher.Dialogue{StepID: q.StepID, Round: result.Round, Host: result.Host, Total: result.Total, Issue: result.Note, At: result.At}
		if err != nil {
			next.Issue = "暂时无法读取步骤对话，正在重试。"
		} else {
			next.Messages = monitorMessages(result.Messages)
			if len(next.Messages) < len(result.Messages) {
				next.Issue = fmt.Sprintf("桌面监控仅显示最近 %d 条消息。", monitorMessageLimit)
			}
			if result.Version != nil && !result.Unchanged {
				next.Issue += "对话较长，重新打开该步骤可刷新。"
			}
		}
		result.Messages = nil
		cx.Post(func() {
			s := l.state.GetUntracked()
			if ctx.Err() != nil || dialogueSelection(s) != d.query {
				return
			}
			completed := stop()
			if (completed && errors.Is(err, ring.ErrInactive)) || ws != w.ws || !reflect.DeepEqual(reg, w.ringRegistry()) ||
				!slices.Equal(scope.Recent, w.recentProjects()) {
				l.setPage("list")
				return
			}
			// A timed-out read may finish late. Only its completion can
			// schedule a retry, never publish messages or pin a token.
			q.Automatic, q.Previous = true, nil
			if completed {
				if result.Unchanged {
					next.Messages, next.Issue = s.Dialogue.Messages, s.Dialogue.Issue
				}
				q.Previous = result.Version
				if result.Token != "" {
					q.Round, q.Token = result.Round, result.Token
				}
				d.query.Round, d.query.At = next.Round, next.At
				s.Dialogue = next
				l.state.Set(s)
			}
			d.stop = cx.AfterFunc(launcherInterval, func() { w.refreshLauncherDialogue(ctx, q) })
		})
	}()
}

// The compact scroll view has no virtualized document. Bound each preview
// independently, preserving Unicode boundaries and the latest messages.
func monitorMessages(rows []evidence.Message) []launcher.DialogueMessage {
	const size = 4096
	var out []launcher.DialogueMessage
	for _, m := range rows[max(0, len(rows)-monitorMessageLimit):] {
		text := m.Text
		if len(text) > size {
			n := size
			for n > 0 && !utf8.RuneStart(text[n]) {
				n--
			}
			text = strings.TrimSpace(text[:n]) + "\n（长消息已截断）"
		}
		out = append(out, launcher.DialogueMessage{Role: m.Role, Text: text, At: m.At})
	}
	return out
}
