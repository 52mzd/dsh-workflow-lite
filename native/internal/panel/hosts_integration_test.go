//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package panel

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

// Exercise the packaged launcher itself, without DSH or a global pnpm. On
// Windows the launcher must preserve UTF-8 paths containing spaces and "&".
func TestDesktopBundledPnpm(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../.studio/panel/host.mjs")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	s := New(node, script, filepath.Join(home, "试用 A & B"))
	defer s.Close()
	dir, env, err := s.DSHManager(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	launcher := "pnpm"
	if runtime.GOOS == "windows" {
		launcher += ".exe"
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(dir, launcher), "--version")
	cmd.Dir = home
	cmd.Env = append(env, "PATH="+home, "HOME="+home, "USERPROFILE="+home, "XDG_CONFIG_HOME="+home,
		"APPDATA="+home, "LOCALAPPDATA="+home, "PNPM_CONFIG_OFFLINE=true", "npm_config_offline=true")
	if runtime.GOOS == "windows" {
		cmd.Env = append(cmd.Env, "SystemRoot="+os.Getenv("SystemRoot"), "NODE_SKIP_PLATFORM_CHECK="+os.Getenv("NODE_SKIP_PLATFORM_CHECK"))
	}
	var pins struct{ PnpmVersion string }
	body, err := os.ReadFile("../hostkit/packages.json")
	if err != nil || json.Unmarshal(body, &pins) != nil || pins.PnpmVersion == "" {
		t.Fatal("failed to load package pins", err)
	}
	if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != pins.PnpmVersion {
		t.Fatalf("private pnpm version %q, error %v", out, err)
	}
}

func installerFixture(t *testing.T) (node, script, dir, home string, receipts bool) {
	t.Helper()
	if app := os.Getenv("WL_TEST_RECEIPT_APP"); app != "" {
		if !filepath.IsAbs(app) {
			t.Fatal("WL_TEST_RECEIPT_APP must be absolute")
		}
		node = filepath.Join(app, "Contents/MacOS/wl-node")
		script = filepath.Join(app, "Contents/Resources/workflow/panel/host.mjs")
	} else {
		var err error
		node, err = exec.LookPath("node")
		if err != nil {
			t.Fatal(err)
		}
		script, err = filepath.Abs("../../.studio/panel/host.mjs")
		if err != nil {
			t.Fatal(err)
		}
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home = filepath.Join(dir, "用户 A")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "DSH_HOME", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, home)
	}
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("PATH", dir)
	t.Setenv("NODE_OPTIONS", "--invalid-test-option")
	_, markerErr := os.Stat(filepath.Join(filepath.Dir(script), "hostkit", "receipt-version"))
	receipts = markerErr == nil
	if os.Getenv("WL_TEST_RECEIPT_APP") != "" && !receipts {
		t.Fatal("requested receipt app has no receipt kit")
	}
	return node, script, dir, home, receipts
}

// Use the actual build and pinned CLI with a fresh home and no npm tools.
// Setting WL_TEST_CODEX also exercises the platform client's plugin commands
// against that isolated CODEX_HOME. Only explicit online test runs use npm.
func TestDesktopInstallFromKit(t *testing.T) {
	node, script, dir, home, receipts := installerFixture(t)
	config := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Join(home, ".codex", "plugins", "cache", "specrune"), 0700); err != nil {
		t.Fatal(err)
	}
	// Some GUI uninstalls leave an inert flag and previously reviewed Hooks.
	// No same-name marketplace, managed plugin source or plugin cache exists.
	const previous = `[plugins."specrune@specrune"]
enabled = false

[plugins."specrune@workflow-lite-local"]
enabled = false

[hooks.state."specrune@workflow-lite-local:hooks/hooks.json:session_start:0:0"]
trusted_hash = "fixture-trust"

[plugins."other@unrelated"]
enabled = false
`
	if err := os.WriteFile(config, []byte(previous), 0600); err != nil {
		t.Fatal(err)
	}
	codex := os.Getenv("WL_TEST_CODEX")
	if codex != "" && !filepath.IsAbs(codex) {
		t.Fatal("WL_TEST_CODEX must be absolute")
	}
	source := "local"
	if os.Getenv("WL_TEST_ONLINE") == "1" {
		source = "online"
	}
	s := New(node, script, filepath.Join(dir, "App Data"))
	defer s.Close()
	type row struct {
		Host, Scope, Error, HookPlugin, LocalVersion   string
		InstalledVersion, PluginVersion, OnlineVersion string
		Installed, Manageable, Incomplete              bool
		ReceiptKit, ReceiptInstalled                   bool
	}
	call := func(t *testing.T, method, path string) json.RawMessage {
		t.Helper()
		reply, err := s.Request(t.Context(), Request{Method: method, Path: "/specrune/" + path, Codex: codex})
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return reply.Result
	}
	check := func(t *testing.T, want string) {
		t.Helper()
		var status struct{ Hosts []row }
		raw := call(t, "GET", "hosts?codex=1")
		if json.Unmarshal(raw, &status) != nil || len(status.Hosts) != 3 {
			t.Fatalf("host list: %s", raw)
		}
		for _, h := range status.Hosts {
			if !validHost(h.Host) || h.Scope != "global" || !h.Manageable || h.Error != "" || h.Installed != (h.Host == want) || h.LocalVersion == "" {
				t.Fatalf("want only %q: %s", want, raw)
			}
			if h.Host == "codex" && h.Installed && h.HookPlugin != "ready" {
				t.Fatalf("bad plugin %s", raw)
			}
			installed := h.LocalVersion
			if h.Host != "codex" {
				if source == "online" {
					installed = hostkit.Version()
				}
				if h.ReceiptKit != receipts || h.OnlineVersion != hostkit.Version() ||
					(h.LocalVersion == hostkit.ReceiptVersion()) != receipts ||
					h.ReceiptInstalled != (receipts && h.Installed && source == "local") {
					t.Fatalf("misreported receipt kit or installation %s", raw)
				}
			} else if h.LocalVersion != hostkit.Version() || h.ReceiptKit {
				t.Fatalf("Codex release changed %s", raw)
			}
			if h.Installed && h.InstalledVersion != installed || !h.Installed && h.InstalledVersion != "" {
				t.Fatalf("wrong manifest version %s", raw)
			}
			if (h.Host == "codex" && h.Installed) != (h.PluginVersion != "") {
				t.Fatalf("wrong native plugin version %s", raw)
			}
		}
	}
	post := func(t *testing.T, path string) {
		t.Helper()
		var result struct{ OK bool }
		raw := call(t, "POST", path)
		if json.Unmarshal(raw, &result) != nil || !result.OK {
			t.Fatalf("%s failed: %s", path, raw)
		}
	}
	// These names also appear in old SpecRune releases. A matching name
	// doesn't prove this installation owns the user's directory or values.
	settings := map[string]string{
		".claude/settings.json":   `{"model":"keep"}`,
		".pi/agent/settings.json": `{"prompts":["./prompts","./keep"],"extensions":["./foreign"]}`,
	}
	for rel, data := range settings {
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	assertSettings := func(t *testing.T) {
		t.Helper()
		for rel, data := range settings {
			var want, got any
			b, err := os.ReadFile(filepath.Join(home, rel))
			if err != nil || json.Unmarshal(b, &got) != nil || json.Unmarshal([]byte(data), &want) != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("%s changed after uninstall: %s (%v)", rel, b, err)
			}
		}
	}
	check(t, "")
	project := filepath.Join(dir, "工作区 A")
	if err := os.MkdirAll(filepath.Join(project, ".specrune"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"codex", "opencode", "pi"} {
		t.Run("inspect_"+host, func(t *testing.T) {
			req := Request{Method: "GET", Path: "/specrune/hosts?host=" + host + "&pscope=1&dir=" + url.QueryEscape(project), Active: project, Roots: []string{project}}
			reply, err := s.Request(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			var status struct{ Hosts []row }
			if json.Unmarshal(reply.Result, &status) != nil || len(status.Hosts) != 2 || status.Hosts[0].Scope != "project" || status.Hosts[1].Scope != "global" {
				t.Fatalf("scoped result: %s", reply.Result)
			}
			for _, h := range status.Hosts {
				if h.Host != host || h.Installed || h.Error != "" || h.InstalledVersion != "" || h.LocalVersion == "" {
					t.Fatalf("unexpected row %s", reply.Result)
				}
			}
		})
	}
	for _, host := range []string{"codex", "opencode", "pi"} {
		t.Run(host, func(t *testing.T) {
			path := "host?host=" + host
			install := path + "&verb=install&skills=global&source=" + source
			if host != "codex" {
				version := hostkit.Version()
				if source == "local" && receipts {
					version = hostkit.ReceiptVersion()
				}
				install += "&version=" + version
			}
			remove := path + "&verb=uninstall&skills=none"
			if host == "codex" && codex == "" {
				raw := call(t, "POST", install+"&dry=1")
				if !strings.Contains(string(raw), "Codex CLI") && !strings.Contains(string(raw), `"ok":true`) {
					t.Fatalf("Codex preview: %s", raw)
				}
				return
			}
			post(t, install+"&dry=1")
			if host == "codex" {
				if b, err := os.ReadFile(config); err != nil || string(b) != previous {
					t.Fatal("preview changed Codex settings", err)
				}
			}
			check(t, "")
			post(t, install)
			check(t, host)
			post(t, install)
			check(t, host)
			if host == "codex" {
				if _, err := os.Stat(filepath.Join(home, ".codex", "hooks.json")); !os.IsNotExist(err) {
					t.Fatal("duplicated plugin Hooks")
				}
			}
			post(t, remove+"&dry=1")
			check(t, host)
			post(t, remove)
			check(t, "")
			assertSettings(t)
			post(t, install)
			check(t, host)
			post(t, remove)
			check(t, "")
			assertSettings(t)
			if host == "codex" {
				if b, err := os.ReadFile(config); err != nil || !bytes.Contains(b, []byte("fixture-trust")) || !bytes.Contains(b, []byte("other@unrelated")) {
					t.Fatal("lost previous Codex settings", err)
				}
			}
			if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "specrune-review", "SKILL.md")); err != nil {
				t.Fatal("missing shared skills after removal", err)
			}
			if source != "local" {
				return
			}
			entry := filepath.Join(home, map[string]string{
				"codex":    ".codex/agents/specrune-check.toml",
				"opencode": ".config/opencode/plugins/specrune.ts",
				"pi":       ".pi/agent/extensions/specrune/index.ts",
			}[host])
			post(t, install)
			if err := os.Remove(entry); err != nil {
				t.Fatal(err)
			}
			var status struct{ Hosts []row }
			raw := call(t, "GET", "hosts?host="+host)
			if json.Unmarshal(raw, &status) != nil || len(status.Hosts) != 1 || status.Hosts[0].Error != "" || !status.Hosts[0].Installed || !status.Hosts[0].Incomplete || status.Hosts[0].ReceiptInstalled {
				t.Fatalf("missing entry reported healthy: %s", raw)
			}
			post(t, install+"&dry=1")
			// User edits after preview must survive both application and
			// normal removal, then block a misleading successful reinstall.
			const edited = "user-owned entry"
			if err := os.WriteFile(entry, []byte(edited), 0600); err != nil {
				t.Fatal(err)
			}
			reject := func(query string) {
				t.Helper()
				var result struct {
					OK         bool
					Err, Error string
				}
				raw := call(t, "POST", query)
				if json.Unmarshal(raw, &result) != nil || result.OK || result.Err+result.Error == "" {
					t.Fatalf("expected a conflict: %s", raw)
				}
				if b, err := os.ReadFile(entry); err != nil || string(b) != edited {
					t.Fatal("changed local edit", err)
				}
			}
			reject(install)
			post(t, remove)
			reject(install + "&dry=1")
			if err := os.Remove(entry); err != nil {
				t.Fatal(err)
			}
			check(t, "")
			assertSettings(t)
		})
	}
	post(t, "skills?host=codex&verb=install&scope=global&dry=1")
	post(t, "skills?host=codex&verb=install&scope=global")
	if source == "local" {
		testProjectRemoval(t, s, project, codex)
		for _, host := range []string{"opencode", "pi", "codex"} {
			if host != "codex" {
				t.Run("global_guard_"+host, func(t *testing.T) { testHostOwnership(t, s, host, home, "", codex) })
			}
			t.Run("project_guard_"+host, func(t *testing.T) { testHostOwnership(t, s, host, home, project, codex) })
		}
	}
}

// Switch only the packaged archives. The private home, cache and panel
// remain the same across the upgrade and the attempted downgrade.
func TestDesktopReceiptUpgrade(t *testing.T) {
	node, script, dir, home, receipts := installerFixture(t)
	if !receipts {
		t.Skip("stage the optional receipt packages to exercise upgrades")
	}
	published := filepath.Join(dir, "published")
	if err := os.MkdirAll(filepath.Join(published, "hostkit"), 0700); err != nil {
		t.Fatal(err)
	}
	arch := strings.ReplaceAll(runtime.GOARCH, "amd64", "x64")
	for _, name := range []string{"pi", "opencode", runtime.GOOS + "-" + arch} {
		rel := filepath.Join("hostkit", "specrune-"+name+".tgz")
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(script), rel))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(published, rel), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := New(node, script, filepath.Join(dir, "private-cli"))
	defer s.Close()
	current, old := s.tools, hostkit.New(published, s.data)
	for _, host := range []string{"pi", "opencode"} {
		t.Run(host, func(t *testing.T) {
			base := "/specrune/host?host=" + host
			install := base + "&verb=install&skills=global&source=local&version="
			post := func(path string, success bool) {
				t.Helper()
				r, err := s.Request(t.Context(), Request{Method: "POST", Path: path})
				var result struct{ OK bool }
				if err != nil || json.Unmarshal(r.Result, &result) != nil || result.OK != success || bytes.Contains(r.Result, []byte("private-cli")) {
					t.Fatalf("unexpected install result %s: %s (%v)", path, r.Result, err)
				}
			}
			check := func(version string) {
				t.Helper()
				r, err := s.Request(t.Context(), Request{Method: "GET", Path: "/specrune/hosts?host=" + host})
				var result struct {
					Hosts []struct {
						InstalledVersion                        string
						Installed, Incomplete, ReceiptInstalled bool
					}
				}
				if err != nil || json.Unmarshal(r.Result, &result) != nil || len(result.Hosts) != 1 {
					t.Fatalf("unexpected status %s (%v)", r.Result, err)
				}
				row := result.Hosts[0]
				if !row.Installed || row.Incomplete || row.InstalledVersion != version || row.ReceiptInstalled != (version == hostkit.ReceiptVersion()) {
					t.Fatalf("incorrect source after change %s", r.Result)
				}
			}
			s.tools = old
			post(install+hostkit.Version(), true)
			s.tools = current
			check(hostkit.Version())
			next := install + hostkit.ReceiptVersion()
			if host == "pi" {
				// Published prompt sources lacked the prefix, but the installer
				// always registered the prefixed names. An alias isn't owned.
				manifest := filepath.Join(home, ".pi/agent/specrune-install.json")
				raw, err := os.ReadFile(manifest)
				if err != nil || !bytes.Contains(raw, []byte("prompts/specrune-start.md")) {
					t.Fatal("missing published Pi prompt registration", err)
				}
				alias := bytes.Replace(raw, []byte("prompts/specrune-start.md"), []byte("prompts/start.md"), 1)
				if err := os.WriteFile(manifest, alias, 0600); err != nil {
					t.Fatal(err)
				}
				post(next+"&dry=1", false)
				if err := os.WriteFile(manifest, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			post(next+"&dry=1", true)
			s.tools = old
			if _, err := s.Request(t.Context(), Request{Method: "POST", Path: next}); err == nil || !strings.Contains(err.Error(), "版本") {
				t.Fatal("changed resources accepted after preview", err)
			}
			s.tools = current
			file := filepath.Join(home, ".pi/agent/settings.json")
			config := `{"packages":[{"source":"npm:specrune-pi@0.18.0"}]}`
			if host == "opencode" {
				file = filepath.Join(home, ".config/opencode/opencode.jsonc")
				config = `{/* custom */ "plugin":[["file:///other/specrune-opencode",{}],]}`
			}
			if err := os.WriteFile(file, []byte(config), 0600); err != nil {
				t.Fatal(err)
			}
			post(next, false)
			if got, err := os.ReadFile(file); err != nil || string(got) != config {
				t.Fatal("external registration changed", err)
			}
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			check(hostkit.Version())
			post(next, true)
			check(hostkit.ReceiptVersion())
			s.tools = old
			post(install+hostkit.Version(), false)
			s.tools = current
			check(hostkit.ReceiptVersion())
			post(base+"&verb=uninstall&skills=none", true)
		})
	}
}

// Use the installer's own files, not approximations of the current templates.
// A matching template alone must never become a new ownership record.
func testHostOwnership(t *testing.T, s *Service, host, home, project, codex string) {
	query := "?host=" + host
	root := filepath.Join(home, map[string]string{"opencode": ".config/opencode", "pi": ".pi/agent"}[host])
	manifest := filepath.Join(root, "specrune-install.json")
	req := Request{Codex: codex}
	if project != "" {
		root = filepath.Join(project, "."+host)
		manifest = filepath.Join(project, ".specrune/.state/plugins", host+".json")
		query += "&pscope=1&dir=" + url.QueryEscape(project)
		req.Active, req.Roots = project, []string{project}
	}
	const install, remove = "&verb=install&skills=global", "&verb=uninstall&skills=none"
	request := func(t *testing.T, action string) json.RawMessage {
		t.Helper()
		req.Method, req.Path = "POST", "/specrune/host"+query+action
		if action == "" {
			req.Method, req.Path = "GET", "/specrune/hosts"+query
		}
		reply, err := s.Request(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		return reply.Result
	}
	change := func(t *testing.T, action, conflict string) {
		t.Helper()
		var result struct {
			OK  bool
			Err string
		}
		raw := request(t, action)
		if json.Unmarshal(raw, &result) != nil || result.OK != (conflict == "") ||
			(conflict != "" && (!strings.Contains(result.Err, conflict) || !strings.Contains(result.Err, "请"))) {
			t.Fatalf("%s expected conflict %q: %s", action, conflict, raw)
		}
	}
	checkStatus := func(t *testing.T, incomplete bool) {
		t.Helper()
		var result struct {
			Hosts []struct {
				Installed, Manageable, Incomplete bool
				Error, InstalledVersion           string
			}
		}
		raw := request(t, "")
		if json.Unmarshal(raw, &result) != nil || len(result.Hosts) == 0 {
			t.Fatalf("invalid host status: %s", raw)
		}
		row := result.Hosts[0]
		if !row.Installed || !row.Manageable || row.Incomplete != incomplete || row.Error != "" || row.InstalledVersion == "" {
			t.Fatalf("registered host must stay removable with incomplete=%t: %s", incomplete, raw)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	edit := func(t *testing.T, path string, update func(map[string]any)) {
		t.Helper()
		var doc map[string]any
		if err := json.Unmarshal(read(path), &doc); err != nil {
			t.Fatal(err)
		}
		update(doc)
		data, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		write(path, data)
	}
	blocked := func(t *testing.T, file, conflict string) {
		t.Helper()
		before := read(file)
		record, err := os.ReadFile(manifest)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		for _, action := range []string{install + "&dry=1", remove + "&dry=1", remove, remove + "&force=1", install} {
			change(t, action, conflict)
			if !bytes.Equal(before, read(file)) {
				t.Fatalf("%s changed %s", action, file)
			}
			after, err := os.ReadFile(manifest)
			if (record == nil && !os.IsNotExist(err)) || (record != nil && (err != nil || !bytes.Equal(record, after))) {
				t.Fatalf("%s changed manifest for %s", action, file)
			}
		}
	}
	hooks := filepath.Join(root, "hooks.json")
	if host == "codex" {
		for _, command := range []string{"specrune codex-hook", "/other/specrune codex-hook"} {
			t.Run("manual_hook", func(t *testing.T) {
				if _, err := os.Stat(hooks); os.IsNotExist(err) {
					defer os.Remove(hooks)
				} else {
					defer write(hooks, read(hooks))
				}
				write(hooks, []byte(fmt.Sprintf(`{"model":"keep","hooks":{"SessionStart":[{"matcher":"resume","hooks":[{"type":"command","command":%q,"timeout":91}]}]}}`, command)))
				blocked(t, hooks, filepath.Base(hooks))
				raw := request(t, "")
				var result struct{ Hosts []struct{ Error string } }
				if json.Unmarshal(raw, &result) != nil || len(result.Hosts) == 0 || !strings.Contains(result.Hosts[0].Error, filepath.Base(hooks)) {
					t.Fatalf("manual Hook reported as healthy: %s", raw)
				}
			})
		}
	}
	change(t, install, "")
	checkStatus(t, false)
	if host == "codex" {
		t.Run("missing_hook", func(t *testing.T) {
			defer write(hooks, read(hooks))
			if err := os.Remove(hooks); err != nil {
				t.Fatal(err)
			}
			checkStatus(t, true)
		})
		t.Run("partial_hook", func(t *testing.T) {
			defer write(hooks, read(hooks))
			edit(t, hooks, func(doc map[string]any) {
				delete(doc["hooks"].(map[string]any), "UserPromptSubmit")
			})
			checkStatus(t, true)
		})
	}
	var state struct {
		Version, CLIPath string
		Files            []struct{ Path string }
	}
	original := read(manifest)
	if json.Unmarshal(original, &state) != nil || len(state.Files) == 0 {
		t.Fatal("expected registered templates")
	}
	entry := filepath.Join(root, state.Files[0].Path)
	t.Run("missing_all_files", func(t *testing.T) {
		if host == "codex" {
			defer write(hooks, read(hooks))
			if err := os.Remove(hooks); err != nil {
				t.Fatal(err)
			}
		}
		for _, file := range state.Files {
			path := filepath.Join(root, file.Path)
			defer write(path, read(path))
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		checkStatus(t, true)
		change(t, remove+"&dry=1", "")
	})
	if host == "codex" {
		t.Run("edited_hook", func(t *testing.T) {
			before, agent := read(hooks), read(entry)
			defer write(hooks, before)
			edited := bytes.Replace(before, []byte(`"timeout": 30`), []byte(`"timeout": 91`), 1)
			if bytes.Equal(edited, before) {
				t.Fatal("missing original host hook")
			}
			write(hooks, edited)
			blocked(t, hooks, filepath.Base(hooks))
			if !bytes.Equal(agent, read(entry)) {
				t.Fatal("changed agent before detecting conflicting Hook")
			}
		})
		for _, mode := range []string{"other_event", "duplicate", "matcher", "other_cli"} {
			t.Run(mode, func(t *testing.T) {
				defer write(hooks, read(hooks))
				edit(t, hooks, func(doc map[string]any) {
					events := doc["hooks"].(map[string]any)
					groups := events["SessionStart"].([]any)
					group := groups[0].(map[string]any)
					switch mode {
					case "other_event":
						events["Stop"] = groups
					case "duplicate":
						events["SessionStart"] = append(groups, group)
					case "matcher":
						group["matcher"] = "resume"
					case "other_cli":
						group["hooks"].([]any)[0].(map[string]any)["command"] = "/other/specrune codex-hook"
					}
				})
				blocked(t, hooks, "hooks.json")
			})
		}
	}
	if host == "opencode" || host == "pi" {
		if state.Version == hostkit.ReceiptVersion() {
			cli, err := s.tools.ReceiptCLI(t.Context())
			if err != nil || cli != state.CLIPath || !filepath.IsAbs(cli) {
				t.Fatal("unexpected installed CLI", err)
			}
			injected := bytes.Contains(read(entry), []byte(strings.ReplaceAll(cli, `\`, `\\`)))
			if injected != (project == "") || bytes.Contains(read(entry), []byte("__SPECRUNE_BUNDLED_BIN__")) != (project != "") {
				t.Fatal("incorrect CLI injection or private path in project adapter")
			}
		}
		t.Run("other_source", func(t *testing.T) {
			defer write(manifest, original)
			edit(t, manifest, func(doc map[string]any) { doc["cliPath"] = filepath.Join(home, "other", "specrune") })
			blocked(t, entry, "其他来源")
		})
		t.Run("missing_registration", func(t *testing.T) {
			defer write(manifest, original)
			if !strings.HasSuffix(entry, ".ts") {
				t.Fatal("expected plugin entry before agents")
			}
			edit(t, manifest, func(doc map[string]any) { doc["files"] = doc["files"].([]any)[1:] })
			blocked(t, entry, filepath.Base(manifest))
			t.Run("present", func(t *testing.T) { checkStatus(t, true) })
			defer write(entry, read(entry))
			if err := os.Remove(entry); err != nil {
				t.Fatal(err)
			}
			checkStatus(t, true)
			change(t, remove+"&dry=1", "")
		})
	}
	t.Run("lost_manifest", func(t *testing.T) {
		defer write(manifest, original)
		if err := os.Remove(manifest); err != nil {
			t.Fatal(err)
		}
		blocked(t, entry, filepath.Base(manifest))
	})
	if host == "codex" {
		edit(t, hooks, func(doc map[string]any) {
			group := doc["hooks"].(map[string]any)["SessionStart"].([]any)[0].(map[string]any)
			group["hooks"] = append(group["hooks"].([]any), map[string]any{"type": "command", "command": "neighbor"})
		})
		change(t, install, "")
	}
	change(t, remove, "")
	if host == "codex" {
		if raw := read(hooks); !bytes.Contains(raw, []byte("neighbor")) || bytes.Contains(raw, []byte("codex-hook")) {
			t.Fatalf("incorrect cleanup of mixed Hook group: %s", raw)
		}
	}
	if project != "" && host == "opencode" {
		// A pre-plugin project has a v2 hash record instead of a host manifest.
		legacy := filepath.Join(project, ".specrune/.template-hashes.json")
		old := []byte("previous template\n")
		write(entry, old)
		write(legacy, []byte(fmt.Sprintf(`{"__version":2,"hashes":{".opencode/%s":"%x"}}`, state.Files[0].Path, sha256.Sum256(old))))
		change(t, install, "")
		if bytes.Equal(old, read(entry)) {
			t.Fatal("verified legacy template was not upgraded")
		}
		change(t, remove, "")
	}
}

// The project Codex installer shares a directory with other tools.
func testProjectRemoval(t *testing.T, s *Service, project, codex string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(project, ".specrune", "workflow.md"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Run("project_codex", func(t *testing.T) {
		root := filepath.Join(project, ".codex")
		sentinel := filepath.Join(root, "specrune", "keep.txt")
		if err := os.MkdirAll(filepath.Dir(sentinel), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sentinel, []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		config := filepath.Join(root, "hooks.json")
		previous := `{"model":"keep","hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"other"}]}],"SubagentStart":[{"matcher":"^specrune_(implement|check|research)$","hooks":[{"type":"command","command":"third-party"}]}]}}`
		if err := os.WriteFile(config, []byte(previous), 0600); err != nil {
			t.Fatal(err)
		}
		path := "/specrune/host?host=codex&pscope=1&dir=" + url.QueryEscape(project)
		for _, step := range []string{"install&skills=global&dry=1", "install&skills=global", "install&skills=global", "uninstall&skills=none&dry=1", "uninstall&skills=none"} {
			reply, err := s.Request(t.Context(), Request{Method: "POST", Path: path + "&verb=" + step, Active: project, Roots: []string{project}, Codex: codex})
			if err != nil {
				t.Fatal(err)
			}
			var result struct{ OK bool }
			if json.Unmarshal(reply.Result, &result) != nil || !result.OK {
				t.Fatalf("%s: %s", step, reply.Result)
			}
		}
		if b, err := os.ReadFile(sentinel); err != nil || string(b) != "keep" {
			t.Fatal("lost unrelated project files", err)
		}
		b, err := os.ReadFile(config)
		var want, got map[string]any
		if err != nil || json.Unmarshal(b, &got) != nil || json.Unmarshal([]byte(previous), &want) != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("failed to remove only installer-owned settings", string(b), err)
		}
	})
}
