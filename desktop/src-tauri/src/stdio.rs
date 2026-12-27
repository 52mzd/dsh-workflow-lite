//! Private, bidirectional JSON lines for a native shell. The reader must keep
//! draining dialog answers while commands are waiting for the user.
use crate::{
    commands::{confirm_stop, Dialogs, Host},
    storage::{err, Store},
};
use serde::{de::DeserializeOwned, Deserialize};
use serde_json::{json, Value};
use std::{
    collections::HashMap,
    io::{self, BufRead, Write},
    path::PathBuf,
    sync::{
        atomic::{AtomicBool, AtomicU64, Ordering},
        mpsc, Mutex,
    },
    thread,
};

type Reply = Result<Value, String>;

#[derive(Deserialize)]
struct Request {
    id: u64,
    cmd: String,
    args: Value,
}

fn write(message: Value) -> Result<(), String> {
    writeln!(io::stdout().lock(), "{message}").map_err(err)
}

fn reply(id: u64, response: Reply) {
    // Move the result into its envelope. A workflow bundle can be hundreds
    // of megabytes and json! would serialize the entire Value a second time.
    let mut message = json!({"id": id});
    match response {
        Ok(result) => message["result"] = result,
        Err(error) => message["error"] = Value::String(error),
    }
    let _ = write(message);
}

#[derive(Default)]
struct Shell {
    next: AtomicU64,
    closed: AtomicBool,
    pending: Mutex<HashMap<u64, mpsc::Sender<Reply>>>,
}

impl Shell {
    fn ask<T: DeserializeOwned>(&self, mut question: Value) -> Result<T, String> {
        let id = self.next.fetch_add(1, Ordering::Relaxed) + 1;
        question["dialog"] = json!(id);
        let (tx, rx) = mpsc::channel();
        {
            let mut pending = self.pending.lock().unwrap();
            if self.closed.load(Ordering::Acquire) {
                return Err("桌面窗口已关闭".into());
            }
            pending.insert(id, tx);
        }
        if let Err(error) = write(question) {
            self.pending.lock().unwrap().remove(&id);
            return Err(error);
        }
        let answer = rx.recv().map_err(|_| "桌面窗口已关闭")??;
        serde_json::from_value(answer).map_err(err)
    }

    fn answer(&self, id: u64, mut msg: Value) {
        if let Some(tx) = self.pending.lock().unwrap().remove(&id) {
            let response = match msg["error"].as_str() {
                Some(error) => Err(error.to_owned()),
                None => Ok(msg["result"].take()),
            };
            let _ = tx.send(response);
        }
    }
}

impl Dialogs for Shell {
    fn folder(&self, title: &str) -> Result<Option<PathBuf>, String> {
        self.ask(json!({"kind":"folder","title":title}))
    }
    fn file(&self, title: &str) -> Result<Option<PathBuf>, String> {
        self.ask(json!({"kind":"file","title":title}))
    }
    fn save(&self, name: &str, _json_only: bool) -> Result<Option<PathBuf>, String> {
        self.ask(json!({"kind":"save","name":name}))
    }
    fn confirm(
        &self,
        title: &str,
        message: &str,
        accept: &str,
        cancel: &str,
    ) -> Result<bool, String> {
        self.ask(json!({"kind":"confirm","title":title,"message":message,"accept":accept,"cancel":cancel}))
    }
}

fn serve(host: &Host, shell: &Shell, input: impl BufRead) -> Result<(), String> {
    // Bound concurrent operations without blocking a dialog response behind
    // a full request queue. Response IDs, never arrival order, pair replies.
    let (tx, rx) = mpsc::sync_channel::<Request>(128);
    let rx = Mutex::new(rx);
    let (quit, requests) = mpsc::sync_channel::<u64>(1);
    thread::scope(|scope| {
        // Quit may itself need a native confirmation. Serialize it separately
        // so it waits for neither ordinary workers nor the pipe reader.
        scope.spawn(move || {
            for id in requests {
                if shell.closed.load(Ordering::Acquire) {
                    return;
                }
                reply(id, host.prepare_quit(shell).map(Value::Bool));
            }
        });
        for _ in 0..8 {
            scope.spawn(|| loop {
                let Ok(req) = rx.lock().unwrap().recv() else {
                    return;
                };
                if shell.closed.load(Ordering::Acquire) {
                    return;
                }
                reply(req.id, host.call(shell, req.cmd, req.args));
            });
        }
        for line in input.lines() {
            let Ok(line) = line else { break };
            let Ok(msg) = serde_json::from_str::<Value>(&line) else {
                eprintln!("无效的桌面消息");
                continue;
            };
            if let Some(id) = msg["dialog"].as_u64() {
                shell.answer(id, msg);
                continue;
            }
            let id = msg["id"].as_u64().unwrap_or_default();
            match serde_json::from_value::<Request>(msg) {
                Ok(req) if req.cmd == "prepare_quit" => {
                    if quit.try_send(id).is_err() {
                        reply(id, Err("正在处理退出请求。".into()));
                    }
                }
                Ok(req) => {
                    if tx.try_send(req).is_err() {
                        reply(id, Err("本机服务繁忙，请稍后重试。".into()));
                    }
                }
                Err(error) => reply(id, Err(err(error))),
            }
        }
        // Closing the reader cancels queued commands and drops all waiters.
        // A worker arriving at ask() later observes the same closed flag.
        shell.closed.store(true, Ordering::Release);
        drop(quit);
        drop(tx);
        shell.pending.lock().unwrap().clear();
        host.jobs.stop_all();
    });
    confirm_stop(&host.jobs, || Ok(true)).map(|_| ())
}

pub fn run() -> Result<(), String> {
    let mut args = std::env::args_os().skip(1).map(PathBuf::from);
    let data = args
        .next()
        .filter(|p| p.is_absolute())
        .ok_or("缺少数据目录")?;
    let resources = args
        .next()
        .filter(|p| p.is_absolute())
        .ok_or("缺少资源目录")?;
    let locks = args
        .next()
        .filter(|p| p.is_absolute())
        .ok_or("缺少写锁目录")?;
    let host = Host::new(Store::with_locks(data, locks)?, &resources, args.next())?;
    serve(&host, &Shell::default(), io::stdin().lock())
}
