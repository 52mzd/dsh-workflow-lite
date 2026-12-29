//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

const archivedTask = ".specrune/tasks/archive/2026-12/12-22-data"

func archiveSourceKey(root string, entry follow.Entry) string {
	raw, _ := json.Marshal([]string{root, entry.Ref, entry.Generation})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func archiveRecord(task, session string, at int64) string {
	return fmt.Sprintf("---\nid: r\ntask: %s\nplatform: codex\nsession: codex_%s\ncreated: %s\nstatus: Completed\n---\nprivate body\n",
		task, session, time.UnixMilli(at).UTC().Format(time.RFC3339Nano))
}

func archivedLog(t *testing.T, root, session string, commands ...string) {
	t.Helper()
	log := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}`+"\n", session, root)
	for i, command := range commands {
		at := time.UnixMilli(int64(i+1) * 10).UTC().Format(time.RFC3339Nano)
		log += fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","cwd":%q,"status":"completed","exit_code":0,"command":["/bin/zsh","-lc",%q]}}}`+"\n", at, root, command)
	}
	bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions", session+".jsonl"), log)
}

func archivedWorkspace(t *testing.T) (*workspace, follow.Entry, upstream.Request) {
	t.Helper()
	for _, name := range []string{"HOME", "DSH_HOME", "CODEX_HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, t.TempDir())
	}
	ws, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), "#### 1.0 创建\n#### 1.2 调研\n#### 1.4 激活\n#### 2.1 实现\n#### 2.2 审查\n#### 2.3 修复\n#### 3.4 归档\n")
	bindingFile(t, filepath.Join(ws.path, archivedTask, "task.json"), `{"title":"Data","status":"completed","createdAt":"1970-01-01T00:00:00.001Z"}`)
	entries, err := ws.entries()
	if err != nil || len(entries) != 1 || entries[0].Ref != archivedTask {
		t.Fatal(entries, err)
	}
	entry := entries[0]
	const step = "specrune context --mode phase --step "
	archivedLog(t, ws.path, "old", "specrune task create --no-start --slug data", step+"2.3",
		"specrune task start data", step+"2.1", "specrune task start elsewhere", step+"2.3",
		"specrune task start 12-22-data", step+"2.2", step+"2.3")
	bindingFile(t, filepath.Join(ws.path, ".specrune/sessions/r.md"), archiveRecord("data", "old", 85))
	request := upstream.Request{Method: "rpc", Target: []byte(`{"channel":"/api","endpoint":"workflow-lite/graph/load"}`),
		Args: []byte(fmt.Sprintf(`{"name":"Data","sourceKey":%q,"view":"progress"}`, archiveSourceKey(ws.path, entry)))}
	return ws, entry, request
}

func TestSelectedArchiveOnly(t *testing.T) {
	ws, entry, req := archivedWorkspace(t)
	h := &capture{}
	load := func(r upstream.Request, want int) {
		t.Helper()
		if _, err := ws.request(t.Context(), h, r); err != nil || len(h.last.Sessions) != want {
			t.Fatalf("%s %s: got %d sessions, want %d, err %v", r.Target, r.Args, len(h.last.Sessions), want, err)
		}
	}
	load(req, 1)
	row := h.last.Sessions[0]
	var observed struct {
		Scoped                  bool
		Ref, Generation, Cursor string
		Steps                   []struct {
			ID, Via string
			At      *int64
			Signal  bool
		}
		Calls []struct {
			Command string
			At      int64
		}
	}
	if row.Running || row.Task != "12-22-data" || row.Host != "codex" || row.Updated != 80 ||
		json.Unmarshal(row.External, &observed) != nil || !observed.Scoped || observed.Ref != entry.Ref ||
		observed.Generation != entry.Generation || observed.Cursor != "" || len(observed.Steps) != 1 ||
		observed.Steps[0].ID != "1.0" || !observed.Steps[0].Signal || observed.Steps[0].At != nil || observed.Steps[0].Via != "main" ||
		len(observed.Calls) != 4 ||
		observed.Calls[0].At != 30 || observed.Calls[1].At != 40 || observed.Calls[2].At != 70 ||
		observed.Calls[3].At != 80 || strings.Contains(string(row.External), "2.3") {
		t.Fatalf("unscoped or missing history: %+v", observed)
	}
	key := archiveSourceKey(ws.path, entry)
	load(upstream.Request{Method: "rpc", Target: []byte(`"run/load"`), Args: []byte(fmt.Sprintf(`{"id":"derived-%s"}`, key))}, 1)
	for _, target := range []string{"graph/list", "run/list", "follow/control", "plan/build"} {
		load(upstream.Request{Method: "rpc", Target: []byte(fmt.Sprintf("%q", target)), Args: req.Args}, 0)
	}
	for _, args := range []string{`{"name":"Data"}`, `{"name":"Data","sourceKey":"wrong"}`, fmt.Sprintf(`{"sourceKey":%q}`, key),
		fmt.Sprintf(`{"name":"Data","sourceKey":%q,"view":"definition"}`, key)} {
		load(upstream.Request{Method: "rpc", Target: req.Target, Args: []byte(args)}, 0)
	}
	// One session worked on A, then B, then A. Reusing a cached log must
	// select B's interval alone and not promote A's earlier create for B.
	const other = ".specrune/tasks/archive/2026-12/12-23-elsewhere"
	bindingFile(t, filepath.Join(ws.path, other, "task.json"), `{"title":"Other","status":"completed","createdAt":"1970-01-01T00:00:00.001Z"}`)
	bindingFile(t, filepath.Join(ws.path, ".specrune/sessions/other.md"), archiveRecord("elsewhere", "old", 85))
	entries, err := ws.entries()
	i := slices.IndexFunc(entries, func(e follow.Entry) bool { return e.Ref == other })
	if err != nil || i < 0 {
		t.Fatal(err, entries)
	}
	load(upstream.Request{Method: "rpc", Target: req.Target, Args: []byte(fmt.Sprintf(`{"name":"Other","sourceKey":%q}`, archiveSourceKey(ws.path, entries[i])))}, 1)
	second := h.last.Sessions[0]
	if second.Task != "12-23-elsewhere" || second.Updated != 60 || !strings.Contains(string(second.External), "--step 2.3") ||
		strings.Contains(string(second.External), "1.0") || strings.Contains(string(second.External), "--step 2.1") {
		t.Fatalf("cross-task history: %s", second.External)
	}
	load(req, 1)
	if string(h.last.Sessions[0].External) != string(row.External) {
		t.Fatal("lost the first task's intervals on returning to it")
	}
	if err := os.Remove(filepath.Join(ws.path, ".specrune/sessions/r.md")); err != nil {
		t.Fatal(err)
	}
	load(req, 0)
}

func TestSelectedArchiveRejectsUnverifiedSessions(t *testing.T) {
	for _, scenario := range []string{"unactivated", "late-start", "cross-task", "cross-project", "early", "future", "no-time", "no-id",
		"other-month", "ambiguous", "recreated", "rebound", "invalid-pointer", "active", "disabled", "pi", "opencode",
		"linked-record", "linked-log", "linked-directory"} {
		t.Run(scenario, func(t *testing.T) {
			ws, _, req := archivedWorkspace(t)
			spec := filepath.Join(ws.path, ".specrune")
			record := filepath.Join(spec, "sessions/r.md")
			pointer := filepath.Join(spec, ".runtime/sessions/codex_old.json")
			task := filepath.Join(ws.path, archivedTask)
			const phase = "specrune context --mode phase --step 2.2"
			switch scenario {
			case "unactivated":
				archivedLog(t, ws.path, "old", "specrune task create --no-start --slug data", phase)
			case "late-start":
				bindingFile(t, record, archiveRecord("data", "old", 25))
			case "linked-record", "linked-log":
				file := record
				if scenario == "linked-log" {
					file = filepath.Join(os.Getenv("CODEX_HOME"), "sessions/old.jsonl")
				}
				if err := os.Link(file, file+".bak"); err != nil {
					t.Skip(err)
				}
			case "linked-directory":
				dir := filepath.Join(os.Getenv("CODEX_HOME"), "sessions")
				if err := os.Rename(dir, dir+"-old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("sessions-old", dir); err != nil {
					t.Skip(err)
				}
			case "cross-task":
				archivedLog(t, ws.path, "old", "specrune task start other", phase)
			case "cross-project":
				archivedLog(t, t.TempDir(), "old", "specrune task start data", phase)
			case "early":
				bindingFile(t, filepath.Join(task, "task.json"), `{"createdAt":"1970-01-01T00:00:00.100Z"}`)
			case "future":
				bindingFile(t, record, archiveRecord("data", "old", time.Now().Add(time.Hour).UnixMilli()))
			case "no-time":
				bindingFile(t, record, strings.Replace(archiveRecord("data", "old", 85), "created:", "other:", 1))
			case "no-id":
				bindingFile(t, record, strings.Replace(archiveRecord("data", "old", 85), "id: r", "", 1))
			case "other-month":
				bindingFile(t, record, archiveRecord("tasks/archive/2026-11/12-22-data", "old", 85))
			case "ambiguous":
				bindingFile(t, filepath.Join(spec, "tasks/12-23-data/task.json"), "{}")
				bindingFile(t, record, archiveRecord("12-22-data", "old", 85))
			case "rebound":
				bindingFile(t, pointer, `{"current_task":"missing"}`)
			case "invalid-pointer":
				bindingFile(t, pointer, "{")
			case "disabled":
				bindingFile(t, filepath.Join(ws.path, ".specrune-disabled"), "")
			case "active", "recreated":
				destination := filepath.Join(spec, "tasks/12-22-data")
				if scenario == "recreated" {
					destination = filepath.Join(spec, "removed")
				}
				if err := os.Rename(task, destination); err != nil {
					t.Fatal(err)
				}
				if scenario == "recreated" {
					bindingFile(t, filepath.Join(task, "task.json"), `{"status":"completed"}`)
				} else {
					bindingFile(t, filepath.Join(destination, "task.json"), `{"title":"Data","status":"in_progress"}`)
				}
				entries, err := ws.entries()
				if err != nil || len(entries) != 1 {
					t.Fatal(err, entries)
				}
				req.Args = []byte(fmt.Sprintf(`{"name":"Data","sourceKey":%q}`, archiveSourceKey(ws.path, entries[0])))
			case "pi", "opencode":
				bindingFile(t, record, strings.ReplaceAll(archiveRecord("data", "old", 85), "codex", scenario))
			}
			h := &capture{}
			if _, err := ws.request(t.Context(), h, req); err != nil || len(h.last.Sessions) != 0 {
				t.Fatalf("unexpected history: %d sessions, err %v", len(h.last.Sessions), err)
			}
		})
	}
}

func TestArchiveRevokedWhileLoading(t *testing.T) {
	for _, scenario := range []string{"replace-task", "new-alias", "record", "log", "pointer", "disabled"} {
		t.Run(scenario, func(t *testing.T) {
			ws, _, req := archivedWorkspace(t)
			h := &receiptProjection{onCall: func() {
				switch scenario {
				case "replace-task":
					dir := filepath.Join(ws.path, archivedTask)
					if err := os.Rename(dir, dir+"-old"); err != nil {
						t.Fatal(err)
					}
					bindingFile(t, filepath.Join(dir, "task.json"), "{}")
				case "record":
					bindingFile(t, filepath.Join(ws.path, ".specrune/sessions/r.md"), archiveRecord("data", "old", 45))
				case "new-alias":
					bindingFile(t, filepath.Join(ws.path, ".specrune/tasks/12-23-data/task.json"), "{}")
				case "log":
					archivedLog(t, ws.path, "old", "specrune task start other")
				case "pointer":
					bindingFile(t, filepath.Join(ws.path, ".specrune/.runtime/sessions/codex_old.json"), `{"current_task":"other"}`)
				case "disabled":
					bindingFile(t, filepath.Join(ws.path, ".specrune-disabled"), "")
				}
			}}
			h.result = []byte(`{"ok":true,"value":"stale"}`)
			if out, err := ws.request(t.Context(), h, req); err == nil || len(out) != 0 || len(h.last.Sessions) != 1 {
				t.Fatalf("published a revoked archive: %s, %v", out, err)
			}
		})
	}
}

func TestSelectedArchiveCancellation(t *testing.T) {
	ws, _, req := archivedWorkspace(t)
	h := &capture{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ws.request(ctx, h, req); err != context.Canceled || h.last.Method != "" {
		t.Fatalf("cancelled archive reached host: %v, %v", err, h.last.Method)
	}
}

func TestSelectedArchiveInPlaceCorrections(t *testing.T) {
	ws, _, req := archivedWorkspace(t)
	h := &capture{}
	load := func(at int64) {
		t.Helper()
		if _, err := ws.request(t.Context(), h, req); err != nil {
			t.Fatal(err)
		}
		if at == 0 && len(h.last.Sessions) != 0 || at != 0 && (len(h.last.Sessions) != 1 || h.last.Sessions[0].Updated != at) {
			t.Fatalf("stale session after in-place correction, expected last activity %d", at)
		}
	}
	correct := func(name, old, replacement string) {
		t.Helper()
		before, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(name)
		if err != nil || !strings.Contains(string(data), old) || len(old) != len(replacement) {
			t.Fatal("invalid correction fixture", err)
		}
		bindingFile(t, name, strings.ReplaceAll(string(data), old, replacement))
		if err := os.Chtimes(name, before.ModTime(), before.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	load(80)
	correct(filepath.Join(ws.path, ".specrune/sessions/r.md"), ".085Z", ".045Z")
	load(40)
	correct(filepath.Join(os.Getenv("CODEX_HOME"), "sessions/old.jsonl"), "start data", "start noop")
	load(0)
}

func TestArchiveLegacyDSHRecordAndManagedTurns(t *testing.T) {
	ws, _, req := archivedWorkspace(t)
	bindingFile(t, filepath.Join(ws.path, ".specrune/sessions/r.md"), "---\nid: r\ntask: data\nplatform: dsh\nsession: dsh_session-old\ncreated: 1970-01-01T00:00:01Z\n---\n")
	path := filepath.Join(os.Getenv("DSH_HOME"), "sessions", evidence.DSHProjectKey(ws.path), "session-old", "session.jsonl")
	bindingFile(t, path, fmt.Sprintf(`{"type":"session","id":"session-old","cwd":%q}
{"type":"tool/call","time":1000,"data":{"name":"exec","arguments":{"command":"specrune task start data"}}}
{"type":"tool/call","time":1200,"data":{"name":"exec","arguments":{"command":"specrune context --mode phase --step 2.1"}}}
{"type":"tool/call","time":1550,"data":{"name":"specrune_research"}}
{"type":"tool/call","time":1900,"data":{"name":"exec","arguments":{"command":"specrune context --mode phase --step 2.2"}}}
{"type":"tool/call","time":2000,"data":{"name":"exec","arguments":{"command":"specrune context --mode phase --step 2.3"}}}
`, ws.path))
	ws.managed.tasks = map[string]*managedTask{"managed": {}}
	ws.managed.windows = map[string]turnWindows{"dsh_old": {{start: 1200, end: 1400}}}
	h := &capture{}
	if _, err := ws.request(t.Context(), h, req); err != nil || len(h.last.Sessions) != 1 {
		t.Fatalf("failed to recover DSH: %v, %d sessions", err, len(h.last.Sessions))
	}
	row := h.last.Sessions[0]
	if row.ID != "external:dsh_old" || !strings.Contains(string(row.External), "--step 2.2") ||
		strings.Contains(string(row.External), "specrune_research") || strings.Contains(string(row.External), "--step 2.1") || strings.Contains(string(row.External), "--step 2.3") {
		t.Fatalf("missing DSH step or leaked controlled/late calls: %s", row.External)
	}
}
