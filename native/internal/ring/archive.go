//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// ArchiveHistory is owned by one authorized workbench workspace. It shares
// the ring's record and event checks without acquiring any live or chat grant.
type ArchiveHistory struct {
	mu      sync.Mutex
	headers map[string]recordRef
	logs    *evidence.Reader
}

func (h *ArchiveHistory) Read(ctx context.Context, root string, identity os.FileInfo, entries []follow.Entry, e follow.Entry, rows []upstream.Session) ([]upstream.Session, func() bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !e.Archived || e.Recreated || ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	p := &project{directory: directory{Path: root}, identity: identity, headers: h.headers}
	base := p.open()
	if base == nil {
		return nil, nil, nil
	}
	defer base.Close()
	if !sameTask(base, e) {
		return nil, nil, changedSnapshot
	}
	if h.logs == nil {
		h.logs = evidence.New()
	}
	extra, current := p.recordedRows(ctx, base, entries, e, h.logs, sessionOwners(rows), make(map[string]evidence.LogVersion))
	h.headers = p.headers
	if current != nil && !current() {
		return nil, nil, changedSnapshot
	}
	return extra, current, ctx.Err()
}

func sessionOwners(rows []upstream.Session) map[string]int64 {
	owners := map[string]int64{}
	for _, row := range rows {
		if key, ok := strings.CutPrefix(row.ID, "external:"); ok {
			owners[key] = 0
		}
	}
	return owners
}

// A record can recover an ended binding. It cannot override a new binding,
// including a stale pointer whose task is absent from the catalog.
func (p *project) unbound(key string) bool {
	project, err := os.OpenRoot(p.Path)
	if err != nil {
		return false
	}
	defer project.Close()
	if info, err := project.Stat("."); err != nil || !os.SameFile(p.identity, info) {
		return false
	}
	host, id, _ := strings.Cut(key, "_")
	b, err := follow.CurrentBinding(project, host, id)
	return err == nil && b.Ref == ""
}

type archivedSource struct {
	recordRef
	current func() bool
}

func (p *project) recordedRows(ctx context.Context, base *os.Root, entries []follow.Entry, e follow.Entry, logs *evidence.Reader, owners map[string]int64, versions map[string]evidence.LogVersion) ([]upstream.Session, func() bool) {
	if e.Archived {
		// An exact record name can still point to an ambiguous short task
		// start in the log. The reader accepts either spelling.
		aliases := recordAliases(entries, e.ID)
		name := path.Base(e.ID)
		if !aliases[name] || !aliases[datePrefix.ReplaceAllString(name, "")] {
			return nil, nil
		}
	}
	var rows []upstream.Session
	var sources []archivedSource
	for key, record := range p.sessionRecords(ctx, base, entries)[e.ID] {
		if ctx.Err() != nil {
			return nil, nil
		}
		if _, exists := owners[key]; exists {
			continue
		}
		if e.Archived && !p.unbound(key) {
			continue
		}
		if row, ok := follow.RecordedSession(ctx, logs, p.Path, e, key, record.until, versions); ok {
			owners[key] = record.until
			rows = append(rows, row)
			if e.Archived {
				sources = append(sources, archivedSource{record, logs.LogCheck(p.Path, key, versions[key])})
			}
		}
	}
	if len(sources) == 0 {
		return rows, nil
	}
	// Recheck just the contributing sources. A different record or newly
	// created task cannot carry an old projection through a slow host call.
	before, _ := base.Stat(".")
	return rows, func() bool {
		dir := p.open()
		if dir == nil {
			return false
		}
		defer dir.Close()
		if !sameDocumentFolder(dir, before) || !sameTask(dir, e) || !follow.RecordedTaskUnique(dir, e.ID) {
			return false
		}
		records := documentDir(dir, "sessions")
		if records == nil {
			return false
		}
		defer records.Close()
		for _, s := range sources {
			if ctx.Err() != nil || !p.unbound(s.key) || !s.current() {
				return false
			}
			f, info := openDocument(records, s.file)
			if f == nil {
				return false
			}
			same := s.same(f, info)
			f.Close()
			if !same {
				return false
			}
		}
		return ctx.Err() == nil
	}
}
