//! Exercise the bundled host, the native resume path and both offline clients.
use super::*;
use serde_json::{from_value, json, Value};

#[test]
fn resume_delivers_pending_edits_only_on_client_acceptance() {
    for (host, tracked) in [("dsh", false), ("codex", true)] {
        let (dir, client) = engine::tests::fixture(host, "continue");
        let store = Arc::new(Store::open(dir.path().join("data")).unwrap());
        let root = store.allow(dir.path()).unwrap();
        store
            .update(|prefs| {
                prefs.tools.insert(host.into(), client.program);
            })
            .unwrap();
        let jobs = Arc::new(Jobs::default());
        let entry = Path::new(env!("CARGO_MANIFEST_DIR")).join("../runtime/workflow.mjs");
        let studio = Studio::new(entry, store.clone(), &jobs);
        let rpc = |target: &str, args: Value| {
            let result = studio
                .send(&root, json!({"method":"rpc","target":target,"args":args}))
                .unwrap();
            assert_eq!(result["ok"], true, "{result}");
            result["value"].clone()
        };
        rpc("graph/create", json!({"name":"flow"}));
        let graph = rpc("graph/load", json!({"name":"flow"}));
        rpc(
            "graph/save",
            json!({
                "name":"flow","baseHash":graph["hash"],"document":{
                    "nodes":[{"id":"work","data":{"prompt":"initial"}}],
                    "edges":[],"settings":{"runState":tracked}
                }
            }),
        );
        let started = rpc(
            "run/start",
            json!({"workflow":"flow","session":"original","cwd":root}),
        );
        let id = &started["instance"]["id"];
        let mut view = rpc("run/load", json!({"id":id}));
        view["document"]["nodes"][0]["data"]["prompt"] = json!("updated");
        rpc(
            "run/save",
            json!({
                "id": id, "edits":[], "notify":true, "note":"editor reminder",
                "graph":{"base":view["summary"]["planId"],"document":view["document"]}
            }),
        );
        let previous = uid();
        let mut plan = json!({"root":root,"name":"flow","instance":id,
            "stages":[{"host":host,"role":"implement","title":"step","prompt":"please continue"}]
        });
        write_json(
            &store.data.join(format!("{previous}.run.json")),
            &json!({
                "id":previous,"plan":plan,"status":"finished","started":1,"updated":2,"index":0,
                "outputs":[{"session":"original","text":"","activities":[],"ended":true}]
            }),
        )
        .unwrap();
        plan["resume"] = json!(previous);
        let resume = || {
            let key = jobs
                .launch(
                    store.clone(),
                    from_value(plan.clone()).unwrap(),
                    Some(studio.clone()),
                )
                .unwrap();
            let deadline = Instant::now() + Duration::from_secs(10);
            while jobs.busy() {
                assert!(Instant::now() < deadline, "timeout resuming {host}");
                // Reaching the fixture's approval proves the request was accepted.
                // A later cancellation must not put that notice back in the queue.
                if jobs.live().iter().any(|run| run.question.is_some()) {
                    jobs.stop(&key).unwrap();
                }
                thread::sleep(Duration::from_millis(20));
            }
            read(&store.data.join(format!("{key}.run.json"))).unwrap()
        };
        let sent = root.join("sent");
        // Reject between binding and the receipt: the mock writes its input
        // to this file immediately before accepting a prompt.
        fs::create_dir(&sent).unwrap();
        assert_eq!(resume().status, "failed");
        fs::remove_dir(&sent).unwrap();
        let accepted = resume();
        assert_eq!(accepted.status, "stopped", "{host} {:?}", accepted.error);
        let text = fs::read_to_string(&sent).unwrap();
        assert!(text.contains("editor reminder"), "{host}: {text}");
        assert!(text.contains("tasks/workflow-plan.md"));
        assert_eq!(text.contains("state.yaml"), tracked);
        assert!(text.contains("please continue"));
        fs::remove_file(&sent).unwrap();
        assert_eq!(resume().status, "stopped");
        assert!(!fs::read_to_string(&sent)
            .unwrap()
            .contains("editor reminder"));
        if tracked {
            fs::remove_file(&sent).unwrap();
            rpc("run/bind", json!({"id":id,"session":"replacement"}));
            rpc(
                "run/save",
                json!({
                    "id": id, "notify":false,
                    "edits":[{"path":["status"],"from":"cancelled","to":"waiting"}]
                }),
            );
            let current = rpc("run/load", json!({"id":id}));
            let rejected = resume();
            assert_eq!(rejected.status, "failed");
            assert!(!sent.exists());
            let after = rpc("run/load", json!({"id":id}));
            assert_eq!(after["summary"]["session"], "replacement");
            assert_eq!(after["state"], current["state"]);
        }
    }
}
