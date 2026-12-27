//go:build upstream && darwin && !ios

package webstudio

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/panel"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner/testclient"
)

// Each client has its own loopback queue and session. The application data,
// installed adapters and selected worktree are shared within one test only.
type receiptClient struct {
	host, exe, ref, key string
	root, cli, entry    string
	node, panel, data   string
	model               *testclient.Model
	reader              *receipts.Reader
}

func receiptClients(t *testing.T, ctx context.Context, hosts ...string) []receiptClient {
	t.Helper()
	input := func(name string) string {
		t.Helper()
		path := os.Getenv(name)
		if path == "" {
			t.Skipf("set %s to an absolute path for packaged client tests", name)
		}
		if !filepath.IsAbs(path) {
			t.Fatalf("%s must be absolute", name)
		}
		return path
	}
	contents := filepath.Join(input("WL_TEST_RECEIPT_APP"), "Contents")
	assets := filepath.Join(contents, "Resources", "workflow")
	node := filepath.Join(contents, "MacOS", "wl-node")
	dir := filepath.Join(assets, "panel")
	clients := make([]receiptClient, len(hosts))
	for i, host := range hosts {
		clients[i] = receiptClient{host: host, exe: input("WL_TEST_" + strings.ToUpper(host)), node: node, panel: dir}
	}

	base := receiptHome(t)
	root, data := filepath.Join(base, "repo"), filepath.Join(base, "studio")
	kit, err := hostkit.New(dir, data).Prepare(ctx, "local", hosts...)
	if err != nil {
		t.Fatal(err)
	}
	if kit.Version != hostkit.ReceiptVersion() {
		t.Fatal("WL_TEST_RECEIPT_APP must contain the locked receipt packages")
	}
	if err := os.Symlink(node, filepath.Join(base, "node")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(kit.CLI)+":"+base+":/usr/bin:/bin:/usr/sbin:/sbin")
	t.Setenv("SPECRUNE_BIN", kit.CLI)
	s := panel.New(node, filepath.Join(dir, "host.mjs"), data)
	defer s.Close()
	reader := localReceipts(paths{ui: filepath.Join(assets, "ui"), data: data})
	t.Cleanup(reader.Close)
	for i := range clients {
		c := &clients[i]
		c.root, c.data, c.cli, c.reader = root, data, kit.CLI, reader
		c.entry = filepath.Join(kit.Packages[c.host], "bin", "specrune-"+c.host+"-goal.mjs")
		installReceiptClient(t, ctx, s, c.host, kit.Version)
		c.model = testclient.New(t)
		c.model.Configure(t, c.host)
	}
	prepareReceiptProject(t, ctx, clients)
	return clients
}

// Match the global adapter targets after dropping inherited profiles and
// credentials. The only configured model lives on the local loopback.
func receiptHome(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(isolateExternal(t))
	if err != nil {
		t.Fatal(err)
	}
	home := os.Getenv("HOME")
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, ".pi", "agent"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("OPENCODE_DISABLE_AUTO_SHARE", "true")
	t.Setenv("OPENCODE_DISABLE_DEFAULT_PLUGINS", "true")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("npm_config_offline", "true")
	t.Setenv("SPECRUNE_NO_UPDATE", "1")
	t.Setenv("SHELL", "/bin/bash")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "Fixture")
		t.Setenv("GIT_"+role+"_EMAIL", "test@example.org")
	}
	return base
}

// Leave task start to each external client. The prepared branch also works
// for foreground checks which need an existing base and a tracked verifier.
func prepareReceiptProject(t *testing.T, ctx context.Context, clients []receiptClient) {
	t.Helper()
	root := clients[0].root
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	run := func(exe string, args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %s: %v", filepath.Base(exe), args[0], err)
		}
		return out
	}
	run("git", "init", "-q", "-b", "main")
	bindingFile(t, filepath.Join(root, "check.mjs"), `import fs from "node:fs"; if(fs.readFileSync("result.txt","utf8") !== "OK") {console.error("TestResult expected OK, got NO");process.exit(1)}`)
	run("git", "add", "--", "check.mjs")
	run("git", "commit", "-qm", "fixture")
	run("git", "checkout", "-qb", "fixture")
	run(clients[0].cli, "init", "--developer", "fixture", "--tracker", "local", "--json")
	for i := range clients {
		c := &clients[i]
		version := strings.TrimSpace(string(run(c.exe, "--version")))
		t.Logf("%s %s, local SpecRune %s, loopback model %s", c.host, version, hostkit.ReceiptVersion(), testclient.ModelID)
		raw := run(c.cli, "task", "create", c.host, "--slug", "receipt-"+c.host, "--description", "Write OK",
			"--base-branch", "main", "--no-start", "--json")
		var task struct {
			TaskRef   string
			Activated bool
		}
		if json.Unmarshal(raw, &task) != nil || task.Activated || filepath.Dir(task.TaskRef) != ".specrune/tasks" {
			t.Fatal("expected a new unbound local task")
		}
		c.ref = task.TaskRef
		bindingFile(t, filepath.Join(root, c.ref, "prd.md"), "# Goal\nWrite OK to result.txt.\n")
		run(c.cli, "task", "set-decompose", c.ref, "One file")
		for _, role := range []string{"implement", "check"} {
			run(c.cli, "task", "add-context", c.ref, role, ".specrune/spec/backend/index.md", "Fixture")
		}
	}
}

// Use the same native API for preview and application. An installed row
// proves only provisioning. The real process must still publish receipts.
func installReceiptClient(t *testing.T, ctx context.Context, s *panel.Service, host, version string) {
	t.Helper()
	call := func(method, path string, result any) {
		t.Helper()
		reply, err := s.Request(ctx, panel.Request{Method: method, Path: "/specrune/" + path})
		if err != nil || json.Unmarshal(reply.Result, result) != nil {
			t.Fatalf("%s %s: invalid host response: %v", method, path, err)
		}
	}
	check := func(installed bool) {
		t.Helper()
		var status struct {
			Hosts []struct {
				Host, Scope, Error, LocalVersion, InstalledVersion  string
				Installed, Incomplete, ReceiptKit, ReceiptInstalled bool
			}
		}
		call("GET", "hosts?host="+host, &status)
		if len(status.Hosts) != 1 {
			t.Fatal("missing host status", host)
		}
		row := status.Hosts[0]
		if row.Host != host || row.Scope != "global" || row.Error != "" || !row.ReceiptKit || row.LocalVersion != version ||
			row.Incomplete || row.Installed != installed || row.ReceiptInstalled != installed || installed && row.InstalledVersion != version {
			t.Fatalf("unexpected %s receipt kit or installation, installed=%t, local=%s, manifest=%s", host, row.Installed, row.LocalVersion, row.InstalledVersion)
		}
	}
	install := "host?host=" + host + "&verb=install&skills=global&source=local&version=" + url.QueryEscape(version)
	for _, preview := range []bool{true, false} {
		path := install
		if preview {
			path += "&dry=1"
		}
		var result struct{ OK bool }
		call("POST", path, &result)
		if !result.OK {
			t.Fatalf("%s local install failed, preview=%t", host, preview)
		}
		check(!preview)
	}
}
