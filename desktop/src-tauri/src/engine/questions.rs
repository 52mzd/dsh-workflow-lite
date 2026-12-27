//! Input requests are independent of permission decisions. Keep reading RPC
//! frames while the form is open, including a client's own withdrawal.
use super::{field, Event, Rpc, Ui};
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use std::{
    collections::HashSet,
    sync::{atomic::Ordering, mpsc},
    time::{Duration, Instant},
};

pub const QUESTION_TIMEOUT: Duration = Duration::from_secs(900);

#[derive(Clone, Debug, Serialize, Deserialize)]
struct Choice {
    label: String,
    description: Option<String>,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct InputQuestion {
    id: String,
    header: Option<String>,
    question: String,
    detail: Option<String>,
    options: Option<Vec<Choice>>,
    #[serde(default)]
    multi_select: bool,
    #[serde(default)]
    is_other: bool,
}

#[derive(Debug, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Answer {
    id: String,
    selected: Vec<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    custom: Option<String>,
}

#[derive(Debug, Deserialize)]
#[serde(tag = "kind", rename_all = "camelCase", deny_unknown_fields)]
pub enum InputReply {
    Submit { answers: Vec<Answer> },
    Cancel,
}

impl InputReply {
    // Check the live form before consuming its one-shot reply slot.
    pub fn valid(&self, items: &[InputQuestion]) -> bool {
        let Self::Submit { answers } = self else {
            return true;
        };
        answers.len() == items.len()
            && answers.iter().zip(items).all(|(a, q)| {
                let count = a.selected.len() + usize::from(a.custom.is_some());
                let mut seen = HashSet::new();
                a.id == q.id
                    && count > 0
                    && (q.multi_select || count == 1)
                    && a.custom
                        .as_ref()
                        .is_none_or(|s| q.is_other && !s.trim().is_empty() && s.len() <= 16_384)
                    && a.selected.iter().all(|label| {
                        seen.insert(label) && q.options.iter().flatten().any(|o| &o.label == label)
                    })
            })
    }

    fn encode(self, dsh: bool) -> Value {
        match self {
            Self::Cancel if dsh => json!({"cancelled":true}),
            Self::Cancel => json!({"answers":{}}),
            Self::Submit { answers } if dsh => json!({"answers":answers}),
            Self::Submit { answers } => {
                let mut map = json!({});
                for mut a in answers {
                    a.selected.extend(a.custom);
                    map[a.id] = json!({"answers":a.selected});
                }
                json!({"answers":map})
            }
        }
    }
}

fn parse(params: &Value, dsh: bool) -> Result<Vec<InputQuestion>, &'static str> {
    const INVALID: &str = "已取消提问，客户端提供的问题或选项无效";
    let raw = &params["questions"];
    if raw.to_string().len() > 65_536 {
        return Err("已取消提问，问题内容过长");
    }
    if !params["url"].is_null()
        || raw.as_array().ok_or(INVALID)?.iter().any(|q| {
            !q["intent"].is_null()
                || !q["url"].is_null()
                || (!q["isSecret"].is_null() && q["isSecret"] != false)
        })
    {
        return Err("已拒绝提问，桌面端不支持敏感信息、网址或授权类问题");
    }
    let mut items: Vec<InputQuestion> = serde_json::from_value(raw.clone()).map_err(|_| INVALID)?;
    let mut ids = HashSet::new();
    if items.is_empty() {
        return Err(INVALID);
    }
    for q in &mut items {
        let mut labels = HashSet::new();
        if q.id.trim().is_empty()
            || !ids.insert(q.id.clone())
            || q.question.trim().is_empty()
            || (!dsh && q.multi_select)
            || q.options
                .iter()
                .flatten()
                .any(|o| o.label.trim().is_empty() || !labels.insert(&o.label))
        {
            return Err(INVALID);
        }
        // DSH always accepts a custom answer. Codex advertises "Other" for
        // option lists and uses a missing/null list for a plain text question.
        q.is_other |= dsh || labels.is_empty();
    }
    Ok(items)
}

pub(super) struct Pending {
    id: Value,
    session: String,
    dsh_request: Option<String>,
    reply: mpsc::Receiver<InputReply>,
    deadline: Instant,
}

impl Pending {
    fn response(&self, now: Instant) -> Option<(InputReply, &'static str)> {
        if now >= self.deadline {
            return Some((InputReply::Cancel, "提问已超时，已取消回答"));
        }
        match self.reply.try_recv() {
            Ok(InputReply::Cancel) => Some((InputReply::Cancel, "已取消回答")),
            Ok(answer) => Some((answer, "已回答客户端提问")),
            Err(mpsc::TryRecvError::Empty) => None,
            Err(mpsc::TryRecvError::Disconnected) => {
                Some((InputReply::Cancel, "无法接收回答，已取消提问"))
            }
        }
    }

    fn withdrawn(&self, frame: &Value) -> bool {
        let params = &frame["params"];
        match &self.dsh_request {
            Some(id) => {
                frame["method"] == "user-question.cancelled"
                    && params["sessionId"] == self.session
                    && params["requestId"] == *id
            }
            None => {
                frame["method"] == "serverRequest/resolved"
                    && params["threadId"] == self.session
                    && params["requestId"] == self.id
            }
        }
    }
}

impl Ui<'_> {
    pub(super) fn input(
        &mut self,
        rpc: &mut Rpc<'_>,
        frame: &Value,
        current: bool,
    ) -> Result<(), String> {
        let params = &frame["params"];
        let dsh = frame["method"] == "user-question/ask";
        let session = if dsh { "sessionId" } else { "threadId" };
        let request = field(params, if dsh { "requestId" } else { "itemId" });
        let form = if !current {
            Err("已取消提问，客户端会话或执行轮次不符")
        } else if self.pending.is_some() {
            Err("已取消新提问，请先处理当前问题")
        } else if request.is_none() {
            Err("已取消提问，缺少请求标识")
        } else {
            parse(params, dsh)
        };
        match form {
            Ok(items) => {
                let (tx, reply) = mpsc::channel();
                self.pending = Some(Pending {
                    id: frame["id"].clone(),
                    session: params[session].as_str().unwrap().to_owned(),
                    dsh_request: request.filter(|_| dsh).map(str::to_owned),
                    reply,
                    deadline: Instant::now() + QUESTION_TIMEOUT,
                });
                (self.emit)(Event::Input(items, tx))
            }
            Err(reason) => {
                self.input_warning(reason)?;
                rpc.send(json!({"id":frame["id"],"result":InputReply::Cancel.encode(dsh)}))
            }
        }
    }

    pub(super) fn close_input(&mut self, reason: &'static str) -> Result<(), String> {
        if self.pending.take().is_some() {
            (self.emit)(Event::InputClosed(reason))?;
        }
        Ok(())
    }

    pub(super) fn next(&mut self, rpc: &mut Rpc<'_>) -> Result<Value, String> {
        loop {
            if self.cancel.load(Ordering::Acquire) {
                return Err("已取消".into());
            }
            if let Some(pending) = &self.pending {
                if let Some((answer, status)) = pending.response(Instant::now()) {
                    let result = answer.encode(pending.dsh_request.is_some());
                    rpc.send(json!({"id":pending.id,"result":result}))?;
                    self.close_input(status)?;
                }
            }
            if let Some(frame) = rpc.poll()? {
                if self.pending.as_ref().is_some_and(|p| p.withdrawn(&frame)) {
                    self.close_input("客户端已撤回提问")?;
                }
                return Ok(frame);
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn timeout_discards_a_late_submission_for_both_clients() {
        let (tx, reply) = mpsc::channel();
        let now = Instant::now();
        let pending = Pending {
            id: json!("q"),
            session: "session".into(),
            dsh_request: None,
            reply,
            deadline: now + QUESTION_TIMEOUT,
        };
        assert!(pending.response(now).is_none());
        tx.send(
            serde_json::from_value(json!({
                "kind":"submit","answers":[{"id":"q","selected":["A"]}]
            }))
            .unwrap(),
        )
        .unwrap();
        let (answer, reason) = pending.response(pending.deadline).unwrap();
        assert!(reason.contains("超时"));
        assert_eq!(answer.encode(true), json!({"cancelled":true}));
        let (answer, _) = pending.response(pending.deadline).unwrap();
        assert_eq!(answer.encode(false), json!({"answers":{}}));
    }

    #[test]
    fn other_text_requires_an_open_choice_and_each_answer_id_matches() {
        let mut request =
            json!({"questions":[{"id":"id","question":"Pick","options":[{"label":"A"}]}]});
        let answer: InputReply = serde_json::from_value(json!({
            "kind":"submit","answers":[{"id":"id","selected":[],"custom":"B"}]
        }))
        .unwrap();
        assert!(!answer.valid(&parse(&request, false).unwrap()));
        request["questions"][0]["isOther"] = json!(true);
        assert!(answer.valid(&parse(&request, false).unwrap()));
        request["questions"][0]["id"] = json!("wrong");
        assert!(!answer.valid(&parse(&request, false).unwrap()));
        let duplicate = request["questions"][0].clone();
        request["questions"].as_array_mut().unwrap().push(duplicate);
        assert!(parse(&request, false).is_err());
    }
}
