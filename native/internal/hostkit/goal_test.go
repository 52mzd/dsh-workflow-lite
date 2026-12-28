package hostkit

import (
	"archive/tar"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGoalDriverOffline(t *testing.T) {
	ctx := t.Context()
	s := New(t.TempDir(), t.TempDir())
	s.client.Transport = fetchFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected download")
		return nil, nil
	})
	reject := func(host, reason string) {
		t.Helper()
		script, cli, err := s.GoalDriver(ctx, host)
		if err == nil || cli != "" || script != "" || !strings.Contains(err.Error(), reason) ||
			strings.Contains(err.Error(), s.bundle) || strings.Contains(err.Error(), s.receipts.cache) {
			t.Fatalf("expected safe %q diagnostic for %q, got %q %q %v", reason, host, script, cli, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := s.GoalDriver(canceled, "dsh"); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation", err)
	}
	if runtime.GOOS == "windows" {
		reject("pi", "Windows")
		return
	}
	reject("dsh", "增强包")
	reject("../pi", "宿主")
	reject("dsh-host", "宿主")
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(s.bundle, "receipt-version"), []byte(ReceiptVersion()))
	s.receipts.lock = &packageLock{Packages: map[string]string{}}
	for name, entry := range map[string]string{
		"specrune-" + target(): "bin/specrune",
		"specrune":             "lib/goal-runner.mjs",
		"specrune-dsh-host":    "bin/specrune-dsh-goal.mjs",
		"specrune-codex":       "bin/specrune-codex-goal.mjs",
		"specrune-pi":          "bin/specrune-pi-goal.mjs",
		"specrune-opencode":    "bin/specrune-opencode-goal.mjs",
	} {
		payload := fixture(t, entry, tar.TypeReg)
		s.receipts.lock.Packages[name] = integrity(payload)
		write(filepath.Join(s.receipts.bundle, name+".tgz"), payload)
	}
	// Even an unrelated broken archive must stop selection before extraction.
	codex := filepath.Join(s.receipts.bundle, "specrune-codex.tgz")
	write(codex, []byte("corrupt"))
	reject("dsh", "校验失败")
	if _, err := os.Stat(s.receipts.cache); !os.IsNotExist(err) {
		t.Fatal("prepared an incomplete release", err)
	}
	write(codex, fixture(t, "bin/specrune-codex-goal.mjs", tar.TypeReg))
	script, cli, err := s.GoalDriver(ctx, "dsh")
	if err != nil || cli != cliPath(filepath.Join(s.receipts.cache, "specrune-"+target())) {
		t.Fatal("wrong CLI", cli, err)
	}
	modules := filepath.Join(s.receipts.cache, "goal", "node_modules")
	driver := filepath.Join(modules, "specrune-dsh-host")
	if script != filepath.Join(driver, "bin", "specrune-dsh-goal.mjs") {
		t.Fatal("wrong driver path", script)
	}
	if _, err := os.Stat(filepath.Join(driver, "specrune-install.json")); !os.IsNotExist(err) {
		t.Fatal("created bridge state", err)
	}
	// No bundled runner in the Pi fixture. The development fallback is unsafe.
	reject("pi", "运行库")
	for _, dir := range []string{filepath.Dir(modules), modules, driver, filepath.Join(driver, "bin")} {
		if err := os.Rename(dir, dir+"-old"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(dir+"-old", dir); err != nil {
			t.Fatal(err)
		}
		reject("dsh", "缓存")
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(dir+"-old", dir); err != nil {
			t.Fatal(err)
		}
	}
	shadow := filepath.Join(driver, "bin", "node_modules", "specrune", "lib", "goal-runner.mjs")
	write(shadow, []byte("123"))
	reject("dsh", "缓存")
	if err := os.Remove(shadow); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GoalDriver(ctx, "dsh"); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(modules, "specrune", "lib", "goal-runner.mjs"), []byte("321"))
	reject("dsh", "缓存")
	if err := os.Remove(codex); err != nil {
		t.Fatal(err)
	}
	reject("dsh", "缺失")
}

func TestPackagedGoalDrivers(t *testing.T) {
	panel := os.Getenv("WL_TEST_ENHANCED_PANEL")
	if panel == "" || runtime.GOOS == "windows" {
		t.Skip("requires the staged enhanced panel with Goal drivers")
	}
	ctx := t.Context()
	data := filepath.Join(t.TempDir(), "本地 A & B")
	s := New(panel, data)
	task, err := s.TaskCLI(ctx)
	if err != nil || !filepath.IsAbs(task) {
		t.Fatal("missing enhanced CLI", err)
	}
	for _, host := range []string{"dsh", "codex", "pi", "opencode"} {
		t.Run(host, func(t *testing.T) {
			script, cli, err := s.GoalDriver(ctx, host)
			if err != nil || cli != task || !filepath.IsAbs(script) || filepath.Base(script) != "specrune-"+host+"-goal.mjs" {
				t.Fatal(script, cli, err)
			}
			if again, _, err := New(panel, data).GoalDriver(ctx, host); err != nil || again != script {
				t.Fatal("cannot verify existing cache", again, err)
			}
			if err := os.WriteFile(script, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			if script, cli, err := s.GoalDriver(ctx, host); err == nil || script != "" || cli != "" {
				t.Fatal("accepted modified entry", script, cli, err)
			}
		})
	}
	// The private, now damaged drivers are not installed host packages.
	if kit, err := s.Prepare(ctx, "local", "pi", "opencode"); err != nil || kit.CLI != task {
		t.Fatal("driver cache affected installation", kit, err)
	}
}
