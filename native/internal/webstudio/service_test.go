//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

type capture struct {
	last   upstream.Request
	result json.RawMessage
}

func (h *capture) Call(_ context.Context, r upstream.Request) (json.RawMessage, error) {
	h.last = r
	return h.result, nil
}
func (*capture) Close() error { return nil }

func TestRendererOnlyRequestsCurrentWorkspaceRPC(t *testing.T) {
	project := t.TempDir()
	ws, err := openWorkspace(project)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{"root":"other","request":{"method":"rpc","target":"graph/list"}}`,
		fmt.Sprintf(`{"root":%q,"request":{"method":"delivery","target":"graph/list"}}`, ws.path),
		fmt.Sprintf(`{"root":%q,"request":{"method":"launch","target":"graph/list"}}`, ws.path),
	} {
		if _, err := ws.rpc([]byte(raw)); err == nil {
			t.Fatal("accepted private request", raw)
		}
	}
	msg, err := ws.rpc([]byte(fmt.Sprintf(`{"root":%q,"request":{"method":"rpc","roots":["outside"],"sessions":[{"id":"bad"}],"target":"graph/list","args":{}}}`, ws.path)))
	if err != nil {
		t.Fatal(err)
	}
	h := new(capture)
	if _, err := ws.request(t.Context(), h, msg); err != nil {
		t.Fatal(err)
	}
	if h.last.Root != ws.path || len(h.last.Roots) != 1 || h.last.Roots[0] != ws.path || len(h.last.Sessions) != 0 {
		t.Fatal(h.last)
	}
}

func TestLaunchLoadsOriginalPlanAndChecksIdentity(t *testing.T) {
	ws, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	in := launch{Instance: "abc", Session: "local", Root: ws.path, Prompt: "from webview", Host: "dsh"}
	h := new(capture)
	respond := func(session string) {
		h.result = []byte(fmt.Sprintf(`{"instance":"abc","root":%q,"session":%q,"prompt":"from host"}`, ws.path, session))
	}
	respond("local")
	got, err := ws.plan(t.Context(), h, in)
	if err != nil || got.Prompt != "from host" || got.Host != in.Host || h.last.Method != "launch" {
		t.Fatal(err, got)
	}
	respond("other")
	if _, err := ws.plan(t.Context(), h, in); err == nil {
		t.Fatal("different session was accepted")
	}
}

func TestFolderReplacementRequiresNewPicker(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ws, err := openWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dir+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.snapshot(); err == nil {
		t.Fatal("followed a different project")
	}
	if _, err := ws.entries(); err == nil {
		t.Fatal("listed a replacement project")
	}
}

type blockedFeed struct {
	follow.Feed
	scans  int
	resume chan struct{}
}

func (f *blockedFeed) EntriesContext(_ context.Context, root string, _ ...string) ([]follow.Entry, error) {
	return []follow.Entry{{Title: root}}, nil
}

func (f *blockedFeed) ReadContext(_ context.Context, root string) ([]follow.Entry, []upstream.Session, error) {
	f.scans++
	seq := f.scans
	<-f.resume
	return nil, []upstream.Session{{Cwd: root, ID: fmt.Sprint(seq)}}, nil
}

func TestWorkspaceOnlySharesInFlightScans(t *testing.T) {
	ws, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		feed := &blockedFeed{resume: make(chan struct{})}
		ws.feed = feed
		var wg sync.WaitGroup
		for range 6 {
			wg.Go(func() {
				h := new(capture)
				_, err := ws.request(t.Context(), h, upstream.Request{Method: "rpc"})
				if err != nil || len(h.last.Sessions) != 1 || h.last.Sessions[0].ID != "1" || h.last.Sessions[0].Cwd != ws.path {
					t.Error(h.last, err)
				}
			})
		}
		synctest.Wait()
		if feed.scans != 1 {
			t.Fatalf("made %d concurrent full reads", feed.scans)
		}
		if rows, err := ws.entries(); err != nil || len(rows) != 1 || rows[0].Title != ws.path {
			t.Fatal("navigation waited for session history", rows, err)
		}
		close(feed.resume)
		wg.Wait()
		_, sessions, err := ws.snapshot()
		if err != nil || len(sessions) != 1 || sessions[0].ID != "2" || feed.scans != 2 {
			t.Fatal("reused a completed scan", sessions, err)
		}
	})
}

func TestWorkspaceReplacementDuringReadRejectsAllWaiters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "root")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ws, err := openWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		feed := &blockedFeed{resume: make(chan struct{})}
		ws.feed = feed
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				h := new(capture)
				_, err := ws.request(t.Context(), h, upstream.Request{Method: "rpc"})
				if err == nil || h.last.Method != "" {
					t.Error("transmitted stale project sessions", h.last)
				}
			})
		}
		synctest.Wait()
		if err := os.Rename(dir, dir+".old"); err != nil {
			t.Error(err)
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Error(err)
		}
		close(feed.resume)
		wg.Wait()
	})
}
