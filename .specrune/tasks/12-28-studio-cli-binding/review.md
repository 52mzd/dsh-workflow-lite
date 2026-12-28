# Review ledger

## Findings

### F1 · blocker · native/internal/runner/interactive.go:175-178
Evidence: PRD 要求绑定、相应任务操作和回执读取使用同代 CLI。关联任务的 Pi 与 OpenCode 只有插件通过 `SPECRUNE_BIN` 指向内置程序，进程的 `PATH` 仍按 `ClientSearchPath` 查找。工作台在 `desktop/src/workflow/studio/specRuneRelay.ts:81` 明确要求以裸命令执行 `specrune context --mode phase --step 2.1`。在隔离 HOME 和 Git 项目中核对两套锁定归档的 SHA-512 后，将 0.18.0 放在 PATH 首位，SPECRUNE_BIN 指向 local.18。分别用 local.18 绑定 Pi、OpenCode 并通过公开的 workflow.record 发送 active，以各自的 SPECRUNE_CONTEXT_ID 执行上述命令。两次均退出 0 且输出 435 字节，但 workflow.read 中各会话仍只有 bind、active。改用 local.18 绝对路径后两端均新增 guide 2.1。当前 `interactive_env_test.go` 仅收集 SPECRUNE_ 变量，无法检出该分流。
- R1 open: 仅对已选定内置程序的关联任务 Pi 和 OpenCode 子进程，确保裸命令也解析为这份已校验的 CLI。补测 PATH 上有旧版本和没有外部 CLI 的情形，保持父环境、其他客户端和普通接力不变。
- Fix1 fixed: `native/internal/runner/interactive.go:178-192` 仅为关联任务且已选内置程序的 Pi、OpenCode 子进程优先搜索该目录，沿用客户端目录过滤与去重。目录不可信或无法解析为同一程序时中止启动。父环境、普通接力、Codex 和 DSH 保持原状，待下一轮复审。
  Proof: red first — `TestInteractiveTaskCLILookup` 在 `native/internal/runner/interactive_env_test.go:68`（修复前第 60 行）的裸命令断言上失败。两端的 legacy-first 均找到旧版，no-external 均找不到程序。修复后四例及 runner 全包通过。主会话在旧版优先的隔离环境使用真实 local.18 核对，两端裸命令均新增 guide 2.1。
- R2 verified: 核对上述 Proof 和 `native/internal/runner/interactive_env_test.go:58-111`。从 `native/internal/webstudio/plans.go:274-279` 跟到 `native/internal/runner/interactive.go:161-192`，关联任务的 Pi、OpenCode 在子进程内将受信 CLI 目录置于 PATH 首位，且核对解析结果与插件使用的 CLI 一致。复跑 legacy-first、no-external 四个子例，以及无效目录拒绝、父环境和其他客户端隔离测试，均通过。

## Rounds

### Round 1 — 2026-12-28
Diff: 工作树对照 033cf34，限 desktop、native，含未跟踪的 runner/interactive_env_test.go 和 webstudio/task_program_test.go。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none
Checks: git diff --check 通过。临时 HOME、GOMAXPROCS=2、GOFLAGS=-p=1、GOPROXY=off 下复跑 TestReceiptKitSelection、TestTaskProgramSource、TestPackagedTaskBindingAndFollow 和 TestInteractiveTaskCLI 均通过。核对主会话的 first-go.log 与 first-vitest.log。额外离线命令验证复现 F1，无图形客户端和真实模型。
Promote: 工作台对已关联任务的绑定、任务操作及观察共用受信包，缺包保留外部程序，损坏或确认后来源变化应阻止操作。补充 backend/index.md#desktop-host-source，保留独立客户端的原有解析顺序。
Verdict: red

### Round 2 — 2026-12-28
Diff: 工作树对照 033cf34，限 desktop、native 和 .specrune/spec/backend/index.md，含未跟踪的 native/internal/runner/interactive_env_test.go 与 native/internal/webstudio/task_program_test.go。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1
Checks: git diff --check 与变更 Go 文件的 gofmt -l 无输出。临时 HOME、GOMAXPROCS=2、GOFLAGS=-p=1、GOPROXY=off 下复跑 TestInteractiveTaskCLI 系列、TestReceiptKitSelection、TestTaskProgramSource、TestPackagedTaskBindingAndFollow 均通过。使用本地 .18 实包核对六个目标平台，复跑 .16 升级和卸载的面板用例，go-hosts、ProjectHosts 和 commands 三个测试文件共 50 项通过。核对主会话 first-go.log、first-vitest.log 和 first-fixed-webstudio.log。仅追加本账本。
Promote: R1 的规则已在 backend/index.md#desktop-host-source 补充，独立客户端继续沿用原有设置。
Verdict: green
