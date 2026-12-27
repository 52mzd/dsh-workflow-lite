//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

// ReceiptSource is injected only into read-only observers of selected roots.
// The source validates and merges v1 windows before returning them.
type ReceiptSource interface {
	Read(context.Context, string) (receipts.Window, error)
}

// ObservedKey accepts the exact pointer key. In particular, a Pi session
// starting with "session-" is not an alias for one without the prefix.
func ObservedKey(host, session string) (string, error) {
	if host != "pi" && host != "opencode" {
		return SessionKey(host, session)
	}
	key := host + "_" + session
	if !keySuffix.MatchString(session) || len(key) > 160 || strings.HasPrefix(key, "pi_process_") {
		return "", errors.New("无效的观察会话标识。")
	}
	return key, nil
}

type receiptPointer struct {
	Host     string `json:"platform"`
	Owner    string `json:"context_key_hash"`
	Ref      string `json:"current_task"`
	Identity string `json:"workflow_task_hash"`
	Binding  string `json:"workflow_binding_id"`
}

type receiptMatch struct {
	pointer                receiptPointer
	version                pointerVersion
	key, generation, epoch string
	stream                 receipts.Stream
}

var (
	receiptID   = regexp.MustCompile(`^[0-9a-f]{24}$`)
	receiptSlug = regexp.MustCompile(`^[A-Za-z0-9._-]{1,255}$`)
)

type receiptStamp struct {
	info    os.FileInfo
	changed int64
}

func readPrivateFile(dir *os.Root, name string, limit int64) ([]byte, receiptStamp) {
	file, info := evidence.OpenRegular(dir, name)
	if file == nil {
		return nil, receiptStamp{}
	}
	defer file.Close()
	if info.Size() > limit {
		return nil, receiptStamp{}
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) != info.Size() {
		return nil, receiptStamp{}
	}
	after, err := file.Stat()
	if err != nil || !sameVersion(info, after) {
		return nil, receiptStamp{}
	}
	return data, receiptStamp{after, evidence.WorkflowFileChangeTime(file, after)}
}

func pointerTask(spec *os.Root, p receiptPointer, active bool) string {
	slug, ok := strings.CutPrefix(p.Ref, ".specrune/tasks/")
	if !ok || !receiptSlug.MatchString(slug) || slug == "." || slug == ".." || slug == "archive" || !filepath.IsLocal(slug) {
		return ""
	}
	name := filepath.Join("tasks", slug)
	if !plain(spec, name) {
		return ""
	}
	dir, err := spec.Open(name)
	if err != nil {
		return ""
	}
	defer dir.Close()
	generation, _ := evidence.DirectoryIdentity(dir)
	if generation == "" || p.Identity != "" && p.Identity != evidence.WorkflowDirectoryID(dir) {
		return ""
	}
	if !active {
		return generation
	}
	data, _ := readPrivateFile(spec, filepath.Join(name, "task.json"), 1<<20)
	var task struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(data, &task) != nil || (task.Status != "in_progress" && task.Status != "planning") {
		return ""
	}
	return generation
}

// workflow.read reports the directory entry spelling. A pointer may use
// another spelling on a case-insensitive volume. Both opens must resolve to
// the same device, file index and creation time, with a matching task hash.
func sameReceiptTask(spec *os.Root, p receiptPointer, ref, generation string) bool {
	if p.Ref == ref {
		return true
	}
	if !strings.EqualFold(p.Ref, ref) {
		return false
	}
	p.Ref = ref
	return pointerTask(spec, p, false) == generation
}

func receiptIssue(err error) string {
	switch {
	case errors.Is(err, receipts.ErrMissing):
		return "missing"
	case errors.Is(err, receipts.ErrUnavailable):
		return "unsupported"
	default:
		return "invalid"
	}
}

type receiptQuery struct {
	only    []string
	live    bool
	monitor *MonitorReceipts
	recheck bool // only contains keys already identified by this inventory
}

const receiptSessions = ".runtime/sessions"

type receiptScope struct {
	spec                     *os.Root
	runtime, sessions, tasks os.FileInfo
	pending                  receiptStamp
}

func (s receiptScope) valid() bool {
	for _, d := range []struct {
		name string
		info os.FileInfo
	}{{".runtime", s.runtime}, {receiptSessions, s.sessions}, {"tasks", s.tasks}} {
		now, err := s.spec.Lstat(d.name)
		if err != nil || !now.IsDir() || !os.SameFile(now, d.info) {
			return false
		}
	}
	pending, ok := pendingSignal(s.spec)
	return ok && s.pending.same(pending)
}

func (q receiptQuery) keys(spec *os.Root) []string {
	var keys []string
	add := func(key string) {
		host, id, _ := strings.Cut(key, "_")
		if host != "pi" && host != "opencode" {
			return
		}
		if check, err := ObservedKey(host, id); err == nil && check == key {
			keys = append(keys, key)
		}
	}
	if q.recheck {
		// Reopen only the previously matched pointers. matchPointer still
		// checks their exact key hashes, task identities and binding IDs.
		for _, key := range q.only {
			add(key)
		}
		return keys
	}
	files, err := fs.ReadDir(spec.FS(), receiptSessions)
	if err != nil {
		return nil
	}
	for _, f := range files {
		key, ok := strings.CutSuffix(f.Name(), ".json")
		if ok && (q.only == nil || slices.Contains(q.only, key)) {
			add(key)
		}
	}
	return keys
}

// The CLI verifies the window and identifies a run. Validate the selected
// directory tree before and after that call, then intersect with current
// pointers. Never use a user-supplied path as a command or CLI location.
func (q receiptQuery) read(ctx context.Context, source ReceiptSource, root string) []receiptMatch {
	if source == nil || ctx.Err() != nil || !filepath.IsAbs(root) || filepath.Dir(root) == root {
		return nil
	}
	if q.only != nil && !slices.ContainsFunc(q.only, func(key string) bool {
		return strings.HasPrefix(key, "pi_") || strings.HasPrefix(key, "opencode_")
	}) {
		return nil
	}
	physical, err := filepath.EvalSymlinks(root)
	if err != nil || physical != root {
		return nil
	}
	project, err := os.OpenRoot(root)
	if err != nil {
		return nil
	}
	defer project.Close()
	if _, err := project.Lstat(".specrune-disabled"); !os.IsNotExist(err) || !plain(project, ".specrune") {
		return nil
	}
	spec, err := project.OpenRoot(".specrune")
	if err != nil {
		return nil
	}
	defer spec.Close()
	scope := receiptScope{spec: spec}
	scope.runtime, _ = spec.Lstat(".runtime")
	if scope.runtime == nil || !scope.runtime.IsDir() {
		return nil
	}
	scope.sessions, _ = spec.Lstat(receiptSessions)
	scope.tasks, _ = spec.Lstat("tasks")
	if scope.sessions == nil || !scope.sessions.IsDir() || scope.tasks == nil || !scope.tasks.IsDir() {
		return nil
	}
	keys := q.keys(spec)
	if len(keys) == 0 {
		return nil
	}
	pending, ok := pendingSignal(spec)
	if !ok {
		return nil
	}
	scope.pending = pending
	window, readErr := source.Read(ctx, root)
	if ctx.Err() != nil || !scope.valid() {
		return nil
	}
	dir, err := project.Open(".")
	if err != nil {
		return nil
	}
	worktree := evidence.WorkflowDirectoryID(dir)
	dir.Close()
	if readErr == nil && (worktree == "" || window.Worktree != worktree || window.Schema != 1 ||
		window.Repo == "" || window.Seq != 0 && window.Epoch == "") {
		readErr = receipts.ErrInvalid
	}
	matches := q.match(ctx, scope, keys, window, readErr)
	if scope.pending.info != nil {
		if q.monitor != nil {
			matches = slices.DeleteFunc(matches, q.monitor.unconfirmed)
		} else {
			matches = scope.confirmed(ctx, source, root, window, matches)
		}
	}
	if ctx.Err() != nil || !scope.valid() || !currentReceiptRoot(project, spec, root) {
		return nil
	}
	scope.checkBindings(ctx, source, root, window, matches)
	if ctx.Err() != nil {
		return nil
	}
	if q.live {
		matches = slices.DeleteFunc(matches, func(m receiptMatch) bool { return !m.stream.Active })
	}
	return matches
}

func (q receiptQuery) match(ctx context.Context, scope receiptScope, keys []string, window receipts.Window, readErr error) []receiptMatch {
	streams := map[string]receipts.Stream{}
	if readErr == nil {
		now := time.Now()
		workflow := scope.workflow(window, now)
		for _, stream := range workflow.Streams(window, now) {
			if !q.live || stream.Active {
				streams[stream.Session] = stream
			}
		}
	}
	// An idle discovery pass needs no task body or session file.
	if q.live && len(streams) == 0 {
		return nil
	}
	var matches []receiptMatch
	for _, key := range keys {
		if ctx.Err() != nil {
			return nil
		}
		hash := evidence.WorkflowHash(key)
		stream, present := streams[hash]
		if q.live && !present {
			continue
		}
		m, ok := scope.matchPointer(key, hash, stream, readErr)
		if !ok {
			continue
		}
		m.epoch = window.Epoch
		matches = append(matches, m)
	}
	return matches
}

func (s receiptScope) matchPointer(key, hash string, stream receipts.Stream, readErr error) (receiptMatch, bool) {
	spec := s.spec
	data, stamp := readPrivateFile(spec, filepath.Join(receiptSessions, key+".json"), 64<<10)
	host, _, _ := strings.Cut(key, "_")
	var p receiptPointer
	if stamp.info == nil || json.Unmarshal(data, &p) != nil || p.Host != host || (p.Owner != "" && p.Owner != hash) {
		return receiptMatch{}, false
	}
	generation := pointerTask(spec, p, stream.Active)
	if generation == "" {
		return receiptMatch{}, false
	}
	m := receiptMatch{pointer: p, key: key, generation: generation}
	switch {
	case readErr != nil:
		m.stream.Status = receiptIssue(readErr)
	case stream.Session == "" || p.Owner == "" || p.Identity == "" || !receiptID.MatchString(p.Binding):
		// Old pointers are useful only to explain why a task is static.
		m.stream.Status = "missing"
	case stream.Host != host || !sameReceiptTask(spec, p, stream.TaskRef, generation):
		m.stream.Status = "changed"
	default:
		m.version.receiptStamp = stamp
		if s.pending.info != nil && stream.Active {
			m.version.pending = s.pending
			m.version.ref, m.version.digest = p.Ref, evidence.WorkflowHash(string(data))
		}
		m.pointer.Ref = stream.TaskRef
		m.stream = stream
	}
	return m, true
}

func currentReceiptRoot(project, spec *os.Root, root string) bool {
	if _, err := project.Lstat(".specrune-disabled"); !os.IsNotExist(err) {
		return false
	}
	for _, pinned := range []*os.Root{project, spec} {
		before, err := pinned.Stat(".")
		actual, currentErr := os.Lstat(pinned.Name())
		if err != nil || currentErr != nil || !actual.IsDir() || !os.SameFile(before, actual) {
			return false
		}
	}
	resolved, err := filepath.EvalSymlinks(root)
	return err == nil && resolved == root
}

// ReceiptActivity discovers only verified bindings within a root the caller
// has already authorized for observation. It never opens a client home.
func ReceiptActivity(ctx context.Context, source ReceiptSource, root string) []evidence.Activity {
	var live []evidence.Activity
	for _, match := range (receiptQuery{live: true}).read(ctx, source, root) {
		if s := match.stream; s.Active {
			_, id, _ := strings.Cut(match.key, "_")
			live = append(live, evidence.Activity{Host: s.Host, Session: id, Cwd: root, Updated: s.Updated.UnixMilli()})
		}
	}
	return live
}
