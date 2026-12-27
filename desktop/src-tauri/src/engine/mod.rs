//! One isolated CLI process per managed turn. Neither a turn finishing nor a
//! tool succeeding decides a SpecRune task's status. That belongs to SpecRune.
mod codex;
mod dsh;
mod questions;
mod stdio;

pub use questions::{InputQuestion, InputReply, QUESTION_TIMEOUT};
use serde_json::Value;
use std::{
    path::PathBuf,
    sync::{
        atomic::{AtomicBool, Ordering},
        Arc,
    },
};
use stdio::Rpc;

pub struct Request {
    pub program: PathBuf,
    pub host: String,
    pub cwd: PathBuf,
    pub prompt: String,
    pub resume: Option<String>,
    pub model: Option<String>,
    pub provider: Option<String>,
}

#[derive(Debug)]
pub enum Event {
    Session(String),
    /// The CLI has accepted the prompt. Binding alone precedes submission.
    Accepted,
    /// Text fragments in delivery order. Never includes reasoning or tool payloads.
    Text(String),
    Activity(String),
    Input(Vec<InputQuestion>, std::sync::mpsc::Sender<InputReply>),
    InputClosed(&'static str),
    InputWarning(&'static str),
}

/// Blocking call for a worker thread. Session is emitted synchronously before
/// submitting any prompt so a rejected binding cannot accidentally start work.
/// The approval callback must observe cancellation while waiting for input.
pub fn run(
    req: Request,
    cancel: Arc<AtomicBool>,
    mut emit: impl FnMut(Event) -> Result<(), String>,
    mut approve: impl FnMut(String) -> bool,
) -> Result<(), String> {
    if cancel.load(Ordering::Acquire) {
        return Err("已取消".into());
    }
    if req.prompt.trim().is_empty() || req.prompt.len() > 1_048_576 {
        return Err("执行内容为空或超过 1 MiB".into());
    }
    let mut ui = Ui {
        emit: &mut emit,
        approve: &mut approve,
        cancel: &cancel,
        pending: None,
    };
    let result = match req.host.as_str() {
        "codex" => codex::run(
            &req,
            &mut Rpc::open(&req, &["app-server", "--listen", "stdio://"], &cancel)?,
            &mut ui,
        ),
        "dsh" => dsh::run(
            &req,
            &mut Rpc::open(&req, &["--profile", "sdk"], &cancel)?,
            &mut ui,
        ),
        _ => Err("不支持此客户端".into()),
    };
    ui.close_input("客户端已结束提问")?;
    result
}

struct Ui<'a> {
    emit: &'a mut dyn FnMut(Event) -> Result<(), String>,
    approve: &'a mut dyn FnMut(String) -> bool,
    cancel: &'a AtomicBool,
    pending: Option<questions::Pending>,
}

impl Ui<'_> {
    fn accepted(&mut self) -> Result<(), String> {
        (self.emit)(Event::Accepted)
    }

    fn bind(&mut self, session: &str) -> Result<(), String> {
        (self.emit)(Event::Session(session.into()))?;
        if self.cancel.load(Ordering::Acquire) {
            return Err("已取消".into());
        }
        Ok(())
    }

    fn text(&mut self, mut text: &str) -> Result<(), String> {
        // Bound each delivery; the run log keeps a rolling tail for handoff.
        // A per-turn cut-off would discard the final answer on a long turn.
        while !text.is_empty() {
            let mut n = text.len().min(16 * 1024);
            while !text.is_char_boundary(n) {
                n -= 1;
            }
            (self.emit)(Event::Text(text[..n].to_string()))?;
            text = &text[n..];
        }
        Ok(())
    }

    fn command(&mut self, command: &str) -> Result<(), String> {
        if let Some(id) = phase_step(command) {
            self.activity(&format!("SpecRune · {id}"))?;
        }
        Ok(())
    }

    fn activity(&mut self, text: &str) -> Result<(), String> {
        (self.emit)(Event::Activity(short(text)))
    }

    fn input_warning(&mut self, reason: &'static str) -> Result<(), String> {
        (self.emit)(Event::InputWarning(reason))
    }

    // Do not approve truncated commands or accept a decision after cancellation.
    fn confirm(&mut self, message: String) -> bool {
        if self.pending.is_some() {
            let _ = self.input_warning("已拒绝同时到达的审批请求，请先处理当前问题");
            return false;
        }
        message.len() <= 16_384
            && !self.cancel.load(Ordering::Acquire)
            && (self.approve)(message)
            && !self.cancel.load(Ordering::Acquire)
    }
}

// Match a complete command only. Codex sometimes reports its shell's literal
// argv wrapper. Never infer steps from prose, quoted examples or command lists.
fn phase_step(raw: &str) -> Option<&str> {
    let raw = raw.trim();
    if raw.len() > 512 || raw.contains(['\r', '\n']) {
        return None;
    }
    let mut command = raw;
    if let Some((shell, args)) = raw.split_once(" -lc ") {
        if !matches!(
            shell,
            "/bin/zsh" | "/bin/bash" | "/bin/sh" | "zsh" | "bash" | "sh"
        ) {
            return None;
        }
        command = args.strip_prefix('\'')?.strip_suffix('\'')?;
    }
    let mut words = command.split_ascii_whitespace();
    for expected in ["specrune", "context", "--mode", "phase", "--step"] {
        if words.next()? != expected {
            return None;
        }
    }
    let id = words.next()?;
    let (phase, step) = id.split_once('.')?;
    let digits = |s: &str| !s.is_empty() && s.bytes().all(|b| b.is_ascii_digit());
    (words.next().is_none() && digits(phase) && digits(step)).then_some(id)
}

fn field<'a>(value: &'a Value, key: &str) -> Option<&'a str> {
    value[key].as_str().filter(|s| !s.trim().is_empty())
}

fn short(text: &str) -> String {
    text.chars().take(1024).collect()
}

#[cfg(test)]
pub(crate) mod tests;
