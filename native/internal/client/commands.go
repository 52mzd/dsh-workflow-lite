package client

import (
	"regexp"
	"strings"
)

var phaseCommand = regexp.MustCompile("^specrune[ \t]+context[ \t]+--mode[ \t]+phase[ \t]+--step[ \t]+([0-9]+[.][0-9]+)$")
var wrappedCommand = regexp.MustCompile("^(?:/bin/)?(?:sh|bash|zsh) -lc '([^']+)'$")

// PhaseStep accepts a single explicit phase command. A matching invocation
// still requires a successful tool result, a known session and a binding.
func PhaseStep(command string) string {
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

func MissingStep(output string) bool {
	return strings.Contains(output, "workflow.md 里找不到该步骤")
}

// Accept only the exact session prefix added by the SpecRune Pi extension.
func PiCommand(session, tool, command string) string {
	switch tool {
	case "bash":
		return strings.TrimPrefix(command, "export SPECRUNE_CONTEXT_ID='pi_"+session+"'; ")
	case "powershell":
		return strings.TrimPrefix(command, "$env:SPECRUNE_CONTEXT_ID = 'pi_"+session+"'; ")
	}
	return ""
}
