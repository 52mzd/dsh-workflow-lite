//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"maps"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// Reserve distinct inks for visible projects. Polling may reorder rows, so
// keep existing assignments and recycle a colour only after its owner leaves.
var orbitInks = [...]uint32{
	0x4ce8bf, 0xfe7796, 0x6baeff, 0xffca79, 0xc29aff, 0xd4ed77, 0x6ee2f9,
	0xff9670, 0xa6abff, 0x75e695, 0xff98db, 0xf1e098, 0x97cbd4, 0xbfe7ff,
}

func assignInks(previous map[string]uint32, projects []Project) map[string]uint32 {
	next := make(map[string]uint32, len(projects))
	var used = map[uint32]bool{}
	for _, p := range projects {
		if ink := previous[p.Root]; ink != 0 {
			next[p.Root], used[ink] = ink, true
		}
	}
	for i, p := range projects {
		if next[p.Root] != 0 {
			continue
		}
		ink := orbitInks[i%len(orbitInks)]
		for _, candidate := range orbitInks {
			if !used[candidate] {
				ink = candidate
				break
			}
		}
		next[p.Root], used[ink] = ink, true
	}
	return next
}

type orbitTarget struct {
	key  string
	rank int // -1 for a row, otherwise the visit's position from newest
}
type orbitFocus struct {
	inks       *core.Memo[map[string]uint32]
	menuFocus  *core.Signal[orbitTarget]
	rimFocus   *core.Signal[string]
	peekChoice *core.Signal[string]
	peekVisit  *core.Signal[visitSource]
}

func (o orbitFocus) choosePeek(root string) {
	if root != o.peekChoice.GetUntracked() {
		o.peekVisit.Set(visitSource{})
		o.peekChoice.Set(root)
	}
}

func newOrbitFocus(cx *core.Scope, state func() State) orbitFocus {
	var palette map[string]uint32
	return orbitFocus{
		inks: core.NewMemoFunc(cx, func() map[string]uint32 {
			palette = assignInks(palette, state().Projects)
			return palette
		}, maps.Equal[map[string]uint32, map[string]uint32]),
		menuFocus:  core.NewSignal(cx, orbitTarget{}),
		rimFocus:   core.NewSignal(cx, ""),
		peekChoice: core.NewSignal(cx, ""),
		peekVisit:  core.NewSignal(cx, visitSource{}),
	}
}
func (o orbitFocus) projectInk(p Project) core.Color {
	if o.inks != nil {
		if ink := o.inks.Get()[p.Root]; ink != 0 {
			return core.RGB(ink)
		}
	}
	return core.RGB(orbitInks[0])
}

func (o orbitFocus) orbitLit(key string) bool {
	if o.menuFocus == nil || key == "" {
		return false
	}
	if target := o.menuFocus.Get(); target.key != "" {
		return target.key == key
	}
	return o.rimFocus.Get() == key
}

func (o orbitFocus) bindOrbitFocus(v *core.View, key string, rank int) {
	if o.menuFocus == nil || key == "" {
		return
	}
	enter, leave := v.OnMouseEnter, v.OnMouseLeave
	target := orbitTarget{key, rank}
	inside := false
	clear := func() {
		if inside && o.menuFocus.GetUntracked() == target {
			o.menuFocus.Set(orbitTarget{})
		}
		inside = false
	}
	// A pressed row can be removed before mouseleave (e.g. history →
	// dialogue). Dispose its focus with the row, even during a live update.
	v.Children = append(v.Children, core.Dynamic(func(cx *core.Scope) core.Node {
		cx.Cleanup(clear)
		return nil
	}))
	v.OnMouseEnter = func(e core.MouseEvent) {
		inside = true
		if enter != nil {
			enter(e)
		}
		o.rimFocus.Set("")
		o.menuFocus.Set(target)
	}
	v.OnMouseLeave = func(e core.MouseEvent) {
		if leave != nil {
			leave(e)
		}
		clear()
	}
}

func (o orbitFocus) sceneInks(scene orbitScene) []string {
	inks := o.inks.Get()
	values := make([]string, len(scene.keys))
	for i, key := range scene.keys {
		if scene.Mode == replay {
			key = scene.root
		}
		values[i] = fmt.Sprintf("#%06x", inks[key])
	}
	return values
}

// Separate focus messages never touch the replay cursor, revision or pulses.
// Only an index within the currently rendered snapshot crosses the bridge.
type orbitHighlight struct {
	Type  string `json:"type"`
	Rev   int    `json:"rev"`
	Index int    `json:"index"`
	Rank  int    `json:"rank"`
}

func (s orbitScene) highlight(target orbitTarget) orbitHighlight {
	index := -1
	if target.key != "" {
		index = slices.Index(s.keys, target.key)
	}
	if target.rank >= 0 {
		if _, ok := s.stamp(index, target.rank); !ok {
			target.rank = -1
		}
	}
	return orbitHighlight{Type: "focus", Rev: s.Rev, Index: index, Rank: target.rank}
}
