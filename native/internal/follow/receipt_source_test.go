//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

type receiptReaderFunc func(context.Context, string) (receipts.Window, error)

func (f receiptReaderFunc) Read(ctx context.Context, root string) (receipts.Window, error) {
	return f(ctx, root)
}

type receiptProject struct {
	root   string
	write  func(string, string)
	window receipts.Window
	feed   *Feed
	read   receiptReaderFunc
}

func workflowDirectory(t *testing.T, path string) string {
	t.Helper()
	dir, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	return evidence.WorkflowDirectoryID(dir)
}

func newReceiptProject(t *testing.T) *receiptProject {
	t.Helper()
	root, write := fixture(t)
	write("workflow.md", "#### 1.1 Plan\n#### 2.1 Work\n#### 2.2 Check\n#### 2.3 Repair\n")
	for _, slug := range []string{"alpha", "beta"} {
		write("tasks/"+slug+"/task.json", `{"title":"Same","status":"in_progress"}`)
	}
	identity := workflowDirectory(t, root)
	p := &receiptProject{root: root, write: write, window: receipts.Window{
		Repo: identity, Worktree: identity, Epoch: "F7IHL6B2NDRJHUFLG2U3GR3MJM", Schema: 1, First: 1, Reset: true,
	}}
	p.read = func(ctx context.Context, requested string) (receipts.Window, error) {
		if requested != root {
			return receipts.Window{}, receipts.ErrInvalid
		}
		return p.window, ctx.Err()
	}
	p.feed = NewObservedFeed(p.read)
	return p
}

func (p *receiptProject) bind(t *testing.T, key, slug string) receipts.Event {
	t.Helper()
	host, _, _ := strings.Cut(key, "_")
	ref := ".specrune/tasks/" + slug
	id := workflowDirectory(t, filepath.Join(p.root, ref))
	binding := evidence.WorkflowHash(fmt.Sprintf("%s-%d", key, p.window.Seq))
	raw, err := json.Marshal(struct {
		receiptPointer
		Seen string `json:"last_seen_at"`
	}{receiptPointer{Host: host, Owner: evidence.WorkflowHash(key), Ref: ref, Identity: id, Binding: binding}, time.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		t.Fatal(err)
	}
	p.write(pointer+key+".json", string(raw))
	e := receipts.Event{Source: "cli", Kind: "bind", Host: host, Session: evidence.WorkflowHash(key), Run: evidence.WorkflowHash(binding), TaskRef: ref, Generation: evidence.WorkflowHash("generation/" + id)}
	p.add(e)
	e.Source, e.Kind = "host", "active"
	p.add(e)
	return e
}

func (p *receiptProject) add(e receipts.Event) {
	p.window.Seq++
	e.Seq = p.window.Seq
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	if e.Kind == "active" {
		e.ExpiresAt = e.At.Add(90 * time.Second)
	}
	if e.Kind == "begin" {
		e.ExpiresAt = e.At.Add(30 * time.Minute)
	}
	p.window.Events = append(p.window.Events, e)
}

func (p *receiptProject) visit(owner receipts.Event, step, outcome, verdict string, round int) {
	e := owner
	e.Kind, e.Action, e.Step, e.Attempt = "begin", "tool", step, int(p.window.Seq)
	e.Operation = fmt.Sprintf("%032x", p.window.Seq)
	if verdict != "" {
		e.Action = "review"
	}
	p.add(e)
	if outcome == "" {
		return
	}
	e.Kind, e.Outcome, e.BeginSeq = "end", outcome, p.window.Seq
	p.add(e)
	if verdict != "" {
		e.Source, e.Kind, e.Round, e.Verdict = "ledger", "review", round, verdict
		e.At = p.window.Events[len(p.window.Events)-1].At
		p.add(e)
	}
}

func TestReceiptsRequireExactIndependentBindings(t *testing.T) {
	p := newReceiptProject(t)
	ctx := t.Context()
	pi := p.bind(t, "pi_main", "alpha")
	oc := p.bind(t, "opencode_session-main", "beta")
	p.visit(pi, "2.1", "succeeded", "", 0)
	p.visit(oc, "2.2", "succeeded", "red", 1)
	keys := []string{"pi_main", "opencode_session-main"}
	both := p.feed.LiveBindings(p.root, keys)
	a, b := both[keys[0]], both[keys[1]]
	if len(both) != 2 || a.ID != "alpha" || b.ID != "beta" || a.Generation == b.Generation || a.Active || !b.Active || b.Receipt != "review-red" || b.ReceiptRound != 1 {
		t.Fatal("wrong active task", both)
	}
	if len(ReceiptActivity(ctx, p.read, p.root)) != 2 || len(p.feed.LiveBindings(p.root, []string{"pi_main"})) != 1 || len(p.feed.LiveBindings(p.root, []string{"opencode_main", "pi_MAIN"})) != 0 {
		t.Fatal("session alias captured a task")
	}
	if len(NewFeed().LiveBindings(p.root, keys)) != 0 {
		t.Fatal("raw pointers bypassed the receipt source")
	}
	entries, rows, err := p.feed.Read(p.root)
	if err != nil || len(rows) != 2 || len(entries) != 2 {
		t.Fatal(err, entries, rows)
	}
	raw, _ := json.Marshal(entries)
	for _, secret := range []string{pi.Session, oc.Session, pi.Run, b.ReceiptSource, keys[0]} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("private identity in task list")
		}
	}
	for _, row := range rows {
		if !strings.HasPrefix(row.ID, "external:"+row.Host+"_") || row.Running || len(row.Steps) != 0 || strings.Contains(row.ID, "main") {
			t.Fatal("exposed a client", row)
		}
		var h observation
		if json.Unmarshal(row.External, &h) != nil || len(h.Steps) != 1 || h.Generation == "" || h.Ref != ".specrune/tasks/"+row.Task || h.Receipt == "" || len(h.Calls) != 0 {
			t.Fatal("unscoped observation", string(row.External))
		}
	}
	if _, rows, err := p.feed.ReadBound(p.root, a.Generation, keys[1:]); err != nil || len(rows) != 0 {
		t.Fatal("read another client's task")
	}
	if _, rows, err := p.feed.ReadLiveBoundContext(ctx, p.root, "", keys[:1], nil); err != nil || len(rows) != 1 || rows[0].Task != "alpha" {
		t.Fatal(err, rows)
	}
	if !p.feed.ReceiptsCurrent(ctx, p.root, a) {
		t.Fatal("still-current task rejected")
	}
	p.bind(t, "pi_main", "beta")
	if p.feed.ReceiptsCurrent(ctx, p.root, a) || p.feed.LiveBindings(p.root, keys)[keys[0]].ID != "beta" {
		t.Fatal("binding did not transfer")
	}
	_, rows, err = p.feed.Read(p.root)
	if err != nil || len(rows) != 1 || rows[0].Host != "opencode" {
		t.Fatal("prior execution across bindings", rows, err)
	}
}

func TestReceiptsSameTaskKeepsPerClientResults(t *testing.T) {
	p := newReceiptProject(t)
	ctx := t.Context()
	pi := p.bind(t, "pi_main", "alpha")
	oc := p.bind(t, "opencode_alt", "alpha")
	p.visit(pi, "2.1", "succeeded", "", 0)
	p.visit(oc, "2.2", "succeeded", "red", 1)
	p.visit(pi, "2.3", "failed", "", 0)
	_, all, err := p.feed.Read(p.root)
	if err != nil || len(all) != 2 {
		t.Fatal(err, all)
	}
	status := map[string]string{"pi": "failed", "opencode": "review-red"}
	for _, row := range all {
		var h observation
		if json.Unmarshal(row.External, &h) != nil || h.Receipt != status[row.Host] || len(h.Steps) != 1 {
			t.Fatal("borrowed a result", row.Host, string(row.External))
		}
	}
	entries, rows, err := p.feed.ReadLiveBoundContext(ctx, p.root, "", []string{"opencode_alt"}, nil)
	if err != nil || len(entries) != 1 || len(rows) != 1 || rows[0].Host != "opencode" || entries[0].Receipt != "review-red" || !p.feed.ReceiptsCurrent(ctx, p.root, entries[0], "opencode_alt") || p.feed.ReceiptsCurrent(ctx, p.root, entries[0], "pi_main") {
		t.Fatal("scope leak", entries, rows, err)
	}
	// If the most recent client stops during a read, keep only the other
	// verified source. Its status and post-read identity must agree.
	reads := 0
	feed := NewObservedFeed(receiptReaderFunc(func(ctx context.Context, root string) (receipts.Window, error) {
		reads++
		if reads == 2 {
			pi.Kind = "stop"
			p.add(pi)
		}
		return p.read(ctx, root)
	}))
	entries, rows, err = feed.ReadLiveBoundContext(ctx, p.root, "", []string{"pi_main", "opencode_alt"}, nil)
	if err != nil || len(entries) != 1 || len(rows) != 1 || rows[0].Host != "opencode" || entries[0].Host != "opencode" || !entries[0].Active || !feed.ReceiptsCurrent(ctx, p.root, entries[0]) {
		t.Fatal("remaining source missing or stale", entries, rows, err)
	}
}

func TestReceiptsRecheckAfterSwitchAndCancellation(t *testing.T) {
	p := newReceiptProject(t)
	owner := p.bind(t, "pi_main", "alpha")
	p.visit(owner, "2.1", "succeeded", "", 0)
	reads := 0
	feed := NewObservedFeed(receiptReaderFunc(func(ctx context.Context, root string) (receipts.Window, error) {
		reads++
		if reads == 2 {
			p.bind(t, "pi_main", "beta")
		}
		return p.read(ctx, root)
	}))
	if entries, rows, err := feed.ReadLiveBoundContext(t.Context(), p.root, "", []string{"pi_main"}, nil); err != nil || len(entries)+len(rows) != 0 || reads < 2 {
		t.Fatal("late publication", entries, rows, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	feed = NewObservedFeed(receiptReaderFunc(func(ctx context.Context, root string) (receipts.Window, error) {
		cancel()
		return p.window, nil
	}))
	if entries, rows, err := feed.ReadContext(ctx, p.root); !errors.Is(err, context.Canceled) || len(entries)+len(rows) != 0 {
		t.Fatal("late cancellation", err, entries, rows)
	}
}

func TestReceiptsRejectUnverifiedSources(t *testing.T) {
	for _, why := range []string{"other worktree", "replacement", "disabled", "legacy", "missing", "unsupported", "damaged", "expired", "guide", "unknown step", "pending", "failed", "stopped", "archived", "unbound", "ambiguous owner", "edited pointer", "cross-root link", "bad task", "case key"} {
		t.Run(why, func(t *testing.T) {
			p := newReceiptProject(t)
			owner := p.bind(t, "pi_main", "alpha")
			file := filepath.Join(p.root, ".specrune", pointer+"pi_main.json")
			task := filepath.Join(p.root, owner.TaskRef)
			expected, active := "", false
			var issue error
			switch why {
			case "other worktree":
				p.window.Worktree = evidence.WorkflowHash("other")
				expected = "invalid"
			case "replacement":
				if err := os.Rename(task, task+"-old"); err != nil {
					t.Fatal(err)
				}
				p.write("tasks/alpha/task.json", `{"title":"Same","status":"in_progress"}`)
			case "disabled":
				if err := os.WriteFile(filepath.Join(p.root, ".specrune-disabled"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			case "legacy":
				// v0.18.0 does not stamp the writer, run or directory hash.
				p.write(pointer+"pi_main.json", fmt.Sprintf(`{"current_run":null,"current_task":%q,"last_seen_at":"2026-12-26T15:10:45Z","platform":"pi"}`, owner.TaskRef))
				expected = "missing"
			case "missing":
				issue, expected = receipts.ErrMissing, "missing"
			case "unsupported":
				issue, expected = receipts.ErrUnavailable, "unsupported"
			case "damaged":
				issue, expected = errors.New("PRIVATE_SOURCE_TOKEN"), "invalid"
			case "expired":
				for i := range p.window.Events {
					e := &p.window.Events[i]
					e.At = e.At.Add(-3 * time.Minute)
					if e.Kind == "active" {
						e.ExpiresAt = e.At.Add(90 * time.Second)
					}
				}
				expected = "expired"
			case "guide":
				owner.Source, owner.Kind, owner.Step = "cli", "guide", "2.1"
				p.add(owner)
				expected, active = "active", true
			case "unknown step":
				p.visit(owner, "9.9", "succeeded", "", 0)
				expected, active = "invalid", true
			case "pending":
				p.visit(owner, "2.1", "", "", 0)
				expected, active = "pending", true
			case "failed":
				p.visit(owner, "2.1", "failed", "", 0)
				expected, active = "failed", true
			case "stopped":
				p.visit(owner, "2.1", "succeeded", "", 0)
				owner.Kind = "stop"
				p.add(owner)
				expected = "stopped"
			case "archived":
				if err := os.MkdirAll(filepath.Join(p.root, ".specrune/tasks/archive/2026-12"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(task, filepath.Join(p.root, ".specrune/tasks/archive/2026-12/alpha")); err != nil {
					t.Fatal(err)
				}
			case "bad task":
				p.write("tasks/alpha/task.json", `{"status":"canceled"}`)
			case "unbound":
				p.write(pointer+"pi_main.json", `{"current_task":null}`)
			case "ambiguous owner":
				raw, _ := os.ReadFile(file)
				p.write(pointer+"pi_main.json", strings.Replace(string(raw), "{", `{"context_key_hash":"wrong",`, 1))
			case "case key":
				raw, _ := os.ReadFile(file)
				p.write(pointer+"pi_main.json", strings.Replace(string(raw), "current_task", "CURRENT_TASK", 1))
			case "edited pointer":
				raw, _ := os.ReadFile(file)
				time.Sleep(20 * time.Millisecond)
				p.write(pointer+"pi_main.json", string(raw))
				expected = "changed"
			case "cross-root link":
				if err := os.Rename(file, file+".copy"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(file+".copy", file); err != nil {
					t.Skip("cannot create symlink")
				}
			}
			if issue != nil {
				p.feed = NewObservedFeed(receiptReaderFunc(func(context.Context, string) (receipts.Window, error) { return receipts.Window{}, issue }))
			}
			entries, rows, err := p.feed.Read(p.root)
			if err != nil || len(rows) != 0 || len(entries) < 2 {
				t.Fatal("missing static view or phantom execution", entries, rows, err)
			}
			if slices.ContainsFunc(entries, func(e Entry) bool { return e.Active }) != active {
				t.Fatal("wrong activity", entries)
			}
			if expected != "" && !slices.ContainsFunc(entries, func(e Entry) bool { return e.Receipt == expected && e.ReceiptHost == "pi" }) {
				t.Fatal("missing reason", expected, entries)
			}
			payload, _ := json.Marshal(entries)
			if strings.Contains(string(payload), "PRIVATE_SOURCE_TOKEN") {
				t.Fatal("raw error")
			}
		})
	}
}

func TestReceiptQueriesDoNotShareMutableRows(t *testing.T) {
	p := newReceiptProject(t)
	pi := p.bind(t, "pi_main", "alpha")
	p.visit(pi, "2.1", "succeeded", "", 0)
	oc := p.bind(t, "opencode_second", "beta")
	p.visit(oc, "2.3", "succeeded", "", 0)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 8 {
				entries, rows, err := p.feed.ReadContext(t.Context(), p.root)
				if err != nil || len(entries) != 2 || len(rows) != 2 || rows[0].Task != "beta" {
					t.Error("mixed snapshot", err)
					return
				}
				rows[0].External[0] = ' '
				entries[0].Ref = ""
			}
		})
	}
	wg.Wait()
	if _, rows, err := p.feed.Read(p.root); err != nil || len(rows) != 2 || !json.Valid(rows[0].External) {
		t.Fatal("corrupted report", err)
	}
}

func TestReceiptRejectsPointerFolderReplacedDuringRead(t *testing.T) {
	p := newReceiptProject(t)
	p.bind(t, "pi_main", "alpha")
	path := filepath.Join(p.root, ".specrune/.runtime/sessions")
	other := path + "-replaced"
	source := receiptReaderFunc(func(context.Context, string) (receipts.Window, error) {
		if err := os.Rename(path, other); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Base(other), path); err != nil {
			t.Skip("cannot create symlink")
		}
		return p.window, nil
	})
	if len(ReceiptActivity(t.Context(), source, p.root)) != 0 {
		t.Fatal("adopted a substituted session directory")
	}
}

type confirmingSource struct {
	receiptReaderFunc
	confirm func(map[string]string) map[string]bool
}

func (s confirmingSource) ConfirmSessions(_ context.Context, _ string, _ receipts.Window, refs map[string]string) map[string]bool {
	return s.confirm(refs)
}

func TestPendingReceiptVersions(t *testing.T) {
	for _, change := range []string{"none", "not current", "switch", "replace", "rewrite", "canceled", "marker", "disabled"} {
		t.Run(change, func(t *testing.T) {
			p := newReceiptProject(t)
			pi := p.bind(t, "pi_session-main", "alpha")
			peer := p.bind(t, "opencode_alt", "beta")
			const marker = ".runtime/sessions.pending.json"
			calls := 0
			want := 1
			source := confirmingSource{p.read, func(refs map[string]string) map[string]bool {
				calls++
				if len(refs) != 2 || refs["pi_session-main"] != pi.TaskRef || refs["opencode_alt"] != peer.TaskRef {
					t.Fatal("confirmation did not use exact current keys")
				}
				switch change {
				case "none":
					want = 2
				case "not current":
					return map[string]bool{"opencode_alt": true}
				case "switch":
					p.bind(t, "pi_session-main", "beta")
				case "replace":
					task := filepath.Join(p.root, pi.TaskRef)
					if err := os.Rename(task, task+"-old"); err != nil {
						t.Fatal(err)
					}
					p.write("tasks/alpha/task.json", `{"status":"in_progress"}`)
				case "rewrite":
					// A rewritten pointer can retain its length and mtime.
					name := pointer + "pi_session-main.json"
					path := filepath.Join(p.root, ".specrune", name)
					data, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					info, err := os.Stat(path)
					if err != nil {
						t.Fatal(err)
					}
					p.write(name, strings.Replace(string(data), pi.Session, peer.Session, 1))
					if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
						t.Fatal(err)
					}
				case "canceled":
					p.write("tasks/alpha/task.json", `{"status":"canceled"}`)
				case "marker":
					want = 0
					p.write(marker, "another pending update")
				case "disabled":
					want = 0
					if err := os.WriteFile(filepath.Join(p.root, ".specrune-disabled"), nil, 0600); err != nil {
						t.Fatal(err)
					}
				}
				return map[string]bool{"pi_session-main": true, "opencode_alt": true}
			}}
			if got := ReceiptActivity(t.Context(), source, p.root); len(got) != 2 || calls != 0 {
				t.Fatal("launched confirmation without a pending signal", calls, got)
			}
			p.write(marker, "opaque")
			if got := ReceiptActivity(t.Context(), p.read, p.root); len(got) != 0 {
				t.Fatal("trusted pending session without CLI confirmation")
			}
			got := ReceiptActivity(t.Context(), source, p.root)
			if calls != 1 || len(got) != want || want == 1 && got[0].Host != peer.Host {
				t.Fatal("stale pointer or peer lost", calls, got)
			}
		})
	}
}

func TestPendingReceiptAppearsDuringRead(t *testing.T) {
	p := newReceiptProject(t)
	p.bind(t, "pi_main", "alpha")
	source := receiptReaderFunc(func(ctx context.Context, root string) (receipts.Window, error) {
		p.write(".runtime/sessions.pending.json", "new")
		return p.read(ctx, root)
	})
	if len(ReceiptActivity(t.Context(), source, p.root)) != 0 {
		t.Fatal("published across a new pending signal")
	}
}

func TestReceiptTaskAliasRequiresSameDirectory(t *testing.T) {
	p := newReceiptProject(t)
	pi := p.bind(t, "pi_main", "alpha")
	alias := ".specrune/tasks/ALPHA"
	original, err := os.Lstat(filepath.Join(p.root, pi.TaskRef))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(p.root, alias)); os.IsNotExist(err) {
		p.write("tasks/ALPHA/task.json", `{"status":"in_progress"}`)
	}
	info, err := os.Lstat(filepath.Join(p.root, alias))
	if err != nil {
		t.Fatal(err)
	}
	// Even a valid hash for a distinct case-sensitive peer must fail.
	rewrite := func(ref string) {
		t.Helper()
		name := pointer + "pi_main.json"
		raw, err := os.ReadFile(filepath.Join(p.root, ".specrune", name))
		if err != nil {
			t.Fatal(err)
		}
		var v receiptPointer
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		v.Ref, v.Identity = ref, workflowDirectory(t, filepath.Join(p.root, ref))
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		p.write(name, string(data))
		p.add(pi) // The core canonicalizes the pointer when it reports activity.
	}
	rewrite(alias)
	got := p.feed.LiveBindings(p.root, []string{"pi_main"})
	if os.SameFile(original, info) {
		if len(got) != 1 || got["pi_main"].Ref != pi.TaskRef || got["pi_main"].ID != "alpha" {
			t.Fatal("lost physical task or reported a noncanonical spelling", got)
		}
	} else if len(got) != 0 {
		t.Fatal("crossed into a distinct directory on a case-sensitive volume")
	}
	rewrite(".specrune/tasks/beta")
	if got := ReceiptActivity(t.Context(), p.read, p.root); len(got) != 0 {
		t.Fatal("followed an unrelated directory", got)
	}
}

func TestProjectWorkflowDeterminesReceiptRole(t *testing.T) {
	const native = "#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix findings and re-review\n"
	const tdd = "#### 2.2 Green — implement to pass [required · repeatable]\n#### 2.3 Refactor within green\n#### 2.4 Review — fresh check [required · repeatable]\n#### 2.5 Fix findings and re-review\n"
	for _, tc := range []struct {
		name, guide, step, verdict, status string
		visits                             int
	}{
		{"native tool", native, "2.2", "", "active", 0},
		{"native review", native, "2.2", "red", "review-red", 1},
		{"native false review", native, "2.1", "green", "invalid", 0},
		{"tdd green", tdd, "2.2", "", "succeeded", 1},
		{"tdd refactor", tdd, "2.3", "", "succeeded", 1},
		{"tdd tool", tdd, "2.4", "", "active", 0},
		{"tdd review", tdd, "2.4", "green", "review-green", 1},
		{"tdd false review", tdd, "2.2", "red", "invalid", 0},
		{"tdd fix", tdd, "2.5", "", "succeeded", 1},
		{"fallback", "#### 2.2 Custom\n", "2.2", "", "active", 0},
		{"missing", "", "2.2", "red", "invalid", 0},
		{"empty", "#### 2.2 [required · once]\n", "2.2", "red", "invalid", 0},
		{"empty marks", "#### 2.4 ** ** []\n", "2.4", "", "invalid", 0},
		{"invalid id", tdd, "2.6", "", "invalid", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newReceiptProject(t)
			p.write("workflow.md", tc.guide)
			pi := p.bind(t, "pi_main", "alpha")
			p.visit(pi, tc.step, "succeeded", tc.verdict, 1)
			matches := (receiptQuery{live: true}).read(t.Context(), p.read, p.root)
			if len(matches) != 1 {
				t.Fatal("lost the current binding")
			}
			m := matches[0]
			if m.status() != tc.status || len(m.stream.Visits) != tc.visits {
				t.Fatalf("%s recorded %s with %d visits, want %s with %d", tc.step, m.status(), len(m.stream.Visits), tc.status, tc.visits)
			}
			if tc.visits != 0 && (m.stream.Visits[0].Step != tc.step || m.stream.Visits[0].Verdict != tc.verdict) {
				t.Fatal("changed the operation's step or ledger verdict")
			}
		})
	}
}

func TestReceiptWorkflowRecognizesReviewHeadings(t *testing.T) {
	const prefix = "#### 1.1 Review\n#### 2.1 Check status\n#### 2.2 Pre-review\n#### 2.3 Fix and re-review\n#### 2.4 []\n"
	for _, title := range []string{"Review", "REVIEW — fresh check [required · repeatable]", "Check", "**Check** `[required]`", "_审核_", "审查：独立复核", "评审", "`review`"} {
		def := receiptWorkflow([]byte(prefix + "#### 2.6 " + title + "\r\n#### 2.7 Review\n"))
		if def.Review != "2.6" || !def.Defined["2.3"] || def.Defined["2.4"] {
			t.Errorf("wrong role for %q: %+v", title, def)
		}
	}
	// Preserve file order and the first usable definition of an ID.
	def := receiptWorkflow([]byte(prefix + "#### 2.3 Review\n#### 2.9 Implement\n"))
	if def.Review != "" {
		t.Fatalf("unrelated heading overrode the fallback: %+v", def)
	}
}

func TestReceiptWorkflowRetainsIndependentVisits(t *testing.T) {
	p := newReceiptProject(t)
	p.write("workflow.md", "#### 2.2 Green\n#### 2.4 Review\n#### 2.5 Fix\n")
	client := p.bind(t, "opencode_main", "alpha")
	p.visit(client, "2.2", "succeeded", "", 0)
	p.visit(client, "2.4", "succeeded", "", 0)      // tool success is not a verdict
	p.visit(client, "2.2", "succeeded", "green", 1) // ledger for a non-review step
	p.visit(client, "2.6", "succeeded", "", 0)      // absent from this project
	p.visit(client, "2.5", "succeeded", "", 0)
	p.visit(client, "2.4", "succeeded", "red", 2)
	p.visit(client, "", "failed", "", 0)
	_, rows, err := p.feed.Read(p.root)
	if err != nil || len(rows) != 1 {
		t.Fatal("lost confirmed receipts", err)
	}
	var report observation
	if err := json.Unmarshal(rows[0].External, &report); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, visit := range report.Steps {
		got = append(got, visit.ID+visit.Verdict)
	}
	if report.Receipt != "review-red" || !slices.Equal(got, []string{"2.2", "2.5", "2.4red"}) {
		t.Fatal("wrong external step or ledger result", report.Receipt, got)
	}
}

func TestInvalidRoleSettlesOnlyTheAffectedStep(t *testing.T) {
	p := newReceiptProject(t)
	pi := p.bind(t, "pi_main", "alpha")
	p.visit(pi, "2.1", "succeeded", "", 0)
	p.visit(pi, "2.3", "succeeded", "green", 1)
	p.visit(pi, "", "succeeded", "", 0)
	_, rows, err := p.feed.Read(p.root)
	if err != nil || len(rows) != 1 {
		t.Fatal("lost an independent stage", err)
	}
	var report observation
	if err := json.Unmarshal(rows[0].External, &report); err != nil {
		t.Fatal(err)
	}
	if report.Receipt != "unknown" || len(report.Steps) != 1 || report.Steps[0].ID != "2.1" {
		t.Fatalf("unverified review left a nonpublishable or active history: status=%s steps=%d", report.Receipt, len(report.Steps))
	}
}

func TestRelayCandidatesDoNotGrantAutomaticFollow(t *testing.T) {
	p := newReceiptProject(t)
	pi := p.bind(t, "pi_main", "alpha")
	oc := p.bind(t, "opencode_session-main", "beta")
	live := p.window
	p.window.Events, p.window.Seq = nil, 0 // only the pointers remain
	for _, host := range []string{"codex", "dsh"} {
		p.write("tasks/"+host+"/task.json", `{"status":"in_progress"}`)
		p.write(pointer+host+"_classic.json", fmt.Sprintf(`{"current_task":".specrune/tasks/%s"}`, host))
	}
	refs := map[string]string{
		"pi_main": pi.TaskRef, "opencode_session-main": oc.TaskRef,
		"codex_classic": ".specrune/tasks/codex", "dsh_classic": ".specrune/tasks/dsh",
	}
	candidates, err := BindingCandidates(p.root)
	if err != nil || len(candidates) != len(refs) {
		t.Fatal("missing manual relay candidate", len(candidates), err)
	}
	project, err := os.OpenRoot(p.root)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	var keys []string
	for _, c := range candidates {
		key, err := SessionKey(c.Host, c.Session)
		if err != nil || refs[key] != c.Entry.Ref || slices.Contains(keys, key) || c.Entry.ReceiptSource != "" {
			t.Fatal("incorrect manual candidate", c.Host, err)
		}
		b, err := CurrentBinding(project, c.Host, c.Session)
		if err != nil || b.Key != key || b.Ref != refs[key] {
			t.Fatal("incorrect direct binding", c.Host, err)
		}
		keys = append(keys, key)
	}
	checkClassic := func(name string, feed *Feed) {
		t.Helper()
		got := feed.LiveBindings(p.root, keys)
		if len(got) != 2 || got["codex_classic"].Host != "codex" || got["dsh_classic"].Host != "dsh" {
			t.Errorf("%s selected %d raw sessions, want only Codex and DSH", name, len(got))
		}
	}
	checkClassic("ordinary", NewFeed())
	checkClassic("no source", NewObservedFeed(nil))
	checkClassic("no heartbeat", p.feed)
	for _, key := range []string{"pi_main", "opencode_session-main"} {
		snap := New().Read(p.root, Selection{Session: key})
		if snap.Current != nil || len(snap.Sessions) != 2 {
			t.Errorf("monitor selected %s without a receipt", key)
		}
	}
	p.window = live
	got := p.feed.LiveBindings(p.root, keys)
	if len(got) != 4 || got["pi_main"].ReceiptSource == "" || got["opencode_session-main"].ReceiptSource == "" {
		t.Error("missing independently verified receipt bindings")
	}
	pi.Kind, oc.Kind = "stop", "stop"
	p.add(pi)
	p.add(oc)
	checkClassic("stopped", p.feed)
}
