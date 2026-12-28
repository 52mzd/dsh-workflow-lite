package runner

import "context"

// A Turn is resolved by the native host. The renderer never supplies a
// program path, a protocol request id, or an arbitrary resume argument.
type Turn struct {
	Engine, Executable, Workspace, Prompt, Model, Provider, Resume string
	// Resolved by the host from verified local Pi metadata. Passing a
	// prefix to --session could otherwise match an unrelated session.
	SessionFile string
	// For task-linked receipt hosts only. Never copied into the user's
	// settings, execution history or the parent process environment.
	SpecRuneCLI string `json:"-"`
}

// Protocol adapters call hooks serially. A request context ends when the
// client revokes the question, independently of cancellation of the run.
type Hooks struct {
	Session  func(id string) error
	Accepted func() error
	Output   func(text string)
	Phase    func(id string)
	Activity func(text string)
	Ask      func(context.Context, Question) (Reply, error)
}

type Question struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Message string          `json:"message,omitempty"`
	Items   []InputQuestion `json:"items,omitempty"`
}
type InputQuestion struct {
	ID          string   `json:"id"`
	Header      string   `json:"header"`
	Question    string   `json:"question"`
	Detail      string   `json:"detail"`
	Options     []Option `json:"options"`
	MultiSelect bool     `json:"multiSelect"`
	IsOther     bool     `json:"isOther"`
}
type Option struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}
type Reply struct {
	Allow   bool     `json:"allow"`
	Answers []Answer `json:"answers,omitempty"`
}
type Answer struct {
	ID       string   `json:"id"`
	Selected []string `json:"selected"`
	Custom   string   `json:"custom,omitempty"`
}
