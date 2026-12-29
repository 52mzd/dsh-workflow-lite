//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Reader is owned by a single polling worker. Remember only the requested
// sessions, never a global index of the user's conversations.
type Reader struct {
	dsh, codex  string
	logs        map[sessionKey]*sessionLog
	relays      map[sessionKey]*relayLog
	projections map[string]cachedProjection
}

type sessionKey struct{ host, root, id string }

type sessionLog struct {
	path                  string
	retry                 time.Time
	stamp                 os.FileInfo
	archiveChange         int64
	offset                int64
	tail                  [32]byte
	header, valid, seeded bool
	cwd                   string
	turn                  codexTurn
	pending               dshPending
	batches               int
	events                []Event
	last                  Query
	scoped                []Event
	detached              bool
	latest                int64
}

// Request positions may change when another tool fails. Keep the invocation
// identity independent of both the event slice and the wall clock.
func (l *sessionLog) nextBatch() int {
	l.batches++
	return l.batches
}

func New() *Reader {
	return &Reader{
		dsh:         home("DSH_HOME", ".dsh"),
		codex:       home("CODEX_HOME", ".codex"),
		logs:        make(map[sessionKey]*sessionLog),
		projections: make(map[string]cachedProjection),
	}
}

func home(env, dir string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(user, dir)
}

var validSession = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,159}$`)

func (r *Reader) Read(q Query) Evidence {
	return r.ReadContext(context.Background(), q)
}

func (r *Reader) ReadContext(ctx context.Context, q Query) Evidence {
	var out Evidence
	if ctx.Err() != nil {
		return out
	}
	var base, label string
	switch q.Host {
	case "pi", "opencode":
		return r.relayEvidence(ctx, q)
	case "dsh":
		base, label = r.dsh, "DSH 会话"
	case "codex":
		base, label = r.codex, "Codex 会话"
	default:
		return out
	}
	if base == "" || !filepath.IsAbs(q.Root) || !filepath.IsAbs(q.Dir) ||
		(q.Session != "" && !validSession.MatchString(q.Session)) {
		return out
	}
	if q.ArchiveRecord && !sessionHome(base) {
		return out
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return out
	}
	defer root.Close()
	if q.Host == "dsh" && !q.ArchiveRecord {
		out = r.projection(root, q)
	}
	// SpecRune records last_seen_at with whole-second precision. A path
	// created after that second cannot belong to the old binding.
	if q.Session == "" || (q.Bound > 0 && q.Birth >= q.Bound+1000) {
		return out
	}

	key := sessionKey{q.Host, q.Root, q.Session}
	log := r.logs[key]
	if log == nil {
		if len(r.logs) >= 64 {
			clear(r.logs)
		}
		log = new(sessionLog)
		r.logs[key] = log
	}
	if log.path == "" {
		if time.Now().Before(log.retry) {
			return out
		}
		log.path = sessionPath(root, key)
		if log.path == "" {
			log.retry = time.Now().Add(2 * time.Second)
			return out
		}
	}
	if q.ArchiveRecord {
		file, info := openSessionLog(root, log.path)
		if file == nil {
			*log = sessionLog{}
			return out
		}
		// A corrected task start can precede the cached tail even when
		// the log's length and mtime are restored in place.
		changed := WorkflowFileChangeTime(file, info)
		if changed == 0 || changed != log.archiveChange || !unchanged(info, log.stamp) {
			log.readFile(ctx, file, info, key)
			if ctx.Err() == nil {
				log.archiveChange = changed
			}
		}
		file.Close()
	} else {
		info, err := root.Lstat(log.path)
		if err != nil || !info.Mode().IsRegular() {
			*log = sessionLog{}
			return out
		}
		if !unchanged(info, log.stamp) {
			log.refresh(ctx, root, info, key)
		}
	}
	if !log.valid || ctx.Err() != nil {
		return out
	}
	if log.last != q {
		log.last, log.latest = q, 0
		log.scoped, log.detached = forTask(log.confirmedEvents(), q)
		for _, e := range log.scoped {
			log.latest = max(log.latest, e.At)
		}
	}
	out.Version = LogVersion{log.stamp, log.offset, log.tail}
	out.Events, out.Detached = log.scoped, log.detached
	if out.Source == "" {
		out.Source = label
	} else if len(out.Events) > 0 {
		out.Source += " + " + label
	}
	// Cursor timestamps belong to the plugin's currentStep. The original
	// rules resolve any more recent command cursor independently.
	if out.Cursor == "" {
		out.Updated = max(out.Updated, log.latest)
	}
	return out
}

func unchanged(info, stamp os.FileInfo) bool {
	return stamp != nil && os.SameFile(info, stamp) && info.Size() == stamp.Size() && info.ModTime().Equal(stamp.ModTime())
}

// A busy client may append during projection. Keep the committed prefix,
// but reject a different file, truncation or a rewrite across that boundary.
func (v LogVersion) matches(f *os.File, current os.FileInfo) bool {
	appended := os.SameFile(current, v.stamp) && current.Size() > v.stamp.Size()
	return (appended || unchanged(current, v.stamp)) && v.tail != [32]byte{} && v.tail == tailAt(f, v.offset)
}

// LogCheck pins the source of a detached history read through a slow graph
// request. Do not look up a replacement log by session ID at publication.
func (r *Reader) LogCheck(root, key string, version LogVersion) func() bool {
	host, id, _ := strings.Cut(key, "_")
	base := r.codex
	if host == "dsh" {
		base, id = r.dsh, "session-"+id
	}
	log := r.logs[sessionKey{host, root, id}]
	if log == nil || log.path == "" || version.stamp == nil {
		return func() bool { return false }
	}
	name, changed := log.path, log.archiveChange
	return func() bool {
		if !sessionHome(base) {
			return false
		}
		dir, err := os.OpenRoot(base)
		if err != nil {
			return false
		}
		defer dir.Close()
		file, info := openSessionLog(dir, name)
		if file == nil {
			return false
		}
		defer file.Close()
		if changed != 0 && info.Size() == version.stamp.Size() && WorkflowFileChangeTime(file, info) != changed {
			return false
		}
		return version.matches(file, info)
	}
}

func canonical(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return filepath.Clean(path)
}

func inside(root, cwd string) bool {
	if !filepath.IsAbs(cwd) {
		return false
	}
	if filepath.Clean(cwd) == root {
		return true
	}
	rel, err := filepath.Rel(root, canonical(cwd))
	return err == nil && filepath.IsLocal(rel)
}

func taskName(ref string) string {
	return filepath.Base(strings.ReplaceAll(ref, `\`, "/"))
}
