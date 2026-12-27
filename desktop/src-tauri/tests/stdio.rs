//! Exercise the real private pipe, with a temporary app home and no model.
#![cfg(not(feature = "tauri-shell"))]
use serde_json::{json, Value};
use std::{
    io::{BufRead, BufReader, Write},
    path::Path,
    process::{Child, Command, Stdio},
    sync::mpsc,
    thread,
    time::{Duration, Instant},
};

struct Sidecar {
    child: Child,
    replies: mpsc::Receiver<Value>,
}

impl Sidecar {
    fn start(root: &Path) -> Self {
        let mut child = Command::new(env!("CARGO_BIN_EXE_workflow-lite"))
            .arg(root.join("data"))
            .arg(Path::new(env!("CARGO_MANIFEST_DIR")).parent().unwrap())
            .arg(root.join("locks"))
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .spawn()
            .unwrap();
        let output = child.stdout.take().unwrap();
        let (tx, replies) = mpsc::channel();
        thread::spawn(move || {
            for line in BufReader::new(output).lines() {
                if tx
                    .send(serde_json::from_str(&line.unwrap()).unwrap())
                    .is_err()
                {
                    break;
                }
            }
        });
        Self { child, replies }
    }

    fn send(&mut self, message: Value) {
        writeln!(self.child.stdin.as_mut().unwrap(), "{message}").unwrap();
    }

    fn receive(&self) -> Value {
        self.replies.recv_timeout(Duration::from_secs(10)).unwrap()
    }

    fn call(&mut self, cmd: &str, args: Value) -> Value {
        self.send(json!({"id":1,"cmd":cmd,"args":args}));
        let response = self.receive();
        assert_eq!(response["id"], 1, "{response}");
        response
    }

    fn close(mut self) {
        drop(self.child.stdin.take());
        let deadline = Instant::now() + Duration::from_secs(10);
        loop {
            if let Some(status) = self.child.try_wait().unwrap() {
                assert!(status.success());
                return;
            }
            assert!(Instant::now() < deadline, "host did not exit on EOF");
            thread::sleep(Duration::from_millis(10));
        }
    }
}

impl Drop for Sidecar {
    fn drop(&mut self) {
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

#[test]
fn only_native_answers_grant_access_and_pending_dialogs_do_not_block_polling() {
    let dir = tempfile::tempdir().unwrap();
    let root = dunce::canonicalize(dir.path()).unwrap();
    let mut app = Sidecar::start(&root);
    app.send(json!({"id":2,"cmd":"choose_project","args":{"root":root,"result":root}}));
    let dialog = app.receive();
    assert_eq!(dialog["kind"], "folder");
    app.send(json!({"dialog":999,"result":root}));
    assert!(app.call("open_project", json!({"root":root}))["error"].is_string());
    assert_eq!(app.call("live_runs", json!({}))["result"], json!([0, []]));
    app.send(json!({"dialog":dialog["dialog"],"result":root}));
    assert_eq!(app.receive(), json!({"id":2,"result":root}));
    assert_eq!(
        app.call("preferences", json!({}))["result"]["recent"],
        json!([root])
    );
    let invalid = json!({"root":root,"request":{"method":"delivery","args":{}}});
    assert!(app.call("workflow_request", invalid)["error"].is_string());
    let create = json!({"root":root,"request":{"method":"rpc","target":"graph/create","args":{"name":"Pipe"}}});
    let result = app.call("workflow_request", create);
    assert_eq!(result["result"]["ok"], true, "{result}");
    app.send(json!({"id":3,"cmd":"workflow_save","args":{"name":"secret/plan.md","data":"YWJj"}}));
    let save = app.receive();
    assert_eq!(save["kind"], "save");
    assert_eq!(save["name"], "plan.md");
    app.send(json!({"dialog":save["dialog"],"result":root.join("copy.md")}));
    assert_eq!(app.receive(), json!({"id":3,"result":"copy.md"}));
    assert_eq!(std::fs::read(root.join("copy.md")).unwrap(), b"abc");
    assert_eq!(app.call("prepare_quit", json!({}))["result"], true);
    app.close();
}

#[test]
fn quit_responds_with_all_workers_busy_and_eof_cancels_queued_writes() {
    let dir = tempfile::tempdir().unwrap();
    let mut app = Sidecar::start(dir.path());
    // Occupy all the workers with unanswered pickers before sending a write.
    for id in 1..=8 {
        app.send(json!({"id":id,"cmd":"choose_project","args":{}}));
        assert_eq!(app.receive()["kind"], "folder");
    }
    app.send(json!({"id":9,"cmd":"choose_tool","args":{"tool":"dsh","reset":true}}));
    app.send(json!({"id":10,"cmd":"choose_project","args":{}}));
    app.send(json!({"id":11,"cmd":"prepare_quit","args":{}}));
    assert_eq!(app.receive(), json!({"id":11,"result":true}));
    app.close();
    assert!(!dir.path().join("data/preferences.json").exists());
}
