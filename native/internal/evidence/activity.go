//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Activity identifies a live primary client turn, independent of whether
// the user has attached a SpecRune task. Session is for local matching only.
type Activity struct {
	Host, Session, Cwd string
	Updated            int64       // Unix milliseconds of the latest turn event
	SpecRune           string      // Last operation label this turn, never a task binding or step
	SpecRuneAt         int64       // Unix milliseconds of that invocation
	Turn               *NativeTurn `json:"-"` // Optional private cursor for this discovery only
	nativeRelay        bool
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
	return r.scan(ctx, now, false)
}

// ScanTurns also gives the caller a private cursor for each local source.
// Rechecking one never changes the shared discovery index.
func (r *ActivityReader) ScanTurns(ctx context.Context, now time.Time) []Activity {
	return r.scan(ctx, now, true)
}

func (r *ActivityReader) scan(ctx context.Context, now time.Time, track bool) []Activity {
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
		activityFiles(ctx, root, store.host, cutoff, func(name, id string, info os.FileInfo) {
			key := store.host + "/" + name
			log := previous[key]
			if !unchanged(info, log.stamp) {
				log = log.refresh(ctx, root, name, info, store.host, id)
			}
			next[key] = log
			if log.live(cutoff, latest) {
				if dir, err := os.Stat(log.Cwd); err == nil && dir.IsDir() {
					a := log.Activity
					if track {
						a.Turn = &NativeTurn{home: store.dir, name: name, dir: dir, log: log}
					}
					active = append(active, a)
				}
			}
		})
		root.Close()
	}
	active = append(active, openCodeActivity(ctx, cutoff.UnixMilli(), latest, track)...)
	active = append(active, piActivity(ctx, cutoff, latest, previous, next, track)...)
	if ctx.Err() != nil {
		return nil
	}
	r.cache.Store(&next)
	return active
}

func (l activityLog) live(cutoff time.Time, latest int64) bool {
	return l.open && l.Updated >= cutoff.UnixMilli() && l.Updated <= latest
}

// NativeTurn follows only the local source seen during discovery. Reading
// history cannot select a new turn, file or nested project. A subscription
// can compare its cursor with a new scan while the polling worker reads.
type NativeTurn struct {
	home, name string
	dir        os.FileInfo
	mu         sync.Mutex
	log        activityLog
}

// NativeTurns contains only local activity discovered for a single root.
// Receipt keys may coincide with its keys but cannot populate this set.
type NativeTurns map[string]*NativeTurn

func (turns NativeTurns) Current(ctx context.Context, project string) bool {
	for _, t := range turns {
		if ctx.Err() != nil {
			return false
		}
		if t != nil && t.Current(ctx, project, time.Now()) {
			return true
		}
	}
	return false
}

func (t *NativeTurn) snapshot() activityLog {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.log
}

func (t *NativeTurn) Same(other *NativeTurn) bool {
	if t == other {
		return true
	}
	if t == nil || other == nil || t.home != other.home || t.name != other.name || !os.SameFile(t.dir, other.dir) {
		return false
	}
	a, b := t.snapshot(), other.snapshot()
	return a.Host == b.Host && a.Session == b.Session && a.cwd == b.cwd && a.Cwd == b.Cwd &&
		a.created == b.created && a.store == b.store && a.turn == b.turn && a.starts == b.starts && os.SameFile(a.stamp, b.stamp)
}

func (t *NativeTurn) Current(ctx context.Context, project string, now time.Time) bool {
	l := t.snapshot()
	if ctx.Err() != nil || !l.open || !matchesWorkspace(project, l.cwd) {
		return false
	}
	if dir, err := os.Stat(l.cwd); err != nil || !os.SameFile(t.dir, dir) {
		return false
	}
	cutoff := now.Add(-activityTimeout)
	latest := now.Add(2 * time.Second).UnixMilli()
	if l.Host == "opencode" {
		return t.openCodeCurrent(ctx, l, cutoff.UnixMilli(), latest)
	}
	if st, err := os.Lstat(t.home); err != nil || !st.IsDir() {
		return false
	}
	root, err := os.OpenRoot(t.home)
	if err != nil {
		return false
	}
	defer root.Close()
	for dir := filepath.Dir(t.name); dir != "."; dir = filepath.Dir(dir) {
		if st, err := root.Lstat(dir); err != nil || !st.IsDir() {
			return false
		}
	}
	f, info := OpenRegular(root, t.name)
	if f == nil {
		return false
	}
	defer f.Close()
	if l.Host == "pi" {
		return ctx.Err() == nil && t.home == piHome() && !info.ModTime().Before(cutoff) &&
			l.piCurrent(f, info, cutoff.UnixMilli(), latest)
	}
	version := LogVersion{l.stamp, l.offset, l.tail}
	if info.ModTime().Before(cutoff) || !version.matches(f, info) {
		return false
	}
	if info.Size() == l.stamp.Size() {
		return ctx.Err() == nil && l.live(cutoff, latest)
	}
	next := l.read(ctx, f, t.name, info, l.Host, l.Session)
	if ctx.Err() != nil || next.starts != l.starts || !next.live(cutoff, latest) {
		return false
	}
	t.mu.Lock()
	if t.log.stamp.Size() < info.Size() {
		t.log = next
	}
	t.mu.Unlock()
	return true
}

// Walk only the two known session layouts. WalkDir does not descend through
// links. In particular, archived_sessions is never a discovery source.
func activityFiles(ctx context.Context, root *os.Root, host string, cutoff time.Time, visit func(name, id string, info os.FileInfo)) {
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
					relative, info := dshActivityFile(root, path, name, cutoff)
					if info != nil {
						visit(relative, name, info)
					}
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
			// Unix roots already stat each entry. On Windows an enumeration
			// can return a different file ID than a handle opened for reading.
			// Keep the direct probe there and always recheck identity on open.
			var info os.FileInfo
			if runtime.GOOS == "windows" {
				info, err = os.Lstat(filepath.Join(root.Name(), path))
			} else {
				info, err = d.Info()
			}
			if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(cutoff) {
				return nil
			}
			id := strings.TrimSuffix(name, ".jsonl")
			if match := rollout.FindStringSubmatch(name); match != nil {
				id = match[1]
			}
			if validSession.MatchString(id) {
				visit(filepath.FromSlash(path), id, info)
			}
		}
		return nil
	})
}

// Probe the common DSH log directly. Build a relative path only for recent
// files. The reader always uses root.Open and verifies the same file.
func dshActivityFile(root *os.Root, path, id string, cutoff time.Time) (string, os.FileInfo) {
	const filename = "session.v4.jsonl.zstd"
	info, err := os.Lstat(filepath.Join(root.Name(), path, filename))
	var relative string
	if err != nil {
		relative = dshLog(root, filepath.Base(filepath.Dir(path)), id)
		if relative == "" {
			return "", nil
		}
		info, err = root.Lstat(relative)
	}
	if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(cutoff) {
		return "", nil
	}
	if relative == "" {
		relative = filepath.Join(path, filename)
	}
	return relative, info
}
