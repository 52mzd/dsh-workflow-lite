# 验证记录 · SpecRune App 自动跟随 OpenCode 与 Pi 工作流

| 证据项 | 内容 |
| --- | --- |
| 状态 | VERIFIED · 仅覆盖下述基线事实和隔离试验 |
| 基线 | dsh-workflow-lite `2ce46cd62f` 的本地工作树，含当时尚未提交的改动 |
| 时间 | 2026-12-26 |
| 来源 | 下列源码入口和上次调研的隔离实验 |

## 源码入口

- `native/internal/panel/hosts.go:16` 已有宿主安装入口，`native/internal/hostkit/packages.json:8` 已包含 OpenCode 和 Pi。
- `native/internal/evidence/activity.go:65`、`native/internal/follow/catalog.go:296` 和 `desktop/workflow-host/workspaces.ts:95` 分别限制活动、会话指针和画布输入。
- `desktop/src/workflow/GoStudio.tsx:438` 已有自动跟随、固定任务和可见性判断。

## 已观察到的行为

随包工作流服务对相同的临时任务和合成步骤，四端均有静态图，Codex、DSH 各有一个运行实例，OpenCode、Pi 为零。临时只读放行后，两个新增宿主都能在同一图内完成实现、评审、修复、复审展示。没有对在用 App 做修改。完整自动发现和真实联调尚待实现。

## 证据边界

实验用临时项目和合成数据。进度回放、真实 CLI 测试和真实宿主加载分别记录。此处没有对计划中的功能作验收结论。
