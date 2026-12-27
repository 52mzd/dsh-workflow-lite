//! Optional smoke test for the installed clients. From desktop/src-tauri:
//! WF_DSH="$(command -v dsh)" WF_CODEX="$(command -v codex)" WF_SPECRUNE="$(command -v specrune)" \
//!   cargo test jobs::real_cli_test::managed_handoff -- --exact --ignored --nocapture
//! Requires Node and Git. All model requests go to an ephemeral loopback fixture.

use super::*;
use crate::tools;
use serde_json::{from_value, json, to_value};
use std::{env, process::Command};

const CLIENTS: [&str; 3] = ["WF_DSH", "WF_CODEX", "WF_SPECRUNE"];

#[test]
#[ignore = "opt in with absolute paths in WF_DSH, WF_CODEX and WF_SPECRUNE"]
fn managed_handoff() {
    // A fresh test process keeps global environment changes out of parallel tests.
    if env::var_os("WF_HANDOFF_CHILD").is_some() {
        return exercise();
    }
    let dir = tempfile::Builder::new()
        .prefix("wf-handoff-")
        .tempdir()
        .unwrap();
    let root = dir.path();
    let script = root.join("mock.cjs");
    fs::write(&script, include_str!("real_cli_mock.cjs")).unwrap();
    let mut mock = Command::new("node");
    mock.arg(&script)
        .arg(env::current_exe().unwrap())
        .current_dir(root)
        .env_clear()
        .env("PATH", tools::search_path())
        .env("LANG", "en_US.UTF-8")
        .env("USER", "tester")
        .env("NO_COLOR", "1")
        .env("GIT_CONFIG_NOSYSTEM", "1")
        .env("MOCK_LLM_KEY", "offline-only");
    for key in ["SystemRoot", "COMSPEC", "PATHEXT", "WINDIR"] {
        if let Some(value) = env::var_os(key) {
            mock.env(key, value);
        }
    }
    for key in CLIENTS {
        let path = PathBuf::from(
            env::var_os(key).unwrap_or_else(|| panic!("Set {key} to a test executable")),
        );
        assert!(
            tools::executable(&path),
            "{key} must point to an absolute executable"
        );
        mock.env(key, path);
    }
    for (name, keys) in [
        ("home", &["HOME", "USERPROFILE"][..]),
        ("codex", &["CODEX_HOME"]),
        ("dsh", &["DSH_HOME"]),
        ("tmp", &["TMPDIR", "TEMP", "TMP"]),
        ("config", &["XDG_CONFIG_HOME", "APPDATA", "LOCALAPPDATA"]),
    ] {
        let path = root.join(name);
        fs::create_dir(&path).unwrap();
        for key in keys {
            mock.env(key, &path);
        }
    }
    assert!(mock
        .status()
        .expect("Node is required for the HTTP fixture")
        .success());
}

fn exercise() {
    let root = env::current_dir().unwrap();
    assert!(root
        .file_name()
        .unwrap()
        .to_string_lossy()
        .starts_with("wf-handoff-"));
    for (key, name) in [
        ("HOME", "home"),
        ("DSH_HOME", "dsh"),
        ("CODEX_HOME", "codex"),
    ] {
        let path = PathBuf::from(env::var_os(key).unwrap());
        assert_eq!(dunce::canonicalize(path).unwrap(), root.join(name));
    }
    let store = Arc::new(Store::open(root.join("data")).unwrap());
    store
        .update(|prefs| {
            for key in CLIENTS {
                prefs.tools.insert(
                    key[3..].to_lowercase(),
                    PathBuf::from(env::var_os(key).unwrap()),
                );
            }
        })
        .unwrap();
    let project = root.join("project");
    fs::create_dir(&project).unwrap();
    let root = store.allow(&project).unwrap();
    assert!(Command::new("git")
        .arg("init")
        .arg("-q")
        .current_dir(&root)
        .status()
        .unwrap()
        .success());
    let sr = store.program("specrune").unwrap();
    let initialized = Command::new(&sr)
        .current_dir(&root)
        .args([
            "init",
            "--developer",
            "wf-test",
            "--type",
            "fullstack",
            "--tracker",
            "local",
            "--json",
        ])
        .output()
        .unwrap();
    assert!(
        initialized.status.success(),
        "{}",
        String::from_utf8_lossy(&initialized.stderr)
    );
    let task = source::create(&sr, &root, "Offline handoff fixture").unwrap();
    source::explain(
        &sr,
        &root,
        &task,
        "Single acceptance criterion, a two-client handoff.",
    )
    .unwrap();

    let plan: Plan = from_value(json!({
        "root": root,
        "task": task,
        "name": "Offline test",
        "auto": false,
        "stages": [
            {
                "host": "dsh", "role": "implement", "title": "Draft",
                "prompt": "Reply once.", "model": "mock-model", "provider": "mock"
            },
            {
                "host": "codex", "role": "check", "title": "Check",
                "prompt": "Review the draft.", "model": "offline-model", "provider": "localmock"
            }
        ]
    }))
    .unwrap();
    let jobs = Arc::new(Jobs::default());
    let run = jobs.start(store.clone(), plan).unwrap();
    let started = Instant::now();
    let mut answered = false;
    while jobs.busy() {
        assert!(
            started.elapsed() < Duration::from_secs(60),
            "handoff timed out"
        );
        let live = to_value(jobs.live()).unwrap();
        let report = &live[0];
        if report["status"] == "waiting" && !answered {
            let question = &report["question"];
            assert_eq!(question["kind"], "handoff");
            assert_eq!(report["outputs"][0]["text"], "draft-from-dsh");
            assert_eq!(report["outputs"].as_array().unwrap().len(), 1);
            jobs.answer(&run, question["id"].as_str().unwrap(), true)
                .unwrap();
            answered = true;
        }
        thread::sleep(Duration::from_millis(30));
    }

    let history = to_value(history(&store, &root).unwrap()).unwrap();
    let report = &history[0];
    assert_eq!(report["id"], run);
    assert_eq!(report["status"], "finished", "{}", report["error"]);
    assert!(answered);
    let detail = source::detail(&root, &task).unwrap();
    // An agent turn never implicitly finishes the SpecRune task.
    assert_eq!(detail.status, "in_progress");
    assert_eq!(detail.bindings.len(), 2);
    for (i, (host, expected)) in [("dsh", "draft-from-dsh"), ("codex", "checked-by-codex")]
        .into_iter()
        .enumerate()
    {
        let result = &report["outputs"][i];
        let id = result["session"].as_str().unwrap();
        assert!(detail
            .bindings
            .iter()
            .any(|b| b.host == host && b.session == id));
        assert_eq!(result["ended"], true);
        assert_eq!(result["text"], expected);
    }

    // Repeat through the original editor entry points. Each compiled plan must
    // arrive intact at the CLI, then bind the *actual* client session back to
    // the same upstream instance, even when a different DSH profile is used.
    let entry = Path::new(env!("CARGO_MANIFEST_DIR")).join("../runtime/workflow.mjs");
    let studio = Studio::new(entry, store.clone(), &jobs);
    let call = |endpoint: &str, args: serde_json::Value| {
        let response=studio.send(&root,json!({"method":"rpc","target":{"channel":"/api","endpoint":format!("workflow-lite/{endpoint}")},"args":args})).unwrap();
        assert_eq!(response["ok"], true, "{endpoint}: {response}");
        response["value"].clone()
    };
    call("graph/create", json!({"name":"Studio"}));
    let doc = call("graph/load", json!({"name":"Studio"}));
    call(
        "graph/save",
        json!({"name":"Studio","baseHash":doc["hash"],"document":{
            "nodes":[{"id":"scan","data":{"prompt":"studio-check-A"}},{"id":"verify","data":{"prompt":"studio-check-B"}}],
            "edges":[{"id":"sequence","source":"scan","target":"verify"}],"settings":{"runState":true}
        }}),
    );
    for (host, model, provider) in [
        ("dsh", "mock-model", "mock"),
        ("codex", "offline-model", "localmock"),
    ] {
        let data = call(
            "run/start",
            json!({"session":uid(),"workflow":"Studio","cwd":root}),
        );
        let id = data["instance"]["id"].as_str().unwrap();
        let plan:Plan =from_value(json!({"name":"Studio","root":root,"instance":id,
            "stages":[{"host":host,"title":"Studio","role":"implement","model":model,"provider":provider,"prompt":data["prompt"]}]
        })).unwrap();
        let key = jobs
            .launch(store.clone(), plan, Some(studio.clone()))
            .unwrap();
        let started = Instant::now();
        while jobs.busy() {
            assert!(
                started.elapsed() < Duration::from_secs(30),
                "studio {host} timed out"
            );
            thread::sleep(Duration::from_millis(45));
        }
        let results = super::history(&store, &root).unwrap();
        let actual = results.iter().find(|r| r.id == key).unwrap();
        assert_eq!(actual.status, "finished", "{host} {:?}", actual.error);
        let loaded = call("run/load", json!({"id":id}));
        let session = actual.outputs[0].session.as_deref().unwrap();
        assert_eq!(loaded["summary"]["session"], session);
        assert_eq!(loaded["state"]["status"], "waiting");
        assert_eq!(actual.instance_status.as_deref(), Some("waiting"));
        assert!(loaded["state"]["log"]
            .as_array()
            .unwrap()
            .iter()
            .any(|row| row["event"] == "start"));
    }
    // Fire from the upstream trigger service. With no explicit client, the
    // desktop selection and its actual model and provider must be honored.
    studio
        .configure(ClientDefaults {
            host: "dsh".into(),
            dsh: "mock-model".into(),
            provider: "mock".into(),
            codex: "offline-model".into(),
        })
        .unwrap();
    let mut doc = call("graph/load", json!({"name":"Studio"}));
    doc["document"]["nodes"]
        .as_array_mut()
        .unwrap()
        .push(json!({
            "id":"fire","type":"wfTrigger",
            "data":{"workspace":root,"source":{"kind":"http"},"launch":{}}
        }));
    call(
        "graph/save",
        json!({"name":"Studio","baseHash":doc["hash"],"document":doc["document"]}),
    );
    let revision = jobs.revision();
    let fired = call(
        "trigger/fire",
        json!({"workflow":"Studio","node":"fire","info":"run local fixture"}),
    );
    assert_eq!(fired["outcome"], "sent", "{fired}");
    let start = Instant::now();
    while jobs.revision() == revision {
        assert!(
            start.elapsed() < Duration::from_secs(20),
            "trigger dispatch timed out"
        );
        thread::sleep(Duration::from_millis(40));
    }
    let results = super::history(&store, &root).unwrap();
    let actual = results
        .iter()
        .find(|r| r.plan.instance.as_deref() == fired["instance"].as_str())
        .unwrap();
    assert_eq!(actual.status, "finished", "{:?}", actual.error);
    assert_eq!(actual.plan.stages[0].host, "dsh");
    assert_eq!(actual.plan.stages[0].model.as_deref(), Some("mock-model"));
    let view = call("run/load", json!({"id":fired["instance"]}));
    assert_eq!(view["state"]["status"], "waiting");
}
