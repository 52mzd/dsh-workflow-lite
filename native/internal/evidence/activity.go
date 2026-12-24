//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// Activity identifies a live primary client turn, independent of whether
// the user has attached a SpecRune task. Session is for local matching only.
type Activity struct {
	Host, Session, Cwd string
	Updated            int64 // Unix milliseconds of the latest turn event
}

// A crash may leave the last turn open indefinitely. A completed or
// cancelled turn disappears immediately, without waiting for this timeout.
const activityTimeout = 15 * time.Minute

// ActivityReader belongs to one polling worker. Cache only recent files,
// never conversation contents, and drop entries on removal or rotation.
type ActivityReader struct {
	codex, dsh string
	cache      atomic.Pointer[activityIndex]
}

type activityIndex map[string]activityLog

func NewActivityReader() *ActivityReader {
	return &ActivityReader{codex: home("CODEX_HOME", ".codex"), dsh: home("DSH_HOME", ".dsh")}
}

// Fork gives a new worker the last complete set of file cursors. Published
// maps are immutable. Each worker still scans for changes and independently
// validates live turns before reading any task content.
func (r *ActivityReader) Fork() *ActivityReader {
	next := NewActivityReader()
	if r != nil && r.codex == next.codex && r.dsh == next.dsh {
		next.cache.Store(r.cache.Load())
	}
	return next
}

// Scan checks dates by last write rather than creation. Resuming a Codex
// conversation appends to the original rollout, often in an old directory.
func (r *ActivityReader) Scan(ctx context.Context, now time.Time) []Activity {
	cutoff := now.Add(-activityTimeout)
	// Events can land during discovery, after the caller sampled now.
	latest := now.Add(2 * time.Second).UnixMilli()
	var previous activityIndex
	if index := r.cache.Load(); index != nil {
		previous = *index
	}
	next := make(activityIndex)
	var active []Activity
	for _, store := range []struct{ host, dir string }{{"codex", r.codex}, {"dsh", r.dsh}} {
		if ctx.Err() != nil || !filepath.IsAbs(store.dir) {
			continue
		}
		if info, err := os.Lstat(store.dir); err != nil || !info.IsDir() {
			continue
		}
		root, err := os.OpenRoot(store.dir)
		if err != nil {
			continue
		}
		activityFiles(ctx, root, store.host, func(name, id string) {
			// The directory walk ruled out links. A cheap metadata probe
			// avoids opening every path component of thousands of old logs.
			// Actual reads still use root.Open and recheck file identity.
			info, err := os.Lstat(filepath.Join(root.Name(), name))
			if err != nil && store.host == "dsh" {
				project := filepath.Base(filepath.Dir(filepath.Dir(name)))
				name = dshLog(root, project, id)
				if name == "" {
					return
				}
				info, err = root.Lstat(name)
			}
			if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(cutoff) {
				return
			}
			key := store.host + "/" + name
			log := previous[key]
			if !unchanged(info, log.stamp) {
				log = log.refresh(ctx, root, name, info, store.host, id)
			}
			next[key] = log
			if log.open && log.Updated >= cutoff.UnixMilli() && log.Updated <= latest {
				if dir, err := os.Stat(log.Cwd); err == nil && dir.IsDir() {
					active = append(active, log.Activity)
				}
			}
		})
		root.Close()
	}
	if ctx.Err() != nil {
		return nil
	}
	r.cache.Store(&next)
	return active
}

// Walk only the two known session layouts. WalkDir does not descend through
// links. In particular, archived_sessions is never a discovery source.
func activityFiles(ctx context.Context, root *os.Root, host string, visit func(name, id string)) {
	// WalkDir stats its starting path and would follow a sessions symlink.
	if info, err := root.Lstat("sessions"); err != nil || !info.IsDir() {
		return
	}
	_ = fs.WalkDir(root.FS(), "sessions", func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if err != nil || d.Type()&fs.ModeSymlink != 0 || path == "sessions" {
			return nil
		}
		depth := strings.Count(path, "/")
		name := d.Name()
		if host == "dsh" {
			if d.IsDir() && depth == 1 && strings.HasPrefix(name, "--") && strings.HasSuffix(name, "--") {
				return nil
			}
			if d.IsDir() {
				if depth == 2 && validSession.MatchString(name) {
					visit(filepath.Join(path, "session.v4.jsonl.zstd"), name)
				}
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if depth > 3 || !datePart.MatchString(name) {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && strings.HasSuffix(name, ".jsonl") {
			id := strings.TrimSuffix(name, ".jsonl")
			if match := rollout.FindStringSubmatch(name); match != nil {
				id = match[1]
			}
			if validSession.MatchString(id) {
				visit(filepath.FromSlash(path), id)
			}
		}
		return nil
	})
}
