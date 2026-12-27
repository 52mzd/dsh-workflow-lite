# Review ledger

## Findings

无。

## Rounds

### Round 1 — 2026-12-24
Diff: 8208ef6 → 48364033e08e8f528d3426e9da3dc9f8136885d4（22 个文件）
Reviewer: specrune-check
Candidate: green
New: none
Verified: none
Notes: 原生端已删除旧模式读写、入口、专属布局和时钟。回溯里的项目目录与未绑定会话使用 projects 刻字，切换步骤时保留原镜头。预览与全桌面的双击、拖动、缩放、玻璃偏好、空白穿透和按实际轮次查看对话均有回归覆盖。独立候选 launcher 默认测试、upstream 聚焦测试两遍、go vet、Go 格式检查均通过。前端候选四文件与工作区一致，16 项聚焦测试、Prettier、tsc --noEmit、git diff --check 和 specrune specs --check 通过。本次布局取舍保留在任务记录。
Verdict: green
主审核对了独立候选和本机体验版。测试在旧版的四种偏好下都因出现视图切换控件而失败，修改后通过。原生测试、竞态检测、集成测试与 macOS 窗口验收通过。桌面前端 366 项通过、2 项跳过。旧窗口有三个模式按钮，新版从月相进入项目、选择实际步骤、切换文档和记录、返回及收起重开均未出现旧控件。回溯继续收到当前 Codex 任务的执行步骤。
