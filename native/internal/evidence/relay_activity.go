//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// NativeRelay identifies a Pi or OpenCode turn discovered in its own store.
// It can introduce a temporary root for workflow.read, never a task or step.
func (a Activity) NativeRelay() bool { return a.nativeRelay }

func (s storedTurn) recent(host string, earliest, latest int64) (Activity, bool) {
	if !s.active || s.latest < earliest || s.latest > latest {
		return Activity{}, false
	}
	cwd := canonical(s.cwd)
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		return Activity{}, false
	}
	return Activity{Host: host, Session: s.id, Cwd: cwd, Updated: s.latest, nativeRelay: true}, true
}

// A local relay turn can locate a project, never select a task. Keep its
// exact store and last message so a later conversation with the same ID
// needs fresh discovery. No command, message body or credential is retained.
func (s storedTurn) activity(a Activity, stamp os.FileInfo) activityLog {
	return activityLog{Activity: a, open: s.active, stamp: stamp, cwd: s.cwd,
		created: s.created, store: s.store, turn: s.message}
}

func (l activityLog) matchesRelay(s storedTurn, earliest, latest int64) bool {
	return s.active && s.id == l.Session && s.cwd == l.cwd && s.created == l.created &&
		s.store == l.store && s.message == l.turn && s.latest >= max(l.Updated, earliest) && s.latest <= latest
}

func (l activityLog) piCurrent(file *os.File, info os.FileInfo, earliest, latest int64) bool {
	if !os.SameFile(l.stamp, info) {
		return false
	}
	if unchanged(info, l.stamp) && l.piChanged != 0 && fileChangeTime(file, info) == l.piChanged {
		return l.Updated >= earliest && l.Updated <= latest
	}
	s, ok := piSession(file, info)
	return ok && l.matchesRelay(s, earliest, latest)
}

func (t *NativeTurn) openCodeCurrent(ctx context.Context, l activityLog, earliest, latest int64) bool {
	if t.home != openCodePath() {
		return false
	}
	db, stamp, err := openCodeDB(l.Cwd)
	if err != nil {
		return false
	}
	defer db.Close()
	if !os.SameFile(l.stamp, stamp) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	queries, err := openCodeQueriesFor(ctx, db, l.Session)
	if err != nil {
		return false
	}
	s, err := scanOpenCodeTurn(db.QueryRowContext(ctx, queries.turns+" AND s.id=? AND s.time_updated>=?", l.Session, earliest))
	return err == nil && ctx.Err() == nil && l.matchesRelay(s, earliest, latest)
}

func openCodeActivity(ctx context.Context, earliest, latest int64, track bool) []Activity {
	if ctx.Err() != nil {
		return nil
	}
	db, stamp, err := openCodeDB("")
	if err != nil {
		return nil
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	queries, err := openCodeQueriesFor(ctx, db, "")
	if err != nil {
		return nil
	}
	rows, err := db.QueryContext(ctx, queries.turns+" AND s.time_updated>=?1 ORDER BY 5 DESC LIMIT 128", earliest)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Activity
	for rows.Next() {
		s, err := scanOpenCodeTurn(rows)
		if err != nil {
			continue
		}
		if a, ok := s.recent("opencode", earliest, latest); ok && !inside(a.Cwd, openCodePath()) {
			if track {
				dir, err := os.Stat(a.Cwd)
				if err != nil {
					continue
				}
				a.Turn = &NativeTurn{home: openCodePath(), dir: dir, log: s.activity(a, stamp)}
			}
			out = append(out, a)
		}
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}

// Scan only the two levels used by Pi. Never open an inactive log just
// because a project has a pointer to it, or follow a redirected directory.
func piActivity(ctx context.Context, cutoff time.Time, latest int64, previous, next activityIndex, track bool) []Activity {
	base := piHome()
	if base == "" || ctx.Err() != nil {
		return nil
	}
	if info, err := os.Lstat(base); err != nil || !info.IsDir() {
		return nil
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil
	}
	defer root.Close()
	var out []Activity
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || path == "." {
			return nil
		}
		folder, name, ok := strings.Cut(path, "/")
		if d.IsDir() {
			if ok || !strings.HasPrefix(folder, "--") || !strings.HasSuffix(folder, "--") {
				return fs.SkipDir
			}
			return nil
		}
		if !ok || !d.Type().IsRegular() || !strings.HasSuffix(name, ".jsonl") {
			return nil
		}
		_, id, ok := strings.Cut(strings.TrimSuffix(name, ".jsonl"), "_")
		if !ok || !piID.MatchString(id) {
			return nil
		}
		st, err := d.Info()
		if err != nil || st.ModTime().Before(cutoff) {
			return nil
		}
		key := "pi/" + path
		log := previous[key]
		if !unchanged(st, log.stamp) || log.piChanged == 0 || fileChangeTime(nil, st) != log.piChanged {
			f, stamp := OpenRegular(root, filepath.FromSlash(path))
			if f == nil {
				return nil
			}
			defer f.Close()
			// Windows supplies change time only on the open handle.
			changed := fileChangeTime(f, stamp)
			if changed == 0 || changed != log.piChanged || !unchanged(stamp, log.stamp) {
				s, valid := piSession(f, stamp)
				if !valid || s.id != id || piFolder(s.cwd) != folder || inside(canonical(s.cwd), base) {
					return nil
				}
				a, open := s.recent("pi", cutoff.UnixMilli(), latest)
				log = s.activity(a, stamp)
				log.open, log.piChanged = open, changed
			}
		}
		next[key] = log
		if log.open && log.Updated >= cutoff.UnixMilli() && log.Updated <= latest {
			if st, err := os.Stat(log.Cwd); err == nil && st.IsDir() {
				a := log.Activity
				if track {
					a.Turn = &NativeTurn{home: base, name: filepath.FromSlash(path), dir: st, log: log}
				}
				out = append(out, a)
			}
		}
		return nil
	})
	if err != nil {
		return nil
	}
	return out
}
