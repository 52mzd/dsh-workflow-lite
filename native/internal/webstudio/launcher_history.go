//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"sync/atomic"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/nsgo-dev/nsgo/core"
)

// Only mounted by the history tab. It shares the task reader, not the
// currently inspected visit or any renderer permissions.
func (w *Window) monitorHistory(cx *core.Scope, p launcher.Project) func() []launcher.VisitExcerpt {
	// Only the UI thread reads the state signal. The serialized worker owns
	// the private visit identities and drops them as rows leave the trail.
	var latest atomic.Pointer[launcher.Project]
	initial := w.monitor.state.GetUntracked().Current()
	latest.Store(&initial)
	cx.Effect(func() {
		current := w.monitor.state.Get().Current()
		latest.Store(&current)
	})
	var rows []ring.MonitorVisit
	reader := w.monitorDialogueReader(monitorTask(p))
	var empty []launcher.VisitExcerpt
	return readPreview(w, cx, reader, launcherInterval, empty, &empty, func(ctx context.Context, db *ring.Service, scope ring.Scope, q ring.StepRequest) []launcher.VisitExcerpt {
		project := latest.Load()
		n := len(project.Recent)
		if monitorTask(*project) != q || n == 0 || n > ring.MonitorTrailLimit || n != len(project.RecentAt) {
			rows = nil
			return nil
		}
		next := make([]ring.MonitorVisit, n)
		for i, step := range project.Recent {
			next[i] = ring.MonitorVisit{ID: step.ID, At: project.RecentAt[i]}
			for _, previous := range rows {
				if previous.ID == next[i].ID && previous.At == next[i].At {
					next[i] = previous
					break
				}
			}
		}
		rows = next
		history, err := db.ReadMonitorTrail(ctx, scope, q, rows)
		if err != nil {
			return nil
		}
		out := make([]launcher.VisitExcerpt, len(history))
		for i, row := range history {
			out[i] = launcher.VisitExcerpt{StepID: row.ID, At: row.At, Host: row.Host, Text: row.Text}
		}
		return out
	})
}
