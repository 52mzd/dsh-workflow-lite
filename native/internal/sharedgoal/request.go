// Package sharedgoal validates requests and replies for the bundled Goal driver.
// The caller owns the trusted process, working directory and binding checks.
package sharedgoal

import (
	"encoding/json/v2"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
)

type Target struct {
	Root, Host, Key, Task string
}

type Plan struct {
	Files     []string `json:"files"`
	Tests     []string `json:"tests"`
	Read      []string `json:"read"`
	Verify    string   `json:"verify"`
	Assertion string   `json:"assertion,omitempty"`
	Repairs   *int     `json:"repairs"`
	Commit    bool     `json:"commit"`
	Finish    bool     `json:"finish"`
	Archive   bool     `json:"archive"`
}

var (
	taskRef = regexp.MustCompile(`^\.specrune/tasks/[A-Za-z0-9_-]{1,255}$`)
	keyID   = regexp.MustCompile(`^[A-Za-z0-9_.-]*[A-Za-z0-9]$`)
	segment = regexp.MustCompile(`^[\pL\pN_(\[-][\pL\pN_. ()\[\]-]*$`)
	control = regexp.MustCompile(`[\x00-\x1f\x7f\x{2028}\x{2029}]`)
)

func (t Target) valid() bool {
	id, ok := strings.CutPrefix(t.Key, t.Host+"_")
	return client.SupportsRelay(t.Host) && ok && len(t.Key) <= 160 && keyID.MatchString(id) &&
		!strings.HasPrefix(t.Key, "pi_process_") && taskRef.MatchString(t.Task) && t.Task != ".specrune/tasks/archive" &&
		filepath.IsAbs(t.Root) && filepath.Clean(t.Root) == t.Root && !strings.ContainsRune(t.Root, 0)
}

func (t Target) args(query string) ([]string, error) {
	if !t.valid() {
		return nil, errors.New("无法核实共享 Goal 的项目、任务或宿主会话")
	}
	return []string{query, "--context-key", t.Key, "--task", t.Task}, nil
}

func (t Target) StatusArgs() ([]string, error) {
	return t.args("status")
}

// Match goal-control's project paths without opening any project files. The
// driver checks the selected files, profile contents and physical paths.
func projectPath(name string) bool {
	// The Node driver measures the path in UTF-16 code units.
	units := 0
	for _, r := range name {
		units += utf16.RuneLen(r)
		if units >= 512 {
			return false
		}
	}
	for part := range strings.SplitSeq(name, "/") {
		if !segment.MatchString(part) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}

func singleLine(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.ValidString(s) && !control.MatchString(s)
}

func commandValid(args []string) bool {
	for _, arg := range args {
		if arg == "" || strings.ContainsRune(arg, 0) {
			return false
		}
	}
	return len(args) > 0
}

func verifyCommand(raw string) bool {
	var args []string
	return json.Unmarshal([]byte(raw), &args) == nil && commandValid(args)
}

func (p Plan) validate() error {
	if p.Repairs == nil || *p.Repairs < 0 || *p.Repairs > 2 {
		return errors.New("请明确选择 0 到 2 次回修")
	}
	if p.Archive && !p.Finish {
		return errors.New("预览归档时也需选择完成任务")
	}
	if len(p.Files) == 0 {
		return errors.New("请至少选择一个可写文件")
	}
	if p.Assertion != "" && !singleLine(p.Assertion) {
		return errors.New("失败断言标识必须是非空单行文本")
	}
	paths := [][]string{p.Files, p.Tests, p.Read}
	if profile, ok := strings.CutPrefix(p.Verify, "@"); ok {
		paths = append(paths, []string{profile})
	} else {
		if !verifyCommand(p.Verify) {
			return errors.New("请用非空 JSON 字符串数组或 @项目相对路径指定验证命令")
		}
		if len(p.Tests) != 0 && p.Assertion == "" {
			return errors.New("TDD 需要指定失败断言标识")
		}
	}
	seen := make(map[string]bool)
	for _, group := range paths {
		for _, name := range group {
			key := strings.ToLower(name)
			if !projectPath(name) || seen[key] {
				return errors.New("文件和验证配置须使用不重复的项目相对路径，不能含隐藏目录或特殊路径")
			}
			seen[key] = true
		}
	}
	return nil
}

func (t Target) PreviewArgs(p Plan) ([]string, error) {
	return t.planArgs("preview", p)
}

func (t Target) StartArgs(p Plan) ([]string, error) {
	return t.planArgs("run", p)
}

func (t Target) planArgs(verb string, p Plan) ([]string, error) {
	args, err := t.args(verb)
	if err != nil {
		return nil, err
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	// Node parseArgs treats a separate value beginning with '-' as an option.
	// Keep all user values attached to their fixed option, even for filenames.
	for _, name := range p.Files {
		args = append(args, "--file="+name)
	}
	for _, name := range p.Tests {
		args = append(args, "--test-file="+name)
	}
	for _, name := range p.Read {
		args = append(args, "--read="+name)
	}
	args = append(args, "--verify="+p.Verify, "--rounds="+strconv.Itoa(*p.Repairs+1))
	if p.Assertion != "" {
		args = append(args, "--assertion="+p.Assertion)
	}
	for _, action := range p.closing() {
		args = append(args, "--"+action)
	}
	return args, nil
}

func (p Plan) closing() []string {
	var actions []string
	if p.Commit {
		actions = append(actions, "commit")
	}
	if p.Finish {
		actions = append(actions, "finish")
	}
	if p.Archive {
		actions = append(actions, "archive")
	}
	return actions
}
