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

「specrune」的图钉只固定本次展开。切页和刷新保留当前状态，收起或重启后恢复月相。浮窗不读写全桌面星环的固定偏好，避免切换外观时把一次临时操作带到下一次启动。回归见 `native/internal/launcher/floating_pin_test.go` 和 `native/internal/webstudio/launcher_pin_test.go`。

来源：12-29-lunar-motion-pin（2026-12-29）。补充 req:frontend/index#studio-appearance，沿用全桌面星环的保存规则。

退役的浮窗外观按默认「specrune」恢复，保留项目和其他偏好。显示器暂不支持「Specrune Ring」时，按实际显示的浮窗决定可用操作和对话读取，不能把降级结果写回全桌面偏好。回归见 `native/internal/webstudio/launcher_test.go`、`launcher_pin_test.go` 与 `launcher_dialogue_test.go`。

来源：12-29-monitor-two-skins（2026-12-29）。补充 req:frontend/index#studio-appearance，取代：req:frontend/index#monitor-hover 中弧光的手动展开约定。

## 经典与符文星环功能同步 {#studio-mode-parity}

**Trigger** 修改桌面工作区的导航、项目管理、工具栏动作、执行与权限，或增加用户功能。

**Constraint** 两套外观必须在同一变更中提供等效入口、可用条件和结果。页面复用 Workspace 的组件与操作，工具栏从 studio/commands 的同一清单派生。新增页面同步检查经典导航及星环入口。星环全窗独立显示，在场景上打开面板，保留镜头和任务，关闭后核验权限再显示。禁止以切回经典代替星环接入。验收覆盖两种外观的可达性、往返和只读限制，见 TestWKWebViewRing 和 commands.spec.ts。

来源：native-specrune-ring（2026-12-22）。与 req:frontend/index#studio-appearance 中的桌面监控偏好相互独立。

展示 Pi 和 OpenCode 时，分别说明内置组件是否已校验、安装文件是否匹配、客户端加载与信任如何核实、当前绑定是否收到活动、步骤是否有确认结果。用文字显示失效原因和评审轮次，不能只靠颜色。自动模式沿用原生层选定的任务，手动查看按工作区和任务代次固定，不能按同名目录或标题切换。隐藏时停止轮询，返回先核实任务再更新原图。断线或权限变化后不得显示旧对话，外部回执不提供会话控制。回归见 `Tasks.spec.tsx`、`ProjectHosts.spec.tsx`、`workbenchPoll.spec.ts` 和 `monitorProjection.spec.ts`。

工作台的任务列表与图列表分开读取。手选、自动跟随、启动器和恢复入口均须核对图来源对应的工作区、目录引用和实际代次。只按路径匹配会把重建的任务当作原任务。归档时按原代次重新确定图来源。回归见 `goTasks.spec.ts` 和 `projection.test.mjs`。

回执版本变化或消失时，保留手选并遮住未复核的进度，直至同一来源的当前图读取成功。主宿主仍为 Codex 或 DSH、另一端只发送心跳时也要核验次要来源。重选已挂载的实例不能确认其下层缓存图。断线返回、读取失败或旧请求迟到不能恢复旧进度。复核后保留独立宿主的原有权限。回归见 `Tasks.spec.tsx` 和 `workflowChoice.spec.tsx`。

星环用 `task-refresh` 复核手选任务。活动列表或请求通道暂时中断，或原生返回 `unavailable` 时，保留任务和访次标识，遮住详情、清空对话、拒绝迟到回复并继续重试。只有 `ready` 返回原项目和任务标识后才能恢复详情，重新读取对话前还要核对步骤和访次。收到 `missing` 或身份不一致时清空选择，不能跟到同名任务。回归见 `monitorRefresh.spec.js`。

来源为 12-26-app-follow-integration（2026-12-27），活动判定见 req:backend/desktop-sessions#receipt-source。

## 星环页面的动态导入 {#ring-lazy-styles}

**Trigger** 在可反复挂载的桌面页面里按需加载带样式的组件。

**Constraint** 让模块加载函数独立于页面实例，加载完成后再绑定当前页面。生产构建中样式表的预加载监听器可能一直存活，捕获首次打开的页面会连带保留它的画布、会话和几何数据。开发服务器的样式注入方式不同，检查时用 `desktop/tests/ring-memory.mjs` 覆盖打包后的加载路径。

来源：windows-main-studio（2026-12-24）。补充 req:frontend/index#studio-mode-parity。

## 透明浮窗的悬停边界 {#monitor-hover}

**Trigger** 监听桌面监控的指针进出或在多块玻璃之间共享悬停状态。

**Constraint** 仅在有实际内容的顶栏、面板和按钮上监听进出，在窗口作用域共享延迟状态。NSGo 会将监听进出的视图判为可接收指针事件，透明根容器上的监听会阻断用户操作背后的桌面。用 TestOriginalMoonHover 和 TestOriginalFloatingMotion 验证间隙和展开行为。

来源：arc-ring-monitor（2026-12-22）。补充 req:frontend/index#monitor-surfaces，不取代原有约束。

切换星环或刷新项目时，卸载的视图可能收不到移出事件。未固定的预览由菜单维护收起计时，保留的面板应继续响应悬停。当前目标消失时开始计时，进入新目标时取消。回归用例见 `native/internal/launcher/peek_menu_test.go` 和 `native/internal/launcher/orbit_gesture_test.go`。

来源：holiday-turn-and-monitor-pin（2026-12-25）。补充 req:frontend/index#monitor-hover，沿用原有悬停边界。

全桌面星环从月相展开时，窗口扩展和网页初始化会消耗整段过渡时间。保留可交互的月相，等当前场景首次有效投影或原生降级就绪再启动星环缩放。等待时避免挂载透明的工具按钮，单设透明度仍可能拦截桌面点击。参见 `native/internal/launcher/lunar_transition_test.go`。

来源：lunar-hover（2026-12-22）。补充 req:frontend/index#monitor-hover，沿用现有悬停边界。

浮窗和全桌面共用月相入口。显示能力变化时，两种月相的默认位置可能不同。不能将迟到的定位通知当作用户拖动。回归见 `native/internal/launcher/placement_test.go`。浮窗因工作区边界调整位置时，月相中心应落在展开后的可交互区域，避免静止指针因落入透明间隙而触发收起。手动收起后，系统可能因窗口缩小而补发移入事件。区分静止指针和真实移动，避免自动重开或漏掉快速移入。回归见 `native/internal/launcher/gesture_test.go`、`native/internal/launcher/ring_interaction_test.go` 和 `native/internal/webstudio/launcher_native_test.go`。

来源：12-29-lunar-launcher-hover（2026-12-29）。补充 req:frontend/index#monitor-hover，沿用透明区域的穿透规则。

星环悬停只负责临时高亮。点击记录可能直接卸载该行，系统不会再通知鼠标离开。行卸载时也要释放它持有的高亮，避免把旧轮次的颜色留给下一条记录。渲染器中的位置只在当前场景内有效，打开对话仍须遵守 req:backend/desktop-sessions#monitor-visit。参见 `native/internal/launcher/observatory_replay_test.go` 和 `native/internal/launcher/orbit_scene_test.go`。

来源：desktop-ring-hover（2026-12-24）。补充 req:frontend/index#monitor-hover，不取代现有约束。

## 步骤库中的任务产物 {#step-library-artifacts}

**Trigger** 从步骤库预览、添加或复制 SpecRune 任务步骤，或通过快捷菜单插入同一步骤。

**Constraint** 在 `src/client/model/library.ts` 中将任务产物和生成条件随提示词传递，保留通用预设原有的文件设置。普通产出会由 `src/shared/resources.ts` 转成写入要求。若把按需生成的调研报告或 CLI 维护的会话记录直接配置为产出，执行器就可能强制创建占位文件或覆盖已有记录。只有用户显式配置文件输出时，才为这些任务步骤添加写入要求。验证见 `tests/client/library.spec.ts` 和 `tests/client/libraryRender.spec.ts`。

来源：12-29-specrune-step-library（2026-12-29）。

## SpecRune 步骤的需求 {#step-request}

**Trigger** 在步骤库、画布、个人模板和实例中查看、编辑或复制 SpecRune 步骤的文字。

**Constraint** 步骤库保留产物说明。编辑和复制文字只取用户需求，清空需求也要保留执行所需的内置指令。完整计划与导出仍需包含指令，否则复用工作流时会丢失步骤规则。遇到自行改写的旧内容或与基础步骤共用的措辞，无法确定来源时保留全文可编辑，避免把用户内容藏起来。验证见 `tests/client/library.spec.ts`、`tests/client/libraryRender.spec.ts` 和 `tests/cdp-ui.mjs`。

来源：12-29-specrune-step-request（2026-12-29）。补充 req:frontend/index#step-library-artifacts。

需求区隐藏内置指令时，产物说明仍单独可见，留空或重开不影响说明。说明里的文件可能按需生成，实际已存在的资源另列。只读图依据项目指南确认步骤含义，同一编号在不同项目中可能代表不同操作。验证见 `tests/client/libraryRender.spec.ts` 和 `desktop/workflow-host/taskDefinition.test.mjs`。

来源：12-29-specrune-step-details（2026-12-29）。

步骤库、画布和历史详情共用产物说明所确认的步骤身份。只有能直接完成该步骤的命令才显示 CLI 标记。调研时的派发命令仅辅助记录，放在详情中说明，避免让人误以为它能完成调研。指令示例只供查阅，不拼入需求或执行提示，也不作为历史执行凭据。验证见 `tests/client/cliBadges.spec.tsx` 和 `tests/client/libraryRender.spec.ts`。

来源：12-29-specrune-command-labels（2026-12-29）。

步骤库列表只列图标、名称和用途，选中后在详情查阅调用。流程框按已确认的步骤角色在标题下方单独一行显示短名或 CLI，沿用图标的实际颜色，避免短名随标题长度换行或额外颜色被误读成状态。收尾步骤同时显示技能短名和 CLI。悬停和详情列全调用名、用途及触发条件，按需派发的子代理应注明可由主会话承担。核对名称时使用实际的技能和子代理识别规则，历史记录只采信已有执行证据。验证见 `tests/host/workflowSteps.spec.ts`、`tests/client/cliBadges.spec.tsx` 和 `tests/cdp-ui.mjs`。

来源：12-29-specrune-step-invocations（2026-12-29）。按 12-29-step-label-layout（2026-12-29）更新列表和卡片的显示规则。
