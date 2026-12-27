//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
)

// One request's candidates, fixed before validation. Turns include unbound
// conversations because they may independently authorize a temporary root.
type liveProject struct {
	project                        *project
	entries                        []follow.Entry
	owners                         map[string][]follow.ObservedBinding
	turns                          evidence.NativeTurns
	temporary, allowChats, history bool
	activity                       string
}

func (t *liveProject) size() int {
	n := len(t.turns)
	for _, e := range t.entries {
		n += len(t.owners[e.Generation])
	}
	return n
}

// The catalog reads receipts before walking task directories. Start a new
// observation after all catalogs and records are loaded. Across roots, check
// that observation again: the last read can overlap a stop in the first.
// A withdrawal moves the common observation point forward, so validate the
// survivors together. Each retry removes at least one owner or turn. No new
// discovery, catalog scan or replacement run is allowed during this loop.
func (db *Service) confirmInventory(ctx context.Context, scope Scope, pending []liveProject) {
	remaining := 0
	// Cursorless providers just supplied their bindings. Reopen those
	// pointers only if another catalog or receipt read can intervene.
	recheckPointers := len(pending) > 1
	for i := range pending {
		remaining += pending[i].size()
		recheckPointers = recheckPointers || slices.ContainsFunc(pending[i].entries, func(e follow.Entry) bool {
			return e.ReceiptSource != ""
		})
	}
	if len(pending) > 1 {
		remaining++ // include the cross-project confirmation
	}
	for remaining > 0 {
		for i := range pending {
			t := &pending[i]
			if t.project != nil {
				t.project.feed.RecheckReceiptBindings(ctx, t.project.Path, t.entries, t.owners)
			}
		}
		// Native turns and pointers must be checked after any slow receipt
		// reads, including those of projects later in the inventory.
		next := 0
		for i := range pending {
			t := &pending[i]
			p := t.project
			if p == nil {
				continue
			}
			if db.projects[p.ID] != p || !t.temporary && !db.authorized(scope, p) || !t.checkLocal(ctx, recheckPointers) {
				*t = liveProject{}
			} else if scope.LiveAllowed != nil && !scope.LiveAllowed(p.Path, len(t.turns) != 0) {
				if t.history {
					// Keep the catalog and its receipt facts, not the live labels.
					clear(t.owners)
				} else {
					db.releaseLive(ctx, scope, p)
					*t = liveProject{}
				}
			}
			// Receipt reads and native cursors check cancellation themselves.
			// Discard the whole selection if a project was interrupted.
			if ctx.Err() != nil {
				clear(pending)
				return
			}
			next += t.size()
		}
		if next >= remaining {
			break
		}
		remaining = next
	}
}

func (t *liveProject) checkLocal(ctx context.Context, recheckPointers bool) bool {
	p := t.project
	base := p.open()
	if base == nil {
		return false
	}
	defer base.Close()
	if t.temporary || t.allowChats {
		guide, _ := openDocument(base, "workflow.md")
		if guide != nil {
			guide.Close()
		} else if t.temporary {
			return false
		} else {
			t.allowChats = false
		}
	}
	for key, turn := range t.turns {
		if turn != nil && !turn.Current(ctx, p.Path, time.Now()) {
			delete(t.turns, key)
			t.activity = "" // the combined label could belong to the retired turn
		}
	}
	for i, e := range t.entries {
		if i > 0 && ctx.Err() != nil {
			return false
		}
		owners := t.owners[e.Generation]
		if len(owners) == 0 {
			continue
		}
		if !sameTask(base, e) {
			delete(t.owners, e.Generation)
			continue
		}
		t.owners[e.Generation] = slices.DeleteFunc(owners, func(owner follow.ObservedBinding) bool {
			if owner.Key == "" || receiptHost(owner.Host) {
				return false
			}
			turn, live := t.turns[owner.Key]
			return !live || (turn != nil || recheckPointers) &&
				(ctx.Err() != nil || !p.feed.NativeBindingCurrent(p.Path, e.Generation, owner))
		})
	}
	return p.same(base)
}

func (t *liveProject) conversation() liveChat {
	chat := liveChat{ID: opaque("chat", t.project.ID), Name: t.project.Name, Activity: t.activity}
	for key := range t.turns {
		host, _, _ := strings.Cut(key, "_")
		if !receiptHost(host) {
			chat.Hosts.add(host)
		}
	}
	return chat
}

// History may verify an issued live selection, never discover a new one.
// Recheck only the small subset contributing receipts or live indicators.
func (db *Service) confirmHistory(ctx context.Context, scope Scope, p *project, base *os.Root, entries []follow.Entry, bindings map[string][]follow.ObservedBinding) bool {
	pending := []liveProject{{project: p, history: true, turns: make(evidence.NativeTurns), owners: bindings}}
	t := &pending[0]
	live := make(map[string][]liveOwner)
	for _, s := range db.known {
		if s.project == p && s.Live && !s.temporary {
			live[s.entry.Generation] = s.owners
			maps.Copy(t.turns, s.turns)
		}
	}
	var indices []int
	for i, e := range entries {
		prev := live[e.Generation]
		if e.ReceiptSource == "" && len(prev) == 0 {
			continue
		}
		// A registered catalog can include idle pointers. Only previously
		// selected native turns and managed jobs have an activity claim.
		original := bindings[e.Generation]
		var selected []follow.ObservedBinding
		for _, b := range original {
			if receiptHost(b.Host) {
				selected = append(selected, b)
			}
		}
		if !e.Archived && e.Status != "completed" {
			for _, o := range prev {
				if o.Key == "" {
					selected = append(selected, o.ObservedBinding)
				} else if o.turn != nil && slices.Contains(original, o.ObservedBinding) {
					t.turns[o.Key] = o.turn
					selected = append(selected, o.ObservedBinding)
				}
			}
		}
		bindings[e.Generation] = selected
		indices = append(indices, i)
		t.entries = append(t.entries, e)
	}
	db.confirmInventory(ctx, scope, pending)
	if ctx.Err() != nil || t.project == nil || !p.same(base) {
		return false
	}
	for i, index := range indices {
		entries[index] = t.entries[i]
	}
	return true
}
