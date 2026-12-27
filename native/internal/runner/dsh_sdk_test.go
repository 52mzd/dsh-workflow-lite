package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Attach wire assertions before the shared fixture's normal dispatch. Keep
// logs next to the test program, outside the disposable SDK working directory.
func sdkTestClient(t *testing.T, dir, before string) string {
	t.Helper()
	fixture := interactiveFixture(t, "dsh", "test")
	data, err := os.ReadFile(filepath.Join(filepath.Dir(fixture.Executable), "client.cjs"))
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(string(data), "  const reply =", before+"\n  const reply =", 1)
	if runtime.GOOS == "windows" {
		writeClientFile(t, filepath.Join(dir, "client.cjs"), body)
		return writeClientFile(t, filepath.Join(dir, "dsh.cmd"), "@node \"%~dp0client.cjs\" %*\r\n")
	}
	return writeClientFile(t, filepath.Join(dir, "dsh"), body)
}

const missingWait = `
  if (method === 'session/wait') return send({ id, error: {
    code: -32603, message: 'unknown DeepSeek Harness SDK runtime method: session/wait'
  } })
`

func TestDSHProbeIsolationAndFallback(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	for _, key := range []string{"DSH_HOME", "DSH_AGENTS_HOME", "HOME", "USERPROFILE", "DEEPSEEK_API_KEY", "DSH_SESSION_ID", "NODE_OPTIONS", "NODE_PATH"} {
		t.Setenv(key, "PRIVATE-CONTENT")
	}
	log := `
  const dir = process.cwd()
  for (const key of ['HOME','USERPROFILE','DSH_HOME','DSH_AGENTS_HOME','CODEX_HOME','CFFIXED_USER_HOME','APPDATA','TMPDIR','XDG_CONFIG_HOME']) {
    assert.ok(process.env[key] && process.env[key].startsWith(process.env.HOME))
  }
  assert.equal(fs.realpathSync(process.env.HOME), dir)
  assert.equal(process.env.DEEPSEEK_API_KEY, undefined)
  assert.equal(process.env.DSH_SESSION_ID, undefined)
  assert.equal(process.env.NODE_OPTIONS, undefined)
  assert.equal(process.env.NODE_PATH, undefined)
  assert.deepEqual(params, {})
  fs.appendFileSync(__dirname + '/requests', method + '\n')
  fs.writeFileSync(__dirname + '/cwd', dir)
`
	old := sdkTestClient(t, bin, log+missingWait)
	resource := filepath.Join(t.TempDir(), "DeepSeek 安装 & (%TEMP%)!", "Resources")
	desktop := sdkTestClient(t, filepath.Join(resource, "runtime/cli/bin"), log)
	writeClientFile(t, filepath.Join(resource, "app.asar"), "fixture")
	desktop, _ = filepath.EvalSymlinks(desktop)
	s := newClientSearch(root)
	source := func(string) []desktopClient {
		return []desktopClient{{program: old}, {program: desktop}}
	}
	for _, tc := range []struct{ custom, available bool }{{true, true}, {false, false}, {false, true}} {
		var sources []func(string) []desktopClient
		if tc.available {
			sources = append(sources, source)
		}
		path, err := s.resolveDSHSDK(t.Context(), old, tc.custom, true, sources...)
		if tc.custom || !tc.available {
			if path != "" || !errors.Is(err, missingDSHMethod("session/wait")) || !strings.Contains(err.Error(), "恢复自动检测") {
				t.Fatal(path, err)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(desktop), "requests")); !os.IsNotExist(err) {
				t.Fatal("unexpected desktop probe", err)
			}
		} else if path != desktop || err != nil {
			t.Fatal(path, err)
		}
	}
	for dir, count := range map[string]int{bin: 3, filepath.Dir(desktop): 1} {
		data, err := os.ReadFile(filepath.Join(dir, "requests"))
		if err != nil || string(data) != strings.Repeat("session/wait\nsession/resume\nsession/working-directory/get\nshutdown\n", count) {
			t.Fatal(string(data), err)
		}
		cwd, err := os.ReadFile(filepath.Join(dir, "cwd"))
		if err != nil || string(cwd) == root {
			t.Fatal(string(cwd), err)
		}
		if _, err := os.Stat(string(cwd)); !os.IsNotExist(err) {
			t.Fatal("probe left a temporary directory", err)
		}
	}
}

func TestDSHProbeRequiresExactEvidence(t *testing.T) {
	s := newClientSearch(t.TempDir())
	for _, tc := range []struct{ name, js string }{
		{"wrong-id", "return send({id: 99, error:{code:-32603, message:'unknown DeepSeek Harness SDK runtime method: session/wait'}})"},
		{"wrong-method", "return send({id,error:{code:-32603,message:'unknown DeepSeek Harness SDK runtime method: session/resume'}})"},
		{"wrong-code", "return send({id,error:{code:-32000,message:'session/wait requires a sessionId string'}})"},
		{"arbitrary-error", "return send({id,error:{code:-32603,message:'PRIVATE-CONTENT'}})"},
		{"unexpected-success", "return send({id,result:{}})"},
		{"overflow", "return console.log('x'.repeat(100000))"},
		{"exit", "process.exit(1)"},
		{"timeout", "return setTimeout(() => process.exit(1), 10000)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := sdkTestClient(t, t.TempDir(), "if (method === 'session/wait') {"+tc.js+"}")
			deadline := 5 * time.Second
			if tc.name == "timeout" {
				deadline = 300 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(t.Context(), deadline)
			defer cancel()
			start := time.Now()
			path, err := s.resolveDSHSDK(ctx, client, false, false, func(string) []desktopClient {
				t.Fatal("unknown SDK evidence triggered an automatic fallback")
				return nil
			})
			if path != "" || err != errDSHProbe || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal(path, err)
			}
			if tc.name == "timeout" && (!errors.Is(ctx.Err(), context.DeadlineExceeded) || time.Since(start) > 4*time.Second) {
				t.Fatal("probe did not obey its deadline", ctx.Err(), err)
			}
		})
	}
}

func TestDSHProbeOnlyRequiresResumeForExistingSessions(t *testing.T) {
	s := newClientSearch(t.TempDir())
	client := sdkTestClient(t, t.TempDir(), `
  if (method === 'session/resume') return send({id,error:{code:-32601,message:'method not found: session/resume'}})`)
	if got, err := s.resolveDSHSDK(t.Context(), client, false, false); err != nil || got != client {
		t.Fatal(got, err)
	}
	if got, err := s.resolveDSHSDK(t.Context(), client, false, true); got != "" || !errors.Is(err, missingDSHMethod("session/resume")) {
		t.Fatal(got, err)
	}
}

func TestDSHRuntimeRecheckAndSingleSend(t *testing.T) {
	for _, tc := range []struct {
		name, js       string
		bind, accepted int
	}{
		{"wait-missing", missingWait, 0, 0},
		{"resume-missing", "if (method === 'session/resume') return send({id,error:{code:-32601,message:'Method not found'}})", 0, 0},
		{"cwd-unknown", "if (method === 'session/working-directory/get') return send({id,error:{code:-32603,message:'PRIVATE'}})", 0, 0},
		{"receipt-lost", "if (method === 'session/prompt') process.exit(1)", 1, 0},
		{"wait-failed", "if (method === 'session/wait' && params.sessionId) return send({id,error:{code:-32603,message:'PRIVATE'}})", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			turn := interactiveFixture(t, "dsh", "secret task")
			turn.Executable = sdkTestClient(t, t.TempDir(), `
  fs.appendFileSync('wire', JSON.stringify({method, params})+'\n')
`+tc.js)
			var bound, accepted int
			err := testInteractive(t, turn, Hooks{
				Session:  func(string) error { bound++; return nil },
				Accepted: func() error { accepted++; return nil },
			})
			if err == nil || strings.Contains(err.Error(), "PRIVATE") || bound != tc.bind || accepted != tc.accepted {
				t.Fatal(bound, accepted, err)
			}
			raw, readErr := os.ReadFile(filepath.Join(turn.Workspace, "wire"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			count := 0
			for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
				var q struct {
					Method string
					Params map[string]any
				}
				if json.Unmarshal([]byte(line), &q) != nil {
					t.Fatal(line)
				}
				if tc.bind == 0 && q.Params["sessionId"] != nil {
					t.Fatal("session accessed before compatibility was established", line)
				}
				if q.Method == "session/prompt" {
					count++
				}
			}
			if count != tc.bind || count > 0 && !strings.Contains(err.Error(), "不会自动重发") {
				t.Fatal("unexpected dispatch count or diagnostic", count, err)
			}
		})
	}
}

func TestDSHHomeLauncherFailureIsNotMethodEvidence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// A missing version manager is not proof of a missing SDK method.
	bin := t.TempDir()
	var launcher string
	if runtime.GOOS == "windows" {
		launcher = writeClientFile(t, filepath.Join(bin, "dsh.cmd"), "@\"%USERPROFILE%\\.dsh\\core-versions\\example\\dsh.cmd\" %*\r\n")
	} else {
		launcher = writeClientFile(t, filepath.Join(bin, "dsh"), "#!/bin/sh\nexec \"$HOME/.dsh/core-versions/example/dsh\" \"$@\"\n")
	}
	s := newClientSearch(t.TempDir())
	program, err := s.resolveDSHSDK(t.Context(), launcher, false, false, func(string) []desktopClient {
		t.Fatal("launcher failure triggered fallback")
		return nil
	})
	if program != "" || err != errDSHProbe || !strings.Contains(err.Error(), "Desktop") {
		t.Fatal(program, err)
	}
}

func TestDSHProbeLauncherVersionRoots(t *testing.T) {
	user, custom, bin := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", user)
	t.Setenv("USERPROFILE", user)
	t.Setenv("DSH_HOME", custom)
	standard := filepath.Join(user, ".dsh")
	if runtime.GOOS == "windows" {
		if err := os.Symlink(custom, filepath.Join(bin, "link")); err != nil {
			t.Skip("directory symlinks unavailable", err)
		}
	}
	for _, home := range []string{standard, custom} {
		writeClientFile(t, filepath.Join(home, "sessions/session"), "private")
		writeClientFile(t, filepath.Join(home, "profiles/sdk/cordis.yml"), "private")
	}
	const isolation = `
  for (const root of [process.env.DSH_HOME, process.env.HOME + '/.dsh']) {
    assert.ok(root.startsWith(process.env.HOME))
    assert.equal(fs.existsSync(root + '/profiles'), false)
    assert.equal(fs.existsSync(root + '/sessions'), false)
  }
`
	launcher := func(t *testing.T, useCustom bool) string {
		t.Helper()
		if runtime.GOOS == "windows" {
			root := "%USERPROFILE%\\.dsh"
			if useCustom {
				root = "%DSH_HOME%"
			}
			return writeClientFile(t, filepath.Join(bin, "dsh.cmd"), "@\""+root+"\\core-versions\\current\\dsh.cmd\" %*\r\n")
		}
		root := "$HOME/.dsh"
		if useCustom {
			root = "$DSH_HOME"
		}
		return writeClientFile(t, filepath.Join(bin, "dsh"), "#!/bin/sh\nexec \""+root+"/core-versions/current/dsh\" \"$@\"\n")
	}
	s := newClientSearch(t.TempDir())
	check := func(t *testing.T, useCustom, supportsWait bool) {
		t.Helper()
		exe := launcher(t, useCustom)
		path, err := s.resolveDSHSDK(t.Context(), exe, true, false)
		if supportsWait {
			if err != nil || path != exe {
				t.Fatalf("expected the selected launcher to support wait, got %q, %v", path, err)
			}
		} else if path != "" || !errors.Is(err, missingDSHMethod("session/wait")) {
			t.Fatalf("expected missing wait from the selected launcher, got %q, %v", path, err)
		}
	}
	customCore := filepath.Join(custom, "core-versions/current")
	standardCore := filepath.Join(standard, "core-versions/current")
	sdkTestClient(t, customCore, isolation)
	t.Run("custom-only", func(t *testing.T) { check(t, true, true) })
	t.Run("custom-with-default", func(t *testing.T) {
		var exe string
		if runtime.GOOS == "windows" {
			exe = writeClientFile(t, filepath.Join(bin, "dsh.cmd"), "@if not defined DSH_HOME set \"DSH_HOME=%USERPROFILE%\\.dsh\"\r\n@\"%DSH_HOME%\\core-versions\\current\\dsh.cmd\" %*\r\n")
		} else {
			exe = writeClientFile(t, filepath.Join(bin, "dsh"), "#!/bin/sh\nexec \"${DSH_HOME:-$HOME/.dsh}/core-versions/current/dsh\" \"$@\"\n")
		}
		path, err := s.resolveDSHSDK(t.Context(), exe, false, false, func(string) []desktopClient {
			t.Fatal("selected a fallback despite a compatible custom DSH_HOME")
			return nil
		})
		if err != nil || path != exe {
			t.Fatal("launcher with an uninstalled default", path, err)
		}
	})
	sdkTestClient(t, standardCore, isolation+missingWait)
	t.Run("custom-modern", func(t *testing.T) { check(t, true, true) })
	t.Run("standard-legacy", func(t *testing.T) { check(t, false, false) })
	sdkTestClient(t, customCore, isolation+missingWait)
	sdkTestClient(t, standardCore, isolation)
	t.Run("custom-legacy", func(t *testing.T) { check(t, true, false) })
	t.Run("standard-modern", func(t *testing.T) { check(t, false, true) })
	exe := launcher(t, true)
	if _, err := ResolveDSHSDK(t.Context(), exe, custom, true, false); err != errDSHProbe {
		t.Fatal("exposed workspace-owned versions", err)
	}
	core, moved := filepath.Dir(customCore), filepath.Join(custom, "moved")
	if err := os.Rename(core, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, core); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveDSHSDK(t.Context(), exe, s.root, true, false); err != errDSHProbe {
		t.Fatal("followed redirected versions", err)
	}
}
