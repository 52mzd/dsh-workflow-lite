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
)

// A candidate is for discovery only. The caller must check the live pointer
// and the client's session metadata again before beginning an external turn.
type Candidate struct {
	Entry         Entry
	Host, Session string
}

func BindingCandidates(folder string) ([]Candidate, error) {
	// A manual candidate still needs its own resume proof and confirmation.
	nav, err := NewFeed().historyCatalog(context.Background(), folder)
	if err != nil {
		return nil, err
	}
	var rows []Candidate
	for _, b := range nav.bindings {
		t := nav.tasks[b.index]
		// No prior run has recorded the original generation of an external
		// session. A reused slug with a same-name archive is ambiguous.
		if t.Archived || t.Status == "completed" || nav.count[t.ID] != 1 {
			continue
		}
		rows = append(rows, Candidate{nav.entries[b.index], b.binding.Host, b.binding.Session})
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
