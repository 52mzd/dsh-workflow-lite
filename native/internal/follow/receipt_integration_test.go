//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package follow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

type receiptRPC func(string, map[string]string, any)

func observedRuns(t *testing.T, rpc receiptRPC) map[string]string {
	t.Helper()
	var graphs struct {
		Workflows []struct{ SourceRef, SourceKey string }
	}
	rpc("graph/list", nil, &graphs)
	byKey := map[string]string{}
	for _, graph := range graphs.Workflows {
		byKey[graph.SourceKey] = graph.SourceRef
	}
	var runs struct {
		Instances []struct{ ID, SourceKey, Session string }
	}
	rpc("run/list", nil, &runs)
	ids := map[string]string{}
	for _, run := range runs.Instances {
		ref := byKey[run.SourceKey]
		if ref == "" || run.Session != "" || run.ID == "" || ids[ref] != "" {
			t.Fatal("unknown or controllable run", run)
		}
		ids[ref] = run.ID
	}
	return ids
}

type observedEvent struct{ Node, Event, Verdict string }

type observedState struct {
	Nodes map[string]struct {
		Status string
		Round  int
	}
	Log []observedEvent
}

func loadObservedState(t *testing.T, rpc receiptRPC, id string) observedState {
	t.Helper()
	if id == "" {
		t.Fatal("missing observed instance")
	}
	var run struct{ State observedState }
	rpc("run/load", map[string]string{"id": id}, &run)
	return run.State
}

func (s observedState) starts() []string {
	var started []string
	for _, item := range s.Log {
		if item.Event == "start" {
			started = append(started, item.Node)
		}
	}
	return started
}

func checkObservedReview(t *testing.T, rpc receiptRPC, id string) {
	t.Helper()
	state := loadObservedState(t, rpc, id)
	review := state.Nodes["2.2"]
	if review.Round != 2 || review.Status != "done" || !slices.Equal(state.starts(), []string{"2.1", "2.2", "2.3", "2.2"}) {
		t.Fatal("lost review history", state)
	}
}

func TestReceiptsDriveOnlyConfirmedUpstreamProgress(t *testing.T) {
	p := newReceiptProject(t)
	pi := p.bind(t, "pi_main", "alpha")
	oc := p.bind(t, "opencode_second", "beta")
	rpc := feedRPCWith(t, p.root, p.feed)
	p.visit(pi, "2.1", "failed", "", 0)
	p.visit(oc, "2.2", "", "", 0)
	if len(observedRuns(t, rpc)) != 0 {
		t.Fatal("failure or pending review created a run")
	}
	p.visit(pi, "2.1", "succeeded", "", 0)
	p.visit(oc, "2.1", "succeeded", "", 0)
	ids := observedRuns(t, rpc)
	if len(ids) != 2 || ids[pi.TaskRef] == ids[oc.TaskRef] {
		t.Fatal(ids)
	}
	for _, owner := range []receipts.Event{pi, oc} {
		p.visit(owner, "2.2", "succeeded", "red", 1)
		p.visit(owner, "2.3", "succeeded", "", 0)
		p.visit(owner, "2.2", "succeeded", "green", 2)
	}
	for range 2 {
		current := observedRuns(t, rpc)
		for ref, id := range ids {
			if current[ref] != id {
				t.Fatal("run changed", ref)
			}
			checkObservedReview(t, rpc, id)
		}
	}
	pi.Kind = "stop"
	p.add(pi)
	if remaining := observedRuns(t, rpc); len(remaining) != 1 || remaining[oc.TaskRef] != ids[oc.TaskRef] {
		t.Fatal("other client lost", remaining)
	}
	saved := p.window
	p.window.Schema = 2
	if len(observedRuns(t, rpc)) != 0 {
		t.Fatal("unknown protocol retained live run")
	}
	p.window = saved
	checkObservedReview(t, rpc, ids[oc.TaskRef])
	p.bind(t, "opencode_second", "beta")
	if len(observedRuns(t, rpc)) != 0 {
		t.Fatal("inherited the prior run on reconnect")
	}
}

// Use the candidate CLI in a temporary downstream repository. The RPC
// transport and command-line task operations are real, the host lifecycle
// notifications are deterministic fixtures.
func TestReceiptCLIBindingsAndUpstream(t *testing.T) {
	exerciseReceiptCLI(t, "native")
}

func TestReceiptCLITDD(t *testing.T) {
	exerciseReceiptCLI(t, "tdd")
}

func exerciseReceiptCLI(t *testing.T, template string) {
	cli := os.Getenv("WL_TEST_RECEIPTS_CLI")
	if cli == "" {
		t.Skip("set WL_TEST_RECEIPTS_CLI to a trusted SpecRune CLI with workflow.read v1")
	}
	if !filepath.IsAbs(cli) {
		t.Fatal("absolute fixture CLI required")
	}
	root, _ := fixture(t)
	sub := filepath.Join(root, "source", "ui")
	if err := os.MkdirAll(sub, 0700); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	run := func(folder, key, input string, args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), cli, args...)
		cmd.Dir = folder
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "USERPROFILE=" + home, "SPECRUNE_CONTEXT_ID=" + key, "SPECRUNE_AUTO_UPDATE=0"}
		cmd.Stdin = strings.NewReader(input)
		raw, err := cmd.Output()
		if err != nil {
			t.Fatal("candidate CLI", args[0], err)
		}
		return raw
	}
	run(root, "", "", "init", "--developer", "fixture", "--type", "fullstack", "--tracker", "local", "--json")
	if template != "native" {
		run(root, "", "", "workflow", "--template", template, "--force")
	}
	push := func(key, kind string, fields map[string]any) {
		t.Helper()
		params := map[string]any{"repoRoot": root, "contextKey": key, "kind": kind}
		for k, v := range fields {
			params[k] = v
		}
		body, _ := json.Marshal(map[string]any{"id": 1, "method": "workflow.record", "params": params})
		frame := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
		answer := run(sub, "", frame, "hook-serve")
		_, data, ok := strings.Cut(string(answer), "\r\n\r\n")
		var reply struct {
			ID, Protocol int
			Error        json.RawMessage
		}
		if !ok || json.Unmarshal([]byte(data), &reply) != nil || reply.ID != 1 || reply.Protocol != 1 || len(reply.Error) != 0 {
			t.Fatal("receipt rejected", kind)
		}
	}
	tasks := filepath.Join(root, ".specrune/tasks")
	keys := []string{"pi_fixture01", "opencode_fixture02"}
	names := map[string]string{}
	resolve := func(context.Context) (string, error) { return cli, nil }
	reader := receipts.New(resolve)
	defer reader.Close()
	feed := NewObservedFeed(reader)
	rpc := feedRPCWith(t, root, feed)
	for _, key := range keys {
		host, _, _ := strings.Cut(key, "_")
		slug := host + "-fixture"
		run(sub, key, "", "task", "create", "Shared title", "--slug", slug, "--description", "isolated", "--no-start", "--base-branch", "main")
		dirs, err := os.ReadDir(tasks)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range dirs {
			if strings.HasSuffix(d.Name(), "-"+slug) {
				names[key] = d.Name()
			}
		}
		name := names[key]
		if name == "" {
			t.Fatal("task not found")
		}
		run(sub, key, "", "task", "set-decompose", name, "Single fixture")
		run(sub, key, "", "task", "start", name, "--allow-empty-context")
		if _, ok := feed.LiveBindings(root, keys)[key]; ok {
			t.Fatal("pointer selected before heartbeat")
		}
		push(key, "active", nil)
		run(sub, key, "", "context", "--mode", "phase", "--step", "2.1")
	}
	all := feed.LiveBindings(root, keys)
	if len(all) != 2 || len(ReceiptActivity(t.Context(), reader, root)) != 2 || len(feed.LiveBindings(root, []string{"pi_missing"})) != 0 || len(observedRuns(t, rpc)) != 0 {
		t.Fatal("wrong selection or guide created progress", all)
	}
	if all[keys[0]].Generation == all[keys[1]].Generation {
		t.Fatal("tasks share generation")
	}
	for _, key := range keys {
		single := feed.LiveBindings(root, []string{key})
		if len(single) != 1 || single[key].ID != names[key] || single[key].Generation != all[key].Generation {
			t.Fatal("wrong task", single)
		}
	}
	steps := []string{"2.1", "2.1", "2.2", "2.3", "2.2"}
	if template == "tdd" {
		steps = []string{"2.1", "2.2", "2.3", "2.4", "2.5", "2.4"}
	}
	review := steps[len(steps)-1]
	var ids map[string]string
	for i, step := range steps {
		for j, key := range keys {
			operation := fmt.Sprintf("%032x", i*10+j+1)
			action, outcome := "tool", "succeeded"
			if step == review {
				action = "review"
			}
			if i == 0 {
				outcome = "failed"
			}
			push(key, "begin", map[string]any{"action": action, "step": step, "operation": operation})
			if action == "review" {
				round, verdict := 1, "red"
				if i == len(steps)-1 {
					round, verdict = 2, "green"
				}
				file := filepath.Join(tasks, names[key], "review.md")
				ledger, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				_, err = fmt.Fprintf(ledger, "\n### Round %d\nReviewer: specrune-check\nOperation: %s\nCandidate: %s\nVerdict: %s\n", round, operation, verdict, verdict)
				if closeErr := ledger.Close(); err != nil || closeErr != nil {
					t.Fatal(err, closeErr)
				}
			}
			push(key, "end", map[string]any{"operation": operation, "outcome": outcome})
		}
		current := observedRuns(t, rpc)
		if i == 0 && len(current) != 0 {
			t.Fatal("failure created a run")
		}
		if i == 1 {
			ids = current
		}
		if i > 0 && len(current) != 2 {
			t.Fatal("missing active task", current)
		}
		for ref, id := range ids {
			if current[ref] != id {
				t.Fatal("unstable run")
			}
		}
	}

	if template == "tdd" {
		for _, key := range keys {
			e := feed.LiveBindings(root, keys)[key]
			state := loadObservedState(t, rpc, ids[e.Ref])
			if e.Receipt != "review-green" || e.ReceiptStep != review || e.ReceiptRound != 2 ||
				state.Nodes[review].Round != 2 || state.Nodes[review].Status != "done" ||
				!slices.Equal(state.starts(), steps[1:]) {
				t.Fatal("lost TDD implementation, refactor or review history", state)
			}
			push(key, "stop", nil)
		}
		if len(observedRuns(t, rpc)) != 0 {
			t.Fatal("TDD history survived stop")
		}
		checkOrdinaryReviewTool(t, rpc, keys, all, push)
		return
	}

	t.Run("pending", func(t *testing.T) {
		// A crash left just one version unconfirmed, without changing
		// its pointer, its heartbeat, or the receipt window.
		before := feed.LiveBindings(root, keys)
		unconfirmedSession(t, root, keys[0])
		bindings := feed.LiveBindings(root, keys)
		active := ReceiptActivity(t.Context(), reader, root)
		current := observedRuns(t, rpc)
		peer := all[keys[1]]
		if len(bindings) != 1 || bindings[keys[1]].Ref != peer.Ref ||
			len(active) != 1 || active[0].Host != peer.Host ||
			len(current) != 1 || current[peer.Ref] != ids[peer.Ref] {
			t.Fatalf("unconfirmed pointer selected or peer lost: bindings=%d activity=%d derived=%d", len(bindings), len(active), len(current))
		}
		if feed.ReceiptsCurrent(t.Context(), root, before[keys[0]]) || !feed.ReceiptsCurrent(t.Context(), root, before[keys[1]]) {
			t.Fatal("pre-publication confirmation missed the affected session")
		}
		checkObservedReview(t, rpc, ids[peer.Ref])
	})
	t.Run("repeat", func(t *testing.T) {
		key := keys[0]
		run(sub, key, "", "task", "start", names[key], "--allow-empty-context")
		bindings := feed.LiveBindings(root, keys)
		current := observedRuns(t, rpc)
		ref := all[key].Ref
		if len(bindings) != 2 || bindings[key].ReceiptRound != 2 || len(current) != 2 || current[ref] != ids[ref] {
			t.Fatalf("idempotent start dropped current run: bindings=%d derived=%d", len(bindings), len(current))
		}
		checkObservedReview(t, rpc, ids[ref])
	})
	// Leave one observer at the first binding until after the peer writes.
	prior := receipts.New(resolve)
	defer prior.Close()
	priorFeed := NewObservedFeed(prior)
	if priorFeed.LiveBindings(root, keys)[keys[0]].ReceiptRound != 2 {
		t.Fatal("missing original binding")
	}
	for _, key := range keys {
		e := feed.LiveBindings(root, keys)[key]
		if e.Receipt != "review-green" || e.ReceiptRound != 2 {
			t.Fatal("no second verdict", e)
		}
		checkObservedReview(t, rpc, ids[e.Ref])
		t.Logf("%s task=%s generation=%s instance=%s reviews=%d", e.Host, e.ID, e.Generation, ids[e.Ref], e.ReceiptRound)
		push(key, "stop", nil)
	}
	if len(ReceiptActivity(t.Context(), reader, root)) != 0 || len(observedRuns(t, rpc)) != 0 {
		t.Fatal("stale progress after disconnect")
	}

	t.Run("unscoped", func(t *testing.T) {
		checkUnscopedResults(t, rpc, root, feed, keys, push)
	})
	t.Run("alias", func(t *testing.T) {
		key := keys[0]
		alias := strings.ToUpper(names[key])
		actual, err := os.Stat(filepath.Join(tasks, names[key]))
		if err != nil {
			t.Fatal(err)
		}
		upper, err := os.Stat(filepath.Join(tasks, alias))
		if os.IsNotExist(err) {
			t.Skip("case-sensitive volume")
		}
		if err != nil || !os.SameFile(upper, actual) {
			t.Fatal("alias does not resolve to the same physical task", err)
		}
		run(sub, key, "", "task", "start", alias, "--allow-empty-context")
		push(key, "active", nil)
		run(sub, key, "", "context", "--mode", "phase", "--step", "2.1")
		bindings := feed.LiveBindings(root, keys)
		if len(bindings) != 1 || bindings[key].Ref != all[key].Ref || bindings[key].ID != names[key] ||
			len(ReceiptActivity(t.Context(), reader, root)) != 1 {
			t.Fatalf("physical task alias lost its canonical binding: bindings=%d", len(bindings))
		}
	})

	t.Run("restored directory", func(t *testing.T) {
		// No other task is ever bound on this session. Moving the entire
		// folder leaves the old pointer's timestamps and identity intact.
		key, peer := keys[0], keys[1]
		dir := filepath.Join(root, ".specrune", ".runtime", "sessions")
		move := func(from, to string) {
			t.Helper()
			if err := os.Rename(from, to); err != nil {
				t.Fatal(err)
			}
		}
		move(dir, dir+".first")
		run(sub, key, "", "task", "start", names[key], "--allow-empty-context")
		push(key, "active", nil)
		op := fmt.Sprintf("%032x", 501)
		push(key, "begin", map[string]any{"action": "tool", "step": "1.1", "operation": op})
		push(key, "end", map[string]any{"operation": op, "outcome": "succeeded"})
		before := feed.LiveBindings(root, keys)[key]
		if before.ReceiptStep != "1.1" || len(observedRuns(t, rpc)) != 1 {
			t.Fatal("new binding not observed")
		}
		move(dir, dir+".second")
		move(dir+".first", dir)
		cold := receipts.New(resolve)
		defer cold.Close()
		other := NewObservedFeed(cold)
		if len(ReceiptActivity(t.Context(), cold, root)) != 0 || feed.ReceiptsCurrent(t.Context(), root, before) ||
			len(feed.LiveBindings(root, keys)) != 0 || len(observedRuns(t, rpc)) != 0 {
			t.Error("restored directory captured the second binding")
		}
		// The peer rewrites the folder metadata without confirming Pi.
		run(sub, peer, "", "task", "start", names[peer], "--allow-empty-context")
		push(peer, "active", nil)
		late := receipts.New(resolve)
		defer late.Close()
		observers := map[string]*Feed{
			"second binding": feed, "restored directory": other,
			"first binding": priorFeed, "after peer": NewObservedFeed(late),
		}
		for name, f := range observers {
			if live := f.LiveBindings(root, keys); len(live) != 1 || live[peer].Ref != all[peer].Ref {
				t.Errorf("%s: expected peer alone, got %d bindings and local step %q", name, len(live), live[key].ReceiptStep)
			}
		}
		push(key, "active", nil)
		for name, f := range observers {
			if live := f.LiveBindings(root, keys); len(live) != 2 || live[key].ReceiptStep != "" || live[key].ReceiptSource == before.ReceiptSource {
				t.Errorf("%s: fresh pulse did not start an independent run", name)
			}
		}
		if len(observedRuns(t, rpc)) != 0 {
			t.Fatal("restored binding inherited a visit")
		}
	})
}

// Reproduce SpecRune's interrupted pointer publication for a real CLI. The
// production observer delegates the interpretation of this marker to the CLI.
func unconfirmedSession(t *testing.T, root, key string) {
	t.Helper()
	sessions := filepath.Join(root, ".specrune", ".runtime", "sessions")
	file := filepath.Join(sessions, key+".json")
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	id, _ := evidence.DirectoryIdentity(f)
	var volume, index uint64
	if _, err := fmt.Sscanf(id, "%d:%d:", &volume, &index); err != nil {
		t.Fatal(err)
	}
	fileID := fmt.Sprintf("%d/%d", volume, index)
	if runtime.GOOS == "windows" {
		fileID = fmt.Sprintf("%d/%d/%d", volume, index>>32, uint32(index))
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	version := evidence.WorkflowHash(fileID + "/" + info.ModTime().UTC().Format(time.RFC3339Nano) + "/" + string(raw))
	marker := sessions + ".pending.json"
	data := fmt.Sprintf(`{"schema":1,"versions":{%q:true}}`, version)
	if err := os.WriteFile(marker, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		got, err := os.ReadFile(marker)
		after, statErr := os.Stat(file)
		if err != nil || string(got) != data || statErr != nil || !os.SameFile(info, after) || !info.ModTime().Equal(after.ModTime()) {
			t.Error("read-only observer recovered or rewrote the pending session")
		}
		if err := os.Remove(marker); err != nil {
			t.Error(err)
		}
	})
}

// In the TDD workflow 2.4 requires a ledger. An actual 2.5 result still
// proves its own visit, even when no review was observed.
func checkOrdinaryReviewTool(t *testing.T, rpc receiptRPC, keys []string, all map[string]Entry, push func(string, string, map[string]any)) {
	t.Helper()
	for i, step := range []string{"2.4", "2.5"} {
		for j, key := range keys {
			if i == 0 {
				push(key, "active", nil)
			}
			op := fmt.Sprintf("%032x", 100+i*10+j)
			push(key, "begin", map[string]any{"action": "tool", "step": step, "operation": op})
			push(key, "end", map[string]any{"operation": op, "outcome": "succeeded"})
		}
		ids := observedRuns(t, rpc)
		if i == 0 {
			if len(ids) != 0 {
				t.Fatal("ordinary tool created a TDD review")
			}
			continue
		}
		for _, key := range keys {
			state := loadObservedState(t, rpc, ids[all[key].Ref])
			if state.Nodes["2.4"].Round != 0 || !slices.Equal(state.starts(), []string{"2.5"}) ||
				slices.ContainsFunc(state.Log, func(item observedEvent) bool { return item.Node == "2.4" }) {
				t.Fatal("a repair created an unverified review", state)
			}
		}
	}
}

// The first client's unscoped operation started before the failure. The
// second client's operation starts after it. Neither one reopens 2.1.
func checkUnscopedResults(t *testing.T, rpc receiptRPC, root string, feed *Feed, keys []string, push func(string, string, map[string]any)) {
	t.Helper()
	unscoped := func(i int) string { return fmt.Sprintf("%032x", 200+i) }
	for i, key := range keys {
		push(key, "active", nil)
		for j, step := range []string{"2.1", "2.3"} {
			outcome := "succeeded"
			if j == 1 {
				outcome = "failed"
				if i == 0 {
					push(key, "begin", map[string]any{"action": "tool", "operation": unscoped(i)})
				}
			}
			op := fmt.Sprintf("%032x", 300+i*10+j)
			push(key, "begin", map[string]any{"action": "tool", "step": step, "operation": op})
			push(key, "end", map[string]any{"operation": op, "outcome": outcome})
		}
	}
	check := func() {
		t.Helper()
		ids := observedRuns(t, rpc)
		bindings := feed.LiveBindings(root, keys)
		for _, key := range keys {
			e := bindings[key]
			state := loadObservedState(t, rpc, ids[e.Ref])
			if e.Receipt != "failed" || e.ReceiptStep != "2.3" || state.Nodes["2.1"].Status != "done" ||
				!slices.Equal(state.starts(), []string{"2.1"}) {
				t.Fatal("unscoped tool changed the settled stage", e.Receipt, e.ReceiptStep, state)
			}
		}
	}
	check()
	for i, key := range keys {
		if i != 0 {
			push(key, "begin", map[string]any{"action": "tool", "operation": unscoped(i)})
		}
		push(key, "end", map[string]any{"operation": unscoped(i), "outcome": "succeeded"})
	}
	check()
	for _, key := range keys {
		push(key, "stop", nil)
	}
}
