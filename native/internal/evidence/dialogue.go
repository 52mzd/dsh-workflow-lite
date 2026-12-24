//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bufio"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

type Message struct {
	Role string `json:"role"`
	Text string `json:"text"`
	At   int64  `json:"at"`
	Turn string `json:"-"`
}

type dialogueSource struct {
	key        sessionKey
	home, name string
}
type dialogueLog struct {
	stamp     os.FileInfo
	tail      [32]byte
	offset    int64
	used      time.Time
	warm      bool
	oversized bool
	messages  []Message
	windows   []turnWindow
	active    turnWindow
	root, cwd string
	seeded    bool
	turn      string
	foreign   bool
}

// DialogueReader belongs to a single ring reader. The native monitor can
// prepare bound logs, but only ReadVisit resolves messages for display.
type DialogueReader struct {
	files map[dialogueSource]*dialogueLog
}

// DialogueFileLimit also bounds the event scans that accompany preparation.
const DialogueFileLimit = 8

func (v LogVersion) oversizedMarker(now time.Time, warm bool) *dialogueLog {
	return &dialogueLog{stamp: v.stamp, offset: v.offset, tail: v.tail, used: now, warm: warm, oversized: true}
}

// Warm prepares a fixed set of previously verified session keys.
func (logs *DialogueReader) Warm(ctx context.Context, root string, keys []string) bool {
	ready, _ := logs.WarmBound(ctx, root, keys, ctx.Err)
	return ready
}

// WarmBound checks the live grant before each log. The caller owns the
// reader and discards it if the grant expires during preparation.
func (logs *DialogueReader) WarmBound(ctx context.Context, root string, keys []string, check func() error) (bool, error) {
	start := time.Now()
	ready := len(keys) != 0
	for _, key := range keys {
		if err := check(); err != nil {
			return false, err
		}
		read := VisitRead{Logs: logs, Automatic: true}
		if read.load(ctx, root, key, nil) == nil {
			ready = false
		}
	}
	for src, c := range logs.files {
		if !c.used.Before(start) {
			c.warm = true
		} else if c.warm {
			delete(logs.files, src)
		}
	}
	return ready, nil
}

func (logs *DialogueReader) snapshot(root, key string) *dialogueLog {
	read := VisitRead{Logs: logs}
	return read.load(context.Background(), root, key, nil)
}

// Optional reads can skip oversized logs. An explicit visit still resolves
// the entire eligible turn without retaining the oversized snapshot.
func (r *VisitRead) load(ctx context.Context, root, key string, version *LogVersion) *dialogueLog {
	logs := r.Logs
	if version != nil && (version.stamp == nil || version.offset <= 0) {
		return nil
	}
	host, id, ok := strings.Cut(key, "_")
	if !ok || !validSession.MatchString(id) || !filepath.IsAbs(root) || (host != "codex" && host != "dsh") {
		return nil
	}
	ws, err := filepath.EvalSymlinks(root)
	if err != nil || ws == filepath.Dir(ws) {
		return nil
	}
	base := home(strings.ToUpper(host)+"_HOME", "."+host)
	if !filepath.IsAbs(base) {
		return nil
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() {
		return nil
	}
	dir, err := os.OpenRoot(base)
	if err != nil {
		return nil
	}
	defer dir.Close()
	k := sessionKey{host, ws, id}
	if host == "dsh" && !strings.HasPrefix(id, "session-") {
		k.id = "session-" + id
	}
	name := sessionPath(dir, k)
	if host == "dsh" && name == "" && k.id != id {
		k.id = id
		name = sessionPath(dir, k)
	}
	if name == "" {
		return nil
	}
	// Disallow links even when they happen to point to another session inside the same home.
	for path := filepath.Dir(name); path != "."; path = filepath.Dir(path) {
		st, e := dir.Lstat(path)
		if e != nil || !st.IsDir() {
			return nil
		}
	}
	if logs.files == nil {
		logs.files = make(map[dialogueSource]*dialogueLog)
	}
	f, st := OpenRegular(dir, name)
	if f == nil {
		return nil
	}
	defer f.Close()
	src := dialogueSource{k, base, name}
	actual, end := st, st.Size()
	if version != nil {
		if !version.matches(f, st) {
			return nil
		}
		// Never rewind an already newer warm cache for a lagging projection.
		if c := logs.files[src]; c != nil && c.stamp != nil &&
			(c.offset > version.offset || c.stamp.Size() > version.stamp.Size()) &&
			(unchanged(st, c.stamp) || c.appended(f, st)) {
			return nil
		}
		st, end = version.stamp, version.offset
	}
	now := time.Now()
	var oldest dialogueSource
	for loc, c := range logs.files {
		if now.Sub(c.used) > 15*time.Minute {
			delete(logs.files, loc)
			continue
		}
		if logs.files[oldest] == nil || c.used.Before(logs.files[oldest].used) {
			oldest = loc
		}
	}
	c := logs.files[src]
	// A click on an oversized log allows the next poll to validate only
	// that display. Its file and workspace checks survive cache eviction.
	if p := r.Previous; r.Automatic && p != nil {
		r.Limited = true
		if version != nil && p.root == ws && p.matches(actual, *version) {
			r.Version = p
			if c != nil {
				c.used = now
			} else if len(logs.files) < DialogueFileLimit {
				logs.files[src] = p.log.oversizedMarker(now, false)
			}
		}
		return nil
	}
	if c == nil {
		if len(logs.files) >= DialogueFileLimit {
			// Warm-up, history and hover share this budget. Cycling a
			// ninth source through it would evict each cursor in turn.
			if r.Automatic {
				r.Limited = true
				return nil
			}
			delete(logs.files, oldest)
		}
		c = new(dialogueLog)
		logs.files[src] = c
	}
	c.used = now
	if c.oversized {
		if r.Automatic && (unchanged(st, c.stamp) || c.appended(f, st)) {
			r.Limited = true
			return nil
		}
		// A canceled explicit read must not erase the marker.
		c = &dialogueLog{used: now, warm: c.warm}
	}
	if !unchanged(st, c.stamp) {
		if !c.refresh(ctx, f, src, st, end) {
			if !logs.files[src].oversized {
				delete(logs.files, src)
			}
			return nil
		}
		if version != nil {
			current, err := dir.Lstat(name)
			if err != nil || !version.matches(f, current) {
				delete(logs.files, src)
				return nil
			}
		}
		// An explicit visit can still use the entire snapshot. Always
		// leave a small marker, even if no warm-up preceded the click.
		if !c.cacheable() {
			r.Limited = true
			logs.files[src] = LogVersion{st, c.offset, c.tail}.oversizedMarker(now, c.warm)
			if r.Automatic {
				return nil
			}
		} else {
			logs.files[src] = c
		}
	}
	if version != nil && (c.offset != version.offset || c.tail != version.tail) {
		delete(logs.files, src)
		return nil
	}

	view := *c
	return &view
}

// Even a silent session can accumulate completed turns and switches. Bound
// each collection and share the string budget across messages and metadata.
func (c *dialogueLog) cacheable() bool {
	const limit = 8192
	if len(c.messages) > limit || len(c.windows) > limit {
		return false
	}
	bytesLeft := 8<<20 - len(c.root) - len(c.cwd) - len(c.turn)
	for _, m := range c.messages {
		bytesLeft -= len(m.Text) + len(m.Turn)
	}
	switchesLeft := limit
	fits := func(w *turnWindow) bool {
		switchesLeft -= len(w.switches)
		if switchesLeft < 0 {
			return false
		}
		bytesLeft -= len(w.id) + len(w.cwd)
		for _, sw := range w.switches {
			bytesLeft -= len(sw.target) + len(sw.pending)
		}
		return bytesLeft >= 0
	}
	for i := range c.windows {
		if !fits(&c.windows[i]) {
			return false
		}
	}
	return fits(&c.active)
}

func (c *dialogueLog) appended(f *os.File, st os.FileInfo) bool {
	return c.stamp != nil && os.SameFile(st, c.stamp) && st.Size() > c.stamp.Size() && c.tail == tailAt(f, c.offset)
}

// Commit only whole lines and frames as in sessionLog.refresh.
// A partial zstd write leaves the previous snapshot intact until the next tick.
func (c *dialogueLog) refresh(ctx context.Context, f *os.File, src dialogueSource, st os.FileInfo, end int64) bool {
	if !c.appended(f, st) {
		*c = dialogueLog{used: c.used, warm: c.warm}
	}
	next := *c
	next.stamp = st
	var input io.Reader = io.NewSectionReader(f, c.offset, end-c.offset)
	compressed := strings.HasSuffix(src.name, ".zstd")
	if compressed {
		dec, e := zstd.NewReader(input, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if e != nil {
			return false
		}
		defer dec.Close()
		input = dec
	}
	b := bufio.NewReaderSize(input, 128<<10)
	var lines recordBuffer
	for {
		if ctx.Err() != nil {
			return false
		}
		line, n, e := lines.read(b)
		if e == io.EOF {
			if compressed {
				if n != 0 {
					return c.stamp != nil
				}
				next.offset = end
			}
			break
		}
		if e != nil {
			return c.stamp != nil
		}
		if next.offset == 0 {
			var header activityLog
			if !header.header(line, src.name, src.key.host, src.key.id) || !matchesWorkspace(src.key.root, header.Cwd) {
				return false
			}
			next.root, next.cwd, next.seeded = src.key.root, header.Cwd, header.seeded
		} else if len(line) > 0 {
			if src.key.host == "codex" {
				next.codex(line, src.key)
			} else {
				next.dsh(line)
			}
		}
		next.offset += n
	}
	if next.offset == 0 {
		return false
	}
	next.tail = tailAt(f, next.offset)
	*c = next
	return true
}

func matchesWorkspace(root, cwd string) bool {
	if !filepath.IsAbs(cwd) {
		return false
	}
	cwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, cwd)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	// Sessions launched under a nested SpecRune project belong to that project.
	for d := cwd; d != root; d = filepath.Dir(d) {
		if d == filepath.Dir(d) {
			return false
		}
		if _, e := os.Lstat(filepath.Join(d, ".specrune")); !os.IsNotExist(e) {
			return false
		}
	}
	return true
}
