//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// CommandSegments reads shell syntax, not snippets of text. Its output is a
// small, idempotent vocabulary of commands understood by Workflow Lite. Task
// identifiers remain available to scope.go until the observation is redacted.
func CommandSegments(command string) []string {
	return WorkspaceCommands(command, "", "")
}

// WorkspaceCommands additionally checks cd and --repo against the authorized
// root. No shell, expansion, substitution or user script is ever executed.
func WorkspaceCommands(command, root, cwd string) []string {
	commands, _ := sessionCommands(command, root, cwd)
	return slices.DeleteFunc(commands, func(cmd string) bool {
		return cmd == foreignTaskSwitch
	})
}

// A successful switch away from this workspace ends attribution for later
// pathless calls (e.g. spawn_agent). Keep only a private delimiter, never
// another workspace's path, task name or commands.
const foreignTaskSwitch = "\x00foreign-task"

func sessionCommands(command, root, cwd string) (commands []string, ordered bool) {
	if len(command) > 64<<10 || strings.IndexByte(command, 0) >= 0 {
		return nil, false
	}
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil {
		return nil, false
	}
	s := commandScope{root: root, cwd: cwd, vars: make(map[string]string)}
	s.outside = root != "" && !inside(root, cwd)
	for i, stmt := range file.Stmts {
		s.visit(stmt, i == len(file.Stmts)-1)
		if s.stop {
			break
		}
	}
	return s.commands, !s.ambiguous
}

type commandScope struct {
	root, cwd string
	commands  []string
	vars      map[string]string
	outside   bool
	stop      bool
	ambiguous bool
}

// Only follow && after a recognized straight-line operation. Do not descend
// into conditional branches, subshells, function bodies or here-documents.
func (s *commandScope) visit(stmt *syntax.Stmt, determinesExit bool) bool {
	if stmt.Background || stmt.Negated || stmt.Coprocess || s.stop {
		s.ambiguous = true
		return false
	}
	switch c := stmt.Cmd.(type) {
	case *syntax.BinaryCmd:
		switch c.Op {
		case syntax.AndStmt:
			// A successful receipt proves that all operands of a final
			// && chain ran. A later command or || can mask a short
			// circuit. Preserve legacy signals but withhold batch order.
			if !determinesExit {
				s.ambiguous = true
			}
			return s.visit(c.X, determinesExit) && s.visit(c.Y, determinesExit)
		case syntax.OrStmt:
			// The unobserved alternative could return success early
			// (for example, check || exit 0).
			s.ambiguous = true
			s.visit(c.X, false)
		case syntax.Pipe, syntax.PipeAll:
			first := len(s.commands)
			before, outside := s.cwd, s.outside
			s.visit(c.X, false)
			s.cwd, s.outside = before, outside
			if right, ok := c.Y.Cmd.(*syntax.CallExpr); ok && pipeWriter(right.Args) {
				s.visit(c.Y, false)
			}
			// Both sides run concurrently. Keep their signals without
			// treating the parser's traversal order as execution order.
			if len(s.commands)-first > 1 {
				s.ambiguous = true
			}
		}
	case *syntax.DeclClause:
		if c.Variant.Value == "export" {
			s.assign(c.Args)
			return true
		}
		s.ambiguous = true
	case *syntax.CallExpr:
		if len(c.Args) == 0 {
			s.assign(c.Assigns)
			return true
		}
		args := make([]string, len(c.Args))
		for i, arg := range c.Args {
			args[i] = s.word(arg.Parts)
		}
		name, args := args[0], args[1:]
		switch name {
		case "exit", "return", "exec":
			s.stop = true
		case "cd":
			if len(args) == 2 && args[0] == "--" {
				args = args[1:]
			}
			if len(args) != 1 || args[0] == "-" || !literalPath(args[0]) {
				s.stop = true
				return false
			}
			s.outside = !s.local(args[0])
			s.cwd = s.resolve(args[0])
			return true
		case "pwd", "true", ":":
			return true
		case "specrune", "git":
			if len(args) == 0 || slices.ContainsFunc(args, isQueryFlag) {
				return false
			}
			var cmd string
			if name == "specrune" {
				cmd = s.specCommand(args)
			} else if !s.outside {
				cmd = gitCommand(args)
			}
			if cmd != "" {
				s.commands = append(s.commands, cmd)
				return true
			}
		case "cat", "echo", "printf":
			for _, r := range stmt.Redirs {
				if (r.Op == syntax.RdrOut || r.Op == syntax.AppOut) && (r.N == nil || r.N.Value == "1") {
					s.write(s.word(r.Word.Parts))
				}
			}
			return true
		case "tee":
			for _, arg := range args {
				if !strings.HasPrefix(arg, "-") {
					s.write(arg)
				}
			}
			return true
		case "set":
			// Only ordinary fail-fast options are known to preserve execution.
			if !(slices.Equal(args, []string{"-e"}) || slices.Equal(args, []string{"-eu"}) ||
				slices.Equal(args, []string{"-euo", "pipefail"})) {
				s.ambiguous = true
			}
		case "mkdir", "cp", "ls", "du", "test", "grep", "rg", "sed", "head", "tail":
			// Plain file operations cannot change control flow in the parent.
		default:
			// In particular, eval, source and unknown shell builtins can
			// silently skip the remaining steps, even on a zero exit.
			if !filepath.IsAbs(name) {
				s.ambiguous = true
			}
		}
	default:
		// Skipped compound statements can also terminate a script before
		// later commands. They are outside our straight-line grammar.
		s.ambiguous = true
	}
	return false
}

func pipeWriter(args []*syntax.Word) bool {
	return len(args) > 0 && args[0].Lit() == "tee" ||
		len(args) >= 3 && args[0].Lit() == "specrune" && args[1].Lit() == "task" && args[2].Lit() == "doc"
}

// Only retain simple assignments in this invocation. Never consult the
// process environment, expand a command or let recursive values grow unbounded.
func (s *commandScope) assign(assigns []*syntax.Assign) {
	for _, a := range assigns {
		if a.Name == nil {
			continue
		}
		value := ""
		if !a.Append && a.Index == nil && a.Value != nil {
			value = s.word(a.Value.Parts)
		}
		s.vars[a.Name.Value] = value
	}
}

func (s *commandScope) word(parts []syntax.WordPart) string {
	var word strings.Builder
	for _, part := range parts {
		switch p := part.(type) {
		case *syntax.Lit:
			word.WriteString(p.Value)
		case *syntax.SglQuoted:
			if p.Dollar {
				return ""
			}
			word.WriteString(p.Value)
		case *syntax.DblQuoted:
			value := s.word(p.Parts)
			if p.Dollar || value == "" {
				return ""
			}
			word.WriteString(value)
		case *syntax.ParamExp:
			value := s.vars[p.Param.Value]
			if value == "" || p.Excl || p.Length || p.Width || p.Index != nil || p.Slice != nil || p.Repl != nil || p.Names != 0 || p.Exp != nil {
				return ""
			}
			word.WriteString(value)
		default:
			return ""
		}
		if word.Len() > 4096 {
			return ""
		}
	}
	return word.String()
}

func (s *commandScope) resolve(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(s.cwd, path)
}

func literalPath(path string) bool {
	return path != "" && !strings.HasPrefix(path, "~") && !strings.ContainsAny(path, "*?[")
}

func (s *commandScope) local(path string) bool {
	return literalPath(path) && (s.root == "" || inside(s.root, s.resolve(path)))
}

// Represent a literal write destination without the document, its arguments
// or its shell quoting. It is categorized before leaving the Go host.
func (s *commandScope) write(path string) {
	if s.outside || strings.ContainsAny(path, "'\r\n") || !s.local(path) {
		return
	}
	if s.root == "" {
		path = filepath.ToSlash(s.resolve(path))
	} else {
		path = workspacePath(s.root, s.cwd, path)
	}
	if path != "" && !strings.ContainsAny(path, "'\r\n") {
		s.commands = append(s.commands, "tee '"+path+"'")
	}
}

func isQueryFlag(arg string) bool {
	switch arg {
	case "--help", "-h", "--version", "--dry-run":
		return true
	}
	return false
}

var (
	phaseID = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)
	taskArg = regexp.MustCompile(`^[[:alnum:]_][[:alnum:]_.-]*$`)
)

func (s *commandScope) specCommand(args []string) string {
	if len(args) >= 2 && args[0] == "task" && args[1] == "doc" && !s.outside {
		return s.taskDocWrite(args)
	}
	kind, args := args[0], args[1:]
	if kind == "task" && len(args) > 0 {
		kind, args = args[0], args[1:]
		if kind == "context" {
			return ""
		}
	} else if kind != "context" {
		return ""
	}
	flags := make(map[string]string)
	var target string
	for i := 0; i < len(args); i++ {
		key, value, eq := strings.Cut(args[i], "=")
		switch key {
		case "--mode", "--step", "--slug", "--repo", "--context-key":
			if !eq {
				i++
				if i >= len(args) {
					return ""
				}
				value = args[i]
			}
			if value == "" || flags[key] != "" {
				return ""
			}
			flags[key] = value
		case "--json":
		case "--":
			return ""
		default:
			if kind == "context" {
				return ""
			}
			if target == "" && !strings.HasPrefix(key, "-") {
				target = args[i]
			}
		}
	}
	// A relative task reference can also escape via ../other/.specrune/.
	// The positional argument to create is a title, not a path.
	hasRef := kind == "start" || kind == "archive" || kind == "add-context"
	foreignRef := hasRef && strings.ContainsAny(target, "/\\") && !s.local(target)
	if repo := flags["--repo"]; s.outside || foreignRef || (repo != "" && !s.local(repo)) {
		if kind == "start" || (kind == "create" && !slices.Contains(args, "--no-start")) {
			return foreignTaskSwitch
		}
		return ""
	}
	switch kind {
	case "context":
		if flags["--mode"] == "phase" && phaseID.MatchString(flags["--step"]) {
			return "specrune context --mode phase --step " + flags["--step"]
		}
	case "create":
		if slices.Contains(args, "--no-start") {
			// Scoped to the new task only. This does not change the session's binding.
			if slug := flags["--slug"]; taskArg.MatchString(slug) {
				return "specrune task create --no-start --slug " + slug
			}
			return ""
		}
		if slug := flags["--slug"]; taskArg.MatchString(slug) {
			return "specrune task create --slug " + slug
		}
		return "specrune task create"
	case "start", "add-context", "archive":
		if target != "" && taskArg.MatchString(taskName(target)) {
			return "specrune task " + kind + " " + taskName(target)
		}
		if kind == "start" {
			return "specrune task start"
		}
	case "finish":
		return "specrune task finish"
	}
	return ""
}

func gitCommand(args []string) string {
	switch args[0] {
	case "commit", "revert":
		return "git " + args[0]
	case "reset":
		if len(args) > 1 && args[1] == "--hard" {
			return "git reset --hard"
		}
	case "restore":
		if !slices.Contains(args, "--staged") && !slices.Contains(args, "-S") {
			return "git restore"
		}
	case "checkout":
		if len(args) > 2 && args[1] == "--" {
			return "git checkout -- ."
		}
	case "stash":
		if len(args) > 1 {
			switch args[1] {
			case "list", "show", "drop", "clear":
				return ""
			case "apply", "pop":
				return "git stash " + args[1]
			}
		}
		return "git stash"
	}
	return ""
}
