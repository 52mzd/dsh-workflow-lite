//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Only the fields needed for identity, validation and step recovery. A node
// displayed as a phase fallback is not proof that the user performed a step.
type projection struct {
	cachedHistory                 *ProjectionHistory
	Task                          struct{ RepoRoot, TaskRef, TaskDir, Title string }
	Generation                    *string
	Session, SavedAt, CurrentStep string
	Steps                         []Step
	Document                      struct{ Nodes, Edges []json.RawMessage }
	Cursor                        struct{ Seq, Time *int64 }
}

type cachedProjection struct {
	stamp os.FileInfo
	data  *projection
}

var stepID = regexp.MustCompile(`^\d+\.\d+$`)

func reference(root, ref string) string {
	if filepath.IsAbs(ref) {
		rel, err := filepath.Rel(root, ref)
		if err != nil {
			return ""
		}
		ref = rel
	}
	ref = strings.ReplaceAll(ref, `\`, "/")
	if !strings.Contains(ref, "/") {
		return ".specrune/tasks/" + ref
	}
	if strings.HasPrefix(ref, "tasks/") {
		return ".specrune/" + ref
	}
	return ref
}

// src/sources/specrune/cache.ts hashes JSON.stringify([realpath, taskRef]).
func slug(root, ref string, generation ...string) string {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(append([]string{root, ref}, generation...))
	return fmt.Sprintf("%x", sha256.Sum256(bytes.TrimSuffix(b.Bytes(), []byte{'\n'})))
}

// ProjectionKey matches a desktop graph/load sourceKey for the canonical
// workspace, catalog reference and physical task generation.
func ProjectionKey(root, ref, generation string) string {
	return slug(root, ref, generation)
}

// The directory's identity follows a task through an archive move. A
// projection with generation is only valid for that exact physical directory,
// even when an unrelated task has since claimed its old path.
func generation(q Query, ref string) (string, int64) {
	project, err := os.OpenRoot(q.Root)
	if err != nil {
		return "", 0
	}
	defer project.Close()
	dir, err := project.Open(filepath.FromSlash(ref))
	if err != nil {
		return "", 0
	}
	defer dir.Close()
	return DirectoryIdentity(dir)
}

// The file name identifies a candidate, not its owner. In particular the
// original plugin wrote <task>.json both before and after archiving a task.
func projectionKeys(root, ref, id string) []string {
	rel := strings.TrimPrefix(ref, ".specrune/tasks/")
	archive := strings.HasPrefix(rel, "archive/")
	active := ".specrune/tasks/" + taskName(ref)
	var keys []string
	if id != "" {
		keys = append(keys, ProjectionKey(root, ref, id))
		if archive {
			keys = append(keys, ProjectionKey(root, active, id))
		}
	}
	keys = append(keys, slug(root, ref), strings.Trim(strings.ReplaceAll(rel, "/", "-"), "-"))
	if archive {
		keys = append(keys, slug(root, active), taskName(ref))
	}
	return keys
}

// Restoring a checkout can give a whole archive a later directory birth
// time than its DSH history. Only for an unambiguous archive may the task's
// own creation date and matching identity take precedence. Never relax a
// guard for a live path or an observed replacement.
func legacyOwner(q Query, p *projection, ref, stored string, birth int64) bool {
	archive := strings.HasPrefix(ref, ".specrune/tasks/archive/")
	if q.Reused && (!archive || stored != ref) {
		return false
	}
	created := max(q.Created, q.Birth, birth)
	if created == 0 {
		return true
	}
	saved, err := time.Parse(time.RFC3339Nano, p.SavedAt)
	if err != nil || saved.UnixMilli() < max(q.Created, q.Birth) {
		return false
	}
	if saved.UnixMilli() >= created {
		return true
	}
	if !archive || q.Reused || q.Birth != 0 || q.Created == 0 || q.ArchiveTitle == "" ||
		strings.TrimSpace(p.Task.Title) != q.ArchiveTitle {
		return false
	}
	// The legacy taskDir is descriptive only. It can refer to the old,
	// no-longer-existing active directory; do not open it.
	return p.Task.TaskDir == "" || (filepath.IsAbs(p.Task.TaskDir) &&
		(filepath.Clean(p.Task.TaskDir) == filepath.Join(p.Task.RepoRoot, stored) ||
			filepath.Clean(p.Task.TaskDir) == filepath.Join(p.Task.RepoRoot, ref)))
}

func (r *Reader) projection(root *os.Root, q Query) Evidence {
	ref := reference(q.Root, q.Dir)
	if !strings.HasPrefix(ref, ".specrune/tasks/") || !filepath.IsLocal(filepath.FromSlash(ref)) {
		return Evidence{}
	}
	id, birth := generation(q, ref)
	active := ".specrune/tasks/" + taskName(ref)
	var beforeArchive *projection
	for _, key := range projectionKeys(q.Root, ref, id) {
		data := r.readProjection(root, key)
		if data == nil || !filepath.IsAbs(data.Task.RepoRoot) || canonical(data.Task.RepoRoot) != q.Root {
			continue
		}
		stored := reference(data.Task.RepoRoot, data.Task.TaskRef)
		if stored != ref && (stored != active || !strings.HasPrefix(ref, ".specrune/tasks/archive/")) {
			continue
		}
		if q.Session != "" && (data.Session != "" || q.MatchProjectionSession) &&
			strings.TrimPrefix(q.Session, "session-") != strings.TrimPrefix(data.Session, "session-") {
			continue
		}
		if data.Generation != nil {
			if id != "" && *data.Generation == id {
				return data.evidence()
			}
			continue
		}
		if !legacyOwner(q, data, ref, stored, birth) {
			continue
		}
		if stored == ref {
			return data.evidence()
		}
		if beforeArchive == nil {
			beforeArchive = data
		}
	}
	if beforeArchive != nil {
		if _, err := os.Lstat(filepath.Join(q.Root, active)); os.IsNotExist(err) {
			return beforeArchive.evidence()
		}
	}
	return Evidence{}
}

func (p *projection) evidence() Evidence {
	out := Evidence{Source: "DSH 插件投影", Projection: p.history()}
	for _, step := range p.Steps {
		if !stepID.MatchString(step.ID) {
			continue
		}
		// A legacy phase fallback may be serialized with only id + title.
		// Preserve the absence of evidence for the shared projection rules.
		if step.Via != "subagent" && (step.Via != "" || step.At > 0 || step.Inferred || p.CurrentStep == step.ID) {
			step.Via = "main"
		}
		out.Steps = append(out.Steps, step)
		out.Updated = max(out.Updated, step.At)
		if p.CurrentStep == step.ID {
			out.Cursor = step.ID
		}
	}
	if out.Cursor != "" {
		out.Updated = max(out.Updated, *p.Cursor.Time)
	}
	return out
}

func (r *Reader) readProjection(root *os.Root, key string) *projection {
	path := filepath.Join("workflow-lite", "projections", key+".json")
	info, err := root.Lstat(path)
	const limit = 8 << 20
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil
	}
	if cached := r.projections[key]; unchanged(info, cached.stamp) {
		return cached.data
	}
	f, err := root.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != info.Size() {
		return nil
	}
	p := new(projection)
	if json.Unmarshal(data, p) != nil || p.Document.Nodes == nil || p.Document.Edges == nil || p.Steps == nil ||
		p.Cursor.Seq == nil || p.Cursor.Time == nil {
		return nil
	}
	// Discard the raw graph even if its owner turns out to be a different
	// project with a matching legacy file name.
	p.history()
	if len(r.projections) >= 64 {
		clear(r.projections)
	}
	r.projections[key] = cachedProjection{info, p}
	return p
}
