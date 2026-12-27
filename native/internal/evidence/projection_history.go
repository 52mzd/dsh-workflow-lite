//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"encoding/json"
	"time"
)

// Match projection.ts mergeSteps: the diagram determines display order,
// the saved step list supplies metadata and any missing steps. Do not carry
// labels, descriptions, prompts, files or raw node data into the local RPC.
func (p *projection) history() *ProjectionHistory {
	if p.cachedHistory == nil {
		p.cachedHistory = p.mergeHistory()
		p.Document.Nodes, p.Document.Edges = nil, nil
	}
	if len(p.cachedHistory.Steps) == 0 {
		return nil
	}
	return p.cachedHistory
}

func (p *projection) mergeHistory() *ProjectionHistory {
	history := new(ProjectionHistory)
	if saved, err := time.Parse(time.RFC3339Nano, p.SavedAt); err == nil {
		history.SavedAt = max(0, saved.UnixMilli())
	}
	if history.SavedAt == 0 && p.Cursor.Time != nil {
		history.SavedAt = max(0, *p.Cursor.Time)
	}
	index := make(map[string]int)
	for _, raw := range p.Document.Nodes {
		var node struct {
			ID, Type string
			Data     struct {
				Via      string
				Inferred bool
			}
		}
		if json.Unmarshal(raw, &node) != nil || !stepID.MatchString(node.ID) {
			continue
		}
		switch node.Type {
		case "wfResource", "wfInput", "wfTrigger":
			continue
		}
		if _, present := index[node.ID]; present {
			continue
		}
		step := Step{ID: node.ID, Inferred: node.Data.Inferred}
		if node.Data.Via == "subagent" {
			step.Via = "subagent"
		}
		index[node.ID] = len(history.Steps)
		history.Steps = append(history.Steps, step)
	}
	for _, saved := range p.Steps {
		if !stepID.MatchString(saved.ID) {
			continue
		}
		i, present := index[saved.ID]
		if !present {
			i = len(history.Steps)
			index[saved.ID] = i
			history.Steps = append(history.Steps, Step{ID: saved.ID})
		}
		step := &history.Steps[i]
		step.At, step.Inferred = max(0, saved.At), saved.Inferred
		if saved.Via == "subagent" || saved.Via == "main" {
			step.Via = saved.Via
		}
	}
	return history
}
