---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 131-145
  - path: native/internal/webstudio/launcher.go
    lines: 90-136,348-406
  - path: native/internal/webstudio/launcher_actions.go
    lines: 24-59,74-85
  - path: native/internal/launcher/arc_desktop.go
    lines: 13-24,40-83
  - path: native/internal/launcher/view.go
    lines: 17-24,73-118,315-325,385-404
  - path: native/internal/launcher/placement.go
    lines: 22-32,100-117,164-182,238-246,274-335
  - path: native/internal/launcher/gesture.go
    lines: 17-84
  - path: native/internal/launcher/menu.go
    lines: 19-88
  - path: native/internal/launcher/ring_hover.go
    lines: 74-164
  - path: native/internal/launcher/view_panel.go
    lines: 82-82,418-424
  - path: native/internal/launcher/ring_interaction_test.go
    lines: 13-69
  - path: native/internal/launcher/view_test.go
    lines: 20-64,103-106
  - path: native/internal/launcher/gesture_test.go
    lines: 33-170
  - path: native/internal/launcher/placement_test.go
    lines: 226-239,305-334
  - path: native/internal/webstudio/launcher_test.go
    lines: 178-241
revision: 531cdc235dd758c714506611cbb12b7a130b30b0
---

## 窗口与定位

- webstudio/launcher.go:95–136 用 compact、偏好外观、MonitorSize 与 InitialFrame 创建隐藏的透明窗口。显示时仅绘制区域接收指针，隐藏时关闭输入。侧栏恢复普通监控直接进入 list 并前置，再按收起（348–406）。主机只允许全桌面使用 peek，原版支持 list、compact（launcher_actions.go:24–31）。
- arc_desktop.go:13–24 只有全桌面收起取 64×64，其余使用 view.go:19–24 的 368×80 或 460×500。placement.go:238–246 同样按 MonitorSize 跟随实际显示页，只有全桌面可铺满。menu.go:19–88 收起动画结束后才将显示页切回 compact，减弱动效或隐藏直接切换。
- placement.go:30–32,103–117,164–169 的自动锚点距右 20、距上 36。所有 64×64 首帧在足够大的显示器上都会改用星环预览中心高度，展开普通列表没有此特例。由此推断，单改尺寸可能令静止指针偏离新顶栏。274–335 忽略过期尺寸，避免将窗口变大误存为用户移动。

## 悬停与拖动

- view.go:75–118 仅两种星环初始化 hoverMenu。ring_hover.go:87–164 让全桌面悬停进入 peek，其余进入 list。共享 ManualExpand 会禁止 list 自动展开，但 view_panel.go:418–424 与 launcher_actions.go:48–59 将开关限于弧光。移出仅收起临时预览，动作取消计时，隐藏清理。原版展开顶栏发送 compact，弧光发送 toggle-pin（view.go:315–325）。按规范 frontend/index.md:131–145，透明根不接收进出事件。
- arc_desktop.go:51–82 的月相已有待处理角标、文件投放、按下取消悬停、拖动和语义标签。点击目标为 peek。gesture.go:17–84 按屏幕坐标拖动，越过阈值不派发点击，释放后吸边保存。view.go:385–404 与 placement.go:172–182 为不可程序定位的平台保留原生拖动柄。

## 回归边界

ring_interaction_test.go:61–68 明确断言原版不响应悬停。view_test.go:20–64,103–106 与 gesture_test.go:33–170 依赖原版紧凑条的文字、按钮和尺寸。placement_test.go:238–239,305–334 断言弧光仍为紧凑条及异步回报不移动月相。webstudio/launcher_test.go:178–241 检查侧栏、顶栏、层级、隐藏和恢复，模拟窗口需显式 Resize。
