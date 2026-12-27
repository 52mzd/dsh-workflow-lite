//! One command surface for the two desktop shells. Run on a worker thread:
//! a system dialog, filesystem read or client request can take time.
use crate::{
    dsh_plugin,
    engine::InputReply,
    files,
    jobs::{self, ClientDefaults, Jobs, Plan},
    panel::Panel,
    source,
    storage::{err, Store},
    studio::Studio,
    tools,
};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use std::{
    path::{Path, PathBuf},
    sync::Arc,
    thread,
    time::{Duration, Instant},
};

// Paths and confirmations must come from the shell, never from request args.
pub trait Dialogs {
    fn folder(&self, title: &str) -> Result<Option<PathBuf>, String>;
    fn file(&self, title: &str) -> Result<Option<PathBuf>, String>;
    fn save(&self, name: &str, json_only: bool) -> Result<Option<PathBuf>, String>;
    fn confirm(
        &self,
        title: &str,
        message: &str,
        accept: &str,
        cancel: &str,
    ) -> Result<bool, String>;
}

#[derive(Deserialize)]
#[serde(rename_all = "snake_case")]
enum Command {
    Preferences {},
    ChooseProject {},
    OpenProject {
        root: PathBuf,
    },
    ChooseTool {
        tool: String,
        reset: bool,
    },
    ScanTasks {
        root: PathBuf,
    },
    TaskDetail {
        root: PathBuf,
        id: String,
    },
    CreateTask {
        root: PathBuf,
        title: String,
    },
    ExplainTask {
        root: PathBuf,
        id: String,
        reason: String,
    },
    AddContext {
        root: PathBuf,
        id: String,
        role: String,
        path: String,
        reason: String,
    },
    StartRun {
        plan: Plan,
    },
    StopRun {
        id: String,
    },
    AnswerRequest {
        id: String,
        key: String,
        allow: Option<bool>,
        input: Option<InputReply>,
    },
    LiveRuns {},
    RunHistory {
        root: PathBuf,
    },
    ExportFlow {
        text: String,
    },
    DshPluginStatus {
        profile: String,
    },
    DshPluginApply {
        profile: String,
        install: bool,
    },
    PanelRequest {
        method: String,
        path: String,
        active: PathBuf,
    },
    PanelFolder {},
    WorkflowRequest {
        root: PathBuf,
        request: Value,
    },
    WorkflowClients {
        clients: ClientDefaults,
    },
    WorkflowFile {
        path: PathBuf,
        action: String,
    },
    WorkflowSave {
        name: String,
        data: String,
    },
}

fn output(data: impl Serialize) -> Result<Value, String> {
    serde_json::to_value(data).map_err(err)
}

pub struct Host {
    store: Arc<Store>,
    pub jobs: Arc<Jobs>,
    studio: Arc<Studio>,
    panel: Arc<Panel>,
    panel_entry: PathBuf,
}

impl Host {
    pub fn new(store: Store, resources: &Path, workspace: Option<PathBuf>) -> Result<Self, String> {
        // Only an explicit, absolute directory argument grants workspace access.
        if let Some(p) = workspace.filter(|p| p.is_absolute() && p.is_dir()) {
            store.allow(&p)?;
        }
        let entry = |name: &str| {
            let script = resources.join(name);
            #[cfg(all(feature = "tauri-shell", debug_assertions))]
            if !script.is_file() {
                return Path::new(env!("CARGO_MANIFEST_DIR")).join("..").join(name);
            }
            script
        };
        let store = Arc::new(store);
        let jobs = Arc::new(Jobs::default());
        Ok(Self {
            studio: Studio::new(entry("runtime/workflow.mjs"), store.clone(), &jobs),
            store,
            jobs,
            panel: Arc::new(Panel::default()),
            panel_entry: entry("panel/host.mjs"),
        })
    }

    pub fn call(&self, ui: &dyn Dialogs, cmd: String, args: Value) -> Result<Value, String> {
        use Command::*;
        let command = Value::Object([(cmd, args)].into_iter().collect());
        let store = &self.store;
        let queue = &self.jobs;
        match serde_json::from_value(command).map_err(err)? {
            Preferences {} => output(store.settings()),
            ChooseProject {} => {
                let root = ui
                    .folder("选择项目根目录")?
                    .map(|path| store.allow(&path))
                    .transpose()?;
                output(root)
            }
            OpenProject { root } => output(store.allow(&store.trusted(&root)?)?),
            ChooseTool { tool, reset } => {
                if !tools::TOOLS.contains(&tool.as_str()) {
                    return Err("不支持此工具".into());
                }
                if reset {
                    store.update(|p| {
                        p.tools.remove(&tool);
                    })?;
                } else if let Some(path) = ui.file(&format!("选择 {tool} 可执行文件"))? {
                    if !tools::executable(&path) {
                        return Err("请选择可执行文件".into());
                    }
                    store.update(|p| {
                        p.tools.insert(tool, path);
                    })?;
                }
                output(store.settings())
            }
            ScanTasks { root } => {
                let root = store.trusted(&root)?;
                if root.join(".specrune").try_exists().map_err(err)? {
                    output(source::scan(&root)?)
                } else {
                    Ok(Value::Null)
                }
            }
            TaskDetail { root, id } => output(source::detail(&store.trusted(&root)?, &id)?),
            CreateTask { root, title } => {
                self.edit_task(&root, |cli| source::create(cli, &root, &title))
            }
            ExplainTask { root, id, reason } => {
                self.edit_task(&root, |cli| source::explain(cli, &root, &id, &reason))
            }
            AddContext {
                root,
                id,
                role,
                path,
                reason,
            } => self.edit_task(&root, |cli| {
                source::add_context(cli, &root, &id, &role, &path, &reason)
            }),
            StartRun { plan } => {
                output(queue.launch(store.clone(), plan, Some(self.studio.clone()))?)
            }
            StopRun { id } => queue.stop(&id).map(|()| Value::Null),
            AnswerRequest {
                id,
                key,
                allow,
                input,
            } => {
                match (allow, input) {
                    (Some(allow), None) => queue.answer(&id, &key, allow),
                    (None, Some(input)) => queue.answer_input(&id, &key, input),
                    _ => Err("请选择一种回答方式".into()),
                }?;
                Ok(Value::Null)
            }
            // A trigger can start and finish between two polls.
            LiveRuns {} => output((queue.revision(), queue.live())),
            RunHistory { root } => output(jobs::history(store, &root)?),
            ExportFlow { text } => output(files::export_flow(ui, &text)?),
            DshPluginStatus { profile } => output(dsh_plugin::status(store, &profile)?),
            DshPluginApply { profile, install } => {
                output(dsh_plugin::change(store, &profile, install)?)
            }
            PanelRequest {
                method,
                path,
                active,
            } => self
                .panel
                .request(ui, store, &self.panel_entry, &method, &path, &active),
            PanelFolder {} => output(self.panel.folder(ui)?),
            WorkflowRequest { root, request } => {
                if request["method"] != "rpc" || !request["args"].is_object() {
                    return Err("无效的工作流请求".into());
                }
                self.studio.send(&root, request)
            }
            WorkflowClients { clients } => self.studio.configure(clients).map(|()| Value::Null),
            WorkflowFile { path, action } => output(files::workflow_file(store, path, action)?),
            WorkflowSave { name, data } => output(files::workflow_save(ui, &name, &data)?),
        }
    }

    fn edit_task<T: Serialize>(
        &self,
        root: &Path,
        edit: impl FnOnce(&Path) -> Result<T, String>,
    ) -> Result<Value, String> {
        let root = self.store.trusted(root)?;
        let cli = self.store.program("specrune")?;
        let _guard = self.store.writer(&root)?;
        output(edit(&cli)?)
    }

    pub fn prepare_quit(&self, ui: &dyn Dialogs) -> Result<bool, String> {
        confirm_stop(&self.jobs, || {
            ui.confirm(
                "停止运行并退出？",
                "关闭窗口将停止所有正在执行的步骤，已写入的更改会保留。",
                "停止并退出",
                "继续运行",
            )
        })
    }
}

pub fn confirm_stop(
    jobs: &Jobs,
    confirm: impl FnOnce() -> Result<bool, String>,
) -> Result<bool, String> {
    if !jobs.busy() {
        return Ok(true);
    }
    if !confirm()? {
        return Ok(false);
    }
    jobs.stop_all();
    let start = Instant::now();
    while jobs.busy() {
        if start.elapsed() >= Duration::from_secs(15) {
            return Err("步骤仍在停止中，请查看运行记录后重试退出。".into());
        }
        thread::sleep(Duration::from_millis(100));
    }
    Ok(true)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn running_job_continues_on_cancel_and_stops_only_on_confirmation() {
        use crate::{engine, jobs, storage::Store};
        let (dir, client) = engine::tests::fixture("codex", "cancel");
        let store = Arc::new(Store::open(dir.path().join("data")).unwrap());
        let root = store.allow(dir.path()).unwrap();
        store
            .update(|prefs| {
                prefs.tools.insert("codex".into(), client.program);
            })
            .unwrap();
        let jobs = Arc::new(Jobs::default());
        let plan = jobs::Plan::dispatch(
            root.clone(),
            "codex".into(),
            None,
            "cancel",
            None,
            None,
            &Default::default(),
        );
        jobs.start(store.clone(), plan).unwrap();
        assert!(jobs.busy());
        assert_eq!(confirm_stop(&jobs, || Ok(false)), Ok(false));
        assert!(jobs.busy());
        assert_eq!(confirm_stop(&jobs, || Ok(true)), Ok(true));
        assert!(!jobs.busy());
        let reports = jobs::history(&store, &root).unwrap();
        assert_eq!(
            serde_json::to_value(&reports[0]).unwrap()["status"],
            "stopped"
        );
        assert_eq!(confirm_stop(&jobs, || panic!("no active jobs")), Ok(true));
    }
}
