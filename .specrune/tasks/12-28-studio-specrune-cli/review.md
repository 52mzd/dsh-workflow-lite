# Review ledger

## Findings

无。

## Rounds

### Round 1 — 2026-12-28
Diff: 033cf34..9b3d457（native、desktop、.specrune/spec）及当前工作区 desktop/panel/host.test.mjs 和父任务材料
Reviewer: specrune-check
Candidate: green
New: none
Verified: none

- 已按当前源码重核两份基于 `033cf34` 的旧调研。三个子任务的归档账本均在第二轮核实前次发现。提交顺序为 `5abc55d`、`dafe687`、`1bcd48a`，与 `next-*.json` 相符。最后的 `next-parent.json` 中就绪、受阻、提示均为空。
- AC1。核对 `native/internal/hostkit/receipts.go:36–84` 与 `native/internal/webstudio/binding_cli.go:126–164`，绑定、读取回执及准备 Goal 驱动复用已校验的同版 CLI。对照 `TestPackagedTaskBindingAndFollow`、`TestReceiptBindingIntegrity`、`TestSharedGoalSelectionLifetime`、`TestTaskProgramSource`、两套 DSH 桥回归，以及 `desktop/panel/host.test.mjs:325–441` 的 Pi 和 OpenCode 全局及项目安装升级、撤除和改动保留用例。
- AC2。沿 `goal_facts.go`、`goal_session.go`、`goal_driver.go` 和 `goal_action.go:112–161` 核对材料、父任务依赖、绑定、预览及运行状态。交接前复查身份、材料和运行，临时观察不提供控制权限。对照 `TestSharedGoalDependencies`、`TestSharedGoalFourDrivers`、`TestSharedGoalActionChanged` 以及迟到结果、归档在途、会话忙闲与停止结果不明的回归。
- AC3。核对 `desktop/src/workflow/studio/TaskGoal.spec.tsx:112–160` 的两种外观、文件与终点选择、回修和复审轮次。核对 `native/internal/webstudio/goal_handoff.go:93–105` 的复制与显式打开分支、一次性交接和独立停止确认。四端无终端时均拒绝执行，`final-handoff.log` 记录四端在伪终端提示后断开仍为 `idle`。原会话托管、接力资格和无增强包路径见 `review1-basic-regression.log` 的 44 项。
- 独立复测。使用临时 HOME、打包的 Node.js 24.24.0 和 `0.18.1-local.18` 运行 `node --test --test-concurrency=1 --test-name-pattern='opt in to the installed SpecRune CLI' desktop/panel/host.test.mjs`，1 项通过。改动的 .mjs 语法检查和 `git diff --check 033cf34 -- native desktop .specrune/spec` 通过。91 份变动文件与独立构建副本一致。复核 `parent-vitest.log` 的 68 文件、642 通过、8 跳过，`final-go.log` 的 19 包、797 通过、10 跳过及 `review2-packaged.log` 的 9 项通过。另核对基础版、旧版、类型检查、vet 和竞态检查日志。
- 独立核对 `archive-1bcd48a` 三份压缩包的 SHA-256、程序架构、文件内容及资源锁。macOS arm64、Linux x64、Windows x64 的 130、125、121 份应用文件各自与构建副本逐字节相符。每包 7 份基础归档，增强归档分别 6、6、3 份，版本标记和 SHA-512 均符合 `packages.json`。Linux 和 Windows 限交叉构建与静态检查，Windows 保留手动流程。未启动真实 GUI、终端窗口、客户端或模型，未输入确认码，未验证付费运行及真实四端接力。

Verdict: green
