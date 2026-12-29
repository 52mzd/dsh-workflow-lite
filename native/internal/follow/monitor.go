package follow

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projection"
	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
)

// A Snapshot is immutable after publication. The document is exclusively
// for display and must never be inserted into the editor's library.
type Snapshot struct {
	Catalog
	Current    *Task
	Selection  Selection
	Issue      string
	Cursor     string
	Sources    []string
	Doc        *workflow.Document
	Status     map[string]string
	Observed   map[string]int64
	Conditions map[workflow.Edge]string
	Files      map[string]Artifact
}

type Artifact struct {
	Name, Text string
	Size       int64
}

type source interface {
	Read(evidence.Query) evidence.Evidence
}

type Monitor struct {
	index    index
	root     string
	reader   source
	engine   *projection.Engine
	previous map[string][]projection.Step
	input    projection.Input
	result   projection.Result
}

func New() *Monitor {
	return &Monitor{reader: evidence.New(), previous: map[string][]projection.Step{}}
}

// Read is called by a single worker. Idle ticks check stamps and query the
// incremental readers, but run no projection and send no UI mutations.
func (m *Monitor) Read(folder string, choice Selection) *Snapshot {
	s := &Snapshot{Selection: choice}
	path, err := filepath.EvalSymlinks(folder)
	if err != nil || !filepath.IsAbs(path) {
		s.Issue = "工作区不可用，请重新选择文件夹。"
		return s
	}
	if m.root != "" && path != m.root {
		*m = *New()
	}
	m.root = path
	project, err := os.OpenRoot(path)
	if err != nil {
		s.Issue = "无法打开工作区。"
		return s
	}
	defer project.Close()
	if !plain(project, ".specrune") {
		s.Issue = "此工作区没有可读取的 .specrune 目录。"
		return s
	}
	spec, err := project.OpenRoot(".specrune")
	if err != nil {
		s.Issue = "无法打开 .specrune 目录。"
		return s
	}
	defer spec.Close()
	s.Catalog = m.index.scan(spec, path)
	defer m.index.prune()
	s.Current, s.Issue = s.Catalog.selectTask(choice)
	if s.Current == nil {
		return s
	}
	for key := range m.previous {
		if s.Find(key) == nil {
			delete(m.previous, key)
		}
	}
	if err := m.refresh(spec, s); err != nil {
		s.Issue = err.Error()
	}
	return s
}

func (m *Monitor) refresh(spec *os.Root, s *Snapshot) error {
	t := s.Current
	rel := filepath.Join("tasks", t.ID)
	dir := filepath.Join(s.Root, ".specrune", rel)
	workflowText, _, _ := m.index.file(spec, "workflow.md", 2<<20)
	input := projection.Input{Root: s.Root, Dir: dir, Ref: ".specrune/tasks/" + t.ID, Title: t.Title, Phase: t.Phase, Status: t.Status, Markdown: string(workflowText),
		Sizes: map[string]int64{}, Previous: m.previous[t.Key], Full: s.Selection.Full}
	if task, err := spec.OpenRoot(rel); err == nil {
		if info, err := task.Stat("."); err == nil && os.SameFile(info, m.index.previous[t.ID].info) {
			input.HasResearch = evidence.HasResearch(task)
		}
		task.Close()
	}
	files := map[string]Artifact{}
	for _, name := range []string{"prd.md", "design.md", "implement.md", "review.md", "implement.jsonl", "check.jsonl"} {
		file := filepath.Join(rel, name)
		info, err := spec.Lstat(file)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		input.Sizes[name] = info.Size()
		const preview = 64 << 10
		body, _, err := m.index.read(spec, file, preview, true)
		if strings.HasSuffix(name, ".jsonl") {
			nonblank := len(bytes.TrimSpace(body)) > 0
			if name == "implement.jsonl" {
				input.HasImplement = nonblank
			} else {
				input.HasCheck = nonblank
			}
			continue
		}
		text := strings.ToValidUTF8(string(body), "�")
		if name == "prd.md" {
			input.PRD = text
		}
		if err != nil {
			text = "文档正在更新。"
		} else if info.Size() > preview {
			text += "\n…（仅预览前 64 KiB）"
		}
		files[name] = Artifact{name, text, info.Size()}
	}
	cursor, at := m.collect(s, &input)
	if m.engine == nil {
		engine, err := projection.New()
		if err != nil {
			return fmt.Errorf("无法加载原版工作流规则。%w", err)
		}
		m.engine = engine
	}
	if !reflect.DeepEqual(input, m.input) {
		result, err := m.engine.Project(input)
		if err != nil {
			return fmt.Errorf("任务画布暂时不可用。%w", err)
		}
		m.input, m.result = input, result
	}
	current, err := spec.Lstat(rel)
	if err != nil || !os.SameFile(current, m.index.previous[t.ID].info) {
		return errors.New("任务目录已变化，正在重新读取。")
	}
	// Commit only after verifying that the original task still exists.
	// Phase hints and file-derived cards must not accumulate as history.
	m.previous[t.Key] = m.result.History
	if m.result.Cursor != "" && (cursor == "" || m.result.CursorAt >= at) {
		cursor, at = m.result.Cursor, m.result.CursorAt
	}
	if cursor != "" && m.result.LatestID != cursor && m.result.LatestAt > at {
		cursor = ""
	}
	s.present(m.result, cursor, files)
	return nil
}

func (m *Monitor) collect(s *Snapshot, in *projection.Input) (string, int64) {
	var cursor string
	var at int64
	t := s.Current
	reused := slices.ContainsFunc(s.Tasks, func(other Task) bool {
		return other.Key != t.Key && filepath.Base(other.ID) == filepath.Base(t.ID)
	})
	var cutoff int64
	if reused || t.Recreated {
		cutoff = t.Birth
	}
	read := func(b Binding) {
		result := m.reader.Read(evidence.Query{
			Root: in.Root, Dir: in.Dir, Ref: cmp.Or(b.Ref, in.Ref),
			Host: b.Host, Session: b.Session, Bound: b.Bound,
			Created: t.Created, Birth: cutoff, ArchiveTitle: t.Title,
			Reused: reused || (t.Recreated && cutoff == 0),
		})
		if result.Source != "" && !slices.Contains(s.Sources, result.Source) {
			s.Sources = append(s.Sources, result.Source)
		}
		if result.Cursor != "" && (cursor == "" || result.Updated > at) {
			cursor, at = result.Cursor, result.Updated
		}
		for _, step := range result.Steps {
			in.Fresh = append(in.Fresh, projection.Step{
				ID: step.ID, Title: step.Title, At: step.At, Via: step.Via, Inferred: step.Inferred, Signal: step.Signal,
			})
		}
		for _, e := range result.Events {
			in.Events = append(in.Events, projection.Event{Session: b.Key, Command: e.Command, At: e.At, Via: e.Via, Tool: e.Tool, Path: e.Path, Skill: e.Skill})
		}
	}
	haveDSH := false
	for _, b := range s.Sessions {
		if b.Task != t.Key || (s.Selection.Session != "" && b.Key != s.Selection.Session) {
			continue
		}
		haveDSH = haveDSH || b.Host == "dsh"
		read(b)
	}
	if !haveDSH && s.Selection.Session == "" {
		// Plugin projections survive the session pointer being cleared.
		read(Binding{Host: "dsh"})
	}
	return cursor, at
}

func (s *Snapshot) present(r projection.Result, cursor string, files map[string]Artifact) {
	t := s.Current
	s.Status = map[string]string{}
	s.Files = map[string]Artifact{}
	s.Conditions = map[workflow.Edge]string{}
	if !t.Archived && t.Phase != "finish" && slices.ContainsFunc(r.Recorded, func(n projection.Step) bool { return n.ID == cursor }) {
		s.Cursor = cursor
	}
	// A document may explain why a step is shown but it does not prove
	// that a client ran it. Only the original rules assign a step ID.
	s.Observed = map[string]int64{}
	for _, step := range r.Evidence {
		s.Status[step.ID] = "inferred"
	}
	for _, step := range r.History {
		if !step.Inferred {
			s.Status[step.ID] = "done"
		}
		if step.At > 0 {
			s.Observed[step.ID] = step.At
		}
	}
	if s.Cursor != "" {
		s.Status[s.Cursor] = "current"
	}
	d := &workflow.Document{ID: t.Key, Name: t.Title}
	for _, node := range r.Nodes {
		kind := workflow.Step
		if node.File != "" {
			kind = workflow.Note
			s.Status[node.ID] = "artifact"
			s.Files[node.ID] = files[node.File]
		} else if s.Status[node.ID] == "" {
			s.Status[node.ID] = "pending"
		}
		d.Nodes = append(d.Nodes, workflow.Node{ID: node.ID, Name: node.Label, Description: node.Description, Prompt: node.Prompt, X: node.X, Y: node.Y, Kind: kind})
	}
	for _, e := range r.Edges {
		edge := workflow.Edge{From: e.From, To: e.To}
		d.Edges = append(d.Edges, edge)
		if e.When != "" {
			s.Conditions[edge] = e.When
		}
	}
	s.Doc = d
}

// Watch serializes scans, replacing queued selections with the latest one.
// An empty request suspends all file access while the page is closed.
type Request struct {
	Folder    string
	Selection Selection
	Serial    uint64
}

func Watch(ctx context.Context, requests <-chan Request, send func(uint64, *Snapshot)) {
	m := New()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var req Request
	var prev *Snapshot
	for {
		select {
		case <-ctx.Done():
			return
		case next, ok := <-requests:
			if !ok {
				return
			}
			req = next
			prev = nil
		case <-tick.C:
		}
		if req.Folder == "" || ctx.Err() != nil {
			continue
		}
		data := m.Read(req.Folder, req.Selection)
		if ctx.Err() == nil && !reflect.DeepEqual(data, prev) {
			prev = data
			send(req.Serial, data)
		}
	}
}
