//! Newline-framed RPC. Only DSH emits the jsonrpc version field. Keep a
//! bounded number of raw frames queued even when waiting on human approval.
use super::{field, short, Request};
use serde_json::{json, Value};
use std::{
    env,
    io::{BufRead, BufReader, Read, Write},
    process::{Child, Command, Stdio},
    sync::{
        atomic::{AtomicBool, Ordering},
        mpsc::{self, Receiver, RecvTimeoutError, SyncSender},
    },
    thread,
    time::{Duration, Instant},
};

const MAX_FRAME: u64 = 16 * 1024 * 1024;
const HANDSHAKE_TIMEOUT: Duration = Duration::from_secs(90);

pub(super) struct Rpc<'a> {
    child: Child,
    frames: Receiver<Result<Vec<u8>, String>>,
    stdin: Option<SyncSender<Vec<u8>>>,
    next_id: u32,
    dsh: bool,
    cancel: &'a AtomicBool,
}

impl<'a> Rpc<'a> {
    pub fn open(req: &Request, args: &[&str], cancel: &'a AtomicBool) -> Result<Self, String> {
        let mut cmd = Command::new(&req.program);
        cmd.args(args)
            .current_dir(&req.cwd)
            // Never attribute an app-managed turn to the terminal that launched this app.
            .env_remove("DSH_SESSION_ID")
            .env_remove("CODEX_THREAD_ID")
            .env_remove("SPECRUNE_CONTEXT_ID")
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::null());
        // Give Finder-launched clients the same PATH used for tool discovery.
        let search = crate::tools::search_path();
        let dirs = req
            .program
            .parent()
            .into_iter()
            .map(|p| p.to_path_buf())
            .chain(env::split_paths(&search));
        cmd.env("PATH", env::join_paths(dirs).unwrap_or(search));
        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            cmd.creation_flags(0x08000000); // CREATE_NO_WINDOW
        }
        let mut child = cmd
            .spawn()
            .map_err(|e| format!("无法启动 {}，请检查客户端路径和运行环境。{e}", req.host))?;
        let stdout = child.stdout.take().expect("piped stdout");
        let (tx, frames) = mpsc::sync_channel(2);
        let errors = tx.clone();
        thread::spawn(move || {
            let mut reader = BufReader::new(stdout);
            loop {
                let frame = read_frame(&mut reader);
                let eof = frame.is_err();
                if tx.send(frame).is_err() || eof {
                    break;
                }
            }
        });
        // An unresponsive client may not drain stdin. Do not block the worker
        // on a large prompt, otherwise stop_run cannot interrupt that wait.
        let mut input = child.stdin.take().expect("piped stdin");
        let (stdin, writes) = mpsc::sync_channel::<Vec<u8>>(16);
        thread::spawn(move || {
            for bytes in writes {
                if let Err(e) = input.write_all(&bytes) {
                    let _ = errors.send(Err(format!("客户端管道写入失败。{e}")));
                    break;
                }
            }
        });
        Ok(Self {
            child,
            stdin: Some(stdin),
            frames,
            next_id: 0,
            dsh: req.host == "dsh",
            cancel,
        })
    }

    pub fn send(&mut self, mut frame: Value) -> Result<(), String> {
        if self.dsh {
            frame["jsonrpc"] = json!("2.0");
        }
        let mut bytes = serde_json::to_vec(&frame).map_err(|e| e.to_string())?;
        bytes.push(b'\n');
        self.stdin
            .as_ref()
            .expect("piped stdin")
            .try_send(bytes)
            .map_err(|_| "客户端输入管道不可用或队列已满".to_string())
    }

    pub fn request(&mut self, method: &str, params: Value) -> Result<u32, String> {
        self.next_id += 1;
        self.send(json!({"id": self.next_id, "method":method, "params":params}))?;
        Ok(self.next_id)
    }

    // Only for startup, before any task is bound. Never grant privileges here.
    pub fn handshake(&mut self, method: &str, params: Value) -> Result<Value, String> {
        let id = self.request(method, params)?;
        let deadline = Instant::now() + HANDSHAKE_TIMEOUT;
        loop {
            if Instant::now() >= deadline {
                return Err("客户端启动超时".into());
            }
            let Some(frame) = self.poll()? else {
                continue;
            };
            if frame.get("method").is_some() {
                if let Some(server_id) = frame.get("id") {
                    self.unsupported(server_id)?;
                }
            } else if frame["id"] == id {
                return frame
                    .get("result")
                    .cloned()
                    .ok_or_else(|| format!("{method} 缺少响应结果"));
            }
        }
    }

    pub fn unsupported(&mut self, id: &Value) -> Result<(), String> {
        self.send(json!({"id":id,"error":{"code":-32601,"message":"Method not supported"}}))
    }

    // Yield regularly so the same worker can handle answers and server withdrawals.
    pub fn poll(&mut self) -> Result<Option<Value>, String> {
        if self.cancel.load(Ordering::Acquire) {
            return Err("已取消".into());
        }
        let bytes = match self.frames.recv_timeout(Duration::from_millis(100)) {
            Ok(frame) => frame?,
            Err(RecvTimeoutError::Timeout) => return Ok(None),
            Err(RecvTimeoutError::Disconnected) => return Err("客户端已退出".into()),
        };
        let Ok(frame) = serde_json::from_slice::<Value>(&bytes) else {
            return Ok(None);
        };
        if !frame["error"].is_null() && frame.get("method").is_none() {
            return Err(short(
                field(&frame["error"], "message").unwrap_or("客户端调用失败"),
            ));
        }
        Ok(Some(frame))
    }
}

fn read_frame(reader: &mut impl BufRead) -> Result<Vec<u8>, String> {
    let mut line = Vec::new();
    let size = reader
        .take(MAX_FRAME + 1)
        .read_until(b'\n', &mut line)
        .map_err(|e| e.to_string())?;
    if size == 0 {
        return Err("客户端意外退出，请检查路径、版本和运行环境".into());
    }
    if size as u64 > MAX_FRAME {
        return Err("客户端单条消息超过 16 MiB".into());
    }
    Ok(line)
}

impl Drop for Rpc<'_> {
    fn drop(&mut self) {
        // EOF is the documented graceful close for both servers. Reap the
        // child even on protocol errors, failed binding and early cancellation.
        drop(self.stdin.take());
        let end = Instant::now() + Duration::from_secs(2);
        while Instant::now() < end {
            if matches!(self.child.try_wait(), Ok(Some(_))) {
                return;
            }
            thread::sleep(Duration::from_millis(20));
        }
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}
