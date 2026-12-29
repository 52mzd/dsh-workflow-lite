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

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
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
func (p *project) sessionRecords(ctx context.Context, base *os.Root, entries []follow.Entry) map[string]map[string]recordRef {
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
	out := map[string]map[string]recordRef{}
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
		if !ok || header.changed == 0 || !header.same(f, info) {
			header = recordRef{file: file.Name(), info: info, changed: evidence.WorkflowFileChangeTime(f, info)}
			header.read(f)
		}
		f.Close()
		next[file.Name()] = header
		id := names[header.task]
		if id == "" || header.key == "" || header.archive != "" && header.archive != id {
			continue
		}
		if out[id] == nil {
			out[id] = map[string]recordRef{}
		}
		if header.until > out[id][header.key].until {
			out[id][header.key] = header
		}
	}
	p.headers = next
	return out
}

// A poll may touch hundreds of records. Keep just the normalized owner and
// cutoff, never the raw header, visible document or conversation.
type recordRef struct {
	info                     os.FileInfo
	file, task, key, archive string
	until, changed           int64
}

func (h recordRef) same(f *os.File, info os.FileInfo) bool {
	if !os.SameFile(h.info, info) || h.info.Size() != info.Size() || !h.info.ModTime().Equal(info.ModTime()) {
		return false
	}
	if h.changed != 0 {
		return h.changed == evidence.WorkflowFileChangeTime(f, info)
	}
	// Without a change stamp, parse the bounded header again at publication.
	var next recordRef
	next.read(f)
	return h.task == next.task && h.archive == next.archive && h.key == next.key && h.until == next.until
}

func (h *recordRef) read(f *os.File) {
	data, _ := recordMetadata(f)
	host, session, ok := strings.Cut(data["session"], "_")
	if !ok || host != data["platform"] || data["id"] == "" {
		return
	}
	key, err := follow.SessionKey(host, session)
	if err != nil {
		return
	}
	created, err := time.Parse(time.RFC3339Nano, data["created"])
	if err != nil || created.UnixMilli() <= 0 || created.After(time.Now()) {
		return
	}
	h.task, h.key, h.until = recordName(data["task"]), key, created.UnixMilli()
	if ref := strings.TrimPrefix(strings.TrimPrefix(data["task"], ".specrune/"), "tasks/"); strings.HasPrefix(ref, "archive/") {
		h.archive = ref
	}
	// Old record timestamps have only whole-second precision.
	if created.Nanosecond() == 0 {
		h.until += 999
	}
}
