# Review ledger

## Findings

### F1 · blocker · native/internal/webstudio/goal_action.go:69–91

Evidence: AC1、AC3 和 `desktop-sessions.md#studio-shared-goal` 要求核实运行的原绑定。local.18（`f495d2f2ac90`）在 `core/internal/specrune/goal_state.go:91–99` 对 `pending=archive` 跳过任务代次和绑定检查。`goal_guard.go:117–124,157–193` 仍可按同工作树、会话键、任务路径查到旧的 active 运行，撤权只再比对 run。工作台把该响应配给刚选中的新绑定（`goal_driver.go:164–189`），重查相同 run 和响应摘要也无法证明运行属于新绑定。

- R1 open: 归档保留同名历史时，`follow/binding.go:39–47` 会排除重复名称。以下两条路径仍只有一条同名记录。
  - 归档已登记为在途、目录尚未移动就中断。同一会话从已完成的 A 切到 B，再切回 A。`workflow_binding.go:144–153` 生成新绑定，`store.go:734–745,795–799` 保留已完成状态。隔离 Go overlay 以真实 .18 CLI 完成上述改绑，再用驱动替身返回 `active + pending=archive + inspect`。重新查询后 `decodeGoalAction`、`prepareGoal` 实测 `same task generation=true changed binding=true pending=archive prepared=cancel error=<nil>`，未执行撤权。
  - 目录已归档、确认前中断，移走历史归档、同会话重建并绑定同名任务。上游 `TestGoalWorkflowStopAtLimit/implement-review-finish-archive` 的临时验证（`pending-owner.log`）实测 `reason="active" pending="archive" previous run=true`。直接调用 `desktop/src/workflow/studio/GoalAction.ts:59–88` 时，进行中和已完成任务在 inspect 下均可停止，reconcile 且恢复参数齐全时还可打开终端或复制命令。
  - 在未能独立证明原归属时，将 `pending=archive` 只读展示并提示回原终端核实，原生层也需拒绝打开、复制和停止。保留原绑定下 `pending=finish` 及 `next=archive` 且无在途操作或 `pending=recheck` 的合法收尾路径。
- Fix1 fixed: `native/internal/sharedgoal/actions.go:17–37` 与 `native/internal/webstudio/goal_window.go:34–37` 共用运行归属校验。归档在途时保留查询，拒绝恢复和停止。`desktop/src/workflow/studio/GoalAction.ts:61–86`、`GoalHandoff.tsx:67` 和 `GoalResults.tsx:189–196` 隐藏交接操作、拦截直接请求并提示回原终端核实。
  Proof: red first — `native/internal/webstudio/goal_archive_test.go:46,55,58` 的 `TestSharedGoalPendingArchiveAfterRebind` 用真实 local.18 CLI 在临时项目中完成 A→B→A 改绑，驱动替身返回归档在途。修前停止未受限，解析和准备均接受旧运行。`native/internal/sharedgoal/actions_test.go:128` 修前两次生成 cancel、一次生成 resume，`desktop/src/workflow/studio/TaskGoal.spec.tsx:831` 在 inspect 和 reconcile 下均出现操作。修后上述断言、sharedgoal 全包、8 项工作台 Go 用例及 36 项 TaskGoal 用例通过，覆盖待确认完成、归档前复验、尚未开始归档和普通 inspect 停止。

### F2 · major · native/internal/webstudio/goal_window.go:45–49

Evidence: AC1 要求冲突时不提供可误用的执行操作。`goal.go:62–76,146–170` 在查询状态时沿用首次加载的会话选项。`goal_session.go:93–104` 对状态查询读到了最新的忙闲信息，却只在预览时检查。`goal_driver.go:164–170` 仍把原选项写入快照，导致界面根据过期的忙闲状态提供恢复操作。

- R1 open: 在隔离 Go overlay 中通过真实任务和 Pi 会话夹具加载可用选项，再向夹具追加一条尚未回复的用户消息。驱动替身返回可恢复的 active 状态，重新查询并调用 `qualifyGoal` 得到 `sessionBusy=true snapshotBusy=false actionBlock="" stopBlock=""`。此时双界面仍可选恢复和复制，直到 `goal_action.go:148–152` 才拒绝，未启动终端。应将本次查询核实到的会话冲突传给恢复操作，保留状态查看、独立合格的停止以及交接时的复核。
- Fix1 fixed: `native/internal/webstudio/goal_session.go:87–123` 返回已核实的会话，`goal_driver.go:164–171` 将驱动返回后复核到的忙闲和会话证明写入本次快照。保留原绑定核对、状态查看、独立停止资格和交接前对该快照的复核。
  Proof: red first — `native/internal/webstudio/goal_session_test.go:59–60` 的 `TestSharedGoalStatusRefreshesSession` 用真实临时 CLI 和受控驱动在查询中向 Pi 追加未回复消息，修前断言失败，实得 `recovery="resume" actionBlock="" stopBlock=""`，预期 `actionBlock=errGoalBusy.Error()`。修后同测通过，64–85 行另核实忙时可准备停止、拒绝恢复，空闲后可恢复，再有回复时旧证明失效。含四端查询、改绑、已完成任务及执行冲突的 5 项定向测试均通过。

## Rounds

### Round 1 — 2026-12-28

Diff: 工作树相对 `85f0c31` 的 `desktop/`、`native/`（含未跟踪文件）及 `.specrune/spec/backend/desktop-sessions.md`。
Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none

定向复测通过 34 个前端用例和 11 个 Go 用例，另用两个临时 overlay 探针复现以上问题。核对了四端、经典与星环共用入口、范围与轮次、过期交接、并发、完成后收尾和停止确认，以及既有构建、类型检查、Vitest、原生测试、vet、伪终端交接日志。未启动用户应用、调用模型或输入确认码。

Verdict: red

### Round 2 — 2026-12-28

Diff: 工作树相对 `85f0c31` 的 `desktop/`、`native/` 和 `.specrune/spec/backend/desktop-sessions.md`，共 28 个已跟踪改动和 26 个未跟踪文件。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2

- F1 R2 verified: 核对 Fix1 的先失败断言与 local.18 的 `goal_state.go:91–99`、`pending-owner.log`。`native/internal/sharedgoal/actions.go:17–37` 对恢复和停止共用原绑定检查，`native/internal/webstudio/goal_window.go:34–37` 在归档在途时同时禁止两项操作。`goal_archive_test.go:25–59` 的真实改绑回归、`actions_test.go:108–129` 和 `desktop/src/workflow/studio/TaskGoal.spec.tsx:816–856` 均通过。核实 inspect、reconcile 下只读，未发出打开、复制、停止请求，待确认完成和归档前复验仍可用。
- F2 R2 verified: 核对 Fix1 的先失败断言。`native/internal/webstudio/goal_session.go:94–123` 和 `goal_driver.go:164–171` 将驱动调用后核实的会话及证明放入快照。`goal_session_test.go:44–85` 复测通过，查询期间新增未回复消息会阻止恢复，保留查询和经核实的停止。空闲后可恢复，后续回复使旧证明失效。

独立复测通过 47 个前端用例和 24 个 Go 顶层用例。三个包的 go vet、变更文件格式及 git diff --check 均通过。核查了经典与星环入口、四端预览与启动参数、明确追加轮次、仅点击打开终端、单独复制、交接失效、写入互斥和停止去重。核对基本版、增强包、两套 DSH 桥、托管与接力的替身回归和构建记录。修后 `final-handoff.log` 中四个真实驱动均到达官方伪终端确认提示，断开后为 idle。需要真实客户端的集成用例按隔离要求跳过。本轮未启动图形应用、真实客户端或付费模型，未输入确认码。

Verdict: green
