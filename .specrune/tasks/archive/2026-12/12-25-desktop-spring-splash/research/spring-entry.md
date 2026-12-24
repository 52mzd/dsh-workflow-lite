---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 83-107
  - path: native/main_desktop.go
    lines: 23-38
  - path: native/go.mod
    lines: 5-11
  - path: native/internal/webstudio/window.go
    lines: 56-123
  - path: native/internal/webstudio/window.go
    lines: 164-212
  - path: native/internal/webstudio/chrome.go
    lines: 34-102
  - path: native/internal/webstudio/chrome.go
    lines: 327-336
  - path: native/internal/webstudio/ring_shell.go
    lines: 11-65
  - path: native/internal/webstudio/eclipse.go
    lines: 11-61
  - path: native/internal/webstudio/launcher.go
    lines: 81-109
  - path: native/internal/webstudio/monitor_page.go
    lines: 34-69
  - path: native/internal/webstudio/tray.go
    lines: 22-101
  - path: native/internal/webstudio/quit.go
    lines: 20-77
  - path: native/internal/webstudio/search.go
    lines: 50-71
  - path: native/internal/webstudio/projects.go
    lines: 195-219
  - path: native/internal/webstudio/paths.go
    lines: 17-41
  - path: native/internal/projects/store.go
    lines: 101-139
  - path: native/internal/projects/fs_windows.go
    lines: 15-17
  - path: native/internal/projects/fs_unix.go
    lines: 13-15
  - path: desktop/scripts/build-go-studio.mjs
    lines: 12-70
  - path: desktop/scripts/package-go-studio.mjs
    lines: 16-53
  - path: desktop/go.html
    lines: 1-13
  - path: desktop/nsgo/web/assets.go
    lines: 13-80
  - path: desktop/src/shell.ts
    lines: 14-85
  - path: desktop/src/close.ts
    lines: 8-64
  - path: desktop/src/workflow/GoStudio.tsx
    lines: 80-162
  - path: desktop/src/workflow/GoStudio.tsx
    lines: 675-764
  - path: desktop/src/workflow/ring/preference.ts
    lines: 1-16
  - path: native/internal/webstudio/eclipse_test.go
    lines: 15-110
  - path: native/internal/webstudio/search_test.go
    lines: 15-50
  - path: native/internal/webstudio/tray_test.go
    lines: 55-110
  - path: native/internal/webstudio/tray_test.go
    lines: 159-191
  - path: native/internal/webstudio/integration_darwin_test.go
    lines: 52-98
  - path: native/internal/webstudio/integration_darwin_test.go
    lines: 138-179
  - path: native/internal/webstudio/integration_darwin_test.go
    lines: 304-325
  - path: native/internal/webstudio/monitor_integration_windows_test.go
    lines: 23-76
  - path: native/internal/webstudio/studio_integration_windows_test.go
    lines: 77-172
  - path: native/internal/webstudio/studio_integration_test.go
    lines: 73-124
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/app.go#L5-L23
    lines: 5-23
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/platform/macos/macos.go#L824-L848
    lines: 824-848
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/internal/platform/windows/windows.go#L835-L856
    lines: 835-856
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/element.go#L117-L129
    lines: 117-129
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/video.go#L12-L94
    lines: 12-94
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/commit.go#L1503-L1507
    lines: 1503-1507
  - path: https://github.com/nsgo-dev/nsgo/blob/79fd848b9186e02fed5d485c0dfa1da4a83e7ee4/core/access.go#L439-L515
    lines: 439-515
revision: ed388411c02b8e0b2ad86fc16fae5bd1fcee7143
---

# 贺岁开屏的入口与计数边界

本次按工作树现状核对。部分引用文件有未提交变更或尚未跟踪，行号对应调研时的工作树。NSGo 证据来自本地 Go 模块缓存 v0.7.0，链接按模块元数据中的提交号固定。未启动应用，实际解码、声音和合成效果尚需实机验证。

## 已核实的调用路径

- 主程序创建一个 `webstudio.Window`。Windows 通过 `SetMainView`，其余桌面直接把 `app.Root` 交给 `nsgo.Run`。发行脚本指定应用 ID 为 `app.workflowlite.studio`。NSGo 在 macOS、Windows 上都先尝试单实例交接，已有实例时可在创建新主窗口前返回。见 `native/main_desktop.go:23-38`、`desktop/scripts/package-go-studio.mjs:16-32`、NSGo `macos.go:824-848` 与 `windows.go:835-856`。
- `Window.Root` 找资源并准备独立监控窗口，然后在编辑器子作用域中 `mount`，成功后启动监控、绑定托盘并返回 `shell`。编辑器使用受限的 `workflow://localhost/index.html`，监控有自己的资源根、窗口及消息边界。见 `window.go:56-123`、`launcher.go:81-109`、`monitor_page.go:34-69`。
- 实际工作区是原生窗口内的网页。原生 `studioShell` 用同一 `core.NewHolder` 保存编辑器 WebView，将其放入经典的侧栏外壳或星环的标题栏下。侧栏、工具栏、搜索框和既有的全窗切换动画都由 NSGo 管理。见 `chrome.go:46-101`、`ring_shell.go:11-65` 和 `eclipse.go:11-59`。两套入口须同步并跟随系统外观，监控保持独立，见 `.specrune/spec/frontend/index.md:83-107`。
- Vite 将 `desktop/go.html` 构建为工作台 `ui/index.html`，监控另行构建。React `App` 从本地偏好恢复星环，按可见性每 1.2 秒轮询 `studio_state`，收到状态后渲染按项目路径重挂的 `Workspace` 和按需加载的 `RingHome`。原生初始外壳为经典，收到 `studio_chrome` 后才获知恢复的模式。见 `desktop/scripts/build-go-studio.mjs:12-70`、`desktop/go.html:11`、`GoStudio.tsx:80-152,699-764`、`ring/preference.ts:1-16` 和 `window.go:179-212`。网页桥仅接受完整入口地址相等，重载还会生成新的页面请求前缀，见 `desktop/src/shell.ts:14-16,77-81`。
- 主窗口关闭通常只是隐藏。托盘和 Dock 重开调用 `Focus`，切项目更新 `w.ws`。见 `tray.go:37-55,96-101` 和 `projects.go:195-219`。原生菜单可以直接搜索和折叠侧栏，也可通过 `w.send` 派发动作。退出沿 `desktop.OnQuitRequest`、`workflow-close` 和 `workflow_close_result` 保存，见 `chrome.go:34-65,327-336`、`search.go:50-70`、`quit.go:20-77`、`desktop/src/close.ts:8-64`。

## 据此建议

1. 在正式桌面主窗口进入 `Root` 且 `mount` 成功后，按该 `Window` 生命周期只判定一次。提前到 `nsgo.Run` 之前会把单实例交接也算入。不要从托盘、页面消息、重载、轮询、切项目或监控触发。NSGo `core/app.go:5-23` 将普通开发构建标为 `Development`，可跳过开发预览并让专项测试显式注入隔离目录。
2. 计数可以放在 `paths.go:19-39` 已有的用户数据目录 `p.data`，与项目、版本和外观解耦。可参考 `internal/projects/store.go:101-139`、`fs_unix.go:13-15`、`fs_windows.go:15-17` 的独立锁文件和同目录临时替换，或用三个固定序号的独占创建标记。先成功占用再允许展示，崩溃后已占用序号继续有效。写入失败或配额已满直接进工作区，避免载入影片。此处属于设计建议，既有代码未实现开屏计数。
3. 可在编辑器外层放置原生整窗遮罩，让同一 WebView 在下方准备目标界面。首次 `studio_chrome` 只确认外壳模式，星环还要等到首帧或可用降级，等待必须有上限。NSGo `core/video.go:12-94` 支持本地影片、首帧、结束、暂停与错误回调。若用绝对文件路径，应将播放层放在根作用域下与受限编辑器平级。编辑器的 `web.LocalAccess` 未授予文件读取，NSGo 对有效 `asset:` 资源另有放行规则。见 `desktop/nsgo/web/assets.go:69-80`、NSGo `core/commit.go:1503-1507`、`core/access.go:439-515`。网页播放器还会受现有 CSP 的 `default-src 'none'` 和缺失的 `media-src` 约束，单靠网页也覆盖不到原生侧栏。
4. 将焦点交给可聚焦的原生遮罩。NSGo `core/element.go:117-129` 说明 `OnKeyDown` 仅在当前视图自身有焦点时收到按键，包含单独的修饰键，返回 true 可优先消费按键。保留系统退出组合键，避免单按修饰键提前解除拦截。淡出期间继续拦截重复按键和点击，并保护原生菜单、搜索和侧栏回调。保持网页退出监听有效。播放结束后保留静态贺图，进入时先停声再移除遮罩。

## 验证入口

- `eclipse_test.go:15-110` 已用手动帧检查整窗覆盖、慢提交、缩放和 WebView 身份。可结合 `search_test.go:15-50`、`tray_test.go:55-110,159-191` 验证入场按键、搜索、隐藏唤回以及退出保存。
- macOS 的 `TestWKWebViewStudio` 与 Windows 的 `TestWebView2Studio` 直接调 `w.mount`、`w.shell`，采用独立目录。Windows 的 `--check-studio`、`--check-orbit` 属于测试程序。见 `integration_darwin_test.go:52-98,138-179,304-325`、`monitor_integration_windows_test.go:23-76`、`studio_integration_windows_test.go:77-172`。现有公共脚本在 `studio_integration_test.go:73-124` 验证真实星环首帧。应另设专项场景让四次独立启动共享一个临时用户目录，同时检查重载、并发和错误回退。
