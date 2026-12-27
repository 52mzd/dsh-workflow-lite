//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// An operation describes a tool invocation, including queries and failed
// attempts. It cannot establish a task binding or contribute a workflow step.
// Inspect only tool metadata and retain just one fixed label for the turn.
func activityOperation(host, typ string, line []byte) string {
	switch {
	case host == "codex" && typ == "item_completed":
		if !bytes.Contains(line, []byte("CommandExecution")) || !bytes.Contains(line, []byte("specrune")) {
			return ""
		}
		var row struct {
			Payload struct {
				Item struct {
					Type, Status string
					Command      []string
					ExitCode     *int `json:"exit_code"`
				}
			}
		}
		if json.Unmarshal(line, &row) != nil {
			return ""
		}
		item := row.Payload.Item
		if item.Type != "CommandExecution" || (item.Status != "completed" && item.Status != "failed") || item.ExitCode == nil {
			return ""
		}
		return shellOperation(arguments{Argv: item.Command}.command(), *item.ExitCode == 0)
	case host == "dsh" && typ == "tool/call":
		if !bytes.Contains(line, []byte("specrune")) {
			return ""
		}
		var row struct {
			Data struct {
				Name      string
				Arguments json.RawMessage
			}
		}
		if json.Unmarshal(line, &row) != nil || len(row.Data.Arguments) > 128<<10 {
			return ""
		}
		switch strings.TrimPrefix(row.Data.Name, "functions.") {
		case "bash", "shell", "exec", "exec_command", "shell_command":
			return shellOperation(decodeArguments(row.Data.Arguments).command(), false)
		case "skill":
			if strings.HasPrefix(decodeArguments(row.Data.Arguments).Name, "specrune-") {
				return "加载技能"
			}
		case "specrune_implement", "specrune_check", "specrune_research":
			return "委派任务"
		}
	}
	return ""
}

// Inspect literal executables only. Text inside arguments, scripts, control
// blocks and command substitutions must never be mistaken for an invocation.
func shellOperation(command string, success bool) string {
	if len(command) > 64<<10 || !strings.Contains(command, "specrune") || strings.IndexByte(command, 0) >= 0 {
		return ""
	}
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil {
		return ""
	}
	var label string
	var visit func(*syntax.Stmt, bool) bool
	visit = func(stmt *syntax.Stmt, succeeded bool) bool {
		if stmt.Background || stmt.Negated || stmt.Coprocess {
			return false
		}
		switch c := stmt.Cmd.(type) {
		case *syntax.BinaryCmd:
			switch c.Op {
			case syntax.AndStmt:
				// Only a successful final && list proves its right side ran.
				if visit(c.X, succeeded) && succeeded {
					return visit(c.Y, true)
				}
			case syntax.OrStmt:
				visit(c.X, false)
				// A successful script cannot have taken the exit branch of
				// "cd ... || exit 1". Never scan the alternative as a call.
				left, cd := c.X.Cmd.(*syntax.CallExpr)
				right, exit := c.Y.Cmd.(*syntax.CallExpr)
				return success && cd && exit && len(left.Args) >= 2 && left.Args[0].Lit() == "cd" &&
					len(right.Args) == 2 && right.Args[0].Lit() == "exit" && right.Args[1].Lit() == "1"
			case syntax.Pipe, syntax.PipeAll:
				visit(c.X, false)
				visit(c.Y, false)
				return true
			}
		case *syntax.CallExpr:
			if len(c.Args) == 0 {
				return true
			}
			var literal commandScope
			name := literal.word(c.Args[0].Parts)
			switch name {
			case "exit", "return", "exec":
				return false
			}
			if bin := filepath.Base(name); bin == "specrune" || bin == "specrune.exe" {
				label = operationLabel(c.Args[1:])
			}
			return true
		case *syntax.DeclClause:
			return true
		}
		return false
	}
	for i, stmt := range file.Stmts {
		if !visit(stmt, success && i == len(file.Stmts)-1) {
			break
		}
	}
	return label
}

func operationLabel(args []*syntax.Word) string {
	var literal commandScope
	var group, sub string
	for i, arg := range args {
		word := literal.word(arg.Parts)
		if word == "--" {
			break
		}
		switch word {
		case "--help", "-h":
			return "查阅命令帮助"
		case "--version":
			return "查询版本"
		case "--dry-run":
			return "预览操作"
		}
		switch i {
		case 0:
			group = word
		case 1:
			sub = word
		}
	}
	switch group {
	case "help":
		return "查阅命令帮助"
	case "context":
		return "读取上下文"
	case "session":
		if sub == "record" {
			return "记录会话"
		}
	case "dispatch":
		return "委派任务"
	case "task":
		switch sub {
		case "current", "list", "show":
			return "查询任务"
		case "create":
			return "创建任务"
		case "start":
			return "启动任务"
		case "validate":
			return "校验任务"
		case "add-context":
			return "补充上下文"
		case "finish":
			return "结束任务"
		case "archive":
			return "归档任务"
		case "doc":
			return "访问任务文档"
		}
	}
	return "调用命令"
}
