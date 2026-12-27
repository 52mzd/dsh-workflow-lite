---
status: VERIFIED
sources:
  - path: native/go.mod
    lines: 10-10
  - path: .specrune/spec/frontend/index.md
    lines: 83-109
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 3-8
  - path: native/internal/webstudio/launcher.go
    lines: 89-107
  - path: native/internal/webstudio/window.go
    lines: 68-103
  - path: native/internal/launcher/observatory_workspace.go
    lines: 15-56
  - path: native/internal/launcher/stellar_scene_desktop.go
    lines: 13-87
  - path: native/internal/launcher/stellar_scene_desktop.go
    lines: 138-177
  - path: native/internal/launcher/stellar_scene_desktop_test.go
    lines: 79-107
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 1174-1199
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 2097-2098
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 2189-2340
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/platform/apple/web.go#L588-L605
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/driver/services.go#L588-L621
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/driver/events.go#L651-L692
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/platform/macos/hit.go#L98-L143
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/platform/macos/windowpointer.go#L96-L138
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/webscheme.go#L10-L23
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/webview.go#L21-L104
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/webview.go#L507-L571
revision: f291f76164d74feac621f1b922877850ea9ea30c
---

# 透明桌面星环的 WebView 合成与命中

## 源码结论

- 当前监控窗口已经启用透明、无阴影和按绘制区域接收鼠标，见 native/internal/webstudio/launcher.go:89–107。遮挡桌面的直接来源是 native/internal/launcher/observatory_workspace.go:15–56 中的全屏渐变、星空和地平线。原工作台的 desktop/src/workflow/ring/scene/orbit.js:1174–1199 也使用不透明清屏、背景星空和辉光后处理。
- 项目依赖 NSGo v0.7.0。其 macOS 实现创建 WKWebView 时已设 drawsBackground 为 false，见 internal/platform/apple/web.go:588–605。透明网页能够露出原生底层。上述版本的本地 Go 模块来源提交为 79fd848b9186e02fed5d485c0dfa1da4a83e7ee4。
- 鼠标命中独立于视觉透明度。internal/platform/macos/hit.go:98–143 仅对图片、视频做透明度命中，internal/driver/services.go:588–621 将 WebView 与带指针事件的容器视作可命中。internal/driver/events.go:671–691 的 PointerEventsNone 会跳过整棵子树。internal/platform/macos/windowpointer.go:96–138 通过命中视图及祖先决定窗口是否忽略鼠标，按下按键期间保持原选择。仅给网页加圆形裁切仍会挡住矩形四角。
- core/webscheme.go:10–23 规定自定义协议按作用域生效，另一窗口不能沿用主窗的注册。core/webview.go:21–104、507–571 提供限定来源的双向消息，以及可发送点击、拖动、滚轮的 SendInput。后者会先取得键盘焦点。

## 建议方案

1. 在现有监控窗口的星环局部嵌入一个透明 core.WebView，外层设 PointerEventsNone。保留 native/internal/launcher/stellar_scene_desktop.go:13–87、138–177 的 17 条原生圆内交互带、倾斜变换和原生控制按钮。外层根节点不监听悬停。暂不引入第二个原生窗口。
2. 监控页面复用 orbit.js 的场景构造和相机。单独启用透明渲染选项，页面、容器和画布无背景，WebGL 使用 alpha 通道与透明清屏，跳过背景星空。先用 orbit.js:2097–2098 的直接绘制路径验证透明，再检查辉光合成后的透明度。局部圆边可用 CSS 裁切或羽化，倾斜及缩放时留出标注空间。视觉裁切和命中范围要分别验证。
3. 在监控窗口 child 作用域内注册受限的本地资源和访问策略，参照 native/internal/webstudio/window.go:68–76、96–103。独立限定允许的消息，不暴露主窗口通用命令。Go 只发送当前授权的投影与选择状态，网页仅回传合法项目或步骤标识。临时会话继续遵守 .specrune/spec/backend/desktop-sessions.md:3–8。
4. 用 Ref.PostMessage 转发交互带相对星环的坐标、手势和离开事件，页面复用 orbit.js:2189–2340 的三维投影、扇区拾取和相机逻辑。保持 WebView 及相机跨数据刷新存活，加载失败或 WebGL 不可用时回退现有原生场景。若需受信任鼠标事件，可按能力使用 SendInput，避免仅为悬停就抢占焦点。

## 待验收

本次只读源码核查，未操作系统界面。建议扩展 native/internal/launcher/stellar_scene_desktop_test.go:79–107 的圆内覆盖和外部透传测试，补充斜视、缩放及投影选择。真机将浅色、深色窗口先后放在监控下方，核对圆外像素和矩形四角可点击、选字、滚动，环内拖动跨边界后松开能结束，悬停不抢焦点。确认三种模式切换、刷新时相机稳定、Esc 收回和 WebGL 失败降级。模拟器无法证明 WKWebView 实际合成与跨应用穿透。
