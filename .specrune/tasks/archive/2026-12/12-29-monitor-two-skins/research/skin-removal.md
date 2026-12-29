---
status: VERIFIED
sources:
  - {path: .specrune/spec/frontend/index.md, lines: 83-115}
  - {path: native/README.md, lines: 23-35}
  - {path: native/internal/launcher/model.go, lines: 39-101}
  - {path: native/internal/launcher/arc_float.go, lines: 13-101}
  - {path: native/internal/launcher/view.go, lines: 339-480}
  - {path: native/internal/launcher/view.go, lines: 62-142}
  - {path: native/internal/launcher/lunar_dial.go, lines: 16-43}
  - {path: native/internal/launcher/view_panel.go, lines: 13-166}
  - {path: native/internal/launcher/view_panel.go, lines: 340-435}
  - {path: native/internal/launcher/view_footer.go, lines: 109-131}
  - {path: native/internal/launcher/placement.go, lines: 13-79}
  - {path: native/internal/launcher/ring_hover.go, lines: 123-223}
  - {path: native/internal/launcher/observatory_workspace.go, lines: 35-80}
  - {path: native/internal/launcher/observatory_ink.go, lines: 53-70}
  - {path: native/internal/launcher/stellar_scene.go, lines: 28-183}
  - {path: native/internal/launcher/stellar_scene_desktop.go, lines: 34-126}
  - {path: native/internal/webstudio/launcher.go, lines: 44-137}
  - {path: native/internal/webstudio/launcher_actions.go, lines: 26-85}
  - {path: native/internal/webstudio/launcher_dialogue.go, lines: 41-62}
  - {path: native/internal/launcher/arc_float_test.go, lines: 31-58}
  - {path: native/internal/launcher/arc_desktop_test.go, lines: 200-257}
  - {path: native/internal/launcher/observatory_flow_test.go, lines: 32-38}
  - {path: native/internal/webstudio/launcher_test.go, lines: 26-163}
  - {path: desktop/monitor.html, lines: 6-11}
  - {path: desktop/src/workflow/ring/RingHome.tsx, lines: 3-27}
  - {path: desktop/src/workflow/ring/scene/desktopOrbit.js, lines: 1-25}
  - {path: desktop/src/workflow/ring/scene/desktopOrbit.css, lines: 13-15}
  - {path: desktop/src/workflow/ring/scene/desktopOrbitModel.js, lines: 82-96}
  - {path: desktop/src/workflow/ring/scene/template.html, lines: 1-62}
revision: d24c706
---

# 桌面监控外观边界

## 入口和名称

- `native/internal/launcher/arc_float.go:13–57` 的选择器把同一个名称传给按钮和文字。全桌面通过 `observatory_workspace.go:63–68` 复用 `view_panel.go:352–434` 的设置。全桌面不可用时选项禁用且有提示。原生顶栏空项目、通知和月相辅助名称来自 `view.go:460–480`、`lunar_dial.go:37–44` 的摘要。全桌面另有 `observatory_ink.go:54` 的大写标题。
- `desktop/monitor.html:6` 与 `desktopOrbitModel.js:86–95` 分别给监控页面和中心节点命名。主窗口 `RingHome.tsx:4,27` 和监控 `desktopOrbit.js:6,24` 共用 `template.html`。监控在 `desktopOrbit.css:13–15` 隐藏除 #gl、#tip 之外的顶层元素，模板里的主窗口工具栏、标题不作为监控标题显示。主窗口模式与桌面偏好互相独立，见 `.specrune/spec/frontend/index.md:93–115`。
- 现有断言见 `arc_float_test.go:31–58`、`arc_desktop_test.go:201,256`、`observatory_flow_test.go:36`。使用说明集中于 `native/README.md:23–35`。

## 专属行为与共用逻辑

- `view.go:97–142,347–355,449–454` 让全桌面走 observatory，浮窗才走 bar、panel、rail。弧光专有分段动画、顶栏 toggle-pin、步骤星环入口。其行样式和进度盘见 `arc_float.go:61–101`、`view_panel.go:98–166`。图预览尺寸、悬停设置与底栏特例见 `view_panel.go:340–348,418–425`、`view_footer.go:109–131`。收起尺寸的特例见 `placement.go:21–27`。
- `ring_hover.go:123–223` 的 manual、ringPeek、toggle-pin 属于弧光。originalPeek 与 PreviewPinned 各有独立的自动收起规则。全桌面仍使用 `stellar_scene.go:44–180` 的相机、动画、手势与控件，调用点在 `stellar_scene_desktop.go:34–57,126`。弧光的步骤星环页面入口另在 `view_panel.go:20–21`、`stellar_scene.go:28–42`。全桌面保留原生图预览和步骤对话入口，见 `observatory_workspace.go:69–78`、`launcher_actions.go:60–73`。

## 偏好和降级

- `model.go:39–101` 区分保存的 Skin 与 displaySkin。现有默认值为空，arc-ring 对应弧光，arc-desktop 对应全桌面。旧 arc 在 `webstudio/launcher.go:59–81` 读为弧光。未知值保留其他偏好并使用默认值。代码没有约定弧光退役后的升级去向。
- `placement.go:13–19,60–77` 依赖定位、透明度和 1120 × 640 的工作区。原有降级逻辑只更改展示外观。窗口能力变更只在 compact、peek 下重算初始页，见 `webstudio/launcher.go:120–130`。旧 orbit、hover 命令由 FloatingRing 判断，而步骤操作与对话读取检查保存的 Skin.Stellar()，见 `launcher_actions.go:48–84`、`launcher_dialogue.go:41–62`。已有升级、切换、降级测试在 `webstudio/launcher_test.go:26–163`。
