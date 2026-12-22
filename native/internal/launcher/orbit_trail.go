//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"strings"
)

// Extra space on the rim carries actual visit labels. The native monitor
// keeps project identity, step lookup, timestamps and dialogue authority.
type orbitStamp struct {
	Index int    `json:"index"`
	Title string `json:"title"`
	At    string `json:"at"`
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
	for _, v := range activityVisits(projects) {
		project := projects[v.project]
		step := project.Recent[v.position]
		key := project.Root
		if s.Mode == replay {
			key = step.ID
		}
		if index := slices.Index(s.keys, key); index >= 0 {
			stamps = append(stamps, orbitStamp{index, strings.TrimSpace(step.ID + " " + stepTitle(step)), visitTime(project, v.position)})
			if len(stamps) == previewLimit {
				break
			}
		}
	}
	return stamps
}
