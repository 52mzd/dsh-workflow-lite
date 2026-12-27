package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const hookLimit = 1 << 20

// Hook events and receipts have independent size limits. A missing or malformed
// input must never interrupt unrelated tools or an unreserved session.
func hookObject(r io.Reader) doc {
	b, err := io.ReadAll(io.LimitReader(r, hookLimit+1))
	var v doc
	if err != nil || len(b) > hookLimit || !utf8.Valid(b) || json.Unmarshal(b, &v) != nil {
		return nil
	}
	return v
}

func hookActive(cwd, session string) bool {
	dir, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return false
	}
	// The nearest project owns the event. Never fall through to an outer
	// project's receipt if the nearest one has no active reservation.
	for {
		project := filepath.Join(dir, ".specrune")
		info, err := os.Lstat(project)
		if err == nil {
			if !info.IsDir() {
				return false
			}
			break
		}
		parent := filepath.Dir(dir)
		if !os.IsNotExist(err) || parent == dir {
			return false
		}
		dir = parent
	}
	base, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer base.Close()
	path := ""
	for _, name := range []string{".specrune", ".runtime", "codex-goal"} {
		path = filepath.Join(path, name)
		if info, err := base.Lstat(path); err != nil || !info.IsDir() {
			return false
		}
	}
	path = filepath.Join(path, sha([]byte(session))+".json")
	before, err := base.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() > hookLimit {
		return false
	}
	f, err := base.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !os.SameFile(before, info) {
		return false
	}
	record := hookObject(f)
	if str(record["contextKey"]) != "codex_"+session {
		return false
	}
	switch str(record["phase"]) {
	case "running", "finishing", "finished", "archiving", "uncertain":
		return true
	}
	return false
}

var hookAssignment = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]*=")

func hookDirect(words []string) string {
	for len(words) >= 3 {
		name := filepath.Base(words[0])
		if hookAssignment.MatchString(words[0]) || name == "env" || name == "command" || name == "exec" {
			words = words[1:]
			continue
		}
		if (name != "specrune" && name != "specrune.exe" && name != "specrune.js") || words[1] != "task" {
			return ""
		}
		switch words[2] {
		case "finish", "archive", "start", "create", "set-status", "rebind", "rename", "set-branch", "set-base-branch":
			if len(words) == 4 && words[3] == "help" {
				return ""
			}
			for _, arg := range words[3:] {
				if arg == "--" {
					break
				}
				if arg == "--help" || arg == "-h" {
					return ""
				}
			}
			return words[2]
		}
		break
	}
	return ""
}

// Inspect literal command positions only. Never expand variables, invoke a
// shell, or treat pasted examples in a here-document as shell commands.
func hookAction(command string) string {
	var words []string
	var word strings.Builder
	var quote byte
	inWord := false
	flush := func() {
		if inWord {
			words = append(words, word.String())
			word.Reset()
			inWord = false
		}
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '\\' && quote != '\'':
			i++
			if i == len(command) {
				return ""
			}
			next := command[i]
			if next == '\n' {
				continue
			}
			if quote == '"' && !strings.ContainsRune("$`\\\"", rune(next)) {
				word.WriteByte('\\')
			}
			word.WriteByte(next)
			inWord = true
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case c == '"' || c == '\'':
			inWord, quote = true, c
		case c == '#' && !inWord:
			end := strings.IndexByte(command[i:], '\n')
			if end < 0 {
				return hookDirect(words)
			}
			i += end - 1
		case c == '<' && strings.HasPrefix(command[i:], "<<"):
			flush()
			return hookDirect(words)
		case c == ' ' || c == '\t' || c == '\r':
			flush()
		case strings.ContainsRune(";&|()\n", rune(c)):
			flush()
			if action := hookDirect(words); action != "" {
				return action
			}
			words = words[:0]
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	if quote != 0 {
		return ""
	}
	flush()
	return hookDirect(words)
}

func runHook(r io.Reader, w io.Writer) {
	event := hookObject(r)
	if str(event["hook_event_name"]) != "PreToolUse" || str(event["tool_name"]) != "Bash" {
		return
	}
	session, cwd := str(event["session_id"]), str(event["cwd"])
	tool, _ := event["tool_input"].(doc)
	command := str(tool["command"])
	if strings.TrimSpace(session) == "" || !filepath.IsAbs(cwd) || !strings.Contains(command, "specrune") {
		return
	}
	action := hookAction(command)
	if action == "" || !hookActive(cwd, session) {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	helper := "'" + strings.ReplaceAll(exe, "'", "'\"'\"'") + "'"
	reason := fmt.Sprintf("SpecRune Goal is active in this thread. Direct task %s is blocked. "+
		"Check %s status --ref <pinned-ref>. Use the same helper with finish or archive "+
		"only after the required checks and authorization. Do not change the binding.", action, helper)
	_ = json.NewEncoder(w).Encode(doc{"hookSpecificOutput": doc{
		"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": reason,
	}})
}
