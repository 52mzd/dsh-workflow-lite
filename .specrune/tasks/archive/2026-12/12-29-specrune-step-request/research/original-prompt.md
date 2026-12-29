---
status: VERIFIED
sources:
  - path: src/client/model/library.ts
    lines: 89-120
  - path: src/client/model/library.ts
    lines: 194-225
  - path: src/client/model/library.ts
    lines: 366-449
  - path: src/client/app/addStep.ts
    lines: 119-176
  - path: src/client/ui/editor/StepPanel.tsx
    lines: 71-145
  - path: src/client/ui/editor/StepPanel.tsx
    lines: 340-368
  - path: src/client/ui/files/PreviewCard.tsx
    lines: 104-129
  - path: src/client/ui/shell/WorkflowView.tsx
    lines: 887-893
  - path: src/client/ui/shell/workflowView/InspectorPanes.tsx
    lines: 118-124
  - path: src/client/ui/editor/Inspector.tsx
    lines: 230-256
  - path: src/client/ui/run/RunStep.tsx
    lines: 153-175
  - path: src/client/ui/show/ShowCard.tsx
    lines: 539-554
  - path: src/client/ui/canvas/flow/buildNodes.ts
    lines: 357-361
  - path: src/client/ui/show/showText.ts
    lines: 47-53
  - path: src/client/ui/editor/PlanDialog.tsx
    lines: 80-89
  - path: src/client/ui/editor/PlanDialog.tsx
    lines: 147-170
  - path: src/client/ui/editor/PlanDialog.tsx
    lines: 221-226
  - path: src/client/ui/shell/workflowView/useLaunch.ts
    lines: 124-132
  - path: src/client/ui/shell/workflowView/useLaunch.ts
    lines: 174-190
  - path: src/shared/compile/inputs.ts
    lines: 79-97
  - path: src/shared/compile/problems.ts
    lines: 36-55
  - path: src/shared/compile/tasks.ts
    lines: 44-69
  - path: desktop/workflow-host/taskExample.ts
    lines: 19-55
  - path: desktop/workflow-host/plans.ts
    lines: 219-264
  - path: src/sources/specrune/graph.ts
    lines: 235-273
  - path: desktop/src/workflow/ring/scene/reader.js
    lines: 233-256
  - path: desktop/src/workflow/studio/RelaySteps.tsx
    lines: 165-166
  - path: desktop/src/workflow/studio/RelaySteps.tsx
    lines: 259-270
  - path: desktop/src/workflow/studio/Relay.tsx
    lines: 279-286
  - path: desktop/src/workflow/studio/Relay.tsx
    lines: 453-462
  - path: desktop/src/workflow/studio/specRuneRelay.ts
    lines: 72-87
revision: cf5c6a39fa41a1266127c40b2b5bbdbff5c2f75d
---

# 原版步骤的文字与执行

## 已核实

- 单步预设把指令、产物和路径拼入 `data.prompt`，示例另取文案，2.1 与基础「实现」共用正文（`library.ts:90-105,203-225,376-390`）。预设详情单列产物。只改 `previewText` 仍会在查看和复制时暴露全文（`StepPanel.tsx:93-112`、`PreviewCard.tsx:112-128`）。
- 空白模板初始为空，复制到「我的步骤」保留正文并换名称和外观，画布副本也保留正文（`WorkflowView.tsx:887-893`、`InspectorPanes.tsx:118-124`、`addStep.ts:156-176`）。模板、画布、实例的输入框直接改全文（`StepPanel.tsx:347-368`、`Inspector.tsx:230-256`、`RunStep.tsx:153-175`）。展示卡可复制正文，描述为空时两种画布还会摘录正文（`ShowCard.tsx:539-554`、`buildNodes.ts:357-361`、`showText.ts:47-53`）。
- 空正文阻塞编译，任务说明与整卷都用原文，桌面预览与执行共用渲染器（`problems.ts:36-45`、`tasks.ts:44-69`、`plans.ts:219-264`）。计划弹窗的排版、源码、复制和下载均取计划全文（`PlanDialog.tsx:81,152,223-225`）。
- 只读跟随图另生成说明，环形视图单列提示词（`graph.ts:235-273`、`reader.js:255`）。桌面接力也有摘要、指令框和预览，已有「本次目标」随步骤发送（`RelaySteps.tsx:165,259-270`、`Relay.tsx:279-286,453-462`、`specRuneRelay.ts:79-87`）。

## 最小改动建议

保留原始执行正文和产物说明，仅向展示与编辑组件提供需求。若要每次执行只填一次，可复用原有未连线的多行输入节点，`useLaunch.ts:124-132,174-190` 已将回答交给 `run/start`，`inputs.ts:79-97` 将其传给全部步骤。只过滤面向人的计划预览，不改执行编译。界面隐藏不等于从文件或执行计划中删除。

遵循 `taskExample.ts:19-55` 的中英文精确识别原则。单步匹配完整内置正文，共用基础正文的示例另核实来源。勿仅凭编号、标题或前缀覆盖自定义文本。保留已改旧图、空白模板和普通步骤的编辑能力。
