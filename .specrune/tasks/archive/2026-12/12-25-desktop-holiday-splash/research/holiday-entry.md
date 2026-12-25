---
status: VERIFIED
sources:
  - path: .specrune/tasks/12-25-desktop-holiday-splash/prd.md
    lines: 13-33
  - path: .specrune/tasks/12-25-desktop-holiday-splash/design.md
    lines: 5-17
  - path: .specrune/tasks/12-25-desktop-holiday-splash/implement.md
    lines: 3-7
  - path: .specrune/spec/frontend/index.md
    lines: 89-107
  - path: native/main_desktop.go
    lines: 23-37
  - path: native/internal/webstudio/window.go
    lines: 59-106
  - path: native/internal/webstudio/window.go
    lines: 186-198
  - path: native/internal/webstudio/chrome.go
    lines: 97-106
  - path: native/internal/webstudio/paths.go
    lines: 19-44
  - path: native/internal/webstudio/spring.go
    lines: 15-267
  - path: native/internal/webstudio/spring_scene.go
    lines: 13-110
  - path: native/internal/webstudio/tray.go
    lines: 22-101
  - path: native/internal/webstudio/quit.go
    lines: 20-51
  - path: native/internal/webstudio/spring_test.go
    lines: 26-388
  - path: native/internal/webstudio/tray_test.go
    lines: 20-110
  - path: native/internal/launcher/lunar_dial.go
    lines: 14-24
  - path: native/internal/launcher/lunar_dial_test.go
    lines: 44-51
  - path: native/go.mod
    lines: 3-10
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/clock.go
    lines: 187-197
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/nsgotest/nsgotest.go
    lines: 85-96
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/nsgotest/nsgotest_test.go
    lines: 392-414
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/hoist.go
    lines: 434-439
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/nsgotest/image.go
    lines: 12-15
  - path: native/internal/webstudio/integration_darwin_test.go
    lines: 60-97
  - path: native/internal/webstudio/integration_darwin_test.go
    lines: 316-325
  - path: native/internal/webstudio/monitor_integration_windows_test.go
    lines: 56-73
  - path: native/internal/webstudio/studio_integration_windows_test.go
    lines: 77-170
  - path: native/Makefile
    lines: 2-27
  - path: desktop/scripts/build-go-studio.mjs
    lines: 57-102
  - path: desktop/scripts/package-go-studio.mjs
    lines: 6-67
  - path: native/BUILD.md
    lines: 20-40
  - path: native/media/spring/film.mp4
  - path: native/media/spring/poster.jpg
revision: 6468c2c1d8987a74447461f950b674534497acfe
---

# 本地节日开屏的入口、资源和隔离验收

建议保留一个原生播放器。主窗口第一次成功挂载时读取一次本地日历，选择一组影片、片尾静帧和可访问标题。普通日期在读取媒体或写入次数之前直接返回。用户已确认每年圣诞两天合计前三次冷启动展示，元旦独立前三次，见 `prd.md:15-17,31-33` 和 `design.md:5-9`。

## 已核实的行为

- macOS 和 Windows 都进入 `Window.Root`。开发模式仅挂载编辑器。正式版将开屏与编辑器放在同一个主窗口的两个独立作用域内。编辑器挂载成功才会创建 `splashOpen`，模态层开启后底层工作区在辅助功能树中隐藏。保留两套外观共用的入口，媒体继续放在两个 WebView 根目录之外。见 `native/main_desktop.go:23-37`、`native/internal/webstudio/window.go:59-106`、`chrome.go:97-106` 和 `.specrune/spec/frontend/index.md:89-107`。
- `spring.go:15-68` 的 `didSpring` 限制同一窗口只判断一次。旧逻辑在检查媒体前，向用户配置目录的 `app.workflowlite.studio/spring/` 排他创建空文件 `1`、`2`、`3`。只要 `3` 已存在就跳过。该目录与 `ui/` 同级的随包 `spring/` 是两个位置，见 `paths.go:19-44`。原来即使两份媒体缺失也会占一次。
- `spring.go:70-180,253-267` 拦截工作区菜单、普通按键和点击。进入时立即暂停并静音，等待 `studio_chrome`，星环还等待读取器，最多等一秒，再做 560 毫秒转场。减弱动效会直接完成。原生模态标题固定为「小砚贺岁 · 一笔生春」，按钮另有「按任意键或点击进入」提示。见 `window.go:186-198`、`spring_scene.go:13-16,44-98`。
- `spring.go:182-252` 只在首次可见时启播。影片下方提前加载末帧。首帧等待 3 秒、总计 12 秒，均从挂载视频开始计时。解码失败、音频中断、后台或最小化会停播并尽量留静帧。若仅有影片，正常结束时不会强制移除视频，若播放失败且无可用静帧则关闭。托盘和系统重开会聚焦原窗口，退出先关闭开屏再处理保存。见 `tray.go:37-54,96-101`、`quit.go:20-51`。
- `spring_scene.go:20-41,55-77` 为 16∶9 影片和静帧共用布局，极端窗口比例可裁去两边或上下边缘。建议人物、祝词居中，关键内容保留在中间 83% 宽、92% 高的范围内，并避开底部入场提示。当前 `native/media/spring/film.mp4` 经 ffprobe 检查为 1920×1080、60 帧每秒，H.264 和 AAC 均长 8 秒。新片若接近或超过 12 秒，须同步评估停播超时并测试尾段。

## 建议的最小改动

1. 在 `springSplash` 原有挂载保护之后保留单窗口标志。调用纯日期选择函数，传入 `cx.WallTime()`，直接使用该时间所在时区的年月日。每年 12 月 25、26 日返回圣诞组，1 月 1 日返回元旦组，其余返回空。无需午夜计时器。保留 `cx.Now()` 计算现有转场时限。仓库已有相同的日历时间及测试注入方式，见 `native/internal/launcher/lunar_dial.go:14-24`、`lunar_dial_test.go:44-51`。本地依赖 NSGo v0.7.0 的 `core/clock.go:187-197` 明确区分这两类时间。
2. 给每组资源绑定固定目录和模态标题。示例为 `holidays/christmas/` 与 `holidays/new-year/`，各含 `film.mp4` 与 `poster.jpg`。用同一组生成两条路径和标题，元旦使用「恭贺新年」。保留按键提示。只检查所选组内的常规非空文件，缺片可用本组静帧，减弱动效且无静帧或媒体全缺则直接进入，避免串到另一组。
3. 先检查日期和媒体可用性，随后按本地年份和节日名称认领名额，例如用户数据目录下的 `holidays/2026/christmas/{1,2,3}` 与 `holidays/2027/new-year/{1,2,3}`。保留旧记录原样。日期不入目录名，确保圣诞两日共用。利用原有排他创建保证每组仅三次，第四次或目录不可写时直接进入。保留同一窗口的防重逻辑，开屏期间跨午夜仍沿用首次选择。
4. `desktop/scripts/build-go-studio.mjs:72-77` 目前只复制旧片和静帧。改为明确列出两组四个文件，重建生成目录时清理旧的 `native/.studio/spring/` 和过期的节日生成物。只清理构建产物，保留用户配置。打包脚本 `desktop/scripts/package-go-studio.mjs:37-65` 递归复制整个 `.studio`，跨架构仅特殊处理两个宿主目录，重新打包时要检查有无残留。更新 `native/BUILD.md:34-40` 的旧三次规则和路径。

## 隔离验收

- 在 `native/` 运行 `go test -count=1 -run '^Test(Spring|Tray)' ./internal/webstudio` 已通过。此次使用无界面测试，未启动正式应用、播放音频或读写个人次数。它验证了现有行为，新日期分支仍须补测。
- 复用 `spring_test.go:26-57` 的 `t.TempDir()`，在临时根中建立两套假媒体和独立 `paths.data`，通过 `nsgotest.WallTime(t)` 显式注入每个日期。NSGo 默认测试时间恰为 2026 年 1 月 1 日 UTC，见 `nsgotest/nsgotest_test.go:392-414`。覆盖 12 月 24、25、26、27、31 日和下一年 1 月 1、2 日，另测同一瞬间在两个时区跨午夜、下一年度、跨午夜托盘恢复与重新冷启动。普通日断言界面直接可用且没有新记录。
- 在临时数据目录预放旧的 `spring/1` 至 `spring/3`，验证两节日仍可显示且旧文件不变。扩展 `spring_test.go:59-107`，让 12 月 25 日两次和 26 日一次共用上限，26 日再启动直接进入。随后验证元旦前三次展示、第四次跳过，次年同一节日可重新展示。并发断言对每个年份及节日独立生效。检查 `Video.Source`、`Image.Source.URI`、模态的 `Props.Label` 和按键提示。NSGo 会把模态标题映射到视图属性，见 `core/hoist.go:434-439`、`nsgotest/image.go:12-15`。
- 复用 `spring_test.go:109-388` 的经典、早进星环、键盘、点击、末帧、减弱动效、超时、解码失败、音频路由丢失和退出场景。补测选中组完全缺失而另一组完整、仅影片、静帧解码失败，以及通过 `tray_test.go:44-53,75-109` 的「显示主窗口」和系统重开两条路径恢复。断言播放器不重建、次数不变，进入后仍是同一个编辑器。
- 通过 `native/Makefile:17-27` 或 `desktop/scripts/package-go-studio.mjs:11-42` 生成对应架构产物。对照源文件逐项核验 macOS 的 `SpecRune.app/Contents/Resources/workflow/` 与 Windows 的 `resources/` 中四份媒体的长度和摘要，确认无旧片混入，另检查片尾与海报一致。当前本机已有的 macOS arm64、Windows x64 和 arm64 包中，旧片与旧海报的 SHA-256 分别和源码目录及暂存目录一致。此次未重打包，不能据此判定新片通过验收。
- 独立媒体预览可直接打开交付的影片。若需要真实窗口验收，沿用独立测试账户或现有隔离子进程模式。macOS 见 `integration_darwin_test.go:60-97,316-325`，Windows 见 `monitor_integration_windows_test.go:56-73`、`studio_integration_windows_test.go:77-98,119-170`。这些现有集成测试直接挂载编辑器，缺少正式版的开屏同级节点，单靠其通过无法证明实际播放和声画同步。

## 工作树边界

证据卡记录调研时的仓库 HEAD，以上行号对应当时工作树。通过 `git diff` 与 `git status` 确认 `spring.go` 与 HEAD 一致。工作树的 `spring_scene.go:44-48,102-110` 已使用共享 Windows 字体和光效，`spring_test.go:40-55,368-388` 已接入实际托盘绑定及保存回执助手。`tray.go`、`tray_test.go` 与 Windows 集成文件尚未跟踪。`main_desktop.go:23-37`、`window.go:59-89`、`quit.go:20-33` 及两个构建脚本已有未提交的多窗口、焦点及跨平台宿主改动。实施时以这些版本为基础，避免整文件回退。
