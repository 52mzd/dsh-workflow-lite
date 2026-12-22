# Review ledger

## Findings

### F1 · major · native/internal/launcher/orbit_input.go:37–63
Evidence: 桌面星环要求投影标注可以点选，同时空白可穿透。原生输入只用 17 条水平内接矩形。复现使用 orbit.js 的 38° 镜头、正面视角自由拖至方位角和仰角各 0.9 弧度、旋转量 0，距离 2.95 / tan(19°)。按 desktopOrbit.js 的投影与取整逻辑，用半径 2.81 的 48 点轮廓与半径 2.52 的 13 个标注计算。第 7 槽的标注中心为 (0.3961, 0.6879)，对应矩形横向范围仅 [0.431247, 0.800475]，第 8、9 槽中心也落在全部交互带之外。直径 800 时第一处约差 28 像素。网页射线检测直接测试能成功，但原生层在该坐标会把点击交给桌面，页面收不到消息。现有 TestOrbitProjectionHitRegions 只检查未越界和中央覆盖。
- R1 open: 让斜视时的标注中心也处于实际输入区域内，维持透明角落穿透。建议回归覆盖倾斜投影的标签与边界。

## Rounds

### Round 1 — 2026-12-22
Diff: working tree vs f291f76，限监控渲染入口、共享星环、监控窗口和本地打包改动。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none
Notes: 指定范围 git diff --check、Go 监控及宿主定向测试、go vet、前端星环 10 项测试及 tsc 均通过。独立复核本轮 Codex 和 DSH 隔离会话，每端 4 次访问及 3 条实际边均匹配，审查与复审消息可区分。5 张 macOS 原生窗口截图四角透明，星图和预览的完全透明像素占比分别约 59% 和 89%。无新工作区权限，非 macOS 保留兼容绘制。最终 App 操作由主会话复核。
Verdict: red

### F1 · Fix1

- Fix1 fixed: 在投影条带之外，为每个标注中心计算可容纳在凸轮廓内的方形点击区。固定节点随投影更新，保留旋转手势并在拖出星环后等到松开才通知悬停结束。待新一轮复核。
  Proof: red first — 修复前在 native/internal/launcher 运行 `go test . -run TestOrbitSlantedLabelsRemainClickable -count=1`，native/internal/launcher/orbit_scene_test.go:150 报告 `slot 0 at [0.6793594306049822 0.5] passes through the ring`。应用 native/internal/launcher/orbit_input.go:67 的修复后，同一测试覆盖两种倾斜方向下的 13 个中心和所有非空点击区的四角。另以 native/internal/launcher/orbit_scene_test.go:169 覆盖拖出后释放。完整 `go test . -count=1` 和 `go vet .` 通过。
- R2 verified: 各主标注已在 orbit_input.go:67 获得受投影轮廓约束的独立命中区。核对 Fix1 红测断言后重跑 TestOrbitSlantedLabelsRemainClickable 与 TestOrbitDragHoldsPreviewUntilRelease，均通过。新增的执行记录文字另见 F2。

### F2 · major · desktop/src/workflow/ring/scene/desktopOrbit.js:94

- R2 open: req:frontend/index#monitor-surfaces 要求每个可见标注中心都能点选。使用实际 placements('atlas', 1) 和 paintRows 传入 1 个项目、8 条访问，desktopOrbitModel.js:68–69 在第 7、8、9 槽绘制了「1.4 激活任务」「1.3 配置上下文」「1.1 需求探索」，这三槽在 map 中都指向项目 0。发给原生层的 slots 只有 [3]。沿用 F1 镜头时第 7 槽仍在全部条带以外，且不在第 3 槽的方形命中区内。orbit_scene.go:128 只用主标注计算额外命中区，点击这些访问标题会落到桌面。建议单独传扇区中心用于命中，保持主标注与连线锚点一一对应。回归应覆盖单项目多次访问且主标注少于环上实际标题的情况。

### Round 2 — 2026-12-22
Diff: working tree vs f291f76，限 transparent-verification 指定监控与共享渲染范围。
Reviewer: specrune-check
Candidate: red
New: F2
Verified: F1
Notes: 指定范围 git diff --check、Go 监控和宿主定向测试、go vet、星环 11 项前端测试和 tsc 均通过。复核 duo.log 中 Codex 与 DSH 均正常结束，pointer.log 中两个上角穿透、中央和按钮接收输入。现有投影回归给了全部 13 个槽中心，无法覆盖上述仅发送主标注的实际输入。
Verdict: red

### F2 · Fix2

- Fix2 fixed: 原生侧将项目及步骤连线锚点与所有扇区点击位置分开，校验扇区数量及坐标，未提供新字段时沿用旧消息的锚点。待新一轮复核。
  Proof: red first — 原生侧修复前在 native/internal/launcher 运行 `go test . -run TestOrbitSecondaryLabelsHaveHitRegions -count=1`，native/internal/launcher/orbit_scene_test.go:230 报告 `secondary sector 0 at [0.6793594306049822 0.5] passes through`。应用 native/internal/launcher/orbit_scene.go:131 的修复后，通过真实 JSON 解码检查 1 个项目锚点、13 个扇区点击区域及异常输入，`go test . -count=1` 和 `go vet .` 均通过。
- R3 verified: 核对 Fix2 的红测断言并复跑通过。desktopOrbit.js:94 发送 projectLabels 的两组坐标。单项目、8 条访问时，desktopOrbitModel.js:34–36 为第 3 槽保留唯一连线锚点，另发送全部 13 个扇区中心，前端回归覆盖第 7、8、9 槽。orbit_scene.go:116–131 校验 hitPoints 并单独交给 projectedRegions，TestOrbitSecondaryLabelsHaveHitRegions 经 JSON 解码验证全部扇区可命中，主锚点不变。F1 的双向倾斜与拖动释放测试仍通过。

### Round 3 — 2026-12-22
Diff: working tree vs f291f76，限 transparent-r3 指定的监控、共享星环、宿主和说明范围。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F2
Notes: 指定范围 git diff --check、Go 监控与宿主定向测试、go vet、前端星环 12 项测试、tsc --noEmit 通过。复核 duo.log，Codex 和 DSH 均有 4 次执行、3 条连线，两次审查的时间与对话分别匹配。复核 pointer.log，3 个空白点穿透，圆心与按钮接收输入。本轮仅追加审查记录。
Verdict: green
