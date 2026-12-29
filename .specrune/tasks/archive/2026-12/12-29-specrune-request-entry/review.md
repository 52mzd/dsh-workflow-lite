# Review ledger

## Findings

### F1 · blocker · native/internal/webstudio/arrangement.go:133
Evidence: prd.md:15,23 和 design.md:3,18 要求执行端已经接入 SpecRune，缺少接入条件不能误发。desktop/src/workflow/studio/arrange/runPlan.ts:49-52 只看 studio_clients.available。该字段由 native/internal/webstudio/clients.go:40-45 根据程序路径生成。RunDialog.tsx:189 仅显示接入提醒。原生执行前与交接时的 arrangement.go:133-153 只校验程序文件、指南与任务。即使没有配置宿主也会派发。复跑 TestArrangementDelivery/connection_order 通过，binding_test.go:30-38 和 execution_test.go:40-91 使用空的 CODEX_HOME、DSH_HOME 和临时项目，只提供客户端程序与 CLI。arrangement_test.go:152-174 确认两个客户端均收到请求。
- R1 open: 为编排核对所选客户端的实际接入条件，至少拦截确认缺少或已停用的宿主，区分可检查的配置与需要用户核实的加载和信任。覆盖客户端程序存在、宿主缺失时零派发，以及后续客户端失效时停止交接。保留普通接力原有条件。

### F2 · major · native/internal/webstudio/arrangement.go:82
Evidence: design.md:19 和 req:backend/desktop-sessions#arrangement-run 要求同源步骤查询与 CLI 复核。编排交接要求客户端单独执行裸命令 specrune context，plans.go:294-297 仅为有增强包的 Pi 和 OpenCode 指定 CLI。其他情形由 native/internal/runner/interactive.go:161-179、discovery.go:232-241 将客户端程序目录放在 PATH 前面，可能选中不同的 CLI。现有夹具即可区分。execution_test.go:67-91 在 Codex、DSH 同目录放置只支持 compile 和 start 的 specrune，查询 phase 会退出 1。arrangement_test.go:61-66 另建支持 phase 的 CLI 放到父进程 PATH 最前，原生预览使用后者，客户端裸命令却先找到前者。relay_guide_test.go:15-29 仅读取提示里的命令并模拟成功，无法发现差异。
- R1 open: 让编排子进程中的查询使用预览、编译与绑定时核实的同一 CLI，或在无法保证时停止派发。以冲突的两份夹具 CLI 验证实际解析路径和查询结果，保持非编排路径的现有设置。

### F3 · minor · native/README.md:110
Evidence: 文档要求展开预览核对角色资料。desktop/src/workflow/studio/arrange/RunDialog.tsx:20-46 仅显示资料类型和步骤原文。角色上下文按 design.md:19 在确认后由 native/internal/webstudio/plans.go:351-356 编译。
- R1 open: 将预览说明改成核对角色资料类型，说明实际资料在系统确认后才准备。

## Rounds

### Round 1 — 2026-12-29
Diff: working tree vs 671c7e6, d1-change-list 的 24 个文件，d1-review-sha 全部匹配。
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none
Checks: git diff --check、变更文件 Prettier、gofmt 通过。单进程 Vitest 5 组 49 项通过。离线 Go 1.27.5 复跑 TestArrangement*、TestRelayGuide、TestInteractiveTaskCLI 和 TestInteractiveTaskCLILookup 通过。核对 verification.md、桌面及原生日志、四版 CLI 隔离矩阵。未启动真实应用、客户端、模型或 Goal。

Verdict: red

### Round 1 fixes

- F3 Fix1 fixed: native/README.md 的第 6 步明确预览显示角色资料类型，系统确认通过后才按步骤准备实际资料。已核对 RunDialog.tsx 的 Handoffs 和 plans.go 的 Prepare。
- F2 Fix1 fixed: 编排的四种客户端都使用本次核验的内置或全局 CLI。子进程将该程序目录排在过滤后的 PATH 首位，设置 SPECRUNE_BIN，移除优先级更高的旧 SPECRUNE_BIN_APP。程序缺失或路径不可信时停止启动，非编排沿用原策略。
  Proof: native/internal/webstudio/plan_cli_test.go:70 和 native/internal/runner/interactive_env_test.go:129（修复前第 128 行）red→green。两份冲突 CLI 下，修复前全局四端和内置 Codex、DSH 的裸 phase 查询返回 conflict，内置 Pi 和 OpenCode 仍继承错误的应用覆盖值，四种无效路径均被接受。修复后八种组合的解析路径和正文均与预览一致，无效路径均被拒绝。日志见 $TMPDIR/specrune-visual/d-f2-{red,green}.log。
- F1 Fix1 fixed: 编排在确认前和加锁后检查全部所选端，交接与实际发送前复核当前端。Codex、Pi、OpenCode 使用本地面板核验当前项目及全局接入，DSH 核验 sdk 配置的已选宿主桥并兼容已核实的旧版安装。慢查询后复核程序、指南、任务和会话绑定。原生确认提示用户自行核实加载与信任。
  Proof: native/internal/webstudio/arrangement_test.go:139、393（修复前第 129、319 行）red→green。修复前空配置 Codex 和 DSH 仍弹出执行确认，交接时停用 DSH 后仍多发 session/prompt。修复后空配置零确认零派发，停用后仅保留首步 turn/start，已配置的两步交付和普通接力继续通过。日志见 $TMPDIR/specrune-visual/d-f1-{red,green}.log。

### Round 2 verification

- F1 R2 verified: 核对 d-f1-{red,green,package-red,english-red,english-green}.log 及 native/internal/webstudio/arrangement_test.go:139,393 的断言。arrangement.go:133-157、arrangement_hosts.go:25-112 和 plans.go:233-235,340-347,384-395 在确认前、加锁后、交接和发送前复查配置与来源。复跑空配置、停用、慢检查中失效及正常交接用例均通过。d2f-wk-integrated.log 确认缺少 Pi、移除 Codex 项目 Hooks 均在系统确认前阻止运行，交接时卸载 Codex 后该端未取得会话。
- F2 R2 verified: 核对 d-f2-{red,green}.log 及 native/internal/webstudio/plan_cli_test.go:70、native/internal/runner/interactive_env_test.go:129 的断言。plans.go:295-298 与 interactive.go:162-203 让编排四端优先使用已核实的 CLI，清除旧的应用覆盖值。复跑内置和全局两种来源下的 8 组冲突查询均与预览一致，无效路径被拒绝，普通接力回归通过。
- F3 R2 verified: native/README.md:110 与 RunDialog.tsx:20-46、plans.go:335-363 一致。预览显示角色资料类型，系统确认通过后才编译该步资料。

### Round 2 — 2026-12-29
Diff: working tree vs 671c7e6，d2-change-list 中 20 个修改文件与 11 个新增文件，审查前后 d2-review-sha 均为 31/31 匹配。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3
Checks: 独立复跑 git diff --check、gofmt、Prettier、桌面和主机两套 tsc --noEmit，Vitest 单进程 5 组 51 项，离线 Go 1.27.5 单进程 TestArrangement*、TestPlanTaskCLIPhase、TestInteractiveTaskCLI*、TestRequiredTaskCLINeverFallsBack、TestRelayGuide、TestExecutionRelayAndContinue、TestTaskProgramSource，均通过。
Evidence: 核对 d2f-wk-ring.log 与 d2f-wk-integrated.log 的包内经典和星环两次选择及原生重放，任务和需求重置，保存方案及项目工作流不变。核对四版 CLI 两组协议矩阵、桌面 76 组 719 项通过且 8 项按环境跳过、原生 18 包与竞态检查日志。两份带过期提示的调研仅作背景，现状以当前代码和隔离验证为准。本轮未启动真实客户端、模型或 Goal，插件实际加载与信任仍需在客户端核实。

Verdict: green
