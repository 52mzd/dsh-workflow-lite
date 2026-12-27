---
status: VERIFIED
sources:
  - path: .specrune/tasks/12-22-transparent-orbit/design.md
    lines: 1-9
  - path: .specrune/spec/frontend/index.md
    lines: 83-109
  - path: native/internal/webstudio/launcher.go
    lines: 89-96
  - path: native/internal/launcher/stellar_scene_desktop.go
    lines: 172-191
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 1181-1207
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 2064-2136
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 2202-2269
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 2504-2590
  - path: desktop/src/workflow/ring/scene/desktopOrbit.css
    lines: 1-20
  - path: desktop/node_modules/three/examples/jsm/postprocessing/UnrealBloomPass.js
    lines: 353-408
  - path: "prototype/Ring Observatory/build.cjs"
    lines: 11-41
  - path: "prototype/Ring Desktop/build.cjs"
    lines: 8-37
  - path: "prototype/Ring Desktop/space.js"
    lines: 16-135
  - path: "prototype/Ring Desktop/monitor.css"
    lines: 145-147
  - path: "$GOMODCACHE/github.com/nsgo-dev/nsgo@v0.7.0/internal/driver/events.go"
    lines: 671-688
  - path: "$GOMODCACHE/github.com/nsgo-dev/nsgo@v0.7.0/internal/driver/pointer.go"
    lines: 41-47
  - path: "$GOMODCACHE/github.com/nsgo-dev/nsgo@v0.7.0/internal/driver/services.go"
    lines: 593-620
  - path: "$GOMODCACHE/github.com/nsgo-dev/nsgo@v0.7.0/internal/platform/macos/hit.go"
    lines: 94-143
  - path: "$GOMODCACHE/github.com/nsgo-dev/nsgo@v0.7.0/internal/platform/macos/windowpointer.go"
    lines: 96-138
  - path: "$GOMODCACHE/github.com/nsgo-dev/nsgo@v0.7.0/internal/platform/macos/windowpointer_native_test.go"
    lines: 100-138
revision: f291f76164d74feac621f1b922877850ea9ea30c
---

# 透明桌面星环的场景复用和输入边界

以下是源代码调查。工作区有并行开发，版本号标明调查时的基准，行号指当时工作区。未在本调查中执行原生窗口验收。

## 原型和共享场景

Ring Observatory/build.cjs:11–41 从工作台的 orbit.js 取源，给相机增加构图、投影、命中和限帧。Ring Desktop/build.cjs:8–37 继续调整坐标转换、轻微摆动、观察角度和分辨率，上限为 1.45 倍，最后拼装含虚拟壁纸的体验页。生产入口宜直接调用共享的 createOrbit，保留同一套神经团、光晕和 HUD，避免依赖原型生成脚本和虚拟桌面。工作台 orbit.js:1181–1207 已提供独立的桌面背景分支。

Ring Desktop/space.js:16–51、79–135 用同一相机映射命中点和投影。圆盘轮廓取 72 个半径 2.81 的投影点，标注锚点半径 2.61。项目和步骤映射到槽位后更新 AG、chanN、tape，再绘制环形标签和文字带。上一个执行事件与当前事件决定脉冲方向。建议用真实事件序号去重，保留回修及复审轮次，避免轮询重复播放。工作台 orbit.js:2202–2269 和 2564–2589 已包含屏幕投影、星团与环带命中和镜头接口。

建议本地入口只收一份带版本和槽位的显示快照，加局部坐标、相机、显隐事件。返回就绪、失败、版本与命中索引，让 Go 在同一快照内复核后执行选择。标签使用文本节点，用户消息、原始路径、项目写入和主窗 RPC 留在宿主。依据 design.md:3 与 orbit.js:2222–2231。可用 play(false) 暂停隐藏场景，销毁时触发 abort 释放观察器和 GPU 资源。限帧时按目标帧率计算降档阈值，见 orbit.js:2064–2136、2504–2562。

## 透明和指针穿透

原型采用不透明黑清屏和 screen 混合，另有局部深色盘底，见 Ring Desktop/build.cjs:20、monitor.css:145–147。UnrealBloomPass.js:353、404–408 的模糊链写入固定 alpha 并合成多级纹理，仅修改清屏透明度无法保证最终透明。建议在透明 WebView 内将画布裁到投影轮廓，首帧开始前保持不可见，星环外不画任何全屏图层。工作区已有 desktopOrbit.css:1–20 的起始裁剪。

macOS 上 NSGo v0.7.0 的 driver/events.go:671–678 明确让 PointerEventsNone 同时关闭自身和后代命中，driver/pointer.go:42–47 的变换也不会重开后代。macos/hit.go:107–142 仅在可达时查找子视图。反之，单独的 WebView 属于 driver/services.go:593–605 默认整框绘制的视图，透明 CSS 不足以关闭原生命中。建议设置独立的 PointerEventsNone 父层承载 WebView，让接收手势的 stellarBands 位于同级。全屏祖先不监听指针、不绘制衬底，见 frontend/index.md:87、109 及 stellar_scene_desktop.go:172–191。

建议以原生窗口下层的可点击控件实测圆盘矩形四角、倾斜后的圆盘外缘和面板间隙，再对照圆心、步骤标签与按钮。macos/windowpointer.go:96–138 在按键按住时保持旧结果，松开鼠标移动到测试点后再查 NSWindow.ignoresMouseEvents，空白应为真，控件应为假。对应原生测试见 windowpointer_native_test.go:100–138。
