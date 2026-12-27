use super::{field, short, Request, Rpc, Ui};
use serde_json::{json, Value};
use std::collections::HashMap;
use uuid::Uuid;

pub(super) fn run(req: &Request, rpc: &mut Rpc<'_>, ui: &mut Ui<'_>) -> Result<(), String> {
    let init = rpc.handshake(
        "initialize",
        json!({
            "cwd": req.cwd, "approvalRequests":true,
            "capabilities":{"userQuestions":true},
            "provider":req.provider.as_deref().unwrap_or("deepseek-official"),
            "model":req.model.as_deref().unwrap_or("deepseek-flash"),
        }),
    )?;
    if init["serverInfo"]["name"] != "deepseek-harness-sdk-runtime" {
        return Err("请使用支持 SDK 的 DSH 客户端".into());
    }
    let id = match &req.resume {
        Some(id) => {
            rpc.handshake("session/resume", json!({"sessionId":id}))?;
            let dir = rpc.handshake("session/working-directory/get", json!({"sessionId":id}))?;
            let expected = req.cwd.canonicalize().map_err(|e| e.to_string())?;
            let original =
                field(&dir, "cwd").and_then(|p| std::path::Path::new(p).canonicalize().ok());
            if original.as_ref() != Some(&expected) {
                return Err("DSH 会话的工作目录已变化，请在当前工作区新建会话".into());
            }
            id.clone()
        }
        None => format!("session-{}", Uuid::new_v4()),
    };
    ui.bind(&id)?;
    let prompt = rpc.request(
        "session/prompt",
        json!({
            "sessionId":id, "contentBlocks":[{"type":"text","text":req.prompt}]
        }),
    )?;
    let mut waiting = None;
    let mut turn = Turn::default();
    loop {
        let frame = ui.next(rpc)?;
        let params = &frame["params"];
        match field(&frame, "method") {
            Some(method) if frame.get("id").is_some() => {
                let result = match method {
                    "approval/request" => turn.approval(&id, params, ui),
                    "user-question/ask" => {
                        ui.input(rpc, &frame, params["sessionId"] == id)?;
                        continue;
                    }
                    _ => {
                        ui.input_warning("已拒绝桌面端不支持的 DSH 请求")?;
                        rpc.unsupported(&frame["id"])?;
                        continue;
                    }
                };
                rpc.send(json!({"id":frame["id"], "result":result}))?;
            }
            Some("session.event") if params["sessionId"] == id => {
                turn.observe(&params["event"], ui)?
            }
            Some("subagent.started") if params["parentSessionId"] == id => {
                ui.activity("DSH 正在运行子代理")?
            }
            None if frame["id"] == prompt && waiting.is_none() => {
                if field(&frame["result"], "messageId").is_none() {
                    return Err("DSH 未确认接收任务".into());
                }
                ui.accepted()?;
                // A prompt response is only a queue receipt. Drain all events
                // committed by the root and its managed children before returning.
                waiting = Some(rpc.request("session/wait", json!({"sessionId":id}))?);
            }
            None if waiting.is_some_and(|n| frame["id"] == n) => {
                let _ = rpc.request("shutdown", json!({}));
                return turn.result.ok_or("DSH 未返回本轮结束记录")?;
            }
            _ => {}
        }
    }
}

#[derive(Default)]
struct Turn {
    // The SDK approval message may contain a reason but no command. Join
    // events by call id for the confirmation dialog only, never for logs.
    commands: HashMap<String, String>,
    result: Option<Result<(), String>>,
}

impl Turn {
    fn observe(&mut self, event: &Value, ui: &mut Ui<'_>) -> Result<(), String> {
        let data = &event["data"];
        match field(event, "type") {
            Some("assistant/message") => {
                if let Some(blocks) = data["message"]["content"].as_array() {
                    for block in blocks {
                        if block["type"] == "text" {
                            if let Some(text) = field(block, "text") {
                                ui.text(text)?;
                            }
                        }
                    }
                }
            }
            Some("tool/call") => {
                let name = field(data, "name").unwrap_or("DSH");
                ui.activity(&format!("调用工具 · {name}"))?;
                if matches!(name, "bash" | "shell" | "exec") {
                    let args = &data["arguments"];
                    let parsed = args
                        .as_str()
                        .and_then(|raw| serde_json::from_str::<Value>(raw).ok());
                    if let Some(command) = field(parsed.as_ref().unwrap_or(args), "command") {
                        ui.command(command)?;
                        if let Some(call) = field(data, "callId") {
                            if command.len() <= 16_384 && self.commands.len() < 32 {
                                self.commands.insert(call.to_string(), command.to_string());
                            }
                        }
                    }
                }
            }
            Some("tool/result") => {
                if let Some(id) = field(data, "callId") {
                    self.commands.remove(id);
                }
            }
            Some("turn/end") => {
                let reason = &data["reason"];
                self.result = Some(match field(reason, "kind") {
                    Some("completed") => Ok(()),
                    Some("error") => Err(short(
                        field(&reason["error"], "message").unwrap_or("DSH 模型调用失败"),
                    )),
                    Some("blocked") => Err("DSH 请求被阻止".into()),
                    Some("max-tokens") => Err("DSH 达到模型输出上限".into()),
                    _ => Err("DSH 本轮未完成".into()),
                });
            }
            _ => {}
        }
        Ok(())
    }

    fn approval(&self, id: &str, params: &Value, ui: &mut Ui<'_>) -> Value {
        let allowed = params["sessionId"] == id
            && field(params, "toolName").is_some_and(|tool| {
                let reason = field(params, "reason").unwrap_or("客户端未提供说明");
                let command = field(params, "callId").and_then(|id| self.commands.get(id));
                let detail = match command {
                    Some(cmd) => format!("{cmd}\n{reason}"),
                    None => reason.to_owned(),
                };
                ui.confirm(format!("DSH · {tool}\n{detail}"))
            });
        json!({"outcome": if allowed {"allowed-once"} else {"rejected"}})
    }
}
