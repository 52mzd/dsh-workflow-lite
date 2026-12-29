// Package projection converts bounded workspace facts and scoped tool calls
// to a transient read-only task graph using the plugin's projection sources.
// It never opens a workspace, a session log or a client process.
package projection

//go:generate node build.mjs

// Input contains one task generation. Previous is the last Result.History.
// DefinitionsOnly returns the explicitly titled steps used by management,
// without display-only headings, presets, task artifacts or progress.
// Fresh contains a task-scoped snapshot. Old labels alone carry no receipts.
// A key in Sizes means a file exists, even when its length is zero.
// PRD is the bounded prd.md preview. HasImplement and HasCheck indicate
// that the corresponding JSONL manifest has at least one nonblank line.
// HasResearch reports a verified nonempty report under this task's research/.
type Input struct {
	Root, Dir, Ref, Title, Status, Phase, Markdown string
	PRD                                            string
	HasImplement, HasCheck, HasResearch            bool
	Sizes                                          map[string]int64
	Previous, Fresh                                []Step
	Events                                         []Event
	Full, DefinitionsOnly                          bool
}

// Event is a tool call, scoped to this workspace and task by the source.
// Command implies an exec call unless the caller identifies another tool.
// Independent sessions must not share step boundaries.
type Event struct {
	Command string `json:"command,omitempty"`
	At      int64  `json:"at,omitempty"`
	Via     string `json:"via,omitempty"`
	Session string `json:"session,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Path    string `json:"path,omitempty"`
	Skill   string `json:"skill,omitempty"`
}

type Step struct {
	ID       string `json:"id"`
	Title    string `json:"title,omitempty"`
	Via      string `json:"via,omitempty"`
	Inferred bool   `json:"inferred,omitempty"`
	Signal   bool   `json:"signal,omitempty"`
	At       int64  `json:"at,omitempty"`
}

// Recorded always reflects the follow view. Steps may additionally contain
// the rest of the definition for the full view. Evidence excludes phase
// fallback cards. Only History is carried forward, so artifact evidence is
// re-evaluated against current files. Cursor is an explicit main-session
// --step unless a newer signal points elsewhere. LatestID and LatestAt
// let the caller apply the same check to a DSH projection's currentStep.
type Result struct {
	Steps, Recorded, Evidence, History []Step
	Nodes                              []Node
	Edges                              []Edge
	Cursor, LatestID                   string
	CursorAt, LatestAt                 int64
}

type Node struct {
	ID, Label, Description, Prompt, File string
	X, Y                                 float64
}

type Edge struct{ From, To, When string }
