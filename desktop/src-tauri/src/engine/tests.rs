//! End-to-end RPC tests launch a local Node fixture, without a model or credentials.
use super::*;
use std::fs;
use tempfile::TempDir;

pub(crate) fn fixture(host: &str, prompt: &str) -> (TempDir, Request) {
    let root = tempfile::tempdir().unwrap();
    let cwd = root.path().to_path_buf();
    let script = cwd.join("client.cjs");
    fs::write(&script, include_str!("fixtures/client.cjs")).unwrap();
    #[cfg(unix)]
    let program = {
        use std::os::unix::fs::PermissionsExt;
        fs::set_permissions(&script, fs::Permissions::from_mode(0o700)).unwrap();
        script
    };
    #[cfg(windows)]
    let program = {
        let path = cwd.join("client.cmd");
        fs::write(&path, "@node \"%~dp0client.cjs\" %*\r\n").unwrap();
        path
    };
    (
        root,
        Request {
            program,
            cwd,
            host: host.into(),
            prompt: prompt.into(),
            resume: Some("original".into()),
            model: None,
            provider: None,
        },
    )
}

#[test]
fn streams_only_selected_turn_and_answers_approvals_once() {
    for host in ["codex", "dsh"] {
        let (_root, req) = fixture(host, "hello");
        let mut events = vec![];
        let mut approvals = vec![];
        run(
            req,
            Arc::default(),
            |e| {
                events.push(e);
                Ok(())
            },
            |msg| {
                approvals.push(msg);
                host == "codex"
            },
        )
        .unwrap();
        assert!(
            matches!(events.as_slice(),[Event::Session(id), Event::Accepted, Event::Text(text)] if id == "original" && text == "hello")
        );
        assert_eq!(approvals.len(), 1);
        assert!(approvals[0].contains(if host == "codex" {
            "example command"
        } else {
            "edit"
        }));
    }
}

#[test]
fn a_dsh_wait_receipt_does_not_mask_a_failed_turn() {
    let (_root, req) = fixture("dsh", "fail");
    let err = run(req, Arc::default(), |_| Ok(()), |_| false).unwrap_err();
    assert_eq!(err, "model offline");
}

#[test]
fn aborts_before_prompt_if_the_binding_is_rejected() {
    for host in ["codex", "dsh"] {
        let (root, req) = fixture(host, "test");
        let err = run(
            req,
            Arc::default(),
            |_| Err("binding changed".into()),
            |_| false,
        )
        .unwrap_err();
        assert_eq!(err, "binding changed");
        assert!(!root.path().join("sent").exists());
    }
}

#[test]
fn a_moved_dsh_session_does_not_receive_work() {
    let (root, mut req) = fixture("dsh", "test");
    req.resume = Some("stale".into());
    let err = run(req, Arc::default(), |_| Ok(()), |_| false).unwrap_err();
    assert!(err.contains("工作目录已变化"));
    assert!(!root.path().join("sent").exists());
}

#[test]
fn interrupts_a_codex_turn_without_waiting_for_a_reply() {
    let (root, req) = fixture("codex", "cancel");
    let cancel = Arc::<AtomicBool>::default();
    let err = run(
        req,
        cancel.clone(),
        |e| {
            if matches!(e, Event::Text(_)) {
                cancel.store(true, Ordering::Release);
            }
            Ok(())
        },
        |_| false,
    )
    .unwrap_err();
    assert_eq!(err, "已取消");
    assert!(root.path().join("interrupt").exists());
}

#[test]
fn stream_chunks_preserve_utf8_and_late_approval_is_rejected() {
    let cancel = AtomicBool::new(false);
    let mut events = vec![];
    let mut ui = Ui {
        emit: &mut |e| {
            events.push(e);
            Ok(())
        },
        approve: &mut |_| {
            cancel.store(true, Ordering::Release);
            true
        },
        cancel: &cancel,
        pending: None,
    };
    let long = "测".repeat(5462);
    ui.text(&long).unwrap();
    assert!(!ui.confirm("late".into()));
    assert!(
        matches!(events.as_slice(),[Event::Text(a),Event::Text(b)] if a.len() <= 16*1024 && format!("{a}{b}") == long)
    );
}

#[test]
fn only_explicit_tool_commands_signal_steps() {
    for host in ["codex", "dsh"] {
        let (_dir, req) = fixture(host, "phase");
        let mut phases = vec![];
        run(
            req,
            Arc::default(),
            |e| {
                if let Event::Activity(msg) = e {
                    assert!(!msg.contains("--step"));
                    if msg.starts_with("SpecRune") {
                        phases.push(msg);
                    }
                }
                Ok(())
            },
            |message| {
                if host == "dsh" {
                    assert!(message.contains("specrune context --mode phase --step 2.1"));
                }
                host == "codex"
            },
        )
        .unwrap();
        assert_eq!(phases, ["SpecRune · 2.1"]);
    }
}

#[test]
fn ignores_partial_steps_and_shell_examples() {
    assert_eq!(
        phase_step("specrune context --mode phase --step 12.30"),
        Some("12.30")
    );
    for command in [
        "echo 'specrune context --mode phase --step 1.1'",
        "specrune context --mode phase --step 1.1 && echo done",
        "specrune context --mode other --step 1.1",
        "specrune context --mode phase --step 1",
        "specrune context --mode phase --step 1.1a",
        "specrune context --mode phase --step 1.1.1",
        "specrune context --mode phase --step\n1.1",
    ] {
        assert_eq!(phase_step(command), None, "{command}");
    }
}
