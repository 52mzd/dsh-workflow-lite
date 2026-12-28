//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

// A candidate is for discovery only. The caller must check the live pointer
// and the client's session metadata again before beginning an external turn.
type Candidate struct {
	Entry         Entry
	Host, Session string
}

func BindingCandidates(folder string) ([]Candidate, error) {
	return bindingCandidates(context.Background(), folder, func(e Entry) bool { return e.Status != "completed" })
}

// GoalBindingCandidates can observe the original binding after finish, until
// archive. These choices do not qualify a session for relay or live preview.
func GoalBindingCandidates(ctx context.Context, folder string, task Entry) ([]Candidate, error) {
	return bindingCandidates(ctx, folder, func(e Entry) bool {
		return e.ID == task.ID && e.Generation == task.Generation && e.Status == task.Status
	})
}

func bindingCandidates(ctx context.Context, folder string, accept func(Entry) bool) ([]Candidate, error) {
	nav, err := NewFeed().historyCatalog(ctx, folder)
	if err != nil {
		return nil, err
	}
	var rows []Candidate
	for _, b := range nav.bindings {
		t := nav.entries[b.index]
		// No prior run has recorded the original generation of an external
		// session. A reused slug with a same-name archive is ambiguous.
		if t.Archived || nav.count[t.ID] != 1 || !accept(t) {
			continue
		}
		rows = append(rows, Candidate{t, b.binding.Host, b.binding.Session})
	}
	return rows, nil
}

type sessionPointer struct {
	Task     string `json:"current_task"`
	Seen     string `json:"last_seen_at"`
	Platform string `json:"platform"`
}

// Older CLIs wrote "session" or omitted the platform. An explicit
// conflicting platform must not associate a native store with this task.
func readPointer(data []byte, host string) *sessionPointer {
	var p *sessionPointer
	if json.Unmarshal(data, &p) != nil || p == nil {
		return nil
	}
	if (host == "opencode" || host == "pi") && p.Platform != "" && p.Platform != "session" && p.Platform != host {
		return nil
	}
	return p
}

// Match SpecRune's SanitizeKey, rejecting lossy substitutions or truncation
// for control. DSH clients return either the full session ID or the bare ID.
func SessionKey(host, session string) (string, error) {
	id := session
	if host == "dsh" {
		id = strings.TrimPrefix(session, "session-")
	}
	key := host + "_" + id
	if !client.SupportsRelay(host) || !keySuffix.MatchString(id) || len(key) > 160 {
		return "", errors.New("无效的客户端会话标识。")
	}
	return key, nil
}

// GoalBinding also checks the physical task and the binding generation.
// Rebinding the same session to the same slug must invalidate an old preview.
// This identifies the owner only. It proves neither activity nor consent.
func GoalBinding(project *os.Root, host, session string, task Entry) (key, version string) {
	key, err := ObservedKey(host, session)
	if err != nil || !plain(project, ".specrune") || task.Generation == "" {
		return "", ""
	}
	spec, err := project.OpenRoot(".specrune")
	if err != nil {
		return "", ""
	}
	defer spec.Close()
	if !plain(spec, ".runtime") || !plain(spec, receiptSessions) || !plain(spec, "tasks") {
		return "", ""
	}
	data, stamp := readPrivateFile(spec, filepath.Join(receiptSessions, key+".json"), 64<<10)
	var p receiptPointer
	if stamp.info == nil || json.Unmarshal(data, &p) != nil || p.Host != host || p.Owner != evidence.WorkflowHash(key) ||
		p.Ref != task.Ref || p.Identity == "" || !receiptID.MatchString(p.Binding) || pointerTask(spec, p, false) != task.Generation ||
		!currentReceiptRoot(project, spec, project.Name()) {
		return "", ""
	}
	return key, p.Binding
}

// CurrentBinding never resolves taskRef as a filesystem path. An absent
// primary may fall back to a legacy DSH key, a malformed primary must not.
// For control, unreadable files and links must not look like an unbound ID.
func CurrentBinding(project *os.Root, host, session string) (Binding, error) {
	key, err := SessionKey(host, session)
	if err != nil {
		return Binding{}, err
	}
	b := Binding{Key: key, Host: host, Session: session}
	for _, dir := range []string{".specrune", ".specrune/.runtime", ".specrune/.runtime/sessions"} {
		st, err := project.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			return b, nil
		}
		if err != nil || !st.IsDir() {
			return Binding{}, errors.New("SpecRune 会话目录不可用或包含链接。")
		}
	}
	keys := []string{key}
	if host == "dsh" {
		keys = append(keys, "dsh_session-"+strings.TrimPrefix(key, "dsh_"))
	}
	idx := index{seen: map[string]bool{}, files: map[string]cachedFile{}}
	for _, k := range keys {
		path := filepath.Join(".specrune", ".runtime", "sessions", k+".json")
		raw, stamp, err := idx.file(project, path, 64<<10)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		p := readPointer(raw, host)
		if err != nil || p == nil {
			return Binding{}, errors.New("无法核实 SpecRune 的当前会话绑定。")
		}
		b.Ref, b.Seen, b.Bound = strings.TrimSpace(p.Task), stamp, millis(p.Seen)
		break
	}
	return b, nil
}
