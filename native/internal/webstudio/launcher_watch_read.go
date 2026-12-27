//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// One cache per subscription. The workspace, incremental log readers and
// managed-turn filters are never shared with the main window.
type launcherReader struct {
	root, runs string
	generation string
	sessions   []string
	temporary  bool
	feed       *follow.Feed
	onBound    func(*launcherSource, follow.Entry) bool
	receipts   follow.MonitorReceipts
	source     *launcherSource
	host       service
	ws         *workspace
	runStamp   time.Time
	guideStamp time.Time
	entry      follow.Entry
	changed    follow.Entry
	rows       []upstream.Session
	refresh    time.Time
	last       launcher.Project
}

func (r *launcherReader) offline(issue string) launcher.Project {
	r.refresh = time.Time{}
	if r.temporary || r.entry.ReceiptVersion != "" {
		r.empty("chat")
	}
	result := r.last
	result.Root, result.Name = r.root, filepath.Base(r.root)
	result.Status, result.Issue = "offline", issue
	return result
}

func (r *launcherReader) empty(status string) launcher.Project {
	r.entry, r.rows = follow.Entry{}, nil
	r.last = launcher.Project{Root: r.root, Name: filepath.Base(r.root), Status: status}
	return r.last
}

func (r *launcherReader) read(ctx context.Context) launcher.Project {
	return r.readSelection(ctx, nil)
}

func (r *launcherReader) readSelection(ctx context.Context, prior *launcherSource) launcher.Project {
	r.changed = follow.Entry{}
	r.receipts = follow.MonitorReceipts{}
	if r.ws == nil {
		ws, err := openWorkspace(r.root)
		if err != nil || ws.path != r.root {
			return r.offline("项目目录不可用")
		}
		r.ws = ws
	}
	if r.ws.check() != nil {
		return r.offline("项目目录不可用")
	}
	if _, err := os.Lstat(filepath.Join(r.root, ".specrune-disabled")); !errors.Is(err, os.ErrNotExist) {
		return r.empty("uninitialized")
	}
	spec := filepath.Join(r.root, ".specrune")
	folder, err := os.Lstat(spec)
	if errors.Is(err, os.ErrNotExist) {
		return r.empty("uninitialized")
	}
	if err != nil || !folder.IsDir() {
		return r.offline("无法读取 SpecRune 目录")
	}
	guide, err := os.Lstat(filepath.Join(spec, "workflow.md"))
	if errors.Is(err, os.ErrNotExist) {
		return r.empty("uninitialized")
	}
	if err != nil || !guide.Mode().IsRegular() {
		return r.offline("无法读取工作流")
	}
	if r.feed == nil {
		r.feed = follow.NewObservedFeed(nil)
	}
	generation := r.generation
	if prior != nil {
		generation = prior.generation
	}
	restricted := r.temporary || prior != nil
	var only []string
	if restricted {
		only = r.sessions
	}
	entries, rows, err := r.feed.ReadMonitorContext(ctx, r.root, generation, r.sessions, restricted, func(e follow.Entry, owners []follow.ObservedBinding, receipts follow.MonitorReceipts) bool {
		r.receipts = receipts
		if len(owners) == 0 {
			r.source = nil
			return true
		}
		if prior != nil && slices.ContainsFunc(owners, func(b follow.ObservedBinding) bool { return !slices.Contains(prior.owners, b) }) {
			return false
		}
		if r.onBound == nil {
			return true
		}
		if r.source == nil || r.source.ref != e.Ref || r.source.generation != e.Generation || r.source.host != e.Host || !slices.Equal(r.source.owners, owners) {
			r.source = &launcherSource{ref: e.Ref, generation: e.Generation, host: e.Host, owners: owners,
				feed: ring.MonitorFeed{Root: r.root, Identity: r.ws.identity, Events: r.feed}}
			if prior == nil {
				return r.onBound(r.source, e)
			}
		}
		return true
	})
	if err != nil {
		return r.offline("读取会话失败")
	}
	if len(entries) == 0 {
		r.source = nil
		return r.empty("chat")
	}
	entry := entries[0]
	// An active chat can switch tasks without changing the subscription.
	// Offline fallback must never carry the previous task's graph across.
	if r.entry.Ref != entry.Ref || r.entry.Generation != entry.Generation || r.entry.ReceiptSource != entry.ReceiptSource {
		r.empty("chat")
	}

	var sessions []upstream.Session
	for _, row := range rows {
		if row.Task == filepath.Base(entry.ID) && row.Cwd == r.root && len(row.External) != 0 {
			sessions = append(sessions, row)
		}
	}
	if !r.temporary {
		sessions, err = r.withManaged(entry, sessions)
		if err != nil {
			return r.offline("读取接力记录失败")
		}
	}
	// The feed reuses immutable observations for unchanged files. Allow a
	// periodic refresh for saved projections and artifact-only edits too.
	if r.entry == entry && r.guideStamp.Equal(guide.ModTime()) && time.Now().Before(r.refresh) && reflect.DeepEqual(r.rows, sessions) {
		if !r.feed.ReceiptsCurrent(ctx, r.root, entry, only...) {
			r.changed = entry
			return r.empty("chat")
		}
		return r.last
	}
	args, _ := json.Marshal(map[string]any{"ref": entry.Ref, "generation": entry.Generation, "diagram": true})
	request, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := r.host.Call(request, upstream.Request{
		Method: "launcher", Root: r.root, Roots: []string{r.root}, Sessions: sessions, Args: args,
	})
	var graph struct {
		Current string
		Updated int64
		Steps   []launcher.Step
		Recent  []struct {
			launcher.Step
			launcher.VisitMeta
			Managed string
		}
		RecentAt []int64
		Edges    []launcher.Edge
		Diagram  *launcher.Diagram
	}
	if err != nil || json.Unmarshal(raw, &graph) != nil || graph.Steps == nil {
		return r.offline("工作流服务不可用")
	}
	if r.ws.check() != nil {
		return r.offline("项目目录不可用")
	}
	if !r.feed.ReceiptsCurrent(ctx, r.root, entry, only...) {
		r.changed = entry
		return r.empty("chat")
	}
	project := launcher.Project{
		Root: r.root, Name: filepath.Base(r.root), Task: entry.Title, Ref: entry.Ref, Generation: entry.Generation,
		Updated: max(entry.Updated, graph.Updated), Status: "active",
		Current: graph.Current, Steps: graph.Steps, Edges: graph.Edges, RecentAt: graph.RecentAt,
		Diagram: graph.Diagram,
	}
	// A relay's latest client is not proof of who ran earlier steps.
	// Match the private receipt, including its exact execution time.
	var receipts map[runner.Phase]string
	for _, session := range sessions {
		if session.ID == "managed:"+entry.Generation {
			receipts = make(map[runner.Phase]string, len(session.Managed))
			for _, phase := range session.Managed {
				receipts[runner.Phase{ID: phase.ID, At: phase.At}] = phase.Host
			}
		}
	}
	for i, visit := range graph.Recent {
		if visit.Managed != "" {
			external := visit.Host
			visit.Host = ""
			if len(graph.RecentAt) == len(graph.Recent) {
				source := receipts[runner.Phase{ID: visit.ID, At: graph.RecentAt[i]}]
				if client.SupportsRelay(source) && (visit.Managed == "only" || visit.Managed == "mixed" && source == external) {
					visit.Host = source
				}
			}
		}
		project.Recent = append(project.Recent, visit.Step)
		project.RecentMeta = append(project.RecentMeta, visit.VisitMeta)
	}
	r.entry, r.guideStamp, r.rows = entry, guide.ModTime(), sessions
	r.refresh = time.Now().Add(30 * time.Second)
	r.last = project
	return project
}

// Runner saves by atomic rename. Only registered subscriptions may read
// private history, including turns started while hidden.
func (r *launcherReader) withManaged(entry follow.Entry, sessions []upstream.Session) ([]upstream.Session, error) {
	var stamp time.Time
	if info, err := os.Stat(r.runs); err == nil {
		stamp = info.ModTime()
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if r.ws.managed.dir == "" || !stamp.Equal(r.runStamp) {
		r.ws.setHistoryDir(r.runs)
		r.runStamp = stamp
	}
	return r.ws.managedSessions([]follow.Entry{entry}, sessions)
}
