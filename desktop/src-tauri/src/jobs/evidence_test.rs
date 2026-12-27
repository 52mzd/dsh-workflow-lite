use super::*;
use serde_json::{from_value, json, to_value, Value};

fn report(activities: Vec<&str>) -> Value {
    json!({
        "id": "test-report",
        "plan": {
            "root": "/test", "name": "Replay", "task": "demo",
            "stages": [{"host": "dsh", "title": "Plan", "prompt": "Start", "role": "implement"}]
        },
        "status": "finished", "index": 0, "started": 1, "updated": 2,
        "outputs": [{
            "session": "first", "text": "", "activities": activities, "ended": true
        }]
    })
}

#[test]
fn persisted_steps_survive_activity_truncation() {
    let mut value = report(vec!["tool call"; 80]);
    value["outputs"][0]["steps"] = json!(["1.1", "2.1"]);
    let run: Report = from_value(value).unwrap();
    let restored: Report = from_value(to_value(&run).unwrap()).unwrap();
    let row = restored.session_rows(false).next().unwrap();
    assert_eq!(row["started"], json!(1));
    assert_eq!(row["steps"], json!(["1.1", "2.1"]));
}

#[test]
fn activity_tail_preserves_early_steps_and_last_repeat() {
    let mut run: Report = from_value(report(vec![])).unwrap();
    let output = &mut run.outputs[0];
    for id in ["1.1", "2.1", "2.2", "2.1"] {
        assert!(output.activity(format!("SpecRune · {id}")));
    }
    for _ in 0..100 {
        assert!(!output.activity("tool call".into()));
    }
    assert_eq!(output.activities.len(), 80);
    assert!(output.activities.iter().all(|event| event == "tool call"));
    let restored: Report = from_value(to_value(run).unwrap()).unwrap();
    let row = restored.session_rows(false).next().unwrap();
    assert_eq!(row["steps"], json!(["1.1", "2.2", "2.1"]));
}

#[test]
fn older_reports_keep_their_explicit_steps() {
    let run: Report = from_value(report(vec!["SpecRune · 2.2", "tool call"])).unwrap();
    let row = run.session_rows(false).next().unwrap();
    assert_eq!(row["steps"], json!(["2.2"]));
}
