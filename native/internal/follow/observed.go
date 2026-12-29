//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// ObservedBinding identifies one contributor to a task generation. A new
// receipt run on the same session must not compare equal to the old one.
type ObservedBinding struct {
	Key  string `json:"-"`
	Host string
	run  string
}

func (m *receiptMatch) observedBinding() ObservedBinding {
	return ObservedBinding{Key: m.key, Host: m.pointer.Host, run: m.sourceID()}
}

func (b taskBinding) observedBinding() ObservedBinding {
	if b.receipt != nil {
		return b.receipt.observedBinding()
	}
	return ObservedBinding{Key: b.binding.Key, Host: b.binding.Host}
}

// EntriesWithBindings returns the task catalog and its eligible bindings
// from one observation. A pointer alone does not establish activity.
func (f *Feed) EntriesWithBindings(ctx context.Context, root string, only ...string) ([]Entry, map[string][]ObservedBinding, error) {
	nav, err := f.navigationContext(ctx, root, only)
	if err != nil {
		return nil, nil, err
	}
	byTask := make(map[string][]ObservedBinding)
	for _, match := range nav.bindings {
		entry := nav.entries[match.index]
		if entry.Archived || entry.Status == "completed" {
			continue
		}
		byTask[entry.Generation] = append(byTask[entry.Generation], match.observedBinding())
	}
	return nav.entries, byTask, nil
}

// RecheckReceiptBindings narrows a selection in place after slow reads.
// One window covers only the previously selected runs.
// Rebuild the source ID from their survivors, even if a native peer remains.
func (f *Feed) RecheckReceiptBindings(ctx context.Context, root string, entries []Entry, owners map[string][]ObservedBinding) {
	var keys []string
	selected := make(map[ObservedBinding]string)
	byTask := make(map[string]int)
	for i := range entries {
		e := &entries[i]
		if e.ReceiptSource == "" {
			continue
		}
		byTask[e.Generation] = i
		owners[e.Generation] = slices.DeleteFunc(owners[e.Generation], func(owner ObservedBinding) bool {
			if owner.run == "" {
				return false
			}
			keys = append(keys, owner.Key)
			selected[owner] = e.Generation
			return true
		})
		if e.Host == "pi" || e.Host == "opencode" {
			e.Host = ""
		}
		e.Receipt, e.ReceiptHost, e.ReceiptSource, e.ReceiptVersion = "changed", "", "", ""
		e.ReceiptStep, e.ReceiptRound = "", 0
	}
	if len(keys) == 0 {
		return
	}
	matches := receiptQuery{only: keys, live: true, recheck: true}.read(ctx, f.source, root)
	matches = slices.DeleteFunc(matches, func(m receiptMatch) bool {
		return selected[m.observedBinding()] != m.generation
	})
	for _, b := range mergeReceipts(entries, byTask, nil, matches) {
		entry := &entries[b.index]
		if entry.Host == "" {
			entry.Host = entry.ReceiptHost
		}
		generation := entry.Generation
		owners[generation] = append(owners[generation], b.receipt.observedBinding())
	}
}

// NativeBindingCurrent reopens only the original session's pointer after a
// projection. Resolve it against the observed catalog, never a new target.
// The caller separately checks the physical task directory before publishing.
func (f *Feed) NativeBindingCurrent(root, generation string, owner ObservedBinding) bool {
	host, id, ok := strings.Cut(owner.Key, "_")
	if !ok || host != owner.Host || !workflowPointer(host) || generation == "" {
		return false
	}
	project, err := os.OpenRoot(root)
	if err != nil {
		return false
	}
	defer project.Close()
	current, err := CurrentBinding(project, host, id)
	if err != nil || current.Key != owner.Key || current.Ref == "" {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.root == root && f.index.taskFor(root, current.Ref) == generation
}

// LiveBindings looks up every active client's task without loading any client
// history. Multiple conversations in the same project can own distinct tasks.
func (f *Feed) LiveBindings(root string, sessions []string) map[string]Entry {
	return f.LiveBindingsContext(context.Background(), root, sessions)
}

func (f *Feed) LiveBindingsContext(ctx context.Context, root string, sessions []string) map[string]Entry {
	if len(sessions) == 0 {
		return nil
	}
	entries, byTask, err := f.EntriesWithBindings(ctx, root, sessions...)
	if err != nil {
		return nil
	}
	bound := map[string]Entry{}
	for _, entry := range entries {
		for _, owner := range byTask[entry.Generation] {
			bound[owner.Key] = entry
		}
	}
	return bound
}

// ReadBound limits a temporary preview to the selected live clients. A
// detached projection or an idle pointer cannot contribute another owner.
func (f *Feed) ReadBound(root, generation string, sessions []string) ([]Entry, []upstream.Session, error) {
	return f.ReadBoundContext(context.Background(), root, generation, sessions)
}

// ReadBoundContext lets a monitor release a cold event scan on revocation.
func (f *Feed) ReadBoundContext(ctx context.Context, root, generation string, sessions []string) ([]Entry, []upstream.Session, error) {
	if generation == "" || len(sessions) == 0 {
		return nil, nil, nil
	}
	return f.ReadSnapshot(ctx, root, generation, sessions, nil)
}

// ReadSnapshot captures the exact event cursors alongside the host input,
// without sending file metadata to the host or invalidating its graph cache.
// Only a registered history read may pass a nil session filter.
func (f *Feed) ReadSnapshot(ctx context.Context, root, generation string, only []string, versions map[string]evidence.LogVersion) ([]Entry, []upstream.Session, error) {
	if generation == "" || only != nil && len(only) == 0 {
		return nil, nil, nil
	}
	return f.readLive(ctx, root, generation, nil, only, nil, versions)
}

// RecordedTaskUnique rechecks only the directory names. A new task can
// claim a short name during a slow history read without replacing its owner.
func RecordedTaskUnique(spec *os.Root, id string) bool {
	name := filepath.Base(id)
	short := taskDate.ReplaceAllString(name, "")
	found, unique := false, true
	walkTasks(spec, func(_ *os.Root, other, path string, _ bool) {
		if path == id {
			found = true
			return
		}
		alias := taskDate.ReplaceAllString(other, "")
		if other == name || other == short || alias == name || alias == short {
			unique = false
		}
	})
	return found && unique
}

// RecordedSession recovers a detached client's observations only after the
// reader confirms a matching task activation. A session record is an upper
// bound, never permission to claim the remainder of that conversation.
func RecordedSession(ctx context.Context, reader *evidence.Reader, root string, entry Entry, key string, until int64, versions map[string]evidence.LogVersion) (upstream.Session, bool) {
	host, id, _ := strings.Cut(key, "_")
	if !workflowPointer(host) {
		return upstream.Session{}, false
	}
	normalized, err := SessionKey(host, id)
	if err != nil || normalized != key || until <= 0 || entry.Recreated || until < entry.Created {
		return upstream.Session{}, false
	}
	if host == "dsh" {
		id = "session-" + id
	}
	name := filepath.Base(entry.ID)
	alias := taskDate.ReplaceAllString(name, "")
	matches := func(target string) bool { return target != "" && (target == name || target == alias) }
	input := reader.ReadContext(ctx, evidence.Query{
		Root: root, Dir: filepath.Join(root, entry.Ref), Ref: entry.Ref, Host: host, Session: id,
		Created: entry.Created, ArchiveTitle: entry.Title, ArchiveRecord: entry.Archived,
	})
	var scoped evidence.Evidence
	var prepared int64
	for _, e := range input.Events {
		if ctx.Err() != nil {
			return upstream.Session{}, false
		}
		if e.At <= 0 || e.At > until || entry.Archived && e.Unconfirmed {
			continue
		}
		if len(scoped.Events) == 0 {
			if target, ok := strings.CutPrefix(e.Command, "specrune task create --no-start --slug "); ok {
				if entry.Archived && entry.Created > 0 && e.At >= entry.Created && matches(target) {
					prepared = e.At
				}
				continue
			}
			if target, ok := strings.CutPrefix(e.Command, "specrune task start "); ok && matches(target) {
				// A matching start verifies the earlier creation, but cannot
				// open a dialogue or attribute other work before activation.
				if prepared > 0 && prepared < e.At {
					scoped.Steps = []evidence.Step{{ID: "1.0", Via: "main", Signal: true}}
				}
			} else if target, ok := strings.CutPrefix(e.Command, "specrune task create --slug "); !ok || !matches(target) {
				continue
			}
		}
		scoped.Events = append(scoped.Events, e)
		scoped.Updated = max(scoped.Updated, e.At)
	}
	raw, err := externalReport(entry.Generation, entry.Ref, scoped)
	if err != nil || len(raw) == 0 {
		return upstream.Session{}, false
	}
	versions[key] = input.Version
	return upstream.Session{ID: "external:" + key, Cwd: root, Host: host, Task: name, Updated: scoped.Updated, External: raw}, true
}
