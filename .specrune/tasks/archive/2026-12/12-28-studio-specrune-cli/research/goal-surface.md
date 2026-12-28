---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 105-119
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 75-95
  - path: desktop/src/clientHosts.ts
    lines: 1-10
  - path: desktop/src/workflow/GoStudio.tsx
    lines: 579-607
  - path: desktop/src/workflow/GoStudio.tsx
    lines: 783-808
  - path: desktop/src/workflow/GoStudio.tsx
    lines: 875-975
  - path: desktop/src/workflow/goTasks.ts
    lines: 21-39
  - path: desktop/src/workflow/ring/RingConsole.tsx
    lines: 30-51
  - path: desktop/src/workflow/ring/surface/TaskPane.tsx
    lines: 99-105
  - path: desktop/src/workflow/studio/model.ts
    lines: 7-28
  - path: desktop/src/workflow/studio/model.ts
    lines: 200-209
  - path: desktop/src/workflow/studio/Tasks.tsx
    lines: 77-151
  - path: desktop/src/workflow/studio/ProjectOverview.tsx
    lines: 168-190
  - path: desktop/src/workflow/studio/TaskDocumentsModel.ts
    lines: 31-73
  - path: desktop/src/workflow/studio/commands.spec.ts
    lines: 20-45
  - path: desktop/src/workflow/studio/Tasks.spec.tsx
    lines: 411-423
  - path: desktop/src/workflow/studio/WorkbenchHome.tsx
    lines: 270-285
  - path: desktop/src/workflow/studio/ManagedDialog.tsx
    lines: 139-204
  - path: desktop/src/workflow/studio/ManagedDialog.tsx
    lines: 360-371
  - path: desktop/src/workflow/studio/ManagedControls.tsx
    lines: 20-70
  - path: desktop/src/workflow/studio/Managed.spec.tsx
    lines: 77-129
  - path: desktop/src/workflow/studio/codexGoal.ts
    lines: 3-32
  - path: desktop/src/workflow/studio/codexGoal.spec.ts
    lines: 14-37
  - path: desktop/src/workflow/studio/ProjectHosts.tsx
    lines: 125-142
  - path: desktop/src/workflow/studio/ProjectHosts.spec.tsx
    lines: 529-545
  - path: desktop/panel/subprocess.mjs
    lines: 297-332
  - path: desktop/panel/vendor/panel/lib/index.js
    lines: 512-531
  - path: native/internal/client/clients.go
    lines: 1-28
  - path: native/internal/follow/upstream.go
    lines: 20-44
  - path: native/internal/ring/service.go
    lines: 126-166
  - path: native/internal/runner/history.go
    lines: 120-129
  - path: native/internal/runner/management.go
    lines: 43-74
  - path: native/internal/runner/management.go
    lines: 108-169
  - path: native/internal/runner/management_test.go
    lines: 60-126
  - path: native/internal/web/web_actions.go
    lines: 54-65
  - path: native/internal/web/web_actions_test.go
    lines: 13-33
  - path: native/internal/webstudio/window.go
    lines: 217-342
  - path: native/internal/webstudio/panel.go
    lines: 63-119
  - path: native/internal/webstudio/ring.go
    lines: 199-226
  - path: native/internal/webstudio/ring_integration_darwin_test.go
    lines: 7-139
  - path: native/internal/webstudio/launcher_actions.go
    lines: 154-173
  - path: native/internal/webstudio/binding.go
    lines: 67-129
  - path: native/internal/webstudio/binding_test.go
    lines: 46-80
  - path: native/internal/webstudio/binding_cli.go
    lines: 21-79
  - path: native/internal/webstudio/binding_cli.go
    lines: 171-215
  - path: native/internal/webstudio/launch.go
    lines: 41-52
  - path: native/internal/webstudio/execution.go
    lines: 22-68
  - path: native/internal/webstudio/execution.go
    lines: 134-177
  - path: native/internal/webstudio/execution.go
    lines: 239-314
  - path: native/internal/webstudio/plans.go
    lines: 66-89
  - path: native/internal/webstudio/plans.go
    lines: 143-220
  - path: native/internal/webstudio/plans.go
    lines: 249-266
  - path: native/internal/webstudio/plans.go
    lines: 300-339
  - path: native/internal/webstudio/plans_test.go
    lines: 10-26
  - path: native/internal/webstudio/management.go
    lines: 44-129
  - path: native/internal/webstudio/management.go
    lines: 132-190
  - path: native/internal/webstudio/management_test.go
    lines: 170-235
  - path: native/internal/webstudio/relay_four_integration_test.go
    lines: 65-143
  - path: native/internal/webstudio/relay_resume_identity_test.go
    lines: 72-181
revision: 033cf34e6ebb4878cf757ac2aea9009c258bb2b7
---

# NSGo 工作台的任务操作与 Goal 边界

仅核对本仓库代码和测试断言，未启动客户端或执行集成测试。以下前端位置相对 `desktop/src/workflow/`，Go 文件默认相对 `native/internal/webstudio/`。

## 查看任务

- 经典与星环功能面板共用 Workspace、页面和 `studioTools`（`GoStudio.tsx:783–808,875–975`）。任务页显示状态、客户端、回执、更新时间和目录，提供查看任务流、文档、会话、接力、关联和归档（`studio/Tasks.tsx:77–151`）。当前项目走 `studio_state`，项目管理查其他登记项目走 `studio_project_tasks`。任务行没有结构化的依赖、验收、任务中断恢复或推进授权字段，`HasChildren` 不序列化（`native/internal/follow/upstream.go:20–44`）。文档另读 `/specrune/task` 和 `/specrune/spec`。选图另核工作区、目录引用和代次（`goTasks.ts:21–39`）。
- 星环场景独立走 `studio_ring`，按原生签发的标识读取任务、图、文档和对话，临时项目须复核活跃会话。场景路由没有派发动作（`native/internal/ring/service.go:126–166`）。启动器拒绝从临时项目进入接管或托管（`launcher_actions.go:154–173`）。外部回执只证明活动与步骤，控制需另验。见 `req:frontend/index#studio-mode-parity` 与 `req:backend/desktop-sessions#receipt-source`。

## 执行与原会话

- `canLink` 仅筛掉归档、已取消、已完成和带路径分隔符的任务。关联执行的 `readCurrentTask` 核验工作区、目录代次、文件、未结束状态及拆分决定，有子项或有拆分理由即可通过这一项（`binding.go:67–129`）。这里未判定依赖是否满足或验收是否通过。编译上下文和绑定另经 CLI 核验（`binding_cli.go:21–79`）。
- 画布、接力、托管和续接分别调用 `studio_launch`、`studio_relay`、`studio_manage`、`studio_continue`（`GoStudio.tsx:579–607`）。交互执行经 `startPlan` 检查忙态、当前工作区、方案和客户端，原生确认后取得工作区写锁，复核并启动。四端均支持接力及明确选择原会话追加一轮，外部绑定或本机记录在发送前再验。仅 Codex、DSH 支持整图与桌面托管（`native/internal/client/clients.go:10–28`，`plans.go:71–79,249–266,300–339`）。
- 首页、接力、会话页可进入托管。仅限进行中叶子任务、可核验的原会话和独立审查会话。核对指南版本及显式步骤 2.1、2.2、3.4，有回修时还需 2.3。阶段成功记录和明确结论共同决定交接，最多回修两次，最后交还原会话验收（`management.go:44–169`，`native/internal/runner/management.go:43–74,133–166`）。自动交接保留逐项审批。暂停、继续和交还只控制当前托管作业，历史中断不自动重试（`native/internal/runner/history.go:120–129`）。

## Goal 与终端

- 选 Codex 原会话后，「复制 /goal」生成单行文本，剪贴板失败时显示文本供手动复制。该分支不提交托管（`studio/ManagedDialog.tsx:186–204,364–371`）。「宿主安装」展示 Codex 的 Goal 技能与 Hook（`studio/ProjectHosts.tsx:125–142`）。
- 在已查窗口命令和面板代码中未发现四端共享 Goal 的启动、恢复或外部交互终端入口。原生 `runSpec` 限时读取 JSON（`binding_cli.go:171–215`），`open_external` 仅接受 HTTP(S)。面板 `TTY_REPLIES` 是终端能力探测应答，子进程使用管道，预填后关闭标准输入（`desktop/panel/subprocess.mjs:313–332`）。这些路径未提供用户现场确认。

## 可定位的回归测试

`commands.spec.ts:20–45`、`Tasks.spec.tsx:411–423` 与 `TestWKWebViewRing` 覆盖共用入口、任务可用性、星环往返与撤权。`codexGoal.spec.ts:14–37`、`Managed.spec.tsx:77–129` 和 `ProjectHosts.spec.tsx:529–545` 分别覆盖复制文本、托管资格和安装预览。`TestCanceledOrConflictingLaunchDoesNotLoadOrWritePlan`、`TestManagementRechecksConfirmation`、`TestManagementControlStaysWithJob`、`TestManagementRequiresEvidenceAndBudget` 核对取消、冲突、重验、审批和证据。`TestInstalledFourClientRelay` 用隔离客户端与本地模拟模型验证四端接力，`TestRelayResumeIdentity` 核对 Pi 和 OpenCode 续接身份。
