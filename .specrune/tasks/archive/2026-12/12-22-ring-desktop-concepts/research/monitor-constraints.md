---
status: VERIFIED
sources:
  - path: .specrune/spec/frontend/index.md
    lines: 83-93,105-111
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 3-9,27-31
  - path: native/internal/webstudio/launcher.go
    lines: 75-157,219-314
  - path: native/internal/launcher/placement.go
    lines: 13-18,40-67,110-135,165-185,212-220,248-280
  - path: native/internal/launcher/model.go
    lines: 7-34,53-82
  - path: native/internal/launcher/view.go
    lines: 46-100
  - path: native/internal/launcher/ring_hover.go
    lines: 11-87
  - path: native/internal/launcher/ring_interaction_test.go
    lines: 13-69
  - path: native/internal/launcher/stellar_scene_desktop.go
    lines: 12-45,63-82
  - path: native/internal/launcher/stellar_scene_desktop_test.go
    lines: 13-85
  - path: native/internal/launcher/stellar_scene_orbit.go
    lines: 21-57
  - path: native/internal/webstudio/launcher_activity.go
    lines: 17,38-112,114-146
  - path: native/internal/webstudio/launcher_watch_read.go
    lines: 79-91,120-147
  - path: desktop/workflow-host/launcher.ts
    lines: 79-124
  - path: desktop/workflow-host/launcherVisits.ts
    lines: 27-81
  - path: native/internal/webstudio/launcher_actions.go
    lines: 19-75,90-174,177-216
  - path: native/internal/webstudio/launcher_dialogue.go
    lines: 21-75,77-139
  - path: native/internal/webstudio/launcher_dialogue_upstream_test.go
    lines: 18-25,40-81
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 12-15,1176-1188
revision: 2b0163f
---

# 符文星环桌面监控的能力边界

## 已有能力

- 窗口关闭与退出分开。原生监控使用单独的透明窗口，按可见内容接收指针。普通关闭主窗口会隐藏工作台，必要时显示收起的监控。后台观察随应用生命周期继续，明确退出则结束。见 `webstudio/launcher.go:75-157`。
- 支持置顶和仅桌面，受平台能力限制。按显示器工作区展开，保存距近边的锚点，收起复位。需要可定位、透明并有至少 1120 × 640 点的工作区，否则回退浮窗。见 `launcher/placement.go:13-18,47-67,165-185,248-280` 与 `launcher/model.go:68-82`。
- 浮窗星环悬停 215 毫秒展开，离开 560 毫秒后收起，点击固定。仅真实控件监听悬停，跨间隙不立刻关闭。全桌面皮肤没有这层悬停逻辑，任何展开页都占工作区。见 `launcher/view.go:68-100`、`launcher/ring_hover.go:11-87`、`launcher/ring_interaction_test.go:61-69`。
- 原生星环按当前项目的步骤绘图，支持拖动旋转、点步骤、暂停和复位。背景不接收点击，用 17 个内接矩形近似圆形交互区。未绑定任务时仅显示待机图。见 `launcher/stellar_scene_desktop.go:12-45,63-82` 和 `launcher/stellar_scene_desktop_test.go:13-85`。
- 自动发现 Codex 与 DSH 的活跃会话，向上匹配项目根目录。同一目录合并为一个项目，可仅显示已登记项目。监控读当前任务，普通对话没有步骤。临时目录仅可预览，活动结束移除，不能直接转为已授权项目。见 `webstudio/launcher_activity.go:48-112`、`webstudio/launcher_watch_read.go:79-91`、`webstudio/launcher.go:219-314`。
- 近期轨迹最多 12 次，重复的审查可分开，无法判定的并发顺序不能补画。摘要快照只有项目级客户端、步骤及时间。见 `desktop/workflow-host/launcherVisits.ts:27-81`、`launcher/model.go:7-34`。
- 打开单次执行后按时间优先、轮次补充来读取对话。返回、收起或活动失效则清理。单次预览限制最近 32 条，每条 4096 字节，实际可归属的内容可能更少。见 `webstudio/launcher_actions.go:177-216`、`webstudio/launcher_dialogue.go:21-139`。已有测试夹具覆盖 2.2 → 2.3 → 2.2 和不同轮次消息，见 `webstudio/launcher_dialogue_upstream_test.go:40-81`。审批提示转主窗处理，托管暂停、恢复、交还校验当前作业，见 `webstudio/launcher_actions.go:90-161`。

## 设计推论与待开发项

建议把悬停摘要、主动展开全桌面分开。前者复用浮窗的延迟进出和点击固定，后者复用显示器锚点、收起动作。要在全桌面皮肤中增加局部预览状态，避免悬停时直接铺开。透明空白与连接线保持可穿透。保留手动展开偏好。

项目星团到步骤星团的两级场景、按执行时间冻结本地回看视角与返回实时、原型 Three.js 星环的原生承载和透明区域命中都需单独设计。原生窗口当前用 NSGo Canvas，原型的 WebGL 场景另有入口，见 `launcher/stellar_scene_desktop.go:12-45` 与 `desktop/src/workflow/ring/scene/orbit.js:1176-1188`。完整历史、每条轨迹的客户端标签须引入有访问约束的逐次执行证据。建议先使用近期执行，悬停不显正文，点击才查对话。此报告仅静态查阅源码和测试，未启动客户端。
