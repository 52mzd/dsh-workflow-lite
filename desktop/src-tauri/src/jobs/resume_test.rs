use super::*;
use serde_json::{from_value, json};
use tempfile::TempDir;

fn handoff(task: Option<&str>) -> (TempDir, Plan, Report) {
    let tmp = tempfile::tempdir().unwrap();
    let root = dunce::canonicalize(tmp.path()).unwrap();
    let id = uid();
    let stage =
        |host: &str| json!({"host":host, "title":"step", "prompt":"continue", "role":"implement"});
    let result =
        |session: &str| json!({"session":session, "text":"ok", "activities":[], "ended":true});
    let old: Report = from_value(json!({
        "id":id, "status":"finished","index":2,"started":1,"updated":2,
        "plan":{"root":root,"task":task,"name":"handoff","stages":[stage("dsh"),stage("codex"),stage("dsh")]},
        "outputs":[result("session-first"),result("middle"),result("session-last")]
    })).unwrap();
    write_json(&root.join(format!("{id}.run.json")), &old).unwrap();
    let plan: Plan = from_value(json!({
        "name":"continue","root":root,"task":task,"resume":id,"resumeStage":0,"stages":[stage("dsh")]
    })).unwrap();
    (tmp, plan, old)
}

#[test]
fn selected_earlier_stage_and_last_stage_use_distinct_sessions_on_same_host() {
    let (temp, mut plan, mut report) = handoff(None);
    let selected = |p: &Plan| resume_id(temp.path(), p);
    assert_eq!(selected(&plan).unwrap().as_deref(), Some("session-first"));
    plan.resume_stage = None;
    assert_eq!(selected(&plan).unwrap().as_deref(), Some("session-last"));
    plan.resume_stage = Some(3);
    assert!(selected(&plan).is_err());
    plan.resume_stage = Some(1);
    assert!(selected(&plan).is_err());
    plan.stages[0].host = "codex".into();
    assert_eq!(selected(&plan).unwrap().as_deref(), Some("middle"));
    let mut other = plan.clone();
    other.root.push("another");
    assert!(selected(&other).is_err());
    other = plan.clone();
    other.task = Some("another".into());
    assert!(selected(&other).is_err());
    report.outputs[1].session = None;
    write_json(
        &temp.path().join(format!("{}.run.json", report.id)),
        &report,
    )
    .unwrap();
    assert!(selected(&plan).is_err());
    plan.resume = None;
    assert!(selected(&plan).is_err());
}

#[test]
fn changed_or_removed_pointer_blocks_control_without_rebinding() {
    let (temp, mut plan, report) = handoff(Some("alpha"));
    let spec = temp.path().join(".specrune");
    let pointers = spec.join(".runtime/sessions");
    fs::create_dir_all(&pointers).unwrap();
    for task in ["alpha", "beta"] {
        let dir = spec.join("tasks").join(task);
        fs::create_dir_all(&dir).unwrap();
        fs::write(
            dir.join("task.json"),
            r#"{"status":"in_progress","decompose_reason":"test"}"#,
        )
        .unwrap();
    }
    for (stage, host, session, key) in [
        (2, "dsh", "session-last", "dsh_last"),
        (1, "codex", "middle", "codex_middle"),
    ] {
        plan.stages[0].host = host.into();
        plan.resume_stage = Some(stage);
        let pointer = pointers.join(format!("{key}.json"));
        let point =
            |name: &str| fs::write(&pointer, json!({"current_task":name}).to_string()).unwrap();
        point(".specrune/tasks/alpha");
        assert_eq!(
            resume_id(temp.path(), &plan).unwrap().as_deref(),
            Some(session)
        );
        if stage == 2 {
            assert!(report.active_session(&plan.root, host, session));
        }
        point("tasks/beta");
        let before = fs::read(&pointer).unwrap();
        assert!(
            resume_id(temp.path(), &plan).is_err(),
            "refuse a session moved to beta"
        );
        assert_eq!(fs::read(&pointer).unwrap(), before);
        if stage == 2 {
            assert!(!report.active_session(&plan.root, host, session));
        }
        point("");
        assert!(resume_id(temp.path(), &plan).is_err());
        point("unknown-task");
        assert!(resume_id(temp.path(), &plan).is_err());
        fs::remove_file(&pointer).unwrap();
        assert!(resume_id(temp.path(), &plan).is_err());
    }
}
