use crate::{
    jobs::{self, Jobs, Plan, Report},
    source,
    storage::{err, Preferences, Store},
    tools,
};
use std::{path::PathBuf, sync::Arc};
use tauri::{AppHandle, State};
use tauri_plugin_dialog::DialogExt;

type Data<'a> = State<'a, Arc<Store>>;
type Queue<'a> = State<'a, Arc<Jobs>>;
async fn blocking<T: Send + 'static>(
    f: impl FnOnce() -> Result<T, String> + Send + 'static,
) -> Result<T, String> {
    tauri::async_runtime::spawn_blocking(f).await.map_err(err)?
}

#[tauri::command]
pub fn preferences(data: Data<'_>) -> Preferences {
    data.settings()
}

#[tauri::command]
pub async fn choose_project(app: AppHandle, data: Data<'_>) -> Result<Option<PathBuf>, String> {
    let store = data.inner().clone();
    blocking(move || {
        let Some(file) = app
            .dialog()
            .file()
            .set_title("选择项目根目录")
            .blocking_pick_folder()
        else {
            return Ok(None);
        };
        store.allow(&file.into_path().map_err(err)?).map(Some)
    })
    .await
}
#[tauri::command]
pub fn open_project(data: Data<'_>, root: PathBuf) -> Result<PathBuf, String> {
    data.allow(&data.trusted(&root)?)
}
#[tauri::command]
pub async fn choose_tool(
    app: AppHandle,
    data: Data<'_>,
    tool: String,
    reset: bool,
) -> Result<Preferences, String> {
    if !tools::TOOLS.contains(&tool.as_str()) {
        return Err("不支持此工具".into());
    }
    let store = data.inner().clone();
    blocking(move || {
        if reset {
            store.update(|p| {
                p.tools.remove(&tool);
            })?
        } else if let Some(file) = app
            .dialog()
            .file()
            .set_title(format!("选择 {tool} 可执行文件"))
            .blocking_pick_file()
        {
            let path = file.into_path().map_err(err)?;
            if !tools::executable(&path) {
                return Err("请选择可执行文件".into());
            }
            store.update(|p| {
                p.tools.insert(tool, path);
            })?;
        }
        Ok(store.settings())
    })
    .await
}
#[tauri::command]
pub async fn scan_tasks(
    data: Data<'_>,
    root: PathBuf,
) -> Result<Option<Vec<source::Task>>, String> {
    let root = data.trusted(&root)?;
    blocking(move || {
        if root.join(".specrune").try_exists().map_err(err)? {
            source::scan(&root).map(Some)
        } else {
            Ok(None)
        }
    })
    .await
}
#[tauri::command]
pub async fn task_detail(
    data: Data<'_>,
    root: PathBuf,
    id: String,
) -> Result<source::Task, String> {
    let root = data.trusted(&root)?;
    blocking(move || source::detail(&root, &id)).await
}
#[tauri::command]
pub async fn create_task(data: Data<'_>, root: PathBuf, title: String) -> Result<String, String> {
    let root = data.trusted(&root)?;
    let cli = data.program("specrune")?;
    let lock = data.writer(&root)?;
    blocking(move || {
        let _guard = lock;
        source::create(&cli, &root, &title)
    })
    .await
}
#[tauri::command]
pub async fn explain_task(
    data: Data<'_>,
    root: PathBuf,
    id: String,
    reason: String,
) -> Result<(), String> {
    let root = data.trusted(&root)?;
    let cli = data.program("specrune")?;
    let lock = data.writer(&root)?;
    blocking(move || {
        let _guard = lock;
        source::explain(&cli, &root, &id, &reason)
    })
    .await
}
#[tauri::command]
pub fn start_run(
    data: Data<'_>,
    queue: Queue<'_>,
    studio: State<'_, Arc<crate::studio::Studio>>,
    plan: Plan,
) -> Result<String, String> {
    queue
        .inner()
        .launch(data.inner().clone(), plan, Some(studio.inner().clone()))
}
#[tauri::command]
pub fn stop_run(queue: Queue<'_>, id: String) -> Result<(), String> {
    queue.stop(&id)
}
#[tauri::command]
pub fn answer_request(
    queue: Queue<'_>,
    id: String,
    key: String,
    allow: bool,
) -> Result<(), String> {
    queue.answer(&id, &key, allow)
}
#[tauri::command]
pub fn live_runs(queue: Queue<'_>) -> Vec<Report> {
    queue.live()
}
#[tauri::command]
pub async fn run_history(data: Data<'_>, root: PathBuf) -> Result<Vec<Report>, String> {
    let store = data.inner().clone();
    blocking(move || jobs::history(&store, &root)).await
}
#[tauri::command]
pub async fn export_flow(app: AppHandle, text: String) -> Result<bool, String> {
    if text.len() > 8 * 1024 * 1024 {
        return Err("工作流文件过大".into());
    }
    let doc: serde_json::Value = serde_json::from_str(&text).map_err(err)?;
    blocking(move || {
        let Some(file) = app
            .dialog()
            .file()
            .add_filter("Workflow Lite", &["json"])
            .set_file_name("workflow.json")
            .blocking_save_file()
        else {
            return Ok(false);
        };
        let path = file.into_path().map_err(err)?;
        if path
            .extension()
            .is_none_or(|ext| !ext.eq_ignore_ascii_case("json"))
            || path.is_symlink()
        {
            return Err("请另存为普通 JSON 文件".into());
        }
        crate::storage::write_json(&path, &doc)?;
        Ok(true)
    })
    .await
}

#[tauri::command]
pub async fn add_context(
    data: Data<'_>,
    root: PathBuf,
    id: String,
    role: String,
    path: String,
    reason: String,
) -> Result<(), String> {
    let root = data.trusted(&root)?;
    let cli = data.program("specrune")?;
    let lock = data.writer(&root)?;
    blocking(move || {
        let _guard = lock;
        source::add_context(&cli, &root, &id, &role, &path, &reason)
    })
    .await
}
