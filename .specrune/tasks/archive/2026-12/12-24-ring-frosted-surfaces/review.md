# Review ledger

## Findings

### F1 · blocker · native/internal/launcher/observatory_conversation.go:58

Evidence: `native/internal/webstudio/launcher_actions.go:228-232` 切换轮次时保留总轮数，执行时间仍为零。`observatory_conversation.go:58-59` 因而进入旧宿主的相邻导航。`ring_conversation.go:109-133` 按总轮数减所选轮数，从最近轨迹末尾倒数，再用裸位置发送 `visit`。读取超时后这两个轮数仍保留，见 `webstudio/launcher_dialogue.go:102-109`。这违反了 `req:backend/desktop-sessions#monitor-visit` 对实际执行时间和唯一访问的要求。

- R1 open: 在独立目录直接运行主机的 `recentEvents` 和 `ringVisits`。会话 A 依次执行 1.4@10、2.1@20、2.2@30、2.1@40、2.3@50，会话 B 单独派发 2.1@60。前者根据 `desktop/workflow-host/launcherVisits.ts:64,110` 过滤最后一次派发，后者返回 2.1 的三轮 20、40、60。切到第 2 轮的读取期间，导航倒数一次得到 20，点击「下一步」打开 2.2@30。该轮实际时间为 40，下一步应为 2.3@50。建议有时间戳的宿主仅在精确定位后展示相邻导航，旧宿主回退也应排除加载和超时状态。补测过滤轨迹下切轮的加载、超时与成功状态。

- Fix1 fixed: `native/internal/launcher/observatory_conversation.go:56-63` 在切轮加载时保留轮次选择，隐藏相邻导航。带时间的轨迹只在步骤与执行时间唯一匹配后显示相邻导航。仅无时间戳的旧宿主在读取完成且无错误提示时沿用倒数定位。待新一轮复核。
  Proof: red first — `native/internal/launcher/observatory_folio_test.go:306` 修复前在加载、超时、时间缺失和轨迹不全时误发 `visit 2`（2.2@30），旧宿主加载和超时也误发 `visit 4`。修复后在 native 下运行 `go test -count=1 -v ./internal/launcher -run '^TestFolioAdjacentVisitsRequireConfirmedRound$'`，11 例通过，确认 2.1@40 后「下一步」发送 `visit 4`（2.3@50）。日志见 `f1-red.log`、`f1-green.log`。

## Rounds

### Round 1 — 2026-12-24

Diff: 独立索引 `review-index` 对 HEAD `f67e1a2`，25 个 Go 文件，与 `final.diff` 一致。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none
Notes: 首轮无历史发现。独立目录的 `go test -count=1 ./internal/launcher ./internal/webstudio`、同包 `go vet`、ring 会话授权与轮次测试、三轮聚焦回归、`gofmt -l` 和暂存差异空白检查均通过。已核对整卡命中和高亮、状态、玻璃与降级、偏好恢复、只读权限和信号提示。主会话 `full4.log` 记录全量、竞态和集成检查通过。本轮未操作 GUI，未修改代码。
Verdict: red
主审确认切换轮次会先保留总数，加载中或超时后却没有时间定位。当前倒数回退确实可能落在别的步骤，按 F1 回修。

### F1 · blocker · native/internal/launcher/observatory_workspace.go:88

- R2 reopened: 已核实 Fix1 的 `f1-red.log` 与 `f1-green.log`。`observatory_folio_test.go:261-313` 的 11 例复跑通过，回溯栏已按 `observatory_conversation.go:56-63` 限制相邻导航。但切换到「星图」或「伴随」后仍能触发同一问题。
  Evidence: `native/internal/launcher/arc_desktop_test.go:287-295` 的 `TestMoonHoverModesAndDirectEscape` 复跑通过，切换模式会保留对话。`observatory_workspace.go:48-65,82-88` 在这两种模式改用 `dialoguePanel`。`native/internal/webstudio/launcher_actions.go:228-232` 对整个桌面监控保留总轮数，`TestLauncherDesktopDialogueRoundSwitch` 也确认加载时总数保留且时间为零。`native/internal/launcher/ring_conversation.go:53,109-133` 无条件接入原有导航。沿用 R1 轨迹，在「星图」中切换到 2.1 第 2 轮，加载或超时期间 `Total=3, Round=2, At=0`，倒数跳过 2.1@40，按 2.1@20 的位置发出 `visit 2`，误开 2.2@30。现有新测试仅挂载 `replayConversation`，没有覆盖这条路径。请让三个桌面模式共用已确认轮次的相邻导航规则，覆盖模式切换、加载、超时与成功状态，遵守 `req:backend/desktop-sessions#monitor-visit`。

- Fix2 fixed: `native/internal/launcher/ring_conversation.go:112-150` 统一回溯、星图、伴随和弧光星环的轮次定位与相邻按钮。带时间的轨迹须唯一匹配步骤和执行时间，仅旧宿主无时间戳且读取成功时允许倒数定位。点击时复用 `native/internal/launcher/observatory_activity.go:48` 复核任务身份和目标记录。待新一轮复核。
  Proof: red first — `native/internal/launcher/observatory_folio_test.go:370-374` 修复前从回溯切到星图、伴随以及单独打开弧光星环时，加载、超时、轨迹不全均误发 `visit 2`，时间重复误发 `visit 4`。`native/internal/launcher/ring_interaction_test.go:148,154` 在插入早期记录和任务替换后均误发 `visit 2`。修复后在 native 下复跑 `go test -count=1 -v ./internal/launcher -run '^(TestFolioAdjacentVisits.*|TestRingAdjacentVisitRechecksTrail)$'` 通过，确认 2.1@40 后打开 2.3@50，补录后正确重定位，任务替换后拒绝跳转。日志见 `f1-r2-red.log`、`f1-r2-green.log`。

### Round 2 — 2026-12-24

Diff: 独立索引 `review-index` 对 HEAD `f67e1a2`，候选树 `cc7a162e`，25 个 Go 文件与 `final.diff`、`isolated2` 一致。
Reviewer: specrune-check
Candidate: red
New: none
Verified: none
Reopened: F1
Notes: 已逐项核对 PRD、两份检查规范和完整差异。聚焦测试、`go vet ./internal/launcher ./internal/webstudio`、`gofmt -l`、差异空白检查通过。`full5.log` 记录主工作树全量、竞态与集成检查通过。跨模式分支的判断依据为上述源码、两项模式和加载测试与 R1 实际轨迹，未单独执行组合场景。未操作 GUI，仅追加审查账本。
Verdict: red
主审核对确认，在星图、伴随和弧光星环所使用的对话面板中也应采用同一访问定位判断。复用已确认的导航规则，补上切换视图的测试。

### F1 · blocker · native/internal/launcher/ring_conversation.go:112-150

- R3 verified: 已核对 Fix1、Fix2 的四份红绿日志和对应断言。直接运行候选树的 `recentEvents`、`ringVisits`，确认最近轨迹截至 2.3@50，2.1 的完整轮次为 20、40、60。第 2 轮对应 40，前后分别是 2.2@30 与 2.3@50。
  Evidence: `observatory_conversation.go:56,157` 与 `ring_conversation.go:53-56,112-155` 共用轮次定位和相邻按钮。复跑 `observatory_folio_test.go:271-377`，回溯、星图、伴随和弧光星环均在加载、超时、轨迹残缺和时间歧义时阻止误跳，确认后「下一步」发出 `visit 4`。旧宿主仅在无时间且读取成功后回退。复跑 `ring_interaction_test.go:71-156`，确认「上一步」按实际记录跳转，补录后重定位，任务替换后拒绝跳转。点击时的身份和时间复核见 `observatory_activity.go:48-76`。

### Round 3 — 2026-12-24

Diff: 独立索引 `review-index` 对 HEAD `f67e1a2`，候选树 `b6533179`。28 个 Go 文件和 1 份规范与 `final.diff`、`isolated3` 一致。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1
Notes: 已核对 PRD、检查规范和全部候选差异。隔离副本中 `go test -count=1 ./internal/launcher ./internal/webstudio ./internal/ring` 与同包 `go vet` 通过。两次聚焦复跑覆盖菜单、材质与偏好恢复、整卡高亮和状态、轮次时间与空记录、访问授权、视图切换及超时。格式、空白和 `specrune specs --check` 检查通过。主工作树 `full6.log` 记录全量、竞态及集成检查通过。本轮未操作 GUI，仅追加审查账本。
Verdict: green
主审核对独立候选、隔离测试和实机结果。真实 Codex 数据中，「2.1 实现」在 12:41:26 只有信号，在 12:41:38 有 7 条消息。切换后消息与时间一一对应。选中「1.4 激活任务」首轮后，星图向前走到第二轮，伴随返回首轮，回溯保持 12:53:12。高亮在标题和状态处共用完整的圆角填充。应用重启分别恢复过透明和液态玻璃。
