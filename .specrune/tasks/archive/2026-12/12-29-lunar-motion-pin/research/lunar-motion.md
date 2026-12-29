---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 83-89
  - path: .specrune/spec/frontend/index.md
    lines: 131-149
  - path: native/go.mod
    lines: 8-10
  - path: native/internal/webstudio/launcher.go
    lines: 101-119
  - path: native/internal/launcher/view.go
    lines: 17-134
  - path: native/internal/launcher/view.go
    lines: 179-185
  - path: native/internal/launcher/view.go
    lines: 232-259
  - path: native/internal/launcher/view.go
    lines: 292-442
  - path: native/internal/launcher/view_panel.go
    lines: 78-83
  - path: native/internal/launcher/lunar_dial.go
    lines: 14-68
  - path: native/internal/launcher/menu.go
    lines: 12-107
  - path: native/internal/launcher/menu_test.go
    lines: 13-95
  - path: native/internal/launcher/ring_hover.go
    lines: 12-43
  - path: native/internal/launcher/ring_hover.go
    lines: 77-198
  - path: native/internal/launcher/placement.go
    lines: 21-40
  - path: native/internal/launcher/placement.go
    lines: 103-167
  - path: native/internal/launcher/placement.go
    lines: 289-389
  - path: native/internal/launcher/gesture.go
    lines: 17-84
  - path: native/internal/launcher/gesture_test.go
    lines: 197-246
  - path: native/internal/launcher/placement_test.go
    lines: 336-369
  - path: native/internal/launcher/ring_interaction_test.go
    lines: 68-175
  - path: native/internal/webstudio/launcher_native_test.go
    lines: 13-51
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/style.go#L181-L183
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/driver/services.go#L588-L620
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/platform/macos/material.go#L288-L381
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/platform/macos/hit.go#L98-L143
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/platform/macos/windowpointer.go#L96-L138
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/desktop/desktop.go#L270-L271
revision: a1fd27e050c5c69af14798c793d6db9d5d9182f6
---

# 原版月相开合的起点与中断

证据来自仓库与本地 Go 模块缓存的 NSGo v0.7.0 源码。本次只读审查没有运行窗口或测试，未判断实际帧率、闪烁或手感。下文的文件名默认位于 `native/internal/launcher/`。

## 开合断点

- `view.go:108–134,331–442` 按 `shown` 二选一挂载原版月相或浮窗。展开时月相立即卸载，顶栏与添加按钮直接出现。收起时仍显示完整顶栏，直至进度归零才替换成月相。收起时禁用命中的范围仅覆盖顶栏下面的那一行。
- `menu.go:91–107` 和 `view.go:119,436–438` 只给面板与六枚右栏按钮设置了阶段动效。面板从偏移 (12, −8)、缩放 0.977 起步，按钮从 (4, −19)、0.79 起步。均未设置缩放原点，NSGo 默认绕各节点中心变换（`core/style.go:181–183`）。这段计算没有月相位置输入。

## 进度与交互

- `menu.go:29–89` 的开合时钟读取是否展开。非收起页面立即更新 `shown`，收起完成才写回 `compact`。反向从当前进度继续，时长是展开 240 ms 或收起 160 ms 乘剩余距离，各阶段对共享进度另作缓入缓出。减弱动效、隐藏窗口或已到终点时直接完成。460/390 ms 及就绪等待仅适用于全桌面预览。`menu_test.go:13–95` 检查了切页、刷新、半途反向和中途开启减弱动效。
- `view.go:292–301` 的二次点击能恢复正在收起的页面。`ring_hover.go:77–198` 中原版仅月相移入可触发 215 ms 展开计时，离开临时列表后等待 560 ms。仍在收起的浮窗移入只取消计时，不能触发原版重新展开。月相卸载可能漏发移出，收起后静止指针又可能收到单独的移入。`ring_interaction_test.go:68–175` 和 `../webstudio/launcher_native_test.go:13–51` 覆盖了这两种情况及 Esc。

## 原生玻璃与命中

- `view.go:179–185,232–259,303–328,343–347` 和 `view_panel.go:78–83` 将常规玻璃用于顶栏底板与面板，清透交互玻璃用于圆钮。Windows 另加底色。高对比度或基本效果下使用替代材质。NSGo 的 macOS 驱动在支持时创建 `NSGlassEffectView`，交互玻璃且开启裁剪时将子视图放进玻璃内容层，玻璃会裁掉越界内容（`material.go:288–381`）。
- `../webstudio/launcher.go:101–119` 令可见的透明窗口按绘制区域接收指针。NSGo `internal/driver/services.go:588–620` 先检查进出、按压、拖动等事件，再检查透明度。玻璃本身也计入绘制区域。macOS 根据变换后坐标及指针规则选取目标，沿祖先检查绘制状态，按住鼠标期间不切换穿透状态（`hit.go:98–143`、`windowpointer.go:96–138`）。因此只调低透明度不能保证穿透。仓库契约 `.specrune/spec/frontend/index.md:83–89,131–149` 明确禁止透明根容器接管悬停。

## 窗口坐标与拖动

- `view.go:31–36,63–66`、`lunar_dial.go:14–24` 和 `placement.go:21–40,103–167,289–366` 按 `shown` 确定原版窗口目标，月相 64×64，浮窗 460×500，受工作区限制。目标改变会取消吸附、清除拖动并请求整窗定位。移动和缩放回报可能分批到达，完整匹配前不把偏移记为拖动。`placement_test.go:336–369` 有迟到回报用例。
- 坐标推算依据 `gesture_test.go:197–246`。展开后月相中心在浮窗内的坐标为月相窗口左上角加 (32, 32) 再减浮窗左上角。默认靠右上且不受限时得到 (428, 32)。靠左、靠底或受限时坐标会变，测试按实际窗口计算，并验证该点仍可悬停、收起后锚点不变。
- `gesture.go:17–84` 按屏幕坐标拖动，阈值为 4 点，释放后保存锚点并吸附。NSGo `desktop/desktop.go:270–271` 说明普通 Wayland 顶层窗口由合成器定位。`lunar_dial.go:23–31` 在不能自行定位时只把右上星星交给原生拖动，保留月相点击。
