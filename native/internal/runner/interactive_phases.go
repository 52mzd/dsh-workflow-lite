package runner

import "github.com/52mzd/dsh-workflow-lite/native/internal/client"

// Report verified observations only. Workflow Lite derives the task graph.
// A proposal is consumed on its first result, including rejection. Preserve
// tombstones until the end of the CLI batch so replays cannot advance status.
type phaseCalls map[string]string

func phaseStep(command string) string { return client.PhaseStep(command) }

func missingStep(output string) bool { return client.MissingStep(output) }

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
