//go:build upstream && darwin && !ios

package webstudio

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Opt in with WL_TEST_RECEIPT_APP (the .app), WL_TEST_PI and WL_TEST_OPENCODE.
// Only the bundled Node services and the two headless clients are started.
// Every workflow event comes from a real CLI or its installed host adapter.
func TestPackagedReceiptClients(t *testing.T) {
	for _, host := range []string{"pi", "opencode"} {
		t.Run(host, func(t *testing.T) {
			c := withReceiptClient(t, host, func(t *testing.T, ctx context.Context, c receiptClient) {
				check := receiptMonitor(t, ctx, c)
				check(c)
			})
			if host == "pi" {
				c.checkUntrusted(t)
			}
		})
	}
	t.Run("both", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
		defer cancel()
		clients := receiptClients(t, ctx, "pi", "opencode")
		pi, oc := &clients[0], &clients[1]
		pi.bind(t, ctx)
		oc.bind(t, ctx)
		check := receiptMonitor(t, ctx, *pi)
		stopPi := pi.resume(t, ctx)
		check(*pi)
		stopOC := oc.resume(t, ctx)
		check(*oc, *pi)
		stopOC()
		check(*pi)
		stopPi()
		check()
	})
}

// Hold the original session on its second turn, after its bound heartbeat.
// The inspector may complete and archive this private task before release.
func withReceiptClient(t *testing.T, host string, inspect func(*testing.T, context.Context, receiptClient)) receiptClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	c := receiptClients(t, ctx, host)[0]
	c.bind(t, ctx)
	stop := c.resume(t, ctx)
	inspect(t, ctx, c)
	stop()
	return c
}

// Pi 1.6.0 sets projectTrustOverride=false for this invocation only.
// Resume the bound session so an unsolicited heartbeat would be visible.
func (c receiptClient) checkUntrusted(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	before := c.window(t, ctx)
	first := len(c.model.Requests())
	stop := c.shell("--no-approve", "--continue").start(t, ctx, "untrusted", "pwd")
	requests := c.model.Requests()
	if len(requests) != first+2 || !strings.Contains(requests[first], "external-first-result") {
		t.Fatal("Pi trust control did not resume the existing conversation")
	}
	requireToolOutput(t, requests[first+1], "pwd", filepath.Join(c.root, "sub"))
	if len(follow.ReceiptActivity(ctx, c.reader, c.root)) != 0 {
		t.Fatal("untrusted Pi project selected a task")
	}
	stop()
	if after := c.window(t, ctx); after.Epoch != before.Epoch || after.Seq != before.Seq {
		t.Fatal("untrusted Pi project published new receipts")
	}
	t.Log("Pi resumed without project trust, no new receipts or active binding")
}

func (c receiptClient) shell(options ...string) externalClient {
	return externalClient{host: c.host, exe: c.exe, root: filepath.Join(c.root, "sub"), model: c.model, options: options}
}

func (c receiptClient) window(t *testing.T, ctx context.Context) receipts.Window {
	t.Helper()
	w, err := c.reader.Read(ctx, c.root)
	if err != nil {
		t.Fatal(c.host, "packaged workflow.read", err)
	}
	return w
}

// Check the tool's own result. A matching string in the injected context
// or in a model request alone does not identify the CLI selected by PATH.
func requireToolOutput(t *testing.T, request, command, want string) {
	t.Helper()
	var messages []struct {
		Role    string
		Content json.RawMessage
	}
	if err := json.Unmarshal([]byte(request), &messages); err != nil {
		t.Fatal(err)
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != "tool" {
			continue
		}
		if strings.Contains(string(messages[i].Content), want) {
			return
		}
		break
	}
	t.Fatalf("unexpected result from %q", command)
}

func (c *receiptClient) bind(t *testing.T, ctx context.Context) {
	t.Helper()
	shell := c.shell()
	if c.host == "pi" {
		shell = c.shell("--approve")
	}
	stop := shell.start(t, ctx, "bind", "specrune task start "+c.ref, "which specrune", shellPhase+"2.1")
	requests := c.model.Requests()
	if len(requests) != 4 || !strings.Contains(requests[0], "specrune-hook-injected") {
		t.Fatal(c.host, "missing initial plugin context or tool calls")
	}
	requireToolOutput(t, requests[2], "which specrune", c.cli)
	candidates, err := follow.BindingCandidates(c.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range candidates {
		if b.Host == c.host && b.Entry.Ref == c.ref {
			if c.key != "" {
				t.Fatal(c.host, "multiple bindings")
			}
			c.key, err = follow.ObservedKey(c.host, b.Session)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if c.key == "" {
		t.Fatal(c.host, "task start did not bind its native session")
	}
	// The activity at startup is for the unbound run. A late successful
	// task-start result must remain paired with that same unbound request.
	w := c.window(t, ctx)
	var active, bind, start, guide receipts.Event
	for _, e := range w.Events {
		if e.Host != c.host {
			continue
		}
		if e.Session != evidence.WorkflowHash(c.key) {
			t.Fatal(c.host, "receipt belongs to another native session")
		}
		switch e.Kind {
		case "active":
			active = e
		case "bind":
			bind = e
		case "end":
			if e.TaskRef == "" && e.Outcome == "succeeded" {
				start = e
			}
		case "guide":
			guide = e
		}
	}
	if active.Seq == 0 || active.TaskRef != "" || start.Run != active.Run || start.BeginSeq <= active.Seq || start.BeginSeq >= bind.Seq ||
		start.Seq <= bind.Seq || bind.Run == active.Run || bind.TaskRef != c.ref || guide.Run != bind.Run || guide.Step != "2.1" {
		t.Fatalf("%s unexpected first turn: active=%d bind=%d start=%d guide=%d", c.host, active.Seq, bind.Seq, start.Seq, guide.Seq)
	}
	if len(follow.ReceiptActivity(ctx, c.reader, c.root)) != 0 {
		t.Fatal("pre-binding activity selected a task")
	}
	stop()
	c.stopped(t, ctx, bind.Run)
	t.Logf("%s loaded, task bound from subdirectory, guide only, first turn stopped", c.host)
}

func (c receiptClient) stopped(t *testing.T, ctx context.Context, run string) {
	t.Helper()
	w := c.window(t, ctx)
	for _, e := range w.Events {
		if e.Kind == "stop" && e.Host == c.host && e.Session == evidence.WorkflowHash(c.key) && e.Run == run &&
			e.TaskRef == c.ref && len(follow.NewObservedFeed(c.reader).LiveBindingsContext(ctx, c.root, []string{c.key})) == 0 {
			return
		}
	}
	t.Fatal(c.host, "missing stop or stale active task")
}

func (c receiptClient) resume(t *testing.T, ctx context.Context) func() {
	t.Helper()
	shell := c.shell("--approve", "--continue")
	if c.host == "opencode" {
		shell = c.shell("--session", strings.TrimPrefix(c.key, "opencode_"))
	}
	first := len(c.model.Requests())
	stop := shell.start(t, ctx, "resume", shellPhase+"2.2", "exit 7")
	requests := c.model.Requests()
	if len(requests) != first+3 || !strings.Contains(requests[first], "external-first-result") {
		t.Fatal(c.host, "lost the first turn on reconnect")
	}
	w := c.window(t, ctx)
	var active, guide, failed receipts.Event
	for _, e := range w.Events {
		if e.Host != c.host || e.Session != evidence.WorkflowHash(c.key) || e.TaskRef != c.ref {
			continue
		}
		switch e.Kind {
		case "active":
			active = e
		case "guide":
			guide = e
		case "end":
			if e.Outcome == "failed" {
				failed = e
			}
		}
	}
	row := follow.NewObservedFeed(c.reader).LiveBindingsContext(ctx, c.root, []string{c.key})[c.key]
	if active.Seq == 0 || guide.Step != "2.2" || guide.Run != active.Run || failed.Run != active.Run || failed.BeginSeq <= guide.Seq ||
		!row.Active || row.Ref != c.ref || row.Receipt != "failed" || row.ReceiptStep != "" || row.ReceiptRound != 0 {
		t.Fatalf("%s invalid resumed turn: active=%d guide=%d failed=%d status=%s step=%s", c.host, active.Seq, guide.Seq, failed.Seq, row.Receipt, row.ReceiptStep)
	}
	t.Logf("%s resumed, sequence=%d, bound activity, guide and failed tool without a completed step", c.host, w.Seq)
	return func() {
		t.Helper()
		// A foreground inspector may already have finished the task. Only
		// a terminal fact *before* release can replace the usual stop.
		for _, e := range c.window(t, ctx).Events {
			if e.TaskRef == c.ref && e.Generation == active.Generation && (e.Kind == "archive" || e.Kind == "finish") {
				stop()
				return
			}
		}
		stop()
		c.stopped(t, ctx, active.Run)
	}
}

// In a registered worktree, only verified receipt owners reach the monitor.
// The latest live owner drives selection. Ending it restores the other one.
func receiptMonitor(t *testing.T, ctx context.Context, c receiptClient) func(...receiptClient) {
	t.Helper()
	h, err := upstream.Start(c.node, filepath.Join(filepath.Dir(c.panel), "runtime", "workflow.mjs"), c.data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	reg := launcherRegistry{roots: []string{c.root}, receipts: c.reader}
	feed := follow.NewObservedFeed(c.reader)
	m := launcherReader{root: c.root, runs: filepath.Join(c.data, "runs"), host: h, feed: feed}
	return func(want ...receiptClient) {
		t.Helper()
		targets := reg.discover(ctx, nil, reg.receiptRoots(nil))
		if len(want) == 0 {
			if len(targets) != 0 {
				t.Fatal("stopped clients still selected a monitor target")
			}
			return
		}
		if len(targets) != 1 || targets[0].root != c.root || targets[0].temporary || len(targets[0].sessions) != len(want) {
			t.Fatal("unexpected automatic monitor selection")
		}
		m.sessions = targets[0].sessions
		live := feed.LiveBindingsContext(ctx, c.root, m.sessions)
		for i, owner := range want {
			row := live[owner.key]
			if row.Ref != owner.ref || row.Host != owner.host || row.Active != (i == 0) || row.ReceiptStep != "" {
				t.Fatal(owner.host, "wrong host, active task or guide treated as execution")
			}
		}
		selected := want[0]
		g := m.read(ctx)
		sameGeneration := g.Generation != "" && g.Generation == live[selected.key].Generation
		if g.Status != "active" || g.Root != selected.root || g.Ref != selected.ref || !sameGeneration {
			t.Fatalf("%s monitor selection: status=%s rootMatch=%t refMatch=%t generationMatch=%t",
				selected.host, g.Status, g.Root == selected.root, g.Ref == selected.ref, sameGeneration)
		}
		// The non-ring launcher selects the task before its first observed
		// step. A guide and a failed tool must leave the graph empty.
		if g.Current != "" || g.Steps == nil || len(g.Steps) != 0 || len(g.Edges) != 0 || g.Diagram != nil || len(g.Recent) != 0 {
			t.Fatalf("%s monitor before execution: current=%t stepsMissing=%t steps=%d edges=%d diagram=%t visits=%d",
				selected.host, g.Current != "", g.Steps == nil, len(g.Steps), len(g.Edges), g.Diagram != nil, len(g.Recent))
		}
	}
}
