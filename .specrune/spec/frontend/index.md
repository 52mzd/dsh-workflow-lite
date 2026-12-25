# Frontend Specs

> Only what the source cannot answer: why it is done this way, what is forbidden,
> and what breaks when a rule is crossed. Signatures, fields, env keys, error
> codes and counts are read from the code — copying them here only creates
> something that rots.

---

## Block shape

One constraint per heading; the heading ends in an anchor (`{#slug}`) so
`req:<file>#<slug>` can point at it. Two parts only:

- **Trigger** — when the block applies.
- **Constraint** — what must hold, and what breaks when someone crosses it.

## Example: atomic write {#atomic-write}

**Trigger** any path that writes a spec file or a build artifact.

**Constraint**
- Write a sibling temp file and rename it into place; never overwrite in place.
  A failure halfway leaves half a file, and the reader cannot tell it from an old
  one — there is no error to observe afterwards.

## Example: no leftovers on failure {#no-leftovers}

**Trigger** any failure path of a writer.

**Constraint**
- Remove the temp file when the write fails. A leftover reads as corruption, and
  req:frontend/index#atomic-write is why the temp file exists at all.

## Sample assertion

A number a machine can re-check goes in an assert fence next to the prose, so
drift fails `specs --check` instead of reading like a fact:

```assert
has-count .specrune/spec/frontend/index.md {#no-leftovers} 2
```

It counts non-overlapping occurrences of the literal in the target file. This
literal appears twice here — the heading above, and this line — which is why the
expected count is 2. Replace the path, the literal and the count with a fact this
project depends on, or delete the fence while there is no such fact.

## Files in this layer

One file until it stops fitting. Split after 16 KB, or when a second unrelated
subject shows up — and delete first: most of the time what goes is worth more
than what comes. Adding a file means adding a row here, and the row must
**link** the file, not merely name it in backticks: the gate reads markdown
links, so a backticked cell is not a row. Once this table has any row, a sibling
file that no row links is reported as an `index-orphan`.

| File | Covers | Status |
|------|--------|--------|

---

## How to Fill This File

1. Write what this project **actually does**, not what it should do. Quote real
   code as the example.
2. Delete any section this project has no answer for, and delete the example
   block once you have replaced it. If an assertion below counts an anchor of a
   block you removed, delete that assertion with it: a leftover count fails
   `specs --check` forever. An empty heading with "To be filled" under it is worse
   than a missing one — it teaches every reader that the file is not maintained.
3. Point at the file that owns a fact and state the rule; never copy a signature,
   a field list, an error table or a count. Those are source facts with no gate
   behind them: they read fine long after they stopped being true.
4. State a number a machine can re-check (a limit, a default) in an assertion
   fence next to the prose, so drift fails `specrune specs --check` instead of
   reading like a fact.
5. Keep history out of the body: the file's **last** section may be `## 附录` (or `## Appendix`);
   it is cut out on injection and left as a one-line pointer, so background and
   provenance stay in the file without costing every reader. Put the heading
   anywhere else and nothing is cut — the whole file is injected with a warning.

## 桌面监控的显示与输入区域 {#monitor-surfaces}

**Trigger** 切换监控外观、移动浮窗或展开全桌面星环。

**Constraint** 监控沿用同一窗口、只读订阅和受权限约束的操作入口。外观恢复见 req:frontend/index#studio-appearance。全桌面使用显示器工作区，收起时恢复浮窗锚点，不能把系统回报的全桌面尺寸当作拖动。透明根视图不绘制背景，装饰性星环背景和连线禁用指针事件，旋转和点选的输入区域限制在环内。部分窗口系统按矩形计算输入区域，仅靠圆角会挡住背后的桌面。参考 `native/internal/launcher/placement.go`、`arc_desktop.go` 和 `stellar_scene_desktop.go`。

桌面监控共用工作台的星环渲染器时，保持监控页面的资源和消息通道独立。网页透明不保证鼠标穿透。验收同时检查空白处能操作下层窗口，以及大角度斜视时每个可见标签中心仍能点选。仅测网页内的拾取会漏掉原生窗口提前放行的点击。见 `native/internal/launcher/orbit_scene_test.go`。

来源：transparent-orbit（2026-12-22）。补充 req:frontend/index#monitor-surfaces。

## 主窗口与桌面监控的外观偏好 {#studio-appearance}

**Trigger** 启动桌面应用或恢复监控外观。

**Constraint** 主窗口跟随系统明暗，忽略旧主窗口皮肤。监控外观独立保存。复用旧偏好会让已退役的主窗口模板在升级后重新生效，也可能覆盖用户选择的监控样式。参见 `native/internal/webstudio/appearance_test.go` 和 `native/internal/webstudio/launcher_test.go`。

来源：specrune-macos-icon（2026-12-22）。取代：req:frontend/index#monitor-surfaces 中关于主窗口外观独立保存的约定。

全桌面星环只在用户操作图钉时保存固定偏好。悬停展开、收起和切换窗口层级都不能改变该偏好，否则重新打开监控时会误将临时展开恢复为固定预览。恢复规则见 `native/internal/webstudio/launcher_pin_test.go`。

来源：holiday-turn-and-monitor-pin（2026-12-25）。补充 req:frontend/index#studio-appearance，独立于窗口层级。

## 经典与符文星环功能同步 {#studio-mode-parity}

**Trigger** 修改桌面工作区的导航、项目管理、工具栏动作、执行与权限，或增加用户功能。

**Constraint** 两套外观必须在同一变更中提供等效入口、可用条件和结果。页面复用 Workspace 的组件与操作，工具栏从 studio/commands 的同一清单派生。新增页面同步检查经典导航及星环入口。星环全窗独立显示，在场景上打开面板，保留镜头和任务，关闭后核验权限再显示。禁止以切回经典代替星环接入。验收覆盖两种外观的可达性、往返和只读限制，见 TestWKWebViewRing 和 commands.spec.ts。

来源：native-specrune-ring（2026-12-22）。与 req:frontend/index#studio-appearance 中的桌面监控偏好相互独立。

## 透明浮窗的悬停边界 {#monitor-hover}

**Trigger** 监听桌面监控的指针进出或在多块玻璃之间共享悬停状态。

**Constraint** 仅在有实际内容的顶栏、面板和按钮上监听进出，在窗口作用域共享延迟状态。NSGo 会将监听进出的视图判为可接收指针事件，透明根容器上的监听会阻断用户操作背后的桌面。用 TestRingHoverPreviewAndPin 验证间隙和展开行为。

来源：arc-ring-monitor（2026-12-22）。补充 req:frontend/index#monitor-surfaces，不取代原有约束。

切换星环或刷新项目时，卸载的视图可能收不到移出事件。未固定的预览由菜单维护收起计时，保留的面板应继续响应悬停。当前目标消失时开始计时，进入新目标时取消。回归用例见 `native/internal/launcher/peek_menu_test.go` 和 `native/internal/launcher/orbit_gesture_test.go`。

来源：holiday-turn-and-monitor-pin（2026-12-25）。补充 req:frontend/index#monitor-hover，沿用原有悬停边界。

月相展开时，窗口扩展和网页初始化会消耗整段过渡时间。保留可交互的月相，等当前场景首次有效投影或原生降级就绪再启动星环缩放。等待时避免挂载透明的工具按钮，单设透明度仍可能拦截桌面点击。参见 `native/internal/launcher/lunar_transition_test.go`。

来源：lunar-hover（2026-12-22）。补充 req:frontend/index#monitor-hover，沿用现有悬停边界。

星环悬停只负责临时高亮。点击记录可能直接卸载该行，系统不会再通知鼠标离开。行卸载时也要释放它持有的高亮，避免把旧轮次的颜色留给下一条记录。渲染器中的位置只在当前场景内有效，打开对话仍须遵守 req:backend/desktop-sessions#monitor-visit。参见 `native/internal/launcher/observatory_replay_test.go` 和 `native/internal/launcher/orbit_scene_test.go`。

来源：desktop-ring-hover（2026-12-24）。补充 req:frontend/index#monitor-hover，不取代现有约束。
