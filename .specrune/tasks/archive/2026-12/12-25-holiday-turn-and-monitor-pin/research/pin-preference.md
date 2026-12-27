---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 83-99
  - path: .specrune/spec/frontend/index.md
    lines: 117-129
  - path: native/README.md
    lines: 21-36
  - path: native/internal/launcher/model.go
    lines: 39-103
  - path: native/internal/launcher/view.go
    lines: 48-95
  - path: native/internal/launcher/view.go
    lines: 315-325
  - path: native/internal/launcher/arc_desktop.go
    lines: 12-71
  - path: native/internal/launcher/arc_desktop.go
    lines: 114-152
  - path: native/internal/launcher/arc_desktop.go
    lines: 253-290
  - path: native/internal/launcher/peek_menu.go
    lines: 18-30
  - path: native/internal/launcher/peek_menu.go
    lines: 97-133
  - path: native/internal/launcher/ring_hover.go
    lines: 11-93
  - path: native/internal/launcher/orbit_gesture.go
    lines: 77-95
  - path: native/internal/launcher/menu.go
    lines: 12-89
  - path: native/internal/launcher/placement.go
    lines: 13-67
  - path: native/internal/launcher/placement.go
    lines: 181-201
  - path: native/internal/webstudio/window.go
    lines: 59-89
  - path: native/internal/webstudio/launcher.go
    lines: 44-133
  - path: native/internal/webstudio/launcher.go
    lines: 160-206
  - path: native/internal/webstudio/launcher.go
    lines: 335-377
  - path: native/internal/webstudio/launcher_actions.go
    lines: 19-86
  - path: native/internal/webstudio/launcher_actions.go
    lines: 174-183
  - path: native/internal/webstudio/tray.go
    lines: 37-95
  - path: native/internal/launcher/ring_interaction_test.go
    lines: 13-69
  - path: native/internal/launcher/arc_desktop_test.go
    lines: 286-363
  - path: native/internal/launcher/lunar_transition_test.go
    lines: 22-137
  - path: native/internal/launcher/orbit_gesture_test.go
    lines: 199-223
  - path: native/internal/webstudio/launcher_test.go
    lines: 26-158
  - path: native/internal/webstudio/launcher_test.go
    lines: 161-238
  - path: native/internal/webstudio/launcher_warm_test.go
    lines: 33-74
  - path: native/internal/webstudio/tray_test.go
    lines: 20-144
  - path: native/internal/webstudio/monitor_page_test.go
    lines: 18-117
  - path: native/internal/webstudio/tray_native_test.go
    lines: 15-60
  - path: native/internal/webstudio/launcher_integration_darwin_test.go
    lines: 18-88
  - path: native/internal/webstudio/monitor_integration_windows_test.go
    lines: 40-78
revision: c99c85990b696c8cde3c37fbeb13580cf9bb1c6c
---

# 全桌面星环预览的固定状态

调查以派发时工作树为准，含已有的未提交改动和新增文件。下文源码路径相对 `native/internal/`。未读取个人配置。

## 已核实的根因

图钉状态和移出收起分属两处。图标、读屏标签跟随视图里的 `observatory.pinned`，初始为假，显示页离开 `peek` 后清零。移出是否安排收起则看 `hoverMenu.peek`。预览图钉只改这两处内存值，未发送保存命令。见 `launcher/arc_desktop.go:41–58`、`launcher/peek_menu.go:26–30,103–122`、`launcher/ring_hover.go:58–93`。

| 进入方式 | 实际行为 | 证据 |
| --- | --- | --- |
| 悬停月相 | 停留 215 毫秒后允许临时预览，移出 560 毫秒后请求收起，期间再次进入会取消计时 | `launcher/ring_hover.go:11–75` |
| 点击月相 | 普通动作包装器先清掉移出标记，按钮随后强制固定 | `launcher/view.go:75–83`、`launcher/ring_hover.go:78–93`、`launcher/arc_desktop.go:57–70` |
| 等待首帧时点击月相 | `lunar-hold` 以「固定预览」调用 `pinPreview` | `launcher/arc_desktop.go:270–289`、`launcher/peek_menu.go:26–30` |
| 双击从回溯退回中等星环 | 请求 `peek` 后再次调用 `pinPreview` | `launcher/orbit_gesture.go:85–91` |
| 点击「取消固定」 | 图钉变为未固定，恢复下次移出收起。再次点击月相仍走强制固定路径 | `launcher/peek_menu.go:103–122`、`launcher/arc_desktop.go:57–58` |

由此可推知，只删月相点击时的强制赋值仍会留下移出不收起的路径。仅让图标读取偏好也无法保证收起行为与图标一致。

## 三种外观与窗口生命周期

- 「原版」默认选中，没有星环悬停包装。「弧光 · 星环」以及全桌面能力不足时的回退使用 `list`、`ManualExpand` 和标题栏 `toggle-pin`。全桌面的 `compact` 是 64 点月相，`peek` 是直径最多 328 点的中等星环，进入其他展开页时使用回溯尺寸。见 `native/README.md:23–33`、`launcher/model.go:39–92`、`launcher/view.go:75–95,315–325`、`launcher/arc_desktop.go:12–24,114–152`。
- `prepareLauncher` 读 `studio.launcher`，以隐藏的 `compact` 创建子窗，随后在子窗里确认 `CanDesktop`。`startLauncher` 仅在未保存隐藏时显示。当前 `launcherPrefs` 和 `launcher.State` 均无预览固定字段。外观字段单独解析，旧 `arc` 映射到浮窗。其他字段若导致整包反序列化报错，会返回空偏好。保存使用 `l.save`，失败时设置提醒。见 `webstudio/window.go:71–81`、`webstudio/launcher.go:44–133,160–166,199–206`、`launcher/model.go:56–70`。
- 关闭监控窗口走 `hide`，星环先收起，再保存隐藏、隐藏窗口。托盘显示时只清隐藏并聚焦。托盘丢失时还有临时显示收起窗口的兜底。工作台侧栏另走 `showLauncher`，主动展开为 `list` 并切到悬浮层。窗口层级 `Desktop`、对话预览 `LivePreview`、浮窗手动展开 `ManualExpand` 都有自己的含义。见 `webstudio/tray.go:37–67,77–95`、`webstudio/launcher_actions.go:26–51,79–86,174–183`、`webstudio/launcher.go:335–377`、`launcher/placement.go:181–201`。
- 请求页和动画中的显示页有时间差。初始展开时进度是 1，从收起状态展开才等待首个有效投影或原生降级。关闭后显示页延迟切回月相。预览工具在进度超过 0.2 才挂载。见 `launcher/menu.go:19–88`、`launcher/arc_desktop.go:253–289` 和 `.specrune/spec/frontend/index.md:117–129`。

## 可验证的兼容边界

以下是由现有接口推得的验证点，当前版本尚未提供跨启动图钉偏好。

1. 旧数据缺少新字段，以及新字段类型错误时，均能核对原有项目、监控范围、隐藏、层级和外观是否保留。现成入口是 `webstudio/launcher_test.go:26–45` 和 `webstudio/launcher.go:57–78`。
2. 用 `webstudio/monitor_page_test.go:48–113` 的子窗口按月相、调整模拟窗口尺寸、回送有效投影，再核对图钉标签、移出结果和存储值。冷加载时点击月相有旧测试明确要求保持展开，见 `launcher/lunar_transition_test.go:100–111`。它与「仅主动钉住才持久化」应分开判定。现有模拟动作将任意命令当页面，见 `launcher/arc_desktop_test.go:292–304` 和 `launcher/lunar_transition_test.go:25–29`。
3. `webstudio/tray_test.go:20–47,55–109` 可在模拟 macOS 和 Windows 中通过真实菜单回调隐藏、恢复。读取保存后的字符串，给全新 `nsgotest.Storage` 和新窗口重走启动链可区分窗口内记忆和重启恢复。入口见 `webstudio/launcher_warm_test.go:33–74`。固定、取消固定两种状态均需核对，另检查显式收起、切换外观和小屏回退，不改变独立的层级或用户隐藏选择。

## 验证范围

在隔离用户目录下用 `go test -mod=readonly -count=1` 运行现有 11 个基线用例，通过 11 个。五个视图用例覆盖月相悬停和 Escape、首帧、冷加载、双击、浮窗悬停。六个宿主用例覆盖旧设置、切换外观、能力回退、侧栏、两平台模拟托盘与托盘丢失。现有双击断言仅检查导航事件，托盘夹具使用原版外观。见 `launcher/orbit_gesture_test.go:199–223`、`webstudio/tray_test.go:20–41`。本轮未验证修复后的行为或启动实际交付包。

原生宿主另有 `TestTrayNative`、`TestWKWebViewLauncher` 和 `TestWebView2Orbit`，分别覆盖原生托盘、macOS 监控恢复、Windows 星环投影与透明度。三者现有断言均不能单独证明图钉偏好跨进程恢复。见 `webstudio/tray_native_test.go:15–60`、`webstudio/launcher_integration_darwin_test.go:18–88`、`webstudio/monitor_integration_windows_test.go:40–78`。
