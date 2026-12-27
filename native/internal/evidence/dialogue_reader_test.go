//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func create(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
}
func add(t *testing.T, name string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		t.Fatal(err)
	}
}
func visible(thread, typ, phase, part, text string, at int64) string {
	encoded, _ := json.Marshal(text)
	return fmt.Sprintf(`{"type":"event_msg","payload":{"type":"item_completed","turn_id":"turnA","thread_id":%q,"completed_at_ms":%d,"item":{"type":%q,"phase":%q,"content":[{"type":%q,"text":%s}]}}}`+"\n", thread, at, typ, phase, part, encoded)
}
func TestVisibleCodex(t *testing.T) {
	logs := new(DialogueReader)
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	file := filepath.Join(home, "sessions", "2026", "01", "01", "s1.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"s1","cwd":%q}}`+"\n", root)
	started := `{"type":"event_msg","timestamp":"1970-01-01T00:00:00.001Z","payload":{"type":"task_started","turn_id":"turnA"}}` + "\n"
	wrong := visible("s2", "UserMessage", "", "text", "wrong", 5) +
		visible("s1", "AgentMessage", "reasoning", "Text", "wrong", 5) +
		visible("s1", "AgentMessage", "commentary", "Reasoning", "wrong", 5) +
		visible("s1", "UserMessage", "", "text", "# AGENTS.md instructions\nwrong", 5)
	prompt := visible("s1", "UserMessage", "", "text", "# Files mentioned by the user:\nfile\n## My request:\nTest.", 5)
	choice := visible("s1", "UserMessage", "", "text", `<send_user_message_question_reply>[{"question":"reason","answer":"Yes"}]</send_user_message_question_reply>`, 6)
	answer := visible("s1", "AgentMessage", "final_answer", "Text", "Done", 7)
	create(t, file, []byte(header+started+wrong+prompt+choice+strings.TrimSuffix(answer, "\n")))
	rows := logs.visible(root, "codex_s1", 1, 7)
	if len(rows) != 2 || rows[0].Text != "Test." || rows[1].Text != "Yes" || rows[1].Turn != "turnA" {
		t.Fatalf("wrong visible inputs %+v", rows)
	}
	add(t, file, []byte("\n"))
	rows = logs.visible(root, "codex_s1", 7, 7)
	if len(rows) != 1 || rows[0].Text != "Done" || rows[0].Role != "assistant" {
		t.Fatal("partial message was not delivered exactly once")
	}
	if n := len(logs.visible(root, "codex_s1", 5, 7)); n != 3 {
		t.Fatal(n)
	}
	switchTo := func(path string) string {
		return fmt.Sprintf(`{"type":"turn_context","payload":{"cwd":%q}}`+"\n", path)
	}
	add(t, file, []byte(switchTo(t.TempDir())+prompt+switchTo(root)+started+answer))
	if n := len(logs.visible(root, "codex_s1", 5, 7)); n != 4 {
		t.Fatalf("foreign workspace contents included or lost resume, got %d", n)
	}
	for _, k := range []string{"codex_../s1", "bogus_s1", "codex_", "codex_s1/.."} {
		if len(logs.visible(root, k, 1, 20)) != 0 {
			t.Fatal("unsafe key")
		}
	}
	if len(logs.visible(t.TempDir(), "codex_s1", 1, 20)) != 0 {
		t.Fatal("foreign workspace")
	}
	child := strings.Replace(header, `"id":"s1"`, `"id":"s1","parent_thread_id":"master"`, 1)
	create(t, file, []byte(child+prompt+choice+answer))
	if len(logs.visible(root, "codex_s1", 1, 20)) != 0 {
		t.Fatal("subagent passed validation after rewrite")
	}
}

func TestVisibleDSH(t *testing.T) {
	logs := new(DialogueReader)
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("DSH_HOME", home)
	root, _ = filepath.EvalSymlinks(root)
	file := filepath.Join(home, "sessions", DSHProjectKey(root), "session-q", "session.v4.jsonl.zstd")
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	header := fmt.Sprintf(`{"type":"session","id":"session-q","isSeeded":true,"cwd":%q}`+"\n", root)
	user := `{"type":"user/message","data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"Question"}]},"time":10}` + "\n"
	agent := `{"type":"assistant/message","data":{"turn":5,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"reasoning","text":"Private"},{"type":"text","text":"Answer"},{"type":"tool_call","text":"Command"}]}},"time":15}` + "\n"
	prefix := header + user + `{"type":"session/end-seed"}
{"type":"turn/start","time":5,"data":{"turn":5}}
` + strings.Replace(user, `"kind":"user"`, `"kind":"runtime-context"`, 1) + user
	create(t, file, enc.EncodeAll([]byte(prefix), nil))
	rows := logs.visible(root, "dsh_q", 1, 100)
	if len(rows) != 1 || rows[0].Text != "Question" || rows[0].Turn != "5" {
		t.Fatalf("expected one visible turn, got %+v", rows)
	}
	raw := enc.EncodeAll([]byte(agent), nil)
	add(t, file, raw[:len(raw)-3])
	if len(logs.visible(root, "dsh_q", 1, 100)) != 1 {
		t.Fatal("torn zstd frame changed output")
	}
	add(t, file, raw[len(raw)-3:])
	rows = logs.visible(root, "dsh_session-q", 10, 15)
	if len(rows) != 2 || rows[1].Text != "Answer" || rows[1].Turn != "5" || rows[1].Role != "assistant" {
		t.Fatal("append failed")
	}
	if len(logs.visible(root, "dsh_q", 1, 15)) != 2 {
		t.Fatal("frame counted twice")
	}
}
func TestMask(t *testing.T) {
	for _, s := range []string{`{"api_key":"sensitive"}`, "authorization: Bearer sensitive", "APP_SECRET=sensitive", "DEEPSEEK_API_KEY=sensitive", "password=sensitive", "密码：sensitive", "https://name:sensitive@example.test", "sk-proj-sensitiveAAABBB", "-----BEGIN PRIVATE KEY-----\nsensitive\n-----END PRIVATE KEY-----"} {
		if strings.Contains(mask(s), "sensitive") {
			t.Error("unmasked credential")
		}
	}
}

func (logs *DialogueReader) visible(root, key string, from, until int64) []Message {
	var out []Message
	if log := logs.snapshot(root, key); log != nil {
		for _, m := range log.messages {
			if m.At >= from && m.At <= until {
				out = append(out, m)
			}
		}
	}
	return out
}

func TestDialogueCacheCannotBypassSessionLinksOrNestedWorkspace(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	nested := filepath.Join(root, "subdir")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, "sessions/s.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"s","cwd":%q}}
{"type":"event_msg","timestamp":"1970-01-01T00:00:00.001Z","payload":{"type":"task_started","turn_id":"turnA"}}
`, nested)
	create(t, file, []byte(header+visible("s", "AgentMessage", "commentary", "Text", "answer", 10)))
	reader := new(DialogueReader)
	lookup := func(want bool) {
		t.Helper()
		got, ok := reader.ReadVisit(root, "codex_s", "sample", 5, 15, false)
		if ok != want || (len(got) == 1) != want {
			t.Fatal(ok, got)
		}
	}
	lookup(true)
	link := filepath.Join(home, "alias")
	if err := os.Link(file, link); err != nil {
		t.Fatal(err)
	}
	lookup(false)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	lookup(true)
	if err := os.Mkdir(filepath.Join(nested, ".specrune"), 0700); err != nil {
		t.Fatal(err)
	}
	lookup(false)
}
