// Package panel connects the desktop workspace registry to SpecRune's bundled
// DSH project panel through its private JSON-lines adapter.
package panel

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	route   = regexp.MustCompile(`^/specrune/[a-z-]+(/[a-z-]+)?$`)
	invalid = errors.New("无效的项目面板请求")
)

// Parse uses the same route syntax as panel/host.mjs. The native confirmation,
// writer lock and host must all see the same destination before a POST runs.
func Parse(method, path string) (*url.URL, error) {
	if (method != "GET" && method != "POST") || len(path) > 131072 || strings.ContainsAny(path, "\r\n\\#") {
		return nil, invalid
	}
	u, err := url.ParseRequestURI(path)
	if err != nil || u.IsAbs() || u.Host != "" || u.RawPath != "" || !route.MatchString(u.Path) {
		return nil, invalid
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, invalid
	}
	target := false
	for k, v := range q {
		if len(v) != 1 || strings.ContainsAny(v[0], "\r\n\x00") {
			return nil, invalid
		}
		switch k {
		case "repo", "dir", "parent":
			if target || strings.TrimSpace(v[0]) != v[0] {
				return nil, invalid
			}
			target = true
		}
	}
	if (u.Path == "/specrune/host" || u.Path == "/specrune/skills") && !validInstall(method, u.Path, q) {
		return nil, errors.New("无效的宿主或技能操作，请重新检查并预览。")
	}
	return u, nil
}

// The legacy panel omits skills and implies project scope for Codex.
// Only the host location varies. Every installation shares user-level skills.
func projectHost(q url.Values) bool {
	return q.Get("pscope") == "1" || (q.Get("host") == "codex" && !q.Has("skills"))
}

func validInstall(method, path string, q url.Values) bool {
	if method != "POST" || !slices.Contains([]string{"codex", "claude", "opencode", "pi"}, q.Get("host")) {
		return false
	}
	only := func(keys ...string) bool {
		for key := range q {
			if !slices.Contains(keys, key) {
				return false
			}
		}
		return true
	}
	install := q.Get("verb") == "install"
	if path == "/specrune/skills" {
		return only("host", "scope", "verb", "dry") && install && q.Get("scope") == "global" &&
			(!q.Has("dry") || q.Get("dry") == "1")
	}
	if !only("host", "verb", "dir", "pscope", "force", "dry", "skills") || (!install && q.Get("verb") != "uninstall") {
		return false
	}
	legacy := !q.Has("skills")
	for _, flag := range []string{"dry", "force", "pscope"} {
		if q.Has(flag) && q.Get(flag) != "1" && !(legacy && q.Get(flag) == "0") {
			return false
		}
	}
	project := projectHost(q)
	if project != q.Has("dir") || (project && q.Get("dir") == "") {
		return false
	}
	if install {
		return q.Get("force") != "1" && (legacy || q.Get("skills") == "global")
	}
	return legacy || q.Get("skills") == "none"
}

// InstallPreview only exempts validated installer dry runs from confirmation
// and writer locks. Other POST routes cannot opt out with a dry flag.
func InstallPreview(u *url.URL) bool {
	return (u.Path == "/specrune/host" || u.Path == "/specrune/skills") && u.Query().Get("dry") == "1"
}

// WritesGlobal includes project installations with shared skills, even when
// launched from unrelated workspaces.
func WritesGlobal(u *url.URL) bool {
	if u.Path == "/specrune/skills" {
		return !InstallPreview(u)
	}
	if u.Path != "/specrune/host" || InstallPreview(u) {
		return false
	}
	q := u.Query()
	return q.Get("verb") == "install" || !projectHost(q)
}

func skillsImpact(host string, install bool) string {
	if !install {
		return "保留项目和全局技能，不安装或移除技能。"
	}
	dirs := "~/.agents/skills"
	if host == "claude" {
		dirs += "、~/.claude/skills"
	}
	return "将在当前用户目录安装全局共享技能（" + dirs + "）。"
}

// Confirmation returns a native prompt for a parsed POST, including the
// actual installation scope. A preview never implies permission to write.
func Confirmation(u *url.URL) (title, message string) {
	if InstallPreview(u) {
		return "", ""
	}
	q := u.Query()
	repo, path, dir := q.Get("repo"), q.Get("path"), q.Get("dir")
	switch u.Path {
	case "/specrune/worktrees/delete":
		return "删除工作树和分支？", "将移除以下工作树及对应的本地分支。Git 会拒绝不安全的删除。\n" + path
	case "/specrune/worktrees/merge":
		return "合并工作树？", fmt.Sprintf("将把 %s 的更改合并到 %s。", path, repo)
	case "/specrune/worktrees/checkout":
		return "切换分支？", fmt.Sprintf("将在 %s 中检出 %s。", repo, q.Get("branch"))
	case "/specrune/project/import":
		if q.Get("step") == "commit" {
			return "导入 Trellis 项目？", "SpecRune 将在以下项目中执行迁移。\n" + dir
		}
	case "/specrune/project/update":
		return "确认覆盖项目模板？", fmt.Sprintf("将在 %s 执行强制更新或降级，并清理与全局相同的项目技能副本。", repo)
	case "/specrune/skills":
		return "安装全局共享技能？", fmt.Sprintf("将为 %s 安装 SpecRune 技能，不改动宿主配置。\n%s", q.Get("host"), skillsImpact(q.Get("host"), true))
	case "/specrune/host":
		install := q.Get("verb") == "install"
		scope, dest := "全局", "将影响当前用户的所有项目。"
		if projectHost(q) {
			scope, dest = "项目", dir
		} else if q.Get("host") == "codex" {
			home := os.Getenv("CODEX_HOME")
			if home == "" {
				home = filepath.Join("~", ".codex")
			}
			dest += fmt.Sprintf("\nHooks 文件 %s\n子代理目录 %s", filepath.Join(home, "hooks.json"), filepath.Join(home, "agents"))
			if install {
				dest += "\n项目中已有相同 Hooks 时可能重复执行。受管的旧版插件市场将自动迁移。安装后请在 Codex /hooks 中核对信任状态。"
			}
		}
		verb := "安装"
		if !install {
			verb = "卸载"
			if q.Get("force") == "1" {
				dest += "\n将强制删除已修改的适配器文件。"
			}
		}
		return verb + scope + "适配器？", fmt.Sprintf("将通过 npx 获取并运行 %s 的 SpecRune 安装器。\n%s\n%s", q.Get("host"), dest, skillsImpact(q.Get("host"), install))
	}
	return "", ""
}
