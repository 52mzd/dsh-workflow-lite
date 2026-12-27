//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"encoding/json"
	"maps"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Recent Codex versions store actual executions in item_completed. One code
// cell can produce many executions, with IDs unrelated to the JS call ID.
// Once this stream appears, prefer it to request-side guesses for that type
// of tool going forward. Older turns retain their own evidence.
type codexTurn struct {
	start            int
	shell, patch     bool
	active, receipts bool
	spawns           map[int]pendingSpawn // indexed by original request position
}

type pendingSpawn struct {
	id            string
	collaboration bool
}

// Legacy rollouts with neither call IDs nor a result stream are still readable.
// In a live turn, wait for an acknowledgement before exposing a proposal to
// the graph: a later retraction cannot undo an already merged history card.
func (t *codexTurn) recordSpawn(id, namespace string, index int) bool {
	if namespace == "multi_agent_v1" {
		t.receipts = true
	}
	collaboration := namespace == "collaboration"
	if id == "" || len(id) > 1024 {
		return !t.receipts && !collaboration
	}
	if t.spawns == nil {
		t.spawns = make(map[int]pendingSpawn)
	}
	t.spawns[index] = pendingSpawn{id: id, collaboration: collaboration}
	return true
}

// Parallel results can arrive in reverse order. Don't expose a younger fix
// before the review that determines its meaning has been resolved.
func (l *sessionLog) confirmedEvents() []Event {
	end := len(l.events)
	for pos, pending := range l.turn.spawns {
		if l.turn.active || l.turn.receipts || pending.collaboration {
			end = min(end, pos)
		}
	}
	return l.events[:end]
}

func (t *codexTurn) spawnPosition(id string) int {
	position := -1
	for pos, pending := range t.spawns {
		if pending.id == id {
			if position >= 0 {
				return -1 // ambiguous ID, never guess which request succeeded
			}
			position = pos
		}
	}
	return position
}

var collaborationTask = regexp.MustCompile(`^/root(/[a-z0-9_]+)+$`)

// Desktop collaboration reports the spawned task as a JSON string instead
// of a CollabAgentToolCall. Only inspect the output of that exact request.
// A terminal error or unrecognized response must release later events.
func (l *sessionLog) collaborationOutput(id string, line []byte) {
	position := l.turn.spawnPosition(id)
	if position < 0 || !l.turn.spawns[position].collaboration {
		return
	}
	var row struct{ Payload struct{ Output string } }
	var result map[string]string
	if len(line) <= 4096 && json.Unmarshal(line, &row) == nil &&
		json.Unmarshal([]byte(row.Payload.Output), &result) == nil && len(result) == 1 && collaborationTask.MatchString(result["task_name"]) {
		l.finishSpawn(position, "completed")
	} else {
		l.finishSpawn(position, "failed")
	}
}

func (l *sessionLog) finishSpawn(position int, status string) {
	if position < 0 {
		return
	}
	switch status {
	case "completed":
		l.events[position].Unconfirmed = false
		delete(l.turn.spawns, position)
		l.last = Query{}
	case "failed", "denied", "rejected", "cancelled", "canceled", "aborted":
		l.dropRequests(func(i int, _ Event) bool { return i == position })
	}
}

func (l *sessionLog) endCodexTurn(aborted bool) {
	if len(l.turn.spawns) != 0 {
		// A complete old-style turn with no result stream is request-only.
		l.dropRequests(func(i int, _ Event) bool {
			pending, ok := l.turn.spawns[i]
			return ok && (aborted || l.turn.receipts || pending.collaboration)
		})
		l.turn.spawns = nil
		l.last = Query{}
	}
	l.turn.active = false
}

// refresh operates on a shallow copy. Allocate only on the first removal,
// moving pending dispatch positions along with their requests.
func (l *sessionLog) dropRequests(drop func(int, Event) bool) {
	var kept []Event
	for j, e := range l.events[l.turn.start:] {
		i := l.turn.start + j
		if drop(i, e) {
			if kept == nil {
				kept = make([]Event, i, len(l.events))
				copy(kept, l.events[:i])
			}
			delete(l.turn.spawns, i)
			continue
		}
		if kept != nil {
			if pending, ok := l.turn.spawns[i]; ok {
				delete(l.turn.spawns, i)
				l.turn.spawns[len(kept)] = pending
			}
			kept = append(kept, e)
		}
	}
	if kept != nil {
		l.events, l.last = kept, Query{}
	}
}

func (t codexTurn) hasResult(e Event) bool {
	return (t.shell && e.Tool == "exec") || (t.patch && e.Tool == "apply_patch")
}

func (l *sessionLog) preferResults(shell bool) {
	if (shell && l.turn.shell) || (!shell && l.turn.patch) {
		return
	}
	which := codexTurn{shell: shell, patch: !shell}
	if shell {
		l.turn.shell = true
	} else {
		l.turn.patch = true
	}
	l.dropRequests(func(_ int, e Event) bool { return which.hasResult(e) })
}

func executionDir(uri string) string {
	if filepath.IsAbs(uri) {
		return uri
	}
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	path := u.Path
	if runtime.GOOS == "windows" && len(path) > 3 && path[0] == '/' && path[2] == ':' {
		path = path[1:]
	}
	if !filepath.IsAbs(path) {
		return ""
	}
	return filepath.FromSlash(path)
}

// Decode only the operation, never stdout, the diff or other conversation
// content. Even failed operations establish that the result stream exists.
func (l *sessionLog) readCodexItem(line []byte, root string) bool {
	var row struct {
		Type, Timestamp string
		Payload         struct {
			Type string
			Item struct {
				ID, Tool          string
				Type, Status, Cwd string
				ExitCode          *int `json:"exit_code"`
				Command           []string
				Changes           map[string]struct {
					MovePath string `json:"move_path"`
				}
			}
		}
	}
	if json.Unmarshal(line, &row) != nil || row.Type != "event_msg" {
		return false
	}
	switch row.Payload.Type {
	case "task_started":
		l.endCodexTurn(false)
		l.turn.start = len(l.events)
		l.turn.active = true
		return true
	case "task_complete", "turn_aborted":
		l.endCodexTurn(row.Payload.Type == "turn_aborted")
		return true
	case "item_completed":
	default:
		return true
	}
	item := row.Payload.Item
	stamp, err := time.Parse(time.RFC3339Nano, row.Timestamp)
	if err != nil || stamp.UnixMilli() <= 0 {
		return true
	}
	at := stamp.UnixMilli()
	switch item.Type {
	case "CollabAgentToolCall":
		if item.Tool == "spawn_agent" {
			l.turn.receipts = true
			l.finishSpawn(l.turn.spawnPosition(item.ID), item.Status)
		}
	case "CommandExecution":
		l.preferResults(true)
		if item.Status != "completed" || item.ExitCode == nil || *item.ExitCode != 0 {
			return true
		}
		cwd := executionDir(item.Cwd)
		if cwd == "" {
			return true
		}
		l.events = appendInvocation(l.events, root, cwd, "exec", arguments{Argv: item.Command}, at, l.nextBatch())
	case "FileChange":
		l.preferResults(false)
		if item.Status != "completed" || len(item.Changes) > 512 {
			return true
		}
		cwd := l.cwd
		if item.Cwd != "" {
			cwd = executionDir(item.Cwd)
			if !inside(root, cwd) {
				return true
			}
		}
		// A patch is atomic. Do not let randomized Go map iteration decide
		// whether a source change predates a review in the same batch.
		for _, name := range slices.Sorted(maps.Keys(item.Changes)) {
			change := item.Changes[name]
			if change.MovePath != "" {
				name = change.MovePath
			}
			if strings.HasPrefix(name, "file:") {
				name = executionDir(name)
			}
			if path := workspacePath(root, cwd, name); path != "" {
				l.events = append(l.events, Event{Tool: "apply_patch", Via: "main", Path: path, At: at})
			}
		}
	}
	return true
}
