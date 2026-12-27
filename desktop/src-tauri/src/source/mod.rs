//! Read SpecRune's task directories and per-client session pointers in place.
//! Only explicit commands go through the project's CLI. No private copy of the
//! task graph, task.json or session state is maintained by this adapter.

mod bindings;
mod cli;
mod project;

use serde::Serialize;
use serde_json::Value;
use std::{collections::BTreeMap, path::Path};

pub(crate) use bindings::{current_task, require_binding};
pub use cli::{add_context, bind, context, create, explain};
use project::Project;

#[derive(Clone, Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Binding {
    pub host: String,
    pub session: String,
    /// Keep the original pointer, even if the task has since been archived.
    pub task_ref: String,
    pub last_seen: String,
}

#[derive(Clone, Debug, Default, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Task {
    /// Relative to .specrune/tasks, including archive/<month>/ if applicable.
    /// A stale session gets a synthetic id that cannot be used for CLI writes.
    pub id: String,
    pub title: String,
    pub status: String,
    pub phase: String,
    pub priority: String,
    pub description: String,
    pub updated: String,
    pub archived: bool,
    pub stale: bool,
    pub bindings: Vec<Binding>,
    pub parent: Option<String>,
    pub children: Vec<String>,
    pub depends_on: Vec<String>,
    pub raw: Value,
    pub files: Vec<String>,
    pub file_sizes: BTreeMap<String, u64>,
    // Only detail loads documents. The task list can contain years of history.
    pub prd: String,
    pub workflow: String,
}

impl Task {
    // Mirror the CLI's task-start precondition before a model turn is launched.
    // The CLI still performs its own validation when binding the real session.
    pub fn check_start(&self) -> Result<(), String> {
        if self.stale || self.archived || self.status == "completed" {
            return Err("任务已失效、归档或完成，请刷新".into());
        }
        if self.children.is_empty()
            && self.raw["decompose_reason"]
                .as_str()
                .is_none_or(|reason| reason.trim().is_empty())
        {
            return Err("请先在「SpecRune 任务」中拆分任务或填写不拆分理由。".into());
        }
        Ok(())
    }
}

pub fn scan(root: &Path) -> Result<Vec<Task>, String> {
    let project = Project::open(root)?;
    let ids = project.ids()?;
    let mut pointers = bindings::read(&project, &ids);
    let mut tasks = Vec::with_capacity(ids.len());
    for id in ids {
        if let Some(mut task) = project.task(&id, false) {
            task.bindings = pointers.remove(&id).unwrap_or_default();
            tasks.push(task);
        }
    }
    tasks.extend(pointers.into_iter().map(|(id, refs)| stale_task(id, refs)));
    tasks.sort_by(|a, b| {
        (a.stale, a.archived)
            .cmp(&(b.stale, b.archived))
            .then_with(|| b.updated.cmp(&a.updated))
            .then_with(|| a.id.cmp(&b.id))
    });
    Ok(tasks)
}

pub fn detail(root: &Path, id: &str) -> Result<Task, String> {
    let project = Project::open(root)?;
    let ids = project.ids()?;
    let refs = bindings::read(&project, &ids)
        .remove(id)
        .unwrap_or_default();
    // Only enumerated ids ever reach the filesystem.
    if ids.contains(id) {
        if let Some(mut task) = project.task(id, true) {
            task.bindings = refs;
            return Ok(task);
        }
    } else if id.starts_with("stale/") && !refs.is_empty() {
        return Ok(stale_task(id.to_string(), refs));
    }
    Err("找不到该任务，可能已移动或归档。请刷新工作区。".into())
}

fn stale_task(id: String, bindings: Vec<Binding>) -> Task {
    Task {
        id,
        title: "会话指向的任务已失效".into(),
        updated: bindings
            .first()
            .map(|b| b.last_seen.clone())
            .unwrap_or_default(),
        status: "stale".into(),
        phase: "plan".into(),
        stale: true,
        raw: serde_json::json!({}),
        bindings,
        ..Task::default()
    }
}

#[cfg(test)]
mod tests;
