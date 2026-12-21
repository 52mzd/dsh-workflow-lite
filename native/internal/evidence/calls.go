//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

type arguments struct {
	Cmd, Command                     any
	Argv                             []string
	Workdir, Cwd, Name, Input, Patch string
	FilePath                         string `json:"file_path"`
	AgentType                        string `json:"agent_type"`
}

func decodeArguments(raw json.RawMessage) arguments {
	var args arguments
	if len(raw) > 0 && raw[0] == '"' {
		var text string
		if json.Unmarshal(raw, &text) != nil {
			return args
		}
		if !strings.HasPrefix(strings.TrimSpace(text), "{") {
			args.Cmd = text
			return args
		}
		raw = []byte(text)
	}
	if len(raw) != 0 && json.Unmarshal(raw, &args) != nil {
		return arguments{}
	}
	return args
}

var (
	shellWrapper = regexp.MustCompile(`^(?:/bin/)?(?:bash|sh|zsh)\s+-(?:lc|c)\s+'([^']+)'$`)
	patchPath    = regexp.MustCompile(`(?m)^\*\*\* (?:Add File|Update File|Delete File|Move to): ([^\r\n]+)`)
	// Narrow retained commands to inputs of stepDefinitions.ts and signals.ts.
	// The actual step/rollback/write decisions remain in those sources.
	relevant = regexp.MustCompile(`\bspecrune\s+(?:context|task)\b|\bgit\s+(?:commit|revert|reset|restore|checkout|stash)\b|\btee\s|\b(?:cat|printf|echo)\b[^\n]*>|write_text|writeFile|open\([^)]+,\s*['"][wa]`)
)

func (a arguments) command() string {
	for _, field := range []any{a.Cmd, a.Command} {
		switch value := field.(type) {
		case string:
			value = strings.TrimSpace(value)
			if m := shellWrapper.FindStringSubmatch(value); m != nil {
				return m[1]
			}
			if value != "" {
				return value
			}
		case []any:
			a.Argv = nil
			for _, arg := range value {
				word, ok := arg.(string)
				if !ok {
					return ""
				}
				a.Argv = append(a.Argv, word)
			}
		}
	}
	if len(a.Argv) == 3 && (a.Argv[1] == "-lc" || a.Argv[1] == "-c") {
		switch filepath.Base(a.Argv[0]) {
		case "bash", "zsh", "sh":
			return a.Argv[2]
		}
	}
	// Non-shell argv is already tokenized. An argument containing a
	// semicolon (e.g. a commit message) cannot introduce another command.
	words := make([]string, len(a.Argv))
	for i, arg := range a.Argv {
		word, err := syntax.Quote(arg, syntax.LangBash)
		if err != nil {
			return ""
		}
		words[i] = word
	}
	return strings.Join(words, " ")
}

func appendCall(events []Event, root, base string, c call, at int64, batch int) []Event {
	name := strings.TrimPrefix(c.Name, "functions.")
	if name == "exec" && c.Type == "custom_tool_call" {
		return codeCalls(events, root, base, c.Input, at)
	}
	args := decodeArguments(c.Arguments)
	if c.Input != "" {
		args.Input = c.Input
	}
	return appendInvocation(events, root, base, name, args, at, batch)
}

func appendInvocation(events []Event, root, base, name string, args arguments, at int64, batch int) []Event {
	cwd := cmp.Or(args.Workdir, args.Cwd, base)
	if !filepath.IsAbs(cwd) {
		cwd = filepath.Join(base, cwd)
	}
	e := Event{At: at, Via: "main", Tool: name}
	switch name {
	case "exec_command", "shell_command", "shell", "bash", "exec":
		cmd := args.command()
		if len(cmd) == 0 || len(cmd) > 64<<10 || !relevant.MatchString(cmd) {
			return events
		}
		e.Tool = "exec"
		parts, ordered := sessionCommands(cmd, root, cwd)
		if ordered && len(parts) > 1 {
			e.Batch = batch
		}
		for _, part := range parts {
			e.Command = part
			events = append(events, e)
		}
		return events
	}
	if !inside(root, cwd) {
		return events
	}
	switch name {
	case "write", "edit", "apply_patch":
		if args.FilePath == "" && name == "apply_patch" {
			for _, m := range patchPath.FindAllStringSubmatch(cmp.Or(args.Input, args.Patch), 512) {
				e.Path = workspacePath(root, cwd, strings.TrimSpace(m[1]))
				if e.Path != "" {
					events = append(events, e)
				}
			}
			return events
		}
		e.Path = workspacePath(root, cwd, args.FilePath)
		if e.Path == "" {
			return events
		}
	case "skill":
		if !strings.HasPrefix(args.Name, "specrune-") || len(args.Name) > 128 {
			return events
		}
		e.Skill = args.Name
	case "spawn_agent", "specrune_implement", "specrune_check", "specrune_research":
		if name == "spawn_agent" {
			e.Tool = args.AgentType
		}
		switch e.Tool {
		case "specrune_implement", "specrune_check", "specrune_research":
			// Keep request-only logs usable for projection. Only a matched
			// successful receipt makes a dispatch evidence for the trail.
			e.Unconfirmed = true
		default:
			return events
		}
	default:
		return events
	}
	return append(events, e)
}

// Keep paths relative to the authorized workspace, including when a client
// was launched in a subdirectory. Never forward absolute client paths.
func workspacePath(root, cwd, name string) string {
	if name == "" || len(name) > 4096 || strings.ContainsAny(name, "\r\n\x00") {
		return ""
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(cwd, name)
	}
	rel, err := filepath.Rel(canonical(root), canonical(name))
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	return filepath.ToSlash(rel)
}
