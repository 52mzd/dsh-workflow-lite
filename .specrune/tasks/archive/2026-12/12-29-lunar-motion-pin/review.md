# Review ledger

## Findings

### F1 · major · native/internal/launcher/ring_hover.go:208
Evidence: 取消固定后，应恢复移出自动收起，切页保留这一状态。原版移出时在第 181 行设置计时，随后键盘触发的页面操作无条件取消计时。指针已经在浮窗外，不会再有移出事件。
- R1 open: 独立内存 nsgotest 使用 `launcherDesktop("list")`，从 compact 点击月相，等展开后悬停图钉并按下取消固定。执行 `app.Focus("id:launcher-settings")`、`app.HoverOut()`、`app.Key("Return")`。确认已到设置页且图钉未按下，分别推进 `hoverClose` 和 `menuClose`，实际仍为 settings，预期 compact。请在原版未固定且指针在外时保留或重建收起计时，并覆盖键盘切页场景。

### F2 · blocker · native/internal/launcher/floating_motion.go:54
Evidence: 原版点击月相应主动打开。第 54 行仅在进度为零时禁止浮窗接收输入，第 63 行月相始终不接收输入。展开初期点击仍清晰可见的月相，实际触发了「添加项目」。
- R1 open: 独立内存 nsgotest 使用 `WindowContent`、默认右上锚点、64×64 初始窗口和 `ManualFrames`。悬停月相并推进 `hoverOpen`，按 `lastFrame` 回报位置和大小，再推进 `menuOpen/15`（16 ms）。此时月相不透明度 0.97712946，浮窗不透明度 0.022870569。`app.PressAt("id:launcher", core.Point{X:428,Y:32})` 在月相中心派发 add 且 pin=false。请在月相仍占主导的展开阶段保护点击，避免触发下层操作，并验证固定与收起反向。

## Rounds

### Round 1 — 2026-12-29
Diff: a1fd27e → native/ working tree, including untracked floating_motion*.go and floating_pin*.go
Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none

原有聚焦用例、`go test -count=3 ./internal/launcher`、`go vet ./internal/launcher ./internal/webstudio`、gofmt 和 git diff --check 均通过。上述两个补充用例仅在内存运行，磁盘源码保持原样。本轮未操作 GUI。

Promote: 原版图钉仅影响当前展开，切页与刷新保留，收起或重启清除，独立于全桌面固定偏好 → frontend/index#studio-appearance（补充现有规则）。

Verdict: red

两处均涉及新交互。修复时保留悬停、手动展开、退出反向、静止命中和减弱动效。

### F1 · Fix1 fixed

- Fix1 fixed: `native/internal/launcher/ring_hover.go:208–212` 保留原版未固定浮窗在指针移出后启动的计时。键盘切页沿用原截止时间，指针移回仍会取消收起。
  Proof: red first — 修复前 `native/internal/launcher/floating_pin_test.go:196` 的 `TestOriginalUnpinNavigationDuringLeave/keyboard` 失败，移出 280 毫秒后按回车切页，原计时结束后得到 settings，预期 compact。指针移回再切页的用例通过。修复后两项均通过，连同图钉、悬停、拖动与弧光共 7 个定向测试连续 3 次通过。gofmt 和 git diff --check 通过。

### F2 · Fix2 fixed

- Fix2 fixed: `native/internal/launcher/floating_motion.go:55–59,74–89` 月相不透明度高于浮窗时，屏蔽下层控件，仅在月相原有 64×64 区域接收按下操作。按下即取消收起计时并固定本次展开，收起途中按下则从当前进度恢复原页。装饰层仍不接收输入，动画与静止指针的交接时机不变。
  Proof: red first — 修复前 `native/internal/launcher/floating_motion_test.go:156` 的 `TestOriginalFloatingMoonPressDuringHandoff` 在扩窗后 16 毫秒按下 (428, 32)，得到 `moon click dispatched "add", pinned=false`。修复后原断言通过，无下层动作且图钉已按下，移出仍保持展开。同一点在完整展开后可添加项目，收起时点击月相能保持进度反向展开。该用例与原版悬停、图钉、拖动、减弱动效和弧光定向回归连续 5 次通过，gofmt 与 git diff --check 通过。

### F1 · R2 verified

- R2 verified: 核对 Fix1 的失败断言和 `native/internal/launcher/ring_hover.go:208–212`。未固定且指针已移出时保留原定时器。`floating_pin_test.go:163–200` 中键盘切页按原截止时间收起、指针移回后切页保持展开，两项连续三次通过。

### F2 · R2 verified

- R2 verified: 核对 Fix2 的失败断言和 `native/internal/launcher/floating_motion.go:55–59,74–89`。月相占主导时屏蔽浮窗子控件，在月相区域按下即固定。`floating_motion_test.go:129–181` 验证展开 16 毫秒时点击不派发 add、完整展开后同一点可添加，以及收起途中点击能从原进度反向展开，连续三次通过。

### Round 2 — 2026-12-29
Diff: a1fd27e → native/ working tree, including untracked floating_motion*.go and floating_pin*.go
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2

检查了原版图钉与全桌面偏好独立、收起和重启清除固定、停靠位置与异步尺寸回报、切页和刷新时的开合进度、拖动、待处理、减弱动效以及两种星环的现有行为。`go test -count=2 ./internal/launcher`、webstudio 的 TestOriginalPinLastsOnlyUntilFold、TestOriginalMonitorMoonAndTray 和 TestDesktopPreviewStartsFolded（各三次）、`go vet ./internal/launcher ./internal/webstudio`、gofmt 和 git diff --check 均通过。本轮只追加复核记录，实际 macOS 窗口由主会话检查。

Verdict: green

主会话确认两项复核。macOS 原生窗口逐帧检查了右上角月相与整窗在同一位置交接，固定和未固定图标与待处理入口互不重叠。系统时钟下默认位置和左下位置的悬停、固定、取消固定、离开、Esc、重新进入均通过。通过 native 全包测试、竞态检查、go vet、构建、WKWebView 集成测试和 Windows、Linux 两包交叉编译。Windows、Linux 未实机验收。预览包使用独立标识，未替换用户安装的应用，主会话核对了打开的预览包中图钉的选中状态。
