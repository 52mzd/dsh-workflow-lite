---
status: VERIFIED
sources:
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 29-39
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 53-57
  - path: native/internal/runner/relay.go
    lines: 234-359
  - path: native/internal/runner/interactive.go
    lines: 21-146
  - path: native/internal/runner/interactive_phases.go
    lines: 16-64
  - path: native/internal/runner/cli.go
    lines: 64-94
  - path: native/internal/runner/discovery.go
    lines: 80-100
  - path: native/internal/runner/discovery_windows.go
    lines: 85-125
  - path: native/internal/runner/process_windows.go
    lines: 12-28
  - path: https://github.com/anomalyco/opencode/blob/v1.18.13/packages/opencode/src/acp/service.ts
    lines: 159-327
  - path: https://github.com/anomalyco/opencode/blob/v1.18.13/packages/opencode/src/acp/service.ts
    lines: 398-420
  - path: https://github.com/anomalyco/opencode/blob/v1.18.13/packages/opencode/src/acp/service.ts
    lines: 817-864
  - path: https://opencode.ai/docs/cli/acp/
  - path: https://agentclientprotocol.com/protocol/v1/session-setup
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/docs/rpc.md
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/docs/rpc-commands.md
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/docs/json.md
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/docs/cli.md
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/docs/security.md
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/docs/rpc-extension-ui.md
revision: 2ce46cd62fc500eb5f27672bf4295d8ab0087eb6
---

# 本地接力协议调研

## 实测与官方契约

- 在 macOS 隔离 HOME 用真实 OpenCode 1.18.13 和回环模型实测。运行 `opencode acp`，标准输入输出按行收发 JSON-RPC 2.0。先 `initialize`，协议版本 1，再以绝对 cwd 和空 mcpServers 调用 `session/new`，在发指令前得到 sessionId。下一次进程先检查 agentCapabilities.sessionCapabilities.resume，再 `session/resume`，响应不回显 ID，模型侧验证携带首轮上下文。`session/load` 会重放历史，不可把旧输出当新回执。见 OpenCode service.ts:159-327。
- 模型覆盖经 `session/set_config_option` 设置 configId 为 model，value 为 provider/model，回读 configOptions 的 currentValue。发 `session/prompt` 后只采纳相同会话的 `session/update`，正文是 agent_message_chunk 中的 text。中止发送 `session/cancel`，正常结束需 stopReason 为 end_turn，另查拒绝、空输出和工具状态。见 service.ts:398-420、817-864。
- 在测试配置将权限设为 ask 后，`session/request_permission` 首次 id 为数字 0。按次允许只选 kind 为 allow_once 的 optionId，拒绝测试返回 cancelled。拒绝后仍收到 end_turn。实际命令 false 回执 status 为 completed，但 rawOutput.metadata.exit 为 1。必须按同一 toolCallId 关联 in_progress 的 rawInput.command 与 completed 的数值退出码 0，缺失、失败、拒绝均不能计入阶段。
- 实测 Pi 1.6.0 的 `pi --mode rpc` 用 get_state 取得 data.sessionId。无模型时 success 依旧为 true，model.id 为 unknown。指定不存在的完整 UUID，`--session` 退出码为 1。官方 cli.md:92-99 说明 `--session-id` 会在不存在时创建，`--session` 可前缀匹配，故用完整 ID 并核对返回值。Pi 未在本次调研跑真实模型回合。
- Pi 以 JSONL 传输，检查状态空闲、队列为空后再发 prompt，核对 response.command、id、success 和 data.disposition 为 started。以 message_end 的助手正文与终态为准，等 agent_settled 且非 aborted，agent_end 后可能自动重试。停止时先 clear_queue 再 abort。工具调用按 toolCallId 配对 tool_execution_start 和 tool_execution_end，明确 isError=false 且内容合格才记为成功。见 rpc.md:60-87、rpc-commands.md:15-42、94-128、json.md:29-68、105-114。
- Pi 官方 security.md:3-7 指明默认没有逐次工具审批。信任项目不能替代授权。建议用随附 tool_call 扩展通过 ctx.ui.confirm 与 extension_ui_request、extension_ui_response 逐次确认，或明确禁用工具和 MCP。禁止静默附加 --approve、--auto。客户端配置原有的拒绝规则必须保留。

## 接入建议

- 复用 runner 的受控进程、Session、Accepted、Ask、取消及阶段证据钩子。客户端单独解析协议，Pi 无 JSON-RPC 外壳。只在本次接力、同工作区、同客户端与角色范围复用经核对的句柄。继续前核实任务代次，禁止从只读列表挑最近会话，发送后断连不重发。见 relay.go:234-359、interactive.go:21-146、interactive_phases.go:16-64。
- 发现仅接受受信的绝对可执行文件路径。Windows 复用 ClientCommand 处理 npm 的 .cmd，参数白名单不包括逗号。上下文和提示词都经标准输入，保留启动器环境变量。退出超时按进程树回收。依据 cli.go:64-94、discovery_windows.go:85-125、process_windows.go:12-28。Windows 未实机运行。
- 复验时用临时工作区、独立 HOME、XDG 各目录和 PI_CODING_AGENT_DIR，净化环境，禁更新。OpenCode 在 OPENCODE_CONFIG_CONTENT 仅启用本地兼容模型，服务绑定 127.0.0.1 随机端口。标题请求无 tools，正文有 tools，不能按请求次数判轮数。核对模型收到历史、权限拒绝、非零退出与步骤顺序。
