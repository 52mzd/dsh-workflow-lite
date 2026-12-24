//go:build windows || (darwin && !ios) || (linux && !android)

// Package ring serves read-only task previews to the NSGo studio window.
// Its identifiers select previously observed objects, never filesystem paths.
package ring

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Scope is captured by the window. Neither the workspace nor the live client
// keys are accepted from the renderer.
type Scope struct {
	Current  string
	Recent   []string
	Identity os.FileInfo
	Active   func(context.Context) []Target
	Managed  func(string, follow.Entry, []upstream.Session) ([]upstream.Session, error)

	Monitor   *MonitorFeed // native event cursor only, never a permission
	boundOnly bool         // an auto-discovered monitor row cannot borrow studio history access
}

type Target struct {
	Path, Generation, Host string
	Sessions               []string
}

type directory struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Current bool   `json:"current"`
}

type card struct {
	ID       string   `json:"id"`
	Root     string   `json:"root"`
	Name     string   `json:"name"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Hosts    []string `json:"hosts"`
	Live     bool     `json:"live"`
	Archived bool     `json:"archived"`
	Updated  int64    `json:"updated"`
}

type liveList struct {
	Items   []card `json:"items"`
	Checked int64  `json:"checked"`
	Ready   bool   `json:"ready"`
}

type project struct {
	directory
	identity os.FileInfo
	feed     *follow.Feed
	headers  map[string]recordRef
}

type source struct {
	card
	project   *project
	entry     follow.Entry
	sessions  []string
	temporary bool
}

func opaque(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:12])
}

func makeSource(p *project, e follow.Entry) source {
	return source{project: p, entry: e, card: card{ID: opaque(p.Path, e.Generation), Root: p.ID, Name: p.Name, Title: strings.ReplaceAll(e.Title, p.Path, "."), Status: e.Status, Archived: e.Archived, Updated: e.Updated, Hosts: []string{}}}
}

func (c *card) addHost(h string) {
	if (h == "codex" || h == "dsh") && !slices.Contains(c.Hosts, h) {
		c.Hosts = append(c.Hosts, h)
		slices.Sort(c.Hosts)
	}
}

func (db *Service) authorized(scope Scope, p *project) bool {
	if p.Path == scope.Current {
		return scope.Identity != nil && os.SameFile(p.identity, scope.Identity)
	}
	return slices.Contains(scope.Recent, p.Path) || db.registry.CheckListed(p.Path) == nil
}

func (db *Service) register(path string) *project {
	if !filepath.IsAbs(path) {
		return nil
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return nil
	}
	id := opaque(path)
	if p := db.projects[id]; p != nil && os.SameFile(p.identity, info) {
		return p
	}
	p := &project{directory: directory{ID: id, Name: filepath.Base(path), Path: path}, identity: info, feed: follow.NewFeed()}
	db.projects[id] = p
	return p
}

func (db *Service) roots(scope Scope) ([]directory, error) {
	folders, err := db.registry.List()
	if err != nil {
		return nil, missing
	}
	out := []directory{}
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		p := db.register(path)
		// Match projectIndex: recent projects followed by scanned projects.
		// The registry listed these paths, but reading a row must still pass
		// CheckListed. Avoid reloading the full registry once per option.
		if p == nil || path == scope.Current && !db.authorized(scope, p) {
			return
		}
		row := p.directory
		row.Current = path == scope.Current
		out = append(out, row)
	}
	add(scope.Current)
	for _, path := range scope.Recent {
		add(path)
	}
	for _, f := range folders {
		for _, path := range f.Projects {
			add(path)
		}
	}
	return out, nil
}

func (db *Service) list(ctx context.Context, scope Scope, root string) ([]card, error) {
	p := db.projects[root]
	if p == nil || !db.authorized(scope, p) {
		return nil, missing
	}
	base := p.open()
	if base == nil {
		// Manually selected projects can be empty.
		if _, err := os.Lstat(filepath.Join(p.Path, ".specrune")); os.IsNotExist(err) {
			return []card{}, nil
		}
		return nil, missing
	}
	defer base.Close()
	entries, err := p.feed.Entries(p.Path)
	if err != nil {
		return nil, missing
	}
	records := p.sessionRecords(ctx, base, entries)
	out := make([]card, 0, len(entries))
	for id, s := range db.known {
		if s.Root == root && !s.Live {
			delete(db.known, id)
		}
	}
	for _, entry := range entries {
		s := makeSource(p, entry)
		if prev, ok := db.known[s.ID]; ok && prev.Live && !entry.Archived && entry.Status != "completed" {
			s.Live = true
			s.Hosts = slices.Clone(prev.Hosts)
		}
		s.addHost(entry.Host)
		for key := range records[entry.ID] {
			host, _, _ := strings.Cut(key, "_")
			s.addHost(host)
		}
		db.known[s.ID] = s
		out = append(out, s.card)
	}
	if !db.authorized(scope, p) || !p.same(base) || ctx.Err() != nil {
		return nil, missing
	}
	slices.SortStableFunc(out, func(a, b card) int { return cmp.Compare(b.Updated, a.Updated) })
	return out, nil
}

// An activity scan supplies only keys. Rejoin those keys to current bindings,
// including all concurrently active tasks within a project.
func (db *Service) active(ctx context.Context, scope Scope, only string) map[string]source {
	out := map[string]source{}
	if scope.Active == nil {
		return out
	}
	grouped := map[string]source{}
	for _, t := range scope.Active(ctx) {
		if ctx.Err() != nil || only != "" && only != t.Path {
			continue
		}
		p := db.register(t.Path)
		if p == nil {
			continue
		}
		base := p.open()
		if base == nil {
			continue
		}
		temporary := scope.boundOnly || !db.authorized(scope, p)
		if temporary {
			guide, _ := openDocument(base, "workflow.md")
			if guide == nil {
				base.Close()
				continue
			}
			guide.Close()
		}
		include := func(e follow.Entry, key, host string) {
			s := makeSource(p, e)
			if prev, ok := grouped[s.ID]; ok {
				s = prev
			}
			s.Live, s.temporary = true, temporary
			if key != "" {
				s.sessions = append(s.sessions, key)
			}
			s.addHost(host)
			grouped[s.ID] = s
		}
		for key, e := range p.feed.LiveBindings(p.Path, t.Sessions) {
			host, _, _ := strings.Cut(key, "_")
			include(e, key, host)
		}
		if !temporary && t.Generation != "" {
			entries, _ := p.feed.Entries(p.Path)
			for _, e := range entries {
				if e.Generation == t.Generation && !e.Archived && e.Status != "completed" {
					include(e, "", t.Host)
				}
			}
		}
		base.Close()
	}
	// A registered task keeps its history ID across polling and archiving.
	// A temporary reader must be replaced when the grant or any of its
	// active bindings change. Group first so scan order cannot rotate an ID.
	for _, s := range grouped {
		if s.temporary {
			slices.Sort(s.sessions)
			s.sessions = slices.Compact(s.sessions)
			s.Root = opaque("temporary", s.Root)
			s.ID = opaque("temporary", s.ID, strings.Join(s.sessions, "\x00"))
		}
		out[s.ID] = s
	}
	return out
}

func (db *Service) live(ctx context.Context, scope Scope) liveList {
	current := db.active(ctx, scope, "")
	out := liveList{Ready: true, Items: []card{}, Checked: time.Now().UnixMilli()}
	temporary := map[string]bool{}
	for _, s := range current {
		if s.temporary {
			temporary[s.project.ID] = true
			s.project.headers = nil
		}
	}
	for id, s := range db.known {
		if s.temporary || temporary[s.project.ID] {
			delete(db.known, id)
			if _, ok := current[id]; !ok {
				delete(db.cache, id)
			}
		} else if s.Live {
			s.Live = false
			db.known[id] = s
		}
	}
	for id, s := range current {
		db.known[id] = s
		out.Items = append(out.Items, s.card)
	}
	slices.SortFunc(out.Items, func(a, b card) int { return strings.Compare(a.ID, b.ID) })
	return out
}
