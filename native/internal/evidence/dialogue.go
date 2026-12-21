//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bufio"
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
	messages  []Message
	windows   []turnWindow
	active    turnWindow
	root, cwd string
	seeded    bool
	turn      string
	foreign   bool
}

// DialogueReader belongs to the ring's read worker. Only an explicitly
// requested visit loads visible text. Activity and projection polling never do.
type DialogueReader struct {
	files map[dialogueSource]*dialogueLog
}

func (logs *DialogueReader) snapshot(root, key string) *dialogueLog {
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
	if c == nil {
		if len(logs.files) >= 8 {
			delete(logs.files, oldest)
		}
		c = new(dialogueLog)
		logs.files[src] = c
	}
	c.used = now
	if !unchanged(st, c.stamp) {
		if !c.refresh(f, src, st) {
			delete(logs.files, src)
			return nil
		}
	}

	// Cap cache retention, never the set of historical turns eligible for display.
	bytesHeld := 0
	for _, m := range c.messages {
		bytesHeld += len(m.Text)
	}
	if len(c.messages) > 8192 || bytesHeld > 8<<20 {
		delete(logs.files, src)
	}
	view := *c
	return &view
}

// Commit only whole lines and frames as in sessionLog.refresh.
// A partial zstd write leaves the previous snapshot intact until the next tick.
func (c *dialogueLog) refresh(f *os.File, src dialogueSource, st os.FileInfo) bool {
	if c.stamp == nil || !os.SameFile(st, c.stamp) || st.Size() <= c.stamp.Size() || c.tail != tailAt(f, c.offset) {
		*c = dialogueLog{used: c.used}
	}
	next := *c
	next.stamp = st
	var input io.Reader = io.NewSectionReader(f, c.offset, st.Size()-c.offset)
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
	for {
		line, n, e := readLine(b)
		if e == io.EOF {
			if compressed {
				if n != 0 {
					return c.stamp != nil
				}
				next.offset = st.Size()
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
