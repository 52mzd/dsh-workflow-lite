//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"mvdan.cc/sh/v3/syntax"
)

// Pre-receipt plugins still leave a task pointer and native tool results.
// Keep only a normalized command vocabulary. In particular, neither assistant
// prose, a pending request nor a task document certifies a visit.
type relayLog struct {
	events  []Event
	file    LogVersion
	wal     os.FileInfo
	cwd     string
	started int64
	pi      piChain
}

const (
	receiptLimit      = 2048
	relayCommandLimit = 4096
)

// A request alone can only suspend attribution. A visit needs the matching
// host's terminal status, result, workspace and completion time.
func (l *relayLog) add(command string, at int64, confirmed bool) {
	if command == "" || at <= 0 || at < l.started {
		return
	}
	if !confirmed {
		if _, switches := boundary(command); !switches {
			return
		}
		command = foreignTaskSwitch
	}
	if len(l.events) >= receiptLimit {
		l.events = l.events[1:]
	}
	l.events = append(l.events, Event{Command: command, At: at})
}

func relayCommand(q Query, cwd, tool, command string) string {
	if q.Host == "pi" {
		command = client.PiCommand(q.Session, tool, command)
	}
	// Apply the same byte limit as OpenCode before trimming Pi input.
	if len(command) <= relayCommandLimit {
		if step := relaySingleCommand(q, cwd, strings.TrimSpace(command)); step != "" {
			return step
		}
	}
	if maySwitchTask(command, 0) {
		return foreignTaskSwitch
	}
	return ""
}

// Only a single explicit invocation may establish ownership or a visit.
func relaySingleCommand(q Query, cwd, command string) string {
	if id := client.PhaseStep(command); id != "" {
		return "specrune context --mode phase --step " + id
	}
	if !strings.HasPrefix(command, "specrune task ") || strings.ContainsAny(command, ";&|\n\r`$<>") || strings.Contains(command, "--context-key") {
		return ""
	}
	parts, ordered := sessionCommands(command, q.Root, cwd)
	if !ordered || len(parts) != 1 {
		return ""
	}
	if ref, switches := boundary(parts[0]); switches && ref == "" {
		return foreignTaskSwitch
	}
	return parts[0]
}

// Match the oversized-command filter in opencode_receipts.go. Ignore shell
// quoting and line continuations only for the conservative candidate check.
var relayQuotes = strings.NewReplacer("'", "", `"`, "", "\n", "", `\`, "")

func relaySwitchHint(command string) bool {
	hint := strings.ToLower(relayQuotes.Replace(command))
	return strings.Contains(hint, "specrune") && strings.Contains(hint, "task") &&
		(strings.Contains(hint, "start") || strings.Contains(hint, "create"))
}

// This broader inspection can only suspend attribution. Include conditional
// branches and substitutions, but keep quoted data separate from shell code.
func maySwitchTask(command string, depth int) bool {
	if !relaySwitchHint(command) {
		return false
	}
	if len(command) > relayCommandLimit || depth >= 8 {
		return true
	}
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil {
		return true
	}
	var found bool
	piped := make(map[*syntax.Stmt]bool)
	syntax.Walk(file, func(node syntax.Node) bool {
		if stmt, ok := node.(*syntax.Stmt); ok && !found {
			switch c := stmt.Cmd.(type) {
			case *syntax.BinaryCmd:
				if c.Op == syntax.Pipe || c.Op == syntax.PipeAll {
					piped[c.Y] = relaySwitchHint(command[c.X.Pos().Offset():c.X.End().Offset()])
				}
			case *syntax.CallExpr:
				found = relaySwitchCall(c, stmt.Redirs, piped[stmt], depth)
			}
		}
		return !found
	})
	return found
}

// Match the executable and subcommand as distinct words at any wrapper
// depth. A shell's script argument, unlike an ordinary string, is itself code.
func relaySwitchCall(call *syntax.CallExpr, redirs []*syntax.Redirect, piped bool, depth int) bool {
	var scope commandScope
	args := make([]string, len(call.Args))
	for i, word := range call.Args {
		args[i] = scope.word(word.Parts)
	}
	for i, arg := range args {
		if strings.Contains(arg, "=") {
			continue // assignments passed to env
		}
		rest := args[i+1:]
		name := relayProgramName(arg)
		switch name {
		case "echo", "printf", "cat", "grep", "rg", "which", "type", "write-output", "write-host":
			return false
		case "command":
			if len(rest) > 0 && (rest[0] == "-v" || rest[0] == "-V") {
				return false
			}
		case "env":
			if len(rest) > 1 && (rest[0] == "-S" || rest[0] == "--split-string") {
				return maySwitchTask(strings.Join(rest[1:], " "), depth+1)
			}
		case "eval":
			return maySwitchTask(strings.Join(rest, " "), depth+1)
		case "sh", "bash", "zsh", "dash", "ksh", "ash", "fish", "pwsh", "powershell", "cmd":
			return relayShellSwitch(name, rest, redirs, piped, depth)
		case "specrune", "":
			// A dynamic path (e.g. "$HOME/bin/specrune") has no literal
			// value. It can still invoke the explicitly named action.
			if len(rest) < 2 || !strings.EqualFold(relayQuotes.Replace(rest[0]), "task") || slices.ContainsFunc(rest[2:], isQueryFlag) {
				continue
			}
			action := strings.ToLower(relayQuotes.Replace(rest[1]))
			if action == "start" || action == "create" && !slices.Contains(rest[2:], "--no-start") {
				return true
			}
		}
	}
	return false
}

func relayProgramName(word string) string {
	if word == "" {
		return ""
	}
	// A backslash can separate a Windows path or escape a shell letter.
	if strings.Contains(word, `\`) && strings.EqualFold(taskName(relayQuotes.Replace(word)), "specrune") {
		return "specrune"
	}
	name := strings.ToLower(taskName(word))
	switch ext := filepath.Ext(name); ext {
	case ".exe", ".com", ".bat", ".cmd", ".ps1", ".sh":
		return strings.TrimSuffix(name, ext)
	}
	return name
}

func relayShellSwitch(shell string, args []string, redirs []*syntax.Redirect, piped bool, depth int) bool {
	for i, flag := range args {
		if i+1 == len(args) {
			break
		}
		switch shell {
		case "cmd", "pwsh", "powershell":
			if strings.EqualFold(flag, "/c") || strings.EqualFold(flag, "-command") || strings.EqualFold(flag, "-c") {
				return args[i+1] == "" || maySwitchTask(strings.Join(args[i+1:], " "), depth+1)
			}
		default:
			// POSIX shells combine -c with other flags and execute one word.
			if flag == "--command" || strings.HasPrefix(flag, "-") && !strings.HasPrefix(flag, "--") && strings.Contains(flag, "c") {
				return args[i+1] == "" || maySwitchTask(args[i+1], depth+1)
			}
		}
	}
	var scope commandScope
	for _, r := range redirs {
		body := r.Hdoc
		if r.Op == syntax.WordHdoc {
			body = r.Word
		}
		if body != nil {
			script := scope.word(body.Parts)
			return script == "" || maySwitchTask(script, depth+1)
		}
	}
	return piped
}

// Task commands suggest a role for the workflow service to check against
// the project guide. Only an explicit --step identifies a step directly.
func relayVisit(command string) (id string, signal bool) {
	switch {
	case strings.HasPrefix(command, "specrune task create --slug "), strings.HasPrefix(command, "specrune task create --no-start --slug "):
		return "1.0", true
	case strings.HasPrefix(command, "specrune task start "):
		return "1.4", true
	case strings.HasPrefix(command, "specrune task archive "), command == "specrune task finish":
		return "3.4", true
	}
	return client.PhaseStep(command), false
}

func relayWorkspace(root, cwd string) bool {
	if !filepath.IsAbs(cwd) {
		return false
	}
	dir := canonical(cwd)
	if !inside(root, dir) {
		return false
	}
	// A nested SpecRune project takes precedence over its parent.
	for !sessionDirectory(root, dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".specrune")); !os.IsNotExist(err) {
			return false
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
	return true
}

func (r *Reader) relayEvidence(ctx context.Context, q Query) Evidence {
	if !filepath.IsAbs(q.Root) || !filepath.IsAbs(q.Dir) || !inside(q.Root, q.Dir) || q.Bound <= 0 || q.Birth >= q.Bound+1000 {
		return Evidence{}
	}
	key := sessionKey{q.Host, q.Root, q.Session}
	if r.relays == nil || len(r.relays) >= 64 && r.relays[key] == nil {
		r.relays = make(map[sessionKey]*relayLog)
	}
	prev := r.relays[key]
	var l *relayLog
	switch q.Host {
	case "opencode":
		l = readOpenCodeLog(ctx, q, prev)
	case "pi":
		l = readPiLog(ctx, q, prev)
	}
	if l == nil || ctx.Err() != nil {
		delete(r.relays, key)
		return Evidence{}
	}
	r.relays[key] = l
	scoped, detached := forTask(l.events, q)
	out := Evidence{Source: client.Lookup(q.Host).Name + " 会话", Version: l.file, Started: l.started, Detached: detached}
	latest := time.Now().Add(2 * time.Second).UnixMilli()
	for _, e := range scoped {
		if id, signal := relayVisit(e.Command); id != "" && e.At <= latest {
			out.Steps = append(out.Steps, Step{ID: id, At: e.At, Via: "main", Signal: signal})
			out.Updated = max(out.Updated, e.At)
		}
	}
	return out
}
