# SpecRune App 自动跟随 OpenCode 与 Pi 工作流

## Goal

复用现有画布和桌面监控，从外部会话只读获取 SpecRune 任务及步骤，在经典、符文星环和浮窗中跟随更新。

## 接手顺序

这是协调任务。用 `specrune task next 12-26-app-host-follow` 选择当前可做的子任务。核心项目对应 `12-26-host-workflow-events`。无面板安装由本仓 `12-26-dsh-bridge-only` 独立处理。

## Confirmed Facts

- `native/internal/panel/hosts.go:16` 已有宿主安装入口，`native/internal/hostkit/packages.json:8` 已包含 OpenCode 和 Pi。
- `native/internal/evidence/activity.go:65`、`native/internal/follow/catalog.go:296` 和 `desktop/workflow-host/workspaces.ts:95` 分别限制活动、会话指针和画布输入。
- `desktop/src/workflow/GoStudio.tsx:438` 已有自动跟随、固定任务和可见性判断。

## Requirements

- 保持 SpecRune App 为用户入口，复用 Workflow Lite 的流程图组件和当前跟随方式。不要为每种宿主另做画布。
- 按会话、工作树、任务代次和运行身份串联来源，区分静态图、活跃会话、执行进度、失败、断连与历史回放。
- 只读接入覆盖用户手动推进和已授权的 Goal 流程。发现外部会话不授予操作该会话的能力。

## 交付物

- 只读画布接入和可回放测试。
- 原生会话发现、任务绑定与进度读取。
- 宿主包联调、跨端验收记录与使用说明。

## 验收标准

- [x] 三个子任务在此仓完成验收。Pi 与 OpenCode 两端均能实际加载宿主包，激活任务后自动显示对应图，停止后清除活跃标记。
- [x] 同仓两个任务交错运行和同名任务重建都不会串线。修复后复审显示第二轮，任务固定时不被切走。
- [x] 仅有任务文件、请求意图或失败命令时不冒充完成。经典、星环及浮窗显示一致，外部会话不能被接管。
- [x] 提供真实宿主与已打包 App 的联调记录，说明实际刷新延迟和旧版本降级。Codex、DSH 现有跟随无回归。

## Out of Scope

不新建绘图引擎，不移植 DSH 进程内服务，不把 OpenCode 或 Pi 注册成受管执行端。跨宿主 Goal 的自动继续不作为画布上线前提。

## Open Questions

无阻塞规划的问题。开始实施前按项目工作流确认范围与前置条件。
