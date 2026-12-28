package sharedgoal

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Preview contains only display data. In particular, a preview scope is not
// permission to run and must never be returned to the renderer.
type Preview struct {
	Branch       string              `json:"branch"`
	Grants       []string            `json:"grants"`
	Rounds       int                 `json:"rounds"`
	Writable     []string            `json:"writable"`
	Tests        []string            `json:"tests"`
	Context      []string            `json:"context"`
	Materials    []string            `json:"materials"`
	Criteria     int                 `json:"criteria"`
	Deliverables map[string][]string `json:"deliverables"`
	Next         string              `json:"next"`
	Step         string              `json:"step"`
	Endpoint     string              `json:"endpoint"`
	HasAssertion bool                `json:"hasAssertion"`
}

type previewReply struct {
	Preview
	Root      string   `json:"root"`
	Host      string   `json:"host"`
	Key       string   `json:"key"`
	Task      string   `json:"taskRef"`
	Criteria  *int     `json:"criteria"` // Zero criteria is a valid result, omission isn't.
	Steps     int      `json:"steps"`
	Scope     string   `json:"scope"`
	Notice    string   `json:"notice"`
	Verify    []string `json:"verify"`
	Assertion *string  `json:"assertion"`
	Profile   *struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
	} `json:"profile"`
	ProfileAssertion *bool             `json:"profileAssertion"`
	Checks           map[string]string `json:"checks"`
	Initial          struct {
		Head  string `json:"head"`
		Data  string `json:"data"`
		Modes []*int `json:"modes"`
	} `json:"initial"`
}

var (
	scopeID = regexp.MustCompile(`^[0-9a-f]{24}$`)
	digest  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	headID  = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	acID    = regexp.MustCompile(`^AC[1-9][0-9]*$`)
)

func (t Target) ParsePreview(raw []byte, p Plan) (Preview, error) {
	var r previewReply
	if !t.valid() || p.validate() != nil || json.Unmarshal(raw, &r, json.RejectUnknownMembers(true)) != nil ||
		r.Root != t.Root || r.Host != t.Host || r.Key != t.Key || r.Task != t.Task ||
		!r.validSnapshot() || !r.matchesPlan(p) || !r.validMaterials(t.Task) || !r.validChecks(p) {
		return Preview{}, errors.New("共享 Goal 预览与当前任务或所选范围不符，请重新核对")
	}
	r.Preview.Criteria = *r.Criteria
	r.Preview.HasAssertion = r.Assertion != nil
	return r.Preview, nil
}

func (r *previewReply) validSnapshot() bool {
	if !singleLine(r.Branch) || !scopeID.MatchString(r.Scope) || !headID.MatchString(r.Initial.Head) ||
		!digest.MatchString(r.Initial.Data) || len(r.Initial.Modes) != len(r.Writable)+len(r.Context) {
		return false
	}
	for _, mode := range r.Initial.Modes {
		if mode != nil && (*mode < 0 || *mode > 0o777) {
			return false
		}
	}
	return true
}

func (r *previewReply) matchesPlan(p Plan) bool {
	grants := []string{"implement", "review", "fix"}
	if len(p.Tests) > 0 {
		grants = append([]string{"test"}, grants...)
	}
	endpoint := "review"
	if closing := p.closing(); len(closing) > 0 {
		grants = append(grants, closing...)
		endpoint = closing[len(closing)-1]
	}
	return r.Next == grants[0] && r.Step == "2.1" && r.Steps == 110 &&
		slices.Equal(r.Grants, grants) && r.Endpoint == endpoint && r.Rounds == *p.Repairs+1 &&
		slices.Equal(r.Writable, slices.Concat(p.Files, p.Tests)) && r.Tests != nil &&
		slices.Equal(r.Tests, p.Tests) && r.Context != nil && slices.Equal(r.Context, p.Read)
}

func (r *previewReply) validMaterials(task string) bool {
	if r.Criteria == nil || *r.Criteria < 0 || r.Deliverables == nil ||
		len(r.Materials) < 2 || !slices.Contains(r.Materials, task+"/prd.md") {
		return false
	}
	seen := make(map[string]bool)
	for _, name := range r.Materials {
		if !fs.ValidPath(name) || name == "." || !singleLine(name) || strings.ContainsAny(name, "\\:") ||
			strings.Contains(name, "/.") || seen[name] || (strings.HasPrefix(name, ".") &&
			!strings.HasPrefix(name, ".specrune/spec/") && !strings.HasPrefix(name, ".specrune/tasks/")) {
			return false
		}
		seen[name] = true
	}
	writable := make(map[string]bool, len(r.Writable))
	for _, name := range r.Writable {
		writable[name] = true
	}
	for id, paths := range r.Deliverables {
		if !r.knownCriterion(id) || len(paths) == 0 {
			return false
		}
		listed := make(map[string]bool)
		for _, name := range paths {
			if !writable[name] || listed[name] {
				return false
			}
			listed[name] = true
		}
	}
	return true
}

func (r *previewReply) knownCriterion(id string) bool {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "AC"))
	return acID.MatchString(id) && err == nil && n <= *r.Criteria
}

func (r *previewReply) validChecks(p Plan) bool {
	if r.HasAssertion || !commandValid(r.Verify) || (r.Assertion != nil && !singleLine(*r.Assertion)) ||
		(len(p.Tests) > 0 && r.Assertion == nil) || (p.Assertion != "" && (r.Assertion == nil || *r.Assertion != p.Assertion)) {
		return false
	}
	if name, ok := strings.CutPrefix(p.Verify, "@"); ok {
		// The trusted driver reads the profile. Never open it a second time or
		// hand its command, assertion or expected output lines to the page.
		if r.Profile == nil || r.Profile.Name != name || !digest.MatchString(r.Profile.Digest) ||
			r.ProfileAssertion == nil || *r.ProfileAssertion != (r.Assertion != nil && p.Assertion == "") {
			return false
		}
		for id, line := range r.Checks {
			if !r.knownCriterion(id) || !singleLine(line) {
				return false
			}
		}
		return true
	}
	var command []string
	return r.Profile == nil && r.ProfileAssertion == nil && r.Checks == nil &&
		(r.Assertion != nil) == (p.Assertion != "") &&
		json.Unmarshal([]byte(p.Verify), &command) == nil && slices.Equal(command, r.Verify)
}
