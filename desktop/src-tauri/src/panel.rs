//! Permissions and lifetime of project operations in the SpecRune panel.
use crate::{
    storage::{err, Store},
    transport::{Reply, Transport},
};
use serde_json::{json, Value};
use std::{
    collections::{HashMap, HashSet},
    path::{Path, PathBuf},
    sync::{Arc, Mutex},
    thread,
    time::Duration,
};
use tauri::{AppHandle, Manager, State, Url};
use tauri_plugin_dialog::DialogExt;

#[derive(Default)]
pub struct Panel {
    worker: Transport,
    grants: Mutex<HashSet<PathBuf>>,
}
impl Panel {
    fn send(&self, store: &Store, entry: &Path, msg: Value) -> Result<Reply, String> {
        self.worker.send(store, entry, msg, None)
    }
    fn handle(
        self: &Arc<Self>,
        store: &Arc<Store>,
        entry: &Path,
        method: &str,
        path: &str,
        active: &Path,
    ) -> Result<Value, String> {
        let url = parse(method, path)?;
        let settings = store.settings();
        let roots: Vec<_> = settings
            .recent
            .iter()
            .filter(|p| store.trusted(p).is_ok())
            .collect();
        let active = roots
            .iter()
            .find(|p| p.as_path() == active)
            .map(|p| p.as_path())
            .unwrap_or(Path::new(""));
        let grants = self.grants.lock().unwrap().clone();
        let message =
            json!({"method":method,"path":path,"roots":roots,"active":active,"grants":grants});
        let write =
            method == "POST" && url.path() != "/specrune/ui-state" && !install_preview(&url);
        // Same per-user key and lock order as NSGo, including mixed installs.
        let _global = if write && writes_global(&url) {
            Some(store.writer(Path::new("specrune-global"))?)
        } else {
            None
        };
        let _guard = if write {
            let target = url
                .query_pairs()
                .find(|(k, _)| k == "dir" || k == "parent" || k == "repo")
                .map(|(_, v)| PathBuf::from(v.as_ref()))
                .unwrap_or_default();
            let root = roots
                .iter()
                .filter(|p| target.starts_with(p))
                .max_by_key(|p| p.components().count())
                .map(|p| p.as_path())
                .unwrap_or(&store.data);
            Some(store.writer(root)?)
        } else {
            None
        };
        let reply = self.send(store, entry, message)?;
        if !reply.remove.is_empty() {
            store.update(|p| p.recent.retain(|r| !reply.remove.contains(r)))?;
        }
        for path in &reply.add {
            store.allow(path)?;
        }
        // An upgrade returns its log id before the CLI finishes. Keep the workspace
        // locked for its entire lifetime, even if the page switches away.
        if let (Some(lock), Some(run_id)) =
            (_guard, reply.result.get("runId").and_then(Value::as_str))
        {
            if url.path() == "/specrune/project/update" {
                let watcher = json!({"method":"GET","path":format!("/specrune/project/update-status?runId={run_id}&offset=0"),"active":active,"roots":roots,"grants":[]});
                let panel = self.clone();
                let data = store.clone();
                let script = entry.to_owned();
                thread::spawn(move || {
                    let _hold = lock;
                    for _ in 0..1800 {
                        thread::sleep(Duration::from_secs(1));
                        match panel.send(&data, &script, watcher.clone()) {
                            Ok(r) if r.result["done"] == false => continue,
                            _ => break,
                        }
                    }
                });
            }
        }
        Ok(reply.result)
    }
}

fn parse(method: &str, path: &str) -> Result<Url, String> {
    if !matches!(method, "GET" | "POST")
        || path.len() > 131072
        || !path.starts_with("/specrune/")
        || path.contains(['\r', '\n', '\t', '\\', '#'])
    {
        return Err("无效的面板请求".into());
    }
    let url = Url::parse(&format!("http://localhost{path}")).map_err(err)?;
    if !url.path().starts_with("/specrune/") {
        return Err("越界的面板路径".into());
    }
    if url.path() == "/specrune/hosts"
        && url
            .query_pairs()
            .any(|(k, v)| k == "host" && !valid_host(&v))
    {
        return Err("未知宿主".into());
    }
    if matches!(url.path(), "/specrune/host" | "/specrune/skills") && !valid_install(method, &url) {
        return Err("无效的宿主或技能操作，请重新检查并预览。".into());
    }
    Ok(url)
}

// The legacy panel omits skills and implies project scope for Codex.
// Only the host location varies. Every installation shares user-level skills.
fn project_host(url: &Url) -> bool {
    let has = |key: &str, value: &str| url.query_pairs().any(|(k, v)| k == key && v == value);
    has("pscope", "1") || (has("host", "codex") && !url.query_pairs().any(|(k, _)| k == "skills"))
}

fn valid_host(host: &str) -> bool {
    matches!(host, "codex" | "pi" | "opencode")
}

fn valid_install(method: &str, url: &Url) -> bool {
    let mut query = HashMap::new();
    for (key, value) in url.query_pairs() {
        if value.contains(['\r', '\n', '\0'])
            || (key == "dir" && value.trim() != value)
            || query.insert(key, value).is_some()
        {
            return false;
        }
    }
    let get = |key: &str| query.get(key).map(|v| v.as_ref()).unwrap_or("");
    let only = |keys: &[&str]| query.keys().all(|k| keys.contains(&k.as_ref()));
    if method != "POST" || !valid_host(get("host")) {
        return false;
    }
    let install = get("verb") == "install";
    if url.path() == "/specrune/skills" {
        return only(&["host", "scope", "verb", "dry"])
            && install
            && get("scope") == "global"
            && (!query.contains_key("dry") || get("dry") == "1");
    }
    if !only(&["host", "verb", "dir", "pscope", "dry", "force", "skills"])
        || (!install && get("verb") != "uninstall")
    {
        return false;
    }
    let legacy = !query.contains_key("skills");
    for flag in ["pscope", "dry", "force"] {
        if query.contains_key(flag) && get(flag) != "1" && !(legacy && get(flag) == "0") {
            return false;
        }
    }
    let project = project_host(url);
    if project != query.contains_key("dir") || (project && get("dir").is_empty()) {
        return false;
    }
    if install {
        return get("force") != "1" && (legacy || get("skills") == "global");
    }
    legacy || get("skills") == "none"
}

fn install_preview(url: &Url) -> bool {
    matches!(url.path(), "/specrune/host" | "/specrune/skills")
        && url.query_pairs().any(|(k, v)| k == "dry" && v == "1")
}

fn writes_global(url: &Url) -> bool {
    if install_preview(url) {
        return false;
    }
    match url.path() {
        "/specrune/skills" => true,
        "/specrune/host" => {
            url.query_pairs()
                .any(|(k, v)| k == "verb" && v == "install")
                || !project_host(url)
        }
        _ => false,
    }
}

fn skills_impact(host: &str, install: bool) -> String {
    if !install {
        if host == "codex" {
            return "保留项目和全局技能中的共享内容，随宿主移除受管理的 specrune-goal。".into();
        }
        return "保留项目和全局技能，不安装或移除技能。".into();
    }
    "将在当前用户目录安装全局共享技能（~/.agents/skills）。".into()
}

fn confirmation(url: &Url) -> Option<(String, String)> {
    if install_preview(url) {
        return None;
    }
    let param = |name: &str| {
        url.query_pairs()
            .find(|(key, _)| key == name)
            .map(|(_, value)| value.into_owned())
            .unwrap_or_default()
    };
    let repo = param("repo");
    let path = param("path");
    let dir = param("dir");
    let host = param("host");
    let (title, detail) = match url.path() {
        "/specrune/worktrees/delete" => (
            "删除工作树和分支？",
            format!("将移除以下工作树及对应的本地分支。Git 会拒绝不安全的删除。\n{path}"),
        ),
        "/specrune/worktrees/merge" => {
            ("合并工作树？", format!("将把 {path} 的更改合并到 {repo}。"))
        }
        "/specrune/worktrees/checkout" => (
            "切换分支？",
            format!("将在 {repo} 中检出 {}。", param("branch")),
        ),
        "/specrune/project/import" => (
            "导入 Trellis 项目？",
            format!("SpecRune 将在以下项目中执行迁移。\n{dir}"),
        ),
        "/specrune/project/update" => (
            "确认覆盖项目模板？",
            format!("将在 {repo} 执行强制更新或降级，并清理与全局相同的项目技能副本。"),
        ),
        "/specrune/skills" => (
            "安装全局共享技能？",
            format!(
                "将为 {host} 安装 SpecRune 技能，不改动宿主配置。\n{}",
                skills_impact(&host, true)
            ),
        ),
        "/specrune/host" => {
            let install = param("verb") == "install";
            let (scope, dest) = if project_host(url) {
                ("项目", dir)
            } else {
                let mut dest = String::from("将影响当前用户的所有项目。");
                if host == "codex" {
                    let home = std::env::var_os("CODEX_HOME")
                        .filter(|s| !s.is_empty())
                        .map(PathBuf::from)
                        .unwrap_or_else(|| Path::new("~").join(".codex"));
                    dest.push_str(&format!(
                        "\n本地插件 {}\n旧版 Hooks 文件 {}\n子代理目录 {}",
                        home.join("specrune-desktop-marketplace").display(),
                        home.join("hooks.json").display(),
                        home.join("agents").display()
                    ));
                    if install {
                        dest.push_str("\n项目中已有相同 Hooks 时可能重复执行。受管的旧版插件市场将自动迁移。安装后请在 Codex /hooks 中核对信任状态。");
                    }
                }
                ("全局", dest)
            };
            let verb = if install { "安装" } else { "卸载" };
            let force = if !install && param("force") == "1" {
                "\n将强制删除已修改的适配器文件。"
            } else {
                ""
            };
            let skills = skills_impact(&host, install);
            let source = if host == "codex" {
                "将使用应用内置的 Codex 安装器。".to_owned()
            } else {
                format!("将通过 npx 获取并运行 {host} 的 SpecRune 安装器。")
            };
            return Some((
                format!("{verb}{scope}适配器？"),
                format!("{source}\n{dest}{force}\n{skills}"),
            ));
        }
        _ => return None,
    };
    Some((title.into(), detail))
}

#[tauri::command]
pub async fn panel_request(
    app: AppHandle,
    data: State<'_, Arc<Store>>,
    panel: State<'_, Arc<Panel>>,
    method: String,
    path: String,
    active: PathBuf,
) -> Result<Value, String> {
    let entry = app
        .path()
        .resource_dir()
        .map_err(err)?
        .join("panel/host.mjs");
    #[cfg(debug_assertions)]
    let entry = if entry.is_file() {
        entry
    } else {
        Path::new(env!("CARGO_MANIFEST_DIR")).join("../panel/host.mjs")
    };
    if !entry.is_file() {
        return Err("安装包缺少项目面板，请重新构建应用。".into());
    }
    let state = panel.inner().clone();
    let store = data.inner().clone();
    tauri::async_runtime::spawn_blocking(move || {
        if method == "POST" {
            let url = parse(&method, &path)?;
            if let Some((title, text)) = confirmation(&url) {
                let confirmed = app
                    .dialog()
                    .message(text)
                    .title(title)
                    .buttons(tauri_plugin_dialog::MessageDialogButtons::OkCancelCustom(
                        "继续".into(),
                        "取消".into(),
                    ))
                    .blocking_show();
                if !confirmed {
                    return Err("操作已取消".into());
                }
            }
        }
        state.handle(&store, &entry, &method, &path, &active)
    })
    .await
    .map_err(err)?
}

#[tauri::command]
pub async fn panel_folder(
    app: AppHandle,
    panel: State<'_, Arc<Panel>>,
) -> Result<Option<PathBuf>, String> {
    let panel = panel.inner().clone();
    tauri::async_runtime::spawn_blocking(move || {
        let Some(p) = app
            .dialog()
            .file()
            .set_title("选择项目或父目录")
            .blocking_pick_folder()
        else {
            return Ok(None);
        };
        let path = dunce::canonicalize(p.into_path().map_err(err)?).map_err(err)?;
        panel.grants.lock().unwrap().insert(path.clone());
        Ok(Some(path))
    })
    .await
    .map_err(err)?
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn native_confirmations_include_destinations_and_skip_previews() {
        let ask = |path: &str| confirmation(&parse("POST", path).unwrap());
        let host = "/specrune/host?host=codex&verb=install&dir=selected&pscope=1";
        assert!(ask(host).unwrap().1.contains("selected"));
        assert!(ask(&format!("{host}&dry=1")).is_none());
        assert!(ask("/specrune/worktrees/delete?path=tree%201")
            .unwrap()
            .1
            .contains("tree 1"));
        assert!(ask("/specrune/ui-state").is_none());
        let (title, message) = ask("/specrune/host?host=codex&verb=install&skills=global").unwrap();
        assert!(title.contains("安装全局"));
        assert!(message.contains("应用内置") && !message.contains("npx"));
        assert!(message.contains("hooks.json") && message.contains("agents"));
        assert!(message.contains("信任状态") && message.contains("重复执行"));
    }
    #[test]
    fn shared_skills_prompts_and_writers_follow_the_same_scope() {
        for (route, global, expected) in [
            (
                "skills?host=codex&scope=global&verb=install",
                true,
                "不改动宿主配置",
            ),
            (
                "host?host=codex&dir=other&pscope=1&verb=install&skills=global",
                true,
                "全局共享技能",
            ),
            (
                "host?host=codex&dir=other&verb=install",
                true,
                "~/.agents/skills",
            ),
            (
                "host?host=codex&dir=other&verb=uninstall",
                false,
                "保留项目和全局技能",
            ),
            (
                "host?host=codex&verb=install&skills=global",
                true,
                "全局共享技能",
            ),
            ("host?host=pi&verb=uninstall", true, "保留项目和全局技能"),
            ("host?host=codex&verb=uninstall&skills=none", true, "agents"),
            (
                "host?host=pi&dir=other&pscope=1&verb=install",
                true,
                "全局共享技能",
            ),
            (
                "host?host=pi&dir=other&pscope=1&verb=uninstall&skills=none&force=1",
                false,
                "强制删除",
            ),
            (
                "host?host=opencode&verb=install&skills=global",
                true,
                "~/.agents/skills",
            ),
            (
                "host?host=opencode&verb=install&force=0",
                true,
                "全局共享技能",
            ),
        ] {
            let path = format!("/specrune/{route}");
            let write = parse("POST", &path).unwrap();
            assert_eq!(writes_global(&write), global);
            let (_, message) = confirmation(&write).unwrap();
            assert!(message.contains(expected));
            assert_eq!(message.contains("other"), route.contains("dir=other"));
            let dry = parse("POST", &format!("{path}&dry=1")).unwrap();
            assert!(install_preview(&dry));
            assert!(!writes_global(&dry));
            assert!(confirmation(&dry).is_none());
            assert!(parse("GET", &path).is_err());
        }
    }
    #[test]
    fn ambiguous_or_unsupported_installs_are_rejected() {
        assert!(parse("GET", "/specrune/hosts?host=claude").is_err());
        for path in [
            "host?host=claude&verb=install&skills=global",
            "host?host=claude&verb=uninstall",
            "skills?host=claude&verb=install&scope=global",
            "skills?host=codex&verb=install&scope=global&dry=1&%64ry=0",
            "skills?host=codex&verb=install&scope=global&dir=other",
            "skills?host=codex&verb=install&scope=global&force=1",
            "skills?host=codex&verb=install&scope=project",
            "skills?host=pi&verb=remove&scope=global",
            "skills?host=dsh&verb=install&scope=global",
            "host?host=codex&verb=install",
            "host?host=codex&verb=install&skills=project",
            "host?host=codex&verb=install&skills=none",
            "host?host=codex&verb=install&dir=other&force=1",
            "host?host=codex&verb=install&skills=global&dir=other",
            "host?host=codex&verb=install&skills=none&pscope=1",
            "host?host=codex&verb=uninstall&skills=global",
            "host?host=pi&verb=install&dir=other",
            "host?host=pi&verb=install&pscope=1",
            "host?host=pi&verb=install&force=1",
            "host?host=pi&verb=install&pscope=1&dir=other&skills=project",
            "host?host=pi&verb=install&pscope=1&dir=other&skills=none",
            "host?host=pi&verb=install&skills=global&pscope=1",
            "host?host=pi&verb=install&skills=global&force=1",
            "host?host=pi&verb=install&skills=global&dir=other",
            "host?host=pi&verb=install&skills=none&dry=0",
            "host?host=pi&verb=install&skills=none&skills=global",
            "host?host=pi&verb=install&skills=project",
            "host?host=pi&verb=install&skill=global",
            "host?host=pi&verb=uninstall&skills=global",
        ] {
            assert!(
                parse("POST", &format!("/specrune/{path}")).is_err(),
                "{path}"
            );
        }
    }
    #[test]
    fn no_foreign_urls_or_arbitrary_methods() {
        assert!(parse("GET", "/specrune/tasks?repo=demo").is_ok());
        assert!(parse("GET", "/specrune/hosts?codex=1").is_ok());
        assert!(parse("GET", "/specrune/hosts?dir=demo&pscope=1&codex=1").is_ok());
        for p in [
            "https://invalid",
            "/specrune/../private",
            "/specrune/test\n",
            "//other",
        ] {
            assert!(parse("GET", p).is_err());
        }
        assert!(parse("PUT", "/specrune/tasks").is_err());
    }
}

#[cfg(test)]
#[path = "panel_test.rs"]
mod integration;
