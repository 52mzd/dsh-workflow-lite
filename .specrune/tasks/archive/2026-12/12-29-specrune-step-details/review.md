# Review ledger

## Findings

### F1 · blocker · src/sources/specrune/projection.ts:311-318

Evidence: 违反验收第 3、4 项和 req:backend/desktop-sessions#observed-trail。基线 `c662add:src/sources/specrune/task.ts:385` 会把非托管图中仅由文档补出的步骤也保存到 steps，旧记录没有 inferred 标记。使用 `desktop/workflow-host/fixture.mjs` 构造同代归档，version 6、signals 6、phase finish、无 currentStep，document 和 steps 同为 1.1、1.3、2.2、3.4，steps 每项仅有 id 和 title，savedAt 为 3500 毫秒，无会话。星环四卡均 pending、无访问。经典 run/list → run/load 却显示 4/4 done、8 条 start/done，时刻均为 3500 毫秒。`restore.ts:116-136` 将这些卡按保存时间推进，`desktop/workflow-host/follow.ts:182-186` 对相同输入要求有真实来源。
- R1 open: 统一历史来源判定。保留旧图的结构和可核实的记录，不能由无来源的旧文档卡或阶段预览补出执行。补多卡旧缓存及同图中部分记录带时间的回归。

### F2 · blocker · src/sources/specrune/steps.ts:653-658

Evidence: 违反验收第 2 项和 req:frontend/index#step-request。隔离归档指南为 1.1 Publish changes、1.3 Run deploy、1.4 Activate task、1.5 Backup database、2.1 Implement、2.2 Update readme、3.4 Finish。PRD 超过 800 字节，验收小节有勾选项，两份 jsonl 与 review.md 非空。只传同任务一次已确认的 task start，星环返回 1.1、1.3、1.5、2.2 均 inferred=true，唯一访问为 1.4。原始调用路径提前合成 1.5，绕过 `graph.ts:157-169` 的标题检查。`graph.ts:98-123`、`projection.ts:209-216` 也按默认编号把其他文档关联到无关自定义动作。
- R1 open: 按项目指南核验文档对应的步骤含义，覆盖原始调用、回执及历史恢复。自定义步骤保留真实访问和原文，不能把上述文件当作发布、部署、备份或更新说明的依据。

### F3 · major · desktop/workflow-host/taskDefinition.ts:36-45

Evidence: 违反 PRD 对文档推断注明来源的要求及 req:frontend/index#studio-mode-parity。使用标准指南、勾选验收项、两份非空清单，同代磁盘投影仅有带 at=100 的 1.4。重启后直接 graph/list → graph/load(view=progress)，未先调用 run/list。经典图将有回执的 1.4 和由文档补出的 1.5 同时标为「阶段预览 · 暂无执行记录」。星环中 1.4 recorded=true、1.5 inferred=true。再调 run/list 后重读经典图，1.5 变为「写清验收条件（推断）」。`taskArtifacts.ts:31-34` 不包含需要异步确认的 1.5，且此时没有实例提供状态。
- R1 open: 让只读详情沿用图解析时已核实的来源，直接打开进度图也能区分记录、文档和阶段预览，不依赖先打开实例列表。

### F4 · major · desktop/workflow-host/follow.ts:721-728

Evidence: 违反 req:backend/desktop-sessions#observed-trail 和 req:frontend/index#studio-mode-parity。隔离归档使用标准指南，只有托管 DSH 的 2.1，先 graph/list → graph/load(progress)，无 1.2。保持会话不变，在该任务新增非空 research/a.md 后重读，经典图正确增加 1.2 文档推断。清空文件再读，星环已无 1.2，经典图仍保留「根据任务内容推断 · 暂无执行记录」。此卡从未存在于旧投影或回执。`taskArtifacts.ts:66-69` 只检查新增提示，`follow.ts:825-838` 只把外部观察的提示加入刷新依据。
- R1 open: 托管实例应随文件材料撤回而重新核验，保留有独立旧图或记录支持的步骤。补先载入、后新增、再撤回且无新访问的回归。

## Rounds

### Round 1 — 2026-12-29
Diff: `git diff c662add 31f269e61145dc1c4d97e733405ed3ea976df291`
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4
Verified: none

- 独立执行 `git diff --check` 通过。核对工作树与指定 tree，包括 5 个新增文件的 blob。用 Node 24 在 desktop 运行 `nice -n 15 node --test --test-concurrency=1 --test-name-pattern='confirmed activation|research is|saved diagram' workflow-host/ring.test.mjs`，3 项通过。上列复现均使用同一离线宿主夹具的临时目录、合成事件及独立 HOME。
- 核对主会话提供的 candidate-*、go-source、go-tests、race-all、ring-corpus、final-view 和 full-* 日志。根测试 1458 项通过，桌面 648 项通过、8 项跳过。39 个归档的纯文档回放均为零访问，17 个含调研。类型检查、构建和原生回归记录未见新失败，lint 的 5 条警告位于此次 diff 外。未重复执行整包或启动可见应用。

Verdict: red

主会话核对后接受 F1 至 F4。源码和打包宿主分别复现 F1、F2。先保留旧图展示，按来源更正执行与推断，再核对直接打开进度图和托管实例撤回材料的表现。

- F1 离线投影补测。原生读入多条旧 DSH 记录时也按共享来源规则区分展示与可沿用的回执。
  Proof: `TestLegacyDSHLabelsDoNotBecomeReceipts` 修复前四张纯标题卡全部进入 History 和 Evidence。修复后四张卡保留，两个集合均为空。给 2.2 加真实时间并提供 PRD 后，History 只有 2.2，Evidence 只有 1.1 和 2.2。已用重新生成的临时投影运行该用例与原有阶段占位回归。
- 已按桌面 Prettier 折行 `reader.spec.js` 中的数组断言。未改断言内容。
- F1、F2 原生补测。离线投影与经典图共用已核实的激活依据。仅有 1.4 的标题或推断不能补出 1.5。
  Proof: `TestLegacyDSHLabelsDoNotBecomeReceipts` 在加入真实未计时激活回执、勾选标准和双清单后，原生图原先缺失 1.5。接入同一读取逻辑后，1.5 仅在真实激活分支作为推断出现。自定义指南测试与原有占位回归一并通过。

- F1 fixed：本地历史图保留旧节点和步骤表，只有可核实事件时间、明确来源、有效受管游标对应的回执表或已知只保存执行记录的版本才计入执行。仅有保存时刻的旧图不产生状态或流水。新缓存只保留原有历史结构和实际记录，文档提示在读取时重算。
  Proof: R1 树 `31f269e6` 上，`graphDerived.spec.ts` 的 signals 6 纯标题四卡断言应为 0 完成、实际 4，仅 2.2 有时间时应为 1、实际 4。无版本旧图的完成与执行阶段也错误生成了流水。`projections.spec.ts` 在修保存逻辑前将仅本次文档补出的 2.2 固化进旧图。修复后定向 13 项通过，前两例分别为 0/4 和 1/4，无推断节点已走边。保留旧受管回执与旧图独有节点，撤回评审文档后仍可回看 1.0 与真实 2.1。

- 主会话对 F1 至 F4 的整包补测。原始或已核实的激活只给标准「完成标准」关联 PRD。桌面旧用例的正例改用指南中的 Explore、Activate task 和 Completion criteria，并保留其他自定义标题、原有数量、时序和状态断言。
  Proof: 以相同的隔离工作区数据分别重放 R1 与修复版的解压包内置主机。四张旧标题卡从误报 4 步完成、8 条日志变成 0 步完成、0 条日志，其中单独补回 2.2 的时间只恢复 1 步完成。自定义项目由五张卡收敛为唯一有记录的 1.4。直接打开的 1.4、1.5 在载入实例前后均区分历史记录和文档推断。调研材料的新增和清空在直接读图、预先存在材料和打开后才新增三种路径均正确，重开后不复现。七项断言由 0/7 变为 7/7，源代码重放结果相同。

- F3 fixed：经典图直接打开时沿用本次解析确认的记录和验收依据。仅有旧图、文档推断、历史记录和阶段预览分别标注，运行中的实例保留原说明。
  Proof: 先红后绿。修复前 `desktop/workflow-host/ring.test.mjs:430` 的 `a confirmed activation receipt` 期望 1.5 为「文档推断」，实得「阶段预览 · 暂无执行记录」。补充的第 431 行断言也先因 1.4 缺少「历史记录」失败。修复后直接 graph/load 与恢复后 run/load 的来源一致，纯旧图中的 1.4 仍显示「历史图 · 暂无执行记录」且不补 1.5。
- F4 fixed：对所选托管任务核对文档提示和验收材料变动，重新打开进度图或实例时按独立投影和当前材料恢复。增量轮询沿用原有路径。
  Proof: 先红后绿。`desktop/workflow-host/ring.test.mjs` 中 `managed progress withdraws` 修复前清空报告仍得 [1.2, 2.1]，期望 [2.1]（原 476 行，现 484 行）。`managed criteria follow` 补齐 PRD 和双清单后 1.5 仍缺失（原 509 行，现 521 行）。修复后报告出现再清空，经典图和星环只保留 2.1，直接 run/load 同样撤回提示。逐个清空 PRD 或任一清单均撤回 1.5，旧图中的 1.3 与有记录的 1.4 保留，执行流水和原投影未因查看改变。桌面定向 15 项通过。

- F2 fixed（主会话整合）。原始命令、已保存回执和当前步骤共用项目指南中已核实的角色。主机与原生投影在显示文件、推断验收条件和连接资源时核对相同的步骤语义。确认执行过的自定义步骤仍保留原文。
  Proof: R1 安装包内置主机的自定义指南回放，只有 1.4 的真实访问却出现 1.1、1.3、1.5、2.2 四条无关文档提示。修复版解压后用同样的路径和资料重放，只显示 1.4。桌面 customGuide.test.mjs 追加真实 1.5 后保留「Backup database」，不套用标准产物。原生 TestCustomGuideArtifactEvidence 三种来源、经典图与星环回归全部通过。

- F1 补充定位，修复处为 `src/sources/specrune/projection.ts:328-366`。
  Proof: 先红后绿。整包重放脚本 `temp-host/check-findings.mjs:29,118` 的两项在第 121 行汇总断言。修复前 4/4 误作完成，修复后分别是 0/4 和 1/4。仓库断言见 `tests/host/graphDerived.spec.ts:1261-1269`、`native/internal/projection/projection_test.go:310-317`。
- F2 补充定位，修复处为 `src/sources/specrune/graph.ts:137-157` 和 `src/sources/specrune/projection.ts:210-219`。
  Proof: 先红后绿。整包重放脚本 `temp-host/check-findings.mjs:33` 在第 121 行汇总断言。修复前误补 4 项，修复后只有 1.4。仓库断言见 `desktop/workflow-host/customGuide.test.mjs:51-69`、`native/internal/projection/custom_guide_test.go:38-51`。

### Round 2 — 2026-12-29
Diff: `git diff c662add bf7b5a15da6134c511f2efd4172b9f4f317cc93a`，先核对 `31f269e61145dc1c4d97e733405ed3ea976df291` 至本轮树的修复。
Reviewer: specrune-check
Candidate: red
New: F5
Verified: F1, F2, F3, F4

- F1 R2 verified：`src/sources/specrune/projection.ts:328-366` 与 `restore.ts:116-135` 以核实的记录推进状态。对照 `tests/host/graphDerived.spec.ts:1261-1269` 和 `native/internal/projection/projection_test.go:310-317`。旧版四张标题卡均保留且无流水，单独提供 2.2 时间时只有 2.2 完成。
- F2 R2 verified：`src/sources/specrune/graph.ts:137-157`、`projection.ts:210-219` 按项目定义判断文档。独立复跑 `desktop/workflow-host/customGuide.test.mjs:51-69`，标准激活加文件只显示 1.4，显式 1.5 保留自定义标题。原生对照见 `native/internal/projection/custom_guide_test.go:38-51`。F5 另记非显式命令对执行记录的影响。
- F3 R2 verified：`desktop/workflow-host/ring.test.mjs:417-442` 通过。直接读图和先读实例时都区分历史记录 1.4 与文档推断 1.5，只有旧图时不补验收执行。
- F4 R2 verified：`desktop/workflow-host/ring.test.mjs:473-492,510-532` 通过。托管图随报告及三份验收依据的增删更新，独立旧图节点及历史流水保留。新旧整包各七项断言由 0/7 变为 7/7，已逐项对照修复者的 Proof 和重放脚本。
- 固定树的 87 个变更文件与复审开始时工作区的对应文件哈希相符，`git diff --check` 通过。Node 24.24.0 在 desktop 下隔离运行 `nice -n 15 node --test --test-concurrency=1 --test-name-pattern='confirmed activation|managed progress|managed criteria|raw task start|archived DSH snapshot|saved diagram|research is' workflow-host/{customGuide,ring,external}.test.mjs`，7 项通过。
- 已复核 `$TMPDIR/wl-evidence/` 下的 `temp-host/check-findings.mjs:29,33,65,73,98,118,121`、`red-more-packed.log`、`green-all-packed.log`、`combined-final-fixtures.log`、`packed-{archives,group,old}.log`、`current-cli-packed.log`、`full-{corpus,runs,ui,scenes}.log`、`final-view.log`、`new-*.log`、`go-{source,tests}.log`、`race-all.log`。39 个归档纯文档回放没有访问，17 个含调研。四端的旧图、加入记录、重开、撤回均依次显示 8、9、9、8 步。根测试 1468 项通过，桌面 651 项通过、8 项跳过。构建、类型检查、原生及离线验证未见新失败，lint 有 5 条既有警告。未重复重型构建，未启动可见应用或读取日常会话。

### F5 · blocker · desktop/workflow-host/follow.ts:271-284,331-357

Evidence: 违反验收第 2 项、设计中按项目定义恢复步骤的约束及 req:backend/desktop-sessions#observed-trail。`src/sources/specrune/stepDefinitions.ts:32,46-54` 本轮支持编号紧接中文。对无显式编号的命令，`src/sources/specrune/steps.ts:96-104,482-485` 仍把启动固定映射为 1.4。桌面回调仅用 `defined.has(id)` 确认编号存在，随即添加访问，再将返回的命令信号加入已核实执行集合。

- R2 open：用 `$TMPDIR/wl-evidence/validation/desktop/workflow-host/fixture.mjs` 的独立 HOME 和临时项目复现。创建 `.specrune/tasks/archive/2026-12/sample/task.json`，正文为 `{"title":"Build","status":"completed"}`。项目 `.specrune/workflow.md` 仅两行 `#### 1.4备份数据库` 和 `#### 3.4 Finish`。按 `customGuide.test.mjs:39-50` 的方式从目录 stat 计算 generation，令 ref 为上述归档目录，唯一外部会话为同项目 Codex，scoped 为 true，唯一调用为 `{tool:'exec',command:'specrune task start sample',at:Date.now()}`，无投影、文档或其他回执。
- 实得 `launcher`（ring=true、live=false）的唯一卡为「1.4 备份数据库」，status=done、recorded=true、inferred=false，visits 有一条 1.4 command。`graph/list` 后按 name、sourceKey 读 `graph/load(view=progress)` 显示「会话记录」，`run/list` 后 `run/load` 显示 1.4 done、round=1，开始和完成时间均为启动命令的时刻。另设 `#### 1.1发布页面`、`#### 1.3推送生产`、`#### 2.2更新说明`，在启动后分别写入该任务 prd.md、执行 add-context、写入 review.md，三个自定义操作也都被标记完成。复现使用内联 Node 脚本，未额外写入证据文件。
- 预期仅启动任务不能证明备份数据库或其他自定义操作已经执行。请在非显式信号进入访问、记录和状态前核对项目角色，覆盖原始命令及文件信号。已独立运行两个正对照，显式 `specrune context --mode phase --step 1.4` 在自定义指南下仍应保留 phase 访问，标准 `#### 1.4 激活任务` 的 task start 仍应保留 command 访问。

Verdict: red

主会话核实 F1 至 F4 已解决。复现并接受 F5。用第 2 轮解压包测试，仅有启动命令也会把「备份数据库」记为已完成，并产生一次访问。只写 PRD、执行 add-context 和写审查报告也能使三个意义不同的自定义步骤显示已执行。将核对非显式信号对应的项目步骤含义，保留明确的步骤编号、直接回执和真实访问。

- F5 fixed。主会话、子会话和观察快照在访问回调与去重前，先按完整项目指南核对命令、文件写入、技能、派发及回滚对应的步骤。显式阶段仍用项目编号。派发的确认标志随原事件传递。实现见 `src/sources/specrune/projection.ts:115-138`、`steps.ts:426-503,677-729` 和 `signals.ts:434-451,493-550`。
  Proof: 先红后绿。R2 树的原始解析在 `tests/host/implicitSteps.spec.ts:64` 期望零步骤、零访问，实际误收 12 步并产生访问。第 111 行把实现误判为修复且丢失派发标志，第 139 行将 TDD 激活映射为 1.4。`tests/host/specruneTask.spec.ts:765` 期望仅显式 2.1 运行，实际 1.0、1.4、2.1、2.2 全部完成。修复后四项均通过。第 65、74、96、140 行的对照保留自定义显式编号、标准激活、子会话来源与时间，以及 TDD 实现派发。单线程定向 10 个文件共 394 项通过，根类型检查与改动文件 Biome 检查通过。

- F5 fixed（桌面与原生）。`desktop/workflow-host/follow.ts:252-275,600` 向命令解析传入本项目指南，并与直接回执分开核对。原生侧保留从命令推导的来源，归档预备创建仍不伪造对话或时间。
  Proof: 修复前 `desktop/workflow-host/customGuide.test.mjs:118-121` 预期没有访问，实际启动命令留下 1.4、清单写入留下 1.3 等访问。`native/internal/projection/custom_guide_test.go:68` 原生投影也把 5 个自定义操作判为执行。修复后均通过，第 153、162–163 行核对重开后显式 1.3、1.4 仅保留各自时间。第 2 轮解压包的 5 个自定义场景全部复现错误。用本轮解压包重放相同请求，启动、写文件、创建提交归档、无标题四组均无访问、记录、完成或记录标记。混合组只保留最后明确执行的 1.4 及其时间。
  Proof: `native/internal/evidence/relay_session_test.go:505-511`、`native/internal/follow/observation_test.go:26,35`、`native/internal/webstudio/archive_history_test.go:97` 先因命令来源丢失而失败，保留该标志后通过。另用临时 Go overlay 在归档集成夹具里把 1.0 改作上线，仅撤去 `native/internal/follow/observed.go:227` 的来源标记后，工作台和星环都错列 1.0、2.1、2.2，恢复后两处都只列 2.1、2.2。
  Proof: `native/internal/follow/receipt_order_integration_test.go:97,103` 在含旧标题 1.1 Plan 的指南中漏掉 DSH 需求探索，Pi 和 OpenCode 各 2 项失败。`tests/host/implicitSteps.spec.ts:145,149` 正例先得到空访问。补齐 `src/sources/specrune/projection.ts:117` 的旧版整词匹配后，6 项跨端排序用例和 6 项解析用例通过。Plan deployment 仍无记录，旧称仅用于真实会话信号，未扩展文档推断或预设识别。

### Round 3 — 2026-12-29
Diff: `git diff c662add 1e90f9355391ad54a476d25175f8843ae1eb58bb`，先核对 `bf7b5a15da6134c511f2efd4172b9f4f317cc93a` 到本轮树的 27 个文件。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F5

- F1 至 F4 已在 R2 verified。本轮重跑旧图、直接加载、文档语义及撤回材料的回归，并核对 `final7-packed.log` 七项断言，未见复发。
- F5 R3 verified。核对 `src/sources/specrune/projection.ts:115-138`、`steps.ts:426-503,677-729`、`signals.ts:434-451,493-550`、`reportedSteps.ts:8-20` 和 `desktop/workflow-host/follow.ts:260-275,596-606`。命令、写入、技能和派发在生成访问前核对项目指南。直接回执及明确指定的编号保留。独立读取本项目指南，14 项均能匹配不同预设。合成启动及显式 1.4 两次调用，标准「激活任务」保留两次访问，「备份数据库」及无标题均仅有显式访问，时间取第二次调用。
- F5 Proof 对照 `tests/host/implicitSteps.spec.ts:64-149`、`tests/host/specruneTask.spec.ts:765`、`desktop/workflow-host/customGuide.test.mjs:118-163` 和 `native/internal/projection/custom_guide_test.go:68-80`。复核 `$TMPDIR/wl-evidence/` 中的 `temp-host/implicit.mjs`、`red2-implicit.log`、`green3-implicit.log`、`f5-red-{desk,native}.log`。整包五组中，启动、文件、生命周期及无标题四组不再产生执行，混合组仅保留显式 1.4。核对 `plan-{red,green}.log` 与 `packed-plans.log`，跨端排序六例和旧标题正反四例通过。
- 核对 `native/internal/follow/observed.go:227`、`upstream.go:404`、`monitor.go:206-209` 和 `$TMPDIR/wl-native-f5/{red,red-transport,green,archive-mutation,archive-restored}.log`。归档创建信号缺失来源标记时两种视图都错误纳入自定义 1.0，恢复标记后只保留有依据的 2.1、2.2。
- 固定树 95 个变更文件含新增文件，逐一比对工作区哈希一致。`git diff --check` 及 `node internal/projection/build.mjs --check` 通过。使用 Node 24.24.0 和独立 HOME 的桌面宿主夹具，单线程完整复跑 `customGuide` 和 `taskDefinition` 九项，另复跑 `ring` 与 `external` 六项。
- 对照 `packed-{old,archives,group}.log`、`current-cli-packed.log`、`full-{runs,ui,scenes}.log`、`final-view.log`。39 个归档纯文档回放均无访问，17 个有调研，历史与完整流程来回切换为 5、14、5 步。四端旧图随补入、重开和撤回回执依次为 8、9、9、8 步，访问数为 0、1、1、0。核对双语预设、模板重开、普通工作流和用户自行改写的用例。
- 核对构建、类型、打包、离线验证及 `go-{source,tests}.log` 和 `race-all.log`。桌面 652 项通过、8 项跳过。根测试空家目录 1474 项通过、1 项条件跳过。补入 39 份隔离投影后，`derivedInvariants` 通过，另有两次全测在本次未改动的 `tests/host/triggers.spec.ts:742` 重测时间断言失败。`last-conditional.log` 单独复跑这两份文件 23 项均通过。Biome 的 5 条警告均在改动范围外。本轮未启动可见应用，未读取个人会话，只追加本复核记录。

Verdict: green

主会话确认第 3 轮独立复核结论。F1 至 F5 均已核实，没有未处理阻塞项。验收的工作树与复审时相同。核对过根目录与桌面端全测、原生回归、隔离浏览器和解压包读图结果。细节见 `verification.md`。
