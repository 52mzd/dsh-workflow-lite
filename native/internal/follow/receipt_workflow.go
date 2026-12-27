//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

var (
	receiptHeading = regexp.MustCompile(`(?m)^####[ \t]+([0-9]+\.[0-9]+)[ \t]+([^\r\n]+)`)
	receiptMarker  = regexp.MustCompile("`?\\[[^\\]]*\\]`?$")
	reviewTitle    = regexp.MustCompile(`(?i)^(?:review|check|审查|评审|审核)(?:$|[ \t]*[—–:：-])`)
)

func (s receiptScope) workflow(w receipts.Window, now time.Time) receipts.Workflow {
	// A heartbeat or a pointer alone never needs the project guide.
	if !slices.ContainsFunc(w.Events, func(e receipts.Event) bool {
		return e.Kind == "active" && e.ExpiresAt.After(now)
	}) || !slices.ContainsFunc(w.Events, func(e receipts.Event) bool {
		return e.Kind == "begin" && e.Step != ""
	}) {
		return receipts.Workflow{}
	}
	guide, _ := readPrivateFile(s.spec, "workflow.md", 2<<20)
	return receiptWorkflow(guide)
}

// Match parseWorkflowSteps: retain the first nonempty title per ID and
// ignore trailing requirement markers. Only an execution-phase heading can
// designate the review. Names mentioning a review later (e.g. Fix) cannot.
func receiptWorkflow(guide []byte) receipts.Workflow {
	def := receipts.Workflow{Defined: map[string]bool{}}
	const marks = "*_`"
	for _, match := range receiptHeading.FindAllSubmatch(guide, -1) {
		id := string(match[1])
		title := receiptMarker.ReplaceAllString(strings.TrimSpace(string(match[2])), "")
		title = strings.TrimSpace(strings.Trim(strings.TrimSpace(title), marks))
		if title == "" || def.Defined[id] {
			continue
		}
		def.Defined[id] = true
		if def.Review == "" && strings.HasPrefix(id, "2.") && reviewTitle.MatchString(title) {
			def.Review = id
		}
	}
	return def
}
