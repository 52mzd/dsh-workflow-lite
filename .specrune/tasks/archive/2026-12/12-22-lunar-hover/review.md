# Review ledger

## Findings

### F1 · major · native/internal/launcher/arc_desktop.go:222–226, native/internal/launcher/orbit_scene.go:260–263

Evidence: PRD 第三项要求空白可穿透。等待首个投影时进度固定为 0，项目、设置、图钉与相机的父层只把 opacity 设为 0，仍保留 instrumentLayer 的 PointerEventsBoxNone。NSGo v0.7.0 的 internal/platform/macos/hit.go:98–115 只排除 Hidden 和 nsHidden，internal/driver/events.go:671–691 仍向子树分发，internal/driver/services.go:588–601 对有鼠标事件的子控件直接返回 Painted。冷启动期间移动到未显示的控件位置能拦截桌面点击，甚至触发操作。日志中等待首帧超过半秒，超时降级上限 8 秒。
- R1 open: 两组控件在完全透明时须禁用子树命中或延后挂载，显示后恢复正常命中。用延迟投影测试同时覆盖工具栏、项目入口与仍能接收操作的月相。

### F2 · major · native/internal/launcher/observatory_projects.go:55–62

Evidence: 对应 PRD 靠边交互与预览要求。工作区 1440×900、入口中心 (720,52) 时，arc_desktop.go:115–120 得到预览中心 (720,273)、直径 410。距离 221 低于旧阈值 235，高于新阈值 144.3。新返回区域覆盖 x=688..752、y=20..84，正好压住 orbit_input.go:197–202 的上工具栏中央复位按钮 (720,36)。返回按钮属于后绘制的项目层，点击会进入全桌面。下边缘同样可能覆盖底栏。外层还给 44 点按钮扩了无内容的 64 点矩形进出监听，周围 10 点不响应按下却会阻挡桌面。
- R1 open: 让原位保活与上下工具栏避让，保留真实可交互控件，避免透明监听区。增加上下边缘布局和命中验证。

## Rounds

### Round 1 — 2026-12-22
Diff: working tree vs dbfc4ce，限 launcher 7 个修改文件与 lunar_transition_test.go。
Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none
Notes: git diff --check、go test ./internal/launcher -count=1、go vet ./internal/launcher 均通过。已核对月相双色、镜像与换日及慢首帧等待代码，真实窗口测试日志显示进入 peek 后直径从 60 连续增长到 410，并在指针停留时保持 peek。该记录未覆盖上述两处命中冲突。设计决策留在任务记录。
Verdict: red

### F1 · Fix1
- Fix1 fixed: 两组控件同用 revealControls，仅在缩放进度超过开始淡入的位置时挂载。网页预热时只保留原位月相交互。
  Proof: red first — 在 native/internal/launcher 执行 go test . -run TestMoonColdToolsAndEdgeClearance -count=1，修复前报告 invisible launcher-stellar-camera、launcher-standby、launcher-pin、launcher-settings、launcher-anchor still mounted，修复后通过。完整 launcher 测试通过。

### F2 · Fix2
- Fix2 fixed: 返回控件改为可按下的完整圆形玻璃按钮，扩展预览在靠边时沿偏移最大的轴留出控件间距，标签同时避让。
  Proof: red first — 同一测试在 1440×900 上的 (720,52) 修复前报告 anchor overlaps tools by 74.0 pt，修复后通过。TestMoonReturnButtonClearOfControls 另在三种大小工作区采样验证上下工具栏、空态、标签和返回区域不重叠。

### F1 · R2
- R2 verified: 修复前日志的 lunar_transition_test.go:145 显示 5 个不可见控件仍挂载。复核 arc_desktop.go:249–270 和 orbit_scene.go:260 现在由同一进度条件延后挂载。重跑 TestMoonColdToolsAndEdgeClearance 通过，等待期间月相仍可操作，工具栏和项目入口在缩放后恢复。

### F2 · R2
- R2 verified: 修复前日志的 lunar_transition_test.go:167 复现 (720,52) 位置余量不足 74 点。arc_desktop.go:113–140 沿主要偏移方向留出独立空间，observatory_projects.go:55–61 使用完整可按的返回按钮。上述位置预览中心变为 (720,357)，上工具栏顶部 98，返回区底部 84。TestMoonColdToolsAndEdgeClearance 与 TestMoonReturnButtonClearOfControls 在三个工作区尺寸通过。

### Round 2 — 2026-12-22
Diff: working tree vs dbfc4ce，限 native/internal/launcher 七项改动和 lunar_transition_test.go。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2
Notes: go test ./internal/launcher -count=1、go vet ./internal/launcher、gofmt -l 和范围内 git diff --check 均通过。另复跑月相、换日、冷启动、失败降级、减少动态效果、拖动和固定预览测试。复核现有真窗口日志，悬停后画面从 60 点逐帧放大至 410 点并保持 peek。本轮未操作 GUI。设计决策保留在本任务内。
Verdict: green
