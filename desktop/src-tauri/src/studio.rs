//! Host the original Workflow Lite services and connect trigger deliveries and
//! instance ownership to the managed DSH/Codex clients. Only Rust supplies the
//! workspace registry and resumable sessions.
use crate::{
    jobs::{self, Jobs, Plan},
    storage::{err, Store},
    transport::Transport,
};
use serde::Deserialize;
use serde_json::{json, Value};
use std::{
    path::{Path, PathBuf},
    sync::{Arc, Mutex, Weak},
    thread,
    time::{Duration, Instant},
};
use tauri::State;

pub struct Studio {
    link: Transport,
    entry: PathBuf,
    store: Arc<Store>,
    jobs: Weak<Jobs>,
    history: Mutex<Option<(Instant, Vec<Value>)>>,
}
#[derive(Deserialize)]
struct Delivery {
    event: String,
    root: PathBuf,
    host: String,
    session: Option<String>,
    instance: Option<String>,
    workflow: Option<String>,
    prompt: Option<String>,
    resume: Option<String>,
}

impl Studio {
    pub fn new(entry: PathBuf, store: Arc<Store>, jobs: &Arc<Jobs>) -> Arc<Self> {
        Arc::new(Self {
            link: Transport::default(),
            entry,
            store,
            jobs: Arc::downgrade(jobs),
            history: Mutex::default(),
        })
    }
    fn sessions(&self) -> Vec<Value> {
        let mut cache = self.history.lock().unwrap();
        if cache
            .as_ref()
            .is_none_or(|(at, _)| at.elapsed() >= Duration::from_secs(5))
        {
            *cache = Some((Instant::now(), jobs::recent_sessions(&self.store)))
        }
        let mut sessions = cache.as_ref().unwrap().1.clone();
        if let Some(jobs) = self.jobs.upgrade() {
            sessions.extend(jobs.live().iter().filter_map(|r| r.session_row(true)))
        }
        sessions
    }
    pub fn send(self: &Arc<Self>, root: &Path, mut message: Value) -> Result<Value, String> {
        if !root.as_os_str().is_empty() {
            self.store.trusted(root)?;
        }
        if !self.entry.is_file() {
            return Err("找不到工作流服务，请重新构建桌面应用。".into());
        }
        let roots: Vec<_> = self
            .store
            .settings()
            .recent
            .into_iter()
            .filter(|p| self.store.trusted(p).is_ok())
            .collect();
        message["roots"] = json!(roots);
        message["root"] = json!(root);
        message["sessions"] = json!(self.sessions());
        let weak = Arc::downgrade(self);
        let events = Box::new(move |msg: Value| {
            if let Some(host) = weak.upgrade() {
                // Never wait for another message from the child on its reader thread.
                thread::spawn(move || {
                    let Ok(event) = serde_json::from_value::<Delivery>(msg) else {
                        return;
                    };
                    if let Err(e) = host.deliver(&event) {
                        if let Some(id) = event.instance.as_deref() {
                            host.failed(&event.root, id, false, &e)
                        }
                        eprintln!("工作流未能派发 {e}");
                    }
                });
            }
        });
        Ok(self
            .link
            .send(&self.store, &self.entry, message, Some(events))?
            .result)
    }
    fn deliver(self: &Arc<Self>, event: &Delivery) -> Result<(), String> {
        let jobs = self.jobs.upgrade().ok_or("应用已关闭")?;
        let root = self.store.trusted(&event.root)?;
        let matched = |r: &jobs::Report, id: &str| r.owns(&root, &event.host, id);
        let target = match event.event.as_str() {
            "dispatch" => event.resume.as_deref(),
            "resume" => Some(event.session.as_deref().ok_or("缺少会话")?),
            "stop" => {
                let id = event.session.as_deref().ok_or("缺少会话")?;
                let run = jobs
                    .live()
                    .into_iter()
                    .find(|r| matched(r, id))
                    .ok_or("无法停止未受管的会话")?;
                return jobs.stop(&run.id);
            }
            _ => return Err("不支持的工作流事件".into()),
        };
        let old = if let Some(id) = target {
            Some(
                jobs::history(&self.store, &root)?
                    .into_iter()
                    .find(|r| matched(r, id))
                    .ok_or("未找到可恢复的本地会话")?,
            )
        } else {
            None
        };
        let plan = Plan::dispatch(
            root,
            event.host.clone(),
            event.workflow.as_deref().unwrap_or("Workflow Lite"),
            event.prompt.as_deref().ok_or("缺少执行内容")?,
            event.instance.clone(),
            old.as_ref(),
        );
        jobs.launch(self.store.clone(), plan, Some(self.clone()))?;
        Ok(())
    }
    pub fn bind(self: &Arc<Self>, root: &Path, id: &str, session: &str) -> Result<(), String> {
        let message = json!({
            "method": "rpc",
            "target": {"channel": "/api", "endpoint": "workflow-lite/run/bind"},
            "args": {"id": id, "session": session}
        });
        let result = self.send(root, message)?;
        if result["ok"] != true {
            return Err(result["error"]["message"]
                .as_str()
                .unwrap_or("工作流实例无法绑定会话")
                .into());
        }
        Ok(())
    }
    pub fn failed(self: &Arc<Self>, root: &Path, id: &str, cancel: bool, reason: &str) {
        let status = if cancel { "cancelled" } else { "failed" };
        let message = json!({
            "method": "state",
            "args": {
                "instance": id,
                "patch": {"status": status, "note": reason.chars().take(512).collect::<String>()}
            }
        });
        if let Err(e) = self.send(root, message) {
            eprintln!("实例状态更新失败 {e}");
        }
    }
}

#[tauri::command]
pub async fn workflow_request(
    studio: State<'_, Arc<Studio>>,
    root: PathBuf,
    request: Value,
) -> Result<Value, String> {
    if request["method"] != "rpc" || !request["args"].is_object() {
        return Err("无效的工作流请求".into());
    }
    let state = studio.inner().clone();
    tauri::async_runtime::spawn_blocking(move || state.send(&root, request))
        .await
        .map_err(err)?
}
