//! Host the original Workflow Lite services and connect trigger deliveries and
//! instance ownership to the managed DSH/Codex clients. Only Rust supplies the
//! workspace registry and resumable sessions.
use crate::{
    jobs::{self, ClientDefaults, Jobs, Plan},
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

pub struct Studio {
    link: Transport,
    entry: PathBuf,
    store: Arc<Store>,
    jobs: Weak<Jobs>,
    history: Mutex<Option<SessionHistory>>,
    clients: Mutex<ClientDefaults>,
}
struct SessionHistory {
    at: Instant,
    revision: u64,
    rows: Vec<Value>,
}

// Preserve the original task for its step evidence. Control also needs a
// matching live pointer, which can change outside of the desktop app.
fn with_bindings(mut rows: Vec<Value>, roots: &[PathBuf]) -> Vec<Value> {
    rows.retain_mut(|row| {
        let Some(root) = row["cwd"]
            .as_str()
            .map(Path::new)
            .filter(|r| roots.iter().any(|p| p == r))
        else {
            return false;
        };
        if row["task"].is_string() {
            let current = row["host"]
                .as_str()
                .zip(row["id"].as_str())
                .and_then(|(host, id)| crate::source::current_task(root, host, id));
            row["controlledTask"] = json!(current);
        }
        true
    });
    rows
}

#[derive(Deserialize)]
struct Delivery {
    event: String,
    fire: Option<String>,
    root: PathBuf,
    host: Option<String>,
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
            clients: Mutex::default(),
        })
    }
    pub fn configure(&self, clients: ClientDefaults) -> Result<(), String> {
        if !matches!(clients.host.as_str(), "dsh" | "codex") {
            return Err("请选择 DSH 或 Codex".into());
        }
        *self.clients.lock().unwrap() = clients;
        Ok(())
    }
    fn sessions(&self, roots: &[PathBuf], refresh: bool) -> Vec<Value> {
        let jobs = self.jobs.upgrade();
        let revision = jobs.as_ref().map_or(0, |pool| pool.revision());
        let mut cache = self.history.lock().unwrap();
        if refresh
            || cache.as_ref().is_none_or(|entry| {
                entry.revision != revision || entry.at.elapsed() >= Duration::from_secs(5)
            })
        {
            *cache = Some(SessionHistory {
                at: Instant::now(),
                revision,
                rows: with_bindings(jobs::recent_sessions(&self.store), roots),
            })
        }
        let mut sessions = cache.as_ref().unwrap().rows.clone();
        drop(cache);
        if let Some(jobs) = jobs {
            let live = jobs
                .live()
                .iter()
                .flat_map(|r| r.session_rows(true))
                .collect();
            sessions.extend(with_bindings(live, roots))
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
        let roots = self.store.workspaces();
        let target = &message["target"];
        let refresh = target
            .as_str()
            .or_else(|| target["endpoint"].as_str())
            .is_some_and(|key| matches!(key, "follow/control" | "workflow-lite/follow/control"));
        message["roots"] = json!(roots);
        message["root"] = json!(root);
        message["sessions"] = json!(self.sessions(&roots, refresh));
        self.exchange(message)
    }
    fn exchange(self: &Arc<Self>, message: Value) -> Result<Value, String> {
        let weak = Arc::downgrade(self);
        let events = Box::new(move |msg: Value| {
            if let Some(host) = weak.upgrade() {
                // Never wait for another message from the child on its reader thread.
                thread::spawn(move || {
                    let Some(delivery) = msg["delivery"].as_str().map(str::to_owned) else {
                        return;
                    };
                    let result = serde_json::from_value::<Delivery>(msg)
                        .map_err(err)
                        .and_then(|event| host.deliver(&event));
                    // Job acceptance precedes session binding. Even a rejected
                    // workspace must receive a reply on the private channel.
                    let receipt = json!({
                        "method": "delivery", "delivery": delivery,
                        "ok": result.is_ok(), "error": result.err(),
                    });
                    if let Err(e) = host.exchange(receipt) {
                        eprintln!("工作流派发回执失败 {e}");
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
        let defaults = self.clients.lock().unwrap().clone();
        let host = event.host.as_ref().unwrap_or(&defaults.host);
        let target = match event.event.as_str() {
            "dispatch" => event.resume.as_deref(),
            "resume" => Some(event.session.as_deref().ok_or("缺少会话")?),
            "stop" => {
                let id = event.session.as_deref().ok_or("缺少会话")?;
                let run = jobs
                    .live()
                    .into_iter()
                    .find(|r| r.active_session(&root, host, id))
                    .ok_or("无法停止未受管的会话")?;
                return jobs.stop(&run.id);
            }
            _ => return Err("不支持的工作流事件".into()),
        };
        let old = if let Some(id) = target {
            Some(jobs::session_report(&self.store, &root, host, id)?)
        } else {
            None
        };
        let mut plan = Plan::dispatch(
            root,
            host.clone(),
            event.workflow.as_deref(),
            event.prompt.as_deref().ok_or("缺少执行内容")?,
            event.instance.clone(),
            old.as_ref(),
            &defaults,
        );
        plan.fire.clone_from(&event.fire);
        jobs.launch(self.store.clone(), plan, Some(self.clone()))?;
        Ok(())
    }
    pub fn bind(
        self: &Arc<Self>,
        root: &Path,
        id: &str,
        session: &str,
        resumed: bool,
    ) -> Result<(), String> {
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
        let event = if resumed { "resumed" } else { "started" };
        self.lifecycle(root, id, event, Some(session), None, None)?;
        Ok(())
    }
    pub fn resume_prompt(
        self: &Arc<Self>,
        root: &Path,
        id: &str,
        session: &str,
    ) -> Result<(String, Option<String>), String> {
        let result = self.send(
            root,
            json!({
                "method":"launch",
                "args":{"instance":id,"session":session,"resume":true}
            }),
        )?;
        let prompt = result["prompt"].as_str().ok_or("缺少工作流续跑指令")?;
        Ok((
            prompt.to_owned(),
            result["receipt"].as_str().map(str::to_owned),
        ))
    }
    pub fn acknowledge_notice(
        self: &Arc<Self>,
        root: &Path,
        id: &str,
        session: &str,
        receipt: &str,
    ) -> Result<(), String> {
        self.send(
            root,
            json!({
                "method":"notice/ack",
                "args":{"instance":id,"session":session,"receipt":receipt}
            }),
        )?;
        Ok(())
    }
    pub fn lifecycle(
        self: &Arc<Self>,
        root: &Path,
        id: &str,
        event: &str,
        session: Option<&str>,
        reason: Option<&str>,
        rejected_fire: Option<&str>,
    ) -> Result<Option<String>, String> {
        let message = json!({
            "method": "lifecycle",
            "args": {
                "instance": id,
                "event": event, "session": session, "fire": rejected_fire,
                "reason": reason.map(|s|s.chars().take(450).collect::<String>())
            }
        });
        let result = self.send(root, message)?;
        Ok(result["status"].as_str().map(str::to_owned))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rejected_launch_reaches_the_bundled_service_without_a_client() {
        let (temp, client) = crate::engine::tests::fixture("dsh", "offline");
        let store = Arc::new(Store::open(temp.path().join("data")).unwrap());
        let root = store.allow(temp.path()).unwrap();
        let jobs = Arc::new(Jobs::default());
        let entry = Path::new(env!("CARGO_MANIFEST_DIR")).join("../runtime/workflow.mjs");
        let studio = Studio::new(entry, store.clone(), &jobs);
        let rpc = |target: &str, args: Value| {
            let response = studio
                .send(&root, json!({"method":"rpc", "target":target, "args":args}))
                .unwrap();
            assert_eq!(response["ok"], true, "{response}");
            response["value"].clone()
        };
        rpc("graph/create", json!({"name":"Test"}));
        let graph = rpc("graph/load", json!({"name":"Test"}));
        rpc(
            "graph/save",
            json!({"name":"Test", "baseHash": graph["hash"], "document":{
                "nodes":[{"id":"work","data":{"prompt":"offline"}},
                         {"id":"timer","type":"wfTrigger","data":{
                             "workspace":root,"source":{"kind":"http"},"launch":{}
                         }}],
                "edges":[], "settings":{"runState":true}
            }}),
        );
        let busy = store.writer(&root).unwrap();
        // Point at Node instead of any real model client. The held writer
        // rejects launch before the process can start.
        let node = store.program("node").unwrap();
        for (program, expected) in [
            (node, "已有运行中的操作"),
            (root.join("absent"), "找不到 codex"),
        ] {
            store
                .update(|prefs| {
                    prefs.tools.insert("codex".into(), program);
                })
                .unwrap();
            let fire = rpc("trigger/fire", json!({"workflow":"Test","node":"timer"}));
            assert_eq!(fire["outcome"], "failed", "{fire}");
            assert!(
                fire["reason"].as_str().unwrap().contains(expected),
                "{fire}"
            );
            let run = rpc("run/load", json!({"id":fire["instance"]}));
            assert_eq!(run["state"]["status"], "failed");
            let history = rpc("trigger/of-instance", json!({"instance":fire["instance"]}));
            assert_eq!(history["fires"][0]["reason"], fire["reason"]);
            assert!(!jobs.busy());
        }
        drop(busy);

        // The offline client writes its prompt to "sent" before acknowledging.
        // Deny that write, then allow submission and stop the accepted turn.
        let mut defaults = ClientDefaults::default();
        defaults.host = "dsh".into();
        studio.configure(defaults).unwrap();
        store
            .update(|prefs| {
                prefs.tools.insert("dsh".into(), client.program);
            })
            .unwrap();
        let sent = root.join("sent");
        std::fs::create_dir(&sent).unwrap();
        for (outcome, status) in [("failed", "failed"), ("sent", "cancelled")] {
            let fire = rpc("trigger/fire", json!({"workflow":"Test","node":"timer"}));
            let deadline = Instant::now() + Duration::from_secs(10);
            while jobs.busy() {
                assert!(Instant::now() < deadline, "timeout waiting for dispatch");
                if json!(jobs.live())[0]["question"].is_object() {
                    jobs.stop_all();
                }
                thread::sleep(Duration::from_millis(20));
            }
            let run = rpc("run/load", json!({"id":fire["instance"]}));
            assert_eq!(run["state"]["status"], status, "{run}");
            let history = rpc("trigger/of-instance", json!({"instance":fire["instance"]}));
            let row = &history["fires"][0];
            assert_eq!(row["outcome"], outcome, "{row}");
            assert_eq!(row["session"], run["summary"]["session"]);
            assert!(row["session"].as_str().unwrap().starts_with("session-"));
            if outcome == "failed" {
                assert!(row["reason"].is_string());
                std::fs::remove_dir(&sent).unwrap();
            }
        }
    }
}
