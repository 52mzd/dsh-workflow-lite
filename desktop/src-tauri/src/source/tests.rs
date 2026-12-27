use super::*;
use serde_json::json;
use std::{fs, path::PathBuf};
use tempfile::{tempdir, TempDir};

fn repo() -> TempDir {
    let dir = tempdir().unwrap();
    let spec = dir.path().join(".specrune");
    fs::create_dir_all(spec.join("tasks")).unwrap();
    fs::write(spec.join(".developer"), "name=workflow-test\n").unwrap();
    fs::write(spec.join("workflow.md"), "# Workflow\n").unwrap();
    dir
}

fn add(root: &Path, name: &str, data: Value) -> PathBuf {
    let dir = root.join(".specrune/tasks").join(name);
    fs::create_dir_all(&dir).unwrap();
    fs::write(dir.join("task.json"), data.to_string()).unwrap();
    dir
}

fn point(root: &Path, key: &str, task: &str) {
    let dir = root.join(".specrune/.runtime/sessions");
    fs::create_dir_all(&dir).unwrap();
    let payload = json!({"current_task":task,"last_seen_at":"2026-05-07T09:01:00Z"});
    fs::write(dir.join(format!("{key}.json")), payload.to_string()).unwrap();
}

#[test]
fn task_start_checks_match_the_cli_before_running_a_client() {
    let mut task = Task {
        raw: json!({"decompose_reason":"  "}),
        ..Task::default()
    };
    assert!(task.check_start().is_err());
    task.children.push("part".into());
    assert!(task.check_start().is_ok());
    task.children.clear();
    task.raw = json!({"decompose_reason":"单一交付物"});
    assert!(task.check_start().is_ok());
    task.archived = true;
    assert!(task.check_start().is_err());
}

#[test]
fn metadata_is_derived_and_only_detail_loads_text() {
    let dir = repo();
    let root = dir.path();
    let task = add(
        root,
        "01-feature",
        json!({
            "id":"feature","title":"改进工作流","priority":"P1","status":"in_progress",
            "decompose_reason":"单一交付物","parent":"base","depends_on":["other"],"children":["leaf"],
            "meta":{"private":"local"}
        }),
    );
    fs::write(task.join("prd.md"), vec![b'x'; 600 * 1024]).unwrap();
    fs::write(task.join("check.jsonl"), "{}").unwrap();
    let rows = scan(root).unwrap();
    assert_eq!(rows.len(), 1);
    let item = &rows[0];
    assert_eq!(item.id, "01-feature");
    assert_eq!(item.title, "改进工作流");
    assert_eq!(item.phase, "execute");
    assert_eq!(item.parent.as_deref(), Some("base"));
    assert_eq!(item.children, ["leaf"]);
    assert!(item.prd.is_empty() && item.workflow.is_empty());
    assert_eq!(item.raw["decompose_reason"], "单一交付物");
    assert!(item.raw.get("meta").is_none());
    let wire = serde_json::to_value(item).unwrap();
    assert_eq!(wire["dependsOn"], json!(["other"]));
    assert_eq!(wire["fileSizes"]["check.jsonl"], 2);
    assert_eq!(wire["fileSizes"]["prd.md"], 600 * 1024);
    let selected = detail(root, &item.id).unwrap();
    assert_eq!(selected.workflow, "# Workflow\n");
    assert_eq!(selected.prd.len(), 512 * 1024);
    assert!(!root.join(".specrune/.runtime").exists());
}

#[test]
fn shared_task_monitors_both_hosts_with_legacy_fallback() {
    let dir = repo();
    let root = dir.path();
    let task = add(root, "current", json!({"status":"needs_review"}));
    point(root, "dsh_session-abc", "old");
    point(root, "dsh_abc", "tasks/current");
    point(root, "dsh_session-123", "current");
    point(
        root,
        "codex_xyz",
        dunce::canonicalize(task).unwrap().to_str().unwrap(),
    );
    point(root, "dsh_session-cleared", "current");
    point(root, "dsh_cleared", "");
    point(root, "other_abc", "current");
    let rows = scan(root).unwrap();
    assert_eq!(rows.len(), 1);
    assert_eq!(rows[0].status, "needs_review");
    assert_eq!(rows[0].phase, "plan");
    let refs = &rows[0].bindings;
    assert_eq!(refs.len(), 3);
    assert_eq!(refs[0].session, "xyz");
    assert_eq!(refs[1].session, "session-123");
    assert_eq!(refs[2].session, "session-abc");
    assert_eq!(refs[2].task_ref, "tasks/current");
    assert_eq!(
        current_task(root, "dsh", "session-123").as_deref(),
        Some("current")
    );
    assert_eq!(
        current_task(root, "dsh", "session-abc").as_deref(),
        Some("current")
    );
    assert_eq!(
        current_task(root, "codex", "xyz").as_deref(),
        Some("current")
    );
    assert!(current_task(root, "dsh", "session-cleared").is_none());
    assert!(require_binding(root, "codex", "xyz", None).is_err());
    point(root, "dsh_abc", "./tasks/archive/2026-09/current");
    assert!(current_task(root, "dsh", "session-abc").is_none());
    assert_eq!(
        bindings::context_key("dsh", "session-a ! b").unwrap(),
        "dsh_a_b"
    );
    assert_eq!(
        bindings::context_key("codex", "abc-123").unwrap(),
        "codex_abc-123"
    );
    assert!(bindings::context_key("unknown", "session-abc").is_err());
    assert!(bindings::context_key("codex", "../").is_err());
}

#[test]
fn missing_task_is_distinct_from_archive_and_broken_metadata() {
    let dir = repo();
    let root = dir.path();
    let id = "archive/2026-09/test";
    add(root, id, json!({"status":"completed"}));
    let broken = add(root, "broken", json!({}));
    fs::write(broken.join("task.json"), "{").unwrap();
    point(root, "codex_a", ".specrune/tasks/test");
    point(root, "codex_b", "./tasks/archive/2026-09/test");
    point(root, "codex_c", "../outside");
    point(root, "dsh_b", "missing");
    let rows = scan(root).unwrap();
    assert_eq!(rows.len(), 4);
    assert_eq!(rows.iter().filter(|r| r.stale).count(), 2);
    assert!(detail(root, "stale/dsh_b").unwrap().stale);
    let old = detail(root, id).unwrap();
    assert!(old.archived && !old.stale);
    assert_eq!(old.phase, "finish");
    assert_eq!(old.bindings.len(), 2);
    let task = detail(root, "broken").unwrap();
    assert!(!task.stale);
    assert_eq!(task.title, "broken");
    for path in [
        "../outside",
        "archive",
        "./broken",
        "archive/2026-09/../../broken",
    ] {
        assert!(detail(root, path).is_err());
    }
    assert!(bind(Path::new("unused"), root, id, "dsh", "session-c").is_err());
}

#[test]
fn guard_rejects_bad_requests_before_running_the_cli() {
    let dir = repo();
    let root = dir.path();
    let cli = Path::new("absent");
    add(root, "test", json!({}));
    assert!(create(cli, root, "  ").is_err());
    assert!(create(cli, root, "a\nb").is_err());
    assert!(explain(cli, root, "test", "").is_err());
    assert!(context(cli, root, "test", "bad").is_err());
    assert!(add_context(cli, root, "test", "research", ".specrune/workflow.md", "").is_err());
    assert!(bind(cli, root, "../test", "dsh", "session-c").is_err());
    assert!(bind(cli, root, "test", "dsh", "session-c").is_err());
    assert!(!root.join(".specrune/.runtime").exists());
}

#[test]
fn manifest_paths_are_existing_workspace_files() {
    use project::context_path;
    let repo = repo();
    let root = dunce::canonicalize(repo.path()).unwrap();
    assert_eq!(
        context_path(&root, "./.specrune\\workflow.md").unwrap(),
        ".specrune/workflow.md"
    );
    for path in [
        ".specrune",
        "",
        ".specrune/missing.md",
        "../sibling.md",
        "a/../b",
        "C:\\outside.md",
        "/tmp/file.txt",
        "\\\\server\\file.md",
        "file:stream",
    ] {
        assert!(context_path(&root, path).is_err(), "{path}");
    }
}

#[cfg(unix)]
#[test]
fn symlinked_tasks_documents_and_runtime_are_skipped() {
    use std::os::unix::fs::symlink;
    let outside = repo();
    let dir = repo();
    let root = dir.path();
    let path = add(outside.path(), "external", json!({"title":"external"}));
    let task = add(root, "normal", json!({"title":"local"}));
    point(outside.path(), "codex_x", "normal");
    symlink(&path, root.join(".specrune/tasks/escape")).unwrap();
    symlink(path.join("task.json"), task.join("prd.md")).unwrap();
    symlink(
        outside.path().join(".specrune/.runtime"),
        root.join(".specrune/.runtime"),
    )
    .unwrap();
    let rows = scan(root).unwrap();
    assert_eq!(rows.len(), 1);
    assert!(rows[0].files.is_empty());
    assert!(rows[0].bindings.is_empty());
    assert!(detail(root, "normal").unwrap().prd.is_empty());
    assert!(detail(root, "escape").is_err());
    assert!(project::context_path(root, ".specrune/tasks/escape/task.json").is_err());
    assert!(project::context_path(root, ".specrune/tasks/normal/prd.md").is_err());
}

/// Opt in with WF_SPECRUNE=/absolute/path/to/specrune. The CLI
/// only receives the disposable workspace, never the checkout under test.
#[test]
#[ignore = "requires a local SpecRune executable"]
fn real_cli_keeps_gates_and_binds_both_clients() {
    let cli = PathBuf::from(std::env::var_os("WF_SPECRUNE").unwrap());
    let dir = repo();
    let root = dir.path();
    let title = "验证双客户端交接";
    let task = create(&cli, root, title).unwrap();
    let first = detail(root, &task).unwrap();
    assert_eq!(first.title, title);
    assert_eq!(first.status, "planning");
    assert!(first.bindings.is_empty());
    assert!(bind(&cli, root, &task, "dsh", "session-local-aa").is_err());
    assert!(detail(root, &task).unwrap().bindings.is_empty());
    explain(&cli, root, &task, "只有一个独立可验收的产物").unwrap();
    let task_dir = root.join(".specrune/tasks").join(&task);
    let spec = root.join(".specrune/spec");
    fs::create_dir_all(&spec).unwrap();
    fs::write(spec.join("index.md"), "# Test guidance").unwrap();
    for role in ["implement", "check"] {
        fs::write(task_dir.join(format!("{role}.jsonl")), "").unwrap();
    }
    assert!(bind(&cli, root, &task, "dsh", "session-local-aa").is_err());
    for role in ["implement", "check"] {
        for _ in 0..2 {
            add_context(
                &cli,
                root,
                &task,
                role,
                ".specrune/spec/index.md",
                "测试规范",
            )
            .unwrap();
        }
        let manifest = fs::read_to_string(task_dir.join(format!("{role}.jsonl"))).unwrap();
        assert_eq!(manifest.lines().count(), 1);
    }
    bind(&cli, root, &task, "dsh", "session-local-aa").unwrap();
    bind(&cli, root, &task, "codex", "local-bb").unwrap();
    let active = detail(root, &task).unwrap();
    assert_eq!(active.status, "in_progress");
    assert_eq!(active.bindings.len(), 2);
    assert!(active
        .bindings
        .iter()
        .any(|p| p.session == "session-local-aa"));
    assert!(active.bindings.iter().any(|p| p.session == "local-bb"));
    for role in ["implement", "check", "research"] {
        let block = context(&cli, root, &task, role).unwrap();
        if role != "research" {
            assert!(block.contains(title));
            assert!(block.contains("Test guidance"));
        }
    }
}
