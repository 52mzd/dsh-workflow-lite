//! Use the public SpecRune CLI for every mutation. Never rewrite a session
//! pointer, bypass the context/decomposition checks or activate on create.
use super::{
    bindings::context_key,
    project::{context_path, json, plain_dir, regular, single_name, Project},
};
use crate::tools;
use serde_json::Value;
use std::{
    env, fs,
    io::{self, Read},
    path::Path,
    process::{Command, Stdio},
    sync::mpsc,
    thread,
    time::{Duration, Instant},
};

const LIMIT: u64 = 1024 * 1024;
const TIMEOUT: Duration = Duration::from_secs(45);

/// Drain both pipes while the CLI runs. Neither a verbose task hook nor
/// a grandchild inheriting its pipes should hold the dispatch queue forever.
fn pipe(stream: impl Read + Send + 'static) -> mpsc::Receiver<io::Result<Vec<u8>>> {
    let (tx, rx) = mpsc::channel();
    thread::spawn(move || {
        let mut buf = Vec::new();
        let result = stream.take(LIMIT + 1).read_to_end(&mut buf).map(|_| buf);
        let _ = tx.send(result);
    });
    rx
}

fn command(program: &Path, project: &Project, args: &[&str]) -> Result<Value, String> {
    if !tools::executable(program) {
        return Err("找不到可执行的 SpecRune，请检查客户端设置。".into());
    }
    let paths = tools::search_path();
    let dirs = program
        .parent()
        .map(Path::to_owned)
        .into_iter()
        .chain(env::split_paths(&paths));
    let mut cmd = Command::new(program);
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        cmd.creation_flags(0x08000000); // CREATE_NO_WINDOW
    }
    let mut child = cmd
        .args(args)
        .current_dir(&project.root)
        .env("PATH", env::join_paths(dirs).unwrap_or(paths))
        .env("NO_COLOR", "1")
        .env("GIT_TERMINAL_PROMPT", "0")
        .env_remove("DSH_SESSION_ID")
        .env_remove("CODEX_THREAD_ID")
        .env_remove("SPECRUNE_CONTEXT_ID")
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .map_err(|e| format!("无法启动 SpecRune：{e}"))?;
    let stdout = pipe(child.stdout.take().expect("stdout is piped"));
    let stderr = pipe(child.stderr.take().expect("stderr is piped"));
    let deadline = Instant::now() + TIMEOUT;
    let status = loop {
        match child.try_wait() {
            Ok(Some(status)) => break status,
            Ok(None) if Instant::now() < deadline => thread::sleep(Duration::from_millis(20)),
            other => {
                let _ = child.kill();
                let _ = child.wait();
                return Err(match other {
                    Err(e) => format!("无法等待 SpecRune：{e}"),
                    _ => "SpecRune 执行超时，请先刷新任务再重试。".to_string(),
                });
            }
        }
    };
    let receive = |rx: mpsc::Receiver<io::Result<Vec<u8>>>| {
        rx.recv_timeout(deadline.saturating_duration_since(Instant::now()))
            .map_err(|_| "读取 SpecRune 输出超时。".to_string())?
            .map_err(|e| format!("无法读取 SpecRune 输出：{e}"))
    };
    let output = receive(stdout)?;
    let error = receive(stderr)?;
    if !status.success() {
        let msg: String = String::from_utf8_lossy(&error)
            .trim()
            .chars()
            .take(4096)
            .collect();
        return Err(if msg.is_empty() {
            format!("SpecRune 执行失败（{status}）。")
        } else {
            msg
        });
    }
    if output.len() as u64 > LIMIT {
        return Err("SpecRune 输出超过 1 MiB。".into());
    }
    serde_json::from_slice(&output)
        .map_err(|_| "SpecRune 没有返回有效的 JSON，请检查 CLI 版本。".into())
}

/// Existing command inputs must be ordinary files; missing directories (e.g.
/// an uninitialized .runtime) may be created by the CLI itself.
fn check_entry(path: &Path, directory: bool) -> Result<(), String> {
    match fs::symlink_metadata(path) {
        Err(e) if e.kind() == io::ErrorKind::NotFound => Ok(()),
        Ok(_) if directory && plain_dir(path) => Ok(()),
        Ok(_) if !directory && regular(path).is_some() => Ok(()),
        _ => Err(format!("SpecRune 路径无效或包含链接：{}", path.display())),
    }
}

fn writable(root: &Path) -> Result<Project, String> {
    let project = Project::open(root)?;
    for name in ["config.yaml", ".developer"] {
        check_entry(&project.spec.join(name), false)?;
    }
    Ok(project)
}

fn active(root: &Path, task: &str) -> Result<Project, String> {
    let project = writable(root)?;
    let dir = project.tasks.join(task);
    if !single_name(task)
        || task == "archive"
        || !plain_dir(&dir)
        || !json(&dir.join("task.json")).is_some_and(|v| v.is_object())
    {
        return Err("请选择有效的未归档任务。".into());
    }
    for name in [
        "prd.md",
        "design.md",
        "implement.md",
        "review.md",
        "implement.jsonl",
        "check.jsonl",
    ] {
        check_entry(&dir.join(name), false)?;
    }
    Ok(project)
}

pub fn create(program: &Path, root: &Path, title: &str) -> Result<String, String> {
    let title = title.trim();
    if title.is_empty() || title.chars().count() > 256 || title.chars().any(char::is_control) {
        return Err("请输入 1 到 256 个字符的单行任务标题。".into());
    }
    let project = writable(root)?;
    // SpecRune requires an ASCII slug. Keep an English hint when available,
    // adding a short unique suffix for CJK titles and same-day duplicates.
    let hint = title
        .split(|c: char| !c.is_ascii_alphanumeric())
        .filter(|s| !s.is_empty())
        .take(5)
        .collect::<Vec<_>>()
        .join("-")
        .to_ascii_lowercase();
    let hint = hint
        .get(..hint.len().min(42))
        .unwrap_or("")
        .trim_end_matches('-');
    let suffix = uuid::Uuid::new_v4().simple().to_string();
    let slug = if hint.is_empty() {
        format!("task-{}", &suffix[..10])
    } else {
        format!("wf-{hint}-{}", &suffix[..8])
    };
    let json = command(
        program,
        &project,
        &[
            "task",
            "create",
            "--repo",
            ".",
            "--json",
            "--no-start",
            "--slug",
            &slug,
            &format!("--description={title}"),
            "--",
            title,
        ],
    )?;
    json["dirName"]
        .as_str()
        .filter(|id| single_name(id) && plain_dir(&project.tasks.join(id)))
        .map(str::to_owned)
        .ok_or_else(|| "SpecRune 没有返回新任务目录，请刷新任务列表。".into())
}

pub fn explain(program: &Path, root: &Path, task: &str, reason: &str) -> Result<(), String> {
    let reason = reason.trim();
    if reason.is_empty() || reason.len() > 4096 {
        return Err("请填写不拆分理由，长度不超过 4096 字节。".into());
    }
    let project = active(root, task)?;
    let reference = format!(".specrune/tasks/{task}");
    let reply = command(
        program,
        &project,
        &[
            "task",
            "set-decompose",
            "--repo",
            ".",
            "--json",
            "--",
            &reference,
            reason,
        ],
    )?;
    if reply["ok"] != true {
        return Err("SpecRune 未确认写入不拆分理由。".into());
    }
    Ok(())
}

pub fn add_context(
    program: &Path,
    root: &Path,
    task: &str,
    role: &str,
    path: &str,
    reason: &str,
) -> Result<(), String> {
    if !matches!(role, "implement" | "check") {
        return Err("请选择 implement 或 check 清单。".into());
    }
    if reason.len() > 4096 {
        return Err("上下文说明不能超过 4096 字节。".into());
    }
    let project = active(root, task)?;
    let reference = format!(".specrune/tasks/{task}");
    let relative = context_path(&project.root, path)?;
    let result = command(
        program,
        &project,
        &[
            "task",
            "add-context",
            "--repo",
            ".",
            "--json",
            "--",
            &reference,
            role,
            &relative,
            reason.trim(),
        ],
    )?;
    if result["file"] != relative || (result["added"] != true && result["already"] != true) {
        return Err("SpecRune 未确认上下文条目，请刷新任务。".into());
    }
    Ok(())
}

pub fn bind(
    program: &Path,
    root: &Path,
    task: &str,
    host: &str,
    session: &str,
) -> Result<(), String> {
    let project = active(root, task)?;
    let key = context_key(host, session)?;
    let runtime = project.spec.join(".runtime");
    let sessions = runtime.join("sessions");
    check_entry(&runtime, true)?;
    check_entry(&sessions, true)?;
    let pointer = sessions.join(format!("{key}.json"));
    check_entry(&pointer, false)?;
    if let Some(id) = key.strip_prefix("dsh_") {
        check_entry(&sessions.join(format!("dsh_session-{id}.json")), false)?;
    }
    let reference = format!(".specrune/tasks/{task}");
    let reply = command(
        program,
        &project,
        &[
            "task",
            "start",
            "--repo",
            ".",
            "--json",
            "--context-key",
            &key,
            &reference,
        ],
    )?;
    if reply["degraded"] != false
        || reply["taskRef"] != reference
        || !plain_dir(&runtime)
        || !plain_dir(&sessions)
        || !json(&pointer).is_some_and(|data| data["current_task"] == reference)
    {
        return Err("SpecRune 未确认当前会话的任务绑定，已停止派发。".into());
    }
    Ok(())
}

/// The CLI creates a SpecRune snapshot, so compile only for a requested run.
/// A short slug can return a successful response containing the wrong context.
/// Require the response to name the exact task and requested role.
pub fn context(program: &Path, root: &Path, task: &str, role: &str) -> Result<String, String> {
    if !matches!(role, "implement" | "check" | "research") {
        return Err("请选择 implement、check 或 research 角色。".into());
    }
    let project = active(root, task)?;
    let state = project.spec.join(".state");
    check_entry(&state, true)?;
    check_entry(&state.join("snapshots"), true)?;
    check_entry(&state.join("snapshots/index.json"), false)?;
    let reference = format!(".specrune/tasks/{task}");
    let reply = command(
        program,
        &project,
        &[
            "context", "compile", "--repo", ".", "--role", role, "--task", &reference,
        ],
    )?;
    let text = reply["context"].as_str().unwrap_or_default().trim();
    if reply["task"] != reference || reply["role"] != role || text.is_empty() {
        return Err("SpecRune 没有返回所选任务和角色的上下文。".into());
    }
    let warnings: Vec<_> = reply["warnings"]
        .as_array()
        .into_iter()
        .flatten()
        .filter_map(Value::as_str)
        .filter(|msg| !text.contains(msg))
        .collect();
    Ok(if warnings.is_empty() {
        text.to_owned()
    } else {
        format!("[SpecRune] {}\n\n{text}", warnings.join("\n"))
    })
}
