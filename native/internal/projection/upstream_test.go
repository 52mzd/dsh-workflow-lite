//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package projection

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Run with -tags=upstream in a development checkout with Node and pnpm
// dependencies. The application and ordinary Go tests do not invoke Node.
func TestUpstreamParity(t *testing.T) {
	if output, err := exec.Command("node", "build.mjs", "--check").CombinedOutput(); err != nil {
		t.Fatalf("bundle check: %v\n%s", err, output)
	}
	in := fixture()
	in.Root = t.TempDir()
	in.Ref = ".specrune/tasks/12-03-bridge"
	in.Dir = filepath.Join(in.Root, filepath.FromSlash(in.Ref))
	if err := os.MkdirAll(in.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	in.PRD = "## Acceptance Criteria\n- [ ] Follow active task\n" + strings.Repeat("a", 801)
	in.HasImplement, in.HasCheck = true, true
	files := map[string]string{
		"prd.md": in.PRD, "design.md": "", "implement.md": "a", "review.md": "pass",
		"implement.jsonl": "\n{}\n", "check.jsonl": "{}\n{}\n",
	}
	in.Sizes = make(map[string]int64)
	for name, body := range files {
		in.Sizes[name] = int64(len(body))
		if err := os.WriteFile(filepath.Join(in.Dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	in.Markdown = `#### 1.0 创建
#### 1.1 需求 [required]
#### 1.3 配置
#### 1.4 开始
#### 1.5 完成标准
#### 2.1 实现
#### 2.2 审查
#### 2.3 修复
#### 2.4 回滚
#### 2.7 项目步骤 [optional]
#### 3.4 汇总`
	in.Previous = []Step{{ID: "1.0"}, {ID: "2.7", Via: "subagent"}}
	in.Events = []Event{
		{Command: "specrune task start 12-03-bridge", At: 22},
		command("2.2", 34), command("2.3", 57), command("2.1", 83),
		{Command: "echo 'specrune context --mode phase --step 3.4'", At: 104},
	}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", "--experimental-strip-types", "testdata/reference.mjs")
	cmd.Stdin = bytes.NewReader(raw)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("original sources: %v\n%s", err, stderr.String())
	}
	var want Result
	if err := json.Unmarshal(output, &want); err != nil {
		t.Fatal(err)
	}
	got := project(t, engine(t), in)
	got.Recorded, got.Evidence, got.History = nil, nil, nil // adapter-only views
	got.LatestID, got.LatestAt = "", 0
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Go: %+v\nOriginal: %+v", got, want)
	}
}
