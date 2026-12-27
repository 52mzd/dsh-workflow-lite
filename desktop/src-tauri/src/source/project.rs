use super::Task;
use serde_json::Value;
use std::{
    collections::{BTreeMap, BTreeSet},
    fs::{self, File, Metadata},
    io::{self, Read},
    path::{Path, PathBuf},
};
use time::{format_description::well_known::Rfc3339, OffsetDateTime};

const DOCUMENT_LIMIT: u64 = 512 * 1024;
const JSON_LIMIT: u64 = 256 * 1024;

pub(super) struct Project {
    pub root: PathBuf,
    pub spec: PathBuf,
    pub tasks: PathBuf,
}

impl Project {
    pub fn open(root: &Path) -> Result<Self, String> {
        let root = dunce::canonicalize(root).map_err(|e| format!("无法打开工作区：{e}"))?;
        let spec = root.join(".specrune");
        if !plain_dir(&spec) {
            return Err("请选择包含 .specrune 目录的项目根目录。".into());
        }
        let tasks = spec.join("tasks");
        if !plain_dir(&tasks) {
            return Err("未找到可读取的 .specrune/tasks 目录。".into());
        }
        Ok(Self { root, spec, tasks })
    }

    pub fn ids(&self) -> Result<BTreeSet<String>, String> {
        let mut ids =
            directories(&self.tasks).map_err(|e| format!("无法读取 SpecRune 任务：{e}"))?;
        if ids.remove("archive") {
            let archive = self.tasks.join("archive");
            for month in directories(&archive).unwrap_or_default() {
                let month_dir = archive.join(&month);
                for name in directories(&month_dir).unwrap_or_default() {
                    ids.insert(format!("archive/{month}/{name}"));
                }
            }
        }
        Ok(ids)
    }

    /// Call only with a member of ids(). A broken task.json is still a task,
    /// per SpecRune's bridge contract. Fall back to the directory's name.
    pub fn task(&self, id: &str, detail: bool) -> Option<Task> {
        let dir = self.tasks.join(id);
        let name = id.rsplit('/').next()?;
        let path = dir.join("task.json");
        let mut raw = json(&path)
            .filter(Value::is_object)
            .unwrap_or_else(|| serde_json::json!({}));
        // Do not send private tracker metadata or arbitrary custom keys to the webview.
        if let Some(obj) = raw.as_object_mut() {
            obj.retain(|k, v| {
                v.is_string()
                    && matches!(
                        k.as_str(),
                        "id" | "name"
                            | "createdAt"
                            | "completedAt"
                            | "decompose_reason"
                            | "branch"
                            | "base_branch"
                            | "assignee"
                            | "dev_type"
                            | "scope"
                            | "package"
                            | "status"
                            | "title"
                            | "priority"
                            | "description"
                    )
                    || k == "parent" && v.is_string()
                    || matches!(k.as_str(), "children" | "depends_on")
                        && v.as_array().is_some_and(|a| a.iter().all(Value::is_string))
            });
        }
        let current = regular(&path).or_else(|| fs::symlink_metadata(&dir).ok())?;
        let updated = current
            .modified()
            .ok()
            .and_then(|t| OffsetDateTime::from(t).format(&Rfc3339).ok())
            .unwrap_or_default();
        let text = |key: &str| raw[key].as_str().unwrap_or_default().trim();
        let list = |key: &str| {
            raw[key]
                .as_array()
                .into_iter()
                .flatten()
                .filter_map(Value::as_str)
                .map(str::to_owned)
                .collect()
        };
        let phase = match text("status") {
            "in_progress" => "execute",
            "completed" => "finish",
            _ => "plan",
        };
        let file_sizes = artifacts(&dir);
        Some(Task {
            id: id.to_string(),
            title: match text("title") {
                "" => name,
                v => v,
            }
            .into(),
            status: text("status").into(),
            phase: phase.into(),
            priority: text("priority").into(),
            description: text("description").into(),
            updated,
            archived: id.starts_with("archive/"),
            parent: raw["parent"]
                .as_str()
                .filter(|s| !s.is_empty())
                .map(str::to_owned),
            children: list("children"),
            depends_on: list("depends_on"),
            raw,
            files: file_sizes.keys().cloned().collect(),
            file_sizes,
            prd: if detail {
                document(&dir.join("prd.md"))
            } else {
                String::new()
            },
            workflow: if detail {
                document(&self.spec.join("workflow.md"))
            } else {
                String::new()
            },
            ..Task::default()
        })
    }
}

/// Reject symlinks at every segment. Windows junctions are also reparse points.
fn plain(meta: &Metadata) -> bool {
    #[cfg(windows)]
    {
        use std::os::windows::fs::MetadataExt;
        if meta.file_attributes() & 0x400 != 0 {
            return false;
        }
    }
    !meta.is_symlink()
}

pub(super) fn plain_dir(path: &Path) -> bool {
    fs::symlink_metadata(path).is_ok_and(|m| m.is_dir() && plain(&m))
}

pub(super) fn regular(path: &Path) -> Option<Metadata> {
    fs::symlink_metadata(path)
        .ok()
        .filter(|m| m.is_file() && plain(m))
}

pub(super) fn single_name(name: &str) -> bool {
    !name.is_empty()
        && name == name.trim()
        && !name.starts_with('.')
        && !name.contains(['/', '\\', ':'])
        && !name.chars().any(char::is_control)
}

/// A manifest entry is a POSIX path relative to this workspace. Normalize
/// separators, validate every segment, and never follow a project symlink.
pub(super) fn context_path(root: &Path, path: &str) -> Result<String, String> {
    let normalized = path.trim().replace('\\', "/");
    if normalized.is_empty()
        || normalized.len() > 4096
        || normalized.contains(':')
        || normalized.chars().any(char::is_control)
    {
        return Err("请输入工作区内的文件相对路径。".into());
    }
    let mut target = root.to_path_buf();
    let mut components = normalized.split('/').peekable();
    let mut names = Vec::new();
    while let Some(segment) = components.next() {
        if segment == "." && components.peek().is_some() {
            continue;
        }
        if matches!(segment, "" | "." | "..") {
            return Err("请选择工作区内的文件，路径不可包含上级目录。".into());
        }
        target.push(segment);
        names.push(segment);
        if components.peek().is_some() && !plain_dir(&target) {
            return Err("上下文目录不存在或包含链接。".into());
        }
    }
    if regular(&target).is_none()
        || !dunce::canonicalize(&target).is_ok_and(|p| p.starts_with(root))
    {
        return Err("上下文文件不存在、不是普通文件或位于工作区外。".into());
    }
    Ok(names.join("/"))
}

fn directories(dir: &Path) -> io::Result<BTreeSet<String>> {
    Ok(fs::read_dir(dir)?
        .flatten()
        .filter_map(|e| {
            let name = e.file_name().into_string().ok()?;
            (single_name(&name) && plain_dir(&e.path())).then_some(name)
        })
        .collect())
}

fn artifacts(dir: &Path) -> BTreeMap<String, u64> {
    let mut result = BTreeMap::new();
    if let Ok(entries) = fs::read_dir(dir) {
        for e in entries.flatten() {
            let Ok(name) = e.file_name().into_string() else {
                continue;
            };
            if single_name(&name) && (name.ends_with(".md") || name.ends_with(".jsonl")) {
                if let Some(info) = regular(&e.path()) {
                    result.insert(name, info.len());
                }
            }
        }
    }
    result
}

pub(super) fn json(path: &Path) -> Option<Value> {
    if regular(path)?.len() > JSON_LIMIT {
        return None;
    }
    let mut buf = Vec::new();
    File::open(path)
        .ok()?
        .take(JSON_LIMIT + 1)
        .read_to_end(&mut buf)
        .ok()?;
    if buf.len() as u64 > JSON_LIMIT {
        return None;
    }
    serde_json::from_slice(&buf).ok()
}

fn document(path: &Path) -> String {
    let mut data = Vec::new();
    if regular(path).is_none()
        || File::open(path)
            .and_then(|f| f.take(DOCUMENT_LIMIT).read_to_end(&mut data))
            .is_err()
    {
        return String::new();
    }
    String::from_utf8_lossy(&data).into_owned()
}
