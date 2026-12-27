//go:build upstream && ((darwin && !ios) || (linux && !android))

package webstudio

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner/testclient"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

const (
	shellStart  = "specrune task start .specrune/tasks/demo"
	shellOther  = "specrune task start .specrune/tasks/other"
	shellSwitch = "command " + shellOther
	shellPhase  = "specrune context --mode phase --step "
)

type externalClient struct {
	host, exe, root string
	model           *testclient.Model
	options         []string
}

func isolateExternal(t *testing.T) string {
	t.Helper()
	root := testclient.Isolate(t)
	t.Setenv("GOMAXPROCS", "1")
	t.Setenv("GOFLAGS", "-p=1")
	t.Setenv("RAYON_NUM_THREADS", "1")
	t.Setenv("UV_THREADPOOL_SIZE", "1")
	t.Setenv("PYTHONDONTWRITEBYTECODE", "1")
	return root
}

// All clients in a scenario use the same isolated project and user, with
// separate model queues so each turn can be held independently.
func externalWorkspace(t *testing.T, ctx context.Context, hosts ...string) (*workspace, follow.Entry, map[string]externalClient) {
	t.Helper()
	bundle := os.Getenv("WL_TEST_RELAY_PANEL")
	if !filepath.IsAbs(bundle) {
		t.Skip("set WL_TEST_RELAY_PANEL to the staged panel directory")
	}
	clients := map[string]externalClient{}
	for _, host := range hosts {
		exe := os.Getenv("WL_TEST_" + strings.ToUpper(host))
		if !filepath.IsAbs(exe) {
			t.Skip("provide the absolute client path for " + host)
		}
		clients[host] = externalClient{host: host, exe: exe}
	}
	isolateExternal(t)
	// The native relay scenarios deliberately exercise the pre-v1 fallback,
	// even when the same panel also contains receipt-capable packages.
	kit, err := hostkit.New(bundle, t.TempDir()).PrepareLegacy(ctx, "local", hosts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(kit.CLI)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SPECRUNE_BIN", kit.CLI)
	ws, entry := bindingProject(t)
	write := func(rel, s string) { bindingFile(t, filepath.Join(ws.path, ".specrune", rel), s) }
	write(".developer", "name=relay-test\n")
	write("workflow.md", "# Workflow\n\n#### 1.4 Activate\n\nActivate this task.\n\n#### 2.1 Implement\n\nImplement.\n\n#### 2.2 Review\n\nVerify.\n\n#### 2.3 Repair\n\nFix.\n")
	write("spec/index.md", "# Disposable guidance\n")
	write("tasks/other/task.json", strings.Replace(bindingTask, "Relay", "Separate", 1))
	for _, task := range []string{"demo", "other"} {
		write("tasks/"+task+"/implement.jsonl", `{"file":".specrune/spec/index.md","reason":"Fixture"}`+"\n")
	}
	write("tasks/demo/prd.md", "# Relay\n\n## Goal\n\nStart outside the app.\n")
	write("tasks/other/prd.md", "# Separate task\n")

	for _, host := range hosts {
		c := clients[host]
		c.root = ws.path
		c.model = testclient.New(t)
		c.model.Configure(t, host)
		clients[host] = c
		folder := os.Getenv("PI_CODING_AGENT_DIR")
		if host == "opencode" {
			folder = filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "opencode")
		}
		installer := filepath.Join(kit.Packages[host], "bin", "specrune-"+host+".mjs")
		install := exec.CommandContext(ctx, "node", installer, "install", "--scope", "global", "--dir", folder)
		install.Dir = ws.path
		if out, err := install.CombinedOutput(); err != nil {
			t.Fatalf("install: %v %.400s", err, out)
		}
	}
	return ws, entry, clients
}

// Hold the final reply after the commands have actually run. Reap the
// process even if an assertion fails before the explicit release.
func (c externalClient) start(t *testing.T, ctx context.Context, token string, commands ...string) func() {
	t.Helper()
	return c.startChecked(t, ctx, token, commands, 0, nil)
}

// Pause between tool results when a test must prove that a transient state
// actually occurred before the client changes it back.
func (c externalClient) startChecked(t *testing.T, ctx context.Context, token string, commands []string, after int, check func()) func() {
	t.Helper()
	tool := "bash"
	prompt := "Perform the approved steps only. Remember " + token
	args := []string{"--print", "--mode", "json", "--model", testclient.ModelID}
	if c.host == "opencode" {
		tool = "shell"
		args = []string{"run", "--format", "json", "--model", testclient.ModelID}
		var cfg map[string]any
		if err := json.Unmarshal([]byte(os.Getenv("OPENCODE_CONFIG_CONTENT")), &cfg); err != nil {
			t.Fatal(err)
		}
		allowed := map[string]string{"pwd": "allow"}
		for _, command := range commands {
			allowed[command] = "allow"
			if prefix, ok := strings.CutSuffix(command, " && pwd"); ok {
				allowed[prefix] = "allow"
			}
		}
		cfg["permission"] = map[string]any{"*": "deny", "shell": allowed}
		data, _ := json.Marshal(cfg)
		t.Setenv("OPENCODE_CONFIG_CONTENT", string(data))
	}

	m := c.model
	m.ToolReply(tool, "external-first-result", commands...)
	first := len(m.Requests()) + 1
	last := first + len(commands)
	stop := last
	if check != nil {
		stop = first + after
	}
	waiting, release := m.Hold(t, stop)
	args = append(args, c.options...)
	cmd := exec.CommandContext(ctx, c.exe, append(args, prompt)...)
	cmd.Dir = c.root
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var result error
	go func() { result = cmd.Wait(); close(done) }()
	finish := sync.OnceFunc(func() { release(); <-done })
	t.Cleanup(finish)
	wait := func() {
		t.Helper()
		select {
		case <-done:
			t.Fatalf("%s early exit: %v calls=%d", c.host, result, len(m.Requests()))
		case <-ctx.Done():
			t.Fatalf("%s no external result: %v calls=%d", c.host, ctx.Err(), len(m.Requests()))
		case <-waiting:
		}
	}
	wait()
	if check != nil {
		check()
		proceed := release
		waiting, release = m.Hold(t, last)
		proceed()
		wait()
	}
	return func() {
		t.Helper()
		finish()
		if result != nil {
			t.Fatal(c.host, result)
		}
	}
}

// This scenario starts in a separate native CLI, with the app's actual
// plugin installed in a disposable profile. The app has no report to reuse.
func TestExternalClientsFromShell(t *testing.T) {
	for _, host := range []string{"opencode", "pi"} {
		t.Run(host, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
			defer cancel()
			ws, entry, clients := externalWorkspace(t, ctx, host)
			shell := clients[host]
			m := shell.model
			token := rand.Text()
			// Preserve the original native switch and re-review sequence.
			// These commands establish a relay candidate, never an execution.
			commands := []string{
				shellStart, shellPhase + "2.1",
				shellSwitch + " && pwd", shellPhase + "2.3",
				shellStart, shellPhase + "2.2", shellPhase + "2.3", shellPhase + "2.2",
			}

			requests := len(commands) + 1
			finish := shell.startChecked(t, ctx, token, commands, 3, func() {
				externalPointer(t, ws.path, host, "other")
				t.Log("verified native pointer switched to other before the repair")
			})
			reqs := m.Requests()
			injected := func(req string) bool {
				if host == "opencode" {
					return strings.Contains(req, "specrune-hook-injected") && strings.Contains(req, "relay-test")
				}
				return strings.Contains(req, "</specrune-context>") && strings.Contains(req, "<specrune-dispatch>")
			}
			if !injected(reqs[0]) {
				t.Errorf("missing initial plugin injection, stable or volatile markers=%d", strings.Count(reqs[0], "specrune-hook-injected"))
			}
			a := evidence.NewActivityReader()
			chats := a.Scan(ctx, time.Now())
			// externalWorkspace pins this test to the CLI it just prepared.
			cli := os.Getenv("SPECRUNE_BIN")
			reader := receipts.New(func(context.Context) (string, error) { return cli, nil })
			defer reader.Close()
			reg := launcherRegistry{receipts: reader}
			roots := reg.receiptRoots(chats)
			if len(chats) != 1 || chats[0].Host != host || !roots[ws.path] || len(roots) != 1 {
				t.Fatal("expected one independently observed project")
			}
			if targets := reg.discover(ctx, chats, roots); len(targets) != 0 {
				t.Fatalf("pre-v1 client selected %d automatic projects", len(targets))
			}
			key, err := follow.SessionKey(host, chats[0].Session)
			if err != nil {
				t.Fatal(err)
			}
			assertStaticWorkspace(t, ws, 2)
			feed := follow.NewObservedFeed(reader)
			ws.feed = feed
			assertStaticWorkspace(t, ws, 2)
			if len(feed.LiveBindings(ws.path, []string{key})) != 0 {
				t.Fatal("native-only turn enabled automatic task selection")
			}
			if rows, err := ws.boundSessions(); err != nil || len(rows) != 1 || rows[0].Unavailable == "" ||
				rows[0].Generation != entry.Generation || rows[0].Session != chats[0].Session || rows[0].Host != host {
				t.Fatal("active conversation missing, misbound or available for takeover", err)
			}
			script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
			if err != nil {
				t.Fatal(err)
			}
			h, err := upstream.Start("node", script, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			assertStaticWorkflow(t, ws, h, entry)
			live := launcherReader{root: ws.path, sessions: []string{key}, runs: t.TempDir(), host: h, feed: feed, temporary: true}
			assertIdleMonitor(t, &live)
			w := Window{ws: ws, host: h, data: t.TempDir(), receipts: reader}
			ring := w.newRingReader()
			defer ring.receipts.Close()
			assertStaticRing(t, &ring, ring.scope(ws, w.ringRegistry(), live.runs), 2)
			finish()
			if len(a.Scan(ctx, time.Now())) != 0 {
				t.Error("completed CLI remained active")
			}
			assertStaticWorkspace(t, ws, 2)
			c := executionScreen{clientHarness(t), t, ws.path}
			c.window.ws = ws
			t.Cleanup(c.window.Close)
			for k, v := range map[string]string{clientPathKey(host): shell.exe, clientModelKey(host): testclient.ModelID} {
				if err := c.window.cx.Storage().SetItem(k, v); err != nil {
					t.Fatal(err)
				}
			}
			v, err := c.invoke("studio_bound_sessions", map[string]string{"root": ws.path}, nil)
			if err != nil {
				t.Fatal(err)
			}
			rows := v.([]boundSession)
			if len(rows) != 1 || rows[0].Unavailable != "" || host+"_"+rows[0].Session != key {
				t.Fatalf("missing available bound session (%d rows)", len(rows))
			}
			m.Reply("resumed", "")
			submission := continuation{Root: ws.path, Prompt: "continue from studio", External: &rows[0]}
			pointer := filepath.Join(ws.path, ".specrune", ".runtime", "sessions", key+".json")
			original, err := os.ReadFile(pointer)
			if err != nil {
				t.Fatal(err)
			}
			for _, change := range []string{"cancel", "current_task", "platform"} {
				_, err := c.invoke("studio_continue", submission, func(string) int {
					if change == "cancel" {
						return 1
					}
					var fields map[string]any
					if err := json.Unmarshal(original, &fields); err != nil {
						t.Fatal(err)
					}
					fields[change] = "other"
					changed, _ := json.Marshal(fields)
					bindingFile(t, pointer, string(changed))
					return 0
				})
				if err == nil || c.window.job != nil || len(m.Requests()) != requests {
					t.Fatalf("continued after %s during confirmation", change)
				}
				bindingFile(t, pointer, string(original))
			}
			if _, err := c.invoke("studio_continue", submission, func(message string) int { return 0 }); err != nil {
				t.Fatal(err)
			}
			c.WaitUntil(30*time.Second, func() bool { return c.window.job == nil })
			result := c.completed("finished")
			reqs = m.Requests()
			if len(reqs) != requests+1 || !strings.Contains(reqs[requests], token) || !strings.Contains(reqs[requests], "external-first-result") || result.Steps[0].Session != rows[0].Session {
				t.Fatal("lost external session context or duplicate prompt")
			}
			if !injected(reqs[requests]) {
				t.Error("missing plugin injection on continuation")
			}
			if !t.Failed() {
				t.Log("verified native plugin injection, binding, static preview, completion and original-thread continuation")
			}
		})
	}
}
