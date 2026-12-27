//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Feed supplies trusted observations to the local workflow service. No raw
// session data goes to the WebView and no derived document is built here.
type Feed struct {
	source       ReceiptSource
	relayHistory bool
	mu           sync.Mutex
	root         string
	index        index
	history      *feedHistory
}

// NewFeed permits native history for explicit relay reads. A caller must
// still verify the current binding and client before resuming a session.
func NewFeed() *Feed { return &Feed{relayHistory: true} }

// NewObservedFeed is the read-only workspace, monitor and ring entry point.
// Without a receipt reader, Pi and OpenCode tasks remain static.
func NewObservedFeed(source ReceiptSource) *Feed { return &Feed{source: source} }

// Read accepts only a workspace authorized by the Go desktop host. Its
// results are immutable and can be used in several concurrent RPCs.
func (f *Feed) Read(folder string) ([]Entry, []upstream.Session, error) {
	return f.ReadContext(context.Background(), folder)
}

func (f *Feed) ReadContext(ctx context.Context, folder string) ([]Entry, []upstream.Session, error) {
	nav, err := f.historyCatalog(ctx, folder)
	if err != nil || nav.history == nil {
		return nav.entries, nil, err
	}
	return nav.read(ctx, true, nil)
}

type taskBinding struct {
	index   int
	binding Binding
	receipt *receiptMatch
}

type navigation struct {
	liveKeys []string // nil for a registered task selected by generation
	only     []string
	source   ReceiptSource
	live     bool
	root     string
	entries  []Entry
	tasks    []Task
	bindings []taskBinding
	count    map[string]int
	history  *feedHistory
}

// Entries checks for active bindings without reading native client logs.
func (f *Feed) Entries(folder string) ([]Entry, error) {
	return f.EntriesContext(context.Background(), folder)
}

func (f *Feed) EntriesContext(ctx context.Context, folder string, only ...string) ([]Entry, error) {
	nav, err := f.navigationContext(ctx, folder, only)
	return nav.entries, err
}

// History and live lookup have separate policies even on a relay feed.
// Native relay logs must never select a task or authorize a preview.
func (f *Feed) historyCatalog(ctx context.Context, folder string) (navigation, error) {
	if f.relayHistory {
		return f.catalog(ctx, folder, nil, client.SupportsRelay)
	}
	return f.navigationContext(ctx, folder, nil)
}

func (f *Feed) navigationContext(ctx context.Context, folder string, only []string) (navigation, error) {
	return f.catalog(ctx, folder, only, workflowPointer)
}

func (f *Feed) catalog(ctx context.Context, folder string, only []string, accept func(string) bool) (navigation, error) {
	if ctx.Err() != nil {
		return navigation{}, ctx.Err()
	}
	// Wait for the trusted reader outside the catalog lock. A canceled
	// subscription must not wait for another request's CLI timeout.
	matches := receiptQuery{only: only, live: only != nil}.read(ctx, f.source, folder)
	if ctx.Err() != nil {
		return navigation{}, ctx.Err()
	}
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
	c := f.index.scanWith(spec, root, accept)
	f.index.prune()
	if err := ctx.Err(); err != nil {
		return navigation{}, err
	}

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
	for _, b := range c.Sessions {
		if only != nil && !slices.Contains(only, b.Key) {
			continue
		}
		i, ok := byKey[b.Task]
		if !ok {
			continue
		}
		t := c.Tasks[i]
		relay := b.Host == "opencode" || b.Host == "pi"
		if relay && (b.Bound <= 0 || b.Bound > time.Now().UnixMilli()+2000) {
			continue
		}
		if (relay || t.Recreated || count[filepath.Base(t.ID)] > 1) && b.Bound > 0 && t.Birth >= b.Bound+1000 {
			continue
		}
		bindings = append(bindings, taskBinding{index: i, binding: b})
	}
	bindings = mergeReceipts(entries, byKey, bindings, matches)
	selectHosts(entries, bindings)
	if f.history == nil {
		f.history = new(feedHistory)
	}
	return navigation{only: only, source: f.source, entries: entries, tasks: c.Tasks, bindings: bindings, count: count, history: f.history, root: root}, nil
}

func selectHosts(entries []Entry, bindings []taskBinding) {
	for i := range entries {
		entries[i].Host, entries[i].Active = "", false
	}
	active := false
	for _, match := range bindings {
		if match.receipt == nil && !workflowPointer(match.binding.Host) {
			continue
		}
		e := &entries[match.index]
		if e.Host == "" {
			e.Host, e.Active = match.binding.Host, !active
			active = true
		}
	}
}
