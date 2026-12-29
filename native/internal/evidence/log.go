//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Truncation and rewrite can leave a file longer than its previous version
// on the same inode. Check a small overlap before trusting a saved offset.
func tailAt(f *os.File, offset int64) [32]byte {
	if offset == 0 {
		return [32]byte{}
	}
	n := min(offset, 128)
	var b [128]byte
	if _, err := f.ReadAt(b[:n], offset-n); err != nil {
		return [32]byte{}
	}
	return sha256.Sum256(b[:n])
}

// DSH appends independent zstd frames, Codex appends plain JSON lines.
// A partially written frame is retried from its start. A partial JSON line
// likewise stays uncommitted until the writer adds its terminating newline.
func (l *sessionLog) refresh(ctx context.Context, root *os.Root, info os.FileInfo, key sessionKey) {
	f, err := root.Open(l.path)
	if err != nil {
		return
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(actual, info) {
		return
	}
	l.readFile(ctx, f, info, key)
}

func (l *sessionLog) readFile(ctx context.Context, f *os.File, info os.FileInfo, key sessionKey) {
	if l.stamp == nil || !os.SameFile(info, l.stamp) || info.Size() <= l.stamp.Size() ||
		tailAt(f, l.offset) != l.tail {
		*l = sessionLog{path: l.path}
	}
	previous := l.stamp
	l.stamp = info
	if l.header && !l.valid {
		return
	}
	next := *l
	next.pending = l.pending.clone()
	next.turn.spawns = maps.Clone(l.turn.spawns)
	if len(next.turn.spawns) != 0 {
		// A new Codex receipt can confirm an existing event. Keep the
		// committed log immutable until this refresh succeeds.
		next.events = slices.Clone(l.events)
	}
	var input io.Reader = io.NewSectionReader(f, l.offset, info.Size()-l.offset)
	compressed := strings.HasSuffix(l.path, ".zstd")
	if compressed {
		decoder, err := zstd.NewReader(input, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if err != nil {
			return
		}
		defer decoder.Close()
		input = decoder
	}
	stream := bufio.NewReaderSize(input, 64<<10)
	var lines recordBuffer
	if key.host == "codex" {
		lines.skip = next.skipNonCall
	}
	for {
		if ctx.Err() != nil {
			// The next read must still see the uncommitted suffix.
			l.stamp = previous
			return
		}
		line, size, err := lines.read(stream)
		if err == io.EOF {
			if compressed {
				if size != 0 {
					return
				}
				next.offset = info.Size()
			}
			break
		}
		if err != nil {
			return
		}
		next.offset += size
		if !next.header {
			next.readHeader(line, key)
			if !next.valid {
				break
			}
		} else if len(line) != 0 {
			next.readCall(line, key)
		}
	}
	next.tail = tailAt(f, next.offset)
	if len(next.events) != len(l.events) {
		next.last = Query{}
	}
	*l = next
}

// A one-off header.
func readLine(r *bufio.Reader) ([]byte, int64, error) {
	var line recordBuffer
	return line.read(r)
}

// Drain to the exact next line boundary without copying even a partial image
// or compacted transcript. An unterminated line must be retried on append.
func discardLine(r *bufio.Reader) (int64, error) {
	var n int64
	for {
		part, err := r.ReadSlice('\n')
		n += int64(len(part))
		if err != bufio.ErrBufferFull {
			return n, err
		}
	}
}

// Ownership ends with a single scan. Long lines (often screenshots) share
// scratch space, never retained in a session cursor or pooled between tasks.
// Like ReadSlice, the result is valid only until the next read.
type recordBuffer struct {
	scratch []byte
	skip    func(prefix []byte) bool
}

func (b *recordBuffer) read(r *bufio.Reader) ([]byte, int64, error) {
	const maxRecord = 8 << 20
	b.scratch = b.scratch[:0]
	var size int64
	for {
		part, err := r.ReadSlice('\n')
		first := size == 0
		size += int64(len(part))
		if size > maxRecord || first && b.skip != nil && b.skip(part) {
			if err == bufio.ErrBufferFull {
				rest, end := discardLine(r)
				return nil, size + rest, end
			}
			return nil, size, err
		}
		if len(b.scratch) == 0 && err != bufio.ErrBufferFull {
			return part, size, err
		}
		if size > int64(cap(b.scratch)) {
			grown := make([]byte, len(b.scratch), min(maxRecord, size*2))
			copy(grown, b.scratch)
			b.scratch = grown
		}
		b.scratch = append(b.scratch, part...)
		if err != bufio.ErrBufferFull {
			return b.scratch, size, err
		}
	}
}

type metadata struct {
	ID, Cwd  string
	IsSeeded bool
}

func (l *sessionLog) readHeader(line []byte, key sessionKey) {
	l.header = true
	var h struct {
		Type string
		metadata
		Payload metadata
	}
	if json.Unmarshal(line, &h) != nil {
		return
	}
	meta := h.metadata
	if key.host == "codex" {
		if h.Type != "session_meta" {
			return
		}
		meta = h.Payload
	} else if h.Type != "session" {
		return
	}
	l.valid = meta.ID == key.id && inside(key.root, meta.Cwd)
	l.cwd = meta.Cwd
	l.seeded = meta.IsSeeded
}

type call struct {
	Type, Name        string
	Arguments, Action json.RawMessage
	Input             string
}

func (l *sessionLog) readCall(line []byte, key sessionKey) {
	if key.host == "dsh" {
		l.readDSH(line, key.root)
		return
	}
	if (bytes.Contains(line, []byte("CommandExecution")) || bytes.Contains(line, []byte("FileChange")) ||
		bytes.Contains(line, []byte("CollabAgentToolCall")) ||
		bytes.Contains(line, []byte("task_started")) || bytes.Contains(line, []byte("task_complete")) ||
		bytes.Contains(line, []byte("turn_aborted"))) && l.readCodexItem(line, key.root) {
		return
	}
	if !bytes.Contains(line, []byte("_call")) {
		return
	}
	var row struct {
		Type, Timestamp string
		Payload         struct {
			call
			Namespace string
			CallID    string `json:"call_id"`
		}
	}
	if json.Unmarshal(line, &row) != nil || row.Type != "response_item" {
		return
	}
	c := row.Payload.call
	switch c.Type {
	case "function_call", "custom_tool_call":
	case "function_call_output":
		l.collaborationOutput(row.Payload.CallID, line)
		return
	case "local_shell_call":
		c.Name, c.Arguments = "shell", c.Action
	default:
		return
	}
	stamp, err := time.Parse(time.RFC3339Nano, row.Timestamp)
	if err != nil || stamp.UnixMilli() <= 0 {
		return
	}
	// For newer rollouts the structured operations already contain the
	// expanded arguments. Don't parse large JS cells a second time.
	if l.turn.shell && l.turn.patch && c.Type == "custom_tool_call" {
		return
	}
	for _, event := range appendCall(nil, key.root, l.cwd, c, stamp.UnixMilli(), 0) {
		if !l.turn.hasResult(event) {
			if strings.TrimPrefix(c.Name, "functions.") == "spawn_agent" &&
				!l.turn.recordSpawn(row.Payload.CallID, row.Payload.Namespace, len(l.events)) {
				continue
			}
			l.events = append(l.events, event)
		}
	}
}
