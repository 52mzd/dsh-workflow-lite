//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

type activityLog struct {
	Activity
	stamp  os.FileInfo
	offset int64
	tail   [32]byte
	seeded bool
	open   bool
	turn   string
}

// A complete JSON line (or a complete group of appended zstd frames) is
// the unit of publication. Keep the previous cursor across torn writes.
func (l activityLog) refresh(ctx context.Context, root *os.Root, name string, info os.FileInfo, host, id string) activityLog {
	f, err := root.Open(name)
	if err != nil {
		return activityLog{}
	}
	defer f.Close()
	if actual, err := f.Stat(); err != nil || !os.SameFile(info, actual) {
		return activityLog{}
	}
	if l.stamp == nil || !os.SameFile(l.stamp, info) || info.Size() <= l.stamp.Size() || tailAt(f, l.offset) != l.tail {
		l = activityLog{}
	}
	l.stamp = info
	if l.offset != 0 && l.Cwd == "" {
		return l // rejected header, for example an agent thread
	}
	next := l
	size := info.Size()
	var src io.Reader = io.NewSectionReader(f, next.offset, size-next.offset)
	compressed := strings.HasSuffix(name, ".zstd")
	if compressed {
		z, err := zstd.NewReader(src, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if err != nil {
			return l
		}
		defer z.Close()
		src = z
	}
	in := bufio.NewReaderSize(src, 64<<10)
	if next.offset == 0 {
		header, n, err := readLine(in)
		if err != nil {
			return l
		}
		next.offset = n
		if !next.header(header, name, host, id) {
			next.offset = size
		} else if host == "codex" && size-n > 2<<20 {
			// A long-lived rollout can be hundreds of MB. A recent start
			// lets us skip the prefix. Otherwise fall back to streaming it.
			short := next
			short.offset = size - (2 << 20)
			tail := bufio.NewReaderSize(io.NewSectionReader(f, short.offset, size-short.offset), 64<<10)
			_, skipped, err := readLine(tail)
			short.offset += skipped
			if err == nil && short.consume(ctx, tail, false) && short.Updated != 0 {
				next = short
				next.tail = tailAt(f, next.offset)
				return next
			}
		}
	}
	if next.Cwd != "" && !next.consume(ctx, in, compressed) {
		return l
	}
	if compressed {
		next.offset = size
	}
	next.tail = tailAt(f, next.offset)
	return next
}

func (l *activityLog) header(line []byte, name, host, id string) bool {
	var h struct {
		Type string
		metadata
		DelegationDepth int
		Payload         struct {
			metadata
			Parent string `json:"parent_thread_id"`
			Source json.RawMessage
			Origin string `json:"thread_source"`
		}
	}
	if json.Unmarshal(line, &h) != nil {
		return false
	}
	m := h.metadata
	if host == "codex" {
		p := h.Payload
		if h.Type != "session_meta" || p.Parent != "" || p.Origin == "subagent" || bytes.Contains(p.Source, []byte(`"subagent"`)) {
			return false
		}
		m = p.metadata
	} else if h.Type != "session" || h.DelegationDepth != 0 || filepath.Base(filepath.Dir(filepath.Dir(name))) != projectKey(m.Cwd) {
		return false
	}
	if m.ID != id || !filepath.IsAbs(m.Cwd) || strings.HasPrefix(filepath.VolumeName(m.Cwd), `\\`) || strings.ContainsAny(m.Cwd, "\n\r\x00") {
		return false
	}
	l.Activity = Activity{Host: host, Session: id, Cwd: canonical(m.Cwd)}
	l.seeded = m.IsSeeded
	return true
}

func (l *activityLog) consume(ctx context.Context, in *bufio.Reader, compressed bool) bool {
	var lines recordBuffer
	for ctx.Err() == nil {
		line, n, err := lines.read(in)
		if err == io.EOF {
			return !compressed || n == 0
		}
		if err != nil {
			return false
		}
		l.offset += n
		l.record(line)
	}
	return false
}

// Only structured turn boundaries affect visibility. A message quoting a
// start/end event, a title refresh, and a task pointer have no effect.
func (l *activityLog) record(line []byte) {
	var typ, turn string
	var at int64
	if l.Host == "codex" {
		if !l.open && !bytes.Contains(line, []byte("task_started")) {
			return
		}
		var e struct {
			Type, Timestamp string
			Payload         struct {
				Type string
				Turn string `json:"turn_id"`
			}
		}
		if json.Unmarshal(line, &e) != nil || e.Type != "event_msg" {
			return
		}
		t, err := time.Parse(time.RFC3339Nano, e.Timestamp)
		if err != nil {
			return
		}
		typ, turn, at = e.Payload.Type, e.Payload.Turn, t.UnixMilli()
	} else {
		var e struct {
			Type string
			Time int64
			Data struct{ Turn *int }
		}
		if json.Unmarshal(line, &e) != nil {
			return
		}
		if e.Type == "session/end-seed" {
			l.seeded = false
			return
		}
		if l.seeded || strings.HasPrefix(e.Type, "session/") {
			return
		}
		if e.Data.Turn != nil {
			turn = strconv.Itoa(*e.Data.Turn)
		}
		typ, at = e.Type, e.Time
	}
	if at <= 0 {
		return
	}
	switch typ {
	case "task_started", "turn/start":
		l.open, l.turn, l.Updated = true, turn, at
	case "task_complete", "turn_aborted", "turn/end":
		if l.turn == "" || turn == "" || l.turn == turn {
			l.open = false
		}
	default:
		if l.open && (turn == "" || l.turn == turn) {
			l.Updated = max(l.Updated, at)
		}
	}
}
