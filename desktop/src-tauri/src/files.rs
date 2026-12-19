//! System open/reveal and save-as for upstream pack and plan downloads.
use crate::storage::{err, Store};
use base64::{engine::general_purpose::STANDARD, Engine};
use std::{
    io::Write,
    path::{Path, PathBuf},
    process::Command,
    sync::Arc,
};
use tauri::{AppHandle, State};
use tauri_plugin_dialog::DialogExt;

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
    let mut child = command.spawn().map_err(err)?;
    std::thread::spawn(move || {
        let _ = child.wait();
    });
    Ok(true)
}
#[tauri::command]
pub async fn workflow_file(
    data: State<'_, Arc<Store>>,
    path: PathBuf,
    action: String,
) -> Result<bool, String> {
    let data = data.inner().clone();
    tauri::async_runtime::spawn_blocking(move || {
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
    })
    .await
    .map_err(err)?
}

#[tauri::command]
pub async fn workflow_save(app: AppHandle, name: String, data: String) -> Result<bool, String> {
    tauri::async_runtime::spawn_blocking(move || {
        let name = Path::new(&name)
            .file_name()
            .and_then(|n| n.to_str())
            .ok_or("缺少文件名")?;
        if data.len() > 300 * 1024 * 1024 {
            return Err("导出包过大".into());
        }
        let Some(selection) = app.dialog().file().set_file_name(name).blocking_save_file() else {
            return Ok(false);
        };
        let path = selection.into_path().map_err(err)?;
        if path.is_symlink()
            || !matches!(
                path.extension().and_then(|s| s.to_str()),
                Some("zip" | "md" | "json")
            )
        {
            return Err("请选择 ZIP、Markdown 或 JSON 文件".into());
        }
        let mut out =
            tempfile::NamedTempFile::new_in(path.parent().ok_or("无效路径")?).map_err(err)?;
        out.write_all(&STANDARD.decode(data).map_err(err)?)
            .map_err(err)?;
        out.flush().map_err(err)?;
        out.persist(path).map_err(err)?;
        Ok(true)
    })
    .await
    .map_err(err)?
}
