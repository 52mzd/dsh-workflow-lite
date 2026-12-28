//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
)

type boundSession struct {
	proof       *evidence.ResumeProof
	Host        string `json:"host"`
	Session     string `json:"session"`
	Task        string `json:"task"`
	Generation  string `json:"generation"`
	Title       string `json:"title"`
	Updated     int64  `json:"updated,omitempty"`
	Unavailable string `json:"unavailable,omitempty"`
}

func workspaceGeneration(ws *workspace) string {
	if ws.path == "" || ws.check() != nil {
		return ""
	}
	f, err := os.Open(ws.path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !os.SameFile(info, ws.identity) {
		return ""
	}
	id, _ := evidence.DirectoryIdentity(f)
	return id
}

var (
	errTaskGone      = errors.New("原任务已移动、归档或被替换，请重新选择任务。")
	errBinding       = errors.New("会话的 SpecRune 任务绑定已发生变化，请重新选择会话。")
	errExternal      = errors.New("无法核实这个会话的项目和原任务，请刷新会话列表。")
	errDecomposition = errors.New("请先在 SpecRune 中拆分任务，或通过 specrune task set-decompose 填写不拆分理由。")
	errNestedSession = errors.New("会话的工作目录是项目子目录。请在原客户端继续，或从项目根目录新建会话。")
)

// Identity comes from the active directory, never from a cached task.json or a
// mutable title. A projected archive or a recreated directory cannot inherit it.
func (ws *workspace) relayTask(id, generation string) (follow.Entry, error) {
	entry, _, err := ws.checkedTask(id, generation)
	return entry, err
}

func (ws *workspace) checkedTask(id, generation string) (follow.Entry, int64, error) {
	return ws.readCurrentTask(id, generation, true)
}

// Archive and relay have the same identity requirements. Only a relay
// needs a still-open task and a decomposition decision.
func (ws *workspace) readCurrentTask(id, generation string, forRelay bool) (follow.Entry, int64, error) {
	return ws.readTaskDetails(id, generation, forRelay, nil)
}

type taskMetadata struct {
	Title, Status, Parent string
	Children              []string
	DependsOn             []string `json:"depends_on"`
	Reason                string   `json:"decompose_reason"`
}

func (ws *workspace) readTaskDetails(id, generation string, forRelay bool, metaOut *taskMetadata) (follow.Entry, int64, error) {
	if ws.path == "" || generation == "" || id == "" || strings.HasPrefix(id, ".") || strings.EqualFold(id, "archive") ||
		!filepath.IsLocal(id) || strings.TrimSpace(id) != id || strings.ContainsAny(id, "/\\:") || strings.IndexFunc(id, unicode.IsControl) != -1 {
		return follow.Entry{}, 0, errTaskGone
	}
	if err := ws.check(); err != nil {
		return follow.Entry{}, 0, err
	}
	project, err := os.OpenRoot(ws.path)
	if err != nil {
		return follow.Entry{}, 0, err
	}
	defer project.Close()
	ref := ".specrune/tasks/" + id
	for _, name := range []string{".specrune", ".specrune/tasks", ref} {
		if st, err := project.Lstat(name); err != nil || !st.IsDir() {
			return follow.Entry{}, 0, errTaskGone
		}
	}
	dir, err := project.Open(ref)
	if err != nil {
		return follow.Entry{}, 0, errTaskGone
	}
	defer dir.Close()
	key, birth := evidence.DirectoryIdentity(dir)
	if key != generation {
		return follow.Entry{}, 0, errTaskGone
	}
	meta := ref + "/task.json"
	info, err := project.Lstat(meta)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return follow.Entry{}, 0, errTaskGone
	}
	file, err := project.Open(meta)
	if err != nil {
		return follow.Entry{}, 0, errTaskGone
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(opened, info) {
		return follow.Entry{}, 0, errTaskGone
	}
	var task *taskMetadata
	raw, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil || int64(len(raw)) != info.Size() || json.Unmarshal(raw, &task) != nil || task == nil || (forRelay && (task.Status == "completed" || task.Status == "canceled")) {
		return follow.Entry{}, 0, errors.New("任务文件无效或任务已经结束，请重新选择任务。")
	}
	st, err := dir.Stat()
	current, statErr := project.Lstat(ref)
	if err != nil || statErr != nil || !os.SameFile(st, current) || ws.check() != nil {
		return follow.Entry{}, 0, errTaskGone
	}
	if metaOut != nil {
		*metaOut = *task
	}
	entry := follow.Entry{HasChildren: len(task.Children) > 0, ID: id, Ref: ref, Generation: key, Title: cmp.Or(strings.TrimSpace(task.Title), id), Status: task.Status, Updated: info.ModTime().UnixMilli()}
	// Discovery may identify a task before it is ready to run. Keep the
	// verified identity only for this specific, recoverable launch error.
	if forRelay && len(task.Children) == 0 && strings.TrimSpace(task.Reason) == "" {
		return entry, birth, errDecomposition
	}
	return entry, birth, nil
}

func (ws *workspace) pointer(host, session string) (follow.Binding, error) {
	if err := ws.check(); err != nil {
		return follow.Binding{}, err
	}
	project, err := os.OpenRoot(ws.path)
	if err != nil {
		return follow.Binding{}, err
	}
	defer project.Close()
	return follow.CurrentBinding(project, host, session)
}

// Empty entry means the session must still be unbound. A stale pointer is
// never equivalent to no binding, including when its task has been archived.
func (ws *workspace) verifyBinding(entry follow.Entry, host, session string) error {
	b, err := ws.pointer(host, session)
	if err != nil {
		return err
	}
	if entry.ID == "" && entry.Generation == "" {
		if b.Ref != "" {
			return errBinding
		}
		return ws.check()
	}
	t, _, err := ws.checkedTask(entry.ID, entry.Generation)
	if err != nil {
		return err
	}
	if !matchesTask(ws.path, t, b.Ref) {
		return errBinding
	}
	return nil
}

func matchesTask(root string, t follow.Entry, ref string) bool {
	ref = strings.TrimSuffix(strings.TrimPrefix(strings.ReplaceAll(ref, "\\", "/"), "./"), "/")
	return ref == t.ID || ref == "tasks/"+t.ID || ref == t.Ref ||
		ref == filepath.ToSlash(filepath.Join(root, t.Ref))
}

// A local run has its recorded generation. An external session has no such
// record: require a current, unambiguous pointer and a real matching client
// header. Re-run this check after the client returns its actual session ID.
func (ws *workspace) external(candidate follow.Candidate, r *evidence.Reader, forRelay bool) (boundSession, error) {
	b, err := ws.pointer(candidate.Host, candidate.Session)
	if err != nil {
		return boundSession{}, err
	}
	t, birth, err := ws.readCurrentTask(candidate.Entry.ID, candidate.Entry.Generation, forRelay)
	if err != nil && !errors.Is(err, errDecomposition) {
		return boundSession{}, err
	}
	if !matchesTask(ws.path, t, b.Ref) || b.Seen < birth || b.Bound > 0 && birth >= b.Bound+1000 {
		return boundSession{}, errExternal
	}
	row := boundSession{Host: candidate.Host, Session: candidate.Session, Task: t.ID, Generation: t.Generation, Title: t.Title, Updated: b.Seen}
	if candidate.Host == "opencode" || candidate.Host == "pi" {
		proof, problem := evidence.InspectResume(ws.path, candidate.Host, candidate.Session)
		// SpecRune truncates last_seen_at to whole seconds. Keep any finer
		// precision present in the pointer. Its file mtime can change later.
		bound := b.Bound
		if bound > 0 && bound%1000 == 0 {
			bound += 999
		}
		if !proof.ExistedAt(bound) || problem != nil && !errors.Is(problem, evidence.ErrSessionBusy) {
			return boundSession{}, errExternal
		}
		row.proof = &proof
		row.Updated = max(row.Updated, proof.Updated)
		if err != nil {
			row.Unavailable = err.Error()
		} else if problem != nil {
			row.Unavailable = problem.Error()
		}
		return row, nil
	}
	switch r.SessionLocation(ws.path, candidate.Host, candidate.Session) {
	case evidence.WorkspaceSession:
		if err != nil {
			row.Unavailable = err.Error()
		}
	case evidence.NestedSession:
		row.Unavailable = errNestedSession.Error()
	default:
		return boundSession{}, errExternal
	}
	return row, nil
}

func (ws *workspace) boundSessions() ([]boundSession, error) {
	out := []boundSession{}
	if ws.path == "" {
		return out, nil
	}
	if err := ws.check(); err != nil {
		return nil, err
	}
	candidates, err := follow.BindingCandidates(ws.path)
	if err != nil {
		return nil, err
	}
	reader := evidence.New()
	for _, c := range candidates {
		if row, err := ws.external(c, reader, true); err == nil {
			out = append(out, row)
		}
	}
	return out, ws.check()
}

func (ws *workspace) verifyExternal(entry follow.Entry, host, session string) error {
	_, err := ws.checkExternal(entry, host, session)
	return err
}

func (ws *workspace) checkExternal(entry follow.Entry, host, session string) (*evidence.ResumeProof, error) {
	if ws.path == "" || ws.check() != nil {
		return nil, errExternal
	}
	candidates, err := follow.BindingCandidates(ws.path)
	if err != nil {
		return nil, err
	}
	for _, c := range candidates {
		if c.Host == host && c.Session == session && c.Entry.ID == entry.ID && c.Entry.Generation == entry.Generation {
			row, err := ws.external(c, evidence.New(), true)
			if err != nil {
				return nil, err
			}
			if row.Unavailable != "" {
				return nil, errors.New(row.Unavailable)
			}
			return row.proof, ws.verifyBinding(entry, host, session)
		}
	}
	return nil, errExternal
}
