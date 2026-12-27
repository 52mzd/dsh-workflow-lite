//! Exercise the same live report and reply paths as the desktop with isolated stdio clients.
use super::*;
use serde_json::{from_value, json, to_value, Value};

struct Fixture {
    dir: tempfile::TempDir,
    jobs: Arc<Jobs>,
    id: String,
}

impl Fixture {
    fn start(host: &str, prompt: &str) -> Self {
        let (dir, client) = engine::tests::fixture(host, prompt);
        let store = Arc::new(Store::open(dir.path().join("data")).unwrap());
        let root = store.allow(dir.path()).unwrap();
        store
            .update(|prefs| {
                prefs.tools.insert(host.into(), client.program);
            })
            .unwrap();
        let jobs = Arc::new(Jobs::default());
        let plan = from_value(json!({"root":root, "name":"interactive",
            "stages":[{"host":host,"role":"implement","title":"step","prompt":prompt}]
        }))
        .unwrap();
        let id = jobs.start(store, plan).unwrap();
        Self { dir, jobs, id }
    }

    fn question(&self) -> Value {
        let deadline = Instant::now() + Duration::from_secs(5);
        while self.jobs.busy() {
            if let Some(q) = self.jobs.live().into_iter().find_map(|r| r.question) {
                return to_value(q).unwrap();
            }
            assert!(Instant::now() < deadline);
            thread::sleep(Duration::from_millis(10));
        }
        Value::Null
    }

    fn finish(&self, status: &str) -> Value {
        let deadline = Instant::now() + Duration::from_secs(5);
        while self.jobs.busy() {
            assert!(
                Instant::now() < deadline,
                "still waiting: {:?}",
                self.question()
            );
            thread::sleep(Duration::from_millis(10));
        }
        let path = self.dir.path().join(format!("data/{}.run.json", self.id));
        let report = to_value(read(&path).unwrap()).unwrap();
        assert_eq!(report["status"], status, "{report}");
        assert!(report["question"].is_null());
        report
    }

    fn response(&self) -> Value {
        let Ok(line) = fs::read_to_string(self.dir.path().join("response")) else {
            return Value::Null;
        };
        serde_json::from_str(&line).unwrap()
    }

    fn reply(&self, key: &str, answer: Value) -> Result<(), String> {
        self.jobs
            .answer_input(&self.id, key, from_value(answer).unwrap())
    }
}

impl Drop for Fixture {
    fn drop(&mut self) {
        self.jobs.stop_all();
    }
}

fn interactive_question(host: &str) {
    let f = Fixture::start(host, "question");
    let question = f.question();
    assert_eq!(
        question["kind"],
        "input",
        "{host} answered immediately: {}",
        f.response()
    );
    let key = question["id"].as_str().unwrap();
    assert_eq!(question["items"][0]["options"][1]["description"], "Second");
    assert_eq!(question["items"][0]["multiSelect"], host == "dsh");
    assert_eq!(question["items"][1]["isOther"], true);
    assert!(f.jobs.answer(&f.id, key, true).is_err());
    assert!(f.reply("another", json!({"kind":"cancel"})).is_err());
    let mut answer = json!({"kind":"submit","answers":[
        {"id":"pick","selected":["B"]},
        {"id":"note","selected":[],"custom":"private note"}
    ]});
    for invalid in [json!([]), json!(["unknown"]), json!(["A", "A"])] {
        answer["answers"][0]["selected"] = invalid;
        assert!(f.reply(key, answer.clone()).is_err());
    }
    answer["answers"][0]["selected"] = json!(["A", "B"]);
    if host == "codex" {
        assert!(f.reply(key, answer.clone()).is_err());
        answer["answers"][0]["selected"] = json!(["B"]);
    } else {
        answer["answers"][0]["custom"] = json!("C");
    }
    f.reply(key, answer.clone()).unwrap();
    assert!(f.reply(key, answer.clone()).is_err());
    let report = f.finish("finished");
    assert!(!report.to_string().contains("private note"));
    let expected = if host == "dsh" {
        json!({"answers":answer["answers"]})
    } else {
        json!({"answers":{"pick":{"answers":["B"]},"note":{"answers":["private note"]}}})
    };
    assert_eq!(f.response()["result"], expected);
}

#[test]
fn dsh_interactive_question() {
    interactive_question("dsh");
}

#[test]
fn codex_interactive_question() {
    interactive_question("codex");
}

#[test]
fn an_input_reply_cannot_resolve_an_approval() {
    let f = Fixture::start("dsh", "hello");
    let q = f.question();
    assert_eq!(q["kind"], "approval");
    let key = q["id"].as_str().unwrap();
    assert!(f.reply(key, json!({"kind":"cancel"})).is_err());
    f.jobs.answer(&f.id, key, false).unwrap();
    assert!(f.finish("finished").to_string().contains("已拒绝本次请求"));
}

#[test]
fn dismiss_withdraw_and_stop_leave_no_answer() {
    for host in ["codex", "dsh"] {
        let f = Fixture::start(host, "question");
        let q = f.question();
        f.reply(q["id"].as_str().unwrap(), json!({"kind":"cancel"}))
            .unwrap();
        assert!(f.finish("finished").to_string().contains("已取消回答"));
        assert_eq!(f.response()["result"], cancellation(host));

        let f = Fixture::start(host, "withdraw-question");
        assert!(f.finish("finished").to_string().contains("已撤回提问"));
        assert!(f.response().is_null());

        let f = Fixture::start(host, "question");
        let q = f.question();
        f.jobs.stop(&f.id).unwrap();
        assert!(f
            .reply(q["id"].as_str().unwrap(), json!({"kind":"cancel"}))
            .is_err());
        f.finish("stopped");
        assert!(f.response().is_null());
        if host == "codex" {
            assert!(f.dir.path().join("interrupt").exists());
        }
    }
}

fn cancellation(host: &str) -> Value {
    if host == "dsh" {
        json!({"cancelled":true})
    } else {
        json!({"answers":{}})
    }
}

#[test]
fn rejects_foreign_sensitive_and_mcp_requests_with_a_visible_reason() {
    for (host, prompt, reason) in [
        ("dsh", "other-question", "会话"),
        ("codex", "other-question", "会话"),
        ("codex", "old-question", "轮次"),
        ("dsh", "approval-question", "授权"),
        ("codex", "secret-question", "敏感"),
        ("codex", "mcp-question", "MCP"),
    ] {
        let f = Fixture::start(host, prompt);
        assert_eq!(f.question(), Value::Null);
        let report = f.finish("finished");
        assert!(report["outputs"][0]["inputWarning"]
            .as_str()
            .unwrap()
            .contains(reason));
        assert!(
            report["outputs"][0]["activities"]
                .to_string()
                .contains(reason),
            "{report}"
        );
        let expected = if prompt == "mcp-question" {
            json!({"action":"decline","content":null})
        } else {
            cancellation(host)
        };
        assert_eq!(f.response()["result"], expected);
    }
}
