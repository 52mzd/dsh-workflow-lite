# Review ledger

## Findings

### F1 · major · native/internal/launcher/placement.go:103–128

Evidence: 原版月相在屏幕中段展开时，窗口为避开屏幕边缘会移动，原本停在月相中心的指针可能落到浮窗透明间隙。以 `placement_test.go` 的主屏可用区 (0,30,1280,770) 和右侧吸附、距上 318 的位置为例，64×64 月相原点为 (1216,348)，中心为 (1248,380)。460×500 浮窗的原点被截到 (820,300)，同一指针在浮窗内为 (428,80)，落在顶栏底部 75 与面板顶部 91 之间（`view.go:105–119`）。移除月相触发 `leaveMoon`（`view.go:102`），未进入新表面时 `ring_hover.go:128–139` 会把预览收起。减弱动态效果时不存在移入过渡中的按钮来承接指针。当前拖动测试覆盖距上 87 的位置，未覆盖展开后位置受限的情况。

- R1 open: 验证屏幕中段的静止指针仍能承接悬停，移出后恢复原有月相位置。沿用透明间隙可穿透的要求，不在透明根上绑定悬停。

## Rounds

### Round 1 — 2026-12-29

Diff: working tree vs 531cdc2, native only
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none

Checks: git diff --check、gofmt、原版月相和两套星环、拖动及侧栏定向测试、launcher 与 webstudio 的 go vet 均通过。F1 来自静态布局推算，需在修复时补对应位置的回归断言。

Verdict: red

主会话核对间隙范围，要求在受限高度下覆盖静止指针，并保持透明区域可穿透。

### F1 — Fix1

- Fix1 fixed: 原版展开窗口受工作区限制时，纵向选择可对齐月相中心的可见控件，横向受限时让指针落到宽卡片上。顶栏、按钮和间距与视图共用尺寸。保持用户锚点、可直接放下的面板和其他外观的定位，透明根不接收悬停。
- Proof: 在 native 运行 `go test -count=1 -run '^TestOriginalMoonClampedHover$' ./internal/launcher`，先添加用例，在修复前 right_middle、left_middle、short_top、narrow 失败。right_middle 报 `stationary moon centre {X:428 Y:80} fell in a gap of {X:820 Y:300 Move:true Width:460 Height:500 Animated:false}`。修复后上述命令全部通过，含 short_bottom、移出恢复月相与已保存位置校验。复现可保留 gesture_test.go，仅临时把 placement.go 的 monitorFrame 在计算 f 后直接返回 f。
- Checks: `go test -count=1 ./internal/launcher`、`go vet ./internal/launcher`、`git diff --check` 通过。

### F1 — Round 2

- R2 verified: 核对先红后绿的 Proof 与 `native/internal/launcher/placement.go:103–147`、`native/internal/launcher/gesture_test.go:197–247`。原右侧中段用例展开后窗口顶部为 259，月相中心对应局部坐标 (428,121)，位于首个侧栏按钮。五种受限位置均验证了悬停保持、移出恢复和存储锚点未变。透明根未新增监听。

### Round 2 — 2026-12-29

Diff: working tree vs 531cdc2, native only
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1

Checks: 独立执行 `git diff --check 531cdc2 -- native`、变更 Go 文件的 gofmt 检查、launcher 和 webstudio 的原版月相、拖动、交互、星环、托盘与侧栏定向测试以及两包 go vet，均通过。主会话另提供 macOS 实测与左右贴边位置抽样结果。
Promote: 原版月相复用预览交互时，弧光的手动展开偏好只对弧光生效，受限位置展开后需由实际绘制区域承接悬停 → .specrune/spec/frontend/index.md#monitor-hover

### F2 · major · native/internal/launcher/ring_hover.go:109-124

Evidence: macOS 实际浮窗使用 NSGo 系统时钟（Measure）时，移入月相等待列表，保持指针不动按 Esc，先进入 compact，约 384ms 后又进入 list。独立测试两次失败，与验收第 2 项不符。模拟时钟和之前验证点击箭头时未触发这个问题。
- R2 open: 明确收起后，窗口移动到原指针下不能当成一次新的主动移入。实际移出再移入仍应自动展开，保留初始悬停、正常延迟、手动点击与两套星环行为。

Verdict: red

### F2 — Fix2

- Fix2 fixed: `native/internal/launcher/ring_hover.go:77–98,128–152,165–173` 记录原版面板收起时指针仍在其上的状态，保留到退场动画结束。重新挂载月相时只跳过一次即时移入。实际移出或一个悬停延迟后即解除，点按始终可用。初始月相、自动收回和两套星环不启用该保护。
- Proof: 在 native 运行 `go test -count=1 -run '^TestOriginalMoonEscapeUnderPointer$' ./internal/launcher`，先补回归，修复前 `ring_interaction_test.go:157` 报 `the moon reopened automatically after Escape`。按真实窗口的顺序补上旧面板退场时的移出后，现有 `native/internal/launcher/ring_interaction_test.go:137–178` 同时检查静止不重开、真正再进入能打开，以及未补发移入时保护会自行失效。修复后该命令通过。
- Checks: `go test -count=1 ./internal/launcher`、`go vet ./internal/launcher`、gofmt、`git diff --check -- internal/launcher` 均通过。macOS 系统时钟下 Esc 后保持收起，原生测试模拟真实移出再移入由主会话复核。
- Proof: macOS 系统时钟下 `native/internal/webstudio/launcher_native_test.go:41` 在只判断月相重新挂载时的指针状态时仍报 `expected folded=true`，实际看到项目管理和监控项目。保留退场前的状态后，`NSGO_TEST_TARGET=macos go test -count=1 -tags=nsgotest -run '^TestOriginalMoonNativeHover$' ./internal/webstudio` 验证了 Esc 后保持收起、再次移入展开、离开收回。测试在替换视图后先更新模拟指针目标，让 NSGo 将下一次移出送达新视图。

### F2 — Round 3

- R3 reopened · major · `native/internal/launcher/ring_hover.go:77–98`。核对 Fix2 的两条 Proof，静止指针下按 Esc 保持收起已通过。仍有一次真实移入被忽略，涉及验收第 2 项。默认右侧锚点下，展开窗口中的箭头在 x=374 附近（`gesture_test.go:60–63`），月相收起后位于同一坐标系的 x=396–460，点击箭头不会在月相上触发补发移入。只要鼠标在退场结束后 215 ms 内移入月相，`ignoreEnter` 就会吞掉这次真实事件。到期回调只清标记，继续悬停也不会打开。
- Evidence: 通过 `go test -toolexec` 给编译器传入内存中的 `TestOriginalMoonEscapeUnderPointer`，只将 `native/internal/launcher/ring_interaction_test.go:172` 等待改成 `app.Advance(hoverOpen / 2)`，第 174 行改成 `app.Advance(4 * hoverOpen)`，第 176 行报 `a later hover remained blocked after closing from the arrow`。原测试先等完整保护间隔再移入，未覆盖该情况。需在避免静止指针自动触发的同时保留真实的快速移入。

### Round 3 — 2026-12-29

Diff: working tree vs 531cdc2, native only, including untracked native/internal/webstudio/launcher_native_test.go
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F2
Verified: none

Checks: git diff --check、变更 Go 文件的 gofmt 检查、launcher 与 webstudio 定向测试和两包 go vet 均通过。补充的快速移入场景在断言处失败。macOS 原生验收依据主会话记录，本轮未启动图形界面，未改产品及测试文件。

Verdict: red

复核后将模拟时钟和系统时钟的悬停事件分开验证，修复收起后真实快速进入被忽略的问题。

### F2 — Fix3

- Fix3 fixed: `native/internal/launcher/ring_hover.go:77–102` 去掉定时忽略首次移入。原版浮窗在指针下收起后，重新挂载的月相仅收到移入时保持收起。首次真实移动立即启动原有悬停计时，后续移动不重置。移出恢复正常监听，按着鼠标拖动不启动悬停。初始显示、普通移出收回和两套星环沿用原有监听。
- Proof: 在 native 运行 `go test -count=1 -run '^TestOriginalMoonEscapeUnderPointer$' ./internal/launcher`。先将箭头收起后的等待减至 `hoverOpen / 2`，修复前 `ring_interaction_test.go:176` 报 `a quick hover was lost after closing from the arrow`。修复后 `native/internal/launcher/ring_interaction_test.go:137–194` 分别覆盖只有移入、连续移动、旧面板退场时移出及首次快速进入，定向测试通过。
- Checks: macOS 运行 `NSGO_TEST_TARGET=macos go test -count=1 -v -tags=nsgotest -run '^TestOriginalMoonNativeHover$' ./internal/webstudio`，系统时钟下静止指针收起、重新移入和移出均通过。另通过 `go test -count=1 ./internal/launcher`、`go vet ./internal/launcher`、gofmt 和 git diff --check。
- 复盘：NSGo 模拟的 Hover 同时发送移入和移动，AppKit 调整窗口位置可以只发移入。之前用时间推测事件来源，漏测快速移入。保留两类独立回归。

### F2 — Round 4

- R4 verified: 核对 Fix3 的先红后绿 Proof 与 `native/internal/launcher/ring_hover.go:77–102,132–156`、`native/internal/launcher/ring_interaction_test.go:137–194`。收起后的单次移入不会重开，首次无按键移动会启动悬停计时，连续移动不会重置。箭头收起后仅等半个悬停间隔再移入也能如期打开。两条定向测试独立重复 12 次通过。核读 `native/internal/webstudio/launcher_native_test.go:13–51` 和主会话系统时钟验收记录。

### F3 · major · native/internal/launcher/lunar_dial.go:32–33

Evidence: 原版月相在 Wayland 下不能通过鼠标点按主动展开，影响验收第 2 项及既有降级要求。`native/internal/webstudio/launcher.go:133–136` 传入 DragHandle 并使用 WindowContent。Wayland 无程序定位能力，`native/internal/launcher/gesture.go:17–19` 的 canDrag 返回 false，故月相按钮本身设为 WindowDragOn。NSGo v0.7.0 的 `internal/platform/linux/input.go:1258–1281` 只为更深层的控件让出点击，按钮自身的 OnPress 不生效。真实鼠标左键按下即设置 pressConsumed（284–286），即使未发生拖动，松开也会在 356–362 跳过 pressOn。同时按下月相取消了悬停计时（lunar_dial.go:36–37）。此处依据驱动源码，未启动 Wayland 界面。
- R4 open: 保留合成器管理窗口时的原生拖动，并使月相拥有可点按的独立区域，避免把同一按钮整体设成原生拖动区。覆盖 CanPlaceWindows=false 且使用 DragHandle 的 WindowContent，验证点击与拖动区域能分别工作，避免仅靠模拟 Press 绕过原生事件分派。

### Round 4 — 2026-12-29

Diff: working tree vs 531cdc2, native only, including untracked native/internal/webstudio/launcher_native_test.go
Reviewer: specrune-check
Candidate: red
New: F3
Verified: F2

Checks: git diff --check、变更 Go 文件的 gofmt 检查、launcher 全包测试、launcher 与 webstudio 定向测试和两包 go vet 均通过。F1 定位回归仍通过。未启动图形界面。仅追加本记录。

Verdict: red

复核 NSGo Linux 指针逻辑确认启用系统拖动的同一按钮会丢失点击。保留常规平台的月相拖动，仅在需要系统接管时分开点击与拖动的命中区。

### F3 — Fix4

- Fix4 fixed: `native/internal/launcher/lunar_dial.go:21–45` 在合成器管理位置时由现有 DragHandle 只接管月相右上角大星星的 22×22 区域。月亮主体保留点击、悬停、按下取消计时和文件投放。辅助标签说明星星拖动方式，可直接定位的平台继续拖动整个月相。
- Proof: 在 native 先添加 `native/internal/launcher/lunar_dial_test.go:17–61`，运行 `go test -count=1 -run '^TestLunarCompositorDragRegion$' ./internal/launcher`，修复前第 32 行报 `native window drag consumes the moon's click`。修复后检查 Linux 无程序定位能力的 WindowContent、拖动区域原生属性、星星与中心点的命中范围、按住时不误开、点击、悬停和投放，定向测试通过。
- Checks: `go test -count=1 ./internal/launcher`、gofmt 和 git diff --check 通过。环境为 macOS，未运行 Wayland 图形会话。

### F3 — Round 5

- R5 verified: 核对 Fix4 的先红后绿 Proof 与 `native/internal/launcher/lunar_dial.go:21–45`、`lunar_dial_test.go:17–61`。无程序定位能力时只有右上角星星的 22×22 区域启用 WindowDragOn，覆盖 (43,20)，避开月亮中心 (32,32)。核读 NSGo v0.7.0 的 `internal/platform/linux/input.go:280–286,340–362,1258–1281` 和 `view.go:657–689`。按下星星先取消悬停，再交给系统拖动。月亮中心未命中原生拖动柄，在同一按钮释放可分派点击。拖动区域、按住取消、点按、投放与悬停的定向回归独立重复三次通过。

### Round 5 — 2026-12-29

Diff: working tree vs 531cdc2, native only, including untracked native/internal/webstudio/launcher_native_test.go
Reviewer: specrune-check
Candidate: green
New: none
Verified: F3

Checks: git diff --check、全部变更 Go 文件的 gofmt 检查、launcher 全包测试、原版月相及弧光定向测试、webstudio 的托盘、侧栏、外观、全桌面预览与固定偏好测试、两包 go vet 均通过。F1 和 F2 的回归仍通过。核读 macOS 原生用例及主会话实测记录。Wayland 依据 Linux 驱动代码和模拟器命中区验证，本轮未启动图形界面。仅追加本记录。

Verdict: green

主会话已复核 F1、F2 和 F3。macOS 独立原生窗口中，测试项目随悬停直接显示，箭头高亮位于圆内。移出自动收回，点按保持展开，按 Esc 后静止保持收起，快速重新移入可以再次打开。补充扫描 13 种工作区高度的左右贴边位置，19,934 次月相中心均落在展开后的交互区域。通过原生全包测试、启动器竞态检查、两包 go vet、原生构建、macOS WKWebView 集成测试和 Windows、Linux 的两包交叉编译。Wayland 仅核对驱动逻辑并模拟窗口能力。
