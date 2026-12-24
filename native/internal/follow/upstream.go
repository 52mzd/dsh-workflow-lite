//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Entry is navigation metadata only. WorkflowView obtains the actual graph,
// source key and instance from the upstream workflow service.
type Entry struct {
	HasChildren bool `json:"-"`
	// A session record names a task but not its physical generation.
	Recreated  bool   `json:"-"`
	Created    int64  `json:"-"`
	ID         string `json:"id"`
	Title      string `json:"title"`
	Ref        string `json:"ref"`
	Host       string `json:"host,omitempty"`
	Active     bool   `json:"active"`
	Status     string `json:"status"`
	Archived   bool   `json:"archived"`
	Updated    int64  `json:"updated"`
	Generation string `json:"generation"`
}

// Feed supplies trusted observations to the local workflow service. No raw
// session data goes to the WebView and no derived document is built here.
type Feed struct {
	mu      sync.Mutex
	root    string
	index   index
	history *feedHistory
}

// Keep the incremental evidence reader scoped to its workspace. A navigation
// poll can scan task metadata while a full RPC is still reading client logs.
type feedHistory struct {
	mu     sync.Mutex
	reader *evidence.Reader
	cache  map[feedKey]cachedObservation
}

func NewFeed() *Feed { return new(Feed) }

type feedKey struct{ generation, binding string }
type cachedObservation struct {
	ref   string
	input evidence.Evidence
	data  json.RawMessage
}

type taskBinding struct {
	index   int
	binding Binding
}

type navigation struct {
	root     string
	entries  []Entry
	tasks    []Task
	bindings []taskBinding
	count    map[string]int
	history  *feedHistory
}

// Entries returns the same task identities, order and active binding as Read.
// Polling this list never opens a client home or invalidates its event cache.
func (f *Feed) Entries(folder string) ([]Entry, error) {
	nav, err := f.navigation(folder)
	return nav.entries, err
}

func (f *Feed) navigation(folder string) (navigation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if folder == "" {
		return navigation{entries: []Entry{}}, nil
	}
	root, err := filepath.EvalSymlinks(folder)
	if err != nil || !filepath.IsAbs(root) {
		return navigation{}, errors.New("工作区不可用，请重新选择文件夹")
	}
	if f.root != root {
		f.root, f.index, f.history = root, index{}, nil
	}
	project, err := os.OpenRoot(root)
	if err != nil {
		return navigation{}, err
	}
	defer project.Close()
	if !plain(project, ".specrune") {
		f.index, f.history = index{}, nil
		return navigation{entries: []Entry{}}, nil
	}
	spec, err := project.OpenRoot(".specrune")
	if err != nil {
		return navigation{}, err
	}
	defer spec.Close()
	c := f.index.scan(spec, root)
	f.index.prune()

	entries := make([]Entry, len(c.Tasks))
	byKey := make(map[string]int, len(c.Tasks))
	count := map[string]int{}
	for i, t := range c.Tasks {
		entries[i] = Entry{ID: t.ID, Created: t.Created, Recreated: t.Recreated, Title: t.Title, Ref: ".specrune/tasks/" + t.ID,
			Status: t.Status, Archived: t.Archived, Updated: t.Updated, Generation: t.Key}
		byKey[t.Key] = i
		count[filepath.Base(t.ID)]++
	}
	// Bindings are sorted by last_seen_at. The most recent valid binding
	// chooses the initial task. A missing or stale pointer cannot claim it.
	var bindings []taskBinding
	active := false
	for _, b := range c.Sessions {
		i, ok := byKey[b.Task]
		if !ok {
			continue
		}
		t := c.Tasks[i]
		if (t.Recreated || count[filepath.Base(t.ID)] > 1) && b.Bound > 0 && t.Birth >= b.Bound+1000 {
			continue
		}
		if entries[i].Host == "" {
			entries[i].Host = b.Host
			entries[i].Active = !active
			active = true
		}
		bindings = append(bindings, taskBinding{i, b})
	}
	if f.history == nil {
		f.history = new(feedHistory)
	}
	return navigation{entries: entries, tasks: c.Tasks, bindings: bindings, count: count, history: f.history, root: root}, nil
}

// Read accepts only a workspace authorized by the Go desktop host. Its
// results are immutable and can be used in several concurrent RPCs.
func (f *Feed) Read(folder string) ([]Entry, []upstream.Session, error) {
	nav, err := f.navigation(folder)
	if err != nil || nav.history == nil {
		return nav.entries, nil, err
	}
	return nav.read(context.Background(), true, nil)
}

// ReadLive reads the task belonging to an executing desktop job or one of
// the ongoing conversations. A valid but idle pointer is not a candidate.
// Keep all history for the chosen task (including earlier relay clients).
func (f *Feed) ReadLive(folder, generation string, sessions []string) ([]Entry, []upstream.Session, error) {
	return f.ReadLiveContext(context.Background(), folder, generation, sessions, nil)
}

// ReadLiveContext announces the selected binding before scanning a potentially
// large client log. It never gives the observer a session key or its history.
func (f *Feed) ReadLiveContext(ctx context.Context, folder, generation string, sessions []string, bound func(Entry)) ([]Entry, []upstream.Session, error) {
	return f.readLive(ctx, folder, generation, sessions, nil, bound, nil)
}

func (f *Feed) readLive(ctx context.Context, folder, generation string, sessions, only []string, bound func(Entry), versions map[string]evidence.LogVersion) ([]Entry, []upstream.Session, error) {
	nav, err := f.navigation(folder)
	if err != nil {
		return nil, nil, err
	}
	selected := -1
	if generation != "" {
		selected = slices.IndexFunc(nav.entries, func(e Entry) bool { return e.Generation == generation })
	} else {
		for _, b := range nav.bindings {
			e := nav.entries[b.index]
			if !e.Archived && e.Status != "completed" && slices.Contains(sessions, b.binding.Key) {
				selected = b.index
				break
			}
		}
	}
	if selected < 0 {
		return nil, nil, nil
	}
	nav.tasks = nav.tasks[selected : selected+1]
	nav.entries = nav.entries[selected : selected+1]
	active := nav.bindings[:0]
	for _, b := range nav.bindings {
		if b.index == selected && (only == nil || slices.Contains(only, b.binding.Key)) {
			active = append(active, taskBinding{binding: b.binding})
		}
	}
	nav.bindings = active
	if only != nil && (len(active) == 0 || nav.entries[0].Archived || nav.entries[0].Status == "completed") {
		return nil, nil, nil
	}
	if bound != nil && !nav.entries[0].Archived && nav.entries[0].Status != "completed" && ctx.Err() == nil {
		for _, b := range active {
			if slices.Contains(sessions, b.binding.Key) {
				bound(nav.entries[0])
				break
			}
		}
	}
	return nav.read(ctx, only == nil, versions)
}

func (nav navigation) read(ctx context.Context, includeDetached bool, versions map[string]evidence.LogVersion) ([]Entry, []upstream.Session, error) {
	root, history := nav.root, nav.history
	history.mu.Lock()
	defer history.mu.Unlock()
	if history.reader == nil {
		history.reader = evidence.New()
	}
	next := make(map[feedKey]cachedObservation)
	hasDSH, hasProjection := map[string]bool{}, map[string]bool{}
	var sessions []upstream.Session
	observe := func(i int, b Binding) error {
		t, entry := nav.tasks[i], nav.entries[i]
		duplicate := nav.count[filepath.Base(t.ID)] > 1
		var cutoff int64
		if t.Recreated || duplicate {
			cutoff = t.Birth
		}
		input := history.reader.ReadContext(ctx, evidence.Query{
			Root: root, Dir: filepath.Join(root, entry.Ref), Ref: cmp.Or(b.Ref, entry.Ref),
			Host: b.Host, Session: b.Session, Created: t.Created, Bound: b.Bound, ArchiveTitle: t.Title,
			Birth: cutoff, Reused: duplicate || (t.Recreated && cutoff == 0),
		})
		if err := ctx.Err(); err != nil {
			return err
		}
		if input.Projection != nil {
			hasProjection[t.Key] = true
			// A previous DSH owner can supply this task's history, but
			// cannot set the current step for a different bound session.
			if b.Session == "" && hasDSH[t.Key] {
				input.Cursor = ""
			}
		}
		if len(input.Events)+len(input.Steps) == 0 && input.Projection == nil {
			return nil
		}
		key := feedKey{t.Key, b.Key}
		cached := history.cache[key]
		if cached.ref != entry.Ref || cached.input.Cursor != input.Cursor || cached.input.Detached != input.Detached ||
			cached.input.Updated != input.Updated || !slices.Equal(cached.input.Events, input.Events) ||
			!slices.Equal(cached.input.Steps, input.Steps) || !sameProjection(cached.input.Projection, input.Projection) {
			data, err := externalReport(t.Key, entry.Ref, input)
			if err != nil {
				return err
			}
			cached = cachedObservation{entry.Ref, input, data}
		}
		next[key] = cached
		if len(cached.data) > 0 {
			// Message-only appends reuse the report but advance the log.
			if versions != nil && b.Key != "" {
				versions[b.Key] = input.Version
			}
			sessions = append(sessions, upstream.Session{
				ID: "external:" + cmp.Or(b.Key, t.Key), Cwd: root, Host: b.Host,
				Task: filepath.Base(t.ID), Updated: max(input.Updated, b.Seen),
				External: cached.data,
			})
		}
		return nil
	}
	for _, match := range nav.bindings {
		if match.binding.Host == "dsh" {
			hasDSH[nav.tasks[match.index].Key] = true
		}
		if err := observe(match.index, match.binding); err != nil {
			return nil, nil, err
		}
	}
	// Validated DSH projection history can outlive a detached client. It
	// supplies evidence only and cannot choose the active task.
	for i, t := range nav.tasks {
		if includeDetached && !hasProjection[t.Key] {
			if err := observe(i, Binding{Host: "dsh"}); err != nil {
				return nil, nil, err
			}
		}
	}
	history.cache = next
	return nav.entries, sessions, nil
}

func sameProjection(a, b *evidence.ProjectionHistory) bool {
	return a == b || (a != nil && b != nil && a.SavedAt == b.SavedAt && slices.Equal(a.Steps, b.Steps))
}

// A narrow local pipe contract. Filter candidate inputs here, leaving
// command parsing and step attribution to src/sources/specrune/steps.ts.
type externalCall struct {
	At          int64  `json:"at"`
	Batch       int    `json:"batch,omitempty"`
	Unconfirmed bool   `json:"unconfirmed,omitempty"`
	Tool        string `json:"tool"`
	Command     string `json:"command,omitempty"`
	Path        string `json:"path,omitempty"`
	Skill       string `json:"skill,omitempty"`
}
type externalStep struct {
	ID       string `json:"id"`
	At       int64  `json:"at,omitempty"`
	Via      string `json:"via,omitempty"`
	Inferred bool   `json:"inferred,omitempty"`
}
type externalProjection struct {
	Steps   []externalStep `json:"steps"`
	SavedAt int64          `json:"savedAt,omitempty"`
}
type observation struct {
	Projection *externalProjection `json:"projection,omitempty"`
	Detached   bool                `json:"detached,omitempty"`
	Scoped     bool                `json:"scoped"`
	Generation string              `json:"generation"`
	Ref        string              `json:"ref"`
	Calls      []externalCall      `json:"calls,omitempty"`
	Steps      []externalStep      `json:"steps,omitempty"`
	Cursor     string              `json:"cursor,omitempty"`
	CursorAt   int64               `json:"cursorAt,omitempty"`
}

// Preserve the categories needed by signals.ts without forwarding names of
// source files, private directories or paths belonging to another task.
var sourceExtension = regexp.MustCompile(`^\.(js|mjs|cjs|jsx|ts|mts|cts|tsx|go|py|rs|java|kt|c|cc|cpp|h|hpp|cs|rb|php|swift|scala|sh|bash|zsh|css|scss|less|html|vue|svelte|json|jsonl|yaml|yml|toml|ini|conf)$`)

func workflowPath(ref, raw string) string {
	file := path.Clean(strings.ReplaceAll(raw, `\`, "/"))
	if !filepath.IsLocal(file) {
		return ""
	}
	switch {
	case strings.HasPrefix(file, ".specrune/spec/"):
		return ".specrune/spec/change"
	case strings.HasPrefix(file, ".specrune/tasks/"):
		dir := path.Dir(file)
		if strings.HasPrefix(ref, ".specrune/tasks/") && dir != ref && dir != ".specrune/tasks/"+path.Base(ref) {
			return ""
		}
		switch name := path.Base(file); name {
		case "prd.md", "design.md", "implement.md", "review.md", "implement.jsonl", "check.jsonl":
			return path.Join(ref, name)
		}
	case !strings.Contains("/"+file, "/.specrune/"):
		if ext := strings.ToLower(path.Ext(file)); sourceExtension.MatchString(ext) {
			return "change" + ext
		}
	}
	return ""
}

var taskDate = regexp.MustCompile(`^\d+-\d+-`)

// Commands have already been scoped by the reader. Strip the task identifier
// too, retaining only a nonempty argument for the add-context signal.
func workflowCall(ref, segment string, at int64) externalCall {
	call := externalCall{At: at, Tool: "exec", Command: segment}
	switch {
	case strings.HasPrefix(segment, "tee '"):
		file := strings.TrimSuffix(strings.TrimPrefix(segment, "tee '"), "'")
		call.Tool, call.Path, call.Command = "write", workflowPath(ref, file), ""
	case strings.HasPrefix(segment, "specrune task create "):
		call.Command = "specrune task create"
	case strings.HasPrefix(segment, "specrune task start "):
		call.Command = "specrune task start"
	case strings.HasPrefix(segment, "specrune task add-context "), strings.HasPrefix(segment, "specrune task archive "):
		// Unlike finish, these two operations can explicitly target a
		// different task without changing the session binding.
		cut := strings.LastIndexByte(segment, ' ')
		target, name := segment[cut+1:], path.Base(ref)
		if target != name && target != taskDate.ReplaceAllString(name, "") {
			return externalCall{}
		}
		call.Command = segment[:cut]
		if call.Command == "specrune task add-context" {
			call.Command += " ."
		}
	}
	return call
}

// A shell invocation emits contiguous segments. Renumber only after task
// scoping and redaction so hidden calls leave no gaps or singleton batches.
func localBatches(calls []externalCall) {
	var batch int
	for len(calls) > 0 {
		first := calls[0]
		n := 1
		for first.Batch > 0 && n < len(calls) && calls[n].Batch == first.Batch && calls[n].At == first.At {
			n++
		}
		if n == 1 {
			calls[0].Batch = 0
		} else {
			batch++
			for i := range n {
				calls[i].Batch = batch
			}
		}
		calls = calls[n:]
	}
}

func externalReport(generation, ref string, input evidence.Evidence) (json.RawMessage, error) {
	out := observation{Scoped: true, Generation: generation, Ref: ref, Detached: input.Detached}
	if !input.Detached {
		out.Cursor = input.Cursor
	}
	if out.Cursor != "" {
		out.CursorAt = input.Updated
	}
	// Historical cards describe the graph even without timestamps. The
	// service can also recover attribution and timing where present.
	if history := input.Projection; history != nil && len(history.Steps) != 0 {
		out.Projection = &externalProjection{SavedAt: history.SavedAt, Steps: make([]externalStep, 0, len(history.Steps))}
		for _, step := range history.Steps {
			out.Projection.Steps = append(out.Projection.Steps, externalStep{
				ID: step.ID, Via: step.Via, At: step.At, Inferred: step.Inferred,
			})
		}
	}
	for _, s := range input.Steps {
		// Ignore historical fallback cards and file-based estimates.
		if s.Inferred || (s.At == 0 && s.Via == "" && input.Cursor != s.ID) {
			continue
		}
		out.Steps = append(out.Steps, externalStep{ID: s.ID, At: s.At, Via: s.Via})
	}
	for _, e := range input.Events {
		call := externalCall{At: e.At, Tool: e.Tool}
		switch e.Tool {
		case "exec":
			for _, segment := range evidence.CommandSegments(e.Command) {
				event := workflowCall(ref, segment, e.At)
				if event.Command != "" || event.Path != "" {
					event.Batch = e.Batch
					out.Calls = append(out.Calls, event)
				}
			}
			continue
		case "write", "edit", "apply_patch":
			if call.Path = workflowPath(ref, e.Path); call.Path == "" {
				continue
			}
		case "skill":
			switch e.Skill {
			case "specrune-brainstorm", "specrune-before-dev", "specrune-review", "specrune-break-loop", "specrune-update-spec", "specrune-finish-work":
				call.Skill = e.Skill
			default:
				continue
			}
		case "specrune_check", "specrune_implement", "specrune_research":
			call.Unconfirmed = e.Unconfirmed
		default:
			continue
		}
		out.Calls = append(out.Calls, call)
	}
	if len(out.Steps)+len(out.Calls) == 0 && out.Projection == nil {
		return nil, nil
	}
	localBatches(out.Calls)
	return json.Marshal(out)
}
