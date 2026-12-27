//go:build (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

// Exercise the real commands, native confirmation and stdio protocols. The
// shared fixture acts as both SDK clients and checks their exact replies.
type executionScreen struct {
	clientScreen
	t    *testing.T
	root string
}

func executionHarness(t *testing.T) executionScreen {
	t.Helper()
	return executionHarnessWithClient(t, nil)
}

func executionHarnessWithClient(t *testing.T, fixture func(string) string) executionScreen {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is needed for the desktop CLI fixture")
	}
	for _, key := range []string{"HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	ws, _ := bindingProject(t)
	bin := t.TempDir()
	t.Setenv("PATH", strings.Join([]string{bin, filepath.Dir(node), "/usr/bin", "/bin"}, ":"))
	cli, err := os.ReadFile("../../../desktop/src-tauri/src/engine/fixtures/client.cjs")
	if err != nil {
		t.Fatal(err)
	}
	cli = []byte(strings.Replace(string(cli), "const dsh =", `
if (args.join(' ') === '--profile sdk --dump-config') {
  console.log('- id: agent-default-model\n  config: {provider: deepseek-official, model: deepseek-flash}')
  process.exit(0)
}
const dsh =`, 1))
	// Record the wire request in the isolated workspace. The fixture also
	// accepts new sessions, so checking the final report alone isn't enough.
	cli = []byte(strings.Replace(string(cli), "switch (method) {", `
  if (method === 'thread/resume' || method === 'session/resume') {
    fs.writeFileSync('resumed', method + ' ' + (params.threadId ?? params.sessionId))
  }
  switch (method) {`, 1))
	if fixture != nil {
		cli = []byte(fixture(string(cli)))
	}
	// Handle both roles and task bindings only in the disposable project.
	spec := `#!/bin/sh
set -eu
case "$1 $2" in
"context compile") printf '{"task":".specrune/tasks/demo","role":"%s","context":"compiled fixture"}\n' "$6" ;;
"task start")
  mkdir -p .specrune/.runtime/sessions
  echo '{"current_task":".specrune/tasks/demo"}' > ".specrune/.runtime/sessions/$7.json"
  echo '{"taskRef":".specrune/tasks/demo","degraded":false}' ;;
*) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "specrune"), []byte(spec), 0700); err != nil {
		t.Fatal(err)
	}
	c := clientHarness(t)
	c.window.ws = ws
	for _, host := range []string{"codex", "dsh"} {
		file := filepath.Join(bin, host)
		if err := os.WriteFile(file, cli, 0700); err != nil {
			t.Fatal(err)
		}
		if err := c.window.cx.Storage().SetItem(clientPathKey(host), file); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(c.window.Close)
	return executionScreen{clientScreen: c, t: t, root: ws.path}
}

func (c executionScreen) invoke(cmd string, args any, confirm func(message string) int) (any, error) {
	c.t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		c.t.Fatal(err)
	}
	var value any
	var failure error
	var done bool
	c.window.handle(web.Request{Cmd: cmd, Args: raw}, func(result any, err error) { value, failure, done = result, err, true })
	c.WaitUntil(5*time.Second, func() bool { return done || len(c.Alerts()) != 0 })
	if confirm != nil {
		if done || len(c.Alerts()) != 1 {
			c.t.Fatalf("%s: missing native confirmation, err=%v", cmd, failure)
		}
		msg := c.Alerts()[0].Message
		if !strings.Contains(msg, c.root) {
			c.t.Fatal("confirmation missing workspace", msg)
		}
		c.Answer(confirm(msg))
		c.WaitUntil(5*time.Second, func() bool { return done })
	} else if !done {
		c.t.Fatal(cmd, "unexpected native confirmation")
	}
	return value, failure
}

func (c executionScreen) waiting(kind string) *runner.Question {
	c.t.Helper()
	w := c.window
	c.WaitUntil(8*time.Second, func() bool {
		return w.job == nil || w.run != nil && w.run.Question != nil && w.run.Question.Kind == kind
	})
	if w.run == nil || w.run.State != "waiting" || w.run.Question == nil || w.run.Question.ID == "" {
		c.t.Fatalf("expected %s, got %+v", kind, w.run)
	}
	return w.run.Question
}

func (c executionScreen) reply(id string, allow bool) error {
	_, err := c.invoke("studio_answer", map[string]any{"root": c.root, "id": c.window.run.ID, "question": id, "reply": map[string]bool{"allow": allow}}, nil)
	return err
}

func (c executionScreen) completed(status string) *output {
	c.t.Helper()
	c.WaitUntil(8*time.Second, func() bool { return c.window.job == nil })
	o := c.window.run
	if o == nil || o.State != status || o.Question != nil {
		c.t.Fatalf("expected %s, got %+v", status, o)
	}
	return o
}

func (c executionScreen) sent() string {
	c.t.Helper()
	b, err := os.ReadFile(filepath.Join(c.root, "sent"))
	if err != nil {
		c.t.Fatal(err)
	}
	return string(b)
}

func (c executionScreen) relay() planInput {
	return planInput{Root: c.root, Name: "交付", Stages: []stage{
		{Host: "codex", Title: "分析", Role: "research", Prompt: "梳理需求"},
		{Host: "dsh", Title: "复核", Role: "check", Prompt: "核实结论"},
	}}
}

func TestExecutionRelayAndContinue(t *testing.T) {
	c := executionHarness(t)
	p := c.relay()
	if _, err := c.invoke("studio_relay", p, func(string) int { return 1 }); err == nil || c.window.job != nil {
		t.Fatal("native cancellation still executed")
	}
	if _, err := os.Stat(filepath.Join(c.root, "sent")); !os.IsNotExist(err) {
		t.Fatal("client received a prompt before consent", err)
	}
	_, err := c.invoke("studio_relay", p, func(msg string) int {
		if !strings.Contains(msg, "Codex") || !strings.Contains(msg, "DSH") || !strings.Contains(msg, "逐步确认") {
			t.Fatal(msg)
		}
		return 0
	})
	if err != nil {
		t.Fatal(err)
	}
	q := c.waiting("approval")
	if !strings.Contains(q.Message, "example command") || !strings.Contains(c.sent(), "梳理需求") {
		t.Fatal(q, c.sent())
	}
	if c.reply("stale", true) == nil {
		t.Fatal("accepted a stale request")
	}
	if err := c.reply(q.ID, true); err != nil {
		t.Fatal(err)
	}
	next := c.waiting("handoff")
	if c.reply(q.ID, true) == nil || strings.Contains(c.sent(), "核实结论") {
		t.Fatal("previous grant was reused")
	}
	if err := c.reply(next.ID, true); err != nil {
		t.Fatal(err)
	}
	last := c.waiting("approval")
	if !strings.Contains(last.Message, "DSH") || !strings.Contains(c.sent(), "核实结论") || !strings.HasSuffix(c.sent(), "hello") {
		t.Fatal(last, c.sent())
	}
	// The fixture asserts DSH receives 'rejected', then ends normally.
	if err := c.reply(last.ID, false); err != nil {
		t.Fatal(err)
	}
	report := c.completed("finished")
	snapshot, err := c.invoke("studio_state", map[string]any{"id": report.ID, "revision": report.Revision}, nil)
	if err != nil || !snapshot.(state).Cached || snapshot.(state).Run != nil {
		t.Fatalf("unchanged state repeated the transcript: %+v, %v", snapshot, err)
	}
	if len(report.Steps) != 2 || report.Steps[0].Session != "original" || report.Steps[1].Session == "" || report.Steps[1].Output != "hello" {
		t.Fatalf("%+v", report)
	}
	value, err := c.invoke("studio_sessions", map[string]string{"root": c.root}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows := value.([]runner.Run)
	if len(rows) != 1 || rows[0].ID != report.ID || len(rows[0].Steps) != 2 || rows[0].Steps[0].Output != "" || len(rows[0].Steps[1].Activities) != 0 {
		t.Fatalf("session metadata: %+v", rows)
	}
	resume := continuation{Root: c.root, Report: report.ID, Stage: 0, Prompt: "只继续第一轮"}
	_, err = c.invoke("studio_continue", resume, func(msg string) int {
		if !strings.Contains(c.Alerts()[0].Title, "继续") || !strings.Contains(msg, "本机执行 · 第 1 步「分析」") ||
			!strings.Contains(msg, "original") || strings.Contains(msg, "DSH") {
			t.Fatal("wrong original session", msg)
		}
		return 0
	})
	if err != nil {
		t.Fatal(err)
	}
	approval := c.waiting("approval")
	if err := c.reply(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	r := c.completed("finished")
	if len(r.Steps) != 1 || r.Steps[0].Session != "original" || r.ID == report.ID || c.sent() != resume.Prompt {
		t.Fatal("continued more than one turn", r, c.sent())
	}
}

func TestExecutionRechecksHandoffSource(t *testing.T) {
	c := executionHarness(t)
	p := c.relay()
	rows, err := c.window.ws.entries()
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	p.Task, p.Generation = rows[0].ID, rows[0].Generation
	if _, err := c.invoke("studio_relay", p, func(string) int { return 0 }); err != nil {
		t.Fatal(err)
	}
	approval := c.waiting("approval")
	if err := c.reply(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	handoff := c.waiting("handoff")
	if err := os.Remove(filepath.Join(c.root, ".specrune/.runtime/sessions/codex_original.json")); err != nil {
		t.Fatal(err)
	}
	if err := c.reply(handoff.ID, true); err != nil {
		t.Fatal(err)
	}
	c.completed("failed")
	if strings.Contains(c.sent(), "核实结论") {
		t.Fatal("dispatched after unbinding")
	}
}

func TestExecutionExternalThread(t *testing.T) {
	for _, host := range []string{"codex", "dsh"} {
		t.Run(host, func(t *testing.T) { exerciseExternalThread(t, host) })
	}
}

func TestCodexActiveWriterLiveAndHistory(t *testing.T) {
	c := executionHarnessWithClient(t, func(js string) string {
		return strings.Replace(js, "case 'thread/resume':", `case 'thread/resume':
      return send({ id, error: { code: -32603, message: 'thread ' + params.threadId + ' already has an active writer' } })`, 1)
	})
	const session = "01234567-89ab-7cde-8f01-23456789abcd"
	bindingFile(t, filepath.Join(c.root, ".specrune/.runtime/sessions/codex_"+session+".json"), `{"current_task":"demo"}`)
	bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/"+session+".jsonl"),
		fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}`+"\n", session, c.root))
	rows, err := c.window.ws.boundSessions()
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	p := continuation{Root: c.root, External: &rows[0], Prompt: "继续任务"}
	if _, err := c.invoke("studio_continue", p, func(string) int { return 0 }); err != nil {
		t.Fatal(err)
	}
	live := c.completed("failed")
	if !strings.Contains(live.Failure, "在原客户端继续") || !strings.Contains(live.Failure, "取消订阅") ||
		!strings.Contains(live.Failure, "约 1 分钟") || strings.Contains(live.Failure, "退出") || strings.Contains(live.Failure, session) {
		t.Fatal("expected actionable writer conflict", live.Failure)
	}
	if _, err := os.Stat(filepath.Join(c.root, "sent")); !os.IsNotExist(err) {
		t.Fatal("sent a turn after the client refused takeover", err)
	}
	dir := filepath.Join(c.window.data, "runs")
	history, err := c.window.ws.history(dir, "")
	if err != nil || len(history.([]historyEntry)) != 1 || history.([]historyEntry)[0].Error != live.Failure {
		t.Fatal(history, err)
	}
	detail, err := c.window.ws.history(dir, live.ID)
	if err != nil || detail.(*historyDetail).Error != live.Failure {
		t.Fatal(detail, err)
	}
	raw, err := runner.WorkspaceRun(dir, c.root, live.ID)
	if err != nil || raw.Error != "thread "+session+" already has an active writer" || raw.Steps[0].Session != "" {
		t.Fatal("changed the saved error or claimed the session", raw, err)
	}
}

func exerciseExternalThread(t *testing.T, host string) {
	t.Helper()
	c := executionHarness(t)
	pointer := filepath.Join(c.root, ".specrune/.runtime/sessions", host+"_original.json")
	bindingFile(t, pointer, `{"current_task":"demo"}`)
	session, method := "original", "thread/resume"
	log := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/original.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"original","cwd":%q}}`+"\n", c.root)
	if host == "dsh" {
		session, method = "session-original", "session/resume"
		key := evidence.DSHProjectKey(c.root)
		log = filepath.Join(os.Getenv("DSH_HOME"), "sessions", key, session, "session.v4.jsonl")
		header = fmt.Sprintf(`{"type":"session","id":%q,"cwd":%q}`+"\n", session, c.root)
	}
	bindingFile(t, log, header)
	v, err := c.invoke("studio_bound_sessions", map[string]string{"root": c.root}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows := v.([]boundSession)
	if len(rows) != 1 || rows[0].Host != host || rows[0].Session != session || rows[0].Unavailable != "" || rows[0].Updated <= 0 {
		t.Fatal(rows)
	}
	p := continuation{Root: c.root, External: &rows[0], Prompt: "接续外部任务"}
	if _, err := c.invoke("studio_continue", p, func(string) int { return 1 }); err == nil || c.window.job != nil {
		t.Fatal("continued a cancelled external session")
	}
	_, err = c.invoke("studio_continue", p, func(msg string) int {
		if !strings.Contains(c.Alerts()[0].Title, "接管") || !strings.Contains(msg, "已绑定的外部会话") ||
			!strings.Contains(msg, session) || !strings.Contains(msg, "Relay") || !strings.Contains(msg, "当前模型") {
			t.Fatal("unverified owner in consent", msg)
		}
		bindingFile(t, pointer, `{"current_task":"moved"}`)
		return 0
	})
	if err == nil || c.window.job != nil {
		t.Fatal("accepted changed binding after confirmation")
	}
	if _, err := os.Stat(filepath.Join(c.root, "sent")); !os.IsNotExist(err) {
		t.Fatal("sent after binding changed", err)
	}
	if _, err := os.Stat(filepath.Join(c.root, "resumed")); !os.IsNotExist(err) {
		t.Fatal("resumed after binding changed", err)
	}
	bindingFile(t, pointer, `{"current_task":"demo"}`)
	if _, err := c.invoke("studio_continue", p, func(string) int { return 0 }); err != nil {
		t.Fatal(err)
	}
	q := c.waiting("approval")
	if err := c.reply(q.ID, host == "codex"); err != nil {
		t.Fatal(err)
	}
	r := c.completed("finished")
	if len(r.Steps) != 1 || r.Steps[0].Host != host || r.Steps[0].Session != session || !strings.Contains(c.sent(), p.Prompt) || !strings.Contains(c.sent(), "compiled fixture") {
		t.Fatal(r, c.sent())
	}
	if raw, err := os.ReadFile(filepath.Join(c.root, "resumed")); err != nil || string(raw) != method+" "+session {
		t.Fatal("wrong external session on the wire", string(raw), err)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	if _, err := c.invoke("studio_continue", p, nil); err == nil {
		t.Fatal("trusted external session after evidence disappeared")
	}
}

func TestExecutionRequiresKnownSDKModelBeforeRelay(t *testing.T) {
	c := executionHarnessWithClient(t, func(js string) string {
		return strings.Replace(js, "id: agent-default-model", "id: unrelated-plugin", 1)
	})
	if _, err := c.invoke("studio_relay", c.relay(), nil); err != errSDKDefaults || c.window.job != nil {
		t.Fatal("expected a model selection error before the first stage", err)
	}
	if _, err := c.invoke("studio_sdk", map[string]string{"provider": "company", "model": "explicit"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.invoke("studio_relay", c.relay(), func(msg string) int {
		if !strings.Contains(msg, "company / explicit") {
			t.Fatal("manual selection not used", msg)
		}
		return 1
	}); err == nil || c.window.job != nil {
		t.Fatal("native cancellation still executed")
	}
}

func TestExecutionAutoStillAsksAndResumesDSH(t *testing.T) {
	// Vary the config and the fixture's wire assertions together. Falling
	// back to the stock model must fail even on the initial session.
	c := executionHarnessWithClient(t, func(js string) string {
		return strings.NewReplacer("deepseek-official", "test-company", "deepseek-flash", "family/local-v2").Replace(js)
	})
	p := c.relay()
	p.Auto = true
	if _, err := c.invoke("studio_relay", p, func(msg string) int {
		if !strings.Contains(msg, "test-company / family/local-v2") {
			t.Fatal("missing local SDK default", msg)
		}
		return 0
	}); err != nil {
		t.Fatal(err)
	}
	first := c.waiting("approval")
	if err := c.reply(first.ID, true); err != nil {
		t.Fatal(err)
	}
	c.WaitUntil(8*time.Second, func() bool {
		r := c.window.run
		return c.window.job == nil || r.Question != nil && r.Question.ID != first.ID
	})
	if r := c.window.run; r.Index != 1 || r.Question == nil || r.Question.Kind != "approval" {
		t.Fatalf("auto advanced without asking DSH approval: %+v", r)
	}
	if err := c.reply(c.window.run.Question.ID, false); err != nil {
		t.Fatal(err)
	}
	report := c.completed("finished")
	session := report.Steps[1].Session
	if _, err := c.invoke("studio_sdk", map[string]string{"provider": "other", "model": "new-default"}, nil); err != nil {
		t.Fatal(err)
	}
	req := continuation{Root: c.root, Report: report.ID, Stage: 1, Prompt: "question"}
	if _, err := c.invoke("studio_continue", req, func(msg string) int {
		if !strings.Contains(msg, session) || !strings.Contains(msg, "test-company / family/local-v2") || strings.Contains(msg, "new-default") {
			t.Fatal("wrong DSH session", msg)
		}
		return 0
	}); err != nil {
		t.Fatal(err)
	}
	q := c.waiting("input")
	if len(q.Items) != 2 || !q.Items[0].MultiSelect || !q.Items[1].IsOther {
		t.Fatal(q)
	}
	if c.reply(q.ID, true) == nil {
		t.Fatal("accepted a blank answer")
	}
	reply := runner.Reply{Allow: true, Answers: []runner.Answer{{ID: "pick", Selected: []string{"A", "B"}}, {ID: "note", Custom: "补充说明"}}}
	if _, err := c.invoke("studio_answer", map[string]any{"root": c.root, "id": c.window.run.ID, "question": q.ID, "reply": reply}, nil); err != nil {
		t.Fatal(err)
	}
	r := c.completed("finished")
	if len(r.Steps) != 1 || r.Steps[0].Session != session {
		t.Fatal(r)
	}
	data, err := os.ReadFile(filepath.Join(c.root, "response"))
	if err != nil || !strings.Contains(string(data), `"selected":["A","B"]`) || !strings.Contains(string(data), "补充说明") {
		t.Fatal(string(data), err)
	}
}

func TestDSHWorkflowUsesConfirmedDesktopOnly(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS user Applications lookup")
	}
	c := executionHarnessWithClient(t, func(js string) string {
		return strings.Replace(js, "  const reply =", `
  if (method === 'session/prompt') fs.appendFileSync(__dirname + '/sent-count', '1')
  const reply =`, 1)
	})
	cli := c.window.client("dsh").Path
	body, err := os.ReadFile(cli)
	if err != nil {
		t.Fatal(err)
	}
	resources := filepath.Join(os.Getenv("HOME"), "Applications/DeepSeek Harness.app/Contents/Resources")
	desktop := filepath.Join(resources, "runtime/cli/bin/dsh")
	if err := os.MkdirAll(filepath.Dir(desktop), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resources, "app.asar"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	modern := strings.NewReplacer("deepseek-official", "desktop-provider", "deepseek-flash", "desktop-model").Replace(string(body))
	withoutWait := func(src string) []byte {
		return []byte(strings.Replace(src, "session/wait requires a sessionId string", "unknown DeepSeek Harness SDK runtime method: session/wait", 1))
	}
	legacy := withoutWait(string(body))
	if err := os.WriteFile(desktop, []byte(modern), 0700); err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(os.Getenv("HOME"), ".dsh/core-versions/0.2.0-rc.2/dsh")
	if err := os.MkdirAll(filepath.Dir(core), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core, legacy, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cli, []byte("#!/bin/sh\nexec \"$HOME/.dsh/core-versions/0.2.0-rc.2/dsh\" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	desktop, _ = filepath.EvalSymlinks(desktop)
	p := c.relay()
	p.Stages = p.Stages[1:]
	if _, err := c.invoke("studio_relay", p, nil); err == nil || !strings.Contains(err.Error(), "session/wait") {
		t.Fatal("replaced a manually selected CLI", err)
	}
	if _, err := c.invoke("studio_reset_client", map[string]string{"host": "dsh"}, nil); err != nil {
		t.Fatal(err)
	}
	sdk, err := c.invoke("studio_sdk", nil, nil)
	if err != nil || !strings.Contains(sdk.(map[string]string)["sdkNotice"], desktop) || sdk.(map[string]string)["provider"] != "desktop-provider" {
		t.Fatal(sdk, err)
	}
	confirm := func(msg string) int {
		if !strings.Contains(msg, desktop) || !strings.Contains(msg, "desktop-provider / desktop-model") || strings.Contains(msg, cli) {
			t.Fatal("wrong program/model in confirmation", msg)
		}
		return 0
	}
	if _, err := c.invoke("studio_relay", p, func(msg string) int {
		// The originally detected CLI becomes compatible while the user
		// reads the dialog. Its model and path are still not authorized.
		if err := os.WriteFile(core, body, 0700); err != nil {
			t.Fatal(err)
		}
		return confirm(msg)
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.reply(c.waiting("approval").ID, false); err != nil {
		t.Fatal(err)
	}
	report := c.completed("finished")
	if report.Steps[0].Provider != "desktop-provider" || report.Steps[0].Model != "desktop-model" || c.window.client("dsh").Path != cli {
		t.Fatal("fallback altered stored settings or recorded the wrong model", report.Steps[0])
	}
	if err := os.WriteFile(core, legacy, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := c.invoke("studio_relay", p, func(msg string) int {
		if err := os.WriteFile(desktop, withoutWait(modern), 0700); err != nil {
			t.Fatal(err)
		}
		return confirm(msg)
	}); err != nil {
		t.Fatal(err)
	}
	failed := c.completed("failed")
	if failed.Steps[0].Session != "" || !strings.Contains(failed.Failure, "session/wait") {
		t.Fatal("bound before recheck", failed)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(core), "sent-count")); !os.IsNotExist(err) {
		t.Fatal("sent to standalone CLI", err)
	}
	if count, err := os.ReadFile(filepath.Join(filepath.Dir(desktop), "sent-count")); err != nil || string(count) != "1" {
		t.Fatal("desktop submission count", string(count), err)
	}
}

func TestSDKVersionLauncherUsesOnlyTemporaryProfile(t *testing.T) {
	home, bin, workspace := t.TempDir(), t.TempDir(), t.TempDir()
	root := filepath.Join(home, ".dsh")
	core := filepath.Join(root, "core-versions")
	version := filepath.Join(core, "0.2.0-rc.2")
	if err := os.MkdirAll(version, 0700); err != nil {
		t.Fatal(err)
	}
	actual := fixtureClient(t, version, "dsh")
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	original := read(actual)
	t.Setenv("HOME", home)
	t.Setenv("DSH_HOME", root)
	t.Setenv("TMPDIR", t.TempDir())
	launcher := filepath.Join(bin, "dsh")
	const wrapper = `#!/bin/sh
set -eu
test "$DSH_HOME" = "$HOME/.dsh"
test -L "$HOME/.dsh/core-versions"
test ! -e "$DSH_HOME/sessions"
test ! -e "$DSH_HOME/profiles/sdk/cordis.yml"
if test "${3-}" = "--dump-config"; then
  test -f "$DSH_HOME/profiles/sdk/cordis.patch.yml"
else
  test ! -e "$DSH_HOME/profiles"
fi
mkdir -p "$DSH_HOME/profiles/sdk"
echo rewritten > "$DSH_HOME/profiles/sdk/cordis.yml"
printf '%s\n' "$HOME" >> "${0%/*}/calls"
exec "$HOME/.dsh/core-versions/0.2.0-rc.2/dsh" "$@"
`
	if err := os.WriteFile(launcher, []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	sentinels := []string{"profiles/sdk/cordis.yml", "profiles/sdk/cordis.patch.yml", "sessions/session"}
	for _, name := range sentinels {
		bindingFile(t, filepath.Join(root, name), "unchanged")
	}
	c := clientHarness(t)
	c.window.ws.path = workspace
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	value, err := c.command(t, "studio_sdk", "{}")
	if err != nil || value.(map[string]string)["provider"] != "test-company" {
		t.Fatal(value, err)
	}
	probes := strings.Split(strings.TrimSpace(read(filepath.Join(bin, "calls"))), "\n")
	if len(probes) != 2 || probes[0] == probes[1] {
		t.Fatal("expected independent SDK and dump directories", probes)
	}
	for _, dir := range probes {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("temporary directory survived probe", dir, err)
		}
	}
	for _, name := range sentinels {
		if read(filepath.Join(root, name)) != "unchanged" {
			t.Fatal("changed original data", name)
		}
	}
	if read(actual) != original || read(launcher) != wrapper {
		t.Fatal("changed installed CLI or launcher")
	}
	if _, err := runner.ResolveDSHSDK(t.Context(), launcher, root, true, false); err == nil {
		t.Fatal("exposed a workspace-owned version tree")
	}
	if err := os.Rename(core, filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "moved"), core); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.ResolveDSHSDK(t.Context(), launcher, workspace, true, false); err == nil {
		t.Fatal("followed a redirected version tree")
	}
}
