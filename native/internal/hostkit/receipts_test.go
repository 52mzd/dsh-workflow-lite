package hostkit

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReceiptKitSelection(t *testing.T) {
	data := t.TempDir()
	s := New(t.TempDir(), data)
	ctx := t.Context()
	published, local := release.Packages, release.Receipts.Packages
	t.Cleanup(func() { release.Packages, release.Receipts.Packages = published, local })
	release.Packages, release.Receipts.Packages = map[string]string{}, map[string]string{}
	write := func(file string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cli := "specrune-" + target()
	bin := "bin/specrune"
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	adapter := fixture(t, "src/install.mjs", tar.TypeReg)
	for _, name := range []string{"specrune-codex", "specrune-pi", "specrune-opencode", cli} {
		payload := adapter
		if name == cli {
			payload = fixture(t, bin, tar.TypeReg)
		}
		release.Packages[name] = integrity(payload)
		write(filepath.Join(s.bundle, name+".tgz"), payload)
	}
	requests := 0
	s.client.Transport = fetchFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Path != "/specrune-pi/-/specrune-pi-"+Version()+".tgz" {
			t.Fatalf("unexpected online adapter %v", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(adapter))}, nil
	})
	old, err := s.Prepare(ctx, "local", "pi")
	if err != nil || old.CLI != CLIPath(data) || old.Version != Version() || old.Published != nil || old.PreviousReceipt != nil {
		t.Fatalf("published-only bundle: %v %v", old, err)
	}
	if task, err := s.TaskCLI(ctx); err != nil || task != "" {
		t.Fatal("published-only bundle should keep external task CLI", task, err)
	}
	if _, err := s.ReceiptCLI(ctx); err == nil {
		t.Fatal("used published CLI for workflow.read")
	}
	marker := filepath.Join(s.bundle, "receipt-version")
	write(marker, []byte(ReceiptVersion()))
	reject := func(reason string) {
		t.Helper()
		if task, err := s.TaskCLI(ctx); task != "" || err == nil || !strings.Contains(err.Error(), reason) || strings.Contains(err.Error(), s.bundle) {
			t.Fatalf("expected safe %q diagnostic, got %q %v", reason, task, err)
		}
		if _, err := s.Prepare(ctx, "local", "pi"); err == nil {
			t.Fatal("invalid receipt bundle fell back to published adapter")
		}
		if _, err := s.ReceiptCLI(ctx); err == nil {
			t.Fatal("invalid receipt bundle yielded a reader")
		}
	}
	reject("缺失")
	entries := map[string]string{"specrune-pi": "src/extension.ts", "specrune-opencode": "src/plugin.ts", cli: bin}
	if runtime.GOOS != "windows" {
		entries["specrune"] = "lib/goal-runner.mjs"
		entries["specrune-codex"] = "bin/specrune-codex-goal.mjs"
		entries["specrune-dsh-host"] = "bin/specrune-dsh-goal.mjs"
	}
	for name, entry := range entries {
		payload := fixture(t, entry, tar.TypeReg)
		release.Receipts.Packages[name] = integrity(payload)
		write(filepath.Join(s.receipts.bundle, name+".tgz"), payload)
	}
	write(marker, []byte("0.18.1-local.16"))
	reject("版本不匹配")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	reject("缺失")
	write(marker, []byte(ReceiptVersion()))
	pin := release.Receipts.Packages[cli]
	delete(release.Receipts.Packages, cli)
	reject("不支持当前平台")
	release.Receipts.Packages[cli] = pin
	for name, entry := range entries {
		file := filepath.Join(s.receipts.bundle, name+".tgz")
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		reject("缺失")
		write(file, []byte("wrong release or platform"))
		reject("校验失败")
		write(file, fixture(t, entry, tar.TypeReg))
	}
	if _, err := os.Stat(s.receipts.cache); !os.IsNotExist(err) {
		t.Fatal("prepared an incomplete release", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.TaskCLI(canceled); !errors.Is(err, context.Canceled) {
		t.Fatal("selected task CLI after cancellation", err)
	}
	task, err := s.TaskCLI(ctx)
	if err != nil || task != cliPath(filepath.Join(s.receipts.cache, cli)) {
		t.Fatal("wrong task CLI", task, err)
	}
	if cached, err := os.ReadDir(s.receipts.cache); err != nil || len(cached) != 1 || cached[0].Name() != cli {
		t.Fatal("task CLI selection installed unrelated tools", cached, err)
	}
	kit, err := s.Prepare(ctx, "local", StandaloneHosts()...)
	if err != nil || kit.Version != ReceiptVersion() || kit.CLI == old.CLI || kit.CLI != task || kit.Published == nil || kit.Published.CLI != old.CLI || kit.Published.Version != old.Version {
		t.Fatalf("combined bundle: %v %v", kit, err)
	}
	prev := filepath.Join(data, "hosts", "0.18.1-local.16-"+target(), cli)
	if kit.PreviousReceipt == nil || kit.PreviousReceipt.Version != "0.18.1-local.16" || kit.PreviousReceipt.CLI != cliPath(prev) {
		t.Fatalf("wrong previous installation identity: %v", kit.PreviousReceipt)
	}
	if _, err := os.Stat(prev); !os.IsNotExist(err) {
		t.Fatal("materialized a previous release", err)
	}
	for _, host := range StandaloneHosts() {
		dir := s.receipts.cache
		if host == "codex" {
			dir = s.cache
		}
		if kit.Packages[host] != filepath.Join(dir, "specrune-"+host) {
			t.Fatalf("incorrect %s adapter root", host)
		}
	}
	if reader, err := s.ReceiptCLI(ctx); err != nil || reader != kit.CLI {
		t.Fatal("reader and adapters use different releases", err)
	}
	if legacy, err := s.PrepareLegacy(ctx, "local", "pi"); err != nil || legacy.CLI != old.CLI || legacy.Packages["pi"] != old.Packages["pi"] {
		t.Fatal("legacy tools were replaced", err)
	}
	file := filepath.Join(s.receipts.bundle, "specrune-opencode.tgz")
	write(file, []byte("broken"))
	reject("校验失败")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	reject("缺失")
	if codex, err := s.Prepare(ctx, "local", "codex"); err != nil || codex.CLI != old.CLI || codex.PreviousReceipt != nil || requests != 0 {
		t.Fatal("unrelated kit affected or implicit download", err)
	}
	if online, err := s.Prepare(ctx, "online", "pi"); err != nil || online.CLI != old.CLI || online.PreviousReceipt != nil || requests != 1 {
		t.Fatal("explicit online must use the published version only", err)
	}
	write(file, fixture(t, "src/plugin.ts", tar.TypeReg))
	// A malformed cache directory used to expose its absolute path to the panel.
	pi := kit.Packages["pi"]
	if err := os.Rename(pi, pi+"-original"); err != nil {
		t.Fatal(err)
	}
	write(pi, []byte("not a directory"))
	if _, err := s.Prepare(ctx, "local", "pi"); err == nil || strings.Contains(err.Error(), data) || !strings.Contains(err.Error(), "缓存") {
		t.Fatal("unsafe cache diagnostic", err)
	}
	write(kit.CLI, []byte("bad"))
	reject("缓存")
	if _, err := s.ReceiptCLI(ctx); err == nil || !strings.Contains(err.Error(), "缓存") {
		t.Fatal("accepted modified private CLI", err)
	}
}
