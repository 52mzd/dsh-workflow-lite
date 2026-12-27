//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

func (m *receiptMatch) status() string {
	s := m.stream
	if s.Status == "review" && (s.Verdict == "red" || s.Verdict == "green") {
		return "review-" + s.Verdict
	}
	return s.Status
}

// Only the visible result of each source belongs to the projection. Leave
// heartbeat time and high-water marks out of both the run ID and revision.
type receiptFacts struct {
	Source, Host, Status, Step string
	Round                      int
	Visits                     []receipts.Visit
}

// Keep ordinary clients' order. A heartbeat is required before a new host
// participates in selection. Sequence breaks sub-millisecond ties within a
// single worktree, without relying on the pointer filename or mtime.
func mergeReceipts(entries []Entry, byKey map[string]int, bindings []taskBinding, matches []receiptMatch) []taskBinding {
	slices.SortStableFunc(matches, func(a, b receiptMatch) int {
		switch {
		case a.stream.Active != b.stream.Active:
			if a.stream.Active {
				return -1
			}
			return 1
		default:
			return cmp.Compare(b.stream.Seq, a.stream.Seq)
		}
	})
	var sources map[int][]receiptFacts
	for i := range matches {
		m := &matches[i]
		index, ok := byKey[m.generation]
		if !ok {
			continue
		}
		entry := &entries[index]
		if entry.Ref != m.pointer.Ref || entry.Archived || (entry.Status != "in_progress" && entry.Status != "planning") {
			continue
		}
		if entry.ReceiptHost == "" {
			entry.Receipt, entry.ReceiptHost = m.status(), m.pointer.Host
			entry.ReceiptStep, entry.ReceiptRound = m.stream.Step, m.stream.Round
		}
		if !m.stream.Active {
			continue
		}
		if sources == nil {
			sources = map[int][]receiptFacts{}
		}
		s := m.stream
		sources[index] = append(sources[index], receiptFacts{m.sourceID(), s.Host, m.status(), s.Step, s.Round, s.Visits})
		_, id, _ := strings.Cut(m.key, "_")
		b := Binding{Key: m.key, Host: m.pointer.Host, Session: id, Ref: entry.Ref, Task: m.generation, Seen: m.stream.Updated.UnixMilli()}
		bindings = append(bindings, taskBinding{index: index, binding: b, receipt: m})
	}
	for index, facts := range sources {
		slices.SortFunc(facts, func(a, b receiptFacts) int { return cmp.Compare(a.Source, b.Source) })
		ids := make([]string, len(facts))
		for i, source := range facts {
			ids[i] = source.Source
		}
		entries[index].ReceiptSource = evidence.WorkflowHash(strings.Join(ids, "/"))
		raw, _ := json.Marshal(facts)
		entries[index].ReceiptVersion = evidence.WorkflowHash(string(raw))
	}
	if len(sources) != 0 {
		slices.SortStableFunc(bindings, func(a, b taskBinding) int {
			return cmp.Compare(b.binding.Seen, a.binding.Seen)
		})
	}
	return bindings
}

func (m *receiptMatch) sameRun(other *receiptMatch) bool {
	return other != nil && other.stream.Active && m.pointer == other.pointer &&
		m.epoch == other.epoch && m.generation == other.generation &&
		m.stream.Run == other.stream.Run && m.stream.Generation == other.stream.Generation
}

func (m *receiptMatch) sourceID() string {
	s := m.stream
	return evidence.WorkflowHash(strings.Join([]string{m.epoch, s.Session, s.Run, s.Generation, m.pointer.Binding}, "/"))
}

// ReceiptsCurrent is the last check before publishing a projection. It
// rechecks only the selected worktree and its original contributors.
func (f *Feed) ReceiptsCurrent(ctx context.Context, root string, entry Entry, only ...string) bool {
	return f.ReceiptsCurrentBatch(ctx, root, []Entry{entry}, only...)
}

// ReceiptsCurrentBatch compares all contributing tasks against one fresh
// window. A clipped prefix or a change in a secondary client's result can
// invalidate a projection even when its latest step has not changed.
func (f *Feed) ReceiptsCurrentBatch(ctx context.Context, root string, entries []Entry, only ...string) bool {
	var current []Entry
	byKey := map[string]int{}
	for _, e := range entries {
		if e.ReceiptSource != "" {
			byKey[e.Generation] = len(current)
			current = append(current, Entry{Ref: e.Ref, Status: e.Status})
		}
	}
	if len(current) == 0 {
		return ctx.Err() == nil
	}
	matches := receiptQuery{only: only, live: true}.read(ctx, f.source, root)
	mergeReceipts(current, byKey, nil, matches)
	for _, e := range entries {
		if e.ReceiptSource == "" {
			continue
		}
		now := current[byKey[e.Generation]]
		if e.ReceiptSource != now.ReceiptSource || e.ReceiptVersion != now.ReceiptVersion ||
			e.Receipt != now.Receipt || e.ReceiptHost != now.ReceiptHost ||
			e.ReceiptStep != now.ReceiptStep || e.ReceiptRound != now.ReceiptRound {
			return false
		}
	}
	return ctx.Err() == nil
}

// Number only the visible completions of each task in this one verified
// window. Gaps in the worktree sequence could expose unrelated activity.
func receiptOrder(bindings []taskBinding) map[uint64]int {
	byTask := map[int][]uint64{}
	for _, b := range bindings {
		if b.receipt != nil {
			for _, v := range b.receipt.stream.Visits {
				byTask[b.index] = append(byTask[b.index], v.Seq)
			}
		}
	}
	order := map[uint64]int{}
	for _, seqs := range byTask {
		slices.Sort(seqs)
		for i, seq := range seqs {
			order[seq] = i + 1
		}
	}
	return order
}

// One report is an authoritative window, not a fragment of a chat log.
// A clipped first sequence must retract the earlier history in the host.
// No session key, file name, tool argument or operation ID crosses the pipe.
func (m *receiptMatch) report(root string, entry Entry, order map[uint64]int) (upstream.Session, error) {
	s := m.stream
	input := observation{Ref: entry.Ref, Generation: entry.Generation, Scoped: true,
		Receipt: m.status(), ReceiptWindow: entry.ReceiptVersion}
	for _, v := range s.Visits {
		input.Steps = append(input.Steps, externalStep{ID: v.Step, At: v.At, Order: order[v.Seq], Via: "main", Verdict: v.Verdict})
	}
	data, err := json.Marshal(input)
	if err != nil {
		return upstream.Session{}, err
	}
	source := m.sourceID()
	return upstream.Session{ID: "external:" + s.Host + "_" + source, Host: s.Host, Cwd: root, Task: filepath.Base(entry.ID), Updated: s.Updated.UnixMilli(), External: data}, nil
}

// Historical bindings still contribute evidence to the selected task.
// Only an originally eligible, surviving owner may keep it selected.
func (nav navigation) selectLiveHost(bindings []taskBinding) bool {
	if nav.liveKeys == nil {
		return true
	}
	for _, b := range bindings {
		if slices.Contains(nav.liveKeys, b.binding.Key) {
			nav.entries[0].Host = b.binding.Host
			return true
		}
	}
	return false
}

// A selected generation can have history even when another task owns the
// active marker. Do not promote it when reducing a scan to its survivors.
func (nav navigation) reselect(bindings []taskBinding) bool {
	wasActive := nav.live && nav.entries[0].Active
	selectHosts(nav.entries, bindings)
	if !nav.selectLiveHost(bindings) {
		return false
	}
	if nav.live && !wasActive {
		nav.entries[0].Active = false
	}
	return true
}

// A concurrent ordinary client may still own the task after a receipt
// stops. Verify its pointer and the selected generation before relying on it.
func (nav navigation) sameBinding(b taskBinding) bool {
	project, err := os.OpenRoot(nav.root)
	if err != nil {
		return false
	}
	defer project.Close()
	current, err := CurrentBinding(project, b.binding.Host, b.binding.Session)
	if err != nil || current.Ref == "" || current.Ref != strings.TrimSpace(b.binding.Ref) {
		return false
	}
	spec, err := project.OpenRoot(".specrune")
	if err != nil {
		return false
	}
	defer spec.Close()
	e := nav.entries[b.index]
	if !plain(spec, "tasks") {
		return false
	}
	return pointerTask(spec, receiptPointer{Ref: e.Ref}, false) == e.Generation
}

// A slow read of an earlier client's log can overlap a stop or task switch.
// Match the current pointer and run again before emitting a receipt. A
// detached source must not keep either its preview or its previous visits.
func (nav navigation) withReceipts(ctx context.Context, rows []upstream.Session) ([]Entry, []upstream.Session, error) {
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if !slices.ContainsFunc(nav.bindings, func(b taskBinding) bool { return b.receipt != nil }) {
		return nav.entries, rows, nil
	}
	matches := receiptQuery{only: nav.only, live: true}.read(ctx, nav.source, nav.root)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	// Restrict the second read to the exact runs selected before scanning
	// client logs. Recompute the complete source set for any remaining peers.
	selected := map[string]*receiptMatch{}
	tasks := map[string]int{}
	ordinary := make([]taskBinding, 0, len(nav.bindings))
	for _, b := range nav.bindings {
		if b.receipt == nil {
			if slices.Contains(nav.liveKeys, b.binding.Key) && !nav.sameBinding(b) {
				rows = slices.DeleteFunc(rows, func(row upstream.Session) bool { return row.ID == "external:"+b.binding.Key })
				continue
			}
			ordinary = append(ordinary, b)
			continue
		}
		selected[b.binding.Key] = b.receipt
		e := &nav.entries[b.index]
		tasks[e.Generation] = b.index
		e.Receipt, e.ReceiptHost, e.ReceiptSource, e.ReceiptVersion = "changed", "", "", ""
		e.ReceiptStep, e.ReceiptRound = "", 0
	}
	matches = slices.DeleteFunc(matches, func(m receiptMatch) bool {
		before := selected[m.key]
		return before == nil || !before.sameRun(&m)
	})
	bindings := mergeReceipts(nav.entries, tasks, ordinary, matches)
	if !nav.reselect(bindings) {
		return nil, nil, nil
	}
	order := receiptOrder(bindings)
	for _, b := range bindings {
		m := b.receipt
		if m == nil || len(m.stream.Visits) == 0 {
			continue
		}
		session, err := m.report(nav.root, nav.entries[b.index], order)
		if err != nil {
			return nil, nil, err
		}
		rows = append(rows, session)
	}
	return nav.entries, rows, nil
}
