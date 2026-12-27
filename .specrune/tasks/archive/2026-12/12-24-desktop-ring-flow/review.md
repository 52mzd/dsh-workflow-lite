# Review ledger

## Findings

### F1 · blocker · native/internal/launcher/observatory_streaks.go:40
Evidence: PRD 要求选择轮次或实时跟随时只画该次来线。取 `routedReviewProject()`，选第一条 `2.1@1`，当前步骤仍是 `2.2`。`selectedFlow` 正确返回空前驱，但 `!hasArrival && e.To == p.Current` 让第 0 和第 2 条已走线同时流动。选择已经滑出最近轨迹的轮次，或时间有歧义，也会触发同一回退。`TestFlowIgnoresConflictingEvidence` 只验证空前驱，未验证实际光带。
- R1 open: 来线缺少证据时不要依据当前卡片补线。覆盖首条、过期或歧义访问以及移出悬停后的光带。

### F2 · major · native/internal/launcher/observatory_cards.go:101
Evidence: `desktop/workflow-host/launcherVisits.ts:27,76-78` 只保留最近 12 条。用 Node 调用实际的 `recentEvents` 和 `ringVisits`，同一会话按时间 1 到 14 先执行 2.1、2.2，再执行六对 2.3、2.2。完整轨迹有 7 次审查，最近轨迹只剩 6 次。时间 4 被第 101–109 行标作“初审／查看第 1 轮”，而 `native/internal/ring/step_dialogue.go:109-122` 按该时间定位第 2 轮，时间 14 同样被标成第 6 轮而打开第 7 轮。参见 req:backend/desktop-sessions#monitor-visit。
- R1 open: 只有可核实全量轮次时才标绝对序号，无法核实的访问可用时间标识。验证轨迹截断后的按钮、辅助标签和对话对应关系。

### F3 · major · desktop/workflow-host/launcherDiagram.ts:13
Evidence: `external.test.mjs:777-794` 已验证新宿主能提供 65 步，但有意省略图形采样。`native/internal/launcher/observatory_canvas.go:38,92-94` 把可选几何当作原版画布的必要条件。即使 WebView 可用，点击“原版画布”也只出现原生预览。小图 `observatory_diagram.go:101-102` 和展开降级页 `graph.go:12,33-44,50-51` 同时裁成最多 14 步，其余 51 步滚动也看不到。PRD 指定真实任务展开使用原版只读画布、回归长图滚动。
- R1 open: 将已验证的展示字段与可选几何采样分开。验证跨过阈值后，原版画布仍可查看首尾步骤、条件与真实连线，导航仍由原生复核。

### F4 · major · desktop/src/workflow/ring/surface/monitorCanvas.css:25
Evidence: PRD 要求尊重暂停状态。`native/internal/launcher/observatory_canvas.go:17-22,49-60,81-83` 的帧仅把当前暂停步骤映射为 waiting，未传递项目的暂停态。构建产物中 `.react-flow__edge .react-flow__edge-path` 的 640 ms 入场动画只受系统减少动态效果控制。系统正常动态效果下，打开已暂停项目的原版画布仍播放全部连线，播放期间暂停也无法停下。`TestFlowDrawingKeepsRealRoutesAndRedrawsInOrder` 仅验证小图的光带。
- R1 open: 暂停时跳过或结束原版画布额外添加的连线动画。验证初始已暂停及展示中切换暂停。

### F5 · major · native/internal/launcher/observatory_flow_motion.go:61
Evidence: `changed := !m.started || m.last != s` 把最近轨迹的数组位置当成访问身份。实际调用 `recentEvents`，为 2.2@2、2.3@3、2.2@4 补入 2.1@1，末次 2.2@4 的前驱仍是 2.3，位置却从 2 变为 3。第 69–70 行会重播同一来线，`observatory_chart.go:26-31` 还会把已滚到别处的长图拉回该卡。方案要求区分实际访问与刷新，req:backend/desktop-sessions#monitor-visit 也指出补回早期记录时应保持已确认的访问。
- R1 open: 使用已确认的时间、步骤及来线判断访问是否改变，独立刷新按钮所在位置。覆盖补回早期记录后长图保留手动滚动，不重播同一次来线。

## Rounds

### Round 1 — 2026-12-24
Diff: `a77d8be00e56a1548cd1ea17269f53c9efe08bf2` → `08097c86d83a990fd8893f47cb10fc5ab8b6e727`，与指定 `scope.diff` 逐字节相同，34 个文件。
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4, F5
Verified: none
Notes: 首轮无历史项。已核对 PRD、方案、check.jsonl 两项规范、AGENTS、完整指定差异及隔离树的相关调用链。`git diff --check` 通过。独立以合成记录调用 `recentEvents` 和 `ringVisits`，检查截断及补回早期记录。核对主会话的 Go、竞态、桌面端与 WKWebView 日志，未重复启动 App 或主机。未发现悬浮订阅或只读画布新增的跨任务读取路径。本轮仅写审查记录。
Verdict: red
主会话复核了滑动窗口、所选访问的到达线、几何被省略时的画布入口及动画控制。五项成立，保留原有只读边界，在下一轮前修正。

### F1 · 来线与悬停
- Fix1 fixed: `native/internal/launcher/observatory_streaks.go:38` 只点亮已走过且与选中访问匹配的来线。`native/internal/launcher/observatory_replay.go:88` 对实时与指定访问都按步骤和时间核对唯一性。悬停仍能临时预览相邻已走线。
  Proof: red first — `TestFlowNoArrivalWithoutEvidence` 在 `native/internal/launcher/observatory_flow_test.go:216`、`:220` 实测首访、过期、歧义访问在悬停前和移出后都点亮 0、2 号线，实时歧义点亮 2 号线。修复后四种情况都无光带，悬停 2.3 时只有 1、2 号线。定向测试连续三次通过，完整 launcher 测试及竞态检查通过。

### F2 · 最近访问的时间与对话
- Fix1 fixed: `native/internal/launcher/observatory_cards.go:100` 用实际执行时间标识最近访问。两条记录用能区分二者的短时间，较多记录可横向滚动。`:120` 的辅助标签和提示保留日期与毫秒，点击仍交由原生端核对当前任务、步骤和时间。
  Proof: red first — `TestFlowPicksShowAndOpenObservedTime` 在 `native/internal/launcher/observatory_flow_test.go:254` 对截断后的 12 条记录断言失败，第 2 和第 7 次审查显示为“查看第 1 轮”和“查看第 6 轮”。`TestFlowPairFitsBesideTitle` 在同文件 `:349` 实测初版全长时间在 1120、1440、3440 宽度下均遮掉第一个按钮的一部分。修复后两个短时间完整显示，标题留有空间，提示和辅助标签一致，截断后的首末审查按钮分别发出指向 2.2@4123 和 2.2@14123 的 visit。定向测试连续三次、完整 launcher 和 ring 测试、步骤对话导航及 launcher 竞态检查通过。

### F5 · 补回记录时保留访问与滚动
- Fix1 fixed: `native/internal/launcher/observatory_flow_motion.go:62` 依据来线两端与访问时间判断变化，独立刷新按钮的轨迹位置。长图只在访问改变时跟随。
  Proof: red first — `TestFlowBackfillPreservesArrivalAndScroll` 在 `native/internal/launcher/observatory_flow_test.go:303`、`:306` 实测补回 2.1@1 后纵向偏移从 400 变为 0，已画完的第 2 号线重新出现非零虚线偏移。修复后偏移保持 400，来线没有重画，按钮位置从 2 更新为 3。随后相同路径的新访问 2.2@6 会重画并滚入视野。定向测试连续三次通过，完整 launcher 测试及竞态检查通过。

### F3 · 长图保留真实步骤和条件
- Fix1 fixed: `desktop/workflow-host/launcherDiagram.ts:22` 让超过 64 步、128 条边或无法采样的图保留已有连线的展示字段和轮次。`native/internal/launcher/observatory_diagram.go:117` 让小图滚动全部步骤，按原始边次序核对端点后使用条件。`native/internal/launcher/observatory_canvas.go:39` 在同一核对通过后向只读画布发送展示帧，选步仍由原生端复核。
  Proof: red first — `desktop/workflow-host/external.test.mjs:796` 的 65 步用例修前断言缺少 diagram，实际为 undefined。`TestUnsampledFlowKeepsEveryCardAndVerifiedLink` 在 `native/internal/launcher/observatory_canvas_test.go:77` 修前只得到 14 张卡和 3 条边，预期 65 张卡和 4 条边。修后确认首尾卡可滚入视口，原版画布收到真实回线、条件、轮次及末步，允许选取索引 64 并拒绝 65。旧宿主与错配端点测试通过，另以合成的 129 条边及无效坐标检查无采样降级。

### F4 · 原版画布的暂停与减少动态效果
- Fix1 fixed: `native/internal/launcher/observatory_canvas.go:42,80` 独立传递并比较暂停状态。`desktop/src/workflow/ring/surface/monitorCanvas.ts:29` 在首次渲染与更新前设置状态，`monitorCanvas.css:26` 仅在未暂停且系统允许动态效果时启用连线入场动画。
  Proof: red first — `TestExpandedFlowPublishesPauseWithoutStepChanges` 在 `native/internal/launcher/observatory_canvas_test.go:150` 修前首帧应为暂停，实测 Rev=1、Paused=false。`desktop/src/workflow/ring/surface/monitorProjection.spec.ts:91` 修前依次收到三个空字符串，预期 true、false、true。修后同一画布按暂停、恢复、再暂停刷新，过期消息无效。内存构建核实产物中的媒体查询和暂停选择器。启动器全套测试、竞态检查、go vet、桌面端 49 项相关测试及两套类型检查通过。

## R2 · 复核 Fix1

### F1 · 小图来线与悬停
- R2 verified: `observatory_replay.go:88–105` 核对步骤和时间，`observatory_streaks.go:38–43` 只为已证实的来线或悬停预览绘制光带。复跑 `TestFlowNoArrivalWithoutEvidence`，首条、过期、歧义和实时歧义四种情形均通过悬停前后的断言。

### F2 · 最近访问的时间与对话
- R2 verified: `observatory_cards.go:96–139` 用时间标注访问，辅助标签和提示给出日期与毫秒。`TestFlowPicksShowAndOpenObservedTime` 与 `TestFlowPairFitsBesideTitle` 复跑通过，覆盖截断轨迹首末按钮的导航、三种屏宽的按钮位置和标签。

### F3 · 长图保留真实步骤和条件
- R2 verified: `launcherDiagram.ts:22` 在无采样时保留边元数据，`observatory_diagram.go:117–158` 与 `observatory_canvas.go:39–76` 使用全量步骤并校验端点。复跑 `TestUnsampledFlowKeepsEveryCardAndVerifiedLink`、`TestFlowKeepsObservedEdgesWithoutTrustedMetadata` 及展开画布用例通过，核实宿主 65 步用例和只读投影测试通过。

### F4 · 原版画布的暂停与减少动态效果
- R2 verified: `observatory_canvas.go:42,80` 传递暂停变化，`monitorCanvas.ts:29` 在渲染前设置暂停标志，`monitorCanvas.css:25–28` 同时检查系统动态效果与该标志。复跑 `TestExpandedFlowPublishesPauseWithoutStepChanges` 通过，核实 `monitorProjection.spec.ts:74–105` 的连续三帧、过期帧和动画条件断言。

### F5 · 补回记录时保留访问与滚动
- R2 verified: `observatory_flow_motion.go:62–75` 按来线与时间区分变化。`TestFlowBackfillPreservesArrivalAndScroll` 复跑通过，补回记录后偏移仍为 400，按钮更新且未重画来线，下一次同路径访问会重画。

## R2 · 新发现

### F6 · blocker · native/internal/launcher/observatory_canvas.go:70
Evidence: PRD 要求实时跟随只画对应来线。展开后的只读画布仅收到历史 Taken 与当前步骤，没有收到本次来线。以四条相隔一秒的 phase 命令 2.1 → 2.2 → 2.3 → 2.2 在内存中运行实际的 observedProgress、applyObservedProgress、takenEdges、reviewEdges、launcherDiagram，再按展示帧映射运行 monitorProjection、buildRoutes、buildEdges。未悬停或选中时，active 的连线为 `['2.1->2.2', '2.3->2.2#pass']`，应只有后者。`desktop/src/workflow/ring/surface/monitorProjection.ts:52` 保留全部历史，`src/client/ui/canvas/flow/buildEdges.ts:113–115` 和 `src/client/ui/show/ShowScene.tsx:231` 依据目标为 running 激活全部已走入边。`monitorProjection.spec.ts:6–22,39` 的复审帧也能复现。与 F1 已修复的原生小图分属两套绘制路径。
- R2 open: 将本次可核实的来线与历史已走线区分，保留历史显示。补测展开画布的普通视图和展示视图，复审只激活回线，无可靠前驱时不自动激活入边。

### F7 · major · native/internal/launcher/observatory_streaks.go:87
Evidence: PRD 要求首次展开和重画时依次显示卡片与连线。用宿主实际投影与采样处理顺序执行的 9.1 至 9.20，最新边为索引 18，有 72 个采样点。按 `observatory_flow_motion.go:14,88,102–106`，第 19、20 张卡分别在 1926、2033 ms 开始入场，末线在 2021 ms 开始绘制。光带的 reveal 却统一于 1286 ms 开始，1546 ms 已达到 1。第 97、111 行再次设置全局透明度覆盖了第 107 行按边计算的 halo，NSGo 0.7.0 的 `internal/driver/canvas.go:1441–1445` 明确 SetAlpha 替换当前值。因此 1600 ms 时已能看到光带在尚未绘制的末线上移动。现有 `TestFlowDrawingKeepsRealRoutesAndRedrawsInOrder` 只覆盖三步图，长图增长测试只断言最终透明度。
- R2 open: 让采样光带遵循对应连线的入场时序。补测长图首次显示和重画时，末线开始前光带仍隐藏，绘制完成后正常流动。

### Round 2 — 2026-12-24
Diff: `a77d8be00e56a1548cd1ea17269f53c9efe08bf2` → `c67677658da9513fb7442095b2fbb9905f36fe1c`，与指定 `r2.diff` 逐字节相同，隔离树 34 个文件逐一核对相同。
Reviewer: specrune-check
Candidate: red
New: F6, F7
Verified: F1, F2, F3, F4, F5
Notes: 未收到完整 hook 上下文，按指定任务路径读取审查记录、PRD、方案、check.jsonl、前后端规范和仓库约定。本轮仅追加审查记录。git diff --check 与 gofmt 检查通过。Prettier 仅在 external.test.mjs 的旧行报告格式差异。独立复跑 launcher 与 webstudio 的流程图、画布、目录、回溯、悬停定向测试通过。核对隔离构建与测试日志，桌面 345 项通过、1 项跳过，宿主 119 项通过，Go 全测、定向竞态及 WKWebView、Codex/DSH 集成通过。未启动 App 或使用真实会话数据。未发现新增的跨项目读取或写入权限。
Verdict: red
主会话确认，展开画布原先仅依赖目标运行状态和历史走线，确实无法区分复审来线。原生小图的光带在第九条之后仍沿用固定时间点，也需要修正。

### F7 · 原生小图的光带时序
- Fix2 fixed: `native/internal/launcher/observatory_flow_motion.go:31–37,123–133` 按每条线的绘制结束时间安排光晕与光带，保留原型的 107 ms 间隔、460 ms 绘制时长和光带层的最早出现时间。补回前驱或实时切换时只等待本次来线。`native/internal/launcher/observatory_streaks.go:87,97,115` 将同一显示条件用于采样光带和降级虚线。
  Proof: red first — `TestFlowStreakWaitsForItsWire` 在 `native/internal/launcher/observatory_flow_test.go:420` 的可见性断言修前失败。20 步图首绘与重画到 1600 ms，第 18 号线虚线偏移仍为 358，采样光带透明度分别已是 0.983 和 0.796。到 2400 ms，降级路径偏移仍为 11.76，光带透明度已是 0.058。补回前驱和实时切换 100 ms 时，采样与降级透明度分别为 0.949 和 1.000，以上均应为 0。修后 `:430,432,453,459` 均通过，两种路径已核实绘制完成后持续移动，悬停已完成的线不受本次来线限制，移出恢复，暂停时光带消失。定向测试连续三次、完整 launcher 测试、竞态检查和 go vet 均通过。

### F6 · 展开画布只跟随本次来线
- Fix2 fixed: `native/internal/launcher/observatory_canvas.go:44,79–86` 按已核实的当轮前驱选择唯一已走的执行线，只传来线索引。暂停、缺少前驱、记录过期、歧义、未走或仅排序时传 -1。`desktop/src/workflow/ring/surface/monitorProjection.ts:41,55` 保留历史走线，将本次来线单独投影为连线 ID 或 null。`src/client/model/liveEdge.ts:10` 统一普通画布和展示模式的自动点亮条件，`src/client/ui/canvas/flow/buildEdges.ts:115` 与 `src/client/ui/show/ShowScene.tsx:232,459` 均保留悬停及普通工作流未指定来线时的行为。
  Proof: red first — `native/internal/launcher/observatory_canvas_test.go:165,196` 的修前帧缺少来线字段，复审预期索引 2，无法确认时预期显式 -1。`desktop/src/workflow/ring/surface/monitorProjection.spec.ts:139` 的普通画布和展示模式修前均同时点亮 `2.1->2.2` 与 `2.3->2.2#pass`，预期只有后者。补测折行展示时 `:114,148–152` 也曾失败，来线已高亮但光带路径为空。修后以上断言、只改来访记录时的帧刷新、悬停移出还原及普通工作流兼容用例均通过。launcher 全测、定向竞态、go vet、桌面画布 13 项、两端类型检查和改动文件格式检查通过。中文区域下客户端与分层测试 537 项通过，默认 en-US 区域下未改动的 `tests/client/listView.spec.ts:86,121` 两项中文排序断言失败。

## R3 · 复核 Fix2

### F6 · 展开画布只跟随本次来线
- R3 verified: 已核对修前失败断言 `native/internal/launcher/observatory_canvas_test.go:165,196` 与 `desktop/src/workflow/ring/surface/monitorProjection.spec.ts:114,139–152`。`observatory_canvas.go:64–93` 只发布可确认的唯一执行来线，保留历史边，来线变化会发新帧。`monitorProjection.ts:41,55–56` 和 `WorkflowView.tsx:207–214` 把来线传至 `buildEdges.ts:115`、`ShowScene.tsx:232,459`。复跑原生测试通过，含首次、过期、歧义、未走、仅排序、暂停和并行边。独立在内存中沿 `monitorProjection`、`graph/load`、`buildRoutes`、`buildEdges` 连续更新 8 帧，共用缓存时复审仅点亮 `2.3->2.2#pass`，悬停移出后恢复，无来线或暂停均不自动点亮。已核实两种画布、折行光带及缺省行为的桌面测试通过。

### F7 · 原生小图的光带时序
- R3 verified: 已核对 `native/internal/launcher/observatory_flow_test.go:419–465` 的修前失败断言。`observatory_flow_motion.go:31–37,123–133` 按每条线的结束时间和来访动画进度控制显示，`observatory_streaks.go:87,97,115` 同时约束采样与降级路径。复跑 `TestFlowStreakWaitsForItsWire` 两条路径均通过。20 步图首绘和重画的末线在 1600、2400 ms 均未显示光带，画完后光带持续移动。补回前驱、切换来访、悬停移出和暂停的断言也通过。

### Round 3 — 2026-12-24
Diff: `a77d8be00e56a1548cd1ea17269f53c9efe08bf2` → `4aaad659e232840b6f02eae4fd3af3722fb2b5f9`，与指定 `r3.diff` 逐字节一致，隔离树 39 个改动文件均与该树一致。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F6, F7
Notes: 无自动注入，按指定任务路径先读账本，再核对 PRD、方案、check.jsonl 所列规范与仓库约定。F1–F5 的回归用例仍通过。独立复跑 Go 流程图、展开、目录、悬停、轨迹、斜视命中区域与预览取消测试，核对 32 种 `isLiveEdge` 输入组合。`git diff --check` 和 `gofmt -l` 通过。隔离日志显示插件 1377 项通过，桌面 348 项通过、1 项跳过，宿主 119 项通过，类型检查、Go 全测、竞态、go vet 与 WKWebView 集成通过。Biome 的 5 条警告都在未改动文件。主会话提供了 macOS 实机超宽屏项目入口、画布切换与缩放、选步、切轮及返回记录。另核对 `manual-live.log`、`ds-live.log`，8 次 Codex 和 4 次 DSH 悬停读取均有结果，缺少消息时显示说明。本轮未另启 App 或浏览器，仅追加此账本。
Verdict: green

主会话复核了本轮 39 个变更文件，确认 F1 至 F7 全部通过。3440 × 1304 的 macOS 桌面上，返回入口和项目名同一左沿，能返回目录。原版画布可切换流程与展示，缩放从 100% 到 83%，点击创建任务能查看对话，两次实现可分别选择。100 和 400 张卡片的浏览器场景各跑两次，平移和缩小后平移挂载变化均为 0，大图十项验收通过。

使用实际 Codex 会话和签名 App 内的宿主，通过原生控件测试悬停。首次读取约 5 秒，连续刷新四次后正常返回，之后悬停约 0.1 秒。使用隔离的 DSH 客户端和本地模拟模型连续执行实现、审查、修复、复审，核对四次消息均归属正确，失去绑定后不展示。另测得从预览点开完整对话或在完整对话切换轮次时仍重复解析大日志，每次约 5 秒，能正常完成。完整对话的增量读取单独跟进。
