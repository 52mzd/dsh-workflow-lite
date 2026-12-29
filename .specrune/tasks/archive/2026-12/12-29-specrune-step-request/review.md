# Review ledger

## Findings

### F1 · blocker · src/client/ui/panel/PromptField.tsx:4
Evidence: `PromptField` 从 `ui/panel` 引入 `ui/files/PreviewCard.tsx`，而 `src/client/ui/files/PreviewCard.tsx:17` 已依赖面板样式，形成目录双向依赖。定向复跑在 `tests/architecture.spec.ts:114` 报出 `client/ui/panel/PromptField.tsx → client/ui/files/PreviewCard.tsx`，第 168 行报出 `ui/files ↔ ui/panel`。
- R1 open: 将共享的编辑组件与预览组件放在同一功能目录，并更新引用。保留现有分层检查。
- F1 fixed · 将 `PromptField` 移至 `src/client/ui/files/PromptField.tsx`，在同目录引用 `PreviewCard`。更新 `Inspector`、`StepPanel`、`RunStep` 的导入路径，业务逻辑和分层守卫保持原样。
  Proof: F1 修复前运行 `pnpm exec vitest run tests/architecture.spec.ts --maxWorkers=1 --minWorkers=1`，第 114、168 行分别检出 `ui/panel → ui/files` 及双向依赖，4 项通过、2 项失败。修复后同命令 6 项全部通过。`library.spec.ts` 与 `libraryRender.spec.ts` 共 60 项通过，4 个源码文件通过 Biome 检查。

## Rounds

### Round 1 — 2026-12-29
Diff: `cf5c6a3..f9496c372475fcdb15f973f187bb99195151ef41`，核对当前工作区及两项未跟踪源码。HEAD `eb5cd5a` 为需回撤的上一轮方案。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none

对照原版，`desktop`、`native`、`src/sources`、`src/shared`、`src/host`、`src/client/app`、`src/client/model/library.ts` 和后端规范均无差异。已重新核实研究报告中预设、复制、编辑、展示和编译路径。完整计划及导出沿用原有正文。

Node 24.24.0 运行 `node ./node_modules/vitest/vitest.mjs run --no-cache tests/architecture.spec.ts tests/client/library.spec.ts tests/client/libraryRender.spec.ts`，步骤库与渲染 60 项通过，覆盖中英文预设、示例、普通步骤、个人改写、需求替换与清空、实例显示及三种编译输出。架构检查 4 项通过，2 项失败，均见 F1。未启动桌面或真实宿主。

主会话在完整测试中复现两条同源分层失败，按 F1 调整共用字段所在目录。

Verdict: red

### F1 · R2 verified
对照两轮树，`src/client/ui/files/PromptField.tsx:4` 改为同目录引用，三个调用点均转向 `ui/files`。核对修复前失败证据，`tests/architecture.spec.ts:114,168` 保持原样，本轮架构检查 6 项全部通过。

### F2 · blocker · src/client/model/taskRequest.ts:32
Evidence: `src/client/ui/editor/StepPanel.tsx:347-350` 为个人模板传入数据和名称，未传 ID。共享「实现」正文的判断在 ID 缺失时跳过 ID 校验，导致基础模板仅改显示名就被当成任务流示例。违反验收第 4 条和 `req:frontend/index#step-request` 对来源不明确的共用正文应保留全文可编辑的要求。
- R2 open: 按 `tests/client/libraryRender.spec.ts:74-87` 的方式用 React 服务端渲染个人模板 `my-implement`，取基础 `implement` 的 `presetData`，只修改 `label`。中文「实现」及英文「Implement」原本都显示完整提示词。改成「2.1 实现」或「2.1 Implement」后，两版均仍显示 `changes.md`，但原提示词消失并出现空需求占位。直接调用 `taskRequest(renamed)` 得到空需求，传入 `'my-implement'` 则返回 `null`。现有 `tests/client/library.spec.ts:218-224` 对同名步骤的测试仅覆盖传 ID 的情况。建议在个人模板中保留可判定为基础步骤或来源不明的共享正文，并补双语渲染回归。

- F2 fixed · `src/client/model/taskRequest.ts:32` 对共用正文要求示例编号与名称同时吻合，且未设置普通产出。缺少编号的个人模板保留全文编辑。14 个独立预设的判据保持原样。
  Proof: F2 修复前用 Node 24.24.0 运行 `pnpm exec vitest run --no-cache tests/client/libraryRender.spec.ts --maxWorkers=1 --minWorkers=1 -t '个人模板中的基础实现'`，中英文用例均在第 153 行失败。基础模板仅改显示名后仍有 `changes.md`，实际渲染缺少原正文。修复后相同命令 2 项通过，同时验证无编号且无产出、编号同名且有产出两种情形。架构和两份步骤库套件共 68 项通过，12 个源码与测试文件通过 Biome 检查。

### Round 2 — 2026-12-29
Diff: `cf5c6a3..f92af9a25266b28f578a5166eb8422e821fb0dba`，另核对 `f9496c372475fcdb15f973f187bb99195151ef41..f92af9a25266b28f578a5166eb8422e821fb0dba` 和工作区两项新增源码的哈希。
Reviewer: specrune-check
Candidate: red
New: F2
Verified: F1

原版桌面、原生层、宿主、跟随图、共享编译、应用层、预设数据和后端规范均无差异。逐项复核了研究报告所指的添加、模板复制、查看、编辑与执行路径。历史任务与会话相对 `eb5cd5a` 保留。Node 24.24.0 下运行 `node ./node_modules/vitest/vitest.mjs run --no-cache tests/architecture.spec.ts tests/client/library.spec.ts tests/client/libraryRender.spec.ts --maxWorkers=1 --minWorkers=1`，共 66 项通过。`tsc --noEmit --incremental false`、13 个变更源码与测试文件的 Biome 检查和 `git diff --check` 通过。额外的双语个人模板渲染检查复现 F2。未启动桌面或真实宿主，仅追加本记录。

主会话确认 F1 已验证。个人模板在缺少步骤编号时会误判同名基础步骤，按 F2 保留可编辑的普通原文。

Verdict: red

### F1 · R3 verified
`src/client/ui/files/PromptField.tsx:4` 仍在同目录引用 `PreviewCard`。复核原失败记录和 `tests/architecture.spec.ts:114,168`，两处断言未改，6 项架构测试通过。

### F2 · R3 verified
核对修复前中英文断言失败的 Proof 和本轮差异。`src/client/model/taskRequest.ts:32` 对共用正文同时核对编号、名称和普通产出。个人模板无编号时仍保留原文。`tests/client/libraryRender.spec.ts:147-157` 的双语渲染回归通过，保留 `changes.md` 和可编辑的完整正文。无编号且无产出、编号同名且有普通产出的情形均不隐藏原文。原版任务流示例的 2.1 仍只显示需求。

### Round 3 — 2026-12-29
Diff: `cf5c6a3..1f9849e15dd2bd987201ec51c453879c83d40acc`，另核对 `f92af9a25266b28f578a5166eb8422e821fb0dba..1f9849e15dd2bd987201ec51c453879c83d40acc`、工作区和两项未跟踪源码的哈希。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2

原版桌面、原生层、接力、跟随图、应用层、预设数据、共享编译和后端规范均无差异。研究报告引用的预设、编辑、复制、执行和导出路径逐项重核。历史任务、会话及 `tests/cdp-runs.mjs` 与 `eb5cd5a` 一致。

Node 24.24.0 下运行 `node ./node_modules/vitest/vitest.mjs run --no-cache tests/architecture.spec.ts tests/client/library.spec.ts tests/client/libraryRender.spec.ts --maxWorkers=1 --minWorkers=1`，68 项全部通过。另用原编辑器的拖放编解码、添加、状态更新和文档读写函数验证中英文共 28 个预设，连续修改、重开、复制、清空再重开后，执行底稿均仅保留一份，未新增资源节点或连线。`tsc --noEmit --incremental false`、14 个文件的 Biome 检查及 `git diff --check` 通过。仅追加本记录，未打开窗口或启动真实客户端。全量、浏览器和打包验证由主会话负责。

主会话已核对最终变更树和全部验收项。两项问题均已修复。最终的 1,428 项根项目测试、641 项桌面测试、浏览器画布 33 项和实例 29 项通过。桌面另有 8 项限 Windows 或真实 Codex 环境的测试按原条件跳过。安装包解压比对及本地签名验证通过。

Verdict: green
