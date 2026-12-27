// Package follow reads a selected project. It owns no task files and never
// starts a command. A session pointer selects a task, not an arbitrary path.
package follow

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

type Task struct {
	Key, ID, Title, Status, Phase string
	Created, Updated, Birth       int64
	Recreated                     bool
	Archived                      bool
}
type Binding struct {
	Key, Host, Session, Ref, Task string
	Seen, Bound                   int64
}
type Catalog struct {
	Root     string
	Tasks    []Task
	Sessions []Binding
}
type Selection struct {
	Task, Session string
	Full          bool
}

func (c Catalog) Find(key string) *Task {
	for i := range c.Tasks {
		if c.Tasks[i].Key == key {
			return &c.Tasks[i]
		}
	}
	return nil
}

func (c Catalog) selectTask(s Selection) (*Task, string) {
	if s.Session != "" {
		for _, b := range c.Sessions {
			if b.Key != s.Session {
				continue
			}
			if b.Ref == "" {
				return nil, "此会话当前没有绑定任务。"
			}
			if b.Task == "" {
				return nil, "会话指向的任务已失效，请检查任务目录或重新绑定。"
			}
			return c.Find(b.Task), ""
		}
		return nil, "会话指针已移除。可切换到自动跟随，或选择其他任务。"
	}
	if s.Task != "" {
		if task := c.Find(s.Task); task != nil {
			return task, ""
		}
		return nil, "此任务目录已移除或重建，请重新选择任务。"
	}
	for _, b := range c.Sessions {
		if t := c.Find(b.Task); t != nil {
			return t, ""
		}
	}
	if len(c.Tasks) > 0 {
		return &c.Tasks[0], ""
	}
	return nil, "项目中还没有 SpecRune 任务。"
}

func millis(raw string) int64 {
	for _, layout := range []string{time.RFC3339Nano, time.DateOnly} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func phase(status string) string {
	switch status {
	case "in_progress":
		return "execute"
	case "completed":
		return "finish"
	default:
		return "plan"
	}
}

type identity struct {
	info fs.FileInfo
	task Task
}
type index struct {
	previous  map[string]identity
	seenPaths map[string]string
	files     map[string]cachedFile
	seen      map[string]bool
}
type cachedFile struct {
	info fs.FileInfo
	data []byte
}

func plain(root *os.Root, name string) bool {
	info, err := root.Lstat(name)
	return err == nil && info.IsDir()
}

func (i *index) file(root *os.Root, name string, limit int64) ([]byte, int64, error) {
	return i.read(root, name, limit, false)
}

func (i *index) read(root *os.Root, name string, limit int64, prefix bool) ([]byte, int64, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() || (!prefix && info.Size() > limit) {
		return nil, 0, errors.New("文件过大或不是普通文件")
	}
	key := filepath.Join(root.Name(), name)
	i.seen[key] = true
	stamp := info.ModTime().UnixMilli()
	if old, ok := i.files[key]; ok && os.SameFile(old.info, info) && info.ModTime() == old.info.ModTime() && info.Size() == old.info.Size() {
		return old.data, stamp, nil
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(actual, info) {
		return nil, 0, errors.New("读取时文件已替换")
	}
	length := min(info.Size(), limit)
	b, err := io.ReadAll(io.LimitReader(f, length))
	if err != nil || int64(len(b)) != length {
		return nil, 0, errors.New("读取时文件已变化")
	}
	i.files[key] = cachedFile{info, b}
	return b, stamp, nil
}

// Reuse each parent handle for this scan only. Resolving every child from
// the project root repeatedly opens the same archive path on every poll.
func walkTasks(root *os.Root, visit func(parent *os.Root, name, id string, archived bool)) {
	if !plain(root, "tasks") {
		return
	}
	tasks, err := root.OpenRoot("tasks")
	if err != nil {
		return
	}
	defer tasks.Close()
	entries, _ := fs.ReadDir(tasks.FS(), ".")
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if e.Name() != "archive" {
			visit(tasks, e.Name(), e.Name(), false)
			continue
		}
		months, _ := fs.ReadDir(tasks.FS(), "archive")
		for _, m := range months {
			if !m.IsDir() {
				continue
			}
			if _, err := time.Parse("2006-01", m.Name()); err != nil {
				continue
			}
			prefix := "archive/" + m.Name()
			month, err := tasks.OpenRoot(filepath.FromSlash(prefix))
			if err != nil {
				continue
			}
			dirs, _ := fs.ReadDir(month.FS(), ".")
			for _, d := range dirs {
				if d.IsDir() {
					visit(month, d.Name(), prefix+"/"+d.Name(), true)
				}
			}
			month.Close()
		}
	}
}

var keySuffix = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9._-]*[a-zA-Z0-9])?$`)

// An ordinary pointer can select a workflow only for clients whose history
// we can verify. Other relay clients need an independent live receipt.
func workflowPointer(host string) bool { return client.Lookup(host).Workflow }

func (i *index) scan(root *os.Root, workspace string) Catalog {
	return i.scanWith(root, workspace, workflowPointer)
}

func (i *index) scanWith(root *os.Root, workspace string, accept func(string) bool) Catalog {
	i.seen = map[string]bool{}
	if i.files == nil {
		i.files = map[string]cachedFile{}
		i.seenPaths = map[string]string{}
	}
	c := Catalog{Root: workspace}
	next := map[string]identity{}
	walkTasks(root, func(parent *os.Root, name, id string, archived bool) {
		info, err := parent.Lstat(name)
		if err != nil || !info.IsDir() {
			return
		}
		// Use the same directory generation as the DSH projection cache.
		// Updating task.json must not break a lock. Reusing an old path must.
		dir, err := parent.Open(name)
		if err != nil {
			return
		}
		generation, birth := evidence.DirectoryIdentity(dir)
		dir.Close()
		task := Task{ID: id, Archived: archived, Key: generation, Birth: birth}
		if task.Key == "" {
			// Some filesystems have no stable file ID or creation time.
			for _, prev := range i.previous {
				if os.SameFile(info, prev.info) {
					task.Key = prev.task.Key
					break
				}
			}
			if task.Key == "" {
				task.Key = rand.Text()
			}
		}
		if key, ok := i.seenPaths[id]; ok {
			task.Recreated = key != task.Key
		} else {
			i.seenPaths[id] = task.Key
		}
		b, stamp, _ := i.file(parent, filepath.Join(name, "task.json"), 1<<20)
		var meta struct{ Title, Status, CreatedAt string }
		if json.Unmarshal(b, &meta) != nil {
			meta.Title, meta.Status, meta.CreatedAt = "", "", ""
			stamp = info.ModTime().UnixMilli()
		}
		task.Title = cmp.Or(strings.TrimSpace(meta.Title), filepath.Base(id))
		task.Status, task.Phase = meta.Status, phase(meta.Status)
		task.Created, task.Updated = millis(meta.CreatedAt), stamp
		next[id] = identity{info, task}
		c.Tasks = append(c.Tasks, task)
	})
	slices.SortFunc(c.Tasks, func(a, b Task) int {
		rank := func(t Task) int {
			switch {
			case t.Archived:
				return 3
			case t.Phase == "finish":
				return 2
			case t.Phase == "execute":
				return 0
			default:
				return 1
			}
		}
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.Updated, a.Updated), strings.Compare(a.ID, b.ID))
	})
	i.previous = next
	if plain(root, ".runtime") && plain(root, filepath.Join(".runtime", "sessions")) {
		i.pointers(root, &c, accept)
	}
	return c
}

// Finish after reading the selected task's files. No inactive project text
// is retained beyond the next scan.
func (i *index) prune() {
	for path := range i.files {
		if !i.seen[path] {
			delete(i.files, path)
		}
	}
}

func (i *index) pointers(root *os.Root, c *Catalog, accept func(string) bool) {
	const folder = ".runtime/sessions"
	files, _ := fs.ReadDir(root.FS(), folder)
	names := map[string]bool{}
	for _, e := range files {
		names[e.Name()] = true
	}
	for _, e := range files {
		key, jsonFile := strings.CutSuffix(e.Name(), ".json")
		host, suffix, _ := strings.Cut(key, "_")
		if !jsonFile || suffix == "" || !accept(host) || !keySuffix.MatchString(suffix) || len(key) > 160 {
			continue
		}
		b := Binding{Key: key, Host: host, Session: suffix}
		if host == "dsh" {
			id, legacy := strings.CutPrefix(suffix, "session-")
			// Even an empty or unreadable primary shadows the old spelling.
			if id == "" || (legacy && names["dsh_"+id+".json"]) {
				continue
			}
			b.Session = "session-" + id
			b.Key = "dsh_" + id
		}
		data, mtime, err := i.file(root, filepath.Join(folder, e.Name()), 64<<10)
		fields := readPointer(data, host)
		if err != nil || fields == nil {
			continue
		}
		b.Ref = fields.Task
		b.Bound = millis(fields.Seen)
		b.Seen = cmp.Or(b.Bound, mtime)
		b.Task = i.taskFor(c.Root, b.Ref)
		c.Sessions = append(c.Sessions, b)
	}
	slices.SortFunc(c.Sessions, func(a, b Binding) int {
		return cmp.Or(cmp.Compare(b.Seen, a.Seen), strings.Compare(a.Key, b.Key))
	})
}

func (i *index) taskFor(workspace, ref string) string {
	ref = strings.TrimSpace(strings.ReplaceAll(ref, "\\", "/"))
	if ref == "" {
		return ""
	}
	if filepath.IsAbs(ref) {
		relative, err := filepath.Rel(workspace, ref)
		if err != nil || !filepath.IsLocal(relative) {
			return ""
		}
		ref = filepath.ToSlash(relative)
	}
	ref = strings.TrimSuffix(strings.TrimPrefix(ref, "./"), "/")
	if strings.Contains(ref, "/") {
		var ok bool
		ref, ok = strings.CutPrefix(strings.TrimPrefix(ref, ".specrune/"), "tasks/")
		if !ok {
			return ""
		}
	}
	if !fs.ValidPath(ref) || ref == "." {
		return ""
	}
	if entry, ok := i.previous[ref]; ok {
		return entry.task.Key
	}
	if strings.Contains(ref, "/") {
		return ""
	}
	// Repeated archived names resolve to the newest matching month.
	var found Task
	for id, e := range i.previous {
		if e.task.Archived && filepath.Base(id) == ref && id > found.ID {
			found = e.task
		}
	}
	return found.Key
}
