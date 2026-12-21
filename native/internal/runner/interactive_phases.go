package runner

import (
	"regexp"
	"strings"
)

// Report verified observations only. Workflow Lite derives the task graph.
// A proposal is consumed on its first result, including rejection. Preserve
// tombstones until the end of the CLI batch so replays cannot advance status.
type phaseCalls map[string]string

var phaseCommand = regexp.MustCompile("^specrune[ \t]+context[ \t]+--mode[ \t]+phase[ \t]+--step[ \t]+([0-9]+[.][0-9]+)$")
var wrappedCommand = regexp.MustCompile("^(?:/bin/)?(?:sh|bash|zsh) -lc '([^']+)'$")

func phaseStep(command string) string {
	command = strings.TrimSpace(command)
	if len(command) > 512 {
		return ""
	}
	if parts := wrappedCommand.FindStringSubmatch(command); len(parts) > 0 {
		command = parts[1]
	}
	if parts := phaseCommand.FindStringSubmatch(command); len(parts) > 0 {
		return parts[1]
	}
	return ""
}

func missingStep(output string) bool {
	return strings.Contains(output, "workflow.md 里找不到该步骤")
}

func (calls phaseCalls) propose(id, command string) {
	if id == "" {
		return
	}
	step := phaseStep(command)
	if active, exists := calls[id]; exists && active != step {
		calls.reject(id)
	} else if step != "" {
		calls[id] = step
	}
}

func (calls phaseCalls) reject(id string) {
	if id != "" {
		calls[id] = ""
	}
}

func (calls phaseCalls) finish(r *turnRPC, id string, success bool) {
	if step := calls[id]; step != "" {
		calls.reject(id)
		if success && r.ctx.Err() == nil {
			if r.ui.Phase != nil {
				r.ui.Phase(step)
			}
			r.activity("SpecRune · " + step)
		}
	}
}
