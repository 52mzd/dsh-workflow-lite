---
status: VERIFIED
sources:
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 9-13
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 53-57
  - path: native/internal/webstudio/binding.go
    lines: 172-243
  - path: native/internal/follow/binding.go
    lines: 14-55
  - path: native/internal/runner/cli.go
    lines: 64-94
  - path: https://github.com/anomalyco/opencode/blob/v1.18.13/packages/opencode/src/acp/service.ts
    lines: 228-301
  - path: https://github.com/anomalyco/opencode/blob/v1.18.13/packages/opencode/src/session/status.ts
    lines: 12-31
  - path: https://github.com/anomalyco/opencode/blob/v1.18.13/packages/opencode/src/cli/cmd/session.ts
    lines: 80-134
  - path: https://github.com/anomalyco/opencode/blob/v1.18.13/packages/opencode/src/cli/cmd/export.ts
    lines: 155-210
  - path: https://github.com/anomalyco/opencode/blob/v1.18.13/packages/opencode/src/cli/cmd/export.ts
    lines: 230-274
  - path: https://github.com/anomalyco/opencode/blob/v1.18.13/packages/opencode/src/cli/cmd/db.ts
    lines: 23-49
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/src/core/session-manager.ts
    lines: 551-555
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/src/core/session-manager.ts
    lines: 1093-1119
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/src/modes/rpc/rpc-mode.ts
    lines: 438-453
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/docs/sessions.md
    lines: 16-27
  - path: https://github.com/earendil-works/pi/blob/v1.6.0/packages/coding-agent/docs/session-format.md
    lines: 3-30
revision: 2ce46cd62fc500eb5f27672bf4295d8ab0087eb6
---

# OpenCode、Pi 已有会话的身份与占用

2026-12-26 在 macOS 用 OpenCode 1.18.13、Pi 1.6.0 实测。每个进程均空环境起步，重新指定临时 HOME、XDG 目录、临时项目 a 与 b、私有 Pi 目录和回环模拟模型。原进程发一条合成消息，模型暂缓回答，用另一进程观察同一 ID，第二进程不发送消息。没有访问个人会话或更改用户配置。

## 核验结果

- OpenCode 的 ACP `session/list` 传入 a 的绝对 cwd 可见新创建的完整会话 ID、cwd 与 updatedAt，换 b 后为空。另一个 ACP 进程用同一 ID 和 b 作为 cwd 调用 `session/resume` 仍成功，原进程等待模型时再次用 a 恢复也成功。响应仅凭配置不能证明工作区或独占权。源码 `acp/service.ts` 第 228–301 行显示列表每页 100 条，客户端需处理 nextCursor，恢复时使用请求传入的 cwd。状态保存在运行服务的内存映射中。
- `opencode --pure session list --format json` 输出 id、directory、created、updated 等元数据。指定完整 ID 的 `opencode --pure export <id> --sanitize` 保留 info.id、info.time.updated、messages 中的 info.sessionID、role、finish 与 time.completed，但目录被脱敏。需联合列表中的目录和时间戳核验。导出可携带其他内容，不能在后台轮询全量导出，也不要把原始响应写入日志。
- 也可用 `opencode --pure db path` 找到该用户数据库。实测 1.18.13 有 session、message 表。本机测试会话生成中最后一行 message.data 是 assistant，缺 time.completed、finish。完成后这两项分别为毫秒时间戳和 stop，path.cwd 与 session.directory 相符。用临时库只读连接和 CLI 的固定只读查询均核实。Windows 的 cmd/bat 对 SQL 标点有限制，保留已有参数白名单。遇到其他数据库版本、非本机路径或缺列应停止核验。
- Pi 的 JSONL 首行含 type=session、version=3、完整 id、cwd 与 timestamp。目录名替换路径分隔符会碰撞，不能只认目录。模型等待期间首进程 `get_state.isStreaming=true`，另一个 `pi --mode rpc --session <完整UUID>` 用同一 ID、同一文件依然返回 isStreaming=false、pendingMessageCount=0。前者已落盘用户消息，模型答复后才出现 assistant 且 stopReason=stop。换到 b 用 ID 启动触发跨项目 fork 询问并退出。Pi 的 get_state 反映当前进程，sessionFile、sessionId 是身份核对项。

## 实施建议与边界

1. 与 binding.go 一样，只有已授权工作区内唯一、未结束、代次与指针均相符的候选才进入手动选择。观察权限不授予写入。项目根限定到同一已核验目录，拒绝子目录、替换、失效、跨项目及不明确的候选。应用自建记录仍需核实原运行、阶段与客户端。
2. OpenCode 先由原生端独立确认完整 ID、目录、时间戳、非子会话及未归档。只对选中目标检查最后消息是否为本会话有完成时间、无错误且 finish=stop 的 assistant，并排除正在压缩、挂起输入和活跃回执。初次查目录要在 resume 之前。缺可核验来源时不发。
3. Pi 在受信任的个人会话存储中核对唯一常规文件、版本、首行 ID 和 cwd，避免链接、模糊 ID 或不受支持的路径。核对当前分支最后有效消息已经正常结束，拒绝工具处理中、未写完或不明状态。避免 `--session-id` 找不到时新建。用确定的已有会话恢复后必须再次核实 get_state 的文件、ID、流式、压缩和待处理消息。
4. 提示用户先停用原客户端对该会话的操作。原生明确确认前后、发消息之前分别检查任务绑定、客户端元数据和最近一次已完结消息身份。变化则撤销此次授权。App 内加互斥与本次操作记账。失败不切新会话、不自动重发、不向原客户端发中断。两端均未查到可据此保证外部进程全局排他写入的协议，上述检查可以阻止已知占用，无法排除最后一次核验后外部再次提交。
