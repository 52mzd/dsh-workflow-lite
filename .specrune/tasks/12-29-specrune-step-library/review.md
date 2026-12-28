# Review ledger

## Findings

### F1 · major · src/client/i18n/library.ts:449-451

Evidence: PRD 要求专用步骤保留原生文义，添加和复制时保留对应提示。调研引用的默认工作流 `../SpecRune/.worktrees/goal-review-224/.specrune/workflow.md:414-415` 与本仓 `.specrune/workflow.md:417-418` 都把候选结果交给复审者，最终结论由主会话确认并写入。直接调用 `presetData` 生成 `tasks-review` 的英文提示，复审者收到 “Record locations, evidence and a verdict” 和 “Append findings and verdicts”。中文 `src/client/i18n/library.ts:188-190` 只写“结论”。两种提示均未说明谁记录候选结果、谁确认最终结论。`src/client/model/library.ts:209-215` 将这两段合成完整提示，用于加入画布和复制。英文窄栏截图 `final-en-review.png` 也显示了这两句。
- R1 open: 2.2 的双语提示和产物说明应明确复审者只记录本轮 Candidate，主会话确认后写入最终 Verdict。建议在双语渲染和提示词测试中核验该分工，保持普通审查预设与既有任务示例不变。

## Rounds

### Round 1 — 2026-12-29

Diff: 工作区相对 `30fd90d` 的 `src/client`、`tests/client`、`tests/cdp-ui.mjs`、`tests/docs-shots.mjs` 及 `site` 共 19 个文件，范围内无未跟踪文件。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none

- 首轮无既有记录。复核调研所引上游工作流、CLI 源码与技能，引用文件相对证据卡版本 `d1c32a80b2d8` 没有差异。
- 独立执行 `vitest run --minWorkers=1 --maxWorkers=1 tests/client/library*.spec.ts`，2 个文件共 54 项通过。`git diff --check` 通过。另用 Node 直接读取 2.2 中英文预设并核实 F1。
- 核对分组标题、基础 10 项、按编号排列的 14 步和我的步骤，折叠与旧偏好处理符合要求。任务文件的相对路径、生成条件与调研一致。通用预设保留原有文件，专用预设不声明输出。中英文旧示例摘要、示例图、模板和添加路径通过回归。
- 已检查隔离目录 `$TMPDIR/specrune-steps/` 的中英文实际拖放、快捷添加、复制持久化与窄栏截图和日志。根测试 1420 项、桌面聚焦测试 320 项通过，构建与类型检查无报错，lint 的 5 项警告在未改动的主机代码。已检查双语文档及两张新配图。普通全流程 CDP 仍由主会话跟进，本轮未将其计为通过。

Verdict: red

### Fix1 — 2026-12-29

- F1 fixed — `src/client/i18n/library.ts` 的 2.2 中英文提示词区分了候选结果与最终结论。复审者只向 `review.md` 追加本轮发现和 Candidate，主会话确认后记录最终结论。保留原有检查范围、通过条件和示例。
- Proof: 在 `tests/client/libraryRender.spec.ts` 先补充双语断言，检查操作提示、产物详情和用于添加与复制的完整提示。用 Node v24.24.0 运行 `vitest run --minWorkers=1 --maxWorkers=1 tests/client/library*.spec.ts`，修复前仅中英文 review 两例失败，52 项通过。修正词典后以相同命令复跑，2 个文件共 54 项全部通过。

### Round 2 — 2026-12-29

Diff: 工作区相对 `30fd90d` 的 `src/client`、`tests/client`、`tests/cdp-ui.mjs`、`tests/docs-shots.mjs` 和 `site`，共 19 个文件，范围内无未跟踪文件。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1

- F1 R2 verified — 对照新版默认工作流第 414–415 行以及 Fix1 的先失败后通过记录，核实 `src/client/i18n/library.ts:188–190,449–451` 和 `src/client/model/library.ts:209–215`。中英文均由复审者只追加发现与本轮候选结果，主会话确认后写入最终结论。`tests/client/libraryRender.spec.ts:174–182` 覆盖双语操作提示、产物详情及完整提示。隔离目录中 `verified-zh.log`、`verified-en.log` 与对应的 `*-review.png` 也确认了添加后持久化的提示与面板文案。
- 重新核实调研来源。上游工作流、CLI 源码与技能相对证据卡的 `d1c32a80b2d8` 无差异。按 14 步逐项核对文件基准、创建与更新条件、无固定文件的步骤及末步归档。中文标题精确为「specrune任务流步骤」，基础 10 项，专组 14 项，我的步骤、折叠和旧偏好处理符合要求。检查了中英文文档及配图。
- 独立执行 `vitest run --maxWorkers=1 --minWorkers=1 tests/client/library*.spec.ts`，2 个文件 54 项通过。`git diff --check` 通过。在内存中分别加载基线和当前预设，逐字比较中英文普通示例、任务示例、旧版识别示例的完整 JSON，六份均一致。两种语言的五个通用预设内容及输出也全部一致。专用预设在添加、拖放、快捷添加与复制时使用独立标识，保留完整提示且未声明写入文件。
- 核查主会话隔离目录 `$TMPDIR/specrune-steps/` 的日志和截图。九个前端源文件均匹配 `checked-ui-sha`。双语窄栏、快捷添加、复制及拖放通过。根测试 1420 项和桌面聚焦测试 320 项通过，文档构建 83 页，lint 的 5 项警告均在未改动的主机文件。
- `cdp-trace.log` 记录了 6 个带 ID 的真实节点和 1 个无 ID 的退场副本。`tests/cdp-ui.mjs:845–868` 现在同时对照落盘节点总数和每个 ID。`cdp-saved.log` 的布局、步骤库及我的步骤检查通过，后续第 27 步工作流列表悬停检查失败。该处代码未改，带悬停诊断的 `cdp-timing.log` 复跑通过全部 32 步。本轮仅追加复审记录。
- 第 27 步复跑条件补记。主会话确认临时 Chrome 的帮助页抢走焦点。隔离脚本 `focused.py:30–34` 在帮助页前置时恢复唯一的本机测试页。`cdp-timing.log:29` 显示页面有焦点、目标行处于悬停状态、操作按钮不透明度为 1，符合原断言。

Verdict: green
