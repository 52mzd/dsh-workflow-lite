//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

type visit struct {
	Visit
	Token string `json:"token"`
	Host  string `json:"host"`
	Round int    `json:"round"`
}
type snapshot struct {
	card
	Steps    []Step  `json:"steps"`
	Edges    []Edge  `json:"edges"`
	Visits   []visit `json:"visits"`
	Current  string  `json:"current"`
	Revision string  `json:"revision"`
	canvas   json.RawMessage
	end      map[string]int64
	versions map[string]evidence.LogVersion
	root     string
	task     string
}
type cached struct {
	fp         [32]byte
	canvasHash [32]byte
	graph      Graph
	touched    time.Time
	refreshed  time.Time
}

func hash(v any) [32]byte { b, _ := json.Marshal(v); return sha256.Sum256(b) }

func (db *Service) snapshot(ctx context.Context, scope Scope, s source, base, dir *os.Root, entries []follow.Entry) (snapshot, error) {
	id, e, root := s.ID, s.entry, s.project.Path
	z := db.cache[id]
	if z == nil {
		if len(db.cache) >= 16 {
			var oldest string
			for k, v := range db.cache {
				if oldest == "" || v.touched.Before(db.cache[oldest].touched) {
					oldest = k
				}
			}
			delete(db.cache, oldest)
		}
		z = new(cached)
		db.cache[id] = z
	}
	z.touched = time.Now()

	var only []string
	if s.temporary {
		if len(s.sessions) == 0 {
			return snapshot{}, missing
		}
		only = s.sessions
	}
	versions := make(map[string]evidence.LogVersion)
	found, rows, err := s.project.feed.ReadSnapshot(ctx, root, e.Generation, only, versions)
	if err != nil || len(found) != 1 || found[0].Generation != e.Generation {
		return snapshot{}, missing
	}
	if found[0] != e {
		return snapshot{}, changedSnapshot
	}
	s.Live = s.Live && !e.Archived && e.Status != "completed"
	s.Title = strings.ReplaceAll(e.Title, root, ".")
	s.Status = e.Status
	s.Archived = e.Archived
	s.Updated = max(s.Updated, e.Updated)
	owners := map[string]int64{}

	for _, row := range rows {
		if key, ok := strings.CutPrefix(row.ID, "external:"); ok {
			owners[key] = 0
		}
	}
	if !s.temporary {
		for key, until := range s.project.sessionRecords(ctx, base, entries)[e.ID] {
			if ctx.Err() != nil {
				return snapshot{}, missing
			}
			if _, exists := owners[key]; exists {
				continue
			}
			if row, ok := follow.RecordedSession(ctx, db.logs, root, e, key, until, versions); ok {
				owners[key] = until
				rows = append(rows, row)
			}
		}
		// A canceled final scan is indistinguishable from an absent record.
		// Never project or cache that incomplete set of sessions.
		if ctx.Err() != nil {
			return snapshot{}, missing
		}
		if scope.Managed != nil {
			rows, err = scope.Managed(root, e, rows)
			if err != nil {
				return snapshot{}, unavailable
			}
		}
	}
	slices.SortStableFunc(rows, func(a, b upstream.Session) int { return strings.Compare(a.ID, b.ID) })
	stamps := artifactStamps(base, dir)
	// Per-phase hosts stay private to Go, so include them explicitly in
	// cache invalidation without extending the launcher's wire protocol.
	var managed []upstream.ManagedPhase
	for _, row := range rows {
		managed = append(managed, row.Managed...)
	}
	// ReceiptVersion is private and therefore absent from the JSON hash of e.
	fp := hash([]any{e, e.ReceiptVersion, rows, managed, stamps, s.Live})
	if fp != z.fp || time.Since(z.refreshed) > 30*time.Second {
		g, err := db.projectGraph(ctx, root, e, rows, s.Live)
		if err != nil {
			return snapshot{}, err
		}

		z.graph = g
		z.canvasHash = sha256.Sum256(g.Canvas)
		z.fp = fp
		z.refreshed = time.Now()
	}
	g := z.graph
	s.Hosts = slices.Clone(s.Hosts)
	a := snapshot{card: s.card, Steps: slices.Clone(g.Steps), Edges: g.Edges, Visits: []visit{}, end: owners, root: root, task: filepath.Base(e.Ref)}
	a.versions = versions
	a.canvas = g.Canvas
	if a.Steps == nil {
		a.Steps = []Step{}
	}
	if a.Edges == nil {
		a.Edges = []Edge{}
	}
	rounds := map[string]int{}
	occurrences := map[string]int{}
	for _, v := range g.Visits {
		key := v.Key
		if v.At <= 0 {
			continue
		}
		host := v.ManagedHost
		if host == "" {
			end, exists := owners[key]
			if !exists || key == "" || end != 0 && v.At > end {
				continue
			}
			host, _, _ = strings.Cut(key, "_")
		} else {
			key = "managed"
		}
		if host == "both" {
			a.Hosts.add("dsh")
			a.Hosts.add("codex")
		} else {
			a.Hosts.add(host)
		}
		rounds[v.ID]++
		// Round numbers can change when an earlier client is recovered.
		stamp := opaque(id, key, v.ID, strconv.FormatInt(v.At, 10))
		occurrences[stamp]++
		token := opaque(stamp, strconv.Itoa(occurrences[stamp]))
		a.Visits = append(a.Visits, visit{v, token, host, rounds[v.ID]})
	}
	if a.Live {
		a.Current = g.Current
		if a.Current == "" && len(a.Visits) > 0 {
			v := a.Visits[len(a.Visits)-1]
			if !v.Tied && !receiptHost(v.Host) {
				a.Current = v.ID
			}
		}
	}
	for i, x := range a.Steps {
		if x.ID == a.Current {
			a.Steps[i].Status = "running"
		} else if x.Status == "running" {
			if e.Archived || e.Status == "completed" {
				a.Steps[i].Status = "done"
			} else {
				a.Steps[i].Status = "seen"
			}
		}
	}
	h := hash([]any{a.Title, a.Steps, a.Edges, a.Visits, a.Current, a.Live, a.Status, a.Archived, e.Ref, stamps, z.canvasHash})
	a.Revision = opaque(string(h[:]))
	return a, nil
}

func artifactStamps(base, task *os.Root) []any {
	var out []any
	for _, name := range []string{"workflow.md", "task.json", "prd.md", "review.md", "implement.md", "design.md", "record.md", "check.jsonl", "implement.jsonl"} {
		dir := task
		if name == "workflow.md" {
			dir = base
		}
		f, info := openDocument(dir, name)
		if f == nil {
			out = append(out, nil)
			continue
		}
		identity, _ := evidence.DirectoryIdentity(f)
		f.Close()
		out = append(out, identity, info.ModTime().UnixNano(), info.Size())
	}
	return out
}

type messageSet struct {
	Messages []evidence.Message `json:"messages"`
	Note     string             `json:"note"`
	window   visitWindow
}

// A live visit's wall-clock cutoff advances every poll. Its actual
// boundaries change only when another visit or an archive is observed.
type visitWindow struct {
	end, next int64
	initial   bool
}

type visitReader interface {
	ReadVisitAt(ctx context.Context, version *evidence.LogVersion, root, key, task string, at, until int64, initial bool) ([]evidence.Message, bool)
}

func (s snapshot) conversation(ctx context.Context, logs visitReader, token string) messageSet {
	out := messageSet{Messages: []evidence.Message{}}
	i := slices.IndexFunc(s.Visits, func(v visit) bool { return v.Token == token })
	if i < 0 {
		out.Note = "该次执行已更新，请重新选择。"
		return out
	}
	v := s.Visits[i]
	if receiptHost(v.Host) {
		out.Note = client.Lookup(v.Host).Name + " 的只读预览仅显示已确认的步骤。完整对话请在原客户端查看。"
		return out
	}
	if v.ManagedHost != "" {
		out.Note = "此步骤来自托管记录，无法唯一确认所属会话。"
		return out
	}
	if v.Tied {
		out.Note = "多条记录时间相同，无法确认对话归属。"
		return out
	}
	until := s.end[v.Key]
	out.window.end = until
	if until == 0 {
		until = time.Now().UnixMilli()
	}
	first := true
	for j, row := range s.Visits {
		if row.Key != v.Key {
			continue
		}
		if j < i {
			first = false
			continue
		}
		if j > i {
			out.window.next = row.At
			until = min(until, row.At-1)
			break
		}
	}
	if until < v.At {
		out.Note = "同一时刻切换步骤，期间没有独立对话。"
		return out
	}
	initial := first && (v.ID == "1.0" || v.ID == "1.4")
	out.window.initial = initial
	var version *evidence.LogVersion
	if s.versions != nil {
		// A missing cursor (for example a projection-only row) is invalid.
		current := s.versions[v.Key]
		version = &current
	}
	messages, ok := logs.ReadVisitAt(ctx, version, s.root, v.Key, s.task, v.At, until, initial)
	if !ok {
		out.Note = "无法唯一确认该次执行所属的会话轮次或任务，已隐藏对话。"
		return out
	}
	out.Messages = append(out.Messages, messages...)
	if len(out.Messages) == 0 {
		out.Note = "该次执行只有步骤信号，未找到可归属的用户或助手消息。"
	}
	return out
}
