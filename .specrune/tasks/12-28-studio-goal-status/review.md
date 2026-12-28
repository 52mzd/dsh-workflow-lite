# Review ledger

## Findings

### F1 · blocker · native/internal/webstudio/goal_facts.go:183

Evidence: PRD 验收第 2 项要求能查看已完成操作、待核查状态及恢复提示。以仍绑定原会话、已完成但未归档的叶任务为例，local.18 的 `core/internal/specrune/store.go:1035–1044` 写入 completed 并保留绑定。`goal_state.go:106–112` 明确支持待确认的 finish 和下一步 archive，`goal_workflow_test.go:347–400` 覆盖以 finish 为终点时 status 返回 done。工作台将全部非 in_progress 任务标为不可用，`native/internal/webstudio/goal_session.go:48,56,115`、`native/internal/follow/binding.go:35` 和 `native/internal/webstudio/binding.go:191` 也逐层排除 completed，致使用户完成任务后再打开详情，既查不到 finish 终点，也查不到归档前中断的恢复提示。协议样本虽能解码，`goal_integration_test.go:179–200` 的实际查询只覆盖 idle。

- R1 open: 将只读 status 的条件与预览、接力分开。仍需核实原项目、任务代次、会话与绑定，允许上述已完成未归档任务查询，继续拒绝新预览，补充完整入口回归。
- Fix1 fixed: `native/internal/webstudio/goal_facts.go:183–188` 对已完成未归档叶任务只开放状态查询。`native/internal/follow/binding.go:24–49` 和 `native/internal/webstudio/binding.go:186–192` 区分只读发现与接力，`native/internal/webstudio/goal_session.go:48–74,105–115` 核对任务代次、真实会话、原绑定与 CLI 当前状态。
  Proof: red first — `native/internal/webstudio/goal_integration_test.go:237` 的 `TestSharedGoalCompletedStatusOnly` 在 local.18 完成任务后期望四个只读会话，修复前实际为零并提示「共享 Goal 需要进行中的任务」。修复后四个真实驱动均返回 idle，新预览、接力和临时预览仍被拒绝，归档后选择失效。第 262–283 行以受控驱动输出覆盖 finish 终点、待归档及待核查结果。隔离环境下 hostkit、webstudio、follow、sharedgoal 四包测试通过。

### F2 · major · desktop/src/workflow/studio/GoalResults.tsx:14

Evidence: PRD 要求按 task next 展示 blocked.waitingOn 和 warnings。local.18 的 `core/internal/specrune/decompose.go:361–392` 和 `decompose_test.go:660–685` 覆盖父任务已终结但仍有活跃子任务的情形。没有任何前置依赖的子任务也会出现在 blocked 中，waitingOn 为空数组，warnings 说明父任务已结束。当前第 14 行把它计为「等待前置 1 项」，第 29 行又把空列表显示为「等待 前置任务」，给出了 CLI 没有报告的等待原因。

- R1 open: 将无等待项的阻塞与真实等待前置区分开，保留上游警告，补充空 waitingOn 的渲染回归。
- Fix1 fixed: `desktop/src/workflow/studio/GoalResults.tsx:8,15–16,32` 分别统计阻塞总数和实际等待前置的任务数。未提供 `waitingOn` 或列表为空时，任务行只显示「已阻塞」，保留父任务结束的原始警告。
  Proof: red first — `desktop/src/workflow/studio/TaskGoal.spec.tsx:179` 的 `does not invent a prerequisite when a closed parent blocks a child` 在空数组和字段缺失两例中均因命中「等待前置 1 项」和「等待 前置任务」失败。修复后两例通过，另以第 186–187 行核对混合阻塞列表的计数和真实前置任务名。TaskGoal、Tasks、commands 三组 Vitest 共 43 项通过。

## Rounds

### Round 1 — 2026-12-28

Diff: working tree vs 4e7d20a，范围为 desktop、native（含 20 个未跟踪文件）及 .specrune/spec/backend/desktop-sessions.md
Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none

Checks: git diff --check 通过。隔离 HOME 和离线依赖下，sharedgoal、hostkit、webstudio 的 14 项聚焦测试通过，含 local.18 四宿主实包预览、空闲状态和依赖归档。TaskGoal、Tasks、commands 三组 Vitest 共 41 项通过。未启动真实客户端、GUI 或模型。
Verdict: red

### Round 2 — 2026-12-28

Diff: working tree vs 4e7d20a，范围为 desktop、native（含 20 个未跟踪文件）及 .specrune/spec/backend/desktop-sessions.md
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2

- F1 · R2 verified: 核对 Fix1 的红测证据和 `native/internal/webstudio/goal_integration_test.go:226–289`，复跑 `TestSharedGoalCompletedStatusOnly` 通过。`goal_facts.go:183–188` 与 `goal_driver.go:106–125` 仅放行已完成未归档叶任务的状态查询。四个实包驱动均能核实原绑定并返回 idle，预览、接力及活动选择仍受限，归档后旧选择失效。受控状态样本覆盖 finish 终点、待归档与待确认。
- F2 · R2 verified: 核对 Fix1 的红测证据和 `desktop/src/workflow/studio/TaskGoal.spec.tsx:169–190`，复跑空数组和省略字段两例通过。`GoalResults.tsx:8,15–16,32,38–42` 按非空 waitingOn 统计实际等待的子任务，单独展示阻塞总数和父任务警告。混合列表中只列出有依据的前置任务。

Checks: `git diff --check` 通过。独立 HOME、离线依赖下，sharedgoal、hostkit、webstudio 共 11 项 Go 定向测试和 TaskGoal 全部 17 项 Vitest 通过，覆盖四宿主实包、依赖与归档、无效响应、改绑、迟到结果、双界面及隐藏。对照 local.18 随包驱动和既有测试、构建日志。未启动 GUI、真实客户端或模型，未发起共享运行。

Verdict: green
