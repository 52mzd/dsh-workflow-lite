//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Keep only verified steps and the intervals in which a local protocol
// adapter owned each client. Neither prompts nor transcripts enter this index.
type managedHistory struct {
	mu               sync.Mutex
	dir, workspaceID string
	loaded           bool
	tasks            map[string]*managedTask // physical task generation
	windows          map[string]turnWindows  // canonical session or detached projection key
}

type managedTask struct {
	task, host string
	progress   []runner.Phase
	hosts      map[runner.Phase]string
}

type turnWindow struct{ start, end int64 }
type turnWindows []turnWindow

func (ws *workspace) setHistoryDir(dir string) {
	if ws.path != "" {
		ws.managed = managedHistory{
			dir: dir, workspaceID: workspaceGeneration(ws),
			tasks: make(map[string]*managedTask), windows: make(map[string]turnWindows),
		}
	}
}

func (ws *workspace) trackManaged(r runner.Run) {
	if r.Task == "" || r.Generation == "" || r.Workspace != ws.path {
		return
	}
	h := &ws.managed
	h.mu.Lock()
	defer h.mu.Unlock()
	h.record(r)
}

func (h *managedHistory) record(r runner.Run) {
	if r.WorkspaceID == "" || r.WorkspaceID != h.workspaceID || r.Task == "" || r.Generation == "" || r.ID == "" {
		return
	}
	for i, s := range r.Steps {
		key, err := follow.SessionKey(s.Host, s.Session)
		if i > r.Index || err != nil || s.SessionAt < r.Started || s.SessionAt <= 0 {
			continue
		}
		t := h.tasks[r.Generation]
		if t == nil {
			t = &managedTask{task: r.Task, hosts: make(map[runner.Phase]string)}
			h.tasks[r.Generation] = t
		}
		if r.Task != t.task {
			continue
		}
		end := s.EndedAt
		if end == 0 && (!r.Active() || i != r.Index) {
			end = max(r.Updated, s.SessionAt)
		}
		window := turnWindow{s.SessionAt, end}
		h.windows[key] = h.windows[key].record(window)
		if s.Host == "dsh" {
			// A detached DSH projection has only a generation key.
			h.windows[r.Generation] = h.windows[r.Generation].record(window)
		}
		for _, p := range s.Phases {
			if p.ID == "" || p.At < s.SessionAt || (end > 0 && p.At > end) {
				continue
			}
			var latest bool
			t.progress, latest = runner.RecordPhase(t.progress, p)
			if previous, ok := t.hosts[p]; !ok || previous == s.Host {
				t.hosts[p] = s.Host
			} else {
				// Two receipts claim the same ID and millisecond.
				t.hosts[p] = combinedHost(previous, s.Host)
			}
			if latest {
				t.host = s.Host
			}
		}
		// RecordPhase trims long histories. Drop the same provenance rows.
		if len(t.hosts) > len(t.progress) {
			retained := make(map[runner.Phase]string, len(t.progress))
			for _, p := range t.progress {
				retained[p] = t.hosts[p]
			}
			t.hosts = retained
		}
	}
}

// A workspace permits a single relay at a time. Index its non-overlapping
// turns by start time; a resumed thread can span many historical runs.
func (w turnWindows) record(window turnWindow) turnWindows {
	i, found := slices.BinarySearchFunc(w, window.start, compareStart)
	if found {
		// An older live checkpoint cannot reopen a completed takeover.
		if window.end > 0 {
			w[i] = window
		}
		return w
	}
	return slices.Insert(w, i, window)
}

func compareStart(w turnWindow, at int64) int { return cmp.Compare(w.start, at) }

// CLI logs contain proposals, including denied and cancelled calls. Only
// while a turn is managed, replace those signals with protocol completions.
// Preserve evidence before a takeover, between turns and in other clients.
func (w turnWindows) owns(at int64) bool {
	if at == 0 {
		return len(w) > 0
	}
	i, found := slices.BinarySearchFunc(w, at, compareStart)
	return found || i > 0 && (w[i-1].end == 0 || at <= w[i-1].end)
}

type observation struct {
	Scoped     bool `json:"scoped,omitempty"`
	Detached   bool `json:"detached,omitempty"`
	Projection *struct {
		Steps   []json.RawMessage `json:"steps"`
		SavedAt int64             `json:"savedAt,omitempty"`
	} `json:"projection,omitempty"`
	Generation string            `json:"generation"`
	Ref        string            `json:"ref"`
	Calls      []json.RawMessage `json:"calls,omitempty"`
	Steps      []json.RawMessage `json:"steps,omitempty"`
	Cursor     string            `json:"cursor,omitempty"`
	CursorAt   int64             `json:"cursorAt,omitempty"`
}

func (w turnWindows) filter(raw json.RawMessage) json.RawMessage {
	var o observation
	if json.Unmarshal(raw, &o) != nil {
		return nil
	}
	managed := func(raw json.RawMessage) bool {
		var event struct{ At int64 }
		return json.Unmarshal(raw, &event) != nil || w.owns(event.At)
	}
	o.Calls = slices.DeleteFunc(o.Calls, managed)
	o.Steps = slices.DeleteFunc(o.Steps, managed)
	if p := o.Projection; p != nil {
		// Untimed cards are unambiguous only in a snapshot that predates
		// the first controlled turn. Otherwise require the event's own time.
		if len(w) > 0 && (p.SavedAt <= 0 || p.SavedAt >= w[0].start) {
			p.Steps = slices.DeleteFunc(p.Steps, managed)
		}
		if len(p.Steps) == 0 {
			o.Projection = nil
		}
	}
	if len(o.Calls)+len(o.Steps) == 0 && o.Projection == nil {
		return nil
	}
	if w.owns(o.CursorAt) {
		o.Cursor, o.CursorAt = "", 0
	}
	data, _ := json.Marshal(o)
	return data
}

// Publish the same read-only observation shape as the native feed. Mixing
// unscoped Session.Steps with External would make the upstream host hide all
// earlier observations for this task. No addressable client is created here.
func (t *managedTask) report(root string, e follow.Entry) upstream.Session {
	last := t.progress[len(t.progress)-1]
	o := observation{Generation: e.Generation, Ref: e.Ref, Cursor: last.ID, CursorAt: last.At}
	phases := make([]upstream.ManagedPhase, 0, len(t.progress))
	for _, p := range t.progress {
		phases = append(phases, upstream.ManagedPhase{ID: p.ID, At: p.At, Host: t.hosts[p]})
		step, _ := json.Marshal(struct {
			runner.Phase
			Via string `json:"via"`
		}{p, "main"})
		o.Steps = append(o.Steps, step)
	}
	data, _ := json.Marshal(o)
	return upstream.Session{ID: "managed:" + e.Generation, Cwd: root, Host: t.host, Task: t.task, Updated: last.At, External: data, Managed: phases, RelaySnapshot: true}
}

func (ws *workspace) managedSessions(entries []follow.Entry, rows []upstream.Session) ([]upstream.Session, error) {
	h := &ws.managed
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.dir != "" && !h.loaded {
		history, err := runner.SessionHistory(h.dir, ws.path)
		if err != nil {
			return nil, fmt.Errorf("无法读取受管会话记录，%w", err)
		}
		for _, r := range slices.Backward(history) {
			h.record(r)
		}
		h.loaded = true
	}
	if len(h.tasks) == 0 {
		return rows, nil
	}
	out := make([]upstream.Session, 0, len(rows)+len(entries))
	for _, row := range rows {
		key, external := strings.CutPrefix(row.ID, "external:")
		if strings.HasPrefix(key, "dsh_session-") {
			key = "dsh_" + strings.TrimPrefix(key, "dsh_session-")
		}
		// The client might have changed its pointer mid-turn. Its pending
		// proposals belong to neither task until a bound success is observed.
		if windows := h.windows[key]; external && len(windows) > 0 {
			row.External = windows.filter(row.External)
			if row.External == nil {
				continue
			}
		}
		out = append(out, row)
	}
	for _, e := range entries {
		if t := h.tasks[e.Generation]; t != nil && len(t.progress) > 0 && t.task == filepath.Base(e.ID) {
			out = append(out, t.report(ws.path, e))
		}
	}
	return out, nil
}
