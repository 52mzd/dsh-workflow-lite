//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// LiveBindings looks up every active client's task without loading any client
// history. Multiple conversations in the same project can own distinct tasks.
func (f *Feed) LiveBindings(root string, sessions []string) map[string]Entry {
	nav, err := f.navigation(root)
	if err != nil {
		return nil
	}
	bound := map[string]Entry{}
	for _, match := range nav.bindings {
		key := match.binding.Key
		entry := nav.entries[match.index]
		if !entry.Archived && entry.Status != "completed" && slices.Contains(sessions, key) {
			bound[key] = entry
		}
	}
	return bound
}

// ReadBound limits a temporary preview to the selected live clients. A
// detached projection or an idle pointer cannot contribute another owner.
func (f *Feed) ReadBound(root, generation string, sessions []string) ([]Entry, []upstream.Session, error) {
	if generation == "" || len(sessions) == 0 {
		return nil, nil, nil
	}
	return f.readLive(root, generation, nil, sessions)
}

// RecordedSession recovers a detached client's observations only after the
// reader confirms a matching task activation. A session record is an upper
// bound, never permission to claim the remainder of that conversation.
func RecordedSession(reader *evidence.Reader, root string, entry Entry, key string, until int64) (upstream.Session, bool) {
	host, id, _ := strings.Cut(key, "_")
	normalized, err := SessionKey(host, id)
	if err != nil || normalized != key || until <= 0 || entry.Recreated || until < entry.Created {
		return upstream.Session{}, false
	}
	if host == "dsh" {
		id = "session-" + id
	}
	name := filepath.Base(entry.ID)
	input := reader.Read(evidence.Query{Root: root, Dir: filepath.Join(root, entry.Ref), Ref: entry.Ref, Host: host, Session: id, Created: entry.Created, ArchiveTitle: entry.Title})
	var scoped evidence.Evidence
	for _, e := range input.Events {
		if e.At <= 0 || e.At > until {
			continue
		}
		if len(scoped.Events) == 0 {
			target, ok := strings.CutPrefix(e.Command, "specrune task start ")
			if !ok {
				target, ok = strings.CutPrefix(e.Command, "specrune task create --slug ")
			}
			if !ok || (target != name && target != taskDate.ReplaceAllString(name, "")) {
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
	return upstream.Session{ID: "external:" + key, Cwd: root, Host: host, Task: name, Updated: scoped.Updated, External: raw}, true
}
