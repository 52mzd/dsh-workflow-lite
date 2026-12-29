# Review ledger

## Findings

### F1 · blocker · desktop/src/workflow/studio/arrange/runPlan.ts:86

Evidence: `prd.md:34` 要求交付正确的角色上下文。用实际的 `parseWorkflowSteps`、`reviewSteps`、`saveLibrary`、`previewPlan` 和 `submitPlan` 做内存验证，只替换存储和 RPC。项目包含 `#### 2.1 Implement` 与 `#### 2.4 评审`，后者正文为「依照 check.jsonl 独立审查。」。`src/sources/specrune/reviewSteps.ts:20-35` 认定 2.4 为评审，但预览和提交均得到 `{step:"2.4",host:"codex",role:"implement"}`。改名为「审核」也得到同样结果。反过来，`Preview build` 因包含 `review` 被判成 `check`。`desktop/src/workflow/studio/specRuneRelay.ts:9-14` 只按标题部分词语猜测，编排没有角色调整入口，`native/internal/webstudio/plans.go:358-363` 直接用该角色编译材料。
- R1 open: 让编排用完整项目定义核实已有明确评审语义的步骤，避免把普通单词中的片段当评审。保留项目对编号的自定义及已有接力的个人分工。回归覆盖上述中英文标题从预览到提交的角色，确认评审取得检查资料。

### F2 · major · native/internal/webstudio/arrangement.go:75

Evidence: `prd.md:26,35` 要求编排界面支持中英文。英文页面在 `desktop/src/workflow/studio/arrange/RunDialog.tsx:210-227` 显示英文确认入口，之后 `native/internal/webstudio/window.go:100` 固定原生语言为 zh-Hans。`native/internal/webstudio/execution.go:247-251,277-297,308` 与 `arrangement.go:70-76` 仅以中文显示新编排的系统确认，包括新会话绑定、插件信任、发送材料和费用风险、执行与取消。以 `LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8` 复跑 `TestArrangementCancel`，`arrangement_test.go:125` 对「逐步确认」和「插件已加载并受信任」的中文断言仍通过。
- R1 open: 让英文用户在该编排确认框中也能读懂授权范围、风险、操作和取消方式。可提供英文或双语提示，保留同一次原生确认、实际项目名称和客户端信息，补相应断言。原有普通接力和共享 Goal 确认无需改变。

## Rounds

### Round 1 — 2026-12-29

Diff: cf5c6a3 到 3c1b4ec 的三个子任务集成，并核对工作树新增的 `native/internal/webstudio/arrangement_packaged_test.go`，`p1-review-sha` 1/1 匹配。父任务此前无账本。
Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none

独立复跑带增强包的 TestPackagedArrangementDelivery、TestWorkflowStepRPC、编排取消与交付、接入缺失和变更、CLI 来源、旧接力及续接，均通过。隔离副本与工作树的受影响源码逐文件一致，根目录定向 3 组 105 项、桌面 7 组 97 项通过。gofmt、当前差异和本任务产品路径的 git diff --check 通过。扩展至全部历史归档会报告 12-21 和 12-23 旧任务材料中的空白字符。

复核三个子任务的账本与验证、四版 88 次原文比对、14 步页面对照、两组客户端矩阵、构建类型检查和测试日志。pf2-wk 两个独立进程的 PLAN 逐字节相同，两份 SUBMIT 与 d2f-wk-ring 的原生重放输入逐字节一致，任务及需求在第二次重选。新安装包用例覆盖长文、相邻步骤、未接入、确认后编译、真实绑定和无步骤证据。项目 workflow.md 摘要与起始记录一致，hostkit 锁与普通编译口径未变。本轮未启动真实客户端、应用、模型或共享 Goal，只写入本账本。

主会话复核了项目评审标题的识别、预览到角色编译的调用链及原生确认文本。F1、F2 均成立。

Verdict: red

- F1 Fix1 fixed: 编排核对完整项目指南的编号与标题后，复用跟随图的显式评审标题判定。修复步骤优先，英文匹配完整单词。跟随图的默认编号不参与分工，已保存接力的个人角色和备注保留。
  Proof: desktop/src/workflow/studio/arrange/runPlan.spec.ts:63-89、desktop/src/workflow/studio/specRuneRelay.spec.ts:94-108。修复前 8 例在预览和提交时都给错角色，修复后 52/52 通过。改号的「评审」「审核」及带标记的检查步骤提交 check，2.2 Preview build 和修复步骤提交 implement。命令 `cd desktop && nice -n 12 ./node_modules/.bin/vitest run --maxWorkers=1 src/workflow/studio/arrange/runPlan.spec.ts src/workflow/studio/specRuneRelay.spec.ts src/workflow/studio/Relay.spec.tsx src/workflow/studio/workflowGuide.spec.ts src/workflow/studio/arrange/storage.spec.ts`，日志 p-f1-red.log、p-f1-green.log。根目录 `nice -n 12 ./node_modules/.bin/vitest run --minWorkers=1 --maxWorkers=1 tests/host/specruneReviewSteps.spec.ts` 通过 7/7。

- F2 Fix1 fixed: 英文界面仅在本次编排提交时传入固定语言标记。原生端只接受 zh 或 en，省略时仍为中文。系统确认按所选语言展示任务、步骤、客户端、模型与路径、CLI 来源、插件信任、逐步授权和风险提示。保存方案、普通接力和共享 Goal 的确认规则保持不变。
  Proof: desktop/src/workflow/studio/arrange/runPlanLocale.spec.ts:33-46、native/internal/webstudio/arrangement_test.go:124-166、native/internal/webstudio/arrangement_unit_test.go:26-28,47-68。修复前英文提交缺少 locale，接通参数后英文确认仍显示中文，修复后中英文按钮、取消不派发、全局与内置 CLI、OpenCode 权限及拒绝自定义文案均通过。命令 `cd desktop && nice -n 12 ./node_modules/.bin/vitest run --maxWorkers=1 src/workflow/studio/arrange/runPlanLocale.spec.ts`、`cd native && nice -n 12 go test -count=1 ./internal/webstudio -run '^TestArrangement(Cancel(English)?|WireContract|OpenCodeConfirmation)$' -v`。日志 p-f2-red-desktop.log、p-f2-red-alert-native.log、p-f2-green-*.log。扩展回归桌面 105/105、原生 29/29，见 p-f2-regression-desktop.log 和 p-f2-final-native.log。

- F1 R2 verified: 已核对 Fix1 的断言与修复前后日志。原先八例的预览和提交均给错资料类型。现在 `src/sources/specrune/reviewSteps.ts:22-36` 与 `desktop/src/workflow/studio/specRuneRelay.ts:10-16` 共用明确评审标题的判断。`arrange/runPlan.ts:66-86,122-132` 核对当前项目的编号及标题后沿用同一次预览的分工，`native/internal/webstudio/plans.go:358-363` 传给角色编译。安装包的两种改号项目中，2.2 Preview build 均收到实施资料，2.4 评审或审核均收到检查资料。默认项目分工和旧接力的个人分工与备注也通过回归。
- F2 R2 verified: 已核对 Fix1 中缺少语言标记、英文界面仍弹出中文确认的两次失败断言及修复后的测试。`arrange/runPlan.ts:123-132` 只在英文提交时增加 locale。`native/internal/webstudio/arrangement.go:45-51,75-85` 与 `execution.go:197-204,258-267,293-334` 按本次编排语言生成原生确认和操作，保留插件信任、发送范围、费用、权限与取消提示。省略语言仍用中文，非法语言及自定义确认文案被拒绝。取消后未编译、绑定或发出请求。

### Round 2 — 2026-12-29

Diff: f508725 至工作树中 p2-change-list 所列 13 个文件，含两个新增测试。工作树及 ship 副本与 p2-review-sha 均为 13/13 一致。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2

独立复跑根目录 2 组 26 项、桌面 10 组 105 项和原生 webstudio 23 个顶层用例，全部通过。原生测试使用 upstream 构建标签和隔离的增强包，覆盖长文预览、真实 CLI 绑定、无证据不推进、确认时与交接时的失效检查、普通接力和共享 Goal 确认。gofmt 与 git diff --check 未报告问题。

核对旧版失败重放及最终 ship-review、ship-audit、ship-base 共 11 个原生重放用例。逐组比较两个进程保存的 PLAN，内容逐字节一致。六份 SUBMIT 解码后逐项匹配 wire.json。每组第二次都改选任务且需求留空，本机方案只含方案标识、名称、步骤引用、位置、连线和客户端分配。复核 14 步浏览器对照、构建、类型、静态检查及测试记录。默认 workflow.md 摘要仍为 2dac5d620994bb0de9abc8af7f2cf772843ccd261bcc9d0ef530305786e92864，hostkit 锁和通用编译文件与 cf5c6a3 一致。系统确认核对原生弹窗配置，本轮未打开可见窗口、启动真实客户端、模型或共享 Goal，只追加本账本。

主会话已核对两处复现、修复前后断言和安装包实测，F1、F2 均已验证，未发现未关闭项。

Verdict: green
