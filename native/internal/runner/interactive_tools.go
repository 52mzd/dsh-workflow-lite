package runner

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

var errToolDeclined = errors.New("工具请求未获单次批准，已停止接力。")

const maxApprovalBytes = 16384

// Both clients can put credentials and chat records in arbitrary tool arguments,
// shell commands or free-form extension prompts. The UI must see the whole
// operation or receive no question at all.
const credentialField = `(?:auth(?:orization)?|(?:access|api|private|secret|signing)[ _-]?key|credentials?|token|password|passwd|passphrase|secret|cookies?|密码|密钥|口令)`
const privateField = `(?:` + credentialField + `|messages|history|transcript|conversations?|prompt|dialogue|对话记录)`

// --user / -u and --proxy-user / -U can carry a password after a colon.
// In JSON arrays the colon must be inside the next argument, never the
// separator after an unrelated object key such as "description".
const userOption = `(?:--(?:proxy-)?user\b|-[a-z0-9]*u)`
const userPassword = `(?:^|[^\w-])(?:` + userOption + `|(?:proxy[_-]?)?user["']?\s*[:=])` +
	`(?:["']\s*,\s*(?:"[^"]*:|'[^']*:)|` +
	`["']?\s*=?\s*(?:\\\r?\n\s*)?(?:[^\s"']*:|\\?"[^"]*"?:|'[^']*'?:))`

var trailingUserOption = regexp.MustCompile(`(?i)(?:^|[^\w-])` + userOption + `["']?\s*=?\s*$`)
var privateApprovalKey = regexp.MustCompile(`(?i)` + privateField + `\s*$`)
var privateApprovalText = regexp.MustCompile(`(?i)` + privateField + `["']?\s*[:=：]|` +
	credentialField + `[ \t]*\r?\n|--[\w-]*` + credentialField + `(?:\s|$)|` +
	userPassword + `|` +
	`\b(?:bearer|basic)\s+\S|://[^/:\s]+:[^@\s]+@|-----BEGIN [^-]*PRIVATE KEY-----|` +
	`\b(?:sk-(?:proj-)?|gh[pours]_|github_pat_|xox[baprs]-)[\w.-]{12,}|\beyJ[\w-]{8,}\.[\w-]+\.[\w-]+|` +
	`\brole["']?\s*:\s*["']?(?:user|assistant|system|developer|model|human|tool)\b|` +
	`(?:\b(?:user|assistant|system|developer)|用户|助手)\s*[:：]|<(?:user|assistant|system|developer)>`)

func privateToolInput(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		// The option may end command while the next word starts args.
		if args, ok := v["args"].([]any); ok && len(args) > 0 {
			first, _ := args[0].(string)
			if strings.Contains(first, ":") && trailingUserOption.MatchString(object(v).str("command")) {
				return true
			}
		}
		for key, item := range v {
			if privateApprovalKey.MatchString(key) || strings.EqualFold(key, "role") || privateToolInput(item) {
				return true
			}
		}
	case []any:
		for _, item := range v {
			if privateToolInput(item) {
				return true
			}
		}
	case string:
		return privateApprovalText.MatchString(v)
	}
	return false
}

func hasToolArgument(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "", "tool", "toolname", "title", "description", "reason", "metadata":
				continue
			}
			if hasToolArgument(item) {
				return true
			}
		}
	case []any:
		for _, item := range v {
			if hasToolArgument(item) {
				return true
			}
		}
	case string:
		return strings.TrimSpace(v) != ""
	}
	return false
}

func (tool *pendingTool) describedBy(input object) bool {
	if tool.shell() {
		return strings.TrimSpace(input.str("command")) != ""
	}
	if tool.name == "edit" || tool.name == "write" {
		return tool.describesFileChange(input)
	}
	return hasToolArgument(map[string]any(input))
}

func (tool *pendingTool) describesFileChange(input object) bool {
	target := strings.TrimSpace(input.str("path")) != "" || strings.TrimSpace(input.str("filePath")) != "" ||
		strings.TrimSpace(input.str("filepath")) != "" || strings.TrimSpace(input.str("file")) != ""
	_, content := input["content"].(string)
	if tool.name == "write" {
		return target && content
	}
	if raw, present := input["edits"]; present {
		edits, _ := raw.([]any)
		if !target || len(edits) == 0 {
			return false
		}
		for _, entry := range edits {
			change, _ := entry.(map[string]any)
			if !completeReplacement(change) {
				return false
			}
		}
		return true
	}
	// ACP also classifies whole-file writes and self-contained patches as edits.
	return target && (content || completeReplacement(input)) ||
		strings.TrimSpace(input.str("patchText")) != "" || strings.TrimSpace(input.str("patch")) != "" ||
		strings.TrimSpace(input.str("diff")) != ""
}

// An explicit empty string can mean insertion or deletion. A missing field
// prevents the user from seeing what would change.
func completeReplacement(change map[string]any) bool {
	for _, suffix := range []string{"Text", "String"} {
		before, hasBefore := change["old"+suffix].(string)
		after, hasAfter := change["new"+suffix].(string)
		if hasBefore || hasAfter {
			return hasBefore && hasAfter && before != after
		}
	}
	return false
}

func (r *turnRPC) confirmTool(f frame, tool *pendingTool, title string, input object) (bool, error) {
	var details strings.Builder
	encoder := json.NewEncoder(&details)
	encoder.SetEscapeHTML(false) // Shown as plain text, including shell operators like &&.
	if encoder.Encode(input) != nil || details.Len() > maxApprovalBytes ||
		!tool.describedBy(input) || privateToolInput(map[string]any(input)) {
		return false, nil
	}
	return r.confirm(f, title+"\n"+strings.TrimSuffix(details.String(), "\n"))
}

func (r *turnRPC) confirm(f frame, message string) (bool, error) {
	if r.ui.Ask == nil || len(message) > maxApprovalBytes || strings.TrimSpace(message) == "" || privateApprovalText.MatchString(message) {
		return false, nil
	}
	for _, pending := range r.backlog {
		if withdrawn(f, pending) {
			return false, errToolDeclined
		}
	}
	q := Question{Kind: "approval", Message: message}
	reply, expired, err := r.ask(f, q)
	if err != nil {
		return false, err
	}
	return !expired && r.ctx.Err() == nil && reply.Allow && validReply(q, reply), nil
}

// A successful model response cannot turn a failed, missing or replayed
// tool receipt into a workflow step. Track only the current prompt.
type turnTools struct {
	pending map[string]*pendingTool
	steps   phaseCalls
}

type pendingTool struct {
	name     string
	approved bool
	phase    string
}

func (c *pendingTool) shell() bool {
	return c.name == "bash" || c.name == "powershell" || c.name == "execute"
}

func newTurnTools() *turnTools {
	return &turnTools{pending: map[string]*pendingTool{}, steps: phaseCalls{}}
}

func (s *turnTools) begin(id, name string) error {
	_, seen := s.steps[id]
	if id == "" || len(id) > 512 || name == "" || len(name) > 1024 || seen || s.pending[id] != nil || len(s.pending) >= 1024 || len(s.steps) >= 4096 {
		return errors.New("无法确认当前工具调用标识，已停止接力。")
	}
	s.pending[id] = &pendingTool{name: name}
	return nil
}

func (s *turnTools) end(r *turnRPC, id string, exit any, output string) error {
	call := s.pending[id]
	if call == nil {
		return errors.New("收到了未确认的工具结果，已停止接力。")
	}
	delete(s.pending, id)
	if (call.shell() || exit != nil) && exit != json.Number("0") {
		return errors.New("客户端命令缺少成功退出状态，已停止接力。")
	}
	if s.steps[id] != "" && (strings.TrimSpace(output) == "" || missingStep(output)) {
		return errors.New("未能读取对应的 SpecRune 步骤，已停止接力。")
	}
	s.steps.finish(r, id, true)
	s.steps.reject(id)
	return nil
}
