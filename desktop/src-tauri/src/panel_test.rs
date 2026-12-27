//! WF_SPECRUNE="$(command -v specrune)" cargo test panel::integration::stdio_panel -- --exact --ignored
use super::*;
use std::{env, fs, process::Command};

#[test]
#[ignore = "requires WF_SPECRUNE, Node 22.15+ and Git"]
fn stdio_panel() {
    let cli = PathBuf::from(env::var_os("WF_SPECRUNE").expect("set WF_SPECRUNE"));
    assert!(
        crate::tools::executable(&cli),
        "WF_SPECRUNE must be an absolute executable"
    );

    let tmp = tempfile::tempdir().unwrap();
    let home = tmp.path().join("home");
    let project = tmp.path().join("测试 project");
    let outside = tmp.path().join("unregistered");
    for dir in [&home, &project, &outside] {
        fs::create_dir(dir).unwrap();
    }
    let initialized = Command::new(&cli)
        .current_dir(&project)
        .env("HOME", &home)
        .env("USERPROFILE", &home)
        .env("XDG_CONFIG_HOME", &home)
        .env_remove("SPECRUNE_CONTEXT_ID")
        .env_remove("DSH_SESSION_ID")
        .env_remove("CODEX_THREAD_ID")
        .args([
            "init",
            "--developer",
            "tester",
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

    let store = Arc::new(Store::open(tmp.path().join("data")).unwrap());
    store
        .update(|prefs| {
            prefs.tools.insert("specrune".into(), cli);
        })
        .unwrap();
    let root = store.allow(&project).unwrap();
    let panel = Arc::new(Panel::default());
    let entry = Path::new(env!("CARGO_MANIFEST_DIR")).join("../panel/host.mjs");
    let query = |route: &str, params: &[(&str, &str)]| {
        let mut url = Url::parse("http://localhost").unwrap();
        url.set_path(&format!("/specrune/{route}"));
        if !params.is_empty() {
            url.query_pairs_mut().extend_pairs(params.iter().copied());
        }
        let path = url.as_str().strip_prefix("http://localhost").unwrap();
        panel.handle(&store, &entry, "GET", path, &root).unwrap()
    };

    let projects = query("projects", &[]);
    assert_eq!(projects["active"], json!(root));
    assert_eq!(projects["projects"].as_array().unwrap().len(), 1);
    assert_eq!(projects["projects"][0]["dir"], json!(root));
    assert_eq!(projects["projects"][0]["hasSpecrune"], true);
    let first_pid = panel.worker.pid();
    let repo = root.to_str().unwrap();
    let list = query("tasks", &[("repo", repo)]);
    let head = &list["tasks"][0];
    let id = head["dir"]
        .as_str()
        .unwrap_or_else(|| panic!("missing initial task: {list}"));
    let detail = query("task", &[("repo", repo), ("ref", id)]);
    assert_eq!(detail["dir"], id);
    assert_eq!(detail["title"], head["title"]);
    assert!(detail["docs"]["prd"]["content"]
        .as_str()
        .is_some_and(|text| !text.is_empty()));

    let denied = query("project/inspect", &[("dir", outside.to_str().unwrap())]);
    assert!(denied["error"].is_string(), "{denied}");
    assert!(denied.get("dir").is_none());
    assert_eq!(panel.worker.pid(), first_pid);
}
