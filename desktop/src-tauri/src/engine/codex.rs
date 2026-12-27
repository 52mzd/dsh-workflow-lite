use super::{field, short, Request, Rpc, Ui};
use serde_json::{json, Value};
use std::{collections::HashSet, sync::atomic::Ordering};

pub(super) fn run(req: &Request, rpc: &mut Rpc<'_>, ui: &mut Ui<'_>) -> Result<(), String> {
    rpc.handshake(
        "initialize",
        json!({
            "clientInfo":{"name":"workflow_lite","version":env!("CARGO_PKG_VERSION")},
            "capabilities":{"experimentalApi":false}
        }),
    )?;
    rpc.send(json!({"method":"initialized","params":{}}))?;
    // Keep the configured sandbox. Route any approval requests to the person
    // using the app, never accept for the session or modify the user's policy.
    let mut options = json!({"cwd":req.cwd,"approvalsReviewer":"user"});
    if let Some(model) = &req.model {
        options["model"] = json!(model);
    }
    if let Some(provider) = &req.provider {
        options["modelProvider"] = json!(provider);
    }
    let method = match &req.resume {
        Some(id) => {
            options["threadId"] = json!(id);
            options["excludeTurns"] = json!(true);
            "thread/resume"
        }
        None => "thread/start",
    };
    let started = rpc.handshake(method, options)?;
    let thread = &started["thread"];
    let id = field(thread, "id").ok_or("Codex 没有返回会话标识")?;
    if req.resume.as_deref().is_some_and(|resume| resume != id) {
        return Err("Codex 恢复的会话与所选会话不符".into());
    }
    if thread["status"]["type"] == "active" {
        return Err("Codex 会话已有运行中的任务".into());
    }
    ui.bind(id)?;
    let sent = rpc.request(
        "turn/start",
        json!({
            "threadId":id,"input":[{"type":"text","text":req.prompt}]
        }),
    )?;
    let mut turn = Turn::default();
    loop {
        let frame = match ui.next(rpc) {
            Err(e) if ui.cancel.load(Ordering::Acquire) => {
                if let Some(active) = &turn.id {
                    let _ = rpc.request("turn/interrupt", json!({"threadId":id,"turnId":active}));
                }
                return Err(e);
            }
            next => next?,
        };
        let params = &frame["params"];
        match field(&frame, "method") {
            Some(method) if frame.get("id").is_some() => {
                let result = match method {
                    "item/commandExecution/requestApproval" | "item/fileChange/requestApproval" => {
                        approval(
                            method,
                            params,
                            params["threadId"] == id && turn.matches(params),
                            ui,
                        )
                    }
                    "item/tool/requestUserInput" => {
                        let current = params["threadId"] == id
                            && turn.id.as_ref().is_some_and(|t| params["turnId"] == *t);
                        ui.input(rpc, &frame, current)?;
                        continue;
                    }
                    "item/permissions/requestApproval" => {
                        ui.input_warning("已拒绝 Codex 额外权限请求，桌面端不支持授予额外权限")?;
                        json!({"permissions":{},"scope":"turn"})
                    }
                    "mcpServer/elicitation/request" => {
                        ui.input_warning("已拒绝 MCP 信息请求，桌面端不支持外部表单或网址")?;
                        json!({"action":"decline","content":null})
                    }
                    _ => {
                        ui.input_warning("已拒绝桌面端不支持的 Codex 请求")?;
                        rpc.unsupported(&frame["id"])?;
                        continue;
                    }
                };
                rpc.send(json!({"id":frame["id"],"result":result}))?;
            }
            Some(method) if params["threadId"] == id => {
                if turn.observe(method, params, ui)? {
                    return Ok(());
                }
            }
            None if frame["id"] == sent => {
                let active = field(&frame["result"]["turn"], "id").ok_or("Codex 未返回执行标识")?;
                turn.start(active)?;
                ui.accepted()?;
            }
            _ => {}
        }
    }
}

#[derive(Default)]
struct Turn {
    id: Option<String>,
    streamed: HashSet<String>,
}

impl Turn {
    fn start(&mut self, id: &str) -> Result<(), String> {
        if self.id.as_deref().is_some_and(|current| current != id) {
            return Err("Codex 执行标识与当前任务不符".into());
        }
        self.id = Some(id.into());
        Ok(())
    }
    fn matches(&self, params: &Value) -> bool {
        self.id
            .as_deref()
            .is_some_and(|id| params["turnId"] == id || params["turn"]["id"] == id)
    }
    fn observe(&mut self, method: &str, params: &Value, ui: &mut Ui<'_>) -> Result<bool, String> {
        if method == "turn/started" {
            if let Some(id) = field(&params["turn"], "id") {
                self.start(id)?;
            }
        }
        if !self.matches(params) {
            return Ok(false);
        }
        let item = &params["item"];
        match method {
            "item/agentMessage/delta" => {
                if let (Some(id), Some(delta)) = (field(params, "itemId"), params["delta"].as_str())
                {
                    self.streamed.insert(id.into());
                    ui.text(delta)?;
                }
            }
            "item/completed" if item["type"] == "agentMessage" => {
                // Older servers may only send the full message.
                if !self.streamed.remove(field(item, "id").unwrap_or("")) {
                    if let Some(text) = field(item, "text") {
                        ui.text(text)?;
                    }
                }
            }
            "item/started" => match field(item, "type") {
                Some("commandExecution") => {
                    ui.activity("正在运行命令")?;
                    if let Some(command) = field(item, "command") {
                        ui.command(command)?;
                    }
                }
                Some("fileChange") => ui.activity("正在修改文件")?,
                Some("mcpToolCall") => ui.activity(&format!(
                    "调用工具 · {}",
                    field(item, "tool").unwrap_or("MCP")
                ))?,
                Some("webSearch") => ui.activity("正在搜索网页")?,
                Some("collabAgentToolCall") => ui.activity("正在与子代理协作")?,
                _ => {}
            },
            "turn/completed" => {
                let turn = &params["turn"];
                return match field(turn, "status") {
                    Some("completed") => Ok(true),
                    Some("interrupted") => Err("Codex 本轮已中断".into()),
                    _ => Err(short(
                        field(&turn["error"], "message").unwrap_or("Codex 本轮执行失败"),
                    )),
                };
            }
            _ => {}
        }
        Ok(false)
    }
}

fn approval(method: &str, params: &Value, matches: bool, ui: &mut Ui<'_>) -> Value {
    let reason = field(params, "reason").unwrap_or("");
    let allowed = matches
        && match method {
            "item/commandExecution/requestApproval" => {
                field(params, "command").is_some_and(|cmd| {
                    let cwd = field(params, "cwd").unwrap_or("");
                    ui.confirm(format!("Codex · 执行命令\n{cwd}\n{cmd}\n{reason}"))
                })
            }
            "item/fileChange/requestApproval" => {
                // A grantRoot can request access for the entire session.
                params["grantRoot"].is_null()
                    && !reason.is_empty()
                    && ui.confirm(format!("Codex · 修改文件\n{reason}"))
            }
            _ => false,
        };
    json!({"decision": if allowed {"accept"} else {"decline"}})
}
