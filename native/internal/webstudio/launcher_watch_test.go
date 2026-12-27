//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

const launcherGuide = "#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix\n"

type launcherCacheProbe struct {
	*receiptStub
	check func()
}

func (p launcherCacheProbe) Cached() receipts.Cached {
	p.check()
	return receipts.Cached{}
}

func TestLauncherWatchBindingBeforeReread(t *testing.T) {
	ws, window := receiptProject(t, "pi")
	now := time.Now()
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(now)) // Align the virtual clock with the on-disk pointer.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		reads, checked := 0, false
		source := launcherCacheProbe{
			receiptStub: &receiptStub{read: func(context.Context, string) (receipts.Window, error) {
				reads++
				return window, nil
			}},
			check: func() {
				// Give the worker every chance to race the nonblocking cache check.
				synctest.Wait()
				checked = true
				if reads != 1 {
					t.Errorf("worker made %d reads before the binding check finished", reads)
				}
				cancel()
			},
		}
		changes := make(chan []launcherTarget, 1)
		changes <- []launcherTarget{{root: ws.path, host: "pi", sessions: []string{"pi_session-private"}, receipts: source}}
		watchLauncher(ctx, paths{data: t.TempDir()}, &capture{}, changes, func(s launcherSnapshot) {
			if s.sources[ws.path] != nil {
				t.Error("published an unverified binding")
			}
		})
		if !checked {
			t.Fatal("missing binding check")
		}
	})
}

func TestLauncherWatchProjectionLifetime(t *testing.T) {
	ws, entry := bindingProject(t)
	h := &capture{result: json.RawMessage(`{"steps":[],"edges":[]}`)}
	r := launcherReader{root: ws.path, generation: entry.Generation, runs: filepath.Join(t.TempDir(), "runs"), host: h}
	read := func() launcher.Project { return r.read(t.Context()) }
	if got := read(); got.Status != "uninitialized" || h.last.Method != "" {
		t.Fatal(got)
	}
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), launcherGuide)
	got := read()
	if got.Generation != entry.Generation || got.Task != entry.Title || got.Ref != entry.Ref || got.Status != "active" {
		t.Fatal(got)
	}
	if h.last.Method != "launcher" || h.last.Root != ws.path || len(h.last.Roots) != 1 || h.last.Roots[0] != ws.path {
		t.Fatal(h.last)
	}
	if _, err := ws.rpc([]byte(fmt.Sprintf(`{"root":%q,"request":{"method":"launcher","target":"graph/load"}}`, ws.path))); err == nil {
		t.Fatal("private launcher method accepted from renderer")
	}
	h.last = upstream.Request{}
	if read().Generation != entry.Generation || h.last.Method != "" {
		t.Fatal("unchanged inputs requested another projection")
	}

	// A relay started after the initial read reaches the hidden launcher
	// through the same on-disk completion history as the original canvas.
	run := managedFixture(ws, entry)
	run.Steps[0].Phases = []runner.Phase{{ID: "2.2", At: 110}}
	report, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(r.runs, run.ID+".json"), string(report))
	h.result = json.RawMessage(`{"root":"spoof","host":"codex","current":"2.2","steps":[{"id":"2.2","title":"Review","status":"running"}]}`)
	got = read()
	if got.Root != ws.path || got.Current != "2.2" || got.Status != "active" || len(h.last.Sessions) != 1 || h.last.Sessions[0].ID != "managed:"+entry.Generation {
		t.Fatal(got, h.last.Sessions)
	}
	h.result = json.RawMessage("null")
	r.refresh = time.Time{}
	if got = read(); got.Status != "offline" || got.Current != "2.2" || got.Issue == "" || got.Generation != entry.Generation {
		t.Fatal("lost previous snapshot on error", got)
	}
	h.result = json.RawMessage(`{"steps":[]}`)
	if got = read(); got.Status == "offline" || got.Issue != "" {
		t.Fatal("did not retry", got)
	}

	old := filepath.Join(ws.path, entry.Ref)
	if err := os.Rename(old, filepath.Join(ws.path, "removed")); err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(old, "task.json"), bindingTask)
	h.last = upstream.Request{}
	if got = read(); got.Generation != "" || got.Status != "chat" || h.last.Method != "" {
		t.Fatal("detached relay reused a replacement task", got, h.last.Method)
	}
	replacement, err := ws.entries()
	if err != nil || len(replacement) != 1 || replacement[0].Generation == entry.Generation {
		t.Fatal(replacement, err)
	}
	r.generation = replacement[0].Generation
	if got = read(); got.Generation != r.generation || h.last.Method != "launcher" || len(h.last.Sessions) != 0 {
		t.Fatal("new generation inherited old relay", got, h.last.Sessions)
	}
}

type launcherBlockedHost struct {
	capture
	block   string
	started chan struct{}
	stopped chan struct{}
}

func (h *launcherBlockedHost) Call(ctx context.Context, req upstream.Request) (json.RawMessage, error) {
	if req.Root == h.block {
		close(h.started)
		<-ctx.Done()
		close(h.stopped)
		return nil, ctx.Err()
	}
	return json.RawMessage(`{"steps":[]}`), nil
}

func TestLauncherWatchIndependentRootsAndCancellation(t *testing.T) {
	first, firstEntry := bindingProject(t)
	second, secondEntry := bindingProject(t)
	for _, ws := range []*workspace{first, second} {
		bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), launcherGuide)
	}
	host := &launcherBlockedHost{block: first.path, started: make(chan struct{}), stopped: make(chan struct{})}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	updates := make(chan []launcher.Project, 8)
	changes := make(chan []launcherTarget, 2)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		watchLauncher(ctx, paths{data: filepath.Dir(second.path)}, host, changes, func(s launcherSnapshot) { updates <- s.rows })
	}()
	wait := func(ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatal("watcher did not acknowledge subscription")
		}
	}
	read := func() []launcher.Project {
		t.Helper()
		select {
		case update := <-updates:
			return update
		case <-ctx.Done():
			t.Fatal("no update")
			return nil
		}
	}
	both := []launcherTarget{{root: first.path, host: "codex", generation: firstEntry.Generation}, {root: second.path, host: "dsh", generation: secondEntry.Generation}}
	changes <- both
	wait(host.started)
	loading, latest := read(), read()
	if len(loading) != 2 || loading[1].Status != "chat" || len(latest) != 2 || latest[0].Status != "chat" || latest[1].Status != "active" || latest[1].Root != second.path {
		t.Fatal(loading, latest)
	}
	changes <- both[1:]
	wait(host.stopped)
	if latest = read(); len(latest) != 1 || latest[0].Root != second.path || latest[0].Status != "active" {
		t.Fatal(latest)
	}
	close(changes)
	wait(stopped)
}

func TestLauncherWatchRefusesSwappedWorkspace(t *testing.T) {
	ws, _ := bindingProject(t)
	r := launcherReader{root: ws.path, runs: t.TempDir(), host: &capture{}}
	r.read(t.Context())
	old := ws.path + "-removed"
	if err := os.Rename(ws.path, old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(old) })
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), launcherGuide)
	if got := r.read(t.Context()); got.Status != "offline" || strings.Contains(got.Issue, ws.path) {
		t.Fatal(got)
	}
}

func TestLauncherWatchHistoryRequiresLiveBindingOrJob(t *testing.T) {
	ws, entry := bindingProject(t)
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), launcherGuide)
	saved := fmt.Sprintf(`{"task":{"repoRoot":%q,"taskRef":%q},"generation":%q,"session":"session-prior","steps":[{"id":"2.1","at":1000}],"currentStep":"2.1","cursor":{"seq":1,"time":1000},"document":{"nodes":[],"edges":[]}}`, ws.path, entry.Ref, entry.Generation)
	bindingFile(t, filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite/projections/demo.json"), saved)
	h := &capture{result: json.RawMessage(`{"host":"dsh","steps":[{"id":"2.1","title":"Implement"}],"current":"2.1"}`)}
	r := launcherReader{root: ws.path, runs: t.TempDir(), host: h}
	if got := r.read(t.Context()); got.Status != "chat" || len(got.Steps) != 0 || h.last.Method != "" {
		t.Fatal("historical graph surfaced for unrelated chat", got)
	}
	r.generation = entry.Generation
	if got := r.read(t.Context()); got.Status != "active" || len(got.Steps) != 1 || len(h.last.Sessions) != 1 {
		t.Fatal(got, h.last.Sessions)
	}
}

func TestLauncherLiveTaskSwitchClearsOfflineGraph(t *testing.T) {
	ws, _ := bindingProject(t)
	spec := filepath.Join(ws.path, ".specrune")
	bindingFile(t, filepath.Join(spec, "workflow.md"), launcherGuide)
	bindingFile(t, filepath.Join(spec, "tasks/new-task/task.json"), `{"title":"Latest","status":"in_progress"}`)
	current := filepath.Join(spec, ".runtime/sessions/codex_live.json")
	// A newer, idle session in this project must never override the live one.
	bindingFile(t, filepath.Join(spec, ".runtime/sessions/codex_idle.json"), `{"current_task":"new-task","last_seen_at":"2030-01-01T00:00:00Z"}`)
	bindingFile(t, current, `{"current_task":"demo","last_seen_at":"2026-01-01T00:00:00Z"}`)
	h := &capture{result: json.RawMessage(`{"steps":[{"id":"2.1"}],"current":"2.1"}`)}
	r := launcherReader{root: ws.path, runs: t.TempDir(), host: h, sessions: []string{"codex_live"}}
	if p := r.read(t.Context()); p.Task != "Relay" || p.Current != "2.1" {
		t.Fatal(p)
	}
	bindingFile(t, current, `{"current_task":"new-task"}`)
	h.result = json.RawMessage("null")
	if p := r.read(t.Context()); p.Status != "offline" || p.Ref != "" || p.Task != "" || p.Current != "" || len(p.Steps) > 0 {
		t.Fatal("stale graph shown for new task", p)
	}
	h.result = json.RawMessage(`{"steps":[{"id":"2.2"}],"current":"2.2"}`)
	if p := r.read(t.Context()); p.Task != "Latest" || p.Current != "2.2" {
		t.Fatal(p)
	}
}
