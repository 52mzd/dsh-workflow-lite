---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 151-165
  - path: src/client/model/library.ts
    lines: 25-44
  - path: src/client/model/library.ts
    lines: 89-120
  - path: src/client/model/library.ts
    lines: 194-225
  - path: src/client/model/library.ts
    lines: 376-412
  - path: src/client/i18n/library.ts
    lines: 139-229
  - path: src/client/i18n/library.ts
    lines: 403-496
  - path: src/client/app/addStep.ts
    lines: 119-135
  - path: src/client/app/addStep.ts
    lines: 156-176
  - path: src/client/model/taskRequest.ts
    lines: 7-40
  - path: src/client/ui/editor/StepPanel.tsx
    lines: 68-125
  - path: src/client/ui/editor/StepPanel.tsx
    lines: 137-145
  - path: src/client/ui/editor/StepPanel.tsx
    lines: 340-372
  - path: src/client/ui/files/PromptField.tsx
    lines: 16-37
  - path: src/client/ui/editor/Inspector.tsx
    lines: 216-269
  - path: src/client/ui/run/RunStep.tsx
    lines: 103-135
  - path: src/client/ui/show/ShowCard.tsx
    lines: 486-503
  - path: src/client/ui/show/ShowCard.tsx
    lines: 542-559
  - path: src/client/ui/panel/Outputs.tsx
    lines: 34-38
  - path: src/client/ui/panel/Outputs.tsx
    lines: 152-155
  - path: src/client/i18n/inspector.ts
    lines: 57-58
  - path: src/client/i18n/inspector.ts
    lines: 176-178
  - path: src/client/ui/run/RunFiles.tsx
    lines: 59-89
  - path: src/client/ui/run/RunFiles.tsx
    lines: 126-134
  - path: src/client/i18n/run.ts
    lines: 125-125
  - path: src/client/i18n/run.ts
    lines: 257-257
  - path: desktop/src/workflow/studio/model.ts
    lines: 97-104
  - path: desktop/src/workflow/GoStudio.tsx
    lines: 462-470
  - path: desktop/src/workflow/goTasks.ts
    lines: 60-65
  - path: src/client/ui/shell/workflowView/InspectorPanes.tsx
    lines: 129-151
  - path: desktop/workflow-host/taskDefinition.ts
    lines: 17-79
  - path: desktop/workflow-host/taskDefinition.ts
    lines: 86-109
  - path: desktop/shared/specRuneSteps.ts
    lines: 6-40
  - path: src/sources/specrune/graph.ts
    lines: 67-73
  - path: src/sources/specrune/graph.ts
    lines: 234-274
  - path: src/sources/specrune/graph.ts
    lines: 289-307
  - path: src/sources/specrune/projection.ts
    lines: 41-70
  - path: src/sources/specrune/reviewSteps.ts
    lines: 11-43
  - path: desktop/workflow-host/ring/canvas.ts
    lines: 46-66
  - path: desktop/src/workflow/ring/surface/canvas.module.css
    lines: 32-47
  - path: desktop/src/workflow/ring/surface/canvasEvents.ts
    lines: 28-58
  - path: tests/client/library.spec.ts
    lines: 189-267
  - path: tests/client/libraryRender.spec.ts
    lines: 147-289
  - path: tests/cdp-ui.mjs
    lines: 969-1015
  - path: desktop/workflow-host/taskDefinition.test.mjs
    lines: 48-118
  - path: desktop/workflow-host/taskDefinition.test.mjs
    lines: 175-212
  - path: desktop/workflow-host/receiptRoles.test.mjs
    lines: 443-473
revision: c662add54e396dd3440b24751ffaee06c6684e5d
---

# SpecRune 步骤的产物说明与实际文件

## 已核实的展示路径

- 步骤库已有 14 个任务预设。每个预设分别记录执行指令、产物说明键和路径类型。中英文字典均有生成条件，涵盖按需调研、首次创建与后续追加、由 CLI 维护的文件等。预览单独展示说明和路径，执行底稿合并三者，任务预设没有普通文件输出。见 `src/client/model/library.ts:89-120,194-225`、`src/client/i18n/library.ts:139-229,403-496`、`src/client/ui/editor/StepPanel.tsx:94-125`。
- 拖入从预设生成节点，个人模板带入已加载数据，画布复制保留数据并可修改标题。任务流示例另有旧措辞及原有文件卡。见 `src/client/app/addStep.ts:119-135,156-176`、`src/client/model/library.ts:376-412`。前端约束明确规定产物说明与显式写入分开，全文留给计划和导出，来源不确定时保留全文编辑。见 `.specrune/spec/frontend/index.md:151-165`。
- 断点在 `src/client/model/taskRequest.ts:7-40`。它遍历两种语言的预设和示例，但索引仅记分隔符及共用文案的识别条件。命中后只返回需求和回写函数，丢失匹配的预设。示例 2.1 与基础实现共用指令，识别时另查编号、标题和 output。画布、个人模板和实例的共享字段只呈现需求。见 `src/client/ui/files/PromptField.tsx:16-37`、`src/client/ui/editor/Inspector.tsx:229-252`、`src/client/ui/editor/StepPanel.tsx:347-372`、`src/client/ui/run/RunStep.tsx:103-135`。展示模式独立取需求，需求为空时不渲染预览。见 `src/client/ui/show/ShowCard.tsx:486-503,542-559`。
- 个人模板未配置输出时仍有“没说产出什么”的提示。实例的资源区只检查关联资源及实际报告的额外路径，皆空即显示“这一步不读写文件”。这两个判断均未检查任务的生成条件。见 `src/client/ui/panel/Outputs.tsx:34-38,152-155`、`src/client/i18n/inspector.ts:57-58,176-178`、`src/client/ui/run/RunFiles.tsx:59-89,126-134`、`src/client/i18n/run.ts:125,257`。

## 只读历史与普通预设的差异

- 归档任务及浏览模式默认打开 progress 图。跟随时优先打开非恢复实例，恢复实例回到进度预览。见 `desktop/src/workflow/studio/model.ts:97-104`、`desktop/src/workflow/GoStudio.tsx:462-470`、`desktop/src/workflow/goTasks.ts:60-65`。属性栏未向 Inspector 传递独立的只读来源参数。见 `src/client/ui/shell/workflowView/InspectorPanes.tsx:129-151`。
- 进度图和实例走 taskCards，保留动态生成的任务坐标和指南标题。完整定义走 taskDefinition，另有指向项目指南的文案。两者都不使用库预设的完整底稿。实际资源卡仅取已存在的 prd.md、design.md、implement.md、review.md。见 `desktop/workflow-host/taskDefinition.ts:17-79,86-109`、`src/sources/specrune/graph.ts:67-73,234-274,289-307`。
- 标准语义由完整指南中的角色、编号和标题共同确认。默认 2.4 是回滚，TDD 流程的 2.4 是审查。自定义标题可复用同一编号。预设标识可与库的 task.appearance 对照，3.4 使用 report 外观和 archive 说明。见 `desktop/shared/specRuneSteps.ts:6-40`、`src/sources/specrune/reviewSteps.ts:11-43`、`src/sources/specrune/projection.ts:41-70`、`src/client/model/library.ts:89-117`。
- 星环复用进度图和定义，隐藏普通属性栏，卡片点击交给自己的阅读器。见 `desktop/workflow-host/ring/canvas.ts:46-66`、`desktop/src/workflow/ring/surface/canvas.module.css:32-47`、`desktop/src/workflow/ring/surface/canvasEvents.ts:28-58`。

## 从代码可推得的界限

匹配到的预设本身足以定位当前界面语言的产物说明和路径提示。该信息独立于用户需求、显式输出、已生成文件和执行状态。仅依靠需求匹配无法覆盖派生图，仅依靠编号无法判定真实任务的步骤语义。

## 现有回归覆盖

`tests/client/library.spec.ts:189-267` 覆盖双语、保存重读、清空需求、编译和防误判。`tests/client/libraryRender.spec.ts:147-289` 检查库里的产物及模板、实例、展示卡的需求隐藏，但未要求后面三处显示相同的产物说明。`tests/cdp-ui.mjs:969-1015` 检查添加前的产物与添加后的需求内容。`desktop/workflow-host/taskDefinition.test.mjs:48-118,175-212` 和 `desktop/workflow-host/receiptRoles.test.mjs:443-473` 分别保护原指南内容、真实记录、重映射角色和自定义标题。

本次仅核查指定版本的代码和测试定义，未启动应用、运行测试或读取个人会话。具体历史任务中缺失的执行证据不在此报告的核实范围内。
