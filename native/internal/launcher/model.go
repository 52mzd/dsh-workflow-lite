//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import "github.com/nsgo-dev/nsgo/core"

// Project contains display-safe, immutable evidence only. No prompts,
// transcripts, filesystem handles or approval tokens belong in this model.
type Project struct {
	Root, Name            string
	Task, Ref, Generation string
	SpecRune              string // current turn's operation label when no task is bound
	Host                  string // client ID, "both" for Codex + DSH, or "multiple"
	Status                string // chat, running, waiting, completed, idle, active, offline, uninitialized, loading
	Temporary             bool   // discovered activity, no workspace access
	Managed, Paused       bool
	Phase                 string // localized handoff stage
	Round                 int
	JobID                 string // binds controls to this managed job only
	Issue                 string
	Updated               int64  // Unix milliseconds
	Current               string // Step ID
	Steps                 []Step
	Edges                 []Edge
	Diagram               *Diagram    // optional read-only Workflow Lite geometry
	Recent                []Step      // chronological observations, may contain repeats
	RecentAt              []int64     // aligned millisecond timestamps of actual visits
	RecentMeta            []VisitMeta // display labels only, never used to locate a dialogue
}

type Step struct {
	ID, Title, Status string
}
type Edge struct {
	From, To string
	Taken    bool
}

// The empty value keeps existing monitor preferences on the original skin.
type Skin string

const (
	SkinOriginal Skin = ""
	SkinRing     Skin = "arc-ring"
	SkinDesktop  Skin = "arc-desktop"
)

func (s Skin) Valid() bool {
	return s == SkinOriginal || s.Stellar()
}

func (s Skin) Stellar() bool {
	return s == SkinRing || s == SkinDesktop
}

type State struct {
	Skin           Skin
	CanDesktop     bool      // workspace available for an interactive transparent overlay
	Projects       []Project // active projects only
	RegisteredOnly bool
	Selected       int
	Page           string // compact, peek, list, directory, graph, settings, orbit, dialogue
	ManualExpand   bool
	PreviewPinned  bool // desktop ring only, independent of the window level
	LivePreview    bool
	Dialogue       Dialogue // ephemeral, only while inspecting one step
	Desktop        bool     // user prefers the desktop layer
	CanLevel       bool
	Notice         string
	Waiting        string // short label for an actionable request in this app
}

func (s State) displaySkin() Skin {
	if !s.Skin.Valid() {
		return SkinOriginal
	}
	if s.Skin == SkinDesktop && !s.CanDesktop {
		return SkinRing
	}
	return s.Skin
}

// FloatingRing includes the small-screen fallback, without changing the
// user's saved desktop choice when the display becomes available again.
func (s State) FloatingRing() bool {
	return s.displaySkin() == SkinRing
}

// RestingPage applies the saved pin only when the desktop ring is available.
func (s State) RestingPage() string {
	if s.displaySkin() == SkinDesktop && s.PreviewPinned {
		return preview
	}
	return "compact"
}

// Keep the preference when the desktop skin falls back to a floating ring.
// Explicit step reads are available on both skins regardless of this setting.
func (s State) LivePreviewEnabled() bool {
	return s.LivePreview && s.displaySkin() == SkinDesktop
}

func (s State) Current() Project {
	if s.Selected >= 0 && s.Selected < len(s.Projects) {
		return s.Projects[s.Selected]
	}
	return Project{}
}

// Action targets the visible project path, or the job ID for pause/resume/return.
// Window commands have no target.
type Action func(command, target string)

// TaskDocument is an ephemeral excerpt for the native reader, never for WebGL.
type TaskDocument struct{ Label, Text string }

// VisitExcerpt exists only while the user is inspecting the native log.
// It never belongs to Project, the canvas, or the orbit renderer.
type VisitExcerpt struct {
	StepID, Host, Text string
	At                 int64
}

type View struct {
	Documents    func(*core.Scope, Project) func() []TaskDocument
	PreviewVisit func(*core.Scope, Project, int) func() Dialogue
	VisitHistory func(*core.Scope, Project) func() []VisitExcerpt
	// Orbit is an optional, dedicated local renderer. No studio RPC is attached.
	Orbit  func(*core.Scope) core.WebView
	Canvas func(*core.Scope) core.WebView
	State  func() State
	Act    Action
	Drag   func(core.Node) core.Node
	Drop   func([]string)

	placement *placement
	hover     *hoverMenu
}
