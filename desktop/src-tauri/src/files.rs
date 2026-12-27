//! System open/reveal and save-as for upstream pack and plan downloads.
use crate::commands::Dialogs;
use crate::storage::{err, Store};
use base64::{engine::general_purpose::STANDARD, Engine};
use std::{
    io::Write,
    path::{Path, PathBuf},
    process::{Command, Stdio},
};

fn open(path: &Path, reveal: bool) -> Result<bool, String> {
    #[cfg(target_os = "macos")]
    let mut command = Command::new("/usr/bin/open");
    #[cfg(target_os = "macos")]
    {
        if reveal {
            command.arg("-R");
        }
        command.arg(path);
    }
    #[cfg(windows)]
    let mut command = Command::new(
        std::env::var_os("SystemRoot")
            .map(PathBuf::from)
            .ok_or("系统目录不可用")?
            .join("explorer.exe"),
    );
    #[cfg(windows)]
    {
        if reveal {
            command.arg("/select,");
        }
        command.arg(path);
    }
    #[cfg(target_os = "linux")]
    let mut command = Command::new("xdg-open");
    #[cfg(target_os = "linux")]
    command.arg(if reveal {
        path.parent().unwrap_or(path)
    } else {
        path
    });
    // The launcher must never inherit the desktop host's private command pipe.
    let mut child = command
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .spawn()
        .map_err(err)?;
    std::thread::spawn(move || {
        let _ = child.wait();
    });
    Ok(true)
}

pub fn workflow_file(data: &Store, path: PathBuf, action: String) -> Result<bool, String> {
    let path = dunce::canonicalize(path).map_err(err)?;
    if !path.starts_with(&data.data)
        && !data
            .settings()
            .recent
            .iter()
            .any(|p| path.starts_with(p) && data.trusted(p).is_ok())
    {
        return Err("请先打开文件所在工作区".into());
    }
    if action == "reveal" {
        return open(&path, true);
    }
    let ext = path
        .extension()
        .and_then(|s| s.to_str())
        .unwrap_or_default()
        .to_ascii_lowercase();
    if action != "open"
        || !path.is_file()
        || !matches!(
            ext.as_str(),
            "txt"
                | "md"
                | "csv"
                | "json"
                | "jsonl"
                | "yaml"
                | "yml"
                | "log"
                | "png"
                | "jpg"
                | "jpeg"
                | "webp"
                | "gif"
                | "pdf"
                | "avif"
                | "bmp"
                | "mp4"
                | "mov"
                | "wav"
                | "mp3"
                | "rtf"
                | "docx"
                | "xlsx"
                | "pptx"
                | "toml"
                | "xml"
                | "ts"
                | "tsx"
                | "rs"
                | "py"
                | "css"
        )
    {
        return Err("此类型请先在文件管理器中显示，再选择程序打开。".into());
    }
    open(&path, false)
}

pub fn workflow_save(ui: &dyn Dialogs, name: &str, data: &str) -> Result<Option<String>, String> {
    let name = Path::new(name)
        .file_name()
        .and_then(|n| n.to_str())
        .ok_or("缺少文件名")?;
    if data.len() > 300 * 1024 * 1024 {
        return Err("导出包过大".into());
    }
    let Some(path) = ui.save(name, false)? else {
        return Ok(None);
    };
    let extension = path
        .extension()
        .and_then(|s| s.to_str())
        .unwrap_or_default()
        .to_ascii_lowercase();
    if path.is_symlink() || !matches!(extension.as_str(), "zip" | "md" | "json") {
        return Err("请选择 ZIP、Markdown 或 JSON 文件".into());
    }
    let mut out = tempfile::NamedTempFile::new_in(path.parent().ok_or("无效路径")?).map_err(err)?;
    out.write_all(&STANDARD.decode(data).map_err(err)?)
        .map_err(err)?;
    out.flush().map_err(err)?;
    out.persist(&path).map_err(err)?;
    Ok(Some(
        path.file_name()
            .ok_or("缺少文件名")?
            .to_string_lossy()
            .into_owned(),
    ))
}

pub fn export_flow(ui: &dyn Dialogs, text: &str) -> Result<bool, String> {
    if text.len() > 8 * 1024 * 1024 {
        return Err("工作流文件过大".into());
    }
    let doc: serde_json::Value = serde_json::from_str(text).map_err(err)?;
    let Some(path) = ui.save("workflow.json", true)? else {
        return Ok(false);
    };
    if path
        .extension()
        .is_none_or(|ext| !ext.eq_ignore_ascii_case("json"))
        || path.is_symlink()
    {
        return Err("请另存为普通 JSON 文件".into());
    }
    crate::storage::write_json(&path, &doc)?;
    Ok(true)
}
