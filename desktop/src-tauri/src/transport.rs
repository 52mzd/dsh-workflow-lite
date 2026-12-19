//! One private JSON-lines process per service. Replies may arrive out of order.
//! A reader thread drains pending RPCs on EOF. Neither service opens an IPC port.
use crate::{
    storage::{err, Store},
    tools,
};
use serde::Deserialize;
use serde_json::{json, Value};
use std::{
    collections::HashMap,
    fs,
    io::{BufRead, BufReader, Write},
    path::{Path, PathBuf},
    process::{Child, ChildStdin, Command, Stdio},
    sync::{mpsc, Arc, Mutex},
    thread,
    time::Duration,
};

#[derive(Default)]
pub struct Transport {
    worker: Mutex<Option<Worker>>,
}
#[derive(Deserialize, Debug)]
pub struct Reply {
    id: u64,
    #[serde(default)]
    pub result: Value,
    error: Option<String>,
    #[serde(default)]
    pub add: Vec<PathBuf>,
    #[serde(default)]
    pub remove: Vec<PathBuf>,
}
type Pending = Arc<Mutex<HashMap<u64, mpsc::Sender<Result<Reply, String>>>>>;
struct Worker {
    child: Child,
    stdin: Option<ChildStdin>,
    pending: Pending,
    seq: u64,
    programs: Programs,
}
#[derive(PartialEq, Eq)]
struct Programs {
    node: PathBuf,
    cli: Option<PathBuf>,
    entry: PathBuf,
}
impl Drop for Worker {
    fn drop(&mut self) {
        // EOF lets the trigger service stop listeners and release its SQLite
        // owner lock before this process exits or the runtime is changed.
        drop(self.stdin.take());
        for _ in 0..50 {
            if matches!(self.child.try_wait(), Ok(Some(_))) {
                return;
            }
            thread::sleep(Duration::from_millis(30))
        }
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

type Events = Box<dyn Fn(Value) + Send>;
fn reader(stream: impl std::io::Read, pending: Pending, events: Option<Events>) {
    let mut input = BufReader::new(stream);
    let mut line = String::new();
    loop {
        line.clear();
        match input.read_line(&mut line) {
            Ok(0) | Err(_) => break,
            _ => {}
        }
        if let Some(callback) = &events {
            if !line.starts_with("{\"id\":") && line.contains("\"event\"") {
                if let Ok(e) = serde_json::from_str::<Value>(&line) {
                    if e["event"].is_string() {
                        callback(e);
                        continue;
                    }
                }
            }
        }
        if let Ok(reply) = serde_json::from_str::<Reply>(&line) {
            if let Some(tx) = pending.lock().unwrap().remove(&reply.id) {
                let _ = tx.send(Ok(reply));
            }
        }
    }
    for (_, tx) in pending.lock().unwrap().drain() {
        let _ = tx.send(Err(
            "本机服务已退出。请检查安装包，开发环境需 Node.js 24 LTS。".into(),
        ));
    }
}

impl Worker {
    fn start(programs: Programs, data: &Path, events: Option<Events>) -> Result<Self, String> {
        let home = data.join("panel-state");
        fs::create_dir_all(&home).map_err(err)?;
        let mut cmd = Command::new(&programs.node);
        cmd.arg(&programs.entry)
            .current_dir(data)
            .env("WF_DATA_DIR", data.join("workflows"))
            .env("DSH_HOME", home)
            .env("PATH", tools::search_path())
            .env("GIT_TERMINAL_PROMPT", "0")
            .env_remove("SPECRUNE_BIN")
            .env_remove("SPECRUNE_BIN_APP")
            .env_remove("DSH_SESSION_ID")
            .env_remove("CODEX_THREAD_ID")
            .env_remove("NODE_OPTIONS")
            .env_remove("NODE_PATH")
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::inherit());
        if let Some(cli) = &programs.cli {
            cmd.env("SPECRUNE_BIN_APP", cli);
        }
        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            cmd.creation_flags(0x08000000);
        }
        let mut child = cmd.spawn().map_err(|e| format!("无法启动本机服务 {e}"))?;
        let stdin = child.stdin.take().unwrap();
        let output = child.stdout.take().unwrap();
        let pending = Pending::default();
        let queue = pending.clone();
        thread::spawn(move || reader(output, queue, events));
        Ok(Self {
            child,
            stdin: Some(stdin),
            pending,
            seq: 0,
            programs,
        })
    }
}
impl Transport {
    #[cfg(test)]
    pub fn pid(&self) -> u32 {
        self.worker.lock().unwrap().as_ref().unwrap().child.id()
    }
    pub fn send(
        &self,
        store: &Store,
        entry: &Path,
        mut msg: Value,
        events: Option<Events>,
    ) -> Result<Reply, String> {
        let programs = Programs {
            node: store.program("node")?,
            cli: store.program("specrune").ok(),
            entry: entry.to_owned(),
        };
        let (tx, rx) = mpsc::channel();
        let (pending, id) = {
            let mut guard = self.worker.lock().unwrap();
            if let Some(worker) = guard.as_mut() {
                if worker.child.try_wait().map_err(err)?.is_some() {
                    *guard = None
                } else if programs != worker.programs {
                    if !worker.pending.lock().unwrap().is_empty() {
                        return Err("本机服务仍有请求执行中，请稍后重试".into());
                    }
                    *guard = None;
                }
            }
            if guard.is_none() {
                *guard = Some(Worker::start(programs, &store.data, events)?)
            }
            let w = guard.as_mut().unwrap();
            w.seq += 1;
            let id = w.seq;
            msg["id"] = json!(id);
            w.pending.lock().unwrap().insert(id, tx);
            if let Err(e) = writeln!(w.stdin.as_mut().expect("live worker"), "{msg}") {
                w.pending.lock().unwrap().remove(&id);
                return Err(format!("无法与本机服务通信 {e}"));
            }
            (w.pending.clone(), id)
        };
        let reply = rx.recv_timeout(Duration::from_secs(1350)).map_err(|_| {
            pending.lock().unwrap().remove(&id);
            "本机服务未及时响应，请检查执行记录".to_string()
        })??;
        if let Some(e) = &reply.error {
            return Err(e.clone());
        }
        Ok(reply)
    }
}
