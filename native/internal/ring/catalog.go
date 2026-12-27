//go:build windows || (darwin && !ios) || (linux && !android)

// Package ring serves read-only task previews to the NSGo studio window.
// Its identifiers select previously observed objects, never filesystem paths.
package ring

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Scope is captured by the window. Neither the workspace nor the live client
// keys are accepted from the renderer.
type Scope struct {
	Current  string
	Recent   []string
	Identity os.FileInfo
	Active   func(context.Context) []Target
	// LiveAllowed applies today's monitor preferences to previously observed
	// activity. History permission alone never grants live selection.
	LiveAllowed func(path string, local bool) bool
	// History reconciles already observed roots with the current grants.
	// Unless a fresh live scan follows, it returns the remaining live-only roots.
	History func(ctx context.Context, observed, history map[string]os.FileInfo, live bool) map[string]os.FileInfo
	Managed func(string, follow.Entry, []upstream.Session) ([]upstream.Session, error)
	Monitor *MonitorFeed // native event cursor only, never a permission

	boundOnly bool // an auto-discovered monitor row cannot borrow studio history access
}

type Target struct {
	Path, Generation, Host string
	Sessions               []string
	Activity               string
	Turns                  evidence.NativeTurns
}

type directory struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Current bool   `json:"current"`
}

type clients []string

func receiptHost(host string) bool {
	return host == "pi" || host == "opencode"
}

func (c *clients) add(host string) {
	if client.SupportsRelay(host) && !slices.Contains(*c, host) {
		*c = append(*c, host)
		slices.Sort(*c)
	}
}

type card struct {
	ID       string  `json:"id"`
	Root     string  `json:"root"`
	Name     string  `json:"name"`
	Title    string  `json:"title"`
	Status   string  `json:"status"`
	Hosts    clients `json:"hosts"`
	Live     bool    `json:"live"`
	Archived bool    `json:"archived"`
	Updated  int64   `json:"updated"`
}

type liveList struct {
	Items   []card     `json:"items"`
	Chats   []liveChat `json:"chats"`
	Checked int64      `json:"checked"`
	Ready   bool       `json:"ready"`
}

// An ongoing conversation is visible before task start and after unbinding.
// Its display ID is never registered as a project or task capability.
type liveChat struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Hosts    clients `json:"hosts"`
	Activity string  `json:"activity"`
}

type liveSources struct {
	tasks map[string]source
	chats []liveChat
}

type project struct {
	directory
	identity os.FileInfo
	feed     *follow.Feed
	headers  map[string]recordRef
	listed   bool // included in the last complete project directory
}

type source struct {
	card
	project   *project
	entry     follow.Entry
	sessions  []string             // exact temporary grant
	owners    []liveOwner          // exact contributors, independent of the root grant
	turns     evidence.NativeTurns // independent activity, including unbound clients
	temporary bool
}

type liveOwner struct {
	follow.ObservedBinding
	turn *evidence.NativeTurn
}

func sameTask(base *os.Root, e follow.Entry) bool {
	dir := documentTask(base, e.ID, e.Generation)
	if dir == nil {
		return false
	}
	dir.Close()
	return true
}

// Receipt bindings already require a current heartbeat and the original
// run. A native turn can outlive its binding, and a pointer can outlive
// its turn. Recheck both after reading history or projecting a task.
func (o liveOwner) current(ctx context.Context, p *project, generation string) bool {
	if receiptHost(o.Host) {
		return true
	}
	return o.turn != nil && o.turn.Current(ctx, p.Path, time.Now()) &&
		p.feed.NativeBindingCurrent(p.Path, generation, o.ObservedBinding)
}

func opaque(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:12])
}

func makeSource(p *project, e follow.Entry) source {
	return source{project: p, entry: e, card: card{ID: opaque(p.Path, e.Generation), Root: p.ID, Name: p.Name, Title: strings.ReplaceAll(e.Title, p.Path, "."), Status: e.Status, Archived: e.Archived, Updated: e.Updated, Hosts: []string{}}}
}

func (s *source) include(owner liveOwner) {
	s.Live = true
	s.Hosts.add(owner.Host)
	s.owners = append(s.owners, owner)
	if s.temporary {
		s.sessions = append(s.sessions, owner.Key)
	}
}

// A registered read can narrow the last live selection, never expand it.
// A managed job is independently selected by generation and has no key.
func (s *source) retainLive(prev source, current func(liveOwner) bool) {
	if prev.project != s.project || prev.temporary || !prev.Live || s.Archived || s.Status == "completed" {
		return
	}
	for _, owner := range prev.owners {
		if current(owner) {
			s.include(owner)
			s.turns = prev.turns
		}
	}
}

func (db *Service) authorized(scope Scope, p *project) bool {
	return db.pathAuthorized(scope, p.Path, p.identity)
}

func (db *Service) pathAuthorized(scope Scope, path string, info os.FileInfo) bool {
	if path == scope.Current {
		return scope.Identity != nil && os.SameFile(info, scope.Identity)
	}
	return slices.Contains(scope.Recent, path) || db.registry.CheckListed(path) == nil
}

// An explicit denial can precede the next directory refresh. Drop that
// historical observation immediately, while independent live grants survive.
func (db *Service) historyAllowed(ctx context.Context, scope Scope, p *project) bool {
	if db.authorized(scope, p) {
		return true
	}
	if ctx.Err() == nil {
		p.listed = false
		db.refreshHistory(ctx, scope, false)
	}
	return false
}

func (db *Service) register(path string) *project {
	if !filepath.IsAbs(path) {
		return nil
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return nil
	}
	info, err := projects.DirectoryInfo(path)
	if err != nil {
		return nil
	}
	id := opaque(path)
	if p := db.projects[id]; p != nil && os.SameFile(p.identity, info) {
		return p
	}
	p := &project{directory: directory{ID: id, Name: filepath.Base(path), Path: path}, identity: info, feed: follow.NewObservedFeed(db.receipts)}
	db.projects[id] = p
	return p
}

func (db *Service) roots(ctx context.Context, scope Scope) ([]directory, error) {
	folders, err := db.registry.List()
	if err != nil {
		return nil, missing
	}
	for _, p := range db.projects {
		p.listed = false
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
		p.listed = true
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
	for id, s := range db.known {
		if !s.temporary && !s.project.listed {
			delete(db.known, id)
			delete(db.cache, id)
		}
	}
	db.pruneProjects()
	db.refreshHistory(ctx, scope, false)
	return out, nil
}

// Discovery visits every talking directory, including ordinary chats and
// disabled workspaces. Retain feeds only for listed projects and issued task
// IDs. Run after a complete inventory, never while revalidating one reader.
func (db *Service) pruneProjects() {
	retained := make(map[*project]bool)
	for id, s := range db.known {
		if db.projects[s.project.ID] != s.project {
			delete(db.known, id)
			delete(db.cache, id)
			continue
		}
		retained[s.project] = true
	}
	for id, p := range db.projects {
		if !p.listed && !retained[p] {
			delete(db.projects, id)
		}
	}
}

func (db *Service) list(ctx context.Context, scope Scope, root string) ([]card, error) {
	p := db.projects[root]
	if p == nil || !db.historyAllowed(ctx, scope, p) {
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
	entries, bindings, err := p.feed.EntriesWithBindings(ctx, p.Path)
	if err != nil {
		return nil, missing
	}
	records := p.sessionRecords(ctx, base, entries)
	if !db.confirmHistory(ctx, scope, p, base, entries, bindings) {
		return nil, missing
	}
	out := make([]card, 0, len(entries))
	for id, s := range db.known {
		if s.Root == root && !s.Live {
			delete(db.known, id)
		}
	}
	for _, entry := range entries {
		s := makeSource(p, entry)
		if prev, ok := db.known[s.ID]; ok {
			// The inventory checked the turns and pointers together. Do not
			// sample individual owners again while assembling the rows.
			s.retainLive(prev, func(owner liveOwner) bool {
				return slices.Contains(bindings[entry.Generation], owner.ObservedBinding)
			})
			if !s.Live || prev.entry.ReceiptSource != entry.ReceiptSource {
				delete(db.cache, s.ID)
			}
		}
		s.Hosts.add(entry.Host)
		for key := range records[entry.ID] {
			host, _, _ := strings.Cut(key, "_")
			s.Hosts.add(host)
		}
		db.known[s.ID] = s
		out = append(out, s.card)
	}
	if !db.historyAllowed(ctx, scope, p) || !p.same(base) || ctx.Err() != nil {
		return nil, missing
	}
	slices.SortStableFunc(out, func(a, b card) int { return cmp.Compare(b.Updated, a.Updated) })
	return out, nil
}

func (db *Service) activeProjects(ctx context.Context, scope Scope, only string) []liveProject {
	var pending []liveProject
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
		guide, _ := openDocument(base, "workflow.md")
		if guide != nil {
			guide.Close()
		} else if temporary {
			base.Close()
			continue
		}
		base.Close()
		found := liveProject{
			project: p, temporary: temporary, allowChats: only == "" && guide != nil,
			activity: t.Activity, turns: maps.Clone(t.Turns),
		}
		if scope.LiveAllowed == nil {
			// An external activity provider can supply a live selection
			// without local cursors. History cannot prolong it.
			if found.turns == nil {
				found.turns = make(evidence.NativeTurns)
			}
			for _, key := range t.Sessions {
				host, _, _ := strings.Cut(key, "_")
				if !receiptHost(host) {
					found.turns[key] = t.Turns[key]
				}
			}
		}
		if len(t.Sessions) > 0 || !temporary && t.Generation != "" {
			sessions := t.Sessions
			if sessions == nil {
				// An empty filter excludes unrelated clients for a managed job.
				sessions = []string{}
			}
			entries, bindings, _ := p.feed.EntriesWithBindings(ctx, p.Path, sessions...)
			for _, e := range entries {
				if !temporary && e.Generation == t.Generation && !e.Archived && e.Status != "completed" {
					bindings[e.Generation] = append(bindings[e.Generation], follow.ObservedBinding{Host: t.Host})
				}
				if len(bindings[e.Generation]) > 0 {
					found.entries = append(found.entries, e)
				}
			}
			found.owners = bindings
		}
		pending = append(pending, found)
	}
	db.confirmInventory(ctx, scope, pending)
	return pending
}

// Rejoin active session keys to current bindings. Keep the conversation
// summary separate so an operation label can never grant access to a task.
func (db *Service) active(ctx context.Context, scope Scope, only string) liveSources {
	out := liveSources{tasks: map[string]source{}, chats: []liveChat{}}
	if scope.Active == nil {
		return out
	}
	grouped := map[string]source{}
	for _, t := range db.activeProjects(ctx, scope, only) {
		p := t.project
		if p == nil {
			continue
		}
		hasTask := false
		for _, entry := range t.entries {
			owners := t.owners[entry.Generation]
			if len(owners) == 0 {
				continue
			}
			s := makeSource(p, entry)
			if prev, ok := grouped[s.ID]; ok {
				s = prev
			}
			s.temporary = t.temporary
			s.turns = t.turns
			for _, binding := range owners {
				owner := liveOwner{ObservedBinding: binding}
				if !receiptHost(binding.Host) {
					owner.turn = t.turns[binding.Key]
				}
				s.include(owner)
			}
			hasTask = true
			grouped[s.ID] = s
		}
		if !hasTask && t.allowChats && len(t.turns) > 0 {
			if chat := t.conversation(); len(chat.Hosts) > 0 {
				out.chats = append(out.chats, chat)
			}
		}
	}
	// A registered task keeps its history ID across polling and archiving.
	// A temporary reader must be replaced when the grant or any of its
	// active bindings change. Group first so scan order cannot rotate an ID.
	for _, s := range grouped {
		if s.temporary {
			slices.Sort(s.sessions)
			s.sessions = slices.Compact(s.sessions)
			s.Root = opaque("temporary", s.Root)
			s.ID = opaque("temporary", s.ID, strings.Join(s.sessions, "\x00"), s.entry.ReceiptSource)
		}
		out.tasks[s.ID] = s
	}
	return out
}

func (db *Service) live(ctx context.Context, scope Scope) liveList {
	live := db.active(ctx, scope, "")
	current := live.tasks
	out := liveList{Ready: true, Items: []card{}, Chats: live.chats, Checked: time.Now().UnixMilli()}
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
			if next, ok := current[id]; s.entry.ReceiptSource != "" && (!ok || next.entry.ReceiptSource != s.entry.ReceiptSource) {
				delete(db.cache, id)
				s.Hosts = slices.DeleteFunc(slices.Clone(s.Hosts), receiptHost)
			}
			s.Live = false
			s.owners = nil
			s.turns = nil
			db.known[id] = s
		}
	}
	for id, s := range current {
		db.known[id] = s
		out.Items = append(out.Items, s.card)
	}
	db.pruneProjects()
	slices.SortFunc(out.Items, func(a, b card) int { return strings.Compare(a.ID, b.ID) })
	return out
}
