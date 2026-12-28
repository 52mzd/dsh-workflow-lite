package sharedgoal

import (
	"encoding/json/v2"
	"errors"
	"regexp"
	"slices"
)

// Status is an observation, never a grant. The native caller may compare the
// run identity, but the renderer should see neither that identity nor a token.
type Status struct {
	Reason        string   `json:"reason"`
	Next          string   `json:"next,omitempty"`
	Step          string   `json:"step,omitempty"`
	Pending       string   `json:"pending,omitempty"`
	Round         int      `json:"round,omitzero"`
	Rounds        int      `json:"rounds,omitzero"`
	Completed     string   `json:"completed,omitempty"`
	Verdict       string   `json:"verdict,omitempty"`
	Skipped       string   `json:"skipped,omitempty"`
	Recovery      string   `json:"recovery,omitempty"`
	Rechecked     *bool    `json:"rechecked,omitempty"`
	MissingChecks []string `json:"missingChecks,omitempty"`
	RequiredFlags []string `json:"requiredFlags,omitzero"`
	Incompatible  bool     `json:"incompatible,omitzero"`

	Run       string `json:"-"`
	Revision  uint64 `json:"-"`
	Operation string `json:"-"`
	target    Target
}

const maxRounds = 50

var (
	runID       = regexp.MustCompile(`^[A-Za-z0-9_-]{10,80}$`)
	operationID = regexp.MustCompile(`^[0-9a-f]{32}$`)
	errStatus   = errors.New("无法核实共享 Goal 状态，请在原会话重新查询")
)

// Unlike preview, status has no echoed task or key. It is only meaningful for
// the exact process invocation and binding verified by the caller.
func (t Target) ParseStatus(raw []byte) (Status, error) {
	var r struct {
		Status
		Run                string `json:"run"`
		Revision           uint64 `json:"revision"`
		Operation          string `json:"operation"`
		CompatibilityIssue string `json:"compatibilityIssue"`
	}
	if !t.valid() || json.Unmarshal(raw, &r, json.RejectUnknownMembers(true)) != nil || r.Incompatible {
		return Status{}, errStatus
	}
	s := r.Status
	s.target = t
	s.Run, s.Revision, s.Operation = r.Run, r.Revision, r.Operation
	s.Incompatible = r.CompatibilityIssue != ""
	if !s.valid() {
		return Status{}, errStatus
	}
	return s, nil
}

// The two bundled templates use different numbers for the same action.
// External/one-step guard actions are outside the shared driver protocol.
var steps = map[string][]string{
	"test":      {"2.1"},
	"implement": {"2.1", "2.2"},
	"review":    {"2.2", "2.4"},
	"fix":       {"2.3", "2.5"},
	"commit":    {"3.3", "3.2"},
	"finish":    {"3.4", "3.3"},
	"archive":   {"3.4", "3.3"},
}

func closing(action string) bool {
	return action == "commit" || action == "finish" || action == "archive"
}

func (s Status) valid() bool {
	if s.Reason != "active" && (s.Recovery != "" || s.RequiredFlags != nil || s.Incompatible || s.MissingChecks != nil) {
		return false
	}
	// A checkpoint is available only for active or finished runs. Even then
	// an outstanding operation is not a confirmed result.
	canReport := s.Reason == "active" || s.Reason == "done"
	if !canReport && s.Rounds != 0 {
		return false
	}
	if (!canReport || s.Pending != "") &&
		(s.Completed != "" || s.Skipped != "" || s.Verdict != "" || s.Rechecked != nil) {
		return false
	}
	if s.Reason == "idle" {
		return s.Run == "" && s.Revision == 0 && s.Next == "" && s.Step == "" &&
			s.Pending == "" && s.Operation == "" && s.Round == 0
	}
	if !runID.MatchString(s.Run) || s.Revision == 0 || s.Revision > (1<<53)-1 ||
		s.Round < 0 || s.Round > maxRounds || s.Rounds < 0 || s.Rounds > maxRounds || (s.Rounds > 0 && s.Round > s.Rounds) {
		return false
	}
	if (s.Pending == "") != (s.Operation == "") {
		return false
	}
	if s.Pending != "" && (!operationID.MatchString(s.Operation) || (s.Pending != "recheck" && steps[s.Pending] == nil)) {
		return false
	}
	switch s.Reason {
	case "revoked":
		// Revocation replaces Next but preserves an outstanding operation.
		return s.Next == "revoked" && s.Step == "" && s.validRound(s.Pending)
	case "done":
		return s.Next == "done" && s.Step == "" && s.Pending == "" && s.Round > 0 &&
			(s.Rechecked == nil || *s.Rechecked) && s.validProgress()
	case "active", "changed":
		if !slices.Contains(steps[s.Next], s.Step) || !s.validRound(s.Next) ||
			(s.Pending != "" && s.Pending != s.Next && !(s.Pending == "recheck" && closing(s.Next))) {
			return false
		}
		return s.Reason == "changed" || (s.validProgress() && s.validRecovery())
	}
	return false
}

func (s Status) validRound(action string) bool {
	switch action {
	case "", "review":
		return true
	case "test", "implement":
		return s.Round == 0
	default: // Repairs and closing actions follow a confirmed review.
		return s.Round > 0
	}
}

func (s Status) validProgress() bool {
	if s.Skipped != "" && (s.Completed != "commit" || s.Skipped != "unchanged") {
		return false
	}
	if s.Verdict != "" && s.Completed != "review" {
		return false
	}
	switch s.Completed {
	case "":
		// A missing checkpoint can leave even a finished run without an
		// identifiable endpoint. Never infer that a review succeeded.
		return true
	case "test":
		return s.Next == "implement" && s.Step == "2.2"
	case "implement", "fix":
		return s.Next == "review" && (s.Completed == "fix") == (s.Round > 0)
	case "review":
		if s.Next == "fix" {
			return s.Verdict == "red"
		}
		if s.Next != "done" && s.Next != "commit" && s.Next != "finish" {
			return false
		}
		if s.Recovery == "inspect" || s.Recovery == "recheck" {
			return s.Verdict == ""
		}
		return s.Verdict == "green"
	case "commit":
		return s.Next == "finish" || s.Next == "done"
	case "finish":
		return s.Next == "archive" || s.Next == "done"
	case "archive":
		return s.Next == "done"
	}
	return false
}

func (s Status) validRecovery() bool {
	if s.Incompatible && (s.Recovery != "inspect" || s.Pending != "") {
		return false
	}
	if s.Rechecked != nil && (!closing(s.Next) || s.Recovery == "inspect" || *s.Rechecked != (s.Recovery == "resume")) {
		return false
	}
	if len(s.MissingChecks) != 0 {
		switch s.Recovery {
		case "retry-checks", "recheck", "inspect", "reconcile":
		default:
			return false
		}
		seen := make(map[string]bool)
		for _, id := range s.MissingChecks {
			if !acID.MatchString(id) || seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	if s.Recovery == "inspect" {
		return s.RequiredFlags == nil
	}
	// Legacy checkpoints omit requiredFlags. A present empty list means the
	// driver knows the selection and needs no additional command arguments.
	if s.RequiredFlags != nil {
		for i, f := range s.RequiredFlags {
			if (f != "--verify" && f != "--assertion" && f != "--rounds") || slices.Contains(s.RequiredFlags[:i], f) {
				return false
			}
		}
		if slices.Contains(s.RequiredFlags, "--rounds") != (s.Recovery == "extend-rounds") ||
			(s.Recovery == "add-assertion" && !slices.Contains(s.RequiredFlags, "--assertion")) {
			return false
		}
	}
	if s.Pending != "" {
		return s.Recovery == "reconcile"
	}
	switch s.Recovery {
	case "retry-checks", "add-assertion":
		return s.Next == "review"
	case "recheck":
		return s.Rechecked != nil && !*s.Rechecked
	case "extend-rounds":
		return s.Next == "fix" && s.Round < maxRounds && s.Round == s.Rounds
	case "resume":
		return s.Next != "fix" || (s.Round < maxRounds && (s.Rounds == 0 || s.Round < s.Rounds))
	}
	return false
}
