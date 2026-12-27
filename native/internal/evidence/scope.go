//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"path"
	"regexp"
	"strings"
)

var datePrefix = regexp.MustCompile(`^\d+-\d+-`)

// WorkspaceCommands has already reduced shell syntax to individual actions.
func boundary(command string) (string, bool) {
	switch {
	case command == foreignTaskSwitch, command == "specrune task start", command == "specrune task create":
		return "", true
	case strings.HasPrefix(command, "specrune task create --slug "):
		return strings.TrimPrefix(command, "specrune task create --slug "), true
	case strings.HasPrefix(command, "specrune task start "):
		return strings.TrimPrefix(command, "specrune task start "), true
	}
	return "", false
}

func generationEvents(events []Event, q Query) []Event {
	floor := max(q.Created, q.Birth)
	// When both archive and active tasks own this name, a bare slug cannot
	// prove which one was meant prior to the current binding.
	if q.Reused && q.Birth == 0 {
		floor = max(floor, q.Bound)
	}
	// The create tool call itself is logged just before mkdir. Permit only
	// that immediately preceding command, never older phase or write calls.
	first := 0
	for first < len(events) && events[first].At < floor {
		first++
	}
	if q.Birth > 0 && first > 0 && floor-events[first-1].At <= 2000 {
		if strings.HasPrefix(events[first-1].Command, "specrune task create") {
			first--
		}
	}
	return events[first:]
}

// These operations identify their target directly without making it the
// current task. Planning documents commonly predate the first task start.
func directTarget(e Event) string {
	for _, prefix := range []string{"specrune task create --no-start --slug ", "specrune task add-context ", "specrune task archive "} {
		if target, ok := strings.CutPrefix(e.Command, prefix); ok {
			return target
		}
	}
	file := e.Path
	if strings.HasPrefix(e.Command, "tee '") {
		file = strings.TrimSuffix(strings.TrimPrefix(e.Command, "tee '"), "'")
	}
	if strings.HasPrefix(file, ".specrune/tasks/") {
		return path.Base(path.Dir(file))
	}
	return ""
}

// A single session may visit A, then B, then resume A. Retain every
// positively identified A interval, never the intervening work on B.
// Without any matching command (e.g. activation from another terminal),
// the binding time is a lower bound, not evidence about older events.
func forTask(events []Event, q Query) (out []Event, detached bool) {
	events = generationEvents(events, q)
	name := taskName(q.Dir)
	bare := datePrefix.ReplaceAllString(name, "")
	matches := func(ref string) bool { return ref != "" && (ref == name || ref == bare) }
	// If a later external pointer has no corresponding start in this log,
	// it may still own the tail after the last known switch.
	var lastBoundary int64
	for i := len(events) - 1; i >= 0; i-- {
		if _, ok := boundary(events[i].Command); ok && events[i].Command != foreignTaskSwitch {
			lastBoundary = events[i].At
			break
		}
	}
	after := max(q.Bound, q.Created, q.Birth)
	fallback := lastBoundary == 0 || lastBoundary < q.Bound
	var own bool
	for _, e := range events {
		if e.Command == foreignTaskSwitch {
			// Preserve local evidence preceding this switch even when the
			// original activation came from a pointer outside this log.
			own = false
			detached = e.At >= q.Bound
			fallback = fallback && !detached
			continue
		}
		if target := directTarget(e); target != "" {
			if matches(target) {
				out = append(out, e)
			}
			continue
		}
		if ref, ok := boundary(e.Command); ok {
			own = matches(ref)
			// An unresolved argument alone cannot identify a task. Accept a
			// start only in the second attested by the session pointer.
			if ref == "" && e.Command == "specrune task start" && q.Bound > 0 && e.At/1000 == q.Bound/1000 {
				own = true
			}
			if own {
				detached = false
			}
		}
		if own || (fallback && e.At >= after) {
			out = append(out, e)
		}
	}
	return out, detached
}
