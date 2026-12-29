# Review ledger

## Findings

### F1 · blocker · native/internal/webstudio/workflow_step.go:29

Evidence: `prd.md:13-14` 要求自定义项目与 CLI 正文一致，重复编号有明确结果。隔离项目只写 `#### 7.5：发布\n原文\n` 或 `#### 7.5: 发布\n原文\n`，基础、增强、本机及候选四版运行 `context --mode phase --step 7.5 --repo .` 均以 0 退出并返回原文。上游 `core/internal/specrune/workflow.go:33,143-151` 按编号后的词边界匹配。这里的 `stepHeading` 和 `src/sources/specrune/stepDefinitions.ts:32,38-45` 都要求编号后有空白，实测 `workflowHeadings` 对两种写法都返回空数组，`stepSource` 也会走到第 106 行的缺步分支。

- R1 open: 将 `#### 7.5 发布\n原文\n#### 7.5：复查\n第二份原文\n` 作为项目工作流，四版 CLI 均返回第一段。两端仅识别第一条，`workflow_step.go:97-101` 和 `desktop/src/workflow/studio/workflowGuide.ts:20-26` 都漏报重复。请让读步骤和检查歧义时的编号识别覆盖这些有效标题，保留非法编号拦截及历史跟随的去重行为，补充单独冒号标题、混排重号的两端回归测试。

## Rounds

### Round 1 — 2026-12-29

Diff: cf5c6a3 至工作树，含四个未跟踪的新文件，九个文件与派发指纹一致。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none

Checks: 独立重跑 Go 的 TestWorkflowStep 系列（启用本机 CLI）、TestTaskProgramSource 和 TestVisualStepRPCMatrix，四版各 16 次原文比对通过。另跑根目录 74 项、桌面 14 项、桌面 tsc、共享模块 Biome、Go 格式及 git diff --check 均通过。复核父会话的构建、全测与检查日志。以上常规夹具未覆盖 F1。

Verdict: red

- F1 Fix1 fixed（桌面解析）同号检查保留所有内核标题，跟随仍取首条非空标题。按内核 ASCII 空白和词边界匹配，保留原文，不用标签或固定词表还原提示。
  Proof: src/sources/specrune/stepDefinitions.ts:32,38-56，desktop/src/workflow/studio/workflowGuide.spec.ts:15-39 在修复前实际跑出 7 条断言失败，六类合法标题均误报没有编号步骤，非 ASCII 空白误报重复。修复后该组及接力共 28 项通过，根目录 74 项、桌面类型检查和共享模块格式检查通过。

- F1 Fix1 fixed（Go 读取）`native/internal/webstudio/workflow_step.go:28-29,97-101` 按上游 `core/internal/specrune/workflow.go:33,143-151` 的词边界识别标题和重号。请求参数仍须完整匹配 `N.N`。标题中的 `7.5.1 Other` 归属步骤 `7.5`，直接请求 `7.5.1` 仍被拒绝。
  Proof: 修复前在 native 运行 `WL_REAL_SPECRUNE=1 go test ./internal/webstudio -count=1 -run '^TestWorkflowStep(HeadingForms|RequiresProjectHeading|InstalledSpecRune)$'`，`native/internal/webstudio/workflow_step_test.go:186,189,211,258` 报告全角冒号、半角冒号、无标题、紧接中文和点号后缀五种标题均被误判缺步，混排重号漏报并返回首段。修复后同一命令通过。基础、增强、本机、候选四版各通过 13 次隔离读取，未残留预览目录。`go vet ./internal/webstudio` 与格式检查通过。

- F1 R2 verified: 核对两端 Fix1 的 Proof、桌面修复前 7 条失败断言和上游 f5cda7fa 的 `core/internal/specrune/workflow.go:33,143-151`。当前 `native/internal/webstudio/workflow_step.go:28-29,96-103` 和 `src/sources/specrune/stepDefinitions.ts:31-57` 均按编号后的词边界识别，两端混排查重、非法编号拦截和历史跟随取首条非空标题均符合预期。独立重跑 `workflow_step_test.go:182-269` 与 `workflowGuide.spec.ts:15-36` 通过。

### Round 2 — 2026-12-29

Diff: cf5c6a3 至工作树，5 个已跟踪文件和 4 个新增文件与 b-review2-sha 的九项指纹一致。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1

Checks: 独立重跑启用本机 CLI 的 TestWorkflowStep 系列、TestTaskProgramSource、桌面指南与接力 28 项、根目录步骤和架构 74 项、桌面 tsc、共享模块 Biome、Go 格式与差异空白检查，均通过。复核父会话的四版 RPC 对照脚本和 rpc-f1.log，每版 22 次，共 88 次与 CLI 原文逐字节一致。项目指南副本与当前文件摘要相同。go-reader-final.log 显示 webstudio 全包通过。另核对修复前的根目录和桌面构建与全测日志，桌面 8 项跳过，根目录 5 条警告在本次范围外。

Promote: 单步预览按工作区、修订和受信 CLI 复核，在无会话身份的临时副本读取正文并清理报告，预览不计执行证据 → backend/desktop-sessions#workflow-step-preview（新增，补充 #receipt-source，无冲突或取代）。

Verdict: green
