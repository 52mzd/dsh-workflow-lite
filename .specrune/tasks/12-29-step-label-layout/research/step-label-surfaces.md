---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 183-189
  - path: src/client/ui/editor/Library.tsx
    lines: 87-122
  - path: src/client/ui/editor/Library.tsx
    lines: 210-225
  - path: src/client/ui/files/PromptField.tsx
    lines: 25-64
  - path: src/client/model/taskRequest.ts
    lines: 41-70
  - path: src/client/model/taskCalls.ts
    lines: 33-144
  - path: src/client/ui/kit/StepTitle.tsx
    lines: 5-46
  - path: src/client/ui/kit/stepTitle.module.css
    lines: 1-72
  - path: src/shared/appearance.ts
    lines: 101-124
  - path: src/client/ui/kit/StepMark.tsx
    lines: 15-34
  - path: src/client/ui/kit/ui.module.css
    lines: 855-904
  - path: src/client/ui/shell/shell.module.css
    lines: 127-136
  - path: src/client/ui/faces/tint.ts
    lines: 9-14
  - path: src/client/ui/canvas/flow/buildNodes.ts
    lines: 66-73
  - path: src/client/ui/canvas/flow/buildNodes.ts
    lines: 361-366
  - path: src/client/ui/canvas/cards/StepCard.tsx
    lines: 87-196
  - path: src/client/ui/canvas/canvas.module.css
    lines: 78-85
  - path: src/client/ui/canvas/canvas.module.css
    lines: 154-160
  - path: src/client/ui/show/ShowStep.tsx
    lines: 61-130
  - path: src/client/ui/show/show.module.css
    lines: 260-290
  - path: src/client/ui/show/show.module.css
    lines: 439-499
  - path: src/client/ui/faces/card.module.css
    lines: 17-23
  - path: src/client/ui/faces/card.module.css
    lines: 135-179
  - path: src/client/ui/faces/runChip.module.css
    lines: 143-169
  - path: src/client/model/showGeo.ts
    lines: 9-14
  - path: src/client/model/showLayout.ts
    lines: 349-353
  - path: src/client/PERFORMANCE.md
    lines: 17-29
  - path: tests/client/cliBadges.spec.tsx
    lines: 117-220
  - path: tests/client/libraryRender.spec.ts
    lines: 427-458
  - path: tests/client/themes.spec.ts
    lines: 57-87
  - path: tests/cdp-ui.mjs
    lines: 969-1040
  - path: site/src/content/docs/editing/steps.md
    lines: 16-33
  - path: site/src/content/docs/en/editing/steps.md
    lines: 16-33
  - path: tests/docs-shots.mjs
    lines: 1206-1225
revision: 1916ccca88169e21f8d1ce9b6b71b168303a289e
---

# 步骤短名的显示边界

## 已核实

- `Library.tsx:87-122,210-225` 仅在预设项把 `stepBadges` 传给包住 `FadeText` 的 `StepTitle`。拖动、点击和选中属于外层按钮。右栏 `PromptField.tsx:25-64` 单独取得完整调用、命令和产物。
- `StepTitle.tsx:5-46` 在无标记时原样返回标题，有标记时分别提供悬停与读屏文本。`stepTitle.module.css:15-72` 允许单个短名随标题折行，双标时 CLI 与标题同行，finish-work 单独一行，颜色按调用类型分配。`taskRequest.ts:60-70` 识别可编辑正文或只读角色，`taskCalls.ts:83-144` 决定归档双标和主要调用。
- `StepMark.tsx:15-34` 与 `appearance.ts:118-124` 优先采用节点保存的有效颜色。图标前景由 `ui.module.css:855-904` 映射到主题的 `--wl-c-*`。编辑卡的 `data.look` 来自 `buildNodes.ts:365`。展示卡在 `ShowStep.tsx:63-73` 已通过 `tintStyle(look.color)` 提供同色的 `--wl-tint`，编辑卡根未设置它。
- 编辑卡宽 216px，图标 28px，标题后还有警告和 22px 记忆开关，状态、连接点分布在卡边。展示卡固定 168×40px，开启说明后高 58px。带标记时图标 18px，序号预留 28px，运行状态点 20px，轮数向右下伸出。`card.module.css:153-161` 和 `show.module.css:444-454` 还给定义图及带标记标题设置两行规则。

## 从现有尺寸与依赖推算

普通运行展示卡的标题和调用区约剩 83px（168 减边框 2、内距 11、图标 18、状态 20、序号预留 28、两处间隔 6）。这是样式推算，未实测。显示层边界集中在 `Library`、`StepTitle` 及其样式、`StepCard` 和 `ShowStep` 的标题区域与展示样式。现有传参已覆盖调用与实际图标色。尺寸、走线、任务身份及右栏数据独立。热路径插拔元素的成本见 `PERFORMANCE.md:17-29`。

## 与目标冲突的断言及说明

`tests/client/cliBadges.spec.tsx:154-181` 和 `tests/cdp-ui.mjs:969-986` 仍要求库内出现 4 个 CLI 和 8 个短名。两种画布、详情、主题对比度分别另有断言。前端规范 `index.md:187` 也要求库内短名。中英文 `editing/steps.md:16,32-33` 的图库说明及调用说明涉及显示位置。`tests/docs-shots.mjs:1206-1225` 仅裁步骤库，对应 `site/src/assets/shots/library.webp` 和 `site/src/assets/shots/en/library.webp`，这两张图不含流程卡。
