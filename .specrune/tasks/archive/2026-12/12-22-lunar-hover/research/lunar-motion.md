---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 83-115
  - path: native/internal/launcher/ring_hover.go
    lines: 11-74
  - path: native/internal/launcher/menu.go
    lines: 12-68
  - path: native/internal/launcher/view.go
    lines: 46-95
  - path: native/internal/launcher/placement.go
    lines: 212-280
  - path: native/internal/launcher/arc_desktop.go
    lines: 53-121
  - path: native/internal/launcher/arc_desktop.go
    lines: 185-237
  - path: native/internal/launcher/observatory_projects.go
    lines: 15-57
  - path: native/internal/launcher/orbit_scene.go
    lines: 150-255
  - path: native/internal/launcher/arc_desktop_test.go
    lines: 234-311
  - path: native/internal/webstudio/launcher.go
    lines: 84-106
  - path: desktop/src/workflow/ring/scene/desktopOrbit.js
    lines: 87-112
  - path: desktop/src/workflow/ring/scene/desktopOrbit.js
    lines: 164-168
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 2111-2118
  - path: https://github.com/nsgo-dev/nsgo/blob/v0.7.0/internal/platform/macos/windowpointer.go#L96-L137
  - path: https://github.com/nsgo-dev/nsgo/blob/v0.7.0/internal/platform/macos/macos.go#L4199-L4250
  - path: https://github.com/nsgo-dev/nsgo/blob/v0.7.0/desktop/desktop.go#L236-L242
  - path: prototype/Ring Desktop/main.js
    lines: 197-225
revision: dbfc4ce
---

# 月相悬停与缩放

## 已核实

- 月相仍有进出事件。ring_hover.go:39–69 仅让普通浮窗遵守手动展开，桌面皮肤在指针进入 215 ms 后请求 peek，离开后用 560 ms 收起。按下会取消计时，点击固定。
- menu.go:40–66 从目标页改变开始展开 240 ms。placement.go:212–280 随 shown 扩窗，arc_desktop.go:53–59 在窗口真的够大时才用 stage 替换月相。此后才会创建轨道网页，orbit_scene.go:150–213 先等 ready 后送场景，又等首个合规 projection 才取消 8 秒降级计时。这些等待不影响旧缩放时钟。因此只要工作区调整与首次绘制合计慢于 240 ms，星环出现时已经到终点。orbit.js:2115 报投影后才调用绘制。
- 原型 Ring Desktop/main.js:197–225 将月相原位、当前帧、目标星环及操作区共同作为保活依据。observatory_projects.go:49–56 仅当中心距离超过预览半径加 30 时保留原位按钮，且该按钮仅 44×44，月相入口 64×64。若中心距离等于半径加 15，原位既没有按钮也不在预览圆内。
- 监控窗口使用 WindowPointerPainted。NSGo 的 macOS windowpointer.go:105–126 重判鼠标穿透，macos.go:4209–4249 另处理命中变化时的进出。现有 TestMoonHoverModesAndDirectEscape 始终在 1440×850 下直接创建 Content，未注入轨道网页，无法发现先扩窗再等 WebGL 的问题。

## 推断与建议

静止鼠标被挪出可见目标后，若原位离开事件未被新目标进入抵消，临时预览可能提前收起。源码能证明命中缺口，没有实机事件轨迹证明用户触发了具体哪个时序。

建议将可见缩放起点绑定到窗口和首帧就绪，等待期间保留原位月相。若首投影早于绘制导致跳变，可延至下一次浏览器动画帧交接。预览期间维持原位保活，必要时在即将收回时用 CursorPoint 和真实窗口原点复核，避免在全屏根视图监听。验证慢扩窗、慢首帧、等待时移出、固定、取消、减少动态效果和失败降级，保持穿透。
