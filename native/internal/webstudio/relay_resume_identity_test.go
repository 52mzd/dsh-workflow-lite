//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner/testclient"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
)

// Use native records so identity checks exercise the same creation times as
// the picker. A fresh completed reply changes activity but not the session.
func resumeStore(t *testing.T, root, host, id string, created int64) func(int64) {
	t.Helper()
	if host == "pi" {
		folder := strings.NewReplacer("/", "-", ":", "-").Replace(strings.TrimPrefix(filepath.ToSlash(root), "/"))
		path := filepath.Join(os.Getenv("PI_CODING_AGENT_DIR"), "sessions", "--"+folder+"--", "test_"+id+".jsonl")
		bindingFile(t, path, fmt.Sprintf(`{"type":"session","version":3,"id":%q,"cwd":%q,"timestamp":%q}`+"\n", id, root, time.UnixMilli(created).UTC().Format(time.RFC3339Nano)))
		return func(at int64) {
			t.Helper()
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if _, err := fmt.Fprintf(f, `{"type":"message","id":"m%d","timestamp":%q,"message":{"role":"assistant","stopReason":"stop"}}`+"\n", at, time.UnixMilli(at).UTC().Format(time.RFC3339Nano)); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir := filepath.Join(os.Getenv("XDG_DATA_HOME"), "opencode")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "opencode.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE session AS SELECT ? id, ? directory, ? time_created, NULL parent_id,
		NULL time_archived, NULL revert, NULL time_compacting`, id, root, created)
	exec("CREATE TABLE message(id TEXT PRIMARY KEY, session_id TEXT, time_created INT, time_updated INT, data TEXT)")
	return func(at int64) {
		data := fmt.Sprintf(`{"role":"assistant","finish":"stop","time":{"completed":%d},"path":{"cwd":%q}}`, at, root)
		exec("INSERT INTO message VALUES(?,?,?,?,?)", fmt.Sprint(at), id, at, at, data)
	}
}

type resumeTiming struct {
	name                               string
	created, bound, sessionAt, endedAt int64 // offsets in milliseconds, -1 if absent
	external, saved                    bool
}

func TestRelayResumeIdentity(t *testing.T) {
	for _, client := range []struct{ host, id string }{
		{"opencode", "ses_abcdef0123456789ABCDEF"},
		{"pi", "9977c5e3-6a21-4d98-8d58-349b19442bba"},
	} {
		for _, tc := range []resumeTiming{
			{"recreated", 86400000, 0, 500, 600, false, false},
			{"same second", 500, 0, 500, 600, true, true},
			{"next second", 1000, 0, 1100, 1200, false, true},
			{"after claim", 501, 0, 500, 600, true, false},
			{"after precise pointer", 501, 500, 510, 600, false, true},
			{"only claim", 500, 0, 500, -1, true, true},
			{"only end", 500, 0, -1, 600, true, true},
			{"after end", 601, 0, -1, 600, true, false},
			{"end precedes claim", 500, 0, 600, 550, true, false},
			{"no stage time", 500, 0, -1, -1, true, false},
			{"no pointer time", 500, -1, 500, 600, false, true},
		} {
			t.Run(client.host+"/"+tc.name, func(t *testing.T) {
				checkResumeTiming(t, client.host, client.id, tc)
			})
		}
	}
}

func checkResumeTiming(t *testing.T, host, id string, tc resumeTiming) {
	testclient.Isolate(t)
	ws, entry := bindingProject(t)
	c := clientHarness(t)
	c.window.ws = ws
	t.Cleanup(c.window.Close)
	if err := c.window.cx.Storage().SetItem(clientPathKey(host), fixtureClient(t, t.TempDir(), host)); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Truncate(time.Second).UnixMilli()
	stamp := func(ms int64) int64 {
		if ms < 0 {
			return 0
		}
		return base + ms
	}
	pointer := filepath.Join(ws.path, ".specrune/.runtime/sessions", host+"_"+id+".json")
	var seen string
	if tc.bound >= 0 {
		seen = time.UnixMilli(stamp(tc.bound)).UTC().Format(time.RFC3339Nano)
	}
	originalPointer := fmt.Sprintf(`{"current_task":"demo","last_seen_at":%q}`, seen)
	bindingFile(t, pointer, originalPointer)
	touched := time.UnixMilli(stamp(tc.created) + 1000)
	if err := os.Chtimes(pointer, touched, touched); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(c.window.data, "runs")
	report := runner.Run{ID: "run-original", Name: "Relay", Workspace: ws.path, WorkspaceID: workspaceGeneration(ws),
		Task: entry.ID, Generation: entry.Generation, Status: "finished", Started: base,
		Steps: []runner.Result{{Name: "step", Host: host, Role: "implement", Status: "finished",
			Session: id, SessionAt: stamp(tc.sessionAt), EndedAt: stamp(tc.endedAt)}}}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(dir, report.ID+".json"), string(raw))
	appendReply := resumeStore(t, ws.path, host, id, stamp(tc.created))
	appendReply(stamp(tc.created) + 50)
	bound, err := ws.boundSessions()
	if err != nil || (len(bound) == 1 && bound[0].Unavailable == "") != tc.external {
		t.Errorf("external picker returned %d rows, want selectable=%v, err=%v", len(bound), tc.external, err)
	}
	recent, err := ws.recentSessions(dir)
	if err != nil || (len(recent) == 1) != tc.saved {
		t.Errorf("history picker returned %d rows, want selectable=%v, err=%v", len(recent), tc.saved, err)
	}
	detail, err := ws.history(dir, report.ID)
	if err != nil || (detail.(*historyDetail).Steps[0].Unavailable == "") != tc.saved {
		t.Errorf("history availability differs from original stage, err=%v", err)
	}
	ext := boundSession{Host: host, Session: id, Task: entry.ID, Generation: entry.Generation}
	for _, in := range []continuation{{External: &ext}, {Report: report.ID}} {
		in.Root, in.Prompt = ws.path, "continue"
		want := tc.saved
		if in.External != nil {
			want = tc.external
		}
		if !want {
			rejectResume(t, c, in)
			continue
		}
		p := executionPlan{continuing: &in}
		if err := p.resolve(ws, dir); err != nil {
			t.Fatal("valid session rejected", err)
		}
		if tc.saved && tc.external {
			appendReply(p.resumeProof.Updated + 1000)
			if err := p.load(t.Context(), ws, nil); err == nil {
				t.Fatal("a new reply reused prior consent")
			}
			p = executionPlan{continuing: &in}
			if err := p.resolve(ws, dir); err != nil {
				t.Fatal("new consent rejected after an append", err)
			}
			if err := p.build(ws, dir, nil, nil).Bind(t.Context(), 0, id); err != nil {
				t.Fatal("same session refused at send boundary", err)
			}
			bindingFile(t, pointer, `{"current_task":"changed"}`)
			if err := p.load(t.Context(), ws, nil); err == nil {
				t.Fatal("changed task reused prior consent")
			}
			bindingFile(t, pointer, originalPointer)
		}
	}
}

// A stale webview may still submit the old selection directly. It must not
// even reach confirmation, let alone start a client or submit a prompt.
func rejectResume(t *testing.T, c clientScreen, in continuation) {
	t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var done bool
	c.window.handle(web.Request{Cmd: "studio_continue", Args: raw}, func(_ any, e error) { done, err = true, e })
	c.WaitUntil(3*time.Second, func() bool { return done || len(c.Alerts()) != 0 })
	want := evidence.ErrSessionUnknown
	if in.External != nil {
		want = errExternal
	}
	if !done || !errors.Is(err, want) || c.window.job != nil || c.window.run != nil {
		t.Errorf("stale studio_continue reached confirmation or execution: external=%v, err=%v", in.External != nil, err)
		if !done {
			c.Answer(1)
		}
	}
}
