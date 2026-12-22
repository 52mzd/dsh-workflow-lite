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
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
)

const monitorMessageLimit = 32

// Owned by the UI loop. One reader per open step keeps log parsing incremental
// without retaining a transcript after the monitor is folded or hidden.
type dialogueReader struct {
	query  ring.StepRequest
	reader *ringReader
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
	if s.Skin != launcher.SkinRing || s.Page != "dialogue" || d.StepID == "" ||
		p.Root == "" || p.Ref == "" || p.Generation == "" || p.Status == "offline" ||
		p.Temporary && s.RegisteredOnly || !slices.ContainsFunc(p.Steps, func(step launcher.Step) bool { return step.ID == d.StepID }) {
		return ring.StepRequest{}
	}
	return ring.StepRequest{Root: p.Root, Ref: p.Ref, Generation: p.Generation, Temporary: p.Temporary, StepID: d.StepID, Round: d.Round, At: d.At}
}

func (w *Window) bindLauncherDialogue() {
	l, cx := w.monitor, w.cx
	d, life := &l.dialogue, cx.Context()
	cx.Cleanup(d.clear)
	cx.Effect(func() {
		s := l.state.Get()
		q := dialogueSelection(s)
		if q.Root == "" {
			d.clear()
			if s.Page == "dialogue" {
				l.setPage("list")
			}
			return
		}
		if q == d.query {
			return
		}
		d.clear()
		ctx, cancel := context.WithCancel(life)
		d.query, d.cancel = q, cancel
		d.reader = &ringReader{service: ring.New(w.host, projects.New(w.data)), activity: evidence.NewActivityReader()}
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
	go func() {
		result, err := reader.service.ReadStep(ctx, scope, q)
		if ctx.Err() != nil {
			return
		}
		next := launcher.Dialogue{StepID: q.StepID, Round: result.Round, Host: result.Host, Total: result.Total, Issue: result.Note, At: result.At}
		if err != nil {
			next.Issue = "暂时无法读取步骤对话，正在重试。"
		} else {
			if result.Token != "" {
				q.Round, q.Token = result.Round, result.Token
			}
			next.Messages = monitorMessages(result.Messages)
			if len(next.Messages) < len(result.Messages) {
				next.Issue = fmt.Sprintf("浮窗仅显示最近 %d 条消息。", monitorMessageLimit)
			}
		}
		cx.Post(func() {
			s := l.state.GetUntracked()
			if ctx.Err() != nil || dialogueSelection(s) != d.query {
				return
			}
			if errors.Is(err, ring.ErrInactive) || ws != w.ws || !reflect.DeepEqual(reg, w.ringRegistry()) ||
				!slices.Equal(scope.Recent, w.recentProjects()) {
				l.setPage("list")
				return
			}
			d.query.Round, d.query.At = next.Round, next.At
			d.stop = cx.AfterFunc(launcherInterval, func() { w.refreshLauncherDialogue(ctx, q) })
			s.Dialogue = next
			l.state.Set(s)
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
