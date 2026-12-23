//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
)

const (
	documentLimit = 1 << 20 // Same prefix as the desktop Markdown reader.
	specPrefix    = ".specrune/spec/"
)

type markdownFile struct {
	Content   string `json:"content"`
	Truncated bool   `json:"truncated,omitempty"`
	modified  time.Time
}

type documentPiece struct {
	markdownFile
	Name string            `json:"name"`
	Body string            `json:"body,omitempty"`
	Meta map[string]string `json:"meta,omitempty"`
}

type contextRow struct {
	File    string `json:"file"`
	Reason  string `json:"reason"`
	Example bool   `json:"example"`
}

type taskDocuments struct {
	Path     string                  `json:"path"`
	Docs     map[string]markdownFile `json:"docs"`
	Research []documentPiece         `json:"researchFiles"`
	Records  []documentPiece         `json:"sessionRecords"`
	Context  map[string][]contextRow `json:"context"`
	SpecRefs []string                `json:"specRefs"`
}

// Every component is pinned before descending. OpenRoot confines traversal,
// while Lstat and SameFile also reject aliases within the project itself.
func documentDir(parent *os.Root, relative string) *os.Root {
	if parent == nil || !fs.ValidPath(relative) || relative == "." || strings.ContainsAny(relative, "\\\x00") {
		return nil
	}
	dir := parent
	for part := range strings.SplitSeq(relative, "/") {
		info, err := dir.Lstat(part)
		if err != nil || !info.IsDir() {
			if dir != parent {
				dir.Close()
			}
			return nil
		}
		child, err := dir.OpenRoot(part)
		if dir != parent {
			dir.Close()
		}
		if err != nil {
			return nil
		}
		if opened, err := child.Stat("."); err != nil || !os.SameFile(info, opened) {
			child.Close()
			return nil
		}
		dir = child
	}
	return dir
}

func (p *project) open() *os.Root {
	actual, err := filepath.EvalSymlinks(p.Path)
	if err != nil || actual != p.Path {
		return nil
	}
	project, err := os.OpenRoot(p.Path)
	if err != nil {
		return nil
	}
	defer project.Close()
	if info, err := project.Stat("."); err != nil || !os.SameFile(info, p.identity) {
		return nil
	}
	if _, err := project.Lstat(".specrune-disabled"); !os.IsNotExist(err) {
		return nil
	}
	return documentDir(project, ".specrune")
}

func (p *project) same(before *os.Root) bool {
	after := p.open()
	if after == nil {
		return false
	}
	defer after.Close()
	info, _ := before.Stat(".")
	return sameDocumentFolder(after, info)
}

func openDocument(dir *os.Root, name string) (*os.File, os.FileInfo) {
	if dir == nil || !fs.ValidPath(name) || strings.ContainsAny(name, "/\\\x00") {
		return nil, nil
	}
	return evidence.OpenRegular(dir, name)
}

// One request owns the descriptors, data and limits. A large set of files
// must not turn a 1 MiB per-file allowance into an unbounded response.
type documentReader struct {
	ctx                    context.Context
	project                string
	entriesLeft, bytesLeft int
}

func (d *documentReader) entries(dir *os.Root) []os.DirEntry {
	if dir == nil || d.entriesLeft < 0 || d.ctx.Err() != nil {
		return nil
	}
	f, err := dir.Open(".")
	if err != nil {
		return nil
	}
	defer f.Close()
	entries, err := f.ReadDir(d.entriesLeft + 1)
	d.entriesLeft -= len(entries)
	if d.entriesLeft < 0 || err != nil && err != io.EOF {
		return nil
	}
	return entries
}

func (d *documentReader) text(source io.Reader, info os.FileInfo) (markdownFile, bool) {
	if d.bytesLeft < 0 || d.ctx.Err() != nil {
		return markdownFile{}, false
	}
	data, err := io.ReadAll(io.LimitReader(source, documentLimit+1))
	if err != nil {
		return markdownFile{}, false
	}
	truncated := len(data) > documentLimit
	if truncated {
		data = data[:documentLimit]
		// A UTF-8 code point can straddle the byte limit.
		for len(data) > 0 {
			r, n := utf8.DecodeLastRune(data)
			if r != utf8.RuneError || n != 1 {
				break
			}
			data = data[:len(data)-1]
		}
	}
	d.bytesLeft -= len(data)
	if d.bytesLeft < 0 {
		return markdownFile{}, false
	}
	content := strings.ReplaceAll(string(data), d.project, ".")
	return markdownFile{Content: content, Truncated: truncated, modified: info.ModTime()}, true
}

func (d *documentReader) read(dir *os.Root, name string) (markdownFile, bool) {
	f, info := openDocument(dir, name)
	if f == nil {
		return markdownFile{}, false
	}
	defer f.Close()
	return d.text(f, info)
}

func validSpec(name string) bool {
	return strings.HasPrefix(name, specPrefix) && fs.ValidPath(name) &&
		!strings.ContainsAny(name, "\\\x00") && strings.EqualFold(path.Ext(name), ".md")
}

func contextRows(doc markdownFile) []contextRow {
	rows := []contextRow{}
	for line := range strings.SplitSeq(doc.Content, "\n") {
		var row struct {
			File, Path, Reason, Description string
			Example                         json.RawMessage `json:"_example"`
		}
		if json.Unmarshal([]byte(line), &row) != nil {
			continue
		}
		if row.Example != nil {
			rows = append(rows, contextRow{Example: true})
		} else if name := strings.TrimSpace(cmp.Or(row.File, row.Path)); name != "" {
			rows = append(rows, contextRow{File: name, Reason: strings.TrimSpace(cmp.Or(row.Reason, row.Description))})
		}
	}
	return rows
}

var rootResearch = regexp.MustCompile("(?i)^research(?:-[^/]+)?[.]md$")

func (d *documentReader) research(task *os.Root, docs map[string]markdownFile) []documentPiece {
	files := map[string]markdownFile{}
	for _, entry := range d.entries(task) {
		name := entry.Name()
		if !rootResearch.MatchString(name) {
			continue
		}
		if file, ok := d.read(task, name); ok {
			files[name] = file
			if name == "research.md" {
				docs["research"] = file
			}
		}
	}
	// Nested files override the earlier convention of storing research at task root.
	if dir := documentDir(task, "research"); dir != nil {
		defer dir.Close()
		for _, entry := range d.entries(dir) {
			name := entry.Name()
			if strings.EqualFold(path.Ext(name), ".md") {
				if file, ok := d.read(dir, name); ok {
					files[name] = file
				}
			}
		}
	}
	pieces := make([]documentPiece, 0, len(files))
	for name, file := range files {
		pieces = append(pieces, documentPiece{Name: name, markdownFile: file})
	}
	slices.SortFunc(pieces, func(a, b documentPiece) int {
		return cmp.Or(b.modified.Compare(a.modified), strings.Compare(a.Name, b.Name))
	})
	return pieces
}

var (
	datePrefix   = regexp.MustCompile("^[0-9]{2}-[0-9]{2}-")
	recordHeader = regexp.MustCompile("^---\\r?\\n([\\s\\S]*?)\\r?\\n---(?:\\r?\\n|$)")
)

// The original panel accepts both historical short names and dated names.
// Do not guess when more than one live/archive directory could own a name.
func recordAliases(entries []follow.Entry, id string) map[string]bool {
	base := path.Base(id)
	aliases := map[string]bool{base: true, datePrefix.ReplaceAllString(base, ""): true}
	for _, entry := range entries {
		if entry.ID == id {
			continue
		}
		other := path.Base(entry.ID)
		delete(aliases, other)
		delete(aliases, datePrefix.ReplaceAllString(other, ""))
	}
	return aliases
}

func (d *documentReader) sessionRecord(dir *os.Root, name string, aliases map[string]bool) (documentPiece, bool) {
	f, info := openDocument(dir, name)
	if f == nil {
		return documentPiece{}, false
	}
	defer f.Close()
	// Inspect only the header for unrelated sessions. Use the same open file
	// and buffered prefix for the body so a replacement cannot change ownership.
	fields, reader := recordMetadata(f)
	if fields["id"] == "" || !aliases[recordName(fields["task"])] {
		return documentPiece{}, false
	}
	file, ok := d.text(reader, info)
	if !ok {
		return documentPiece{}, false
	}
	piece := documentPiece{Name: name, markdownFile: file}
	piece.Body = strings.TrimLeft(recordHeader.ReplaceAllString(file.Content, ""), "\r\n")
	// Only the body and display title belong on the page. The header might
	// include the private session key used by the history reader.
	piece.Content = piece.Body
	if title := fields["title"]; title != "" {
		piece.Meta = map[string]string{"title": strings.ReplaceAll(title, d.project, ".")}
	}
	return piece, true
}

func (d *documentReader) primaryDocs(task *os.Root) map[string]markdownFile {
	docs := map[string]markdownFile{}
	for _, key := range []string{"prd", "design", "implement", "review", "record"} {
		if file, ok := d.read(task, key+".md"); ok {
			docs[key] = file
		}
	}
	return docs
}

func (d *documentReader) taskDocs(base, task *os.Root, id string, aliases map[string]bool) taskDocuments {
	out := taskDocuments{Path: "/.specrune/tasks/" + id, Docs: d.primaryDocs(task),
		Records: []documentPiece{}, Context: map[string][]contextRow{}, SpecRefs: []string{}}
	out.Research = d.research(task, out.Docs)
	for _, key := range []string{"implement", "check"} {
		file, _ := d.read(task, key+".jsonl")
		out.Context[key] = contextRows(file)
		for _, row := range out.Context[key] {
			if validSpec(row.File) {
				out.SpecRefs = append(out.SpecRefs, row.File)
			}
		}
	}
	slices.Sort(out.SpecRefs)
	out.SpecRefs = slices.Compact(out.SpecRefs)
	if len(aliases) == 0 {
		return out
	}
	if dir := documentDir(base, "sessions"); dir != nil {
		defer dir.Close()
		for _, entry := range d.entries(dir) {
			if d.ctx.Err() != nil || d.bytesLeft < 0 {
				break
			}
			if strings.EqualFold(path.Ext(entry.Name()), ".md") {
				if piece, ok := d.sessionRecord(dir, entry.Name(), aliases); ok {
					out.Records = append(out.Records, piece)
				}
			}
		}
		slices.SortFunc(out.Records, func(a, b documentPiece) int { return strings.Compare(b.Name, a.Name) })
	}
	return out
}

func documentTask(base *os.Root, ref, generation string) *os.Root {
	dir := documentDir(base, "tasks/"+ref)
	if dir == nil {
		return nil
	}
	f, err := dir.Open(".")
	if err == nil {
		actual, _ := evidence.DirectoryIdentity(f)
		f.Close()
		if actual != "" && actual == generation {
			return dir
		}
	}
	dir.Close()
	return nil
}

func sameDocumentFolder(dir *os.Root, before os.FileInfo) bool {
	after, err := dir.Stat(".")
	return err == nil && before != nil && os.SameFile(before, after)
}

var tooLarge = errors.New("文档数量或大小超出预览上限。")
