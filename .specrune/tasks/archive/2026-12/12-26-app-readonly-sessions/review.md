# Review ledger

## Findings

### F1 · major · desktop/workflow-host/reviewReplay.ts:49–78，follow.ts:665–693

Evidence: `fixture` 中 Pi 首次只报 2.2@t3，读 `run/list` 和 `run/load`，随后补齐 2.1@t0、2.2@t1、2.3@t2、2.2@t3。用同一 ID 再读，`assert.deepEqual(actual.log, restarted.log)` 失败。流水第一轮评审开始于 t3，结束于 t1，重启后才恢复为 t1 开始。将这四条按 24 种顺序逐次追加到 OpenCode，22 种输入得到的事件时间序列与完整回放不同。另测先收到完整顺序，再追加另一宿主的 2.2@t2，令修复次序失去唯一性。此时旧图保留第二轮，浮窗与重启后实例均为第一轮，`assert.equal(live.nodes['2.2'].round, diagram.rounds['2.2'])` 实得 2，期望 1。
- R1 open: 回放按已存轮次跳过旧事件，无法纠正迟到回执改变的顺序或已失效的轮次。补齐或更正时应基于有效记录校正已有流水，保持实例标识不变，避免结束早于开始的记录。对应 PRD 的四宿主执行轨迹与二审、执行清单的乱序回放和 req:backend/desktop-sessions#observed-trail。
- Fix1 fixed: `desktop/workflow-host/follow.ts:93,317–332,755–782` 用同源合并回执或旧宿主完整的带时标步骤重算原 ID 的瞬态流水和复审轮次。撤销来源时只沿用归属仍有效的旧版快照，继续独立核对受管会话。
  Proof: 修复前 `desktop/workflow-host/observedRounds.test.mjs:115,145` 的迟到前缀与冲突回执断言分别出现重启前后流水不同、二审轮次 2 与 1 不符，`:239` 另复现撤销 Pi 后 DSH 历史丢失。修复后定向 112 项通过，单跑 `external.test.mjs` 41 项通过。打包服务四宿主累计投递 96 种、Pi 和 OpenCode 单条窗口 48 种排列均与冷启动回放一致，详见 `readonly-fix1-checked.log`。

- R2 reopened: Fix1 的迟到与冲突断言、撤回后保留 DSH 部分投影的断言均已通过。原问题仍能沿旧宿主的实际调用记录和混合来源复现。见 `desktop/workflow-host/follow.ts:93–103,317–320,391–394,778–782` 与 `reviewReplay.ts:49–78`。带 calls、投影或受管报告时跳过重建，但仍用旧实例逐轮补写，已开始的首审无法校正开始时间。
  Evidence: 在 `fixture.mjs` 中让 DSH 或 Codex 的 `external.scoped=true`，以 `{tool:'exec',command:'specrune context --mode phase --step '+id,at}` 组成 calls。首读只有 2.2@t3，再按 t3、t1、t0、t2 投递完整的 2.1@t0、2.2@t1、2.3@t2、2.2@t3。同 ID 的 `run/load` 首审开始 t3、结束 t1，重启后首审开始和结束均为 t1。该格式见 `native/internal/follow/upstream.go:417–455`。对两宿主分别改用 steps 或 calls，交叉加入另一行仅含 2.1 的 DSH 投影和独立的 Codex 受管会话，16 组中只有两组纯 steps 与冷读一致，受管归属始终正确。另核对 `readonly-r2-before-{scoped,projection,unscoped,steps,managed}.log`，五类 calls 输入各 48 种顺序中 44 种失败。
  Evidence: 先投递完整四条，再去掉最后一条 2.2@t3，最后原样恢复。DSH 和 Codex 的 scoped calls 令同一实例的 2.2 轮次为 2 → 2 → 3，缩短时追加了 t1 的完成记录，早于 t3 的开始。旧宿主纯 steps 为 2 → 1 → 2，`completePhases` 仅比较去重后的卡片，未识别缺失的同 ID 后续访问。Pi 和 OpenCode 的工作台为 2 → 2 → 2。请以有效的各次访问核对乱序与重复投递，保留部分投影和受管归属，确保重复恢复同一组记录不会增加轮次。
- Fix2 fixed: `desktop/workflow-host/follow.ts:185–216,252–294,508,742–770` 按任务代次、宿主、会话和启动时间隔离已确认的阶段，同源按时间和步骤合并，每次保留最近 512 条供缩窗补齐。旧投影和受管归属独立恢复，派发提议只取本次报告。`reviewLoop.ts:24–38,69–101` 和 `reviewReplay.ts:39–72` 用当前有效访问重算原实例 ID 的评审邻接关系、轮次和时间流水。
  Proof: 修复前 `desktop/workflow-host/observedRounds.test.mjs:340,373` 的 12 条迟到及缩窗回归失败，首审开始 t3 而冷读为 t1，另以 `:405` 复现同一运行分行上报后缩窗丢失二审，见 `readonly-fix2-red.log`、`readonly-fix2-red-extra.log`。修复后同 ID 缩窗再恢复为 2 → 2 → 2，`:427` 验证撤回派发后无残留。构建、主机类型检查、8 文件 126 项测试和格式检查通过，打包服务单条窗口 48 种、四宿主累计 96 种、旧命令 240 种排列及 168 项交叉检查全部通过，见 `readonly-fix2-check3.log`、`readonly-fix2-format.log`、`readonly-fix2-after-permutations.log`。

- R3 verified: 已核对 Fix2 的 Proof。`readonly-fix2-red.log` 中 12 项断言分别复现首审开始晚于完成、缩窗新增倒序流水或丢失轮次，`readonly-fix2-red-extra.log` 复现同来源分行上报后丢失二审。复跑 `desktop/workflow-host/observedRounds.test.mjs:340,373,405,427` 通过。两种旧宿主的命令、步骤、部分投影及受管归属交叉回放均与冷读一致，同一 ID 在缩短和恢复窗口时保持第二轮，撤回派发后无残留。

### F2 · major · desktop/workflow-host/follow.ts:136–142,295–304,412–417

Evidence: 让 Pi 提供 2.2@t0，OpenCode 在同一任务代次提供 2.3@t1、2.2@t1，t1 晚于 t0。OpenCode 自身无法选择光标，旧 Pi 光标仍然生效。把后两条对调，`assert.deepEqual(first.nodes, second.nodes)` 失败，2.2 从 running 变成 done。第一次读取时星环已因并列时间隐藏活动步骤，经典画布与浮窗仍高亮 2.2。
- R1 open: 仅检查旧光标的时间不能排除更新且互相冲突的回执。应在最新可信事件时间判断冲突，禁止输入顺序决定当前活动步骤。对应 req:backend/desktop-sessions#observed-trail 及新增的 #readonly-receipts。
- Fix1 fixed: `desktop/workflow-host/follow.ts:315–327` 与 `launcher.ts:134` 共用 `ring/visits.ts:27` 的最新访问冲突判断，遇到同刻不同步骤时清除旧光标和活动宿主。
  Proof: 修复前 `desktop/workflow-host/observedRounds.test.mjs:171`（首次运行时第 166 行）对调两条同刻回执后，2.2 从 running 变成 done。修复后同一断言通过，三个视图均不选活动步骤，较新的明确回执可恢复高亮，见 `readonly-fix1-red.log` 与 `readonly-fix1-checked.log`。

- R2 verified: 核对 `readonly-fix1-red.log` 的并列光标失败断言，复跑 `desktop/workflow-host/observedRounds.test.mjs:171` 通过。反转最新冲突组后工作台无运行节点，浮窗与星环均无活动步骤，后续明确回执可恢复高亮。

- R3 verified: 核对 Fix1 的 Proof 与 `readonly-fix1-red.log` 中翻转回执改变运行节点的断言。复跑 `desktop/workflow-host/observedRounds.test.mjs:171` 通过。最新时间冲突时三个视图均无活动步骤，后续明确回执可恢复。

### F3 · major · desktop/workflow-host/runtime.ts:178–187，launcher.ts:80–88

Evidence: 用同一任务的 Pi 2.1@t 和 OpenCode 2.2@t 作为仅有的两条回执。`assert.deepEqual((await graph()).progress.taken, [])` 失败，实际为 `['2.1->2.2']`。浮窗的同一条边也为 taken，星环的 taken 为空。普通边仅由两张卡均已开始推断，只有星环排除了并列时间。
- R1 open: 将有效回执的并列判断用于经典画布和浮窗的已走边，没有其他有序访问证明时不应确认该跳转。对应 req:backend/desktop-sessions#observed-trail 的同时间不可猜序约束。
- Fix1 fixed: `desktop/workflow-host/follow.ts:352–362` 统一计算已走边，`runtime.ts:177` 和 `launcher.ts:86` 都复用 `ring/visits.ts:34–59` 的时序证据。普通浮窗不返回星环的访问身份。
  Proof: 修复前 `desktop/workflow-host/observedRounds.test.mjs:190`（首次运行时第 185 行）仅有并列回执时错误返回 `2.1->2.2`，期望空数组。修复后三视图均通过，独立有序访问和旧版有序批次仍保留该边，见同文件第 195–210、276 行和 `readonly-fix1-checked.log`。

- R2 verified: 核对 `readonly-fix1-red.log` 的多余已走边断言，复跑 `desktop/workflow-host/observedRounds.test.mjs:190,276` 通过。仅有同刻回执时三视图均无已走边，补充有序证据后可确认跳转，旧命令分段有序的边保留。

- R3 verified: 核对 Fix1 的 Proof 与 `readonly-fix1-red.log` 中多出的 `2.1->2.2`。复跑 `desktop/workflow-host/observedRounds.test.mjs:190,276` 通过。仅有并列回执时三个视图均不确认该边，独立有序回执及旧版同一命令的有序分段仍可确认。

## Rounds

### Round 1 — 2026-12-26
Diff: 隔离副本 `/private/tmp/wl-bridge.8BGlh9r7/stage` 相对同级 `readonly-tree` 的 10 个文件，按 `readonly-r1.paths` 在内存重建补丁，与 `readonly-r1.diff` 逐字节一致，SHA-256 `6d3804ca7b39f5b5c067a5f2407a8a0d94b88afb85c9b74982d9b467784f7372`。
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none
Checks: 已读任务、检查清单、引用规范和双方桥契约。Prettier、`npm run typecheck:host`、四宿主与旧版控制等 8 组 103 项 Vitest 通过，复核全套 497 项通过和 3 项跳过的记录及两包 Go 测试记录。同 ID 控制隔离、授权撤销、任务重建和无新投影均有回归覆盖。另用同一打包夹具在临时项目补测迟到事件及并列冲突，复现 F1 至 F3。
Verdict: red

### Round 2 — 2026-12-26
Diff: 隔离副本 `/private/tmp/wl-bridge.8BGlh9r7/stage` 相对同级 `readonly-tree` 的 12 个文件。按 `readonly-r2.paths` 在内存重建补丁，与 `readonly-r2.diff` 逐字节一致，SHA-256 `6e6c4a846db21caf7e048b6b135fbd7269b2e839d46971c10a086fcc52c2854b`。
Reviewer: specrune-check
Candidate: red
New: none
Verified: F2, F3
Reopened: F1
Checks: 逐项复核 Fix1 的失败证据和当前断言、任务文档、检查规范与双方桥契约。独立运行 Prettier、`npm run typecheck:host`、8 组 Vitest 共 112 项均通过。复核全套 506 项通过、3 项 Windows 条件跳过及 Go 两包通过记录。打包 Node 重跑 `all-perm.mjs`、`window-stress.mjs` 和 `play.mjs`，共 1666 个请求，无失败或控制事件。另在隔离夹具核验旧宿主调用、DSH 部分投影、混合受管来源、乱序和缩短后重复投递，复现 F1。未更改代码或用户安装。
Verdict: red

### Round 3 — 2026-12-26
Diff: 隔离副本 `/private/tmp/wl-bridge.8BGlh9r7/stage` 相对同级 `readonly-tree` 的 13 个文件。复审前后均按 `readonly-r3.paths` 在内存重建补丁，与 `readonly-r3.diff` 逐字节一致，SHA-256 `a20979b771db65053c1e6c8fc40ff037613d9a4b1d739fe4c5653fa0e1ea2378`。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3
Checks: 复核任务材料、检查清单、引用规范和双方桥契约。独立复跑 Prettier、主机类型检查、8 组 126 项 Vitest 和 Go 的 follow、upstream 两包均通过。复核全套 520 项通过与 3 项 Windows 条件跳过的记录。用打包 Node 重跑四宿主、乱序、缩窗、混合归属与原始命令检查，共 10,392 次请求，零失败、零控制事件。另用隔离夹具把 DSH 或 Codex 原始调用与 Pi、OpenCode 分成三个同 ID 的来源，12 种上报顺序下工作台流水、二审、浮窗和星环一致，撤回两个来源后仅余第三个来源的步骤。核对同名任务重建、控制权限和只读回放无新投影。本轮只验证服务接入，原生发现与真实宿主联调留给后续任务。
Promote: 观察记录和受管控制独立核验 → req:backend/desktop-sessions#readonly-receipts，候选已包含，补充既有的 #observed-trail 和 #preview-authority。
Verdict: green
