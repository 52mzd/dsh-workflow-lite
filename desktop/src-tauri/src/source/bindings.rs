use super::{
    project::{json, plain_dir, single_name, Project},
    Binding,
};
use std::{
    collections::{BTreeMap, BTreeSet},
    fs,
    path::Path,
};

/// Matches active.go SanitizeKey: strip the DSH transport prefix, collapse
/// runs of punctuation, then trim. Refuse to bind ambiguous truncated keys.
pub(super) fn context_key(host: &str, session: &str) -> Result<String, String> {
    if !matches!(host, "dsh" | "codex") {
        return Err("不支持的客户端。".into());
    }
    let id = session.trim();
    let id = id.strip_prefix("session-").unwrap_or(id);
    let mut safe = String::new();
    let mut invalid = false;
    for ch in id.chars() {
        if ch.is_ascii_alphanumeric() || matches!(ch, '.' | '_' | '-') {
            safe.push(ch);
            invalid = false;
        } else if !invalid {
            safe.push('_');
            invalid = true;
        }
    }
    let safe = safe.trim_matches(['.', '_', '-']);
    let key = format!("{host}_{safe}");
    if safe.is_empty() || key.len() > 160 {
        return Err("无效的客户端会话标识。".into());
    }
    Ok(key)
}

/// Read the current pointer again at the moment of control. A saved run
/// documents past work and never authorizes a new turn on its own.
pub(crate) fn current_task(root: &Path, host: &str, session: &str) -> Option<String> {
    let project = Project::open(root).ok()?;
    let runtime = project.spec.join(".runtime");
    let sessions = runtime.join("sessions");
    if !plain_dir(&runtime) || !plain_dir(&sessions) {
        return None;
    }
    let key = context_key(host, session).ok()?;
    let mut pointer = sessions.join(format!("{key}.json"));
    if let Some(id) = key.strip_prefix("dsh_") {
        // Only absence allows fallback. A cleared or malformed primary wins.
        if fs::symlink_metadata(&pointer).is_err_and(|e| e.kind() == std::io::ErrorKind::NotFound) {
            pointer = sessions.join(format!("dsh_session-{id}.json"));
        }
    }
    let data = json(&pointer)?;
    let task = task_id(&project, data["current_task"].as_str()?.trim())?;
    if !single_name(&task) || task == "archive" || !plain_dir(&project.tasks.join(&task)) {
        return None;
    }
    Some(task)
}

pub(crate) fn require_binding(
    root: &Path,
    host: &str,
    session: &str,
    expected: Option<&str>,
) -> Result<(), String> {
    if current_task(root, host, session).as_deref() != expected {
        return Err("此会话的 SpecRune 任务绑定已变更或失效，请刷新项目并重新选择会话。".into());
    }
    Ok(())
}

pub(super) fn read(project: &Project, ids: &BTreeSet<String>) -> BTreeMap<String, Vec<Binding>> {
    let mut pointers = BTreeMap::<String, Vec<Binding>>::new();
    let runtime = project.spec.join(".runtime");
    let sessions = runtime.join("sessions");
    if !plain_dir(&runtime) || !plain_dir(&sessions) {
        return pointers;
    }
    let Ok(entries) = fs::read_dir(&sessions) else {
        return pointers;
    };
    let mut archived = BTreeMap::new();
    for id in ids.iter().filter(|i| i.starts_with("archive/")) {
        if let Some((_, name)) = id.rsplit_once('/') {
            archived.entry(name).or_insert(id);
        }
    }
    for entry in entries.flatten() {
        let Ok(name) = entry.file_name().into_string() else {
            continue;
        };
        let Some(key) = name.strip_suffix(".json") else {
            continue;
        };
        let Some((host, suffix)) = key.split_once('_') else {
            continue;
        };
        if !single_name(suffix) {
            continue;
        }
        let session = match host {
            "dsh" => {
                // Primary wins even if its current_task was cleared.
                if let Some(id) = suffix.strip_prefix("session-") {
                    if fs::symlink_metadata(sessions.join(format!("dsh_{id}.json"))).is_ok() {
                        continue;
                    }
                    suffix.to_owned()
                } else {
                    format!("session-{suffix}")
                }
            }
            "codex" => suffix.to_owned(),
            _ => continue,
        };
        let Some(data) = json(&entry.path()) else {
            continue;
        };
        let Some(task_ref) = data["current_task"]
            .as_str()
            .map(str::trim)
            .filter(|v| !v.is_empty())
        else {
            continue;
        };
        // Resolve only against the existing index. An untrusted pointer must
        // never cause a file read or probe outside the selected workspace.
        let id = task_id(project, task_ref)
            .and_then(|id| {
                ids.get(&id)
                    .or_else(|| archived.get(id.as_str()).copied())
                    .cloned()
            })
            .unwrap_or_else(|| format!("stale/{key}"));
        pointers.entry(id).or_default().push(Binding {
            host: host.to_string(),
            session,
            task_ref: task_ref.into(),
            last_seen: data["last_seen_at"]
                .as_str()
                .unwrap_or_default()
                .to_string(),
        });
    }
    for refs in pointers.values_mut() {
        refs.sort_by(|a, b| {
            b.last_seen
                .cmp(&a.last_seen)
                .then_with(|| a.host.cmp(&b.host))
                .then_with(|| a.session.cmp(&b.session))
        });
    }
    pointers
}

fn task_id(project: &Project, task_ref: &str) -> Option<String> {
    let normalized = task_ref.replace('\\', "/");
    let reference = normalized
        .strip_prefix("./")
        .unwrap_or(&normalized)
        .trim_end_matches('/');
    if !reference.contains('/') {
        return Some(reference.to_owned());
    }
    if let Some(relative) = reference
        .strip_prefix(".specrune/tasks/")
        .or_else(|| reference.strip_prefix("tasks/"))
    {
        return Some(relative.to_owned());
    }
    // Windows canonicalize() adds a verbatim prefix to local drive paths.
    let root = project.tasks.to_str()?.replace('\\', "/");
    let root = root.strip_prefix("//?/").unwrap_or(&root);
    let path = reference.strip_prefix("//?/").unwrap_or(reference);
    Path::new(path)
        .strip_prefix(root)
        .ok()?
        .to_str()
        .map(str::to_owned)
}
