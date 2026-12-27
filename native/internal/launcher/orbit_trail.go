//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"strings"
)

// Extra space on the rim carries actual visit labels. The native monitor
// keeps project identity, step lookup, timestamps and dialogue authority.
type orbitStamp struct {
	Index  int    `json:"index"`
	Title  string `json:"title"`
	At     string `json:"at"`
	source visitSource
}

// The same clock label can occur twice. Keep the exact task and timestamp
// on the native side, also when earlier evidence changes the row positions.
type visitSource struct {
	root, ref, generation, step string
	temporary                   bool
	at                          int64
}

func sourceOf(p Project, v orbitVisit) visitSource {
	return visitSource{p.Root, p.Ref, p.Generation, p.Recent[v.position].ID, p.Temporary, v.at}
}

func (s orbitScene) stamp(index, rank int) (visitSource, bool) {
	for _, stamp := range s.Trail {
		if stamp.Index == index {
			if rank == 0 {
				return stamp.source, true
			}
			rank--
		}
	}
	return visitSource{}, false
}

func (s orbitScene) trailFor(state State) []orbitStamp {
	if len(s.keys) == 0 {
		return nil
	}
	projects := state.Projects
	if s.Mode == replay {
		projects = []Project{state.Current()}
	}
	var stamps []orbitStamp
	// Limit each label independently. A busy project must not evict another
	// project's entire trace from the dial.
	count := make([]int, len(s.keys))
	for _, v := range activityVisits(projects) {
		project := projects[v.project]
		step := project.Recent[v.position]
		key := project.Root
		if s.Mode == replay {
			key = step.ID
		}
		if index := slices.Index(s.keys, key); index >= 0 && count[index] < previewLimit {
			stamps = append(stamps, orbitStamp{index, strings.TrimSpace(step.ID + " " + stepTitle(step)), visitTime(project, v.position), sourceOf(project, v)})
			count[index]++
		}
	}
	return stamps
}
