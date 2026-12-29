# Review ledger

## Findings

### F1 · blocker · desktop/shared/guideFiles.ts:6

Evidence: `prd.md:10,14,17` 要求据实显示指南提及的文件，区分真实任务文件。Node 直接调用 `guideFiles("#### 8.1 Ship\nRead prd.md.")` 和 `guideFiles("#### 8.1 检查\n读取 \`src/index.ts\`。")`，两次均返回 `[]`。匹配末尾不接受英文句号，后缀表也排除了明确标注的源码路径。`desktop/src/workflow/studio/arrange/ProjectGuide.tsx:88-107` 和 `desktop/src/workflow/ring/scene/reader.js:335-339` 因而把两条明确列出文件的原文均解释为「这一步没有列出具体文件」。
- R1 open: 让文件提及识别覆盖句末标点和明确引用的项目路径，无法判定时避免断言没有列出文件。补中英文回归，保持文件提及与存在、读写语义分离。

### F2 · major · src/sources/specrune/stepDefinitions.ts:54

Evidence: `prd.md:10,13-14` 要求步骤库和只读图采用同一项目真实步骤。以 `#### 7.1\nCheck system\n#### 7.2 Integration\nCheck report` 为输入，实际调用 `Array.from(workflowHeadings(markdown))` 返回 `7.1`、`7.2`，`parseWorkflowSteps(markdown)` 只返回 `7.2`。`desktop/src/workflow/studio/workflowGuide.ts:20` 用前者。`src/sources/specrune/steps.ts:44`、`src/sources/specrune/tasks.ts:271,354` 用后者构造跟随数据，导致 `desktop/workflow-host/taskDefinition.ts:82-96` 处理不到无标题步骤。若全为空标题，`desktop/workflow-host/runtime.ts:253-254` 直接拒绝定义图。`tests/client/projectSteps.spec.tsx:202-205` 手工传入空标题节点，绕过了上述加载链路。
- R1 open: 让桌面定义和跟随保留可由 CLI 读取的无标题编号，核对从工作流加载到图节点的完整链路，同时保留重复编号防歧义及旧图兼容行为。

### F3 · major · desktop/src/workflow/studio/arrange/labels.ts:100-105

Evidence: `prd.md:10,17` 要求两种桌面视图和中英文一致。`desktop/go.html:2` 固定 `lang="zh-CN"`，编排和星环 `desktop/src/workflow/ring/scene/monitor.js:60` 仅读取文档语言。正式入口中未找到切换该值的逻辑。以入口实际 lang 和 `navigator.language = "en-US"` 调用 `word("SpecRune 编排")` 仍返回中文，手动将文档 lang 改成 `en` 才返回 `SpecRune plans`。`desktop/tests/arrange.mjs:165` 正是手工修改 lang 后单独绘制编排。经典编辑器 `desktop/src/workflow/Studio.tsx:33` 始终取 `labels[key] ?? zh[key]`，手工设置 lang 后新步骤库与顶栏仍为中文。`desktop/src/workflow/studio/workflowGuide.ts:19-24,39-44` 的步骤错误也仅提供中文。
- R1 open: 让正式桌面入口、共享编辑器、编排和星环的新功能使用同一个可达的语言来源。通过实际入口覆盖英文步骤库、原文、异常和编排，保留项目原文。

### F4 · major · src/client/ui/panel/ProjectGuide.tsx:32-59

Evidence: `req:frontend/index#project-workflow-steps`（`.specrune/spec/frontend/index.md:165`）要求原文获取失败时保留重试入口。已核实来源均为 `A`，`loading=false`、无 `problem`，目录项 `{id:"2.1", title:"Old"}`、新图节点标签 `2.1 New`。对实际组件用 React `renderToStaticMarkup`、`t=k=>k` 得到 `<p data-testid="wl-guide-unavailable">step.guideUnavailable</p>`，没有刷新按钮。`desktop/src/workflow/studio/arrange/ProjectGuide.tsx:29-44` 的目录只随工作区、激活状态、刷新或可见性改变重新读取，图单独刷新可能与目录版本不同。`tests/client/projectSteps.spec.tsx:178-183` 覆盖了拒绝旧原文，未验证当前项目可恢复。
- R1 open: 对身份已核实、编号或标题无法匹配的情况提供重新核实入口，按需刷新目录及只读图，匹配前继续隐藏旧原文。来源未获核实仍须拒绝关联。

### F5 · major · desktop/src/workflow/ring/scene/monitor.js:51

Evidence: `prd.md:10,13-14` 和 `req:frontend/index#studio-mode-parity` 要求保留真实标题、两种外观结果一致。`desktop/workflow-host/launcher.ts:86-88` 传递不含编号的项目原始标题，`native/internal/ring/snapshot.go:152` 原样复制。对 `#### 7.2 3.0 migration` 产生的 `{id:"7.2", title:"3.0 migration"}` 调用实际 `nameOf` 只得到 `migration`。`monitor.js:693-694,713,789,850` 由此丢失版本号，经典定义图 `desktop/workflow-host/taskDefinition.ts:96` 保留完整标题。`desktop/src/workflow/ring/scene/reader.js:225` 的仅定义节点才传入带编号的完整标签。
- R1 open: 区分原始标题和带编号的定义标签，仅在已知带编号的标签上去除对应步骤编号。补充标题以版本号开头的星环列表和定义详情用例。

## Rounds

### Round 1 — 2026-12-29

Diff: working tree vs 425cb0f，含未追踪文件。`c-change-list` 与 `c-review-sha` 所列 110 个文件散列核对通过，`git diff --check 425cb0f` 通过。此前无 review.md。
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4, F5
Verified: none

本轮串行复跑根目录 projectSteps、libraryRender、runGraph 31 项及桌面 arrange、workflowGuide、reader、monitorRefresh、specRuneRelay 58 项，均通过。另做上述 Node 和 React 内存复现。核对 `verification.md`、`cf-*.log`、`c2-old-ui.log`、`c6-old-runs.log`，包括 `cf-match.log` 的 14 步原文对照与 `cf-enhanced.log` 的临时项目绑定和共享 Goal。多方案保存隔离、普通画布和旧图兼容未发现新的阻断问题。运行时选任务属后续阶段，本轮没有启动实际客户端、模型或 GUI，也未修改实现或规范。

Verdict: red

- F1 Fix1 fixed: 先按正文边界分词，再识别带句末标点的文档名与含目录的源码路径，排除网址、编号与版本。编排和星环在未识别到文件名时引导查看步骤原文，保留独立的任务文件与执行依据。
  Proof: red first — `desktop/src/workflow/studio/arrange/guideFiles.spec.ts:16` 对 `Read prd.md.` 与「读取 `src/index.ts`。」分别期望 `['prd.md']`、`['src/index.ts']`，修复前均得到 `[]`。`desktop/src/workflow/ring/scene/reader.spec.js:155,165` 的中英文提示也未匹配。修复前后运行 `cd desktop && ./node_modules/.bin/vitest run --maxWorkers=1 src/workflow/studio/arrange/guideFiles.spec.ts src/workflow/ring/scene/monitorRefresh.spec.js src/workflow/ring/scene/reader.spec.js`，11 条失败断言全部转绿，35/35 通过。
- F5 Fix1 fixed: 星环列表、当前步骤和轨迹保留任务原始标题。仅定义图标签在开头精确匹配本步编号及空格时去掉一次编号，保留标题中的版本号。
  Proof: red first — `desktop/src/workflow/ring/scene/monitorRefresh.spec.js:157` 的列表期望 `3.0 migration`，修复前得到 `migration`。`desktop/src/workflow/ring/scene/reader.spec.js:182` 的定义详情期望 `3.0 migration`，修复前得到 `7.3 3.0 migration`。修复前后运行 `cd desktop && ./node_modules/.bin/vitest run --maxWorkers=1 src/workflow/studio/arrange/guideFiles.spec.ts src/workflow/ring/scene/monitorRefresh.spec.js src/workflow/ring/scene/reader.spec.js`，上述断言均转绿，35/35 通过。
- F3 Fix1 fixed: 工作台和独立监控启动时通过 `desktop/src/workflow/language.ts:5-10` 按浏览器首选语言设置页面语言。英文使用 en，中文及其他语言保留 zh-CN。经典、星环只读画布和编排共用该选择，桌面词条覆盖共享词典。项目标题及原文保持原样，英文读取错误提供重试指引。
  Proof: red first — `desktop/src/workflow/language.spec.js:38,51` 在英文环境加载两个正式入口，修复前期望 en 却得到 zh-CN，`:72,79` 的经典和星环词条仍为中文。`desktop/src/workflow/studio/workflowGuide.spec.ts:30` 期望英文重试指引却得到「未找到项目指南」。修复前后运行 `cd desktop && ./node_modules/.bin/vitest run --maxWorkers=1 src/workflow/language.spec.js src/workflow/studio/workflowGuide.spec.ts`，5 项失败转为 24/24 通过，含项目标题及 CRLF 全文原样返回。另跑相关 9 个测试文件，85/85 通过。日志见 `c-f3-red.log`、`c-f3-green.log`、`c-f3-regression.log`。
- F2 Fix1 fixed: `src/sources/specrune/stepDefinitions.ts:54` 保留首次出现的编号和空标题。定义图、进度图、实例和星环沿用编号标签。原文目录继续拒绝重号，历史跟随按首条处理。`src/sources/specrune/cache.ts:53` 提升信号版本，有归属证据时按原会话补回漏记的编号，保留旧步骤和投影格式。
  Proof: red first — `tests/host/workflowSteps.spec.ts:42` 原先用第二条覆盖首个空标题，`tests/host/graphDerived.spec.ts:3499` 恢复旧投影只得到「2.1 实施」且缺少 7.1。`desktop/workflow-host/taskDefinition.test.mjs:117` 定义图原先只有「7.2 Integration」，`desktop/workflow-host/ring.test.mjs:118` 原先得到空列表。修后保留 7.1 和 7.2，星环显示 2.1 且无执行记录。运行 `pnpm exec vitest run --minWorkers=1 --maxWorkers=1 tests/host/workflowSteps.spec.ts tests/host/graphDerived.spec.ts` 和 `cd desktop && pnpm exec vitest run --maxWorkers=1 workflow-host/taskDefinition.test.mjs workflow-host/ring.test.mjs src/workflow/studio/workflowGuide.spec.ts`，上述断言均通过。日志见 `c-f24-{f2-red,desk-red,cache-red,regression}.log`。
- F4 Fix1 fixed: `src/client/ui/panel/ProjectGuide.tsx:36-37` 仅对已核实的同源图提供目录和图的重读入口，编号或标题不符时继续隐藏原文。`src/client/ui/shell/WorkflowView.tsx:535-539` 区分当前定义、进度和实例，刷新保留选择，旧来源和迟到结果不能换图。`desktop/workflow-host/runtime.ts:411-416` 使派生实例的完整重读立即同步项目指南，增量轮询维持原间隔。
  Proof: red first — `tests/client/projectSteps.spec.tsx:190,198,223` 修前缺中英文刷新按钮，`tests/client/workflowChoice.spec.tsx:365,401` 仍显示「2.1 Old」且聚焦检查挤掉手动重读，`desktop/workflow-host/taskDefinition.test.mjs:124` 立即重读仍显示旧标题「7.2 Integration」。修后 `pnpm exec vitest run --minWorkers=1 --maxWorkers=1 tests/client/projectSteps.spec.tsx tests/client/workflowChoice.spec.tsx` 和 `cd desktop && pnpm exec vitest run --maxWorkers=1 workflow-host/taskDefinition.test.mjs` 对应断言均通过。同源回调在内存中各刷新一次目录和图，重新匹配后才读详情。根目录相关 329/329、桌面相关 89/89 通过。日志见 `c-f24-{f4-red,f4-retry-red,button,regression}.log`。

### Round 2 — 2026-12-29

Diff: working tree vs 425cb0f，含未追踪文件。核对 `c2-change-list`、`c2-review-sha` 的 127 项（94 个已跟踪文件和 33 个新增文件），散列一致，`git diff --check 425cb0f` 通过。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4, F5

- F1 R2 verified: `desktop/shared/guideFiles.ts:2-17` 识别句末文档名和带目录的源码路径。编排与星环各自保留全文，未识别时提示查原文，见 `desktop/src/workflow/studio/arrange/ProjectGuide.tsx:88-107`、`desktop/src/workflow/ring/scene/reader.js:338-351`。核对 `c-f15-red.log` 的空数组和提示断言，`c-f15-green.log` 35/35 通过。
- F2 R2 verified: `src/sources/specrune/stepDefinitions.ts:51-58` 保留首个编号及空标题，`src/sources/specrune/cache.ts:53` 触发旧投影重算。核对 `c-f24-{f2-red,desk-red,cache-red,regression}.log` 和 `desktop/workflow-host/taskDefinition.test.mjs:98-127`，定义、进度、实例、星环及旧投影均覆盖无标题步骤。目录拒绝重复编号。
- F3 R2 verified: `desktop/src/workflow/GoStudio.tsx:1012` 与 `desktop/src/workflow/ring/monitor.js:3` 在挂载前设置语言，两个编辑器复用 `editorLabels.ts`，`studio/workflowGuide.ts` 的错误按所选语言提示。核对 `c-f3-{red,green,regression}.log` 的入口、双语词条和重试断言及 `cr2-arrange-entry.log` 的英文入口实测，项目标题与正文保留原文。
- F4 R2 verified: `src/client/ui/panel/ProjectGuide.tsx:25-54` 仅在来源一致时允许重试，目录与图重新匹配前隐藏正文。`src/client/ui/shell/WorkflowView.tsx:535-539` 和 `desktop/workflow-host/runtime.ts:411-416` 分开处理定义、进度及完整实例刷新。核对 `c-f24-{f4-red,f4-retry-red,f4-retry-green,button,regression}.log`，包含聚焦并发、异源和迟到响应。
- F5 R2 verified: `desktop/src/workflow/ring/scene/monitor.js:52` 保留任务标题，`desktop/src/workflow/ring/scene/reader.js:224-230` 只移除定义标签开头的本步编号。核对 `c-f15-{red,green}.log` 中列表与定义详情的版本号回归。

独立串行复跑桌面 `arrange/{model,layout,storage}`、`specRuneRelay`、`taskExample` 共 5 组 22 项，均通过。另用 Node 对照本项目 14 个编号和标题，目录与跟随解析一致。复核根目录 1420 项、桌面 710 项通过和 8 项环境跳过的记录，构建、类型、lint、规范及隔离编排、14 步原文对照记录与验证材料一致。只读跟随、方案隔离和普通图兼容未发现新增阻断项。本轮只追加本账本，未运行 GUI 或真实客户端。

需主会话确认的环境复测：`c2-old-ui.log` 曾通过全部 32 项，`cr3-old-runs.log` 的 29 项通过。`cr2-old-ui.log` 和 `cr3-old-ui.log` 在 `tests/cdp-ui.mjs:667-670` 按 Esc 后等待设置帮助浮层关闭超时。该断言及其 `HelpTip.tsx`、`useFloat.tsx` 处理逻辑相对基线未变，尚无证据将其归因于本次改动。主会话正在排查浏览器焦点并核对基线，最终确认前应单独核实这项结果。

主会话核对 127 项散列和 F1–F5 的断言。原版界面在独立浏览器中两次受标签页切换影响，按 Esc 关闭帮助的检查未完成。相同环境下对照 425cb0f 通过 32 项。给独立测试页保持焦点后，同一份本轮代码和原测试全部 32 项通过，焦点记录确认 Esc 到达帮助浮层并关闭。实例 29 项通过，原生 18 个有测试的包通过。未修改产品的焦点行为、验收断言或上限。

Verdict: green
