//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"hash/maphash"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	maxEvents = 256
	retention = 24 * time.Hour
)

var (
	idPattern    = regexp.MustCompile(`^[0-9a-f]{24}$`)
	epochPattern = regexp.MustCompile(`^[A-Z2-7]{26}$`)
	opPattern    = regexp.MustCompile(`^[0-9a-f]{32}$`)
	namePattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,255}$`)
	stepPattern  = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)
)

// Validate the public v1 vocabulary before retaining any data. The reducer
// separately verifies cross-event relationships, including completion pairs.
func (e Event) valid() bool {
	if e.At.IsZero() || e.Seq == 0 || e.At.Location() != time.UTC ||
		e.Step != "" && (len(e.Step) > 24 || !stepPattern.MatchString(e.Step)) {
		return false
	}
	if e.TaskRef != "" {
		name, ok := strings.CutPrefix(e.TaskRef, ".specrune/tasks/")
		if !ok || !namePattern.MatchString(name) || name == "." || name == "archive" ||
			!filepath.IsLocal(name) || !idPattern.MatchString(e.Generation) {
			return false
		}
	} else if e.Generation != "" {
		return false
	}

	if e.Kind == "archive" || e.Kind == "cancel" {
		if e.Host != "" || e.Session != "" || e.Run != "" {
			return false
		}
	} else {
		switch e.Host {
		case "codex", "cursor", "opencode", "gemini", "droid", "qoder", "codebuddy", "kiro", "copilot", "pi", "trae", "kimi", "snow", "dsh":
		default:
			return false
		}
		if !idPattern.MatchString(e.Session) || !idPattern.MatchString(e.Run) {
			return false
		}
	}

	if e.Kind != "review" && (e.Verdict != "" || e.Round != 0) {
		return false
	}
	if e.Kind != "begin" && e.Kind != "active" && !e.ExpiresAt.IsZero() {
		return false
	}
	if e.Kind != "end" && e.Kind != "review" && (e.BeginSeq != 0 || e.Outcome != "") {
		return false
	}
	if e.Kind != "begin" && e.Kind != "end" && e.Kind != "review" {
		if e.Attempt != 0 || e.Operation != "" || e.Action != "" || (e.Kind == "guide") != (e.Step != "") {
			return false
		}
		switch e.Kind {
		case "bind", "cancel", "archive", "finish", "guide":
			return e.Source == "cli" && (e.Kind == "guide" || e.TaskRef != "")
		case "active":
			return e.Source == "host" && e.ExpiresAt.Equal(e.At.Add(90*time.Second))
		case "stop":
			return e.Source == "host"
		}
		return false
	}
	if !opPattern.MatchString(e.Operation) || e.Attempt < 1 ||
		(e.Action != "tool" && e.Action != "review") ||
		e.Action == "review" && (e.Step == "" || e.TaskRef == "") {
		return false
	}
	if e.Kind == "begin" {
		return e.Source == "host" && e.ExpiresAt.Equal(e.At.Add(30*time.Minute))
	}
	if e.BeginSeq == 0 || e.BeginSeq >= e.Seq {
		return false
	}
	if e.Kind == "review" {
		return e.Source == "ledger" && e.Action == "review" && e.Outcome == "succeeded" &&
			e.Round > 0 && (e.Verdict == "red" || e.Verdict == "green")
	}
	switch e.Outcome {
	case "succeeded", "failed", "canceled", "unknown", "revoked":
		return e.Source == "host"
	}
	return false
}

func validEpoch(w Window) bool {
	if w.Seq == 0 {
		return w.Epoch == "" && w.Reset
	}
	return epochPattern.MatchString(w.Epoch)
}

func (w Window) follows(prev Window) bool {
	if prev.Schema == 0 {
		return true
	}
	if w.Worktree != prev.Worktree || w.Repo != prev.Repo {
		return false
	}
	if w.Epoch != prev.Epoch {
		// A missing store's empty initial response isn't a new epoch.
		return w.Reset && w.Epoch != ""
	}
	return w.Seq >= prev.Seq && w.First >= prev.First
}

// A reset can introduce a new epoch, never a previously retired one.
// Retain exact IDs only, without previous windows, until Reader.Forget.
// Exhaustion closes this observation instead of evicting a stop boundary.
const maxEpochs = 256

type epochHistory struct {
	current string
	seen    map[string]bool
}

// Called only after validating the entire response and its worktree.
func (h *epochHistory) accept(id string) bool {
	if id == "" {
		return len(h.seen) == 0
	}
	if id == h.current {
		return true
	}
	if h.seen[id] {
		return false
	}
	if len(h.seen) >= maxEpochs {
		h.current = ""
		return false
	}
	if h.seen == nil {
		h.seen = make(map[string]bool)
	}
	h.seen[id] = true
	h.current = id
	return true
}

// A lost signal revokes the visible window and its cursor. Retain only the
// bounds and process-local fingerprints of the last verified suffix, so a
// restored snapshot cannot change a stop into activity at the same sequence.
type watermark struct {
	head   Window
	seed   maphash.Seed
	hashes []uint64
}

func (w Window) watermark() watermark {
	m := watermark{seed: maphash.MakeSeed(), hashes: make([]uint64, len(w.Events))}
	for i, e := range w.Events {
		m.hashes[i] = maphash.Comparable(m.seed, e)
	}
	w.Events = nil
	m.head = w
	return m
}

// The caller has already validated the restored window's shape and sequence.
func (m watermark) accepts(w Window) bool {
	if !w.follows(m.head) {
		return false
	}
	if m.head.Schema != 0 && w.Epoch == m.head.Epoch {
		for _, e := range w.Events {
			if e.Seq <= m.head.Seq && maphash.Comparable(m.seed, e) != m.hashes[e.Seq-m.head.First] {
				return false
			}
		}
	}
	return true
}

// The reader asks from immediately before First. If the producer has
// clipped that cursor it must reset. A short or unordered reply cannot be
// completed from the cache because those are the events being rechecked.
func (w Window) coversWindow(cursor Window) bool {
	if !w.Reset && (cursor.Epoch == "" || w.Epoch != cursor.Epoch || w.First != cursor.Seq+1) {
		return false
	}
	if w.First+uint64(len(w.Events)) != w.Seq+1 {
		return false
	}
	for i, e := range w.Events {
		if e.Seq != w.First+uint64(i) {
			return false
		}
	}
	return true
}

// A reset replaces the visible suffix, but never rolls back an existing
// epoch's high-water mark or changes an overlapping record.
func merge(prev, next Window, now time.Time) (Window, error) {
	if next.Schema != 1 || !idPattern.MatchString(next.Repo) || !idPattern.MatchString(next.Worktree) ||
		!validEpoch(next) || next.Seq > (1<<53)-3 ||
		next.First < 1 || next.First > next.Seq+1 || next.Seq+1-next.First > maxEvents ||
		next.Events == nil || len(next.Events) > maxEvents {
		return Window{}, ErrInvalid
	}
	if !next.follows(prev) {
		return Window{}, ErrInvalid
	}
	same := prev.Schema != 0 && prev.Epoch == next.Epoch
	events := make([]Event, 0, next.Seq+1-next.First)
	if !next.Reset {
		if !same || next.First > prev.Seq+1 {
			return Window{}, ErrInvalid
		}
		events = append(events, prev.Events[next.First-prev.First:]...)
	}
	for _, e := range next.Events {
		if e.Seq < next.First || e.Seq > next.Seq || e.At.After(now) || !e.valid() {
			return Window{}, ErrInvalid
		}
		if same && e.Seq <= prev.Seq && prev.Events[e.Seq-prev.First] != e {
			return Window{}, ErrInvalid
		}
		index := int(e.Seq - next.First)
		if index < len(events) && events[index] == e {
			continue
		}
		if index != len(events) || index > 0 && e.At.Before(events[index-1].At) {
			return Window{}, ErrInvalid
		}
		events = append(events, e)
	}
	if uint64(len(events)) != next.Seq+1-next.First {
		return Window{}, ErrInvalid
	}
	next.Events = events
	return next.visible(now), nil
}

// The CLI also trims on read. A warm cache must expire on the same clock
// even while a project is completely idle and no new deltas arrive.
func (w Window) visible(now time.Time) Window {
	for len(w.Events) > 0 && !w.Events[0].At.Add(retention).After(now) {
		w.Events = w.Events[1:]
		w.First++
	}
	return w
}
