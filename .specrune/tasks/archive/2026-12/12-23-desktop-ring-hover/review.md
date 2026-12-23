# Review ledger

## Findings

### F1 · major · native/internal/launcher/orbit_focus.go:99
Evidence: 回溯中悬停一条记录，直接点击打开对话，再移至空白处。`observatory_reader.go:96-103` 在切换内容时卸载记录按钮，NSGo v0.7.0 的 `nsgotest/pointer.go:1207` 只给仍挂载的按钮发送离开事件。`bindOrbitFocus` 仅在离开时清空焦点，`orbit_scene.go:235-249` 同一任务、同一模式换页保留旧焦点，还会在下一次刷新重发旧排名。验收要求移开清除，并保持轮次对应。
- R1 open: 在悬停源卸载、身份或轨迹变化时清除失效焦点。覆盖悬停后直接打开对话，再移至空白处的场景。
- Fix1 fixed: 悬停按钮在所属作用域销毁时清除自己的焦点（needs a fresh round）。
  Proof: 主会话通过 Go overlay 去掉 `native/internal/launcher/orbit_focus.go:111` 的 `cx.Cleanup(clear)`，`observatory_replay_test.go:117` 断言失败，提示 `removed visit kept another control lit`。
- R2 verified: 已核对失败日志和控件销毁逻辑。未使用 overlay 重跑 TestReplayReaderAndStepFocus，悬停记录后直接打开对话再移开，步骤颜色已还原。

### F2 · major · native/internal/launcher/orbit_trail.go:36
Evidence: `peek_menu.go:145-159` 与 `observatory_activity.go:127,183` 依项目内全部访问计算排名，桥只发所有项目合计最新 14 条。两个项目各 12 条，A 全部晚于 B 时，B 仅保留两条。用实际 JS 模型输入该轨迹，排名 1 的 B 文字变白且显示时间，排名 2 恢复底色，因 `desktopOrbitRim.js:33` 找不到记录。中环仍展示该记录，悬停却无法点亮对应刻字。
- R1 open: 保证每个可见项目可悬停的记录与渲染端使用同一组排名。增加多项目合计超过 14 条的测试。
- Fix1 fixed: 轨迹配额按刻字所属项目或步骤独立计算（needs a fresh round）。
  Proof: 主会话通过 Go overlay 将 `native/internal/launcher/orbit_trail.go:62` 的 `count[index]` 改成 `len(stamps)`，`orbit_trail_test.go:22` 断言失败，较早项目排名 11 的访问丢失。
- R2 verified: TestVisitStampsPerProject 验证两个项目共 24 条，另用实际 JS 模型逐条核对较早项目 12 个排名在中环、星图和伴随中的高亮时间。

### F3 · blocker · desktop/src/workflow/ring/scene/desktopOrbit.js:134
Evidence: 回溯中两个不同时间的次级刻字被折叠为同一个行号。用实际 `placements('replay', 2)` 和 `createRim`，第 2、3 号扇区显示同一步骤的 22:50、22:49 两轮，点击都只会回传 `{type:'pick',rev:5,index:0}`。`native/internal/launcher/orbit_scene.go:94-97` 只发 step，`native/internal/webstudio/launcher_actions.go:188-200` 未提供执行时间，最终按最新轮次读取。点击旧刻字会打开新轮，违反 req:backend/desktop-sessions#monitor-visit。
- R1 open: 保留次级刻字在当前场景内的访问索引，在原生侧以绑定身份、步骤和原始时间复核。测试两轮的点击结果及失效回执。
- Fix1 fixed: 有日期的次级刻字传回场景内排名，原生端用 visitSource 复核项目、任务、临时权限、步骤及毫秒时间（needs a fresh round）。
  Proof: 主会话通过 Go overlay 禁用 `native/internal/launcher/orbit_scene.go:88` 的排名分支，`orbit_scene_test.go:102` 断言失败，排名 1 返回 `step 2.2`，期望 `visit 1`。
- R2 verified: 用实际 JS 模型重跑 R1 的两次访问，22:50 和 22:49 分别返回排名 0、1。TestOrbitSceneRoutesOnlyRenderedVisits 验证原生路由与越界拒绝，TestLauncherDialogueThroughWorkflowHost 验证 Codex 重访和 DSH 预览。

### F4 · major · native/internal/launcher/stellar_scene_desktop.go:22
Evidence: 原生降级的点击延迟 420 毫秒执行，只捕获命令和步骤号。`arc_desktop.go:173-177` 仅在页面或模式变化时撤销，`webstudio/launcher.go:277-316` 在列表页更新当前任务可保持页面不变。等待期间从任务 A 切到含相同步骤号的任务 B，`webstudio/launcher_actions.go:24,57` 将按 B 的当前状态打开对话。WebView 路由在 `orbit_scene.go:221` 有场景校验，原生降级缺少同等校验。
- R1 open: 对延迟执行的原生拾取核实原项目和任务身份。覆盖保持同一模式和页面、等待期间切换任务的场景。
- Fix1 fixed: 延迟回调重新比对项目根、任务引用、代次、临时状态及步骤可读性（needs a fresh round）。
  Proof: 主会话通过 Go overlay 移除 `native/internal/launcher/stellar_scene_desktop.go:25-26` 的身份和可读性校验，`stellar_scene_desktop_test.go:98` 在切换项目、切换任务、重新绑定、降级、离线、移除步骤六例均误发 `step 2.2`。
- R2 verified: TestNativeOrbitDelayedStepChecksBinding 重跑通过。上述六种变更都取消导航，同一任务仅更新时间时仍可打开。

## Rounds

### Round 1 — 2026-12-24
Diff: 指定监控、原生读取和桌面场景的工作树相对 HEAD 的改动，含未跟踪文件。
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4
Verified: none
Notes: 两组桌面渲染器 Vitest 共 14 项通过，桌面类型检查、Prettier、gofmt 和差异空白检查通过。另用 Node 核对了多项目排名和重访刻字的映射。主会话负责构建和实机验收。本轮只写本记录。

### Round 2 — 2026-12-24
Diff: 当前工作树相对 HEAD 的监控、桌面渲染器和原生读取改动，含未跟踪文件及文档、上游预览测试。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4
Notes: 核对主会话的四处变异失败日志并代录修复证据。独立通过 launcher、ring 全包测试及 launcher、ring、webstudio 带 upstream 标签的聚焦测试，18 项 Vitest、类型和格式检查也通过。监控文档仅取五个固定文件，原生侧保留访问身份，工作台仍走完整文档路径。主会话负责打包和实机验收。本轮只写本记录。

### Round 3 — 2026-12-24
Diff: 复查 native/internal/launcher 的回溯布局、折光、阅读器、光带、共享箭头路径、悬停与时间刷新改动，含未跟踪文件和回溯测试。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4
Notes: 已核对超宽屏两栏位置、Markdown 列表、无运行步骤时的最近执行、按访问时间匹配进入边及悬停期间的日志刷新。主会话已补齐 3440×1304 回溯测试的三个投影点，并断言折光画布有实际绘制操作。独立重跑 launcher 全包测试通过，14 项聚焦测试连续三次通过，gofmt 与差异空白检查通过。实机和全套验收由主会话负责。本轮只写本记录。

## 验收

Verdict: green

- 三轮检查已结束。四处变异均由自动测试发现，修复版通过。macOS arm64 单独构建的监控版已通过签名检查。其他窗口中的主工作台动效、应用改名等改动不在本次提交内。
- check:go-studio、Go 全包测试、go vet、隔离的 WKWebView 和双端会话日志集成测试通过。桌面前端 337 项通过，1 项跳过。
- 真实 Codex 任务从 6 条记录更新到第 7 条「3.3 提交」。中环可见项目和执行轨迹，双击可往返全桌面，三个模式都可切换。3440 × 1304 屏幕回溯中验证了左右栏、折光线和 PRD。点 23:55:01 的实现记录，命中第 2/3 轮，显示只有步骤信号。审查记录成功显示 Codex 消息。DSH 使用隔离日志和工作流宿主验证。中心拖动、吸边、悬停清除和穿透区域由 NSGo 自动测试覆盖。
