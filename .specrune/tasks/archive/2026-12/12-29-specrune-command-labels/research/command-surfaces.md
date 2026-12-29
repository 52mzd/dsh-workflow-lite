---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 163-179
  - path: src/client/model/library.ts
    lines: 90-120
  - path: src/client/model/taskRequest.ts
    lines: 13-70
  - path: src/client/ui/editor/Library.tsx
    lines: 205-219
  - path: src/client/ui/editor/library.module.css
    lines: 131-157
  - path: src/client/ui/canvas/QuickAdd.tsx
    lines: 201-219
  - path: src/client/ui/kit/overlay.module.css
    lines: 356-371
  - path: src/client/ui/editor/StepPanel.tsx
    lines: 63-89
  - path: src/client/ui/canvas/flow/buildNodes.ts
    lines: 329-387
  - path: src/client/ui/canvas/Canvas.tsx
    lines: 457-487
  - path: src/client/ui/canvas/cards/StepCard.tsx
    lines: 61-176
  - path: src/client/ui/canvas/canvas.module.css
    lines: 78-85
  - path: src/client/ui/faces/card.module.css
    lines: 135-165
  - path: src/client/ui/show/ShowStep.tsx
    lines: 37-128
  - path: src/client/ui/show/show.module.css
    lines: 439-479
  - path: src/client/ui/show/ShowCard.tsx
    lines: 464-566
  - path: src/client/ui/files/PromptField.tsx
    lines: 10-70
  - path: src/client/ui/editor/Inspector.tsx
    lines: 231-241
  - path: src/client/ui/run/RunStep.tsx
    lines: 73-134
  - path: src/sources/specrune/projection.ts
    lines: 58-112
  - path: src/sources/specrune/index.ts
    lines: 49-59
  - path: desktop/shared/specRuneSteps.ts
    lines: 14-23
  - path: desktop/workflow-host/taskDefinition.ts
    lines: 18-90
  - path: desktop/workflow-host/ring/canvas.ts
    lines: 37-50
  - path: desktop/src/workflow/Studio.tsx
    lines: 7-33
  - path: desktop/src/workflow/ring/surface/index.tsx
    lines: 26-59
  - path: desktop/src/workflow/ring/scene/reader.js
    lines: 7-17
  - path: tests/client/library.spec.ts
    lines: 99-112
  - path: tests/client/libraryRender.spec.ts
    lines: 187-330
  - path: tests/cdp-ui.mjs
    lines: 958-1042
  - path: desktop/workflow-host/taskDefinition.test.mjs
    lines: 48-99
  - path: desktop/src/workflow/ring/scene/reader.spec.js
    lines: 4-24
  - path: src/client/model/library.ts
    lines: 184-215
  - path: desktop/src/workflow/ring/scene/reader.js
    lines: 235-295
  - path: tests/client/library.spec.ts
    lines: 223-283
revision: f6acbdc536098b4358ff2b4a01bef78ccb2c5e06
---

# 标准步骤的身份和显示位置

| 入口 | 当前依据与限制 |
|---|---|
| 步骤库与快捷添加 | `Library.tsx:205-219`、`QuickAdd.tsx:201-219` 均有原始预设。按 `preset.task` 区分基础预设，再按 `preset.id` 标识。编号来自 `presetSummary`，3.4 的 ID 是 `tasks-archive`，外观键为 `report`（`library.ts:90-120,184-215`）。库内任务标题可折行，说明单行省略。快捷菜单任务标题最多占 70%（`library.module.css:131-157`、`overlay.module.css:356-371`）。 |
| 可编辑图 | `taskRequest.ts:13-70` 的 `stepDetails(data,id,false).preset` 匹配中英文预设或示例的完整底稿，可接约定的需求标题。共享基础正文的示例 2.1 另核对 ID、标签和无输出。普通同号、改写正文或需求中的命令不能单独确立身份。 |
| 只读跟随、历史与完整流程 | `projection.ts:58-112` 先按指南角色映射再核对标题。TDD 的 1.2 映射到配置上下文，2.4 可为复审。`src/sources/specrune/index.ts:49-59`、`specRuneSteps.ts:14-23`、`taskDefinition.ts:18-90` 在视图副本提供 `data.taskPreset`。`stepDetails(data,id,true)` 只按它匹配 `task.appearance`，未识别时保留原文。推断步骤也有预设，标识无法证明实际执行过指令。 |
| 编辑与展示两类步骤框 | `Canvas.tsx:457-487`、`buildNodes.ts:329-387` 给 `StepCard.tsx:61-176` 传标题、外观、摘要和状态。展示模式 `ShowStep.tsx:37-128` 直接接收节点，角标取 `step.num`。这两条标题路径都没有显式传入只读来源。编辑卡宽 216px，标题与告警、记忆共享一行。展示卡给序号留 22px，实例留 20px 并带状态。标题默认单行省略，定义图限两行（`canvas.module.css:78-85`、`show.module.css:439-479`、`card.module.css:135-165`）。现有执行者标记带读屏文本和悬停提示。 |
| 选中后的说明 | 经典和星环均挂载 `WorkflowView`（`Studio.tsx:7-33`、`ring/surface/index.tsx:26-59`）。`StepPanel.tsx:63-89` 与 `ShowCard.tsx:464-566` 直接渲染 `TaskArtifacts`，`Inspector.tsx:231-241` 和 `RunStep.tsx:73-134` 经 `PromptField.tsx:10-70` 复用，复制及编辑内容与说明分开。星环另有中文纯文本详情，`ring/canvas.ts:37-50` 提供进度图和定义图，`reader.js:7-17,235-295` 先查进度图再查定义图，按同一标识生成产物说明，与执行依据、文档和访次分列。 |

**识别边界（由匹配条件推得）**　完全复刻内置底稿并满足附加条件的自定义节点，或同时复用标准指南角色、编号和被接受标题的自定义动作，现有判定无法区分。只读标识不写入工作流。相关约定见 `.specrune/spec/frontend/index.md:163-179`。

**现有回归定位**　`tests/client/library.spec.ts:99-112,223-283` 覆盖识别、改名、保存与重开。`tests/client/libraryRender.spec.ts:187-330` 覆盖库、快捷菜单、语言、同号与派生图详情。`tests/cdp-ui.mjs:958-1042` 覆盖步骤库和产物面板。`desktop/workflow-host/taskDefinition.test.mjs:48-99` 核对自定义指南与三类图。`desktop/src/workflow/ring/scene/reader.spec.js:4-24` 核对星环说明和未知角色回退。本次只查源码，未运行测试或测量布局。
