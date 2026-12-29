//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

type mockHost struct {
	requests     []upstream.Request
	result       json.RawMessage
	beforeReturn func()
}

func (h *mockHost) Call(_ context.Context, req upstream.Request) (json.RawMessage, error) {
	h.requests = append(h.requests, req)
	if h.beforeReturn != nil {
		h.beforeReturn()
	}
	if h.result == nil {
		return nil, fmt.Errorf("private failure at %s", req.Root)
	}
	return h.result, nil
}

func tempDir(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func fixture(t *testing.T, h host) (*Service, Scope) {
	t.Helper()
	for _, key := range []string{"HOME", "DSH_HOME", "CODEX_HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, tempDir(t))
	}
	return New(h, projects.New(tempDir(t))), Scope{}
}

func documentFixture(t *testing.T, db *Service, scope *Scope) (string, card) {
	t.Helper()
	scope.Current = tempDir(t)
	scope.Identity, _ = os.Stat(scope.Current)
	dir := filepath.Join(scope.Current, ".specrune")
	putDocument(t, dir, "workflow.md", "#### 1.4 激活\n#### 2.1 实现\n#### 2.2 审查\n#### 2.3 修复\n")
	putDocument(t, dir, docTask+"/task.json", `{"title":"Fixture","status":"in_progress"}`)
	roots := read[[]directory](t, db, *scope, request{Route: "roots"})
	if len(roots) != 1 || roots[0].Path != scope.Current || !roots[0].Current {
		t.Fatal(roots)
	}
	items := read[[]card](t, db, *scope, request{Route: "list", Root: roots[0].ID})
	if len(items) != 1 {
		t.Fatal(items)
	}
	return dir, items[0]
}

func read[T any](t *testing.T, db *Service, scope Scope, req request) T {
	t.Helper()
	raw, _ := json.Marshal(req)
	value, err := db.Read(t.Context(), scope, raw)
	if err != nil {
		t.Fatal(req.Route, err)
	}
	result, ok := value.(T)
	if !ok {
		t.Fatalf("wrong %s result %T", req.Route, value)
	}
	return result
}

func reject(t *testing.T, db *Service, scope Scope, req request, want error) {
	t.Helper()
	raw, _ := json.Marshal(req)
	if value, err := db.Read(t.Context(), scope, raw); !errors.Is(err, want) || value != nil {
		t.Fatalf("%s got %v %v, want %v", req.Route, value, err, want)
	}
}

const graph = `{"steps":[{"id":"2.2","title":"Review","status":"running"},{"id":"2.3","title":"Fix"}],"current":"2.2","edges":[],"owners":[],"visits":[],"canvas":{"definition":{"nodes":[]}}}`

func TestReadOnlyRouteAndCache(t *testing.T) {
	h := &mockHost{result: []byte(graph)}
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	for _, input := range []string{`{"route":"rpc"}`, `{"route":"list","root":"elsewhere","path":"/"}`, `{"route":"task","id":"abc","sessions":[]}`, `{"route":"chat","id":"abc"}`, `{} {}`} {
		if value, err := db.Read(t.Context(), scope, []byte(input)); err != invalid || value != nil {
			t.Fatal(input, value, err)
		}
	}
	reject(t, db, scope, request{Route: "list", Root: scope.Current}, missing)
	reject(t, db, scope, request{Route: "task", Root: "wrong", ID: item.ID}, missing)
	reject(t, db, scope, request{Route: "task", ID: docTask}, missing)
	req := request{Route: "task", ID: item.ID}
	initial := read[snapshot](t, db, scope, req)
	payload, _ := json.Marshal(initial)
	if initial.Revision == "" || initial.Current != "" || strings.Contains(string(payload), "definition") || strings.Contains(string(payload), scope.Current) {
		t.Fatal(string(payload))
	}
	canvas := read[json.RawMessage](t, db, scope, request{Route: "workflow", ID: item.ID})
	if !strings.Contains(string(canvas), "definition") || len(h.requests) != 1 {
		t.Fatal(string(canvas), len(h.requests))
	}
	last := h.requests[0]
	var args struct {
		Ring, Live      bool
		Ref, Generation string
	}
	if last.Method != "launcher" || last.Root != scope.Current || !slices.Equal(last.Roots, []string{scope.Current}) || json.Unmarshal(last.Args, &args) != nil || !args.Ring || args.Live || args.Generation == "" || args.Ref != ".specrune/"+docTask {
		t.Fatal(last, args)
	}
	putDocument(t, dir, docTask+"/prd.md", "edit")
	if next := read[snapshot](t, db, scope, req); initial.Revision == next.Revision || len(h.requests) != 2 {
		t.Fatal("stale projection")
	}
	h.result = nil
	putDocument(t, dir, docTask+"/review.md", "another edit")
	reject(t, db, scope, req, unavailable)
	reject(t, db, Scope{}, req, missing)
	if len(h.requests) != 3 {
		t.Fatal("unapproved call")
	}
}

func TestTaskRefreshRetainsOnlyAuthorizedIdentity(t *testing.T) {
	h := &mockHost{result: []byte(graph)}
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	task := request{Route: "task", ID: item.ID}
	initial := read[snapshot](t, db, scope, task)
	refresh := request{Route: "task-refresh", ID: item.ID}
	check := func(scope Scope, want string) {
		t.Helper()
		raw, err := json.Marshal(read[any](t, db, scope, refresh))
		var reply struct {
			State string
			Task  *struct{ ID, Root, Revision string }
		}
		if err != nil || json.Unmarshal(raw, &reply) != nil || reply.State != want {
			t.Fatalf("refresh should report %s, got %s, %v", want, raw, err)
		}
		if want != "ready" {
			if string(raw) != fmt.Sprintf(`{"state":%q}`, want) {
				t.Fatalf("unexpected payload on failed refresh: %s", raw)
			}
		} else if reply.Task == nil || reply.Task.ID != item.ID || reply.Task.Root != item.Root ||
			reply.Task.Revision == "" || reply.Task.Revision == initial.Revision {
			t.Fatalf("did not recover the same task after a change: %s", raw)
		}
	}
	reject(t, db, scope, request{Route: "task-refresh"}, invalid)
	putDocument(t, dir, docTask+"/review.md", "edit")
	h.result = nil
	check(scope, "unavailable")
	check(scope, "unavailable")
	reject(t, db, scope, task, unavailable)
	h.result = []byte(graph)
	check(scope, "ready")
	check(Scope{}, "missing")
	check(scope, "missing")
	reject(t, db, scope, task, missing)
	// A new inventory may authorize the same directory again. Replacing
	// the task at its original path must never reuse that issued identity.
	items := read[[]card](t, db, scope, request{Route: "list", Root: item.Root})
	if len(items) != 1 || items[0].ID != item.ID {
		t.Fatal(items)
	}
	if err := os.Rename(filepath.Join(dir, docTask), filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	putDocument(t, dir, docTask+"/task.json", `{"title":"Fixture","status":"in_progress"}`)
	check(scope, "missing")
}

func TestTaskRefreshRechecksIdentityDuringProjection(t *testing.T) {
	for _, change := range []string{"archive", "replacement", "disabled", "temporary", "failed-disabled", "failed-temporary"} {
		t.Run(change, func(t *testing.T) {
			h := &mockHost{result: []byte(graph)}
			db, scope := fixture(t, h)
			dir, item := documentFixture(t, db, &scope)
			root := scope.Current
			var active []Target
			if strings.HasSuffix(change, "temporary") {
				putDocument(t, dir, ".runtime/sessions/codex_s.json", `{"current_task":"12-22-data"}`)
				active = []Target{{Path: root, Sessions: []string{"codex_s"}}}
				scope = Scope{Active: func(context.Context) []Target { return active }}
				live := read[liveList](t, db, scope, request{Route: "live"})
				if len(live.Items) != 1 || !db.known[live.Items[0].ID].temporary {
					t.Fatal("missing temporary selection")
				}
				item = live.Items[0]
			}
			if strings.HasPrefix(change, "failed-") {
				h.result = nil
			}
			h.beforeReturn = func() {
				h.beforeReturn = nil
				switch change {
				case "archive", "replacement":
					to := filepath.Join(dir, "removed")
					if change == "archive" {
						to = filepath.Join(dir, "tasks/archive/2026-12/12-22-data")
						if err := os.MkdirAll(filepath.Dir(to), 0700); err != nil {
							t.Fatal(err)
						}
					}
					if err := os.Rename(filepath.Join(dir, docTask), to); err != nil {
						t.Fatal(err)
					}
					putDocument(t, dir, docTask+"/task.json", `{"title":"Fixture","status":"in_progress"}`)
				case "disabled", "failed-disabled":
					putDocument(t, root, ".specrune-disabled", "")
				case "temporary", "failed-temporary":
					active = nil
				}
			}
			req := request{Route: "task-refresh", ID: item.ID}
			first := read[TaskRefresh](t, db, scope, req)
			want := "missing"
			if change == "archive" {
				want = "unavailable"
			}
			if h.beforeReturn != nil || first.State != want || first.Task != nil {
				t.Fatalf("want %s without data during %s, got %+v", want, change, first)
			}
			if db.cache[item.ID] != nil {
				t.Fatal("kept stale projection")
			}
			if change == "archive" {
				next := read[TaskRefresh](t, db, scope, req)
				if next.State != "ready" || next.Task == nil || next.Task.ID != item.ID || !next.Task.Archived {
					t.Fatal("did not recover the original archived generation", next)
				}
			} else if _, ok := db.known[item.ID]; ok {
				t.Fatal("retained a revoked selection")
			}
		})
	}
}

func TestRegisteredProjectRevocationDuringRead(t *testing.T) {
	h := &mockHost{result: []byte(graph)}
	db, scope := fixture(t, h)
	root := tempDir(t)
	putDocument(t, root, ".specrune/workflow.md", "guide")
	putDocument(t, root, ".specrune/"+docTask+"/task.json", "{}")
	if _, err := db.registry.Scan(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	roots := read[[]directory](t, db, scope, request{Route: "roots"})
	if len(roots) != 1 || roots[0].Current || roots[0].Path != root {
		t.Fatal(roots)
	}
	card := read[[]card](t, db, scope, request{Route: "list", Root: roots[0].ID})[0]
	h.beforeReturn = func() {
		if err := db.registry.Remove(t.Context(), root); err != nil {
			t.Fatal(err)
		}
	}
	reject(t, db, scope, request{Route: "workflow", ID: card.ID}, missing)
	reject(t, db, scope, request{Route: "task-docs", Root: card.Root, ID: card.ID}, missing)
	reject(t, db, scope, request{Route: "list", Root: card.Root}, missing)
}

func codexLog(t *testing.T, root, key string, at int64) {
	t.Helper()
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}`+"\n", key, root)
	rows := turnMarker("task_started", "one", at-5) + switchCommand(at, "specrune task start data") +
		switchCommand(at+10, "specrune context --mode phase --step 2.2 && specrune context --mode phase --step 2.3 && specrune context --mode phase --step 2.2") +
		visibleMessage("one", "visible", at+11, false)
	rows = strings.ReplaceAll(rows, `"thread_id":"s"`, fmt.Sprintf(`"thread_id":%q`, key))
	rows = strings.ReplaceAll(rows, `"type":"CommandExecution"`, fmt.Sprintf(`"type":"CommandExecution","cwd":%q`, root))
	putDocument(t, os.Getenv("CODEX_HOME"), "sessions/"+key+".jsonl", header+rows)
}

func TestTemporaryLiveAndVisitAuthority(t *testing.T) {
	h := &mockHost{result: []byte(`{"steps":[{"id":"2.2","status":"running"},{"id":"2.3"}],"owners":["codex_s","codex_s","codex_s","codex_idle"],"visits":[{"id":"2.2","at":30},{"id":"2.3","at":30},{"id":"2.2","at":30},{"id":"2.3","at":50}],"canvas":{}}`)}
	db, scope := fixture(t, h)
	root := tempDir(t)
	dir := filepath.Join(root, ".specrune")
	putDocument(t, dir, "workflow.md", "guide")
	putDocument(t, dir, docTask+"/task.json", `{"title":"live"}`)
	putDocument(t, dir, docTask+"/prd.md", "live docs")
	putDocument(t, dir, "tasks/other/task.json", "{}")
	putDocument(t, dir, "sessions/idle.md", "---\nid: idle\ntask: data\n---\nother conversation")
	for _, key := range []string{"idle", "s"} {
		putDocument(t, dir, ".runtime/sessions/codex_"+key+".json", `{"current_task":"12-22-data"}`)
		codexLog(t, root, key, 20)
	}
	active := []Target{{Path: root, Sessions: []string{"codex_s"}}}
	scope.Active = func(context.Context) []Target { return active }
	if len(read[[]directory](t, db, scope, request{Route: "roots"})) != 0 {
		t.Fatal("auto registration")
	}
	live := read[liveList](t, db, scope, request{Route: "live"})
	if len(live.Items) != 1 || !live.Items[0].Live {
		t.Fatal(live)
	}
	item := live.Items[0]
	reject(t, db, scope, request{Route: "list", Root: item.Root}, missing)
	docs := documents(t, db, scope, item)
	if len(docs.Records) != 0 || docs.Docs["prd"].Content != "live docs" {
		t.Fatal(docs)
	}
	current := read[snapshot](t, db, scope, request{Route: "task", ID: item.ID})
	raw, _ := json.Marshal(current)
	if len(h.requests[0].Sessions) != 1 || h.requests[0].Sessions[0].ID != "external:codex_s" || strings.Contains(string(raw), "codex_s") || strings.Contains(string(raw), root) {
		t.Fatalf("foreign session, key or path leaked: %s", raw)
	}
	if len(current.Visits) != 3 || current.Visits[0].Token == current.Visits[2].Token || current.Visits[2].Round != 2 || current.Current != "2.2" {
		t.Fatal(current)
	}
	for i, v := range current.Visits {
		chat := read[messageSet](t, db, scope, request{Route: "chat", ID: item.ID, Visit: v.Token})
		if i == 2 && (len(chat.Messages) != 1 || chat.Messages[0].Text != "visible") || i < 2 && len(chat.Messages) > 0 {
			t.Fatal(i, chat)
		}
	}
	if chat := read[messageSet](t, db, scope, request{Route: "chat", ID: item.ID, Visit: "codex_idle"}); len(chat.Messages) > 0 {
		t.Fatal(chat)
	}
	active = nil
	for _, route := range []string{"task", "task-docs", "workflow", "chat"} {
		reject(t, db, scope, request{Route: route, Root: item.Root, ID: item.ID, Visit: current.Visits[2].Token}, missing)
	}
	if rows := read[liveList](t, db, scope, request{Route: "live"}); len(rows.Items) != 0 || len(db.known) != 0 || len(db.cache) != 0 {
		t.Fatal("temporary grant retained", rows)
	}
}

func TestLiveConversationsStaySeparateFromTaskAccess(t *testing.T) {
	h := new(mockHost)
	db, scope := fixture(t, h)
	root, disabled, plain := tempDir(t), tempDir(t), tempDir(t)
	for _, dir := range []string{root, disabled} {
		putDocument(t, dir, ".specrune/workflow.md", "guide")
	}
	putDocument(t, disabled, ".specrune-disabled", "")
	putDocument(t, root, ".specrune/tasks/closed/task.json", `{"title":"Previous","status":"completed"}`)
	putDocument(t, root, ".specrune/.runtime/sessions/codex_one.json", `{"current_task":"closed"}`)
	active := []Target{
		{Path: disabled, Sessions: []string{"codex_ignore"}},
		{Path: plain, Sessions: []string{"dsh_ignore"}},
		{Path: root, Sessions: []string{"dsh_two", "codex_one", "codex_other"}},
	}
	scope.Active = func(context.Context) []Target { return active }
	live := func() liveChat {
		t.Helper()
		rows := read[liveList](t, db, scope, request{Route: "live"})
		if len(rows.Items) != 0 || len(rows.Chats) != 1 || len(db.known) != 0 || len(db.cache) != 0 {
			t.Fatal(rows)
		}
		return rows.Chats[0]
	}
	initial := live()
	if initial.Name != filepath.Base(root) || initial.Activity != "" || !slices.Equal(initial.Hosts, clients{"codex", "dsh"}) {
		t.Fatal(initial)
	}
	active[2].Activity = "创建任务"
	updated := live()
	if updated.ID != initial.ID || updated.Activity != "创建任务" {
		t.Fatal(updated)
	}
	for _, route := range []string{"task", "workflow", "chat", "task-docs", "list"} {
		reject(t, db, scope, request{Route: route, ID: updated.ID, Root: updated.ID, Visit: "visit"}, missing)
	}
	if len(h.requests) != 0 {
		t.Fatal("conversation metadata triggered a task projection")
	}
}

func TestArchivedVisitFromBoundedSessionRecord(t *testing.T) {
	h := &mockHost{result: []byte(`{"steps":[],"owners":["codex_s","codex_s"],"visits":[{"id":"1.4","at":20},{"id":"2.2","at":30}],"canvas":{}}`)}
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	codexLog(t, scope.Current, "s", 20)
	req := request{Route: "task", ID: item.ID}
	if rows := read[snapshot](t, db, scope, req); len(rows.Visits) != 0 {
		t.Fatal("unclaimed visit")
	}
	until := time.UnixMilli(25).UTC().Format(time.RFC3339Nano)
	putDocument(t, dir, "sessions/record.md", "---\nid: r\ntask: .specrune/"+docTask+"\nsession: codex_s\nplatform: codex\ncreated: "+until+"\n---\n")
	if rows := read[snapshot](t, db, scope, req); len(rows.Visits) != 1 || rows.Visits[0].ID != "1.4" {
		t.Fatal("record cutoff not enforced", rows)
	}
	putDocument(t, dir, "sessions/record.md", "---\nid: r\ntask: data\ntask: other\nsession: codex_s\nplatform: codex\ncreated: "+until+"\n---\n")
	if rows := read[snapshot](t, db, scope, req); len(rows.Visits) != 0 {
		t.Fatal("ambiguous record")
	}
}

func TestArchivedVisitRevokedDuringProjection(t *testing.T) {
	h := &mockHost{result: []byte(`{"steps":[],"owners":["codex_s"],"visits":[{"id":"1.4","at":20}],"canvas":{}}`)}
	db, scope := fixture(t, h)
	dir, item := documentFixture(t, db, &scope)
	destination := filepath.Join(dir, "tasks/archive/2026-12/12-22-data")
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, docTask), destination); err != nil {
		t.Fatal(err)
	}
	codexLog(t, scope.Current, "s", 20)
	putDocument(t, dir, "sessions/r.md", "---\nid: r\ntask: data\nsession: codex_s\nplatform: codex\ncreated: 1970-01-01T00:00:00.025Z\n---\n")
	h.beforeReturn = func() {
		h.beforeReturn = nil
		if err := os.Remove(filepath.Join(dir, "sessions/r.md")); err != nil {
			t.Fatal(err)
		}
	}
	refresh := read[any](t, db, scope, request{Route: "task-refresh", ID: item.ID})
	if raw, _ := json.Marshal(refresh); string(raw) != `{"state":"unavailable"}` || len(h.requests) != 1 || len(h.requests[0].Sessions) != 1 {
		t.Fatalf("unexpected refresh after record withdrawal: %s", raw)
	}
	if task := read[snapshot](t, db, scope, request{Route: "task", ID: item.ID}); !task.Archived || len(task.Visits) != 0 {
		t.Fatal("revoked visit retained after refresh", task)
	}
}

func TestRegistryIncludesRecentAndRemovesRevokedProjects(t *testing.T) {
	db, scope := fixture(t, nil)
	_, current := documentFixture(t, db, &scope)
	recent := tempDir(t)
	listed := tempDir(t)
	for _, path := range []string{recent, listed} {
		putDocument(t, path, ".specrune/workflow.md", "guide")
		putDocument(t, path, ".specrune/"+docTask+"/task.json", "{}")
		if _, err := db.registry.Scan(t.Context(), path, false); err != nil {
			t.Fatal(err)
		}
	}
	scope.Recent = []string{scope.Current, recent}
	first := read[[]directory](t, db, scope, request{Route: "roots"})
	if len(first) != 3 || first[0].ID != current.Root || first[1].Path != recent || first[2].Path != listed {
		t.Fatal(first)
	}
	for _, row := range first {
		items := read[[]card](t, db, scope, request{Route: "list", Root: row.ID})
		if len(items) != 1 {
			t.Fatal(items)
		}
	}
	for _, path := range []string{recent, listed} {
		if err := db.registry.Remove(t.Context(), path); err != nil {
			t.Fatal(err)
		}
	}
	after := read[[]directory](t, db, scope, request{Route: "roots"})
	if !slices.Equal(after, first[:2]) {
		t.Fatal(after)
	}
	reject(t, db, scope, request{Route: "list", Root: first[2].ID}, missing)
	scope.Recent = nil
	reject(t, db, scope, request{Route: "list", Root: first[1].ID}, missing)
}

// A registered task can remain live after its only folder is removed. The
// renderer must be forced to discard the old reader, including session records.
func TestRegisteredLiveTaskDowngradesToTemporary(t *testing.T) {
	h := &mockHost{result: []byte(graph)}
	db, scope := fixture(t, h)
	documentFixture(t, db, &scope)
	path := tempDir(t)
	dir := filepath.Join(path, ".specrune")
	putDocument(t, dir, "workflow.md", "guide")
	putDocument(t, dir, docTask+"/task.json", `{"title":"live"}`)
	putDocument(t, dir, docTask+"/prd.md", "visible task")
	putDocument(t, dir, "sessions/record.md", "---\nid: r\ntask: data\n---\nregistered only")
	for _, key := range []string{"codex_a", "codex_b"} {
		putDocument(t, dir, ".runtime/sessions/"+key+".json", `{"current_task":"12-22-data"}`)
	}
	sessions := []string{"codex_a"}
	scope.Active = func(context.Context) []Target { return []Target{{Path: path, Sessions: sessions}} }
	live := func() card {
		t.Helper()
		items := read[liveList](t, db, scope, request{Route: "live"}).Items
		if len(items) != 1 || !items[0].Live {
			t.Fatal(items)
		}
		return items[0]
	}
	register := func() {
		t.Helper()
		if _, err := db.registry.Scan(t.Context(), path, false); err != nil {
			t.Fatal(err)
		}
	}
	revoked := func(c card) {
		t.Helper()
		for _, route := range []string{"task", "workflow", "chat", "task-docs"} {
			reject(t, db, scope, request{Route: route, Root: c.Root, ID: c.ID, Visit: "stale"}, missing)
		}
	}
	register()
	full := live()
	if history := read[[]card](t, db, scope, request{Route: "list", Root: full.Root}); len(history) != 1 || full.ID != history[0].ID {
		t.Fatal("registered history must use the same task ID")
	}
	if docs := documents(t, db, scope, full); len(docs.Records) != 1 {
		t.Fatal(docs)
	}
	read[snapshot](t, db, scope, request{Route: "task", ID: full.ID})
	if err := db.registry.Remove(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	first := live()
	if first.ID == full.ID {
		t.Fatal("temporary preview reused the revoked registered task ID")
	}
	if first.Root == full.Root || db.cache[full.ID] != nil {
		t.Fatal("registered preview cache survived downgrade")
	}
	revoked(full)
	if docs := documents(t, db, scope, first); len(docs.Records) != 0 || docs.Docs["prd"].Content != "visible task" {
		t.Fatal(docs)
	}
	reject(t, db, scope, request{Route: "list", Root: first.Root}, missing)
	sessions = []string{"codex_b", "codex_a"}
	both := live()
	if both.ID == first.ID {
		t.Fatal("expanded session set retained a temporary ID")
	}
	revoked(first)
	slices.Reverse(sessions)
	if live().ID != both.ID {
		t.Fatal("scan order affected the temporary ID")
	}
	sessions = []string{"codex_b"}
	second := live()
	if second.ID == both.ID || second.ID == first.ID {
		t.Fatal("different session bindings reused a temporary ID")
	}
	revoked(both)
	register()
	if live().ID != full.ID {
		t.Fatal("re-registration lost the historical task ID")
	}
	revoked(second)
}

func TestLiveReleasesExpiredProjectsButKeepsRegisteredHistory(t *testing.T) {
	db, scope := fixture(t, &mockHost{result: []byte(graph)})
	_, registered := documentFixture(t, db, &scope)
	var active []Target
	scope.Active = func(context.Context) []Target { return active }
	for i := range 12 {
		path := tempDir(t)
		active = []Target{{Path: path, Sessions: []string{"codex_a"}}}
		if i%3 != 0 {
			putDocument(t, path, ".specrune/workflow.md", "guide")
		}
		if i%3 == 2 {
			putDocument(t, path, ".specrune/"+docTask+"/task.json", `{"title":"temporary"}`)
			putDocument(t, path, ".specrune/.runtime/sessions/codex_a.json", `{"current_task":"12-22-data"}`)
		}
		live := read[liveList](t, db, scope, request{Route: "live"})
		if i%3 == 2 && len(live.Items) != 1 {
			t.Fatal("missing temporary task")
		}
	}
	active = nil
	read[liveList](t, db, scope, request{Route: "live"})
	if len(db.projects) != 1 || len(db.known) != 1 || db.projects[registered.Root] == nil {
		t.Fatalf("retained %d projects and %d tasks after discovery ended", len(db.projects), len(db.known))
	}
	if items := read[[]card](t, db, scope, request{Route: "list", Root: registered.Root}); len(items) != 1 || items[0].ID != registered.ID {
		t.Fatal("lost history")
	}
	read[[]directory](t, db, Scope{}, request{Route: "roots"})
	if len(db.projects) != 0 || len(db.known) != 0 {
		t.Fatal("retained revoked registration")
	}
}
