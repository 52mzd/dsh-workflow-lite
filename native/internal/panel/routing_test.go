package panel

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

func TestReceiptInstallVersion(t *testing.T) {
	local, online := hostkit.ReceiptVersion(), hostkit.Version()
	const install = "/specrune/host?host=pi&verb=install&skills=global"
	for path, version := range map[string]string{
		install + "&source=local":         local,
		install + "&dir=project&pscope=1": local,
		install + "&source=online":        online,
	} {
		u, err := Parse("POST", path+"&version="+version)
		if err != nil {
			t.Fatal(err)
		}
		if _, text := Confirmation(u); !strings.Contains(text, version) {
			t.Fatalf("unversioned confirmation %s", text)
		}
	}
	for _, path := range []string{
		install + "&version=",
		install + "&version=wrong",
		install + "&source=online&version=" + local,
		install + "&version=" + local + "&version=" + online,
		"/specrune/host?host=codex&verb=install&skills=global&version=" + local,
		"/specrune/host?host=opencode&verb=uninstall&skills=none&version=" + local,
	} {
		if _, err := Parse("POST", path); err == nil {
			t.Errorf("invalid version accepted %s", path)
		}
	}
}

func TestParse(t *testing.T) {
	for _, path := range []string{
		"/specrune/tasks?repo=demo", "/specrune/projects",
		"/specrune/hosts?codex=1", "/specrune/hosts?dir=demo&pscope=1&codex=1",
		"/specrune/hosts?host=codex", "/specrune/hosts?host=pi&dir=demo&pscope=1",
		"/specrune/project/register?dir=C%3A%5Cmy%20project",
		"/specrune/spec?repo=%2Fwork&path=.specrune%2Fspec%2Findex.md",
	} {
		if _, err := Parse("GET", path); err != nil {
			t.Errorf("rejected %s: %v", path, err)
		}
	}
	for _, path := range []string{
		"//other", "http://localhost/specrune/projects", "https://invalid", "/specrune/../private",
		"/specrune/host?host=claude&verb=install&skills=global&source=online",
		"/specrune/host?host=claude&verb=uninstall&dir=folder&pscope=1",
		"/specrune/skills?host=claude&verb=install&scope=global",
		"/specrune/%2e%2e/other", "/specrune/tasks%2Fextra", "/specrune/tasks\n",
		"/specrune/worktrees\\delete", "/specrune/ui-state#ignored",
		"/specrune/project/inspect?dir=a&%64ir=b", "/specrune/host?dry=1&dry=0",
		"/specrune/tasks?repo=one&dir=two", "/specrune/tasks?repo=%20one",
		"/specrune/tasks?repo=%0A", "/specrune/task?repo=%", "/specrune/spec?path=" + strings.Repeat("a", 131072),
	} {
		if _, err := Parse("POST", path); err == nil {
			t.Errorf("accepted %.80s", path)
		}
	}
	if _, err := Parse("DELETE", "/specrune/projects"); err == nil {
		t.Error("accepted DELETE")
	}
	for _, query := range []string{
		"host=", "host=dsh", "host=claude", "host=codex&codex=local", "host=pi&host=opencode",
		"host=pi&source=online", "host=opencode&dir=demo", "host=opencode&pscope=1",
		"host=opencode&dir=&pscope=1", "host=codex&dir=&pscope=0", "host=pi&extra=1",
	} {
		if _, err := Parse("GET", "/specrune/hosts?"+query); err == nil {
			t.Errorf("accepted ambiguous host query %q", query)
		}
	}
}

func TestConfirmation(t *testing.T) {
	for path, want := range map[string]string{
		"ui-state":                                            "",
		"host?host=pi&verb=install&dry=1":                     "",
		"host?host=pi&verb=install":                           "安装全局",
		"host?host=codex&verb=uninstall&dir=here":             "卸载项目",
		"host?host=pi&verb=uninstall&force=1":                 "强制删除",
		"host?host=opencode&verb=install&pscope=1&dir=folder": "folder",
		"worktrees/delete?path=tree%201":                      "tree 1",
		"worktrees/merge?repo=here&path=there":                "there",
		"worktrees/checkout?repo=here&branch=bugfix":          "bugfix",
		"project/import?dir=folder&step=preview":              "",
		"project/import?dir=folder&step=commit":               "folder",
		"project/update?repo=folder":                          "folder",
	} {
		u, err := Parse("POST", "/specrune/"+path)
		if err != nil {
			t.Fatal(err)
		}
		title, body := Confirmation(u)
		if (title == "") != (want == "") || !strings.Contains(title+body, want) {
			t.Errorf("%s: %q %q", path, title, body)
		}
	}
}

func TestInstallRoutes(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	const project = "host?host=codex&pscope=1&dir=Other&verb=install"
	const global = "host?host=codex&verb=install"
	const skills = "skills?host=codex&scope=global&verb=install"
	for _, tt := range []struct {
		path   string
		global bool
		want   []string
	}{
		{skills, true, []string{"安装全局共享技能", "codex", "当前用户", "不改动宿主配置"}},
		{project + "&skills=global", true, []string{"安装项目", "Other", "全局共享技能", "~/.agents/skills", "应用内置"}},
		{global + "&skills=global", true, []string{"安装全局", filepath.Join("~", ".codex", "hooks.json"), filepath.Join("~", ".codex", "agents"), "全局共享技能", "旧版插件市场", "Codex /hooks", "信任状态", "重复执行"}},
		{"host?host=codex&verb=uninstall&skills=none&force=1", true, []string{"卸载全局", "hooks.json", "强制删除", "保留项目和全局技能", "specrune-goal", "specrune-desktop-marketplace"}},
		{"host?host=opencode&verb=install&skills=global", true, []string{"安装全局", "~/.agents/skills"}},
		{global + "&skills=global&source=online", true, []string{"安装全局", "npm 官方源", "校验 codex"}},
		{global + "&skills=global&source=local", true, []string{"安装全局", "应用内置的 codex"}},
		{"host?host=opencode&verb=install&dir=Other&pscope=1", true, []string{"安装项目", "Other", "~/.agents/skills"}},
		{"host?host=opencode&verb=install&force=0", true, []string{"安装全局", "全局共享技能"}},
		{"host?host=pi&verb=uninstall&skills=none&pscope=1&dir=Other&force=1", false, []string{"卸载项目", "强制删除", "保留项目和全局技能"}},
		{"host?host=pi&verb=uninstall", true, []string{"卸载全局", "保留项目和全局技能"}},
		{"host?host=codex&verb=install&dir=Other&pscope=0", true, []string{"安装项目", "Other", "全局共享技能"}},
		{"host?host=codex&verb=uninstall&dir=Other", false, []string{"卸载项目", "Other", "保留项目和全局技能"}},
	} {
		path := "/specrune/" + tt.path
		u, err := Parse("POST", path)
		if err != nil || InstallPreview(u) || WritesGlobal(u) != tt.global {
			t.Fatalf("%s: unexpected scope: %v", path, err)
		}
		title, body := Confirmation(u)
		for _, want := range tt.want {
			if !strings.Contains(title+body, want) {
				t.Errorf("%s: missing %q in %s %s", path, want, title, body)
			}
		}
		dry, err := Parse("POST", path+"&dry=1")
		if err != nil || !InstallPreview(dry) || WritesGlobal(dry) {
			t.Fatalf("%s: unexpected preview scope: %v", path, err)
		}
		if title, body := Confirmation(dry); title != "" || body != "" {
			t.Errorf("%s: preview requested confirmation", path)
		}
		if _, err := Parse("GET", path); err == nil {
			t.Errorf("accepted GET %s", path)
		}
	}
}

func TestCodexHomeMatchesConfirmation(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Codex 用户")
	t.Setenv("CODEX_HOME", home)
	t.Setenv("CODEX_THREAD_ID", "live")
	env := environment(t.TempDir(), t.TempDir())
	if !slices.Contains(env, "CODEX_HOME="+home) || slices.Contains(env, "CODEX_THREAD_ID=live") {
		t.Fatal("expected only Codex home, without active session")
	}
	u, err := Parse("POST", "/specrune/host?host=codex&verb=install&skills=global")
	if err != nil {
		t.Fatal(err)
	}
	_, body := Confirmation(u)
	for _, name := range []string{"hooks.json", "agents"} {
		if !strings.Contains(body, filepath.Join(home, name)) {
			t.Fatal(body)
		}
	}
}

func TestRejectInvalidInstallRoutes(t *testing.T) {
	const skills = "skills?host=codex&scope=global&verb=install"
	const host = "host?host=pi&verb=install"
	for _, path := range []string{
		skills + "&source=online", "hosts?source=online", "task?source=online",
		host + "&source=online", host + "&skills=global&source=", host + "&skills=global&source=https://example.test",
		host + "&skills=global&source=online&source=local", host + "&skills=global&dir=Other&pscope=1&source=local",
		"host?host=codex&verb=uninstall&skills=none&source=online",
		skills + "&dir=Other", skills + "&force=1", skills + "&dry=1&%64ry=0", skills + "&dry=0",
		skills + "&scope=project", skills + "&skills=project", skills + "&host=pi",
		"skills?host=dsh&scope=global&verb=install", "skills?host=pi&scope=project&verb=install",
		"skills?host=pi&scope=global&verb=remove", "skills?host=codex&verb=install",
		host + "&skill=global", host + "&skills=migrate", host + "&skills=", host + "&skills=project",
		host + "&skills=none", host + "&force=1", host + "&pscope=1", host + "&dir=Other",
		host + "&dir=Other&pscope=1&skills=project", host + "&dir=Other&pscope=1&skills=none",
		host + "&dir=Other&pscope=1&force=1", host + "&skills=global&force=1",
		host + "&skills=global&dir=Other", host + "&skills=global&pscope=1", host + "&skills=none&force=1",
		host + "&skills=global&skills=none", host + "&skills=none&dry=0", host + "&skills=global&pscope=0",
		"host?host=codex&verb=install", "host?host=codex&verb=install&dir=Other&skills=none",
		"host?host=codex&verb=install&skills=project", "host?host=codex&verb=install&skills=global&dir=",
		"host?host=codex&verb=install&skills=none&pscope=1", "host?host=codex&verb=uninstall&skills=global",
		"host?host=pi&verb=uninstall&skills=global", "host?host=dsh&verb=install&skills=none",
	} {
		if _, err := Parse("POST", "/specrune/"+path); err == nil {
			t.Errorf("accepted %s", path)
		}
	}
}

func TestSearchPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", strings.Join([]string{".", "bin", filepath.Join(dir, ".bin"), dir, dir, ""}, string(os.PathListSeparator)))
	got := filepath.SplitList(SearchPath())
	if len(got) == 0 || got[0] != dir || slices.Contains(got[1:], dir) {
		t.Fatal(got)
	}
	for _, d := range got {
		if !filepath.IsAbs(d) || filepath.Base(d) == ".bin" {
			t.Fatalf("untrusted lookup in %s", d)
		}
	}
}
