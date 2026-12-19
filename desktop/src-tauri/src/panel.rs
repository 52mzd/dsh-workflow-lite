//! Permissions and lifetime of project operations in the SpecRune panel.
use crate::{
    storage::{err, Store},
    transport::{Reply, Transport},
};
use serde_json::{json, Value};
use std::{
    collections::HashSet,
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
        let _guard = if method == "POST" && url.path() != "/specrune/ui-state" {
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
        || path.contains(['\r', '\n', '\\'])
    {
        return Err("无效的面板请求".into());
    }
    let url = Url::parse(&format!("http://localhost{path}")).map_err(err)?;
    if !url.path().starts_with("/specrune/") {
        return Err("越界的面板路径".into());
    }
    Ok(url)
}
// Dialogs stay native, including when a worktree action originates from a
// nested menu or from the project wizard. The page has its own uninstall
// preview. Global installations are confirmed from the dry-run sheet.
fn confirmation(url: &Url) -> Option<(String, String)> {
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
        "/specrune/host"
            if param("pscope") == "1" && param("dry") != "1" && param("verb") == "install" =>
        {
            (
                "安装项目适配器？",
                format!("将通过 npx 获取并运行 {host} 的 SpecRune 安装器。\n{dir}"),
            )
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
    }
    #[test]
    fn no_foreign_urls_or_arbitrary_methods() {
        assert!(parse("GET", "/specrune/tasks?repo=demo").is_ok());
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
