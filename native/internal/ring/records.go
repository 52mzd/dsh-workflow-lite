//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"bufio"
	"context"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
)

// Use this same validator for history recovery and document previews.
// Peek keeps the file positioned at the start for authorized record bodies.
func recordMetadata(f *os.File) (map[string]string, *bufio.Reader) {
	const headerLimit = 16 << 10
	reader := bufio.NewReaderSize(f, headerLimit)
	prefix, _ := reader.Peek(headerLimit)
	header := recordHeader.FindSubmatch(prefix)
	if header == nil {
		return nil, nil
	}
	fields := map[string]string{}
	for line := range strings.SplitSeq(string(header[1]), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if ok {
			k = strings.TrimSpace(k)
			if _, dup := fields[k]; dup {
				return nil, nil
			}
			fields[k] = strings.Trim(strings.TrimSpace(v), "'\"")
		}
	}
	return fields, reader
}

func recordName(raw string) string {
	if raw == "" || !fs.ValidPath(raw) || strings.ContainsAny(raw, "\\\x00") {
		return ""
	}
	if !strings.Contains(raw, "/") {
		return raw
	}
	name, ok := strings.CutPrefix(strings.TrimPrefix(raw, ".specrune/"), "tasks/")
	if !ok {
		return ""
	}
	parts := strings.Split(name, "/")
	if len(parts) == 1 {
		return name
	}
	if len(parts) == 3 && parts[0] == "archive" {
		if _, err := time.Parse("2006-01", parts[1]); err == nil {
			return parts[2]
		}
	}
	return ""
}

// A previous relay client may no longer have an active pointer. Identify
// candidates from this project's record headers only, ignoring ambiguous slugs.
func (p *project) sessionRecords(ctx context.Context, base *os.Root, entries []follow.Entry) map[string]map[string]int64 {
	dir := documentDir(base, "sessions")
	if dir == nil {
		p.headers = nil
		return nil
	}
	defer dir.Close()
	names := map[string]string{}
	for _, entry := range entries {
		base := path.Base(entry.ID)
		for _, name := range []string{base, datePrefix.ReplaceAllString(base, "")} {
			if prev, ok := names[name]; entry.Recreated || ok && prev != entry.ID {
				names[name] = ""
			} else {
				names[name] = entry.ID
			}
		}
	}
	reader := documentReader{ctx: ctx, entriesLeft: 8192}
	out := map[string]map[string]int64{}
	next := map[string]recordRef{}
	for _, file := range reader.entries(dir) {
		if ctx.Err() != nil || !strings.EqualFold(path.Ext(file.Name()), ".md") {
			continue
		}
		f, info := openDocument(dir, file.Name())
		if f == nil {
			continue
		}
		header, ok := p.headers[file.Name()]
		if !ok || !os.SameFile(header.info, info) || header.info.Size() != info.Size() || !header.info.ModTime().Equal(info.ModTime()) {
			header = recordRef{info: info}
			header.read(f)
		}
		f.Close()
		next[file.Name()] = header
		id := names[header.task]
		if id == "" || header.key == "" {
			continue
		}
		if out[id] == nil {
			out[id] = map[string]int64{}
		}
		out[id][header.key] = max(out[id][header.key], header.until)
	}
	p.headers = next
	return out
}

// A poll may touch hundreds of records. Keep just the normalized owner and
// cutoff, never the raw header, visible document or conversation.
type recordRef struct {
	info      os.FileInfo
	task, key string
	until     int64
}

func (h *recordRef) read(f *os.File) {
	data, _ := recordMetadata(f)
	host, session, ok := strings.Cut(data["session"], "_")
	if !ok || host != data["platform"] {
		return
	}
	key, err := follow.SessionKey(host, session)
	if err != nil {
		return
	}
	created, err := time.Parse(time.RFC3339Nano, data["created"])
	if err != nil || created.UnixMilli() <= 0 {
		return
	}
	h.task, h.key, h.until = recordName(data["task"]), key, created.UnixMilli()
	// Old record timestamps have only whole-second precision.
	if created.Nanosecond() == 0 {
		h.until += 999
	}
}
