# Review ledger

## Findings

### F1 · blocker · native/internal/follow/receipt_source.go:275

Evidence: 验收 2、4 及 req:backend/desktop-sessions#receipt-source 要求当前指针有效。上游 localr10 的 `session_pending.go:79` 和 `active.go:762` 会排除迁移、取消或回滚中尚未确认的旧指针。用真实 CLI 创建两份绑定及回执，按上游格式给 Pi 的当前文件版本加上 `.runtime/sessions.pending.json` 标记。真实 `task current` 对 Pi 退出 1，OpenCode 正常。候选仍返回 2 个 LiveBindings、2 项活动和 2 个派生实例。探针 `pending.json`。

- R1 open: 原生观察只核对指针正文，尚未排除变更未确认的版本。需在初读和发布前排除该绑定，不能改写指针或执行恢复。保留无关的正常会话。

### F2 · blocker · native/internal/receipts/reader.go:144

Evidence: 验收 3、4 及上游 v1「快照和增量」要求同一 epoch 内拒绝回退水位。使用真实 CLI，在同一 Reader、同一工作树内取 seq 30 的快照，停止两份绑定并读至 32。临时移走信号文件，查询一次得到零绑定，再原样放回 seq 30。读者报告 `before=30 stopped=32 resumed=30 err=<nil> sameEpoch=true`，两个已经停止的来源及两个旧实例均重新出现。探针 `rollback.json`。

- R1 open: 信号暂时缺失或不可核实时清空了防回退依据。对仍然在观察的同一物理工作树，丢弃可见内容后仍需拒绝同代较旧的快照。显式释放、合法新代与短时读取失败需区分。

### F3 · blocker · native/internal/webstudio/service.go:162

Evidence: 验收 4 与设计的「绑定改变后重新核对再发布」。在真实打包工作流服务 `run/list` 的响应返回到工作台之前，给该 Pi 运行追加 stop。此时活动查询已为零，但同工作区的首次响应仍有 1 个实例，下一次才为 0。探针 `studio_real.json` 的 `TestReviewStudioRealLateStop`。窗口的 `window.go:244` 仅比较工作区对象。

- R1 open: 工作台对耗时的只读工作流响应缺少发布前的来源确认。需拒绝已停止、已换绑或已撤权的回执参与的旧投影，且不能重放有副作用的请求。

### F4 · major · native/internal/follow/receipt_feed.go:99

Evidence: 验收 4、5 和 req:backend/desktop-sessions#receipt-source 要求带裁剪的窗口只能保留仍可见的步骤。用现有 `receiptProject` 构造同一 Pi 运行的 2.1、2.3 和新心跳，在浮窗投影期间裁剪 2.1。重读得到只有 2.3 的报告，但 `ReceiptsCurrent` 仅比较运行集合及最新来源的状态、宿主、步骤和轮次，浮窗仍交付含 2.1、2.3 的旧响应。星环使用同一校验。探针 `studio.json` 的 `TestReviewStudioClipped`。

- R1 open: 发布前需核对各选定来源的可见回执事实及进度。稳定运行标识仍应保持稳定，避免每次普通心跳都重新建立订阅。

### F5 · major · native/internal/receipts/state.go:165

Evidence: 验收 2、4 及上游 v1「记录缺失时的连续性」明确同一有效绑定重复启动保留原运行。真实 localr10 在双会话均有有效心跳、已获复审结果时，再次执行 Pi 的 `task start <原任务> --allow-empty-context`。新增 seq 31 的 bind 与旧运行相同，原生层却把 Pi 标为 changed，两份绑定与实例都降为一份。探针 `repeat.json`。

- R1 open: 同运行的新 bind 没有进入指针时序核对，`receipt_source.go:293` 将合法刷新视为旧运行。需区分重复确认与新绑定，不能用 bind 替代心跳、刷新活动有效期或绕过未确认的指针变动。

### F6 · major · native/internal/follow/receipt_source.go:293

Evidence: 验收 2 和上游 v1 对任务目录别名的约束。在本机大小写不敏感卷，用真实 localr10 将两个小写目录通过大写任务名启动。两份 `task current` 均成功返回大写拼写，CLI 的 bind、active 和 guide 均规范为磁盘真实小写目录名。Go `LiveBindings` 得到空映射。探针 `alias.json`。

- R1 open: 指针与回执直接按字符串比较，且 `receipt_feed.go:48` 同样要求目录拼写一致。应依据已核实的物理目录身份关联规范引用，同时保留对不同物理目录、同名重建、会话键大小写错配的拒绝。

## Rounds

### Round 1 — 2026-12-26

Diff: `stage` 相对 `evidence-tree` 的 44 个文件，独立重建的 SHA-256 为 `403aac923e20723c10ff0965d11de390233c7b79d1b0211e5587b6a654faf049`。
Reviewer: specrune-check (evidence_check_one)
Candidate: red
New: F1, F2, F3, F4, F5, F6
Verified: none
Checks: 已读 PRD、设计、清单、验收记录、check.jsonl 引用、本仓与上游桥接契约、localr10 v1 文档和示例。标准样例与测试副本 SHA-256 一致。六包 `go test -count=1 -v -tags=upstream` 通过 349 个顶层测试，另 10 个依赖本地安装配置的用例按条件跳过。六包 `go vet -tags=upstream`、gofmt、工作流服务类型检查、变更文件 Prettier 与 40 个 Node 用例通过。仅另加临时测试探针，未改候选文件。

复验探针位于 `/private/tmp/evidence-check.sjhnLX`，日志同名。以 `/private/tmp/wl-bridge.8BGlh9r7/stage/native` 为工作目录，使用同级工作区中的 `localr10/bin/specrune` 和 `bridge-pack3-node/node`，仅在临时目录模拟宿主通知。以下命令对本轮冻结版本运行，下一轮应使用正式回归用例。

```sh
Q=/private/tmp/evidence-check.sjhnLX
T=/private/tmp/wl-bridge.8BGlh9r7
export WL_TEST_RECEIPTS_CLI="$T/localr10/bin/specrune" PATH="$T/bridge-pack3-node:$PATH"
for casefile in pending rollback repeat alias
do
  go test -count=1 -tags=upstream -vet=off -overlay="$Q/$casefile.json" -run '^TestReceiptCLIBindingsAndUpstream$' -v ./internal/follow
done
go test -count=1 -tags=upstream -overlay="$Q/studio_real.json" -run '^TestReviewStudioRealLateStop$' -v ./internal/webstudio
go test -count=1 -tags=upstream -overlay="$Q/studio.json" -run '^TestReviewStudioClipped$' -v ./internal/webstudio
```

主会话复核冻结差异、两端 CLI 结果及六项隔离探针，同意 F1–F6。保留会话独立性、拒绝回退和发布前重验均属本任务范围。

Verdict: red

### F2 · 读取器在信号恢复后核对水位

- Fix1 fixed: `native/internal/receipts/reader.go:141–155,178–190,220` 在原观察者内清空可见事件和游标，保留工作树、仓库、代次、水位、裁剪边界及最多 256 个进程内事件摘要。`window.go:110–155` 让恢复快照与普通增量遵守同一边界，拒绝同代回退、重叠冲突和空代次重置。完整新代次可重建，显式释放后可选择替换的物理工作树。待复审。
  Proof: red first — 修复前在 `stage/native` 执行 `go test -count=1 -run '^TestReaderRejectsRollbackAfterSignalLoss$' -v ./internal/receipts`，`native/internal/receipts/reader_test.go:162,175`（现 `:165,178`）预期 `seq=0, ErrInvalid`，实际分别为 `seq=2 events=2 err=<nil>` 和 `seq=3 events=2 err=<nil>`，已停止记录回退、同序 stop 被替换为 active。修复后同一测试及 `:213` 并发与工作树更换测试通过，`go test -race -count=1 -tags=upstream -v ./internal/receipts` 27 项通过，`go vet -tags=upstream ./internal/receipts` 与格式检查通过。按 R1 的 `rollback.json` 命令复跑真实 localr10 得到 `before=30 stopped=32 resumed=0 err=无法核实工作流回执`，无绑定恢复。见 `$T/evidence-F2-{red,targeted,race,probe}.log`。

### F3 · 工作台发布前复核

- Fix1 fixed: `native/internal/webstudio/service.go:99–110,161–205` 识别工作流服务接受的字符串和对象两种目标，读取派生图、实例和相关资源后重新检查工作区和参与投影的回执。失效时丢弃旧响应，不重放请求，写操作仍返回原确认。工作台任务列表也在返回前检查。待复审。
  Proof: red-first。修复前 `native/internal/webstudio/receipt_publish_upstream_test.go:64` 在真实打包服务返回后追加停止事件，断言失败为 `run/list published a stopped instance or replayed the request 1 <nil>`。`receipt_publish_test.go:68`（现 `:69`）在停止、换绑、禁用和撤权后均收到旧投影。修复前后在 `stage/native` 执行 `go test -tags=upstream -count=1 -v -run '^Test(StudioReceiptPublication|ReceiptClippedBeforePublication|ReceiptFactsAcrossClients|StudioReceiptRealLateStop)$' ./internal/webstudio ./internal/follow`，修后全部通过。过期响应已拒绝，再查为零实例，`run/bind` 只执行一次并保留确认。见 `$T/studio-f34-{red,verified,probes}.log`。

### F4 · 同一运行内的可见回执

- Fix1 fixed: `native/internal/follow/upstream.go:44–45` 与 `receipt_feed.go:26–32,65–84,107–140` 分开保留稳定来源标识和不对外发送的进度摘要，逐来源核对状态、步骤、访问时间、顺序、结论与轮次。一次复核只取一个工作树窗口，普通心跳不改变摘要。浮窗命中缓存和新投影均检查，见 `webstudio/launcher_watch_read.go:129,159`。星环的列表、缓存与发布检查见 `ring/catalog.go:233`、`ring/snapshot.go:127`、`ring/service.go:201`。待复审。
  Proof: red-first。上述同一命令修前在 `native/internal/webstudio/receipt_publish_test.go:114,128,150`（现 `:115,129,151`）分别报 `studio published clipped history`、`monitor published clipped history`、`ring published clipped history`，含两种缓存命中。`native/internal/follow/receipt_current_test.go:35`（现 `:40`）报 `accepted stale status for an earlier source`。修后同一命令及 R1 的两份 studio 探针均通过，裁剪后只保留 2.3。另执行 `go test -count=1 -tags=upstream ./internal/follow ./internal/webstudio ./internal/ring`，三包通过，覆盖离线清除及双任务单次复核。三包定向竞态、`go vet -tags=upstream` 与 gofmt 检查通过。见 `$T/studio-f34-{red,verified,green,probes,all,race,vet}.log`。

### F1 · 只排除待确认的会话指针

- Fix1 fixed: `native/internal/follow/receipt_source.go:224–247,323–328`、`receipt_pending.go:26–81` 检测待确认标记，核对前后检查目录、标记、指针文件身份与内容、任务代次和心跳。仅有标记且存在有效候选时，`native/internal/receipts/current.go:21–112` 在原观察者的可取消、限时批次内，以核实的 CLI 和精确会话键运行 `task current --json`，逐项核对来源和任务，前后重验窗口及信号。观察者不解析私有存储或标记，不恢复指针。待复审。
  Proof: red-first。沿用 R1 的 `stage/native` 目录和 localr10 环境，修复前 `go test -count=1 -tags=upstream -run '^TestReceiptCLIBindingsAndUpstream$' -v ./internal/follow` 在 `native/internal/follow/receipt_integration_test.go:272` 报 `unconfirmed pointer selected or peer lost: bindings=2 activity=2 derived=2`。修复后同命令与 R1 的 `pending.json` 均通过，Pi 的 current 退出 1，OpenCode 的绑定、活动、实例各保留 1，发布前复核和指针未改写断言通过。补充用例见 `receipt_source_test.go:421–502` 与 `receipts/current_test.go:16–94`。日志见 `$T/receipts-red-f1-f5-f6.log`、`$T/receipts-recheck-pending.log`。

### F5 · 重复确认保留原运行和心跳期限

- Fix1 fixed: `native/internal/receipts/state.go:16,168–171` 单独记下同一运行的绑定时间。`native/internal/follow/receipt_source.go:318–322` 允许已确认的指针刷新，保留活动排序、心跳、评审访问和轮次。未确认改写、新运行与已退役运行仍不能继承旧进度。待复审。
  Proof: red-first。修复前 `go test -count=1 -tags=upstream -run '^TestReceiptCLIBindingsAndUpstream$' -v ./internal/follow` 的 repeat 在 `native/internal/follow/receipt_integration_test.go:283`（现 `:286`）报 `idempotent start dropped current run: bindings=1 derived=1`。修复后同命令保留两份绑定及实例，原实例 ID 和第二轮复审记录均保持稳定。R1 的 `repeat.json` 复跑报告 `last: 31 bind previous seq=30, sameRun=true`，`go test -count=1 -run '^TestStreamsRepeatBindOnlyRefreshesBinding$' ./internal/receipts` 对应 `state_test.go:344–370` 的过期、换绑和迟到事件断言通过。日志见 `$T/receipts-red-f1-f5-f6.log`、`$T/receipts-recheck-repeat.log`。

### F6 · 核实任务别名的物理目录

- Fix1 fixed: `native/internal/follow/receipt_source.go:114–123,318–328` 对大小写别名分别打开指针和回执引用，核对物理目录哈希及含创建时间的代次后采用 CLI 返回的实际目录拼写。会话文件仍按精确键匹配。待复审。
  Proof: red-first。修复前 `go test -count=1 -tags=upstream -run '^TestReceiptCLIBindingsAndUpstream$/^alias$' -v ./internal/follow` 在 `native/internal/follow/receipt_integration_test.go:320`（现 `:323`）报 `physical task alias lost its canonical binding: bindings=0`。修复后同命令和 R1 的 `alias.json` 均通过，两个大写指针正确关联小写实体。补充 `receipt_source_test.go:504–555` 的实体比对及无关目录反例。当前卷不区分大小写，区分大小写时的同名双目录分支留给相应卷运行。日志见 `$T/receipts-red-f6.log`、`$T/receipts-recheck-alias.log`。

F1、F5、F6 共同复测在 localr10 与 localr11 上分别执行 `go test -count=1 -v -tags=upstream ./internal/receipts ./internal/follow`，各通过 63 项顶层测试。localr11 的 `go test -count=1 -race -tags=upstream -run '^(TestConfirmSessionsRequiresSameObservation|TestCurrentRequiresExactSession|TestStreams.*|TestReceipt.*|TestPendingReceipt.*)$' -v ./internal/receipts ./internal/follow` 通过 28 项，`go vet -tags=upstream ./internal/receipts ./internal/follow` 和 gofmt 检查通过。日志见 `$T/receipts-f1-f5-f6-r{10,11}.log`、`$T/receipts-race-f1-f5-f6.log`。

### R2 · 复核首轮修复

逐项对照六条 Fix1 的 Proof 文件位置和失败断言，核对了 `receipts-red-f1-f5-f6.log`、`receipts-red-f6.log`、`evidence-F2-red.log`、`studio-f34-red.log`，并在当前冻结版本重跑对应回归。

- F1 R2 verified: `TestReceiptCLIBindingsAndUpstream/pending` 与待确认指针、同一观察者、精确会话键回归通过。Pi 指针待确认期间，OpenCode 保留绑定、活动、实例及复审记录，发布前也排除了旧 Pi 版本。
- F2 R2 verified: `TestReaderRejectsRollbackAfterSignalLoss` 通过。清除展示后继续拒绝同代水位倒退、同序事件替换和已裁剪前缀，另核对合法新代次及显式释放的分支。
- F3 R2 verified: `TestStudioReceiptRealLateStop` 和 `TestStudioReceiptPublication` 通过。停止、换绑、禁用或撤权后拒绝耗时读取返回的旧投影，写请求只执行一次。
- F4 R2 verified: `TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients` 和 `TestReceiptBatchCurrent` 通过。浮窗、工作台、星环及缓存分支均复核可见访问和其他参与会话的状态，普通心跳保持来源标识。
- F5 R2 verified: `TestReceiptCLIBindingsAndUpstream/repeat` 和 `TestStreamsRepeatBindOnlyRefreshesBinding` 通过。同运行重复启动保留原实例和轮次，心跳期限未延长，换运行不会继承旧状态。
- F6 R2 verified: `TestReceiptCLIBindingsAndUpstream/alias` 和 `TestReceiptTaskAliasRequiresSameDirectory` 通过。另核对主会话提供的 `evidence-casesensitive2.log`，独立大小写敏感卷上同名异大小写的不同目录也已覆盖。

### F7 · blocker · native/internal/receipts/state.go:207–212

Evidence: 验收 3、`req:backend/desktop-sessions#receipt-source` 与 v1 要求按项目定义校验步骤，评审还需匹配的账本结论。上游内置 TDD 模板的 2.2 是实现、2.4 是评审、2.5 是修复，见 localr11 的 `core/internal/specrune/workflowtemplates.go:261,271,293`。在双宿主真实 CLI 夹具内切换到该模板，`tdd.json` 中 2.2 工具成功后两项实例均缺失，2.4 账本红灯第一轮时绑定已是 review-red 但实例仍为零，2.5 后为两项，2.4 账本绿灯第二轮后又消失。`tdd_no_review.json` 中只上报 2.4 和 2.5 的普通工具成功，完全没有评审事件和账本结论，`run/load` 却把 2.4 计为第 1 轮并从 running 变为 done。

- R2 open: Go 将 2.2 固定作为评审步骤，`desktop/workflow-host/follow.ts:465–476` 丢弃其他编号的结论后又因结论不符撤掉整个来源，`desktop/workflow-host/reviewReplay.ts:25–38,52,74` 也固定了编号。需按实际工作流区分普通工具与评审，保留已核实的结果，避免把无账本的普通调用变成评审轮次。回归同时覆盖默认模板和内置 TDD 模板。

### F8 · blocker · desktop/workflow-host/follow.ts:477–481

Evidence: 验收 3 要求终态优先于迟到事件，设计要求分开核验活动与执行进度。`late_unscoped.json` 在默认模板下用真实 CLI 令 2.1 工具成功，发起一个无步骤工具，再让 2.3 工具失败，最后补到先前无步骤工具的成功结果。绑定状态从 succeeded 到 failed 再到 active，工作流服务 `run/load` 中 2.1 从 running 变为 done，又变为 running。最后一次结果没有步骤，期间没有再次执行 2.1。`unscoped.json` 在失败后新发无步骤工具也能复现。

- R2 open: `native/internal/receipts/state.go:207–210` 将无步骤工具成功转为 active，工作流服务随后把历史末次成功步骤设回当前步骤。应保留已确认的历史，避免用无阶段的活动信号恢复已结束的步骤，并覆盖失败之后旧请求迟到的次序。

### Round 2 — 2026-12-26

Diff: `stage` 相对 `evidence-tree`，按 `evidence-r2.paths` 独立重建 52 个文件，复核前后与 `evidence-r2.diff` 逐字节相同，SHA-256 为 `2b91aaf7655da1f19ccf5d6b244121eaae82a831f43f72b7832331e7ad4f8201`。
Reviewer: specrune-check (evidence_check_two)
Candidate: red
New: F7, F8
Verified: F1, F2, F3, F4, F5, F6
Checks: 对照任务材料、check.jsonl、两仓桥接契约及 localr11 v1 文档，核对公开样例与测试副本相同。在已构建工作流服务上独立跑六包 `go test -count=1 -v -tags=upstream`，363 个顶层用例通过，10 个依赖本机安装的用例按条件跳过。六包 `go vet -tags=upstream`、gofmt、宿主类型检查、变更文件 Prettier 和 40 项 Node 用例通过。新增临时探针使用隔离目录中的真实 CLI、合成宿主通知及打包工作流服务，四项均在上述行为断言处失败。仅追加本账本，未改候选文件。

在下列目录执行，四份探针及同名日志均在 Q，常设测试日志为 `fixes.log`、`go.log` 和 `node.log`。

```sh
Q=/private/tmp/evidence-check-two.bR2Tjm
T=/private/tmp/wl-bridge.8BGlh9r7
cd "$T/stage/native"
export WL_TEST_RECEIPTS_CLI="$T/localr11/bin/specrune" PATH="$T/bridge-pack3-node:$PATH"
for casefile in tdd tdd_no_review late_unscoped unscoped
do
  go test -count=1 -v -vet=off -tags=upstream -overlay="$Q/$casefile.json" -run '^TestReceiptCLIBindingsAndUpstream$' ./internal/follow
done
```

主会话复跑四项隔离探针，均复现了第二轮发现。F1–F6 已核验，F7、F8 需修复后复审。

Verdict: red

### F7 · 共享派生图适配器

- Fix2 fixed: `src/sources/specrune/reviewSteps.ts:19–43` 从完整指南的执行阶段识别首个明确评审标题，无明确标题时沿用默认角色。`graph.ts:90–115,165–192,365–475` 按角色生成审查与修复分支、回边、替代入边和资源连线。TDD 的 2.2 为实现，2.4 负责评审，2.5 修复后默认复审，等待结果时不画修复回边。`projection.ts:60–71,161–174` 按角色选取预设及关联 `review.md`，`cache.ts:52` 只将步骤识别版本升至 6。待复审。
  Proof: red first — 在 `$T/stage` 以 `PATH="$T/bridge-pack3-node:$PATH" pnpm --config.verify-deps-before-run=false exec vitest run --no-cache tests/host/specruneReviewSteps.spec.ts` 运行。修复前 `tests/host/specruneReviewSteps.spec.ts:41,62,69`（现 `:48,69,76`）实际出现 `2.2->2.3#fail`、`2.2->task-review`，投影 `[2.2,2.5]` 应为 `[2.4,2.5]`，实现被标作「2.2 审查」。另在 `:79`（现 `:85`）复现待修复时多出 `2.5->3.1`，`:106` 复现裁剪后错误显示 `2.5->3.2#fail`。修复后 7 项专用用例和已有回归、架构测试共 9 文件 323 项通过，5 个变更文件的 Biome 检查及根工程 `tsc --noEmit` 通过。日志见 `$T/evidence-F7-adapter-{red,pending,sparse,suites,final}.log`。

### F7 · 原生回执按项目步骤识别评审

- Fix2 fixed: `native/internal/follow/receipt_workflow.go:15–52`、`receipt_source.go:255–256` 按指南顺序读取有效标题，与共享适配器对齐执行阶段的首个明确评审角色。`native/internal/receipts/state.go:35–51,214–266` 未识别角色时沿用原生 2.2 防线。普通工具不能建立评审访问，账本结论必须与本项目评审步骤及本次操作配对。异常步骤不生成访问，已有独立历史时以 unknown 停止旧游标并保留已核实的访问。待复审。
  Proof: red-first。沿用 R2 的 `stage/native` 和 localr11 环境，修复前 `go test -count=1 -run '^(TestStreamsUnscopedResultsLeaveStageIntact|TestProjectWorkflowDeterminesReceiptRole)$' -v ./internal/receipts ./internal/follow` 在 `native/internal/follow/receipt_source_test.go:590` 报 TDD 2.2 为 `active with 0 visits`，2.4 普通工具为 `succeeded with 1 visits`，2.2 伪评审为 `review-red with 1 visits`。另以 `go test -count=1 -v -run '^TestInvalidRoleSettlesOnlyTheAffectedStep$' ./internal/follow` 在 `:657` 复现独立历史带有非发布状态 `invalid steps=1`。修复后均通过。`go test -count=1 -tags=upstream -run '^(TestReceiptCLIBindingsAndUpstream|TestReceiptCLITDD|TestInvalidRoleSettlesOnlyTheAffectedStep)$' -v ./internal/follow` 在 `receipt_integration_test.go:143,298,428–454` 核实两宿主的 2.2 实现、2.3 重构、2.4 两轮评审与 2.5 修复。R2 的 tdd 探针通过。原 tdd_no_review 探针在独立 2.5 成功后仍因存在实例而无条件报错，实际 2.4 状态为空且轮次为 0。常设用例直接断言普通 2.4 不生成实例，后续只有 2.5 进入执行日志，2.4 仍为零轮。见 `$T/r2-native-{red,invalid-red,green,integration,tdd,tdd_no_review}.log`。

### F8 · 原生回执保留已知阶段结果

- Fix2 fixed: `native/internal/receipts/state.go:203–207,214–246` 对请求及其终态采用同一判定。无步骤工具可按操作号完成配对，新发请求和迟到结果都不能洗掉已有阶段状态、改变访问顺序或延长心跳。撤权仍终止整个运行。待复审。
  Proof: red-first。修复前上述 `go test -count=1 -run '^(TestStreamsUnscopedResultsLeaveStageIntact|TestProjectWorkflowDeterminesReceiptRole)$' -v ./internal/receipts ./internal/follow` 在 `native/internal/receipts/state_test.go:405`（现 `:408`）的 failed/late 和 failed/new 都报 `unscoped succeeded changed 2.3 failed to "" active`，unknown 和 canceled 也被覆盖。修复后同命令通过。真实双宿主回归 `native/internal/follow/receipt_integration_test.go:352,458–497` 与 R2 的 late_unscoped、unscoped 探针均保持 2.3 failed、2.1 done，见 `$T/r2-native-{red,green,integration,late_unscoped,unscoped}.log`。

F7、F8 原生共同复测使用 `go test -count=1 -v -tags=upstream ./internal/receipts ./internal/follow`，69 项顶层测试通过。`go test -count=1 -v -race -tags=upstream -run '^(TestStreams.*|TestProjectWorkflowDeterminesReceiptRole|TestReceipt.*|TestPendingReceipt.*|TestInvalidRoleSettlesOnlyTheAffectedStep)$' ./internal/receipts ./internal/follow` 通过 32 项。`go vet -tags=upstream ./internal/receipts ./internal/follow`、gofmt 与 Linux、Windows 两包交叉编译通过。日志见 `$T/r2-native-upstream.log`、`$T/r2-native-upstream-race.log`。

### F7 · 桌面工作流服务按完整指南识别评审

- Fix2 fixed: `desktop/workflow-host/follow.ts:131,416–427,456–491,654` 按项目定义识别实现、评审和修复。带状态的 Pi、OpenCode 回执只有在评审步骤含已核验的红绿结论时才记录评审，普通工具仍可独立提供其他步骤。`reviewReplay.ts:11–48,52–118`、`reviewLoop.ts:28–137` 按同一组角色重放轮次、修复去向与通过分支。`launcher.ts:81–127`、`launcherVisits.ts:46–125`、`ring/canvas.ts:15`、`taskDefinition.ts:24–50,84–116` 和 `desktop/shared/specRuneSteps.ts:21–39` 统一图、实例、浮窗与星环，保留自定义标题。待复审。
  Proof: red-first。在 `$T/stage/desktop/workflow-host` 执行 `node --test receiptRoles.test.mjs`。修复前 Pi、OpenCode 各在 `receiptRoles.test.mjs:33,53` 报 `confirmed work lost the derived run`（2.2 实现后的实例为 undefined），在 `:114` 报 `ordinary tool invented a review`（2.4 实际 1 轮，期望 0）。补测定义图时，TDD 2.4 和自定义 2.7 均在 `:171`（现 `:184`）报 `definition dropped the recheck branch`。修后同命令 8 项通过，覆盖重复与重启、文档刷新、修复后复审、收尾以及自定义标题。见 `$T/receipt-roles-{red,definition-red,focused}.log`。

### F8 · 桌面工作流服务保留已结束的历史步骤

- Fix2 fixed: `desktop/workflow-host/follow.ts:489–499` 对带状态的回执，仅允许成功且具备明确步骤的结果设置当前步骤。无步骤的 active、pending 及失败后迟到的活动只保留已确认历史。旧版无状态报告沿用原有游标规则。待复审。
  Proof: red-first。修复前在同一目录执行 `node --test receiptRoles.test.mjs`，Pi、OpenCode 在 `receiptRoles.test.mjs:137` 均报 `active restored an old cursor`，2.1 实际 running，期望 done。修后 `:128–154` 按 failed、active、pending、active 顺序验证同一实例、同一轮历史和三处无当前步骤，双宿主均通过。见 `$T/receipt-roles-{red,focused}.log`。

F7、F8 桌面共同复测使用 `node --test receiptRoles.test.mjs receiptWindow.test.mjs observedRounds.test.mjs observedSessions.test.mjs external.test.mjs ring.test.mjs taskDefinition.test.mjs projection.test.mjs taskFlow.test.mjs`，9 个文件共 122 项通过，0 跳过。`cd .. && npm run typecheck:host` 及 `../node_modules/.bin/prettier --check follow.ts reviewLoop.ts reviewReplay.ts launcherVisits.ts launcher.ts taskDefinition.ts ring/canvas.ts ../shared/specRuneSteps.ts receiptRoles.test.mjs` 分别从上述测试目录执行，均通过。见 `$T/receipt-roles-{all,typecheck,prettier}.log`。

### Fix2 合并复核

主会话在含 `12-26-desktop-relay-hosts` 同期改动的副本中复现了原始会话指针抢占自动选择的问题。手动接力入口保留四端的 `BindingCandidates` 查询。普通监控和自动跟随独立筛选指针，Pi 和 OpenCode 只接受核实后的活动与回执。浮窗和星环不能用接力端的会话编号授权临时目录。两边都保留原有的 DSH 与 Codex 路径。
Proof: `native/internal/follow/receipt_source_test.go:652` 的 `TestRelayCandidatesDoNotGrantAutomaticFollow` 在合并前无心跳和停止后均错误地选到了 4 个会话，修复后只保留两个已有客户端。手动接力候选保持 4 个，回执与心跳到达后自动跟随也可分别命中 4 个。另见 `native/internal/webstudio/receipt_activity_test.go:37`、`receipt_observer_test.go:305`，未核实的活动先前扩大到父目录，现不产生任何目标。原始对照见 `$T/combo-follow-{red,green}.log` 和 `$T/ev-raw-{red,green}.log`。

第 2 轮 `tdd_no_review` 的末尾断言在存在任何实例时无条件报错。保留原探针和原始输出 `$T/r2-native-tdd_no_review.log`，另在 `$T/rerun-r2` 将结论限定到 2.4 零轮、未执行且两个合法 2.5 实例都存在。`TestReceiptCLITDD` 另逐个核实名下的 2.4 零轮、无执行日志。其余三份原始探针不修改断言。合并候选的四项结果见 `$T/ev-r3-probes.log`。

### R3 · 复核 Fix1 与 Fix2

已核对 F1–F6 的 Fix1、F7 与 F8 每层 Fix2 所列的 Proof 和修复前失败断言。在冻结候选上复跑 15 项针对性 Go 用例、第二轮四份探针及相关桌面与共享适配器回归。第二轮 `tdd_no_review` 采用已记录的修正断言，区分 2.4 评审与合法的 2.5 实例。

- F1 R3 verified: `TestReceiptCLIBindingsAndUpstream/pending` 仅排除待确认的指针，另一会话仍能独立产生绑定、活动和实例。
- F2 R3 open: 原 `TestReaderRejectsRollbackAfterSignalLoss` 通过。若中间读到了另一个非空 epoch，再放回原 epoch 的旧快照，仍可恢复已停止的来源。下方记录重开证据。
- F3 R3 verified: `TestStudioReceiptPublication` 与 `TestStudioReceiptRealLateStop` 通过，工作台丢弃撤销前发出的旧读取结果，写入只执行一次。
- F4 R3 verified: `TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptBatchCurrent` 通过，裁剪及其他参与来源的变化均会使旧投影失效。
- F5 R3 verified: 双宿主 `repeat` 和 `TestStreamsRepeatBindOnlyRefreshesBinding` 通过，同一运行重复启动保留轮次和实例，心跳期限不变。
- F6 R3 verified: 双宿主 `alias` 和 `TestReceiptTaskAliasRequiresSameDirectory` 通过，别名匹配仍要求同一物理目录。
- F7 R3 verified: `TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole`、`TestInvalidRoleSettlesOnlyTheAffectedStep`、`receiptRoles.test.mjs`、`specruneReviewSteps.spec.ts` 及第二轮两份 TDD 探针通过。2.2 实现、2.4 评审与 2.5 修复按项目指南识别，普通工具不能建立评审，合法的 2.5 仍可独立出现。原红灯、修复、复审顺序正确。插入独立步骤后的重放见 F10。
- F8 R3 verified: `TestStreamsUnscopedResultsLeaveStageIntact`、原生集成、桌面回归及第二轮两份无步骤操作探针均通过。2.3 失败后，新发及迟到的无步骤工具结果均保留失败，2.1 保持已完成。

### F2 · blocker · native/internal/receipts/window.go:117–121

Evidence: 验收 3、4 与上游 v1 同代水位约束。在同一观察者、同一物理工作树中，`epoch.json` 用真实 CLI 读双宿主 A 代 seq 30，停止两运行后读到 A32 和零实例。换入 CLI 产生的新代 B1，仍为零。原样放回 A30，得到 `originalEpoch=true err=<nil> bindings=2 activity=2 runs=2`。应用已实际收到两个停止事件，本例没有上游迟到通知，与核心 F14 无关。

- R3 open: 新的非空 reset 只与上一代比较，`native/internal/receipts/reader.go:189` 在成功后清空保护记录。连续观察期内应拒绝已退出的 A 代旧快照，同时允许首次出现的新代和明确释放后重新建立观察。

### F9 · blocker · native/internal/follow/receipt_feed.go:177–198

Evidence: 验收 1、4 与 `req:backend/desktop-sessions#preview-authority`、`#receipt-source`。在已登记项目中，仅 Pi 或 OpenCode 活跃，同一任务另有空闲 DSH 或 Codex 指针。`live_cli.json` 在第二次读取前停止唯一活动来源。两组真实 CLI 的 `LiveBindings` 均从 1 降到 0，`ReadLiveContext` 却仍返回一个任务。`live_host.json` 用合成回执和打包服务复现浮窗首次 `status=active task="Relay"`，下次才变为 chat。去掉空闲指针时首次即为 chat。

- R3 open: `native/internal/follow/upstream.go:249–259` 为已登记项目保留同任务历史来源，复核时仅凭剩余绑定非空就继续发布。回执来源已清空，`native/internal/webstudio/launcher_watch_read.go:160–165` 仍将任务标为活跃。最终选择须有原本符合条件且仍有效的活动会话或独立受管运行。历史来源可供已授权查看，不能单独维持自动选择。

### F10 · blocker · desktop/workflow-host/reviewReplay.ts:33–46,90–94

Evidence: 验收 3 与 `req:backend/desktop-sessions#readonly-receipts`、`#receipt-source`。`tdd_redone.json` 在内置 TDD 流程执行 2.2 实现、2.3 重构、2.4 红灯、2.5 修复、2.3 再次重构、2.4 绿灯。两个评审都有匹配的操作与账本结论。Pi、OpenCode 的原生来源均为 `review-green (2)`，打包服务 `run/load` 却为 `done (1) verdict=fail`，启动记录仅有 `[2.2 2.3 2.4 2.5]`。修复后再次执行 2.2、2.3 也复现。连续红、修、红、修、绿的对照保留三轮。

- R3 open: 相邻步骤判断遇到 2.3 会清空前段轨迹，后续退回首次评审时间和旧结论。已有明确顺序和两次独立账本结论时，应按可见证据保留复审轮次及最新结论。缺失的修复、冲突时间和普通工具仍不能补出轮次。

### F11 · major · native/internal/webstudio/receipt_source.go:38–40

Evidence: 验收 4 与既有回归 `native/internal/webstudio/ring_integration_darwin_test.go:82–93`。主会话的 `TestWKWebViewRing` 在候选两次切回原项目都丢失历史步骤 2.1，基线通过，另九个 WK 场景通过。独立 `TestR3RingHistorySwitch` 走原生项目切换和星环读取，无回执、无活动的历史任务在 A → B → A 后仍获授权。先读 live 再以原标识读 task，候选返回「项目或任务已变化」，重新读取 roots、list 后同一标识立即可用。基线同一探针直接通过。

- R3 open: `useWorkspace` 无条件调用 `stopRing`，重建服务时丢失已签发的历史任务标识。`native/internal/ring/service.go:106–109` 拒绝原标识，`desktop/src/workflow/ring/scene/monitor.js:540–549` 随即清除选择。切换时仍须取消旧请求并重新核验权限和任务代次，应能恢复仍获授权的历史选择。临时来源和已撤权任务不得继承访问。

### Round 3 — 2026-12-27

Diff: `ev-r3-view` 相对 `ev-r3-base` 的 `ev-r3.paths` 共 67 个文件。独立重建结果与 `ev-r3.diff` 逐字节相同，SHA-256 为 `4bdf589ce6ffdace102fb8cd0701ba0c233f0f7cbbd37501e0ab0716a32a2bdb`。复核后 67 项文件校验一致。
Reviewer: specrune-check (evidence_check_three)
Candidate: red
New: F9, F10, F11
Reopened: F2
Verified: F1, F3, F4, F5, F6, F7, F8
Checks: 已读任务文档、check.jsonl 全部引用、本仓及上游桥接契约和 localr11 的 v1 文档，核对公开样例与测试副本一致。六包 `go test -count=1 -v -tags=upstream` 共 370 个顶层用例通过，11 个依赖本地安装或配置的顶层用例按条件跳过。六包 go vet、gofmt、根工程与桌面宿主类型检查、Biome、Prettier、122 项 Node 和 13 项 Vitest 通过。手动接力候选与自动跟随的隔离测试、切换后拒绝迟到星环响应的测试通过。本轮使用真实 CLI、合成宿主通知及打包工作流服务，未验证两宿主实包整合。仅追加本账本，未改候选文件。

复现所需的临时探针与同名日志保存在 H，主会话浏览器对照为 `$T/ev3-wk.log`、`$T/ev3-wk-ring2.log`、`$T/ev3-wk-base.log`。下列脚本的 `tdd_3` 与 `ev-guard` 是通过的对照。

```sh
T=/private/tmp/wl-bridge.8BGlh9r7
H=/private/tmp/evidence-check-three.OnbxsL
export WL_TEST_RECEIPTS_CLI="$T/localr11/bin/specrune" PATH="$T/bridge-pack3-node:$PATH"
cd "$T/ev-r3-view/native"
for name in epoch live_cli
do
  go test -count=1 -v -tags=upstream -overlay="$H/$name.json" -run '^TestReceiptCLIBindingsAndUpstream$' ./internal/follow
done
go test -count=1 -v -tags=upstream -overlay="$H/live_host.json" -run '^TestR3StopDuringRegisteredRead$' ./internal/webstudio
for name in tdd_redone tdd_back tdd_external tdd_3
do
  go test -count=1 -v -tags=upstream -overlay="$H/$name.json" -run '^TestReceiptCLITDD$' ./internal/follow
done
for tree in ev-r3-view ev-guard
do
  (cd "$T/$tree/native" && go test -count=1 -v -overlay="$H/ring_$tree.json" -run '^TestR3RingHistorySwitch$' ./internal/webstudio)
done
```

主会话确认第三轮结果。F2、F9、F10、F11 均已用隔离对照复现。停止后恢复旧运行、空闲指针延长活跃展示、复审结论过期均违反验收条件，历史选择丢失在真实 WKWebView 和原生探针中均为基线通过、候选失败。未延后或豁免。候选仅保存在隔离目录，尚未合入。已到仓库默认三轮上限，等待用户决定是否增加轮次。

Verdict: red

### 复审授权

2026-12-27 用户明确追加三轮复审，本任务可继续第 4 至第 6 轮。先修复 F2、F9、F10 和 F11，全部核验通过后再按依赖推进。四项都没有获准延后。

### F10 · 桌面服务保留跨阶段的评审顺序与结论

- Fix3 fixed: `desktop/workflow-host/reviewReplay.ts:12–36,54–86,118–148` 按可见账本和明确时序重放评审及中间步骤，保留最新结论与每轮流水。修复步骤不在窗口内时不补写，时间冲突不推断顺序，旧客户端有序修复可独立证明轮次。只读实例保留已核验的通过结论，不生成尚未发生的收尾连线。`follow.ts:148,218–219,358–365` 避免旧接力游标重启已有结论的评审。`launcher.ts:129`、`launcherVisits.ts:49–65,117–118,137` 将含账本的最近访问与实际轮次按时间对应，保留原有接力归属、旧版计数和冲突处理。待复审。
  Proof: red-first。在 `$T/ev-fix3-view/desktop/workflow-host` 使用 `PATH="$T/bridge-pack3-node:$PATH"` 执行 `node --test --test-name-pattern='replays ledger decisions' receiptRoles.test.mjs`，Pi、OpenCode 共 12 项先失败。`receiptRoles.test.mjs:65–66` 插入重构或重做实现时只得 1 轮（期望 2），再次修复后重构只得 2 轮（期望 3），连续三轮对照的末次结论是 undefined（期望 pass）。同命令分别以 `tied relay prefix`、`legacy review visits` 为模式补测，`:254,256` 复现无关冲突将后续两轮压成一轮、接力后完成流水只有 fail，`:296,307` 复现旧访问挤掉有效评审并把第 2 轮标作第 3 轮。见 `$T/ev-f10-{red,relay-red,cursor-red,mixed-red,label-red}.log`。修后 `node --test receiptRoles.test.mjs` 22 项、`node --test *.test.mjs` 16 文件共 183 项全部通过，零跳过。覆盖实例、图、浮窗、星环、重启、乱序重复、裁剪、接力与混合历史。`cd .. && npm run typecheck:host` 和 `../node_modules/.bin/prettier --check follow.ts reviewReplay.ts launcher.ts launcherVisits.ts receiptRoles.test.mjs` 分别从同一测试目录执行，均通过。见 `$T/ev-f10-{focused,all,type,format}.log`。

### F11 · 切回项目后重新核验星环历史选择

- Fix3 fixed: `native/internal/webstudio/receipt_source.go:39`、`ring.go:98–133` 在切换时取消旧请求，下一次星环读取重新开始活动发现。原请求仍要核对读取器、工作区和监控范围。`native/internal/ring/service.go:49–76` 只向新服务移交仍有权限的历史任务标识、物理目录身份和任务代次，读取时再次核对。临时预览、活动状态、会话和内容缓存不移交。待复审。
  Proof: red-first。在 `$T/ev-fix3-view/native` 用 `PATH="$T/bridge-pack3-node:$PATH"` 执行 `go test -count=1 -v -run '^TestRingHistorySurvivesProjectSwitch$' ./internal/webstudio`。修前 `native/internal/webstudio/ring_history_test.go:85` 在 A → B → A 后先读 live 再以原标识读 task，返回「项目或任务已变化」并丢失 2.1。补测 `:95` 时，撤权再授权且尚未重新列出任务的旧标识曾错误返回成功。修后两处及 `:108` 的同名重建断言、`native/internal/ring/identity_test.go:14–54` 的临时来源和缓存隔离断言通过。R3 原探针只调整 overlay 指向，切回后首读 `error: <nil>`。`go test -tags=integration -count=1 -v -run '^TestWKWebViewRing$' ./internal/webstudio` 在现有打包资源上通过，验证 2.1 保留和撤权清空。两包定向 9 项、竞态 15 项、go vet 和 gofmt 通过。`go test -count=1 -v -tags=upstream ./internal/webstudio ./internal/ring` 通过 239 项顶层用例，另 12 项依赖本机安装或指定客户端环境按条件跳过。见 `$T/ev-fix3-F11-{red,revoked-red,green,probe,wk-final,race,all}.log`。

### F2 · 换代后拒绝已退出的回执

- Fix3 fixed: `native/internal/receipts/window.go:124–155` 在完整核验通过后记录该观察期的代号，允许当前代继续前进和首次出现的新代。超过 256 代后停止接受数据，直到明确释放。原有同代水位继续校验序号与重叠事件。`reader.go:37–47,86–97,132–137,190–201` 保留已核实项目的记录，缺失、错序和初始空窗口都不能挤掉它。64 个项目均已受保护时拒绝新观察，显式释放后可重新建立。待复审。
  Proof: red-first。在 `$T/ev-fix3-view/native` 使用本轮相同的 CLI 和 PATH，执行 `go test -count=1 -run '^(TestReaderRejectsRetiredEpochs|TestReaderDoesNotEvictVerifiedEpochs|TestLiveSelection.*)$' -v ./internal/receipts ./internal/follow`。`receipts/reader_epoch_test.go:39,53–54` 在 B 后重放 A 读到 seq=2，在 C 后重放 B 和 A 分别读到 3 和 2，均无错误，预期拒绝。原第 75 行还复现空闲项目挤掉已核实记录，见 `$T/ev-fix3-native-red.log`。修后同命令通过，见 `$T/ev-fix3-native-green.log`。常设测试 `reader_epoch_test.go:16,60,91,113` 覆盖信号丢失、乱序、三代重放、恢复、容量与释放。按 Round 3 的 epoch 命令把 overlay 目标改为修复目录，使用 `-overlay="$T/ev-fix3-epoch.json"`，真实 A30 → A32 → B1 → A30 返回错误，绑定、活动与运行均为 0，见 `$T/ev-fix3-epoch.log`。

### F9 · 自动选择只由仍有效的活动会话维持

- Fix3 fixed: `native/internal/follow/upstream.go:89,266–319` 记录本次允许的活动会话，临时预览取限定列表，独立受管运行及已登记项目的明确历史选择保留原授权。`receipt_feed.go:162–199,214–247` 在读取日志后按原运行与会话范围复核，混合来源还核对并发会话的指针和任务目录代号。仅剩历史证据时退出自动选择，仍活跃的并发会话可继续跟随。待复审。
  Proof: red-first。上方同一条定向命令在 `$T/ev-fix3-native-red.log` 记录 Pi 停止后空闲 DSH 仍留下 1 个任务，OpenCode 与空闲 Codex 同样失败，预期均为 0。明确受管选择反而从预期 1 个任务降到 0，并发来源的宿主也选错。修后 `follow/receipt_live_test.go:28,45,90,126` 覆盖两组停止、并发存活、切换任务、同名目录重建、预览收窄及已登记 DSH 历史。按 Round 3 的 live_cli、live_host 命令使用 `$T/ev-fix3-{live_cli,live_host}.json` 复跑，真实双宿主活动绑定均从 1 降为 0，返回任务与记录均为 0。打包服务在无空闲指针、空闲 DSH、空闲 Codex 三组首次和再次读取均为 chat、任务为空，见同名 .log。两项修复合跑 `go test -count=1 -v -tags=upstream ./internal/receipts ./internal/follow` 78 个顶层用例通过，零跳过。`go test -count=1 -v -race -run '^(TestReader.*(Epoch|Verified|Rollback|Bounds|Caches).*|TestLiveSelection.*|TestReceiptsRecheckAfterSwitchAndCancellation|TestReceiptsRequireExactIndependentBindings)$' ./internal/receipts ./internal/follow` 13 项通过。`go vet -tags=upstream ./internal/receipts ./internal/follow` 与所改六文件的 gofmt 检查通过，见 `$T/ev-fix3-native-{full,race,vet}.log`。

### Fix3 · 与并行桌面接力任务合并复测

- F2、F9 Fix3 fixed 补证。同一轮并行的桌面接力任务增加了 0.18.0 原生活动检测。保留用户明确选择才可进入的独立接力入口，同时在 `native/internal/follow/workspace.go`、`receipt_source.go`、`receipt_feed.go` 和 `native/internal/receipts/reader.go` 分开处理已验证的回执和旧版客户端。仅确认无窗口、无迁移信号，且指针和仍在进行的本机回合相符时允许旧版选图。出现过有效代次后丢失窗口、查询异常、撤权或读取期间停止时清除选中。未改变控制授权。
  Proof: red-first。`native/internal/follow/workspace_test.go:64,71,77,96` 用 `go test -count=1 -v -run '^TestLegacyWorkspace' ./internal/follow` 在 `$T/f3-legacy-red.log` 记录错会话复核、版本化或错误窗口回退、迁移以及终止后仍返回 1 个任务。相同夹具修后通过，见 `$T/f3-legacy-green.log`。真实旧版客户端的回归见 `$T/f3-observer-red.log`、`$T/f3-external3.log`，使用隔离配置及本机固定应答。退出代次后再移除信号的保护见 `reader_epoch_test.go:46`，已观察过的项目不能因此降为旧版。

本轮候选的并行基线已包含手动接力和原生活动支持。对照目录为 `$T/ev-r4-base`，候选为 `$T/ev-r4-view`。核心任务独立复审第 12 轮已通过，`$T/localr12/bin/specrune` 是本地源码快照的测试构建，样例 SHA-256 跟前轮及候选一致。尚无新协议正式插件安装包。

### R4 · 复核既有问题

先核对 Fix3 各项 Proof 的失败位置和断言，包含 `ev-fix3-native-red.log`、`f3-legacy-red.log`、`ev-f10-{red,relay-red,cursor-red,mixed-red,label-red}.log` 和 `ev-fix3-F11-{red,revoked-red}.log`。在本轮候选复跑常设回归和第三轮八份探针。

- F1、F3、F4、F5、F6、F7、F8 R4 verified: 待确认指针、发布前停止或撤权、裁剪与并发来源、重复确认、任务目录别名、按项目指南区分评审、无步骤操作的迟到结果均通过。覆盖 `TestReceiptCLIBindingsAndUpstream`、`TestStudioReceiptRealLateStop`、`TestStudioReceiptPublication`、`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptBatchCurrent`、`TestReceiptCLITDD` 和相应状态机用例。
- F9 R4 verified: `TestLiveSelection*`、`live_cli`、`live_host` 通过。唯一活动来源停止后，空闲 DSH 或 Codex 均不能维持选图，浮窗首次和再次读取都为 chat。独立受管、仍活跃的并发会话和手动接力隔离对照通过。
- F10 R4 verified: `receiptRoles.test.mjs` 及 `tdd_3`、`tdd_back`、`tdd_redone`、`tdd_external` 通过。Pi、OpenCode 在修复后重做实现或重构均保留明确可见的评审轮次与末次 pass，覆盖旧接力游标和混合历史。
- F11 R4 verified: `TestRingHistorySurvivesProjectSwitch`、`TestRingHistoryTransfersOnlyRegisteredIdentities` 和第三轮切换探针通过。切回后首次读取即恢复获授权的历史选择，撤权、临时来源和同名重建对照通过。主会话的 `TestWKWebViewRing` 亦通过。

### F2 · blocker · native/internal/receipts/reader.go:58–71,83–109

Evidence: 验收 3、4 和 `req:backend/desktop-sessions#receipt-source`。原拼写下的信号丢失、同代回退、退出代次重放和容量回归均通过。大小写不敏感卷上用同一 Reader 的两个视图先各读 A30，`os.SameFile` 和真实 CLI 均确认仓库、工作树、代次与序号一致，全程未释放。原路径读到停止 A32 和新代 B1 后，恢复旧 A30，原路径拒绝。已预读的大小写别名两次均返回 `replay=30 originalEpoch=true err=<nil> bindings=2 activity=2 runs=2`。见 `epoch_alias_warm.go:310–341`。

- R4 reopened: 观察记录按根路径字面拼写分开。同一物理工作树连续观察期间应共享已退出代次和水位，同时保持不同实体的隔离。

### F12 · blocker · native/internal/follow/upstream.go:199–203

Evidence: 验收 1、2、4 和 `req:backend/desktop-sessions#receipt-source`。随包 0.18.0 在子目录创建、启动任务，合成同会话 Pi 未结束回合，初读选中原任务。35 ms 后移走原目录，用相同 slug 执行 `task create Replacement --no-start`。旧会话指针逐字节未变，活动早于新目录。三次均得新代次、`Recreated=true`，已有和新建 Feed 分别返回 `warm=1 live=1 cold=1`，旧回合选中了 Replacement。见 `recreate_cli.go:29–60`。

- R4 open: 一秒内重建可通过时间判断，`native/internal/follow/workspace.go:43–54,96–105` 仅将当前路径解析到当前目录，无法证明旧指针和回合属于新代次。代次不符或无法确认时应停止自动选择。

### F13 · major · native/internal/ring/service.go:178–182,215–218

Evidence: 验收 1、4 和未升级客户端兼容要求。隔离环境用随包 0.18.0、真实 Pi 与 OpenCode 2.6.7 保持同一回合进行中。两宿主在已登记项目的星环列表均为 `live.card=true`，紧接着读详情得到 `task.live=false task.current=""`，仍有 1.4 和 2.1 两次访问。相同回合的临时预览为 `task.live=true task.current="2.1"`。独立的 Pi 日志夹具在基线通过，候选失败。见 `legacy_ring267.log`、`legacy_ring_cli.log`、`ring_base.log`。

- R4 open: `native/internal/ring/catalog.go:144` 建立的 Feed 没有常驻原生活动读取器。已登记项目读详情未传活动键，`native/internal/follow/upstream.go:127–128` 跳过原生核对，详情以空来源与列表中的有效来源比较后撤掉活跃状态。应复核已授权的实际活动来源并保留当前步骤，同时保留已登记项目独立的历史权限。

### F14 · blocker · native/internal/follow/workspace.go:109–138

Evidence: 验收 4 和 `req:backend/desktop-sessions#preview-authority`、`#receipt-source`。临时项目两份旧版 Pi 指针、两份合成活动日志，同任务分别贡献 2.1 和 2.3。在浮窗已选定来源后停止贡献 2.1 的会话。两次复现均仅剩一个活动绑定，旧快照核验仍为 true。打包服务首次返回和同一订阅再次读取均含 `[2.1 2.3]`，只传存活会话则为 `[2.3]`。见 `legacy_multi_host.go:44–74` 及 `legacy_multi.log`。

- R4 open: 每个任务仅记录最新的一个 legacyKey。`native/internal/follow/upstream.go:300–309,385–390` 仍汇入范围内已停止会话的历史，`receipt_feed.go:212–216` 只核对最新来源。临时预览需核对每个贡献会话，剔除已停止来源的记录，仍有效的会话可继续跟随。

### Round 4 — 2026-12-27

Diff: `ev-r4-view` 相对 `ev-r4-base` 的 `ev-r4.paths` 共 76 个文件。独立重建差异与 `ev-r4.diff` 逐字节相同，SHA-256 为 `7d201982909ee320ae0bb25cb77d039b98ad9eff303437516b5d60d3cd81d81e`。复核后 76 项 SHA-256 均一致。
Reviewer: specrune-check (evidence_check_four)
Candidate: red
New: F12, F13, F14
Reopened: F2
Verified: F1, F3, F4, F5, F6, F7, F8, F9, F10, F11
Checks: 核对任务材料、check.jsonl 引用、两仓桥接契约、localr12 v1 文档与样例。六包 `go test -count=1 -v -tags=upstream` 通过 383 个顶层用例，12 个按本地环境条件跳过。六包 go vet、gofmt、根工程和桌面宿主类型检查、Biome、Prettier、183 项 Node 及 13 项 Vitest 通过。首轮定向测试和第三轮 tdd_back 探针各遇一次 CLI hook-serve 退出 3，分别单独复跑三次、一次均通过，见 H 下 `retry-cli.log` 和 `tdd_back2.log`。主会话的 `TestWKWebViewRingLive` 仍等待基线已改的未绑定提示，未归为本轮差异。新协议用真实 CLI 和合成宿主通知，未验证新协议双插件实包。旧版另用独立本机宿主环境。仅追加本账本，未改候选或基线文件。

复现命令如下。H 保留探针、日志和从随包归档解出的 0.18.0 CLI。原路径大小写探针需要大小写不敏感卷。最后一条为基线对照。

```sh
T=/private/tmp/wl-bridge.8BGlh9r7
H=/private/tmp/evidence-check-four.NR3yL2
export PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI="$T/localr12/bin/specrune"
export R4_LEGACY_CLI="$H/package/bin/specrune"
cd "$T/ev-r4-view/native"
go test -count=2 -v -tags=upstream -overlay="$H/epoch_alias_warm.json" -run '^TestReceiptCLIBindingsAndUpstream$' ./internal/follow
R4_CREATE=1 go test -count=3 -v -overlay="$H/recreate_cli.json" -run '^TestR4LegacyRecreateCLI$' ./internal/follow
WL_TEST_RELAY_PANEL="$PWD/.studio/panel" WL_TEST_PI="$(command -v pi)" WL_TEST_OPENCODE="$T/host-versions/oc267/opencode" go test -count=1 -v -tags=upstream -overlay="$H/legacy_ring.json" -run '^TestExternalClientsFromShell$' ./internal/webstudio
go test -count=1 -v -overlay="$H/legacy_ring_cli.json" -run '^TestR4RingLegacyCLI$' ./internal/ring
go test -count=2 -v -tags=upstream -overlay="$H/legacy_multi_host.json" -run '^TestR4LegacyMultiTemporary$' ./internal/webstudio
(cd "$T/ev-r4-base/native" && go test -count=1 -v -overlay="$H/ring_base.json" -run '^TestR4RingLegacyCLI$' ./internal/ring)
```

Verdict: red

主会话确认第 4 轮，2026-12-27。独立重放 F2 别名 2 次、F12 实际 0.18.0 同秒重建 3 次、F13 合成活动 2 次及真实 2 个客户端各 1 次、F14 原生 3 次及打包服务 2 次，全部重现。见 `$T/ev-r4-{alias,recreate,legacy-ring,ringreal,multi,multi-host}.log`。F2、F12、F13、F14 待修，不延后。F9、F10、F11 及其他已核验结论维持。合并同期接力任务的注册项目星环断言后，两个真实客户端都在详情丢失当前步骤。并行任务已同步未绑定提示，原始历史切换与活跃窗口测试连续两轮通过。下一候选在 `$T/ev-fix4b-view` 隔离处理，复审预算还剩 2 轮。

### F2 · 同一工作树的不同路径共享回执水位

- Fix4 fixed: `native/internal/receipts/reader.go:33–55,65–88,90–153` 按精确路径单独管理授权和取消。首次读取时核对物理目录身份，同一实体的各路径共用读取队列、窗口、水位和退出代次。撤销一种拼写后仍保留其他观察，全部释放后才能重新建立。每个读取器至多保留 64 条路径，已核实的记录不被新路径挤掉。`reader_signal.go:39–102` 从同一目录句柄取设备、目录索引、可用的创建时间和上游工作树标识，在缺失判断、缓存命中和 CLI 调用前后重新核对。`current.go:25–31,84–89` 限定确认请求只使用原路径尚未撤销的观察。待复审。
  Proof: red-first。在 `$T/ev-fix4b-view/native` 沿用 Round 4 的 PATH 和 localr12 CLI，将 `$H/epoch_alias{,_warm}.json` 的目标目录换为本候选，分别用 `name=epoch_alias` 和 `name=epoch_alias_warm` 执行 `go test -count=1 -v -tags=upstream -overlay="$T/f4-$name.json" -run '^TestReceiptCLIBindingsAndUpstream$' ./internal/follow`。两者在 A30 → A32 → B1 后重放 A30 都得到 2 个绑定、2 个活动，预读别名还得到 2 个运行。修后用 `-count=2` 各复测两次，全部拒绝重放，绑定、活动和运行均为 0。见 `$T/f4-epoch_alias{,_warm}-{red,green}.log`。`go test -count=1 -run '^TestReaderAlias' -v ./internal/receipts` 修前在 `reader_alias_test.go:61,74,78,113,136` 复现信号消失后降为旧版、同代或换代重放读回 seq=5、部分释放后丢失保护、并发重复查询，修后通过。见 `$T/f4-reader-{red,green}.log`。常设目录替换、大小写敏感独立项目及容量用例见 `reader_alias_test.go:142,180,217` 和 `reader_epoch_test.go:116–140`。原生卷 `go test -count=1 -v -tags=upstream ./internal/receipts` 38 项通过，大小写敏感独立项目 1 项因卷不区分大小写跳过。`go test -count=1 -v -race -run '^TestReader(Alias|Caches|Scope|Retains|CanRelease|Bounds|DoesNotEvict|RequiresPhysical)|^TestConfirmSessions' ./internal/receipts` 10 项通过，新增替换与容量后 `go test -count=1 -v -race -tags=upstream -run '^TestReaderAlias(Replacement|Capacity)$' ./internal/receipts` 2 项通过。`go vet -tags=upstream ./internal/receipts` 和 gofmt 检查通过。见 `$T/f4-reader-{full,race,race-extra,vet}.log`。

### F13 · 已登记项目在星环详情和列表刷新时复核本机活动

- Fix4 fixed: `native/internal/follow/registered.go:12–27` 分开传递活动会话和已登记项目的历史读取范围。`native/internal/ring/catalog.go:229–259,378–384` 只在已发现的实时任务上保留会话，活动结束后释放，普通历史项目不新增活动扫描。`service.go:139–158,193–199,232–252`、`snapshot.go:68–79` 在详情和快照核对同一批来源，发布前再次核验。临时预览仍按精确会话限制，撤权时移除标识和缓存，取消普通对话读取时保留已有投影。待复审。
  Proof: red-first。在 `$T/ev-fix4b-view/native` 沿用 Round 4 的 PATH，执行 `go test -count=1 -v -run '^TestRegisteredRingLegacy' ./internal/ring`。修前 `native/internal/ring/registered_test.go:67,69,71` 已登记卡片进入详情得 `live=false current=""`，刷新列表丢失活动。`:114,116` 在停止、换绑后仍发布旧响应，替换目录后残留缓存。`:157` 补测临时会话终止时发现旧标识和图未释放。见 `$T/ev-fix4b-f13-{red,expiry-red}.log`。合并 F12、F14 后常设回归连续 24 次通过。`go test -count=1 -v -tags=upstream ./internal/ring` 及增加 `-race` 各 37 项通过，无跳过，go vet 和 gofmt 通过。用临时 overlay 恢复无条件清理时，`step_dialogue_test.go:168` 取消后重试 10 次均多投影一次，收窄清理条件后相同竞态测试 10 次均通过。见 `$T/ev-fix4b-f13-{repeat-final,check,race-final,cold-red,cold-green,focused-final}.log`。Round 4 的两份星环 overlay 仅换目标目录，旧版 CLI 探针 2 次通过，真实 Pi 和 OpenCode 2.6.7 在已登记和临时范围均保持 `task.live=true task.current="2.1"` 和 1.4、2.1 两次访问。相同客户端命令去掉 overlay 后，`native/internal/webstudio/relay_external_integration_test.go:154` 也由两个宿主均丢失当前步骤转为均通过。见 `$T/ev-fix4b-external-red.log` 和 `$T/ev-fix4b-f13-{cli-merged,legacy-merged,external-final}.log`。

### F12 · 旧版会话只跟随可核实的任务代次

- Fix4 fixed: `native/internal/evidence/evidence.go:13–29`、`follow/receipt_source.go:63–117` 保留已打开的指针文件和任务目录的纳秒创建时间。旧版 CLI 按整秒写入绑定，`follow/workspace.go:30–88,136–144` 与 `upstream.go:202–212,339–355` 核对目录代次、指针身份和活动时间。指针早于任务、时间不明或无法区分先后时不采信。整秒绑定下，创建目录所在毫秒的活动和历史均不能证明归属。`evidence/scope.go:37–43` 只对 Pi 和 OpenCode 排除目录创建前的命令完成记录，保留 Codex 和 DSH 的创建请求处理。待复审。
  Proof: red-first。在 `$T/ev-fix4b-view/native` 沿用 Round 4 环境，执行 `go test -count=1 -v -run '^TestLegacy(WorkspaceSameSecondReplacement|TemporaryRechecksEverySource)$' ./internal/follow`。修前 `native/internal/follow/workspace_test.go:185,189`（现 `:191,195`）冷、热读取都得到 `bindings=1 live=1`，原地重写旧指针后还得到 `rows=1`。另以 `go test -count=1 -v -run '^TestLegacy(NativeCreationMillisecond|Order|RechecksProtocolChanges)$' ./internal/follow` 在 `:283`（现 `:289`）复现同毫秒 `bindings=1 rows=1`，以 `go test -count=1 -v -run '^TestLegacyCreateResults$' ./internal/follow` 在 `:342` 复现早于目录 100 毫秒的旧创建结果仍有 1 行。修后三条原命令均通过。R4 的 `recreate_cli.json` 仅换目标目录，`R4_CREATE=1 go test -count=3 -v -overlay="$T/ev-fix4b-legacy-recreate_cli.json" -run '^TestR4LegacyRecreateCLI$' ./internal/follow` 从三次 `warm=1 live=1 cold=1` 变为三次全零。另用 0.18.0 真实创建、重绑和合成 Pi 通知，冷、热读取两次均得到原创建 1、重绑后旧结果 0、新创建 1。OpenCode 两种存储和 Codex、DSH 对照通过。见 `$T/ev-fix4b-legacy-{red,pair-green,ms-red,ms-green,prior-red,prior-green,probes-red,probes-green,cli-create,hosts-red,hosts-green}.log`。

### F14 · 临时预览逐会话核对活动和历史

- Fix4 fixed: `native/internal/follow/upstream.go:48,307–315,413–417` 在临时预览读取前排除空闲旧客户端。`workspace.go:150–265` 以全部活跃来源计算可比较的本地标识和活动摘要，读取后逐个复核文件、任务代次及原生回合，从临时结果、游标和缓存剔除失效来源。`receipt_feed.go:116–117,178–191,255` 在发布前核对原来源集合，仍存活的会话可以继续跟随。保留已登记项目的独立历史和受管选择。待复审。
  Proof: red-first。上述两项常设测试的首条命令在 `native/internal/follow/workspace_test.go:219,223,226,231`（现 `:225,229,232,237`）复现缩小范围后仍承认旧快照、次要会话停止后返回两行、主要会话停止后丢失存活来源。修后两种停止顺序均首次只剩存活来源，全部停止后临时读取为零，已登记历史仍有两行。R4 的 `legacy_multi` 与 `legacy_multi_host` 仅换目标目录，执行 `go test -count=3 -v -overlay="$T/ev-fix4b-legacy-legacy_multi.json" -run '^TestR4LegacyMultiTemporary$' ./internal/follow` 和 `go test -count=2 -v -tags=upstream -overlay="$T/ev-fix4b-legacy-legacy_multi_host.json" -run '^TestR4LegacyMultiTemporary$' ./internal/webstudio`。修前均为 `previousCurrent=true`，首次和同订阅仍显示 2.1、2.3。修后均为 false，首次、同订阅及收窄范围均只显示 2.3。另用 `go test -count=1 -overlay="$T/many-ev-fix4b-view.json" -run '^TestLegacyManyTemporary$' ./internal/follow` 验证三会话六种顺序与七种停止组合，修前 36 组失败，修后 42 组全部通过。见 `$T/ev-fix4b-legacy-{red,pair-green,many-red,probes-red,probes-green}.log`。

F12、F14 共同复测使用已构建的工作流服务与 localr12，`go test -count=1 -v -tags=upstream ./internal/evidence ./internal/follow ./internal/receipts ./internal/upstream ./internal/webstudio ./internal/ring` 通过 397 项顶层用例，14 项因卷或本地安装条件跳过。其中 `TestBindingInstalledSpecRune`、`TestExternalClientsFromShell`、`TestInstalledRelayFromStudio` 单独配置隔离目录、0.18.0、Pi、OpenCode 2.6.7 和本机固定应答后均通过，含四次独立审批和三次交接。`go test -count=1 -race -tags=upstream -v ./internal/evidence ./internal/follow` 110 项通过，无跳过。两包 go vet、七个文件 gofmt、follow 的 Linux 和 Windows amd64 交叉编译通过。见 `$T/ev-fix4b-legacy-{suite,external,race,vet,format,linux,windows}.log`。

### 第 5 轮核验记录

- F1、F3、F4、F5、F6、F7、F8 R5 verified: 未确认指针、响应发布前停止或撤权、裁剪窗口、重复绑定、任务目录拼写、两类评审指南、无步骤操作的迟到结果均通过。覆盖 `TestReceiptCLIBindingsAndUpstream`、`TestStudioReceiptRealLateStop`、`TestStudioReceiptPublication`、`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptBatchCurrent` 和 `TestReceiptCLITDD`。
- F9、F11 R5 verified: `live_cli`、`live_host`、`ring_history` 和对应原生回归通过。停止活动后空闲指针不能维持自动选择，切换项目后获授权的历史标识可在首次读取时恢复。
- F12 R5 verified: 复核 Fix4 的失败断言后，重放 0.18.0 同秒同名重建，冷读、热读和活动绑定均为零。目录创建所在毫秒和创建前结果对照通过。F16 另记两个已存在任务之间的换绑。
- F13 R5 verified: 复核登记项目详情、停止、换绑和清理的 Proof。旧版 CLI 配合隔离的 Pi 和 OpenCode 2.6.7，已登记与临时星环详情均为 `live=true current="2.1"`，保留 1.4、2.1 两次访问。
- F14 R5 verified: 复核两个来源停止顺序的 Proof。原生和打包服务均拒绝旧快照，停止次要会话后首次及同一订阅再读均仅余 2.3，已登记项目仍可查历史。

### F2 · blocker · native/internal/webstudio/receipt_source.go:38–46, receipt_discovery.go:94–109, native/internal/receipts/reader.go:71–78

Evidence: 验收 3、4 和 `req:backend/desktop-sessions#receipt-source`。Fix4 的冷、热别名 A30 → A32 → B1 → A30、信号缺失、目录替换、容量及并发断言均通过。用真实 localr12 在同一物理项目让工作台和监控同时看到 Pi 成功 seq 4 再停止至 seq 5。两端都保持时重放 seq 4 被拒。仅切换工作台或仅移除监控时，各 2 次均返回 `replay=4 sameepoch=true err=<nil> remainingView=1 bindings=1`。仅工作台直接切到 `os.SameFile` 确认的大小写别名、未预读该别名，2 次也恢复已停止的任务。重跑主会话 `TestWSObserverTransfer` 的重复发现、授权交接同样复现。见 Q 下 `continuous.log`、`transfer.log`、`altobserver.log`。

- R5 reopened: 任一观察方退出即按路径调用 `Forget`，其余观察方和连续移交给同目录的另一拼写均会丢失水位。需在同一物理工作树仍有观察或连续交接期间保持防回退依据，同时允许最后一个授权结束后释放。

### F10 · blocker · desktop/workflow-host/reviewReplay.ts:20–36,47–86,121–125

Evidence: 验收 3 和 `req:backend/desktop-sessions#readonly-receipts`、`#receipt-source`。原 `tdd_3`、`tdd_back`、`tdd_redone`、`tdd_external` 和已有混合历史用例通过。保留 TDD 的 2.4 红灯、2.5 修复、2.3 重构、2.4 绿灯，仅增加另一 DSH 来源的 2.2，与中间重构同毫秒。两次账本结论的时间各自唯一。Pi、OpenCode 均返回 `round=1 verdict=fail`，完成日志为 `[null]`，图、浮窗和星环也都只有 1 轮。移到首次评审前、末次评审后或去掉 DSH，6 个对照均为第 2 轮通过，日志 `[fail,pass]`。见 `tie_single.test.mjs:46–62` 和 `tie_single.log`，另有 `tie.log` 的两个无关来源互相冲突对照。

- R5 reopened: `ledgerVisits` 首次评审后遇任意时间冲突就中断，回退逻辑丢掉后来有独立证据的结论。应保留有序账本结论，不能推断同时发生的普通步骤顺序。

### F15 · blocker · native/internal/webstudio/receipt_upstream_test.go:91–92

Evidence: 评审清单要求测试通过。六包测试唯一失败项 `TestReceiptVisitsThroughWorkflowHost` 单独重跑 2 次，Pi、OpenCode 均失败。两端 `Messages` 都为空，`native/internal/ring/snapshot.go:251` 返回并行基线中的「仅同步已确认的步骤，完整对话请在原客户端查看。」，新增断言还要求提示含「只读」。见 `readonly.log`。主会话仅用临时 overlay 合并两项提示后通过，见 `$T/ev-r5-note.log`。

- R5 open: 对齐说明和断言，保留不返回对话正文的校验。此项为测试阻塞，未观察到对话泄漏。

### F16 · blocker · native/internal/follow/workspace.go:72–84,137, upstream.go:339–355, native/internal/evidence/scope.go:83–114

Evidence: 验收 2、4 和 `req:backend/desktop-sessions#receipt-source`。同项目下两个不同任务 A、B 均已创建。用随包 0.18.0 从子目录以同一 Pi 会话启动 A，执行 2.1 并记录成功的合成宿主通知。35 ms 后从会话外执行 `task start B`，两个指针的 `last_seen_at` 相同，B 指针实际晚于 A 访问。在 B 自己尚无访问时，冷、热两种读取都把 2.1 归给 B。B 执行 2.3 后两种读取都得到 `[2.1, 2.3]`。同秒重放 3 次均失败，等待 1100 ms 跨秒的两次对照都只得到 B 的 2.3。见 `rebind.go:73–118`、`rebind.log`、`rebind_later.log`。

- R5 open: 旧版指针已获纳秒安装时间，但活动和无会话内切换命令时的历史下界只使用目录创建时间与整秒绑定。必须排除指针切换前不能归给新任务的活动和步骤，保留新任务自己的结果。

### F17 · major · native/internal/webstudio/ring.go:61–78, native/internal/ring/catalog.go:360–391, native/internal/receipts/reader.go:137–146

Evidence: PRD 要求活动过期或撤权后清理缓存，验收 4。用真实 Reader、模拟 CLI 响应帧及独立本机活动，星环单独依次临时预览 65 个项目。每次仅 1 个项目活跃，授权结束时列表归零且原详情标识被拒。前 64 个均正常，第 65 个两次都为 `active chats=1 live=0`，共享读取器报 `ErrUnavailable`，新读取器可读 seq 4。只用两个项目，在第一次授权彻底结束后以另一实体复用相同物理路径，第二次独立活动也两次均报 `ErrInvalid`，新读取器仍可读 seq 4。对照仅在最后授权结束时显式释放，对两组各复跑两次均通过。见 `ring_release{,2}.log`、`ring_control.log`、`ring_replace{,_control}.log`。

- R5 open: 星环直接发现来源，清除了临时标识和投影后仍保留已退出项目的回执观察，最终耗尽上限。需与 F2 统一管理观察期限，确保最后一个来源退出后清理，其他来源仍活跃时保留保护。

### Round 5 — 2026-12-27

Diff: `ev-r5-view` 相对 `ev-r5-base` 的 `ev-r5.paths` 共 81 个文件。独立重建差异与 `ev-r5.diff` 逐字节一致，SHA-256 为 `488b5ed0426f5a57d6771a057d15a139b80738e6c88f838dc8e5732526ff2811`。复审后重新核对 81 个文件均一致。
Reviewer: specrune-check (check_evidence_five)
Candidate: red
New: F15, F16, F17
Reopened: F2, F10
Verified: F1, F3, F4, F5, F6, F7, F8, F9, F11, F12, F13, F14
Checks: 已核对任务原件、check.jsonl 引用、两仓契约、localr12 的协议和标准样例。六包 `go test -count=1 -v -tags=upstream` 顶层通过 397 项、按环境跳过 14 项、失败 1 项（F15）。定向竞态 24 项、第三轮和第四轮探针 8 加 7 项、六包 go vet、gofmt、根项目和宿主类型检查、Biome、Prettier、185 项 Node、13 项 Vitest 通过。另配独立目录后 `TestBindingInstalledSpecRune`、`TestExternalClientsFromShell`、`TestInstalledRelayFromStudio` 通过，含 4 次独立审批及 3 次交接。原生新协议使用真实 CLI 和合成宿主通知，未测试新协议双插件实包。旧版本机活动另用隔离配置。并行接力授权以对照基线为准。仅追加账本，未改候选、基线或打包产物。

复现命令如下，Q 中保留临时 overlay 和日志。直接切换大小写拼写需大小写不敏感卷。`R5_CONTROL=1` 为无其他观察者时显式释放的对照。

```sh
T=/private/tmp/wl-bridge.8BGlh9r7
Q=/private/tmp/evidence-check-five.A9BUHt
export PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI="$T/localr12/bin/specrune"
export R4_LEGACY_CLI=/private/tmp/evidence-check-four.NR3yL2/package/bin/specrune
cd "$T/ev-r5-view/native"
go test -count=2 -v -tags=upstream -overlay="$Q/continuous.json" -run '^TestR5Continuous$' ./internal/webstudio
go test -count=2 -v -tags=upstream -overlay="$Q/transfer.json" -run '^TestWSObserverTransfer$/^reselect$' ./internal/webstudio
go test -count=1 -v -tags=upstream -overlay="$T/altobserver-ev-r5-view.json" -run '^TestWSObserverTransfer$' ./internal/webstudio
node --test "$Q/tie_single.test.mjs" "$Q/tie.test.mjs"
go test -count=2 -v -tags=upstream -run '^TestReceiptVisitsThroughWorkflowHost$' ./internal/webstudio
go test -count=3 -v -tags=upstream -overlay="$Q/rebind.json" -run '^TestR5RebindCLI$' ./internal/follow
go test -count=2 -v -tags=upstream -overlay="$Q/rebind_later.json" -run '^TestR5RebindCLI$' ./internal/follow
for probe in ring_release ring_replace
do
  go test -count=2 -v -tags=upstream -overlay="$Q/$probe.json" -run '^TestR5Ring' ./internal/webstudio
  R5_CONTROL=1 go test -count=2 -v -tags=upstream -overlay="$Q/$probe.json" -run '^TestR5Ring' ./internal/webstudio
done
```

Verdict: red

2026-12-27 主会话确认。独立复测 F2 两方向各 3 次，9 种交接各 2 次，另外工作台、监控、星环只剩一方的 3 种情形各 2 次均会恢复停止前的数据。F10 对两种工作流、两宿主、复审成功和失败、单来源和多来源等 640 组交叉验证，272 组受时间冲突影响。F15 在保留两套原始断言、只合并提示的临时对照中各 3 次通过，原候选仍失败。F16 真实 CLI 同秒换绑 4 次均出现误归属。F17 连续 65 个项目和相同路径换目录两种探针各 2 次均失败，最后活动结束后显式释放的对照均通过。见 `$T/ev-r5-{continuous,alias,obs,ties,ledgerisolated,note,rebind,ringrelease,ringreplace}.log`。F2、F10、F15、F16、F17 待修，不延后。候选没有写回，下一份隔离副本为 `$T/ev-fix5-view`，已保留并行任务扩展的 1.4 → 2.1 → 2.2 → 2.3 → 2.2 回归，真实 Pi 与 OpenCode 均已通过该对照。还剩第 6 轮复审。

### F10 · 保留独立评审结论和有序的旧版回修

- Fix5 fixed: `desktop/workflow-host/reviewReplay.ts:11–84` 按时间分组，同一毫秒内的步骤各保留原时间并去重。独立账本结论分别计入轮次和流水，遇到冲突的普通步骤不再丢掉后续结论。同一时刻的矛盾结论不能补出一轮。旧版回修须有连续时序，且能与相邻的账本评审衔接。`launcherVisits.ts:117–118` 在冲突后仍按已回放的时间标出可见评审轮次，最近轨迹仍在冲突处截断。待复审。
  Proof: red-first。在 `$T/ev-fix5-view/desktop/workflow-host` 沿用 Round 5 的 PATH，执行 `node --test --test-name-pattern='keeps independent ledger rounds' receiptRoles.test.mjs`，修前 Pi、OpenCode 均在 `receiptRoles.test.mjs:72` 得到 1 轮而非 2 轮。补上回放后 `:98` 的最近评审标记仍为 undefined，期望 2。再以 `--test-name-pattern='legacy review visits|opposing verdicts'` 对原候选运行相同断言（仅替换夹具导入），`:391,422` 分别丢失末次 pass、额外插入无结论评审。修后四项通过。原探针在 `$T` 仅替换候选目录，执行 `node --test fix5-tie{,_single}.test.mjs`，修前 `:61` 有 4/16 项末次结论为 fail，修后全过。分别运行 `python3 <脚本>.py ev-fix5-view` 和 `node --test <脚本>-ev-fix5-view.test.mjs`，`r5ties:63–68`、`ledger-isolated:74–77`、`ledger-matrix:70–73` 修前失败 10/20、272/640、592/640 组，修后全部通过。覆盖默认和 TDD 流程、双宿主、跨会话、倒序重复输入、裁剪、撤销和连续回放。副本中的 `node --test *.test.mjs` 16 文件 188 项全过，无跳过。`(cd .. && npm run typecheck:host)` 和 `../node_modules/.bin/prettier --check launcherVisits.ts reviewReplay.ts receiptRoles.test.mjs` 通过。见 `$T/fix5-f10-{red,label-red,legacy-red,legacy-green,all,type,format}.log` 及 `$T/fix5-f10-{probes,ties,isolated,matrix}-{red,green}.log`。

### F15 · 星环说明只读步骤与完整对话的查看位置

- Fix5 fixed: 仅修改 `native/internal/ring/snapshot.go:251`。Pi 和 OpenCode 的提示保留客户端名称和原客户端查看说明，同时标明只读预览。保留原有空消息返回和两套断言。待复审。
  Proof: red-first。在 `$T/ev-fix5-view/native` 执行 `PATH="$T/bridge-pack3-node:$PATH" go test -count=3 -v -tags=upstream -run '^(TestRelayVisitsExplainReceiptOnlyClients|TestReceiptVisitsThroughWorkflowHost)$' ./internal/ring ./internal/webstudio`。修前 `native/internal/webstudio/receipt_upstream_test.go:91–92` 两个宿主各 3 次失败，消息为空，旧提示缺少「只读」。修后原命令连续两组均通过，含 `native/internal/ring/conversation_test.go:66–67` 的空消息、客户端名称与「原客户端」要求。`go vet -tags=upstream ./internal/ring` 和 gofmt 检查通过。见 `$T/fix5-f15-{red,green,final,vet,format}.log`。

### F16 · 旧版同一会话换绑后分别核对活动和历史

- Fix5 fixed: `native/internal/follow/workspace.go:30–34,69–85,135–148` 和 `upstream.go:343–355` 分开记录任务目录创建与本次绑定的时间。仅凭指针归属的活动和访问须晚于指针文件的创建及最后写入，也不得早于指针记录的时间。原地重写、复制精确时间戳和同秒换绑均重新核对。`native/internal/evidence/scope.go:26–47,74–124` 保留同代且有明确命令的早期区间。Pi 原始时间的小数精度只留在本地，OpenCode 毫秒时间无法证明先后时不自动选中。待复审。
  Proof: red-first。在 `$T/ev-fix5-view/native` 沿用 Round 5 环境，`sed 's/ev-r5-view/ev-fix5-view/g' "$Q/rebind.json" > "$T/f16-rebind.json"` 后执行 `go test -count=4 -v -tags=upstream -overlay="$T/f16-rebind.json" -run '^TestR5RebindCLI$' ./internal/follow`。修前 `$Q/rebind.go:107` 四次均报 B 继承 A 的 2.1，修后四次只出现 B 自己的 2.3，`rebind_later.json` 同样替换目标路径的跨秒对照修前、修后各两次通过。常设回归先执行 `go test -count=1 -tags=upstream -run '^TestLegacyWorkspace(Rebind|BindingPrecision)$' -v ./internal/follow`，再分别用 `^TestLegacyWorkspaceReusedPreciseTimestamp$`、`^TestLegacyExplicitVisitWithinCreationMillisecond$` 补测。修前 `native/internal/follow/workspace_rebind_test.go:71–72,97,101–102,123,144–145,169`（现 `:70–71,89,93–94,115,136–137,161`）冷、热读取均误标活动并返回旧结果，目录创建前 1 纳秒的旧结果被接纳，创建后 1 纳秒的有效结果被遗漏。最终四项在 `$T/ev-fix5-F16-original.json` 恢复 R5 两个 follow 文件时均失败，撤掉 overlay 后均通过。
  追加复跑 `go test -count=3 -tags=upstream -overlay="$T/ev-fix5-F16-deep.json" -run '^TestF16' -v ./internal/follow`，真实 0.18.0 子目录外部 A→B→A 加合成 Pi 通知、OpenCode 两种数据库的同毫秒对照都通过。两次换绑空档均无活动、临时选择和无主历史。真实 Pi、OpenCode 的 `webstudio/relay_external_integration_test.go:71–76,174–177` 仍只保留 A 的 1.4→2.1→1.4→2.2→2.3→2.2，显式接力、同名重建、创建和 42 组多会话对照通过。六包顶层 410 项通过、14 项按环境跳过，其中 3 项另在真实配置通过。`go vet -tags=upstream ./internal/evidence ./internal/follow` 及同两包竞态 117 项通过，另有五轮定向竞态 100 项通过。Windows、Linux amd64 测试交叉编译通过。日志见 `$T/ev-fix5-F16-*.log`。

### F2 · 同一工作树的观察交接和独立撤权

- Fix5 fixed: `native/internal/receipts/subscriptions.go:22–184` 和 `reader.go:80–165,227–266` 分开管理订阅和物理目录的回执水位。工作台、监控和星环各自取消读取，保留其余订阅的停止记录和增量游标。工作台交接采用已核实的目录身份，发现线程在共享锁外核实新拼写。每次读取仍核对物理目录和代次。见 `webstudio/receipt_source.go:35–54`、`receipt_discovery.go:112–144` 和 `receipts/current.go:21–31`。待复审。
  Proof: red-first。沿用 Round 5 环境，在 `$T/ev-fix5-view/native` 执行 `go test -tags=upstream -count=1 -v -run '^TestReceipt(ObserverLifetime|RingReleasesTemporaryProjects)$' ./internal/webstudio`。修前 `webstudio/receipt_lifetime_test.go:164`（现 `:185–188`）五种交接会恢复已停止任务。补测 `go test -count=1 -v -run '^TestSubscription(ColdAliasPeer|RevokesJustOneCaller)$' ./internal/receipts`，`subscriptions_test.go:81,199` 发现热读取消丢失增量及未读别名接回旧数据。修后这些断言和 `:87–94,132–139,172–178` 的降级保护、关闭、满额交接、阻塞和晚到对照均通过。见 `$T/fix5-life-{permanent-red3,cold-red,cold-green,full-3}.log`。
  四份 Q 探针均以 `sed 's/ev-r5-view/ev-fix5-view/g' "$Q/$probe.json" > "$T/fix5-life-$probe.json"` 改目标。用 `go test -tags=upstream -count=1 -v -overlay="$T/$name.json" -run "$pattern" ./internal/webstudio`，依次运行 `fix5-life-continuous`、`fix5-life-transfer`、`altobserver-ev-fix5-view`、`cross-obs-ev-fix5-view`，对应 `^TestR5Continuous$`、中间两份 `^TestWSObserverTransfer$`、`^TestObserverCrossLifetime$`。后两份在 `$T` 以 `python3 altobserver.py ev-fix5-view` 和 `python3 cross-observers.py ev-fix5-view` 生成。修前 `continuous.go:157–159`、`transfer.go:160–162`、`alt_observer_test.go:172–174`、`cross_obs_test.go:173–175` 均能从停止序号 5 回到 4。修后各跑两次，存续方均拒绝回退。别名探针一次在准备数据的 `hook-serve` 退出 3，单独再跑三轮 27 组通过。去除直接读取的 `only-observers-ev-fix5-view` 加 `^TestObserverWithoutRawReader` 12 组通过。见 `$T/fix5-life-{continuous,transfer,altobserver,cross}-{red,final}.log` 和 `$T/fix5-life-{altobserver-rerun,only-final,epoch_alias-final,epoch_alias_warm-final}.log`。

### F17 · 最后一个来源退出后释放星环观察

- Fix5 fixed: `native/internal/webstudio/ring.go:76–101,123–151` 合并已授权的历史与实时观察，仅用独立活动和监控范围发现项目。历史目录清单变化或直接拒绝访问时更新观察，工作区与监控切换在后台逐次核验历史授权，最后一方退出即释放。见 `ring/catalog.go:133–142,205–224`、`ring/service.go:49–79`、`webstudio/launcher.go:222–228` 和 `launcher_preview.go:64–74`。仍限制 64 个路径。待复审。
  Proof: red-first。沿用上面的 Q 替换和测试命令，取 `fix5-life-ring_release` 和 `fix5-life-ring_replace`，模式 `^TestR5Ring`。修前 `ring_release.go:61` 第 65 项无活动卡片、`ring_replace.go:72` 同路径新实体无卡片，独立读取均为序号 4。常设回归 `webstudio/receipt_lifetime_test.go:215`（现 `:224–231`）同样失败。修后各跑两次和 `R5_CONTROL=1` 各两次全过，活动到期后旧标识均不可用。见 `$T/fix5-life-{ring_release,ring_replace}-{red,final,control}.log` 及 `fix5-life-permanent-red3.log`。
  再跑 `go test -tags=upstream -count=1 -v -run '^TestReceiptRingHistoryLifetime$' ./internal/webstudio`，分步补测 `/switch` 与 `/(denied|switch-monitor|switch-scan)$`。修前 `receipt_lifetime_test.go:273,290,319,345,348`（现 `:278,337,345,348`）在实时刷新、工作区切换、监控同步后恢复停止记录，直接拒绝历史访问后又保留旧水位，连续撤权后第 65 项不可读。修后七组通过。在 `$T` 依次执行 `bash run-$mode.sh ev-fix5-view 1`，取 `recent`、`recent-switch`、`scanned-switch`。原 `retained-history.go:53,71`、`recent-switch.go:105`、`scanned-switch.go:139` 复现，修后 3、5、15 组全过，含最近项目与扫描目录相互交接。见 `$T/fix5-life-{history-red,permanent-switch-red,denied-red2,denied-green,recent-red,switch-red}.log`、`$T/pre6-scannedswitch-red.log` 和 `$T/fix5-life-{recent,recent-switch,scanned-switch}-final.log`。
  共用检查 `go test -count=1 -tags=upstream -v ./internal/{receipts,evidence,follow,upstream,webstudio,ring}` 顶层 414 项通过、13 项按环境跳过。六包 `go vet -tags=upstream`、改动文件 gofmt、receipts 的 Linux 和 Windows amd64 测试交叉编译通过。定向竞态发现 `receipt_observer_test.go:45,50` 测试替身关闭与交接并发，补锁后 `go test -count=20 -race -tags=upstream -v -run '^TestReceiptRingDropsLateScopeResponse$' ./internal/webstudio` 通过。四包定向竞态中 `follow/receipt_integration_test.go:256` 准备回执时 `hook-serve` 一次退出 3，独立复跑 follow 24 项通过，合计 99 个不同顶层通过，大小写敏感卷用例跳过。见 `$T/fix5-life-{full-3,package-race-2,late-race,package-race-3,package-race-follow,vet,fmt,linux,windows}.log`。

### 第 5 轮修复的合并复测

2026-12-27，主会话。并行的桌面接力任务在这期间补了长命令切换边界、手动接管前的原生创建时间核查、审批提示和两客户端并发。以这些改动为对照基线，保留同一条超长命令中的切换边界及精确时刻。测试只用临时目录和本机固定响应。

- 旧版回归夹具仍保留三种客户端存储的全部断言。补全 0.18.0 实际写出的 `platform`、完整的 `current_task` 和整秒 `last_seen_at`，并在指针安装后记录活动。修正前 `TestRelayFeedRunIdentity` 的三种存储都没有得到可读会话，修正后 3 轮均通过。见 `$T/pre6-relayid{,pass}.log`。星环测试分开生成绑定和活动时刻，避免用同一时刻冒充有序操作。
- `$T/extended-boundary.py` 仅改临时测试命令。将旧版任务切换放在超过 4,096 个字符的命令开头或末尾，合并前两次都在 OpenCode 的 A 中误入 B 的 2.3。合并后两种客户端均仅看到 1.4、2.1、1.4、2.2、2.3、2.2。见 `$T/pre6-{head,tail}-red.log` 与 `$T/pre6-{head,tail}.log`。
- 对前 5 轮检查器留存的反例，只调整目录和测试入口。第 4 轮 `legacy_ring` 原来替换整份测试文件，导致并行任务新增的并发场景无法引用共享的启动函数。将同一测试改名为 `TestR4ExternalClientsFromShell` 并额外装入，复原名字后用 cmp 核对内容未变。
- 补验历史项目切换。仅保留最近项目时 5 种操作有 4 种误认停止前的结果。仅在登记目录、从登记目录转入最近项目及反向转移，一共 15 种操作有 12 种复现。见 `$T/pre6-{recentswitch,scannedswitch}-red.log`。修复后最近项目 3 种列表操作、5 种切换操作和 15 种登记目录操作全部通过，包含连续移除 66 个历史项目。没有给历史项目额外的活动发现权限。
- `$T/observed-concurrent.py` 在两客户端实测中接入本次工作台和监控读取器。确认两个会话各有自己的任务与宿主，同时工作台只有一个自动选中项。原生活动结束后可以保留缺少回执的来源说明，但不得保留活跃标记和可用于跟随的来源标识。
- 补跑全包上游测试时发现生成文件未跟随步骤规则更新。真实基线的 `node native/internal/projection/build.mjs --check` 通过。候选在 `native/internal/projection/upstream_test.go:20` 报出 `Projection bundle is stale`，见 `$T/ev-r6-nativeup.log`。在隔离副本的 native 目录运行 `go generate ./internal/projection`，三份独立输出完全一致，SHA-256 为 `9212bfa3383733a3b3ef15a2174886ffb3a23a129756ab3cead8d75e81397923`。生成后 `node internal/projection/build.mjs --check`、三次 `go test -tags=upstream -count=1 ./internal/projection` 及竞态对照均通过，见 `$T/ev-r6-parity.log`。第 6 轮差异包含该生成文件。

### 第 6 轮核验记录

- F1、F4、F5、F6、F7、F8 R6 verified: 真实 CLI 的未确认指针、重复绑定、目录别名、裁剪窗口、两套流程的评审指南及无步骤工具的迟到结果均通过。覆盖 `TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptBatchCurrent`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole` 与 `TestStreamsUnscopedResultsLeaveStageIntact`。
- F9、F11、F12、F13、F14 R6 verified: 第三、四轮原探针全部通过。`live_cli`、`live_host`、`ring_history` 在活动结束后取消自动选择，历史授权切换仍生效。`recreate_cli` 同秒同名重建后冷、热读取均无旧结果。`legacy_ring`、`legacy_ring_cli` 中旧版 Pi、OpenCode 的已登记及临时星环详情均保留 1.4、2.1 和当前步骤 2.1。`legacy_multi`、`legacy_multi_host` 在次要活动来源退出后拒绝旧响应，仅保留 2.3。已登记项目空闲历史的改绑另见 F3。
- F10 R6 verified: 对照 Fix5 的轮数、末次结论、最近评审标记及旧版回修失败日志。第五轮单来源和多来源同毫秒冲突探针各 8 项及 `receiptRoles.test.mjs` 均通过。独立账本结论仍计轮，同刻矛盾结论不补轮，旧版回修按访问顺序重放。
- F15 R6 verified: 对照 Fix5 的提示失败日志。`TestRelayVisitsExplainReceiptOnlyClients` 和 `TestReceiptVisitsThroughWorkflowHost` 各 3 次通过。两客户端均无对话消息，提示保留名称、只读和原客户端查看说明。
- F17 R6 verified: 对照 Fix5 的临时项目释放、目录替换及历史项目切换失败日志。`TestReceiptRingReleasesTemporaryProjects`、`TestReceiptRingHistoryLifetime` 及第五轮释放和替换探针均通过。连续 65 个临时项目、相同拼写换目录及历史授权撤销均能释放。授权尚存、先直接打开活动项目的情形另见 F2。

### F2 · blocker · native/internal/ring/catalog.go:133–141,187,214–224,327 与 native/internal/webstudio/ring.go:76–98

Evidence: 验收 3、4 和 `req:backend/desktop-sessions#receipt-source`。复核 Fix5 失败日志后，工作台、监控、星环交接、大小写别名和已列出历史项目的原断言均通过。另在同一物理工作树保持最近项目授权，工作台选中别处。用独立的 Codex 活动发现项目，直接从 `live` 打开 `task`。真实 localr12 的 Pi 成功回执为 seq 4，停止至同代 seq 5 后两路均为零。结束独立活动，刷新 `live`，还原 seq 4。原有授权 ID 的 `task` 再次把 1 个已停止来源送入投影，另一组在新独立活动开始后由 `live` 返回 1 张旧卡。两路各 2 次复现。仅提前调用一次 `roots` 的对照共 4 次均为零。`desktop/src/workflow/ring/scene/monitor.js:374–377,518–542` 仅在历史模式加载目录，活动模式可直接打开首项。见 Q 下 `live_real.go:138–175`、`live_real.log` 与合成窗口对照 `live_history.log`。

- R6 reopened: `historyAllowed` 确认授权后没有将此观察纳入 `listed`，`publishHistory` 只保留经目录列表登记的历史观察。活动退出时仍获授权且已打开的项目丢失停止水位。应让已确认的历史观察独立于进入页面的顺序，真正撤去最后一份授权时再释放，保持历史授权与活动发现权限分离。

### F3 · blocker · native/internal/follow/workspace.go:155–175,181–209,262 与 native/internal/follow/receipt_feed.go:115–129

Evidence: 验收 2、4 和 `req:backend/desktop-sessions#receipt-source`。原 `TestStudioReceiptRealLateStop`、`TestStudioReceiptPublication` 均通过。已登记项目中，真实 0.18.0 配合 Pi、OpenCode 2.6.7 分别完成 demo 的 1.4、2.1，留下空闲历史。打包服务已返回 `run/list`、工作台尚未发布时，用同一会话执行 `specrune task start .specrune/tasks/other`，在磁盘确认改绑。两端均仅调用一次服务，`ReceiptsCurrentBatch=true`，首次返回 1 个旧实例，再读为零。保持绑定的两端对照均为 1 → 1。混合来源时，撤掉空闲来源后仍首次返回 [2.1 2.3]，再读仅 [2.3]，两次复现。改为撤掉活动来源则旧批次失效且首读为空。见 Q 下 `idle_real.go:82–112`、`idle_real_final1.log`、`idle_real_final.log`、`idle.go:114–119,136–149`、`idle.log` 与 `idle_single.log`。

- R6 reopened: `selectLegacy` 只跟踪 `nativeAt > 0` 的活动来源，已登记历史可由空闲指针贡献。`native/internal/webstudio/service.go:106–110,196–205` 发布前的校验缺少这些来源的身份，无活动来源时直接通过。应在慢读取结束时复核实际参与结果的每个旧版绑定，同时保留未改绑的登记历史。

### F16 · blocker · native/internal/evidence/scope.go:79–94,110–122 与 native/internal/follow/upstream.go:344–355

Evidence: 验收 2、4、`#readonly-receipts` 与 `#receipt-source`。复核 Fix5 的创建时刻、时间精度、同秒及跨秒换绑失败记录，原回归均通过。真实 0.18.0 与回环模型中，Pi 和 OpenCode 2.6.7 先在客户端明确启动 A，观测 [1.4 2.1]，从外部用同一会话改绑 B，客户端执行 2.3，观测 B 仅 [2.3]。外部再改绑 A，客户端执行 2.2，热读和冷读均得到 A [1.4 2.1 2.3 2.2]，混入 B 的 2.3。两客户端各复现 2 次。真实 CLI 配合合成 Pi 通知也连续两次复现，去掉首次客户端内显式启动则仅余 2.2。两次切换都有客户端命令的 `TestExternalClientsFromShell` 对照通过。见 Q 下 `mixed_real.go:120–128`、`mixed_real.log`、`mixed_real_repeat.log`、`mixedyes.log` 和 `mixed.log`。

- R6 reopened: 早期显式启动 A 使 `own=true`，外部换绑没有生成客户端命令边界，后续访问沿用该区间并绕过 `afterBinding`，已观测属于 B 的访问被归入 A。应只恢复归属有依据的区间，排除外部换绑中无法确认的访问，保留明确分界的合法历史。

### Round 6 — 2026-12-27

Diff: `ev-r6-view` 相对 `ev-r6-base` 的 `ev-r6.paths` 共 93 个文件。独立重建的差异与 `ev-r6.diff` 逐字节一致，499236 字节，SHA-256 为 `e23809b53ca63a90a85fe8fe6dfa0dc0c93544c96332746e7228ad53d2334922`。复核前后 `ev-r6.sha256` 的 93 项均通过。
Reviewer: specrune-check (check_evidence_six)
Candidate: red
New: none
Reopened: F2, F3, F16
Verified: F1, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F14, F15, F17
Checks: 已核对任务原件、check.jsonl 引用、两仓桥接契约及 localr12 的 v1 文档和样例。含 projection 的七包 `go test -p 1 -count=1 -v -tags=upstream` 顶层 427 项通过、13 项按环境跳过。四包定向竞态 32 项、七包 go vet、gofmt、投影生成一致性、根项目和桌面宿主类型检查、Biome、Prettier、188 项 Node、13 项 Vitest、第三至五轮原探针均通过。另配独立环境运行 `TestExternalClientsFromShell`、`TestExternalClientsConcurrent`、`TestInstalledRelayFromStudio` 均通过，含 4 次独立审批和 3 次交接。手动授权按并行任务基线核对。新协议使用真实 CLI 和合成宿主通知，双插件实包留待后续联调。旧版另测真实客户端和本机回环。仅追加本账本，未改候选、基线或打包产物。

复现命令如下。Q 中保留独立 overlay 和日志，失败断言及对照见上文。

```sh
T=/private/tmp/wl-bridge.8BGlh9r7
Q="$T/check-six.8kb6OTy7"
export PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI="$T/localr12/bin/specrune"
export R4_LEGACY_CLI=/private/tmp/evidence-check-four.NR3yL2/package/bin/specrune
cd "$T/ev-r6-view/native"
export WL_TEST_RELAY_PANEL="$PWD/.studio/panel" WL_TEST_PI="$(command -v pi)" WL_TEST_OPENCODE="$T/host-versions/oc267/opencode"
go test -count=2 -v -tags=upstream -overlay="$Q/live_real.json" -run '^TestR6RingReal$' ./internal/webstudio
go test -count=2 -v -tags=upstream -overlay="$Q/live_history.json" -run '^TestR6RingRetained$' ./internal/webstudio
R6_REBIND=1 go test -count=1 -v -tags=upstream -overlay="$Q/idle_real.json" -run '^TestR6IdleReal$' ./internal/webstudio
R6_REBIND= go test -count=1 -v -tags=upstream -overlay="$Q/idle_real.json" -run '^TestR6IdleReal$' ./internal/webstudio
go test -count=2 -v -tags=upstream -overlay="$Q/idle.json" -run '^TestR6IdleChangedWhileProjecting$' ./internal/webstudio
go test -count=2 -v -tags=upstream -overlay="$Q/idle_single.json" -run '^TestR6IdleChangedWhileProjecting$/^idle$' ./internal/webstudio
go test -count=2 -v -tags=upstream -overlay="$Q/mixed_real.json" -run '^TestR6MixedReal$' ./internal/webstudio
R6_NATIVE_A=yes go test -count=2 -v -tags=upstream -overlay="$Q/mixed.json" -run '^TestR6MixedRebindCLI$' ./internal/follow
R6_NATIVE_A= go test -count=2 -v -tags=upstream -overlay="$Q/mixed.json" -run '^TestR6MixedRebindCLI$' ./internal/follow
```

F16 补充复核。对照 `.specrune/tasks/12-26-desktop-relay-hosts/review.md:88–91`，在本轮候选独立重放缺失命令边界的归属问题。仅在临时 overlay 中把 `native/internal/evidence/relay_session_test.go:41` 的切换改为 `command specrune task start neighbor && pwd` 或 `SpecRune task start neighbor && pwd`。两种 OpenCode 存储与 Pi 各两次均在 `:149,318` 得到 [1.4 2.3 1.4 1.1 1.4 1.4 3.2]，比原用例多出邻任务的 2.3。沿用上面的环境分别执行 `go test -count=2 -v -tags=upstream -overlay="$Q/wrapped.json" -run '^Test(Pi|OpenCode)NativeStore$' ./internal/evidence` 和将 overlay 换为 `$Q/case.json` 的同一命令。见 `wrapped.log` 和 `case.log`。这里是存储回放，混合大小写的实际命令能否执行取决于客户端和文件系统。命令处理归并行任务，本轮只计 F16 的只读归属影响。主会话另行确认上述 F2、F3、F16 真实 CLI 路径均 2/2 复现。

Verdict: red

2026-12-27 主会话确认。复审通过 14 项，F2、F3、F16 重开。最初要求修复的 4 项中，F9、F10、F11 已通过，F2 在直接从活动进入时仍可复现。没有接受、拒绝或延后任何阻塞项。用户追加的第 4 至第 6 轮已用完，按 specrune-review 的轮次上限暂停。候选未写回，12-26-app-follow-integration 仍依赖本项通过。

主会话在相同差异上复跑。F2 实际回执两条路径各 2 次失败，先读取列表的 4 次对照通过。F3 真实 Pi 与 OpenCode 各 2 次换绑时均返回旧实例，4 次未换绑对照均通过。F16 两端各 2 次混合换绑，冷、热读取共 8 次均多出 2.3。真实 CLI 的跨秒及提前建立会话对照仍能复现。两个包装命令变体在 3 种原生存储各 2 次均失败，普通命令通过。保留[本机复现包](../../../../../tests/runs/12-26-app-host-evidence-r6/README.md)。13 组独立重放与切换对照的结果一致，按差异重建的 93 份候选文件逐项校验通过。

### 第二次追加复审授权

2026-12-27 08:28（本地时间），用户明确「再授权 3 轮复审，修复全部阻塞项，通过后继续按依赖顺序推进」。本任务追加第 7 至第 9 轮。先修复 F2、F3、F16，包括同期接力任务影响只读归属的命令切换场景。未授权延后任何阻塞项。已复核第 6 轮留档和同期基线，93 份候选一致，监测范围内无其他变化。修复副本为 `$T/ev-fix6-view`，独立复审之前不写回。
### F3 · 发布登记项目的历史前核对每个旧版来源

- Fix6 fixed: 在隔离候选 `$T/ev-fix6-view` 的 `native/internal/follow/workspace.go:153–317,332–371`、`upstream.go:49–67` 和 `receipt_feed.go:115–117` 中，单独记录实际提供历史的旧指针集合和身份摘要。读日志后及工作台、浮窗、星环返回前，按原会话键、任务目录代次、状态与协议复核。一次批量读取只检查一个工作树窗口，空闲历史不触发活动扫描、不选择任务，也不能用于临时预览。`webstudio/launcher_watch_read.go:43,130,160` 和 `ring/snapshot.go:79–82,129,144`、`ring/service.go:151,247–260` 覆盖离线、缓存及新投影，保留原有写操作确认。待复审。
  Proof: red-first。修前执行 `bash "$T/replay6.sh" ev-fix6-view 1 idle idlesingle idlecontrol idlereal`，`$T/qa-snapshot-6/probes/idle_real.go:112` 在真实 Pi 和 OpenCode 2.6.7 换绑后均返回旧实例 1 个，重读 0 个。`idle.go:119,149` 和 `idle_single.go:119,149` 在撤销后仍返回 1 个实例或 [2.1 2.3]。常设回归修前也在断言报错。修后仅通过临时 Go overlay 去掉 `native/internal/follow/workspace.go:371` 的 `retainLegacyHistory` 调用，`follow/workspace_publication_test.go:62,92,125,131,135` 再次接受失效来源、临时范围借用登记历史、两任务批次未核验，`webstudio/legacy_publication_test.go:74,77` 交付旧实例或保留旧图，`ring/registered_test.go:202` 在仅空闲、混合和缓存场景均未拒绝。候选文件逐字节不变。去掉 overlay 后在 `$T/ev-fix6-view/native` 执行 `go test -p 1 -count=1 -tags=upstream -run '^Test(LegacyRegisteredPublication|LegacyIdlePublication|RegisteredRingIdlePublication|LegacyPublicationChecksOnlyContributors)$' ./internal/follow ./internal/webstudio ./internal/ring` 全过。原重放命令次数改为 2，四组全过。两个客户端换绑后均首次拒绝、重读 0，保留绑定时均为 1 → 1，服务每次只调用一次。混合来源重读仅剩 2.3。`bash "$T/independent7/run.sh" ev-fix6-view publish` 84 组通过。`go test -p 1 -count=1 -v -tags=upstream ./internal/follow ./internal/ring` 两包 97 项通过，三包定向 `-race` 31 项、`go vet -p 1 -tags=upstream` 和 gofmt 通过。临时夹具测单来源空闲批次复核，每组 20 次，400 个归档任务时由遍历目录的约 14.69 毫秒降至约 0.65 毫秒，无归档约 0.59 毫秒。

### F2 · 从活动页直接进入星环时保留已授权的停止记录

- Fix6 fixed: `native/internal/receipts/subscriptions.go:28–40` 只返回本订阅已观察的目录身份。`ring/receipt_history.go:15–88`、`ring/catalog.go:124–145,211–220`、`ring/service.go:77,112–125` 在读取和切换工作区时按当前授权核对这些目录，撤去旧标识与缓存。即使从未列出目录，或首次只看到停止记录，也能保留仍有效的停止水位。`webstudio/ring.go:77–132` 在同一次活动刷新中合并授权，直接读取时复核即将失去的独立来源。历史权限不授予活动发现，最后一方退出才释放，仍最多保留 64 个路径。待复审。
  Proof: red-first。在第六轮环境执行 `bash "$T/replay6.sh" ev-fix6-view 1 live registry ocregistry realring`。修前 `$T/qa-snapshot-6/probes/live_history.go:56`、`registry.go:81`、`ocregistry.go:81`、`live_real.go:175` 的八个直接入口均在停止至序号 5 后恢复序号 4，先查 roots 的八个对照均无旧来源。修后次数改为 2，共 32 组通过，真实 CLI 为 localr12，宿主通知由夹具生成。`bash "$T/independent7/run.sh" ev-fix6-view order` 的 `order.go:127,139` 修前 27/48 失败，修后 48/48 通过。见 `$T/pre7-order-red.log`、`$T/fix6-F2-{replay-red,replay-final,order-final}.log`。
  在 `$T/ev-fix6-view/native` 执行 `go test -p 1 -tags=upstream -count=1 -v -run '^TestReceiptDirectHistory' ./internal/webstudio`。修前 `webstudio/receipt_direct_history_test.go:139,147,156` 十二组失败，包括只用详情读到停止、从未发卡、别名、工作区切换及撤权再授后旧 ID 仍有效。追加 `^TestReceiptDirectHistoryHandoff` 时 `:231` 的 live、task、roots 三种交接均恢复旧状态。修后这些断言与 `:174` 连续 65 个项目全过。`go test -p 1 -count=1 -v -run '^TestSubscriptionObservedRoots$' ./internal/receipts` 修前在 `receipts/observed_test.go:19` 把未打开的快捷路径计入观察，修后通过。见 `$T/fix6-F2-{direct-red,direct-handoff-red,direct-third,observed-red,observed-first}.log`。
  对 receipts、ring、webstudio 依次运行 `go test -p 1 -count=1 -tags=upstream -v ./internal/"$pkg"`，顶层 298 项通过、13 项按环境跳过。三包定向竞态 45 项、`go vet -p 1 -tags=upstream` 和 gofmt 通过。F11 原生切换探针两次、F17 释放与替换、23 组历史授权切换及工作台、监控、星环交接探针均通过。见 `$T/fix6-F2-race-first.log` 及 `$T/fix6-F2-*-final.log`。

### F16 · 旧版混合换绑后按可核实的区间恢复历史

- Fix6 fixed: 隔离候选 `native/internal/evidence/scope.go:79–102,129–146` 对 Pi、OpenCode 分开核对明确的同代启动、创建与依赖当前任务的访问。本次绑定前只恢复有离开边界的早期区间，重复启动同一任务不能证明此前离开，后续切换也不能跨越完成或归档来证明更早的归属。`relay_evidence.go:72–91,155–168` 和 `relay_command.go:12–63` 沿用接力任务的命令解析与成功校验，限制可确证目标的参数，补齐 `env` 的分词参数。疑似切换只中断归属，不产生访问。0.18.0 的阶段结果不带任务标识，若外部切换没有留下本机命令或其他可辨认的痕迹，无法从当前指针重建切换时刻。待复审。
  Proof: red-first。沿用 Round 6 环境执行 `bash "$T/replay6.sh" ev-fix6-view 1 control mixed older later realclient`。修前对照通过，`$T/qa-snapshot-6/probes/mixed.go:129`、`older.go:133`、`later.go:134` 均报 A 继承 B，`mixed_real.go:128` 的真实 Pi、OpenCode 2.6.7 冷热均得到 [1.4 2.1 2.3 2.2]。修后五组通过，外部两次换绑只保留 [1.4 2.2]。`python3 "$T/qa-snapshot-6/replay-switch.py" --count 2 "$T/ev-fix6-view/native"` 修前 `native/internal/evidence/relay_session_test.go:149,155,318,326` 的 `command` 与混合大小写均多出 2.3，修后 Pi 和两种 OpenCode 存储各两次通过。
  在 `$T/ev-fix6-view/native` 执行 `go test -count=1 -tags=upstream -v -run '^TestRelay(MixedTaskIntervals|WrappedSwitchDelimitsOnly)$' ./internal/evidence`，再加入 `ActivationArguments`。修前 `native/internal/evidence/relay_scope_test.go:60,85`、合并后补测的 `:94,139` 分别混入旧阶段、漏掉切换或误认不确定参数。追加 `-run '^TestRelayMixedTaskIntervals$'` 时 `:64` 还复现了 B 结束后再切到第三项导致 A 多出 2.3 和 3.4。仅撤回本次归属修复的 `-overlay="$T/ev-fix6-F16-original.json"` 让三组常设断言在现 `:64,98,143` 全部失败，撤去后通过。
  真实 0.18.0 双端另用 `-overlay="$T/ev-fix6-F16-directions.json" -run '^TestR6(ClientReturn|ExternalReturn|BothClient)$'` 在 `./internal/webstudio` 检查冷、热读。从外部离开并在客户端返回、在客户端离开并从外部返回、两次均在客户端的 A 历史依次为 [1.4 1.4 2.2]、[1.4 2.1 2.2]、[1.4 2.1 1.4 2.2]。R5 同秒及跨秒探针、真实客户端启动与并发、显式接力、Pi 混合大小写及双端 `command` 中途指针检查通过。两包 `go test -p 1 -count=1 -race -v -tags=upstream ./internal/evidence ./internal/follow` 顶层 122 项、同两包 `go vet -p 1 -tags=upstream` 与 gofmt 通过。日志见 `$T/ev-fix6-F16-*.log`。

### 第 7 轮核验记录

- F1、F4、F5、F6、F7、F8 R7 verified: `TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptBatchCurrent`、`TestStreamsRepeatBindOnlyRefreshesBinding`、`TestReceiptTaskAliasRequiresSameDirectory`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole` 和 `TestStreamsUnscopedResultsLeaveStageIntact` 通过。确认待处理指针、窗口裁剪、次要来源变化、重复绑定、物理目录别名、两套指南和无阶段迟到结果。
- F9、F11、F12、F13、F14、F17 R7 verified: `TestLiveSelection*`、`TestRingHistory*`、`TestLegacyWorkspaceSameSecondReplacement`、`TestRegisteredRingLegacy*`、`TestLegacyTemporaryRechecksEverySource`、`TestReceiptRingReleasesTemporaryProjects` 和 `TestReceiptRingHistoryLifetime` 通过。核对第三至五轮重放记录。空闲指针不能代替退出者，历史任务标识切换后重新核验，同秒重建不继承旧进度，登记与临时预览分别保留有效来源，连续 65 个临时项目及同名目录替换均释放。仍有授权时的停止序号另见 F2。
- F10、F15 R7 verified: `receiptRoles.test.mjs`、`receiptWindow.test.mjs`、`TestReceiptVisitsThroughWorkflowHost`、`TestRelayVisitsExplainReceiptOnlyClients` 通过。复核同毫秒冲突、独立评审及有序旧版回修对照。Pi 与 OpenCode 回执不提供原始对话，星环保留只读提示及回原客户端查看的说明。

### F2 · blocker · native/internal/webstudio/ring.go:77–91,117–123,174–187 与 native/internal/ring/service.go:49–78

Evidence: 验收 3、4 和 `req:backend/desktop-sessions#receipt-source`。对照 Fix6 的失败断言后，原四组入口、48 组顺序和 8 组撤权重授通过。新探针让独立的 Codex 对话持续活动。已扫描的项目通过真实 localr12 和合成 Pi 通知先读到成功序号 4，再确认同代停止序号 5，活动和详情均清空。切换到另一工作区，移除该项目的历史授权，还原序号 4。先读 `roots` 或请求旧 `task`，旧历史权限均已撤销，但随后 `live` 又返回 1 张已停止的卡，两路各 2/2 复现。先读 `live` 或没有切换工作区的 8 次对照均为零。历史页恢复时实际会先发目录请求，见 `desktop/src/workflow/ring/scene/monitor.js:374–377,1292–1293`。见 Q 的 `real_handoff.go:111–193`、`real_handoff.log`、`handoff.go:111` 和 `handoff.log`。

补测 `independent8/allorders.go:103–135` 64 组中 36 组恢复旧活动，含先撤去历史授权再切换工作区一次或两次的 24 组。`owners.go:87–110` 仅从活动进入的 78 组中 48 组复现，涉及监控目录、持续对话、路径别名及交接。各自其余 28、30 组对照通过，包括撤销最后一份授权后再授。

- R7 reopened: 交接时新读取器只有旧订阅，`current.selectHistory` 按历史范围单独选择，首次直接请求还可能因 `active == nil` 略过复核。持续获授权的物理工作树丢失停止记录。应同时核对交接时和下一次读取时的独立活动、登记目录与历史权限，保持停止序号直至最后一份授权退出，不扩大历史标识的使用范围。

### F3 · blocker · native/internal/follow/workspace.go:154–205,211–316,369–371、native/internal/evidence/pi_receipts.go:111–123 与 native/internal/webstudio/service.go:106–110,196–205

Evidence: 验收 2、4、`#readonly-receipts` 与 `#receipt-source`。复核 Fix6 的改绑失败和撤去 `retainLegacyHistory` 的断言，原 84 组及真实空闲换绑探针通过。另用真实 0.18.0、Pi 1.6.0 和 OpenCode 2.6.7 完成 1.4、2.1，保留同一任务、同一指针。隔离的打包服务已产生 `run/list` 结果，在工作台发布前移走测试用户的 Pi 会话目录或 OpenCode 存储目录。两端各两次均只有一次服务调用，`ReceiptsCurrentBatch=true`，首次返回 1 个旧实例，重读为零。未移动的对照均为 1 → 1。见 Q 的 `withdraw.go:83–117`、`withdraw_lost.log`、`withdraw_control.log`。

`independent8/sources.go:104–186` 在 7 种请求和 15 种 Pi 来源条件下，70/105 仍把旧批次判为有效，含 60 组交付过期读取。写入确认单独保留。35 组对照通过，包括无关来源变化、只改时间或追加无关消息。将日志所在目录移至相同前缀但与 cwd 不符的位置时，7 组重读均为热读有、冷读无，缓存命中早于 `piFolder` 核对。`independent8/db.go` 的 OpenCode 两种表结构、两种日志模式与活动或空闲组合有 48/80 误放行，含仍有活动但原步骤已修正、移除或失效的 16 组。

- R7 reopened: 空闲历史比较了指针摘要，活动来源还比较活动时间，均未确认实际贡献的原生会话和完成记录仍然有效。应核对这些来源的物理归属、创建时间和实际步骤结果，热读与冷读保持一致，保留无关变化下仍有效的历史。

### F16 · blocker · native/internal/evidence/relay_command.go:38–48、relay_evidence.go:72–90 与 scope.go:74–102,123–147

Evidence: 验收 1、2、4、`#readonly-receipts` 与 `#receipt-source`。复核 Fix6 的混合换绑、包装命令和完成后另启任务的失败断言。第六轮原探针通过，真实两端从外部离开再返回时均仅余 1.4、2.2，客户端内明确切换的对照保留早期 2.1。以下使用隔离的真实 0.18.0、Pi 与 OpenCode，同时核实中间及最终指针。

1. 父项目启动 other，执行 `specrune task start .specrune/tasks/demo --repo nested`，父、子两个独立项目中同一会话的指针分别为 other 和 demo。接着从父目录执行 2.3、启动父 other、启动父 demo、执行 2.2。父 demo 冷热两读均得到 [1.4 2.3 1.4 2.2]，应仅有 [1.4 2.2]，两端各 2/2 复现。将子任务换成 other 的 4 组对照均正常。见 Q 的 `nested_final.go:30–80`、`nested_final.log` 和 `nested_final1.log`。
2. 同一项目同时有 demo 和 12-24-demo。通过明确路径或裸名启动 demo，磁盘指针确认为 demo，执行 2.3，切到 other 再启动 12-24-demo 并执行 2.2。两端对 12-24-demo 均多出前一任务的 1.4、2.3。相反，仅有 12-24-red-demo 匹配 `start demo` 时，指针确认为 12-24-red-demo，重返该任务后两端却只保留 [1.4 2.2]，丢失明确切换前的 1.4、2.3。指定完整目录名和唯一 12-24-demo 两组对照均保留 [1.4 2.3 1.4 2.2]。见 Q 的 `names.go:23–98`、`names-{exact,bare,suffix,dated,unique}.log`，以及主会话 `independent8/bare.go`。

- R7 reopened: 旧版自动观察沿用 `commands.go:247–249,324–326,349–351` 的范围判断和末级名称，接受位于父目录内的另一项目，又将去掉日期的名称一律视为同一目标。SpecRune `v0.18.0:core/internal/specrune/store.go:169–208,231–290` 的带路径引用按实际项目解析，裸名优先精确目录，其次是唯一的 `-<name>` 后缀。应在确定历史区间前核对可验证的项目和任务归属，同时保留有明确边界的有效历史。此处仅检查自动观察，未把无可见差异的外部操作当作可恢复证据。

### Round 7 — 2026-12-27

Diff: `ev-r7-view` 相对 `ev-r7-base`，严格按 `ev-r7.paths` 的 100 个文件复核。重建差异 541922 字节，SHA-256 为 `2250ac7af53f36f453a00752057db884f793902b0eb8e3bdd610635195f9951d`。复核前后均与冻结差异逐字节一致，`ev-r7.sha256` 全部 100 项通过。
Reviewer: specrune-check (check_evidence_seven)
Candidate: red
New: none
Reopened: F2, F3, F16
Verified: F1, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F14, F15, F17
Checks: 核对任务原件、check.jsonl 全部引用、两仓桥接契约、候选会话规格及上游 v1 文档、样例。七包 `go test -p 1 -count=1 -v -tags=upstream` 顶层通过 438 项，13 项因卷或安装配置跳过，逐项与主会话 case、extra、dsh、relay018、four 通过记录交叉核对。五包定向竞态 49 项、七包 go vet、gofmt、投影生成一致性、根项目和桌面服务类型检查、Biome、Prettier、188 项 Node 和 13 项 Vitest 通过。真实客户端并发、外部启动及显式接力单独通过，含 4 次独立审批与 3 次交接。第六轮 13 组重放、命令切换变体及 independent7 的 48、84、8 组均通过。另核对主会话的多端、跨平台编译、大窗口、损坏尾部、空闲开销和 WKWebView 记录。新协议使用可信未发布 CLI、上游脱敏原生样例与合成信号，0.18.0 使用隔离用户目录和本机固定响应。v1 双插件实包联调属于后续任务。仅追加本账本，未改产品、测试、规格或打包产物。
Promote: 活动发现、绑定归属与执行事实分别核验 → `req:backend/desktop-sessions#receipt-source`。候选规格已有此项，补充 `#readonly-receipts` 与 `#preview-authority`，无冲突或替代。

复现用的临时覆盖文件和同名日志在 Q，均以冻结副本为目标。扩展矩阵独立重跑结果见 Q 的 `allorders.log`、`owners.log`、`sources.log` 和 `db.log`。

```sh
T=/private/tmp/wl-bridge.8BGlh9r7
Q="$T/check-seven.L0j1Gca7"
cd "$T/ev-r7-view/native"
export TMPDIR="$Q" PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI="$T/localr12/bin/specrune"
export WL_TEST_RELAY_PANEL="$PWD/.studio/panel" WL_TEST_PI="$(command -v pi)" WL_TEST_OPENCODE="$T/host-versions/oc267/opencode"
go test -p 1 -count=2 -v -tags=upstream -overlay="$Q/real_handoff.json" -run '^TestSevenRealHistoryHandoff$' ./internal/webstudio
go test -p 1 -count=1 -v -tags=upstream -overlay="$Q/handoff.json" -run '^TestSevenHistoryBeforeLive$' ./internal/webstudio
R7_WITHDRAW=1 go test -p 1 -count=2 -v -tags=upstream -overlay="$Q/withdraw.json" -run '^TestSevenWithdrawnNativeLog$' ./internal/webstudio
R7_WITHDRAW= go test -p 1 -count=1 -v -tags=upstream -overlay="$Q/withdraw.json" -run '^TestSevenWithdrawnNativeLog$' ./internal/webstudio
for control in 1 ''
do
  R7_CONTROL="$control" go test -p 1 -count=2 -v -tags=upstream -overlay="$Q/nested_final.json" -run '^TestSevenNestedTask$' ./internal/webstudio
done
for name in exact bare unique dated suffix
do
  WL_NAME_CASE="$name" go test -p 1 -count=1 -v -tags=upstream -overlay="$Q/names.json" -run '^TestDatedTaskAttribution$' ./internal/webstudio
done
go test -p 1 -count=1 -v -tags=upstream -overlay="$Q/allorders.json" -run '^TestHandoffAllOrders$' ./internal/webstudio
go test -p 1 -count=1 -v -tags=upstream -overlay="$Q/owners.json" -run '^TestObserverCrossing$' ./internal/webstudio
go test -p 1 -count=1 -v -tags=upstream -overlay="$Q/sources.json" -run '^TestNativeHistoryPublication$' ./internal/webstudio
go test -p 1 -count=1 -v -tags=upstream -overlay="$Q/db.json" -run '^TestOpenCodePublication$' ./internal/follow
```

Verdict: red

主会话复核了三项原始反例、七轮冻结摘要和真实宿主对照。F2、F3、F16 均保留为阻塞项。独立重放 15 组探针，11 组出现预期失败，另 4 组正常。项目内再核对两种宿主、12 种路径写法和 5 种操作，`--repo` 指向另一项目的 70 例均误认本地操作。后续修复要保留当前工作树内已核实的历史、真正撤权后的释放和未受影响的写入确认。第七轮候选不写入实际产品。继续使用用户追加授权中的第八轮复审。

### F16 · 旧版命令的工作树、任务与激活结果

- Fix7 fixed: `native/internal/evidence/relay_command.go:21–127` 按 0.18.0 的命令与选项区分执行目录、显式项目、任务引用和创建短名。`relay_target.go:14–141`、`scope.go:79–84` 在每次归属前复核项目别名和任务目录。带路径引用从选定项目解析，裸名先查精确目录，未命中才检查唯一后缀。每次判断一个任务的归属，最多列举一次同级目录。创建核对本代目录及本地日期，跨午夜需有明确完整名。`relay_outcome.go:27–168` 在本地读取成功回执中的必要字段，区分创建、激活、降级和完成。工具正文与会话键不进入访问记录。没有可见证据的外部切换仍无法重建。截断、有重复字段或缺少状态的 JSON 不能证明激活。待复审。
  Proof: red-first。沿用 Round 7 的 T。在 `$T/ev-fix7-view/native` 执行 `go test -p 1 -count=1 -tags=upstream -v -run '^TestRelay(ProjectOverrides|ExactAndSuffix|RepoAndTaskAliasRechecked|CreateUsesTaskDate)$' ./internal/evidence`。修前 `native/internal/evidence/relay_target_test.go:92,117,131,160,167,168,185` 复现跨项目、重名和缓存错误。补测 `-run '^TestRelayActivationResult$'`，修前 `relay_target_test.go:228,235,263` 的未激活、目标不符和两种损坏 JSON 多出 2.3 或 3.4。修后上述用例及 `TestRelayBareResultKeepsExactTask` 通过，断言现位于第 94、119、133、162、169–170、186–195、209、215、263 行。
  `bash "$T/replay7.sh" ev-fix7-view 1 nestedcontrol nested exact bare unique dated suffix` 修前 `$T/qa-snapshot-7/probes/nested.go:80` 和 `bare.go:98` 的两端冷、热读取均复现。嵌套项目、完整路径和精确裸名三组错误多出 1.4、2.3，唯一长后缀组则缺失这两项。修后真实 0.18.0 的 Pi、OpenCode 2.6.7 共 14 项通过，这三组只保留 [1.4 2.2]，唯一后缀保留 [1.4 2.3 1.4 2.2]。`bash "$T/independent8/run.sh" ev-fix7-view reporoot evidence` 修前 `independent8/reporoot.go:71` 命中 70/120，修后 120 项通过。两种 `--repo` 拼写及前后顺序覆盖 start、create、create --no-start、finish 和 archive。
  `bash "$T/independent8/run.sh" ev-fix7-view implicit` 及末参数换为 `creation`。R7 原始对照 `independent8/implicit.go:80` 和 `independent8/creation.go:119` 会将未激活任务认作当前任务。红灯日志为 `$T/independent8/implicit-ev-r7-view.lzOSQT.log`、`$T/independent8/creation-ev-r7-view.qFme1d.log`。修后 8 项和 12 项通过。OpenCode 创建时未绑定，之后显式启动的新任务保留 [1.0 1.4 2.2]，原任务保留 [1.4 2.3]。Pi 已激活时新任务保留 [1.0 2.3 1.4 2.2]。
  另取 `X=$T/fix7-f16`，执行 `go test -p 1 -count=1 -tags=upstream -v -overlay="$X/oc-limit-mutant.json" -run '^TestOpenCodeNativeStore$/^(1|2)$/^JSON_' ./internal/evidence`。临时将 JSON 解析失败视为可采信，`$X/oc-limit.go:138–139` 在 OpenCode 两版数据库的 513 和 1024 字符回执均多出 1.4、2.3，511 和 512 字符对照通过。改用 `oc-limit.json` 撤去变异，8 项通过，含完整原测试的 `-count=2` 再跑也通过。
  回归 `bash "$T/replay6.sh" ev-fix7-view 1 control mixed older later realclient`、`python3 "$T/qa-snapshot-6/replay-switch.py" --count 2 "$T/ev-fix7-view/native"`、三种客户端内外交替切换、旧版同秒与跨秒换绑、真实独立启动和并发、显式接力均通过。合并预演的两包常规及竞态各 134 项通过，预演 `go vet` 和最终副本所改 Go 文件的 gofmt 检查通过。复现和复跑日志见 `$T/fix7-f16/` 的 `*-red*.log`、`merged-*.log`、`directions.log` 和 `rebind*.log`。

### F3 · 复核旧版 Pi 与 OpenCode 实际贡献的原生记录

- Fix7 fixed: 隔离候选 `$T/ev-fix7-view/native/internal` 的 `follow/upstream.go:349–366,412` 和 `follow/workspace.go:143–203,210–422` 分开记录活动身份与本次贡献。扫描结束、工作台、浮窗和星环发布前，按原任务代次、指针与会话复核。只为实际提供步骤的来源重新核对记录，切换工作区后旧读取失效。空闲历史不能选图或扩大临时范围，写入确认和控制权限不变。`evidence/relay_evidence.go:32–48,303–325`、`relay_session.go:104–116`、`relay_activity.go:123–146` 比对原生会话的存储身份、工作目录、创建时间、完成步骤及归属状态。`pi_receipts.go:33–74,180–255` 在命中缓存前核对目录，增量读取复核保留窗口内的请求和结果位置摘要。`opencode_store.go:40–67` 与 `opencode_receipts.go:72–104` 同时检查数据库及 WAL 的变更。无关追加、时间触碰和无关表变更保留有效记录。待复审。
  Proof: red-first。沿用 Round 7 的 T，日志目录 `D=$T/f3-fix7.cPaWMOAf`。修前执行 `bash "$T/replay7.sh" ev-fix7-view 1 sources db steady withdraw`，`$T/qa-snapshot-7/probes/sources.go:159,176,186` 有 70/105 误放行、7 组冷热不一致、60 组交付旧结果。`db.go:81` 误放行 48/80。`withdraw.go:104,117` 两端各一次服务调用，移走存储后先返回 1 个旧实例，重读为 0。见 `$D/red.log`。新增常设回归另见 `reg-red.log`、`red-activity.log`、`red-switch.log` 和 `red-preview-switch.log`。修后在 `$T/ev-fix7-view/native` 用临时覆盖 `$D/weakened.json` 仅将 `evidence/relay_evidence.go:323` 的记录摘要换成会话摘要，执行 `go test -p 1 -count=1 -tags=upstream -overlay="$D/weakened.json" -run '^TestLegacy(PiPublication|PendingSwitchPublication|OpenCodePublication)$' ./internal/follow`，`follow/legacy_results_test.go:77,106`、`legacy_database_test.go:60` 和 `workspace_pending_test.go:78` 再次接受原步骤被更正或归属已变的批次，见 `mutation.log`。候选源码摘要未变。
  去掉覆盖后，`go test -p 1 -count=1 -v -tags=upstream ./internal/evidence ./internal/follow` 通过 135 项。四包定向 `-race` 通过 35 项，含未完成、失败、倒序和无关命令的切换对照。`go vet -p 1 -tags=upstream ./internal/evidence ./internal/follow ./internal/webstudio ./internal/ring` 和 gofmt 检查通过。重跑上述第七轮命令及 `bash "$T/replay6.sh" ev-fix7-view 1 idle idlesingle idlecontrol idlereal`，两轮各四组均通过。隔离的 Pi 1.6.0 与 OpenCode 2.6.7 移走存储或换绑后首次拒绝、重读为零，对照均为 1 → 1，每次只调用一次服务。`bash "$T/independent7/run.sh" ev-fix7-view publish` 的 84 组、`bash "$T/independent8/run.sh" ev-fix7-view wspublish` 与 `bash "$T/independent8/run.sh" ev-fix7-view ringpublish ring` 各 24 组通过，覆盖缓存、离线和同目录共同撤销、不同目录保留同伴的场景。见 `$D/*-frozen.log`、`$D/*-final.log`。隔离的 24 MiB Pi 样本中，50 次空闲核验平均 1.03 毫秒，12 次无关追加并核验平均 1.36 毫秒。仅在 macOS 实跑，Linux 与 Windows 的 amd64 目标只交叉编译了 evidence 和 follow。原生记录未加写锁，复核以读取时可见的有界窗口为限。

### F3、F16 补充核验 · 旧版命令与并行接力的交界

- Fix7 fixed: 主会话将接力任务本轮更新的两个原生读取器、命令历史及原生存储测试与本候选逐段合并。在 `native/internal/evidence/{pi_receipts,opencode_receipts,relay_evidence,scope}.go` 中，未经确认的切换只能暂停归属。保留已核实的历史和脱离状态，后者参与发布前比对。Pi 的增量校验涵盖等待中的工具请求，并按原始时间比较结果。OpenCode 的两个存储版本均保留请求与完成的先后关系。对已明确报告的只创建、未激活和未持久化，不用退出码推断新指针。自动观察沿用单独核实的精确绑定时间。未改动人工接力的授权和控制入口。待第 8 轮复审。
  Proof: red-first。在 `$T/ev-fix7-view/native` 使用 `go test -count=4 -p 1 -tags=upstream -overlay="$T/preview-peer8f/pendingReplay.json" -run '^TestLegacyPendingSwitchPublication$' -v ./internal/follow`。隔离合并前 `workspace_pending_test.go:78,81–91` 的请求未完成、明确失败和结果早 1 纳秒三组均四次误收旧结果，普通命令对照均通过。只换为 `pendingNew.json`，全部通过。该用例现已纳入常设测试。见 `$T/preview-peer8f/pending{Old,Replay,New}.log`。
  `native/internal/follow/workspace_test.go:352–388` 与 `workspace_rebind_test.go:140` 采用实际本地日期目录、同名裸目录和创建时间两侧的结果。修前裸目录三次继承错误创建记录。合并后执行 `go test -count=25 -tags=upstream -run '^TestLegacy(PendingSwitchPublication|CreateResults|ExplicitVisitWithinCreationMillisecond)$' -v ./internal/follow`，75 次顶层断言全部通过。见 `$T/independent8/{creation-initial,joint25}.log`。
  星环补测 `bash "$T/independent8/run.sh" ev-r7-view ringpublish ring`。移走共享文件夹会同时撤销两个 Pi 会话，另加独立子目录对照，要求保留未被撤销的另一个会话及身份。核实了原探针对此一项的不正确预期，修订断言后第七轮 24 项仍全部失败，候选 24 项全部通过。24 MiB 的 Pi 日志合并后测三次，首次读取中位数 36.54 毫秒，50 次空闲复核均值的中位数 1.00 毫秒，12 次逐条写入和复核均值的中位数 1.22 毫秒。见 `$T/independent8/joint-cost.log`。
  Proof: mutation。将解析 JSON 失败的结果临时当作成功的唯一变异，执行 `go test -count=1 -v -tags=upstream -overlay="$T/independent8/limit-mutant.json" -run '^TestOpenCodeNativeStore$/[12]/JSON_result' ./internal/evidence`。两种存储的 511、512 字符对照通过，513、1024 字符的截断结果均误收激活和随后 2.3。撤销变异后直接运行 `go test -count=2 -tags=upstream -run '^TestOpenCodeNativeStore$' -v ./internal/evidence`，全部通过。这 8 项已纳入常设回归。见 `$T/independent8/limit{2,-mutant}.log`。

### F2 补充复现 · APFS 上的规范等价路径

- Fix7 fixed: 同一目录的两种 Unicode 拼写在交接和超过项目上限时均按目录身份复核。原 `golang.org/x/text` 版本未变。复审对象为 `ev-r8-view`，前一份预验收数据保存在 `initial-unicode`，没有送审。
  Proof: red-first。在 `$T` 设置 `export TMPDIR="$T/physical-tmp"` 后以 `bash replay8.sh initial-unicode/ev-r8-view 3 accent` 与 `bash replay8.sh initial-unicode/ev-r8-view 5 accentquota` 可复现修复前的两条路径。监控根交接 3/3 恢复旧卡。已保留 63 个其他项目、另加 128 个快捷目录时，5/5 错误恢复旧序号。日志在 `$T/independent8/accent-ev-r8-view.4RZClo.log` 与 `accentquota-ev-r8-view.AhwJlQ.log`。改用修复后副本，分别 4 次与 8 次通过。正式冻结候选在 `$T` 执行 `bash replay8.sh ev-r8-view 5 accent quota accentquota`，三个探针各五次通过，见 `ev-r8-authority.log`。

### F2 · 星环授权交接与最后一次撤权

- Fix7 fixed: 在 `$T/ev-fix7-view/native/internal`，`webstudio/ring.go:50–149,177–206` 交接前捕获新工作区的监控设置和活动读取器。后台交接及后续目录、列表和详情读取均从订阅实际观察过的目录出发。仅对失去历史授权且没有直接监控授权的候选复核独立活动，遵守仅限登记项目的设置。`ring/catalog.go:31–34,205–213`、`ring/receipt_history.go:16–119` 区分可延续的观察、历史标识和临时预览。未打开的历史目录不领取回执，也不进入活动发现。最后一份授权退出时清除失效标识与缓存，预览读完仍释放订阅。`receipts/subscriptions.go:117–253` 在共享锁外核对切换拼写的候选，优先保留已观察目录，覆盖其他订阅已占位、尚未挂接的情形。上限仍为 64。见前项规范等价路径补证。待第 8 轮复审。
  Proof: red-first。取 `X=$T/handoff-fix7`。运行 `bash "$T/replay7.sh" ev-fix7-view 1 handoff realhandoff orders owners`，修前 `$T/qa-snapshot-7/probes/{handoff.go:111,real_handoff.go:193,allorders.go:135,owners.go:110}` 分别复现 12/24、2/6、36/64、48/78。修后 172 项全部通过。真实 localr12 配合隔离的合成 Pi 和 Codex 通知，确认停止序号 5 后还原 4，历史撤权、独立活动仍在时 6 项均为零张卡。见 `$X/round7-{red,final7}.log`。
  在候选 `native` 目录运行 `go test -p 1 -count=1 -tags=upstream -v -overlay="$X/r7-all.json" -run '^Test(Subscription(ReservedAliasHandoff|AliasTransferAtCapacity|ColdAliasPeer)|Receipt(HistoryHandoff|MonitorHandoff|RootsDoNotAdoptUnopenedHistory|TemporaryHistoryRelease|HistoryReplacedDirectory|HandoffTwoSpellings))$' ./internal/receipts ./internal/webstudio`。临时换回第七轮 5 个源文件，`webstudio/receipt_handoff_test.go:96,175,208,233` 再现活动恢复、未打开目录接手他人记录及已失效预览重新可读。`receipts/subscriptions_test.go:256` 的两种已占位情形均误收旧序号。去掉覆盖后 9 项通过，9 个改动文件前后摘要相同。见 `$X/{mutation,target}-final7.log` 和 `manifest-final7-*.sha256`。
  满额用例涉及随机遍历。上述变异首次运行时第 141 行未触发，定向重跑 `-count=4` 均复现。另有修前 `$X/quota.go:46` 4/4 误收旧快照。修后 `-overlay="$X/quota-all.json" -count=8` 的大小写、组合字符、已占位和冷订阅共 40 项通过。见 `$X/quota-{red,mutation-final7,final7}.log`。独立大小写敏感卷上，不同实体的 Straße 与 STRASSE 相互隔离，同一目录两种 Unicode 拼写维持停止记录，旧历史标识不可用。含 `TestReaderDistinctCaseWorktrees`，各通过 3 次，见 `$X/folded-case.{sh,log}`。
  `bash "$T/replay6.sh" ev-fix7-view 1 live registry ocregistry realring` 16 项及 `bash "$T/independent7/run.sh" ev-fix7-view order`、末参数换为 `reauthorize` 的 48、8 项通过。`bash "$X/r5.sh"` 首次在 `alt_observer_test.go:123` 准备数据时遇到一次 `hook-serve` 退出码 3。未改 200 ms 限时，独立重跑第三、五轮对照 15 次顶层检查均通过，另单跑 monitor 3 次均为 replay=0。见 `$X/round5-{final7,repeat,monitor-only}.log`。四包 projects、receipts、ring、webstudio 常规检查 314 项通过，13 项按安装及卷条件跳过，卷条件另测如上。定向竞态 20 项各跑两次，四包 go vet 与改动文件 gofmt 均通过。其余日志为 `$X/{round6,order,reauthorize,full,race,vet,gofmt}-final7.log`。未接入日常会话或进行双插件实包联调。

### 第 8 轮核验记录

本轮以 `T=/private/tmp/wl-bridge.8BGlh9r7`、`Q=$T/chk8.jEUgqY` 为复现目录。所有补充探针用 `go test -p 1 -tags=upstream -overlay`，目标为 `$T/ev-r8-view/native`。`Q/run.sh` 沿用 `supplementary8/run.sh` 的入口，临时文件和日志单独放在 Q。Pi 与 OpenCode 使用隔离用户目录、固定回环模型和副本中的 0.18.0 组件。命令环境为 `PATH="$T/bridge-pack3-node:$PATH"`、`WL_TEST_RECEIPTS_CLI="$T/localr12/bin/specrune"`、`WL_TEST_RELAY_PANEL="$T/ev-r8-view/native/.studio/panel"`、`WL_TEST_PI="$(command -v pi)"`、`WL_TEST_OPENCODE="$T/host-versions/oc267/opencode"`。

- F1、F4、F5、F6、F7、F8 R8 verified: `TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptBatchCurrent`、`TestStreamsRepeatBindOnlyRefreshesBinding`、`TestReceiptTaskAliasRequiresSameDirectory`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole` 和 `TestStreamsUnscopedResultsLeaveStageIntact` 通过。覆盖待确认指针、裁剪、次要来源、重复绑定、物理任务目录、评审角色与无阶段迟到结果。
- F9、F11、F12、F13、F14、F17 R8 verified: `TestLiveSelection*`、`TestRingHistory*`、`TestLegacyWorkspaceSameSecondReplacement`、`TestRegisteredRingLegacy*`、`TestLegacyTemporaryRechecksEverySource`、`TestReceiptRingReleasesTemporaryProjects` 和 `TestReceiptRingHistoryLifetime` 通过。空闲指针不能接管实时展示，历史标识切换后重新核实，同秒重建不继承进度，临时预览复核全部贡献者。最后一份授权撤销后，第 65 个项目可用。授权尚在的交接见 F2。
- F10、F15 R8 verified: `receiptRoles.test.mjs`、`receiptWindow.test.mjs`、`TestReceiptVisitsThroughWorkflowHost` 和 `TestRelayVisitsExplainReceiptOnlyClients` 通过。复核同毫秒冲突、账本中有独立凭证的后续评审、旧版有序回修及星环只读说明。Pi 和 OpenCode 的回执不提供原始对话。

### F2 · blocker · native/internal/receipts/subscriptions.go:210–230、reader.go:146–166 与 native/internal/webstudio/receipt_source.go:35–53

Evidence: 验收 3、4 和 `req:backend/desktop-sessions#receipt-source`。已核 Fix7 的失败和变异记录，重跑第七轮四组交接、组合字符、单订阅满额和占位别名均通过。新增对照只用实际已读的授权。工作台读到活动再读到停止，另一个订阅已经按原路径读到同一停止序号。保持另外 63 个项目的有效回执，工作台用 `useWorkspace` 将该项目切换到同一物理目录的另一种拼写，再关闭同伴并还原旧快照。Pi、OpenCode 的 `ReadContext` 都重新返回 1 个已停止的会话，预期零。两次均仅 `63-handoff` 的两端失败。62 个其他项目、原名不变、明确撤销所有授权后重授等 10 个对照每次均通过。复现 `bash "$Q/run.sh" ev-r8-view workspace 2`，见 `workspace.go:32–65`、`ev-r8-view.workspace.QFsw6p.log`。

下层 `bash "$Q/run.sh" ev-r8-view paired 2` 两次均在 `63-old` 读回序号 5 且无错误，见 `paired.go:54`、`ev-r8-view.paired.y0prhy.log`。`63-new` 也得到序号 5，但首次订阅在满额时可被拒绝，本项仅据工作台原本就有授权的交接定性。

- R8 reopened: `Select` 在为别名取得名额前释放原授权。仍有同伴持有原名导致名额无法腾出，`reserve` 返回的错误被跳过。同伴关闭后最后一个持有停止序号的对象被释放。应在不超过上限、不驱逐其他已核实来源的条件下，保持已有授权对同一物理工作树的观察，直至真正退出。

### F3 · blocker · native/internal/evidence/pi_receipts.go:45–72,104–126,225–232 与 desktop/workflow-host/follow.ts:284–300,539–548,790–796

Evidence: 验收 2、3、4 和 `#readonly-receipts`、`#receipt-source`。核过 Fix7 的存储、结果及未完成切换变异。重跑 `sources`、`db`、`withdraw`、`wspublish`、`ringpublish`、`TestLegacyPendingSwitchPublication` 均通过。仍有两处会让已失效步骤出现在后续读取中。

1. `bash "$Q/run.sh" ev-r8-view updated 2`。在 Pi 已记录的 2.1、2.3 之间等长更正旧命令或结果，同时追加一条无关消息。先前普通命令变为激活 beta，或启动 beta 的 JSON 从 `degraded:true` 更正为 `false` 时，`ReceiptsCurrentBatch` 均为 true，缓存仍将 2.3 归给 alpha，首次读取同一数据只有 1.4、2.1。将失败更正为成功也会错误保留 detached。两次均 3/6 失败，单独更正、单独追加和无关更正通过。见 `updated.go:25–47,76–87`、`ev-r8-view.updated.C1PvV9.log`。增量复用时只核验已入选的事件和待完成请求，无法识别这些会改变步骤归属的旧记录变化。
2. `R8_CHANGE=1 bash "$Q/run.sh" ev-r8-view corrected 2`。真实 Pi 与 OpenCode 完成 demo 的 1.4、2.1，在首次 `run/list` 已由服务算完且工作台尚未发布时，仅在隔离存储中把 2.1 的结果分别改为 `isError:true` 和 `metadata.exit:1`，未追加消息。工作台正确拦截初次响应，Go 重新读取仅有 1.4。同一服务重读 `run/list` 及 `run/load` 的实际 start 流水仍含 1.4、2.1，新服务读取同一份数据仅有 1.4。两端各三次复现。去掉 `R8_CHANGE` 两端均保留两步。见 `corrected.go:119,136,149–196` 和 `ev-r8-view.corrected.{MK5D88,6YVUPp,ogb6yM}.log`。按相同 host、ID、创建时间恢复旧步骤时，已更正的失败结果被当作一次较短的轮询。

- R8 reopened: 从原生增量读取到桌面服务重读，均需以更正后仍成立的命令和完成记录为准。应保留正常截短轮询、无关追加及独立来源中仍有效的历史，不能将被明确证伪的成功记录合并回来。

### F16 · blocker · native/internal/evidence/relay_outcome.go:45–50,93–104、pi_receipts.go:217–219 与 opencode_receipts.go:81–83

Evidence: 验收 1、2、4 和 `#receipt-source`。核对 Fix7 的失败记录及 `v0.18.0:core/internal/specrune/store.go:172–208,231–290,663–676`。第七轮嵌套项目、显式路径、同名裸目录、唯一后缀、日期目录及 `--repo` 对照通过。`TestRelayActivationResult`、`TestLegacyCreateResults` 和补充的 `implicit`、`creation` 均通过，未把只创建、未持久化和其他会话的结果当成成功换绑。

在隔离项目建 `task-link` 指向 `.specrune/tasks/demo`，真实 Pi 和 OpenCode 分别执行 `specrune task start ./task-link/. --json` 和 2.1。客户端退出后，仅删除这个链接或改指 other。真实 CLI 将解析后的目录写入绑定，两种操作前后 `current_task` 均为 `.specrune/tasks/demo`，指针字节不变，原生记录也未变。两端均返回 `ReceiptsCurrentBatch=true`，缓存为 [1.4 2.1]，新建 Feed 读取同一项目却为零条。普通文本输出同样复现。两种输出、两种操作和两个客户端共 8 组失败。链接不变和重建后仍指向 demo 共 6 个对照通过。

复现 `R8_CHANGE=retarget bash "$Q/run.sh" ev-r8-view retargetjson 1`，将 `retarget` 换为 `remove`、`same` 或去掉环境变量。见 `retargetjson.go:78,102–111` 和 `ev-r8-view.retargetjson.{y47kyc,yGhqZz,4c7r4W,eDxfhs}.log`。普通输出改用 `retarget` 探针，见 `retarget.go:82–84` 和 `ev-r8-view.retarget.{cRzf1X,vpwoKr,kRmRvf}.log`。

- R8 reopened: 首次解析用当前链接判断历史请求和真实返回是否相符，匹配后只缓存规范目标，导致缓存与重新打开时采用不同的身份依据。应依据可核实的历史结果、实际工作树及任务代次一致判定，保留有证据的有效步骤，不能让旧路径改指后把步骤转给其他任务。此处有明确的规范目录和持续有效的同一绑定，无须从无标识的阶段输出猜测外部切换。

### Round 8 — 2026-12-27

Diff: `ev-r8-view` 相对 `ev-r8-base`，按 `ev-r8.paths` 的 115 个文件核验。差异 627393 字节，15688 行，SHA-256 为 `d985a66df88772290dd208ef77ebe5ca0c9e6adeaa55e1ea8ef53b06f388d2a3`。复核前后重建一致，`ev-r8.sha256` 的 115 项均通过。
Reviewer: specrune-check (check_evidence_eight)
Candidate: red
New: none
Reopened: F2, F3, F16
Verified: F1, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F14, F15, F17
Checks: 核对任务原件、check.jsonl 全部引用、两仓桥接契约、候选规格、上游 v1 文档和样例。七包 `go test -p 1 -count=1 -v -tags=upstream` 顶层 458 项通过，13 项因卷或安装配置跳过，逐项核对主会话 case、extra、dsh、relay018、four 的通过记录。五包定向竞态 102 项、七包 go vet、gofmt、投影生成一致性、根项目与桌面服务类型检查、Biome、Prettier、188 项 Node 和 13 项 Vitest 通过。第六轮 13 组、切换变体 3 组、第七轮 16 组及第八轮既有 8 组重放通过。真实客户端独立运行 `TestExternalClientsConcurrent` 和 `TestExternalClientsFromShell` 通过。另核对主会话跨平台编译、WKWebView、多端接力、大窗口、损坏尾部与空闲开销记录。v1 使用可信未发布 CLI、上游脱敏样例及合成信号，未进行后续任务的双插件实包联调。本轮只向仓内追加本账本，未改产品、测试、任务原件或规格。
Promote: 活动发现、绑定归属与执行事实分别核验 → `req:backend/desktop-sessions#receipt-source`。候选规则已覆盖连续授权及缓存与首次读取身份一致性，与 `#readonly-receipts`、`#preview-authority` 兼容。

Verdict: red

主会话复核第八轮 115 项文件与差异摘要，确认 F2、F3、F16 仍阻塞，其他 14 项已核验。除第七轮的回归外，用 12 组新增探针复查。9 组失败，3 组正常。满额时已授权工作台的交接会恢复停止前的会话。更正旧 Pi 记录并追加消息后，发布前复核错误地接受了旧批次。两种真实客户端更正步骤为失败后，原生层已过滤，桌面服务重读仍能合并回失效步骤。两端的任务链接被移除或改指时，绑定保持不变，普通和 JSON 回执都出现冷热读取不一致。详见本机 `tests/runs/12-26-app-host-evidence-r8/` 的 `counterexamples.txt` 和 `replay.py`。本轮未写回产品。按用户追加授权进入修复，下一次独立复审为第九轮。

### F2 · 满额时多个订阅交接同一工作树

- Fix8 fixed: 在 `$T/ev-fix8-view/native/internal/receipts`，`reader.go:25–59,97–146` 与 `slots.go:10–95` 分开管理共享读取名额和每个订阅实际获准使用的路径。经目录身份核实的别名可共用已有名额、读取队列、停止序号及已退出的代次。共享名额和单一读取器的路径数各自不超过 64。每次实际读取仍核对工作树代次。`subscriptions.go:31–125,131–284` 单独撤销每个订阅的每种拼写，原名离开时改用仍有效的别名，最后撤权时释放记录。超额选择先保留本订阅再核对同伴的已观察目录，兼顾尚未打开的占位。目录查询在共享锁外完成。待第 9 轮复审。
  Proof: red-first。取 `X=$T/handoff-fix8`。运行 `TMPDIR="$T/physical-tmp" bash "$T/replay8.sh" ev-fix8-view 1 paired workspace chain`。修改前 `$T/qa-snapshot-8/probes/paired.go:54` 的 63-old、63-new 两例读回序号 5，`workspace.go:65` 的 Pi 和 OpenCode 工作台各恢复 1 个已停止会话，`chain.go:91` 的冷读、先读、重复选择、取消和第三方接手共 5 例恢复旧序号。修改后 9、12、18 项全部通过。上述命令追加 `handoff realhandoff orders owners quota accent accentquota`，先前的 172 项交接和 3 项容量及 Unicode 对照也通过。见 `$X/original-red.log` 与 `replay-final.log`。
  在 `$T/ev-fix8-view/native` 以 `go test -p 1 -count=1 -tags=upstream -v -overlay="$X/mutation.json" -run '^TestSubscription(SharedLastSlot|SpellingLimit|CancelsSharedAlias|SharedAliasReplacement)$' ./internal/receipts` 临时换回第八轮的两个源文件并去掉新增的名额管理文件。`subscription_capacity_test.go:77,113,209` 分别重现最后别名未留下、交接时无法发起读取和 9 种方式未保留授权，目录替换对照通过。撤去覆盖后改用 `-count=3`，4 项各 3 次通过，覆盖交接期间立即读取、并发撤销、不同实体隔离、同订阅 64 种拼写、旧代次拒绝和最后撤权后重新授权。见 `$X/mutation.log`、`new-tests.log` 及 `check-start.sha256`。
  补测新订阅从同伴接手时还有超额快捷项，及另一订阅已确认目录但尚未读取的情形。`$X/peer-quota.go:47` 与 `reserved.go:51` 在修复过程中分别 5/5 和 3/3 读回旧序号。对应 `-overlay="$X/peer-quota.json" -run '^TestHandoffFromPeerMixedBudget$'` 和 `-overlay="$X/reserved.json" -run '^TestInitialReservedTransfer$'` 分别重跑 8 次、5 次通过，见 `$X/{peer-quota,reserved}-{red,fixed}.log`。常设容量测试用真实订阅和夹具响应，另 63 项用已占用名额模拟。工作台探针以真实 Go 工作区选择和夹具 CLI 逐个读取其余 63 个项目。
  `bash "$X/r5.sh"` 第三、五轮 15 次顶层检查，`bash "$T/replay6.sh" ev-fix8-view 1 live registry ocregistry realring` 16 项，`bash "$T/independent7/run.sh" ev-fix8-view order` 及末参数换为 `reauthorize` 的 48、8 项通过。回执包常规 48 项通过，普通卷跳过的 `TestReaderDistinctCaseWorktrees` 与 `$X/distinct.go:33–43` 在独立大小写敏感卷各通过 3 次。定向竞态 13 项、go vet 与 gofmt 均通过。见 `$X/{round5,round6,order,reauthorize,full,case,race,vet,fmt}.log`。仅用隔离数据，未进行双插件实包联调。

### F3 · Pi 原生读取与发布前复核

- Fix8 fixed: 在 `$T/ev-fix8-view/native/internal/evidence/pi_receipts.go:34–124,140–146,249–291`，文件增长时先核对旧记录中的请求、相关结果和父链，覆盖保留步骤之间的普通工具、失败与未激活结果。连续字节合并成区间，缓存中只为核验保留区间位置和一个摘要。大段无关用户正文和无对应请求的结果正文可跳过。按至多 64 KiB 分块读取并检查取消。摘要一致才复用旧记录并处理新增内容，无法核实或超过 4096 个不连续区间时重新读取。文件未变时沿用已有快路径。桌面合并另记，原生部分待第 9 轮复审。
  Proof: red-first。取 `X=$T/F3-source8.qLAYqieB`。修改前运行 `bash "$T/replay8.sh" ev-fix8-view 2 updated`，两次均在 `$T/qa-snapshot-8/probes/updated.go:85–87` 的 switch、result、degraded 三例错误接受旧批次，缓存多出 2.3 或保留 detached。早期按记录数截断的修法在其后追加 2500 次普通命令仍有 switch 和 degraded 两例失败，见 `$T/independent9/overflow.go:90–92`。最终运行 `bash "$T/replay8.sh" ev-fix8-view 2 updated sources db wspublish ringpublish` 与 `bash "$T/independent9/run.sh" ev-fix8-view overflow 2` 均通过。两组更正探针每轮各 6 例，单独追加和无关更正仍接受原批次。见 `$X/{red,overflow-red,probes-final,overflow-final}.log` 及 `$T/independent9/ev-fix8-view.overflow.0WyyNv.log`。
  在 `$T/ev-fix8-view/native` 用 `go test -p 1 -count=1 -tags=upstream -v -overlay="$X/old.json" -run '^TestLegacyPiCorrectionWithAppend$' ./internal/follow` 仅临时换回第八轮的 pi_receipts.go。`internal/follow/legacy_pi_correction_test.go:36–49,93–103` 的 14 例中 8 例失败。取消覆盖后以 `-run '^Test(PiIncrementalChecks|PiChecksKeepRetainedReceipts|PiCheckOverflowRequiresFreshRead|LegacyPiCorrectionWithAppend)$' ./internal/evidence ./internal/follow` 全部通过，覆盖同批纠正与撤回、超长命令、纳秒先后、分支、首次与缓存读取一致及更正后稳定性。`internal/evidence/pi_receipts_test.go:28–116` 实测增量不回读两段 64 KiB 无关正文，取消、早期记录更正、已发布缓存隔离和区间超限均通过。见 `$X/{old-red,new-final}.log`。
  `bash "$T/replay8.sh" ev-fix8-view 3 nativeidle` 在 24 MiB 用户正文上三次测量的中位数，首次读取、50 次空闲复核均值、12 次追加复核均值依次从 35.55、0.913、1.189 ms 变为 36.93、0.943、1.480 ms。追加成本仍随需核验的工具记录字节数增长。`TMPDIR="$T/physical-tmp" bash "$T/replay8.sh" ev-fix8-view 1 steady withdraw` 在隔离 Pi 1.6.0 与 OpenCode 2.6.7 上通过，未变化与撤回各仅一次调用。两包 `go test -p 1 -count=1 -v ./internal/evidence ./internal/follow` 通过 135 项，增加 `-race -tags=upstream -run '^Test(Pi|LegacyPi|LegacyPendingSwitch|Relay|LegacyWorkspaceRebind|LegacyTemporaryCorrection|LegacyWithdrawal)'` 通过 28 项。`go vet -p 1 -tags=upstream` 两包与三份文件 `gofmt -l` 均无输出。见 `$X/{pre-cost,final-cost,withdraw-final,normal-final,race-final,vet-final,format}.log`。

### F3 · 已发布后更正第二次评审，保留另一会话

- Fix8 fixed: 主会话在隔离副本新增跨层常设用例 `native/internal/follow/legacy_history_integration_test.go:15–59`。使用两个独立绑定和同一工作流服务，保持图实例和另一会话的 1.1，第二次评审从成功改成失败再复原。核对完整步骤序列与轮次 2 → 1 → 2。产品修复由桌面服务实现员另记，待第九轮复审。
  Proof: red-first。在 `$T/ev-fix8-view/native` 运行 `go test -p 1 -count=4 -tags=upstream -run '^TestLegacyReportCorrectionAfterPublication$' -v ./internal/follow`。修复前四次均在第 57 行读回多余的 2.2 和第 2 轮，预期末步 2.3、第 1 轮。重建服务后改用 `-count=10 -run '^Test(LegacyReportCorrectionAfterPublication|RelayFeedRunIdentity)$'`，两项各十次通过，保留普通短轮询的正常行为。另运行 `bash "$T/independent9/client.sh" ev-fix8-view peer 1`，Pi、OpenCode 两种顺序均保留另一端的记录。修复前 `independent9/peer.go:226` 八项冷热读取不同，修复后十项通过。见 `$T/independent9/{test-red,test-green,ev-fix8-view.peer.oMAPNB,ev-fix8-view.peer.2q9r0h}.log`。

### F16 · 旧版任务链接与项目链接的历史归属

- Fix8 fixed: `native/internal/evidence/relay_command.go:98–126`、`relay_outcome.go:26–119` 和 `relay_target.go:14–120,147–270` 分开核对项目和任务。0.18.0 成功启动时已将解析后的规范任务名交给指针和回执。对可信工作树内的任务链接，用此名称核对当前绑定与目录代次，不能由链接现在的去向改写历史。存在明确冲突的普通目录时核对其创建时间。对已消失的名字，旧版无法还原它原本是链接还是后来删除的目录，此时按同一工作树的明确回执核对规范任务名，不以现有链接目的地作证。项目链接没有对应的历史工作树标识。每次读取复核 `--repo` 的物理工作树及沿途链接的时间，不能用事后新建的项目链接证明旧命令。保留同一链接随普通父目录复原的记录。待第九轮复审。
  Proof: red-first。取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`X=$T/fix8-f16`，在 T 下执行 `TMPDIR="$T/physical-tmp" bash replay8.sh ev-fix8-view 1 normalalias retarget remove samejson retargetjson removejson`。修前 `qa-snapshot-8/probes/retarget.go:82–84` 和 `retargetjson.go:109–111` 的 Pi、OpenCode 普通与 JSON 回执在移除或改指后共 8 项冷读为空，缓存仍为 [1.4 2.1]。修后 12 项均保留原历史。另把任务链接放在 `.specrune/tasks` 下，用裸名和完整路径分别启动，`$X/link-inside.go:110–112` 曾在 8 项中重现同一错误，修后均通过。见 `$X/alias-{red,final}.log`、`$X/inside-{target-red,final}.log`。
  补测 `bash independent9/client.sh ev-fix8-view foreign` 及末参数换为 `repobinding`。前一版只查链接当前指向，`independent9/foreign.go:108–110` 的两端同名任务在项目链接改指后都误收了子项目的 1.4、2.3。该事实表明早期 `again` 探针把新建同名项目链接视为原链接的预期不成立。`repobinding.go:201,203` 分开验证重建和原样移回，修前 8/16 误恢复，修后 16 项和 foreign 的 4 项均通过。原链接未变或随父目录移回时，各次读取均保留 [1.4 2.3 1.4 2.2]。新建项目链接、替换父级或间接链接时仅保留 [1.4 2.2]。见 `$X/{foreign,repobinding}-{full-red,ready-full}.log`。
  在 `$T/ev-fix8-view/native` 执行 `go test -p 1 -count=1 -tags=upstream -v -overlay="$X/original.json" -run '^TestRelay(ReportedAliasHistory|ReportedTargetIsolation|ReportedShortNameConflict|ProjectLinkHistory|RepoAndTaskAliasRechecked)$' ./internal/evidence`，仅用第八轮的三个实现文件替换本次实现。四组新增断言在 `native/internal/evidence/relay_target_test.go:323,341,372,394,425–426,492` 复现历史丢失、误转移和精确目录冲突。旧别名对照仍通过，原夹具仅把命令时间放到链接创建之后。去掉覆盖五项通过，`-count=20` 也通过。前后 `$X/proof.sha256` 四项一致。见 `mutation.log`、`mutation-control.log` 和 `alias20-final.log`。
  在 T 下再运行 `TMPDIR="$T/physical-tmp" bash replay8.sh ev-fix8-view 1 nestedcontrol nested exact bare unique dated suffix reporoot creation implicit`，十组通过。evidence 包上游测试 77 项、定向竞态 9 项、go vet 与 gofmt 检查通过。本机 macOS 上使用隔离的 0.18.0 资源、Pi 1.6.0、OpenCode 2.6.7 和回环固定响应。另用 `-overlay="$X/bench-suffix.json" -bench '^BenchmarkF16Read' -benchtime=100ms` 重放 2,048 条同一拼写的合成命令，完整名、路径、短名、项目链接和任务链接各测两次，每次约 0.16–0.29 毫秒，不含宿主扫描。见 `$X/previous-final.log`、`full-final.log`、`race-final.log`、`bench-final.log`。

### F3 · 桌面服务重读已更正的旧版历史

- Fix8 fixed: 在 `$T/ev-fix8-view/native/internal/follow/upstream.go:402–414,484,577–584`，只有观察工作区或回执来源时核验的旧版 Pi、OpenCode 历史才带 `legacyWindow: true`。该标记参与报告缓存比对，经过 `webstudio/managed.go:140,154–182` 的受管区间过滤仍保留。`desktop/workflow-host/workspaces.ts:45–47,141–153` 核对宿主、作用域、原生来源、创建时间和报告类型。`follow.ts:284–302,507–515` 在过滤后保留标记，以当前窗口重算该来源的步骤、轮次和游标，既不读取也不写入部分轮询缓存。普通接力、其他来源的短轮询、受管历史和 v1 判定不变。待第九轮复审。
  Proof: red-first。取 `X=$T/f3desk8.SWs7j8YN`，在 T 下运行 `TMPDIR="$T/physical-tmp" bash replay8.sh ev-fix8-view 1 unchanged corrected`。修前 `qa-snapshot-8/probes/corrected.go:194–196` 的 Pi、OpenCode 都拦截了初次结果，原生层和新服务均只看到 1.4，同一服务仍返回 [1.4 2.1]。在隔离副本 `desktop` 执行 `npm run build:host` 后重跑，两端三处均只见 1.4，未更正对照均保留 [1.4 2.1]。见 `$X/{red,build,green}.log`。另跑 `bash independent9/client.sh ev-fix8-view phaseedit`，`independent9/phaseedit.go:206,215` 的单步失效、撤去中间修复、撤去末次评审和替换步骤由 8 项不一致变为 10 项含对照全部通过，恢复原记录后流水和实例号保持一致。见 `$T/independent9/ev-fix8-view.phaseedit.{iX8VN6,SJ0MNs}.log`。旧版 0.18.0、Pi 1.6.0、OpenCode 2.6.7 只使用隔离用户目录与本机固定响应。
  在 `desktop/workflow-host` 执行 `node --test legacyWindow.test.mjs`，修前第 39、73 行两端均留下第 2 轮或已撤去的 2.3。修后 `node --test *.test.mjs` 194 项全过，无跳过，含新文件 6 项与现有短轮询、v1、受管控制对照。在 `native` 执行 `go test -p 1 -count=1 -tags=upstream -v -run '^TestManagedTurnKeepsLegacyWindow$' ./internal/webstudio`，修前 `legacy_window_test.go:22` 复现过滤后丢失标记。修后与 `TestLegacyReportCorrectionAfterPublication`、`TestRelayFeedRunIdentity` 等两包定向 9 项均通过。宿主类型检查、Prettier、两包 go vet 和所改 Go 文件 gofmt 均通过。见 `$X/{desktop-red,desktop,managed-red,go-focused,typecheck-first,prettier,vet,gofmt}.log`。
  Proof: mutation。用 `go test -p 1 -count=1 -tags=upstream -v -overlay="$X/cache-mutant.json" -run '^TestLegacyWindowCacheMode$' ./internal/follow` 临时移除 `upstream.go:405` 的读取模式比较。步骤和时间相同时，`$X/cache.go:40` 两次在普通轮询中收到旧窗口标记。换用 `$X/cache-new.json` 仅挂入测试，切换及两种构造方式对照均通过。见 `$X/cache-{mutant,new}.log`。

### 第 9 轮核验记录

本轮取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`Q=$T/check9.s48o9xHB`，在 `$T/ev-r9-view/native` 使用 `TMPDIR="$Q"`、`PATH="$T/bridge-pack3-node:$PATH"`、`WL_TEST_RECEIPTS_CLI="$T/localr12/bin/specrune"`、`WL_TEST_RELAY_PANEL="$PWD/.studio/panel"`、`WL_TEST_PI="$(command -v pi)"`、`WL_TEST_OPENCODE="$T/host-versions/oc267/opencode"` 和 `SPECRUNE_AUTO_UPDATE=0`。真实 Pi 1.6.0、OpenCode 2.6.7 使用隔离用户目录、本机固定回环模型和 0.18.0 组件。独立探针仅以 `go test -overlay` 挂入 Q 下的临时测试文件。

- F2 R9 verified: 已核对 Fix8 的 `handoff-fix8/{original-red,mutation}.log` 及常设容量断言。`workspace` 12 项、`paired` 9 项、`chain` 18 项及 `aliasrace` 均通过，含 63 个其他项目仍占用名额时已授权工作台换用同一目录别名、同伴关闭、继续拒绝停止前的旧序号。最后撤销后重新授权、独立目录、同订阅拼写上限、Unicode 及超额对照通过。见 `$Q/{replay9,replayprior,native,race}.log`。
- F3 R9 verified: 已核对 Fix8 的原生更正、旧实现覆盖、服务重读及缓存模式变异断言。`updated`、`overflow`、`sources`、`db`、`wspublish`、`ringpublish` 均通过，覆盖旧请求和结果更正同时追加、2500 次普通命令、未完成切换及撤回。`unchanged`、`corrected`、`phaseedit`、`peer`、`TestLegacyReportCorrectionAfterPublication`、`TestManagedTurnKeepsLegacyWindow` 和 `legacyWindow.test.mjs` 通过。两端发布前后均按修正后的记录重算，保留另一会话的有效步骤，`TestRelayFeedRunIdentity` 的普通部分轮询仍保留历史。
- F1、F4、F5、F6、F7、F8 R9 verified: `TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptBatchCurrent`、`TestStreamsRepeatBindOnlyRefreshesBinding`、`TestReceiptTaskAliasRequiresSameDirectory`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole`、`TestStreamsUnscopedResultsLeaveStageIntact` 通过。核对独立绑定、窗口裁剪、重复绑定、目录身份、评审角色及迟到结果。
- F9、F11、F12、F13、F14、F17 R9 verified: `TestLiveSelection*`、`TestRingHistory*`、`TestLegacyWorkspaceSameSecondReplacement`、`TestRegisteredRingLegacy*`、`TestLegacyTemporaryRechecksEverySource`、`TestReceiptRingReleasesTemporaryProjects` 和 `TestReceiptRingHistoryLifetime` 通过。复核空闲历史、独立活动、登记范围、临时预览贡献者、任务重建和最后撤权。
- F10、F15 R9 verified: `receiptRoles.test.mjs`、`receiptWindow.test.mjs`、`TestReceiptVisitsThroughWorkflowHost`、`TestRelayVisitsExplainReceiptOnlyClients`、`TestReceiptVisitHasHostButNoConversation` 通过，覆盖同毫秒冲突、独立评审凭证、旧版有序回修、宿主说明和不提供原始对话的限制。

### F16 · blocker · native/internal/evidence/relay_target.go:27–35 与 native/internal/evidence/scope.go:81,92–113,126–158

Evidence: 验收 2、4 和 `req:backend/desktop-sessions#receipt-source`、`#readonly-receipts`。已核对 Fix8 的 `fix8-f16/{alias-red,foreign-full-red,repobinding-full-red,mutation}.log`。第八轮任务链接普通和 JSON 输出的移除、改指、同目标重建、`repobinding`、`foreign` 以及裸名、日期、唯一后缀、嵌套项目、未激活结果等对照均通过。项目链接指向本项目并参与一次真实换绑时，事后删除该链接会把另一个任务的步骤计入当前任务。

1. 在项目根创建指向本项目的链接 `here`。真实客户端依次启动 demo、执行 2.1、运行 `specrune task start .specrune/tasks/other --repo ./here --json`、执行 2.3、直接再次启动 other、启动 demo、执行 2.2。运行 2.3 前暂停并核对磁盘上的 `current_task` 确为 `.specrune/tasks/other`。客户端退出后，最终 demo 指针在各次读取间字节一致，原生记录未改。
2. 两端原本的 demo 步骤均为 [1.4 2.1 1.4 2.2]。仅删除 `here` 或重建为同一目标，已有及新建 Feed 均变为 [1.4 2.1 2.3 1.4 2.2]。两端各 3 次均复现。通过同一工作流服务调用 `run/list` 和 `run/load`，demo 的 `state.log` 中 start 流水从 [1.4 2.1 2.2] 变为 [1.4 2.1 2.3 2.2]。将第二次启动 other 改为启动第三个任务，删除、改指独立子项目、重建同目标也均复现。改用 `--repo .` 的各组对照保持原序列。
3. 复现 `go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/published.json" -run '^TestR9PublishedBoundary$' ./internal/webstudio`。见 `$Q/published.go:29–53,76–103,122–149` 和 `published.log`。将覆盖文件和测试名分别换为 `boundary.json` 与 `TestR9RevokedProjectBoundary`、`three.json` 与 `TestR9ThreeTasks`，见 `boundary.go:27–51,76–96`、`three.go:35–59,96–111` 和 `{boundary,boundary-repeat,three}.log`。主会话另用普通文本、链式项目链接复现，见 `$T/independent9/ev-r9-view.boundary.rYoGXU.log`。

- R9 reopened: `relayProjectEvents` 在项目路径已无法核实或链接时间晚于原命令时直接跳过整个事件，连同日志中可见的换绑分界一并丢弃。`closedInterval` 随后以更晚的显式切换作为 demo 前一段的终点，将两次切换之间不带任务名的 2.3 归给 demo。应区分能确认属于其他项目的命令与历史项目身份已无法核实的潜在切换。后者不能证明新绑定，也不能让先前任务的归属跨过这条命令延伸。保留已有确证步骤和独立项目对照。

### Round 9 — 2026-12-27

Diff: `ev-r9-view` 相对 `ev-r9-base`，按 `ev-r9.paths` 的 123 个文件核验。差异 678771 字节，17094 行，SHA-256 为 `448839e39c92f96056773f130a2e3736cae33213d7db006c4804a42fed3ce3bf`。复核前后按 `python3 freeze.py ev-r9` 重建一致，`ev-r9.sha256` 的 123 项均通过。
Reviewer: specrune-check (check_evidence_nine)
Candidate: red
New: none
Reopened: F16
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F14, F15, F17
Checks: 对照任务原件、check.jsonl 全部引用、两仓桥接契约、候选规格和上游 v1 文档及样例。独立运行七包 `go test -p 1 -count=1 -v -tags=upstream` 顶层 470 项通过，12 项因卷或安装配置跳过，逐项核对主会话 `ev-r9-{case,extra,dsh,four}.log` 的通过结果。旧临时 DSH 客户端缺文件，主会话从同版安装恢复，另核 `independent9/dsh-restored.log` 的 5 次定向通过记录。五包定向竞态 125 项通过，大小写敏感卷 1 项跳过。七包 go vet、gofmt、投影生成一致性、根项目与桌面服务类型检查、Biome、Prettier、194 项 Node 和 13 项 Vitest 通过。`replay9.sh` 分两批 18、24 组及 `replay6.sh` 13 组均通过，日志在 `$Q/{replay9,replayprior,replay6}.log`。独立运行 `TestExternalClientsConcurrent`、`TestExternalClientsFromShell` 通过。另核主会话跨平台编译、多端接力、大窗口、损坏尾部和服务空闲开销记录。v1 使用可信未发布 CLI、上游脱敏样例及合成信号，未做后续任务的双插件实包联调。本轮仓内仅追加本账本。
Promote: 活动发现、绑定归属与执行事实分别核验 → `req:backend/desktop-sessions#receipt-source`。候选规则与 `#readonly-receipts`、`#preview-authority` 兼容，F16 仍有实现偏差。

Verdict: red

主会话复核第九轮的全部 123 项文件摘要与基线，确认 16 项已核验，仅 F16 仍阻塞。67 组既有回归最终均通过。两端真实客户端在切换后删除项目链接时，旧版记录中 other 的 2.3 被错误归入 demo。直接核对工作台启动流水也有同一错误。主会话重跑 `revoked three boundary published known` 共 32 个子用例，其中 12 个复现同一问题，20 个对照通过。见本机 `tests/runs/12-26-app-host-evidence-r9/` 的 `README.md`、`counterexamples.txt` 和 `replay.py`。用户本次授权的第 7 至第 9 轮已用完。未写回本子任务的产品代码，未启动后续联调。

### 第九轮后的方案调整

2026-12-27。用户确认自动跟随改用核心回执，旧版证据不足时回到静态图，保持独立手动接力。按工作流 2.4 重新设计来源选择，详见 [receipt-priority.md](research/receipt-priority.md)。用户明确追加最多三轮独立复审，第十至第十二轮，通过后立即继续联调。F16 保持阻塞，仍须修复并用原反例、静态浏览和手动接力的对照证明。前九轮及其证据保留。

### F16 · 原生来源只提供独立的项目发现依据

- Fix9 fixed: 隔离候选 `$T/ev-fix9-view/native/internal/evidence` 的 `activity.go:16–24,39–96` 与 `relay_activity.go:14–27,106–130` 保留 Pi、OpenCode 本机活动的私有来源标记，只供临时根发现。撤下工作台专用原生扫描、精确时间归属和旧命令的项目别名、任务及结果推断。人工接力仍走基线读取器，原有 21 份测试文件与 `$T/ev-r9-base` 逐字相同。v1 保留 `workflow_identity.go:13–39` 的物理目录和会话标识。是否自动选图与载入历史由跟随和视图层另验，待独立复审。
  Proof: mutation。取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`D=$T/pivot9/native-scope`，在 `$T/ev-fix9-view/native` 以隔离宿主目录运行 `go test -p 1 -count=1 -tags=upstream -overlay="$D/$variant.json" -v -run '^Test(NativeRelayDiscovery|PiDiscoveryRechecksActivity)$' ./internal/evidence`。依次取 `variant=missing-marker`、`forged-marker`、`mtime-only`，`relay_activity_test.go:20,43` 检出独立来源丢失，`:25` 检出按宿主名让回执自行引入项目，`:59` 检出 Pi 中止后等长更正并恢复修改时间仍保留旧活动。撤掉覆盖后两项各 100 次通过。见 D 中对应日志、`repeat.log` 和 `evidence.sha256`。
  在同目录运行 `go test -p 1 -count=1 -tags=upstream -v ./internal/evidence` 及加 `-race` 的同一命令，顶层各 63 项通过，无跳过。go vet、gofmt 通过，Linux 和 Windows amd64 测试程序交叉编译通过。用 `-overlay="$D/idle.json" -run '^$' -bench '^BenchmarkFix9IdleDiscovery$' -benchtime=250ms -count=3` 量预热后的空闲发现，macOS arm64 空目录每次 0.083–0.091 毫秒，128 份近期已结束的合成 Pi 日志每次 0.392–0.404 毫秒，均无活动。未启动真实客户端。见 `evidence.log`、`race.log` 和 `idle.log`。

### F16 · 自动跟随与手动接力分开读取

- Fix9 fixed: 隔离候选 `$T/ev-fix9-view/native/internal/follow` 的 `workspace.go:20–48,75–99,165–184` 将观察源与人工接力分开。自动列表、绑定和快照仅允许 Codex 与 DSH 走原指针。Pi、OpenCode 经 `receipt_source.go:181–248,285–316` 核对 v1 窗口和当前绑定，自动选图要求有效活动。`upstream.go:201–219` 与 `receipt_feed.go:216–272` 跳过对应原生日志，发布前复核原运行。移除按旧命令推断工作区历史的分支。无读取器、空窗口、无效或丢失回执均保留已授权的静态任务。`binding.go:23–39` 保留独立的人工候选，手动历史读取无法激活临时预览。待独立复审。
  Proof: red-first。取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`D=$T/pivot9/follow`，设置 `export TMPDIR="$D" PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI=/private/tmp/wl-cli-inspect.wSzzA9Ut/integrated`。在 `$T/ev-r9-view/native` 运行 `go test -p 1 -count=1 -tags=upstream -v -overlay="$D/red.json" -run '^TestObserved(FeedNeedsReceipts|ProjectLinkHistory|ReceiptReturnsToTask)$' ./internal/follow`，只挂入新增测试。`receipt_boundary_integration_test.go:78,92` 在无读取器或无回执时仍收到 Pi 和两种 OpenCode 存储各一份原生报告。合成 Pi 历史在 `:186` 给 alpha 的步骤为 `[1.4 2.1 1.4 2.2]`，删除及同目标重建项目链接后，已有和新建读取器均在 `:190,194` 返回 `[1.4 2.1 2.3 1.4 2.2]`，混入 beta 的 2.3。见 `$D/red-final.log`。
  在 `$T/ev-fix9-view/native` 去掉覆盖重跑三项均通过。上述各阶段均无原生报告。`:104–115,199–238` 核对双宿主有效 v1 的 2.1 不混入原生 2.3，丢失来源撤回，复用服务执行 alpha → beta → 重复绑定 beta → alpha 只见当前运行。三项连同 `TestRelayCandidatesDoNotGrantAutomaticFollow`、与基线逐字相同的 `relay_integration_test.go:17–65` 短轮询对照各通过 10 次。`go test -p 1 -count=1 -tags=upstream -v ./internal/follow` 和增加 `-race` 的同一命令顶层各 48 项通过，无跳过。默认标签、go vet、gofmt 和 Linux、Windows amd64 交叉编译通过。见 D 内 `green-final.log`、`repeat.log`、`final.log`、`race.log` 和 `follow.sha256`。CLI 用本地集成构建，宿主通知用合成事件，未做双插件实包联调。

### F16 · 工作台、浮窗和星环的自动展示与手动接力

- Fix9 fixed: 隔离候选 `$T/ev-fix9-view/native/internal` 的 `webstudio/service.go:66`、`receipt_source.go:48`、`launcher_watch_read.go:43,88` 与 `ring/catalog.go:164,250`、`service.go:66,151,203`、`snapshot.go:77,127` 统一使用观察源。旧 CLI、读取器缺失或无有效回执时，Pi 和 OpenCode 保留授权内静态图。移除旧窗口标记与原生补录。`webstudio/receipt_discovery.go:20–30,72–92`、`launcher_activity.go:77–110` 只用独立原生活动找项目，Pi 和 OpenCode 的自动跟随由核心活动回执选定。保留 Codex、DSH 和主动发起的人工接力。待独立复审。
  Proof: red-first。取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`D=$T/pivot9/view-probe`、`V=$T/ev-fix9-view/native`，设置 `export TMPDIR="$D" PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI=/private/tmp/wl-cli-inspect.wSzzA9Ut/integrated WL_TEST_RELAY_PANEL="$V/.studio/panel" WL_TEST_PI="$(command -v pi)" WL_TEST_OPENCODE="$T/host-versions/oc267/opencode" SPECRUNE_AUTO_UPDATE=0`。在 `$T/ev-r9-view/native` 运行 `go test -p 1 -count=1 -tags=upstream -v -overlay="$D/published.json" -run '^TestR9PublishedBoundary$' ./internal/webstudio`，原第九轮探针两端经链接均失败，直接路径对照均通过。删除或同目标重建链接后，demo 发布的 start 从 `[1.4 2.1 2.2]` 变为 `[1.4 2.1 2.3 2.2]`。改用 `-overlay="$D/static.json" -run '^TestLegacyTaskSwitchRemainsStatic$'` 只挂入新增测试，旧候选 8 项全失败。见 `published-red.log`、`static-final-red.log`。
  在 `$V` 运行 `go test -p 1 -count=1 -tags=upstream -v ./internal/webstudio ./internal/ring`，上述 8 项全通过。`webstudio/receipt_legacy_integration_test.go:151–208` 用隔离目录和回环模型驱动真实 Pi 与 OpenCode，读取 2.3 前查验 other 的实际指针，读取后查验工具返回的指南，覆盖重复绑定、第三任务、直接路径及独立子项目。`:226–262` 查验链接原样、删除、改指及重建时 demo 最终指针逐字不变。`:41–145` 同时断言新旧工作台无原生报告，浮窗无任务，工作流实例为空且只读图仍含 2.3 定义，星环保留步骤且无活动或访问。`receipt_activity_test.go:53` 验证原生 Pi 仅发现项目，只有有效回执能选中 OpenCode。`ring/registered_test.go:50–90` 验证授权历史记录与宿主筛选保留，撤权后无法访问。
  同次 `webstudio/relay_clients_integration_test.go:114–223`、`relay_external_integration_test.go:223–297`、`relay_concurrent_integration_test.go:21–112` 通过，核对四次审批、三次交接、星环显示、手动选择并沿用原会话和历史、每次只发一条消息及两种客户端退出顺序。两包顶层共 260 项通过，11 项及另 15 个子项因未配可选 SpecRune、DSH 或 Codex 环境而跳过。另对活动、回执发布与失效、历史等 10 项运行 `-race` 通过。`go vet -p 1 -tags=upstream ./internal/webstudio ./internal/ring` 和 gofmt 检查通过。见 D 内 `native-final.log`、`race-final.log`、`vet-final.log` 和 `view.sha256`。此处验证旧版双端与人工接力，新版真实回执联调由主会话另记。

### F16 · 修复汇总与第十轮候选

- Fix9 fixed 补充。自动观察已移除 `AllowsLegacy` 和 `legacyWindow`。丢失信号时应答中无可发布事件，已核实观察仍保留序号保护，见 `native/internal/receipts/reader_epoch_test.go:15–70`、`reader_alias_test.go:56–76` 和 `subscriptions_test.go:65–91`。上文 `receipt_feed.go` 复核部分准确范围为 216–267。既有历史标签仅供筛选查阅，未作为实时步骤。行为边界以用户确认的 `research/receipt-priority.md` 为准。
  Proof: red-first。沿用上两节中 F16 的同一批红灯和对照。第九轮真实客户端重放的工作台记录见 `$T/pivot9/view-probe/published-red.log:6,26`。常设测试见 `native/internal/webstudio/receipt_legacy_integration_test.go:117–258`。在同一组 32 个外置子用例中保留原命令、独立指针核实和变动，适配无回执时的静态预期。用 `TMPDIR="$T/physical-tmp" bash "$T/p10-static.sh" ev-fix9-view 1 revoked three boundary known published` 全通过，见 `$T/pivot9/static10.log`。新版真实 CLI 配合合成宿主通知及工作流服务，在 `bash "$T/pilot10.sh" ev-fix9-view` 的两端四种信号、各 6 个检查点全通过。实测限制见 verification.md。
- 第十轮冻结差异 `ev-r10.diff` 的 SHA-256 为 `a164c5e8e3485294c049c9cb1abaf9c5a8ecf0d091aab87184bd74cc0ff2d470`。与上述测试的暂存源码一致。第九轮结论仍有 F16 待核验，其余 16 项已核验，最终状态由独立检查员确认。

### 第 10 轮核验记录

本轮取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`Q=$T/check10.qx1TjZQP`。在 `$T/ev-r10-view/native` 设置 `TMPDIR="$Q"`、`PATH="$T/bridge-pack3-node:$PATH"`、`WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune"`、`WL_TEST_RELAY_PANEL="$PWD/.studio/panel"`、`WL_TEST_PI="$(command -v pi)"`、`WL_TEST_OPENCODE="$T/host-versions/oc267/opencode"` 和 `SPECRUNE_AUTO_UPDATE=0`。本轮依据用户确认的 `research/receipt-priority.md`，Pi 和 OpenCode 在缺少核心回执时只应显示授权内静态图。独立实验使用隔离目录和临时 Go 覆盖文件。

- F16 R10 verified: 已复核 Fix9 的 `$T/pivot9/native-scope/{missing-marker,forged-marker,mtime-only}.log`、`follow/red-final.log` 及 `view-probe/{published-red,static-final-red}.log`。`follow/workspace.go:31–35,75–88`、`receipt_source.go:181–248,285–316` 和 `receipt_feed.go:216–267` 将自动观察与人工接力分开。复跑 `bash "$T/p10-static.sh" ev-r10-view 1 revoked three boundary known published` 的 32 个子用例及常设 `TestLegacyTaskSwitchRemainsStatic` 的 8 项均通过。隔离的真实 Pi 1.6.0、OpenCode 2.6.7 和 0.18.0 组件使用固定回环模型，核对执行 2.3 前的 other 指针，删除、改指或重建项目链接后均无自动实例和步骤，授权内静态图保留。见 `$Q/{static,native}.log`。
- F16 R10 verified 补充。通过 `go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/real-switch.json" -run '^TestR10RealCLICrossBinding$' ./internal/follow`，两端各四组信号、各六个检查点，新建及已有观察者均未串任务。`TestObservedFeedNeedsReceipts`、`TestObservedProjectLinkHistory`、`TestObservedReceiptReturnsToTask`、`TestRelayCandidatesDoNotGrantAutomaticFollow`、`TestInstalledRelayFromStudio`、`TestExternalClientsConcurrent` 和 `TestExternalClientsFromShell` 均通过。人工候选未授予自动跟随权限。见 `$Q/{real-switch,native}.log`。
- F1、F4、F5、F6、F7、F8、F10 R10 verified: `TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptBatchCurrent`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole`、`TestStreamsUnscopedResultsLeaveStageIntact`、`receiptRoles.test.mjs`、`receiptWindow.test.mjs`、`TestReceiptVisitsThroughWorkflowHost` 通过。复核未确认指针、重复绑定、目录别名、窗口裁剪、同毫秒顺序、角色及迟到结果。
- F9、F11、F12、F13、F14、F15、F17 R10 verified: `TestLiveSelection*`、`TestRingHistory*`、`TestRegisteredRingWithoutReceipts`、`TestReceiptHistoryReplacedDirectory`、`TestReceiptsRejectUnverifiedSources`、`TestReceiptsSameTaskKeepsPerClientResults`、`TestReceiptTemporaryScopeRequiresIndependentActivity`、`TestReceiptRingReleasesTemporaryProjects`、`TestReceiptRingHistoryLifetime`、`TestReceiptVisitHasHostButNoConversation`、`TestRelayVisitsExplainReceiptOnlyClients` 通过。复核历史筛选、临时根的独立来源和撤权、重建、逐客户端结果及对话限制。旧版自动推断步骤的断言由新验收替代。

### F2 · blocker · native/internal/receipts/reader.go:248–278、transport.go:78–82、window.go:203–217

Evidence: 验收 3、4 以及上游 v1 同代重叠序号冲突的约束。原信号缺失和订阅交接回归通过，含 `bash "$T/p10-replay9.sh" ev-r10-view 1 handoff realhandoff orders owners quota accent accentquota paired workspace chain aliasrace` 的 11 组，见 `$Q/replay9.log`。在连续两次读取之间替换同代序号时，已有读取器仍交付已被停止或失败取代的成功步骤。

1. 用本地 v1 CLI 在隔离项目依次写入序号 1 的绑定、2 的活动、3 的 2.1 开始，保留此时信号文件的原始字节。写入序号 4 的成功，核对工作流服务已显示 2.1。两次轮询之间原子恢复序号 3 的原始文件，再由 CLI 写入序号 4 的停止、失败或失败后再写序号 5 的活动。保持同代及同一指针，不改写单条事件，不还原文件修改时间。
2. Pi 和 OpenCode 的新建读取器读到停止或失败，`run/list` 均为零。已有读取器却仍将序号 4 视为成功，`ReceiptsCurrent` 返回 true，`run/list` 仍有一个实例，`run/load` 返回 `[2.1]`。追加序号 5 仍然如此。六项均复现。按正常顺序追加序号 5 停止、完全不变共四项对照均通过。
3. 复现 `go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/published.json" -run '^TestR10Published(Conflict|Tail)$' ./internal/follow`。见 `$Q/published.go:555–649` 和 `published.log:7–21,27–41`。独立覆盖 `conflict.json` 的 `TestR10Conflict` 另运行三次结果一致，见 `$Q/{conflict,confirm}.log`。

- R10 reopened: 文件已变更，增量读取仍从 `after=4` 开始。上游 `core/internal/specrune/workflow_store.go:193–197` 不返回此序号，合并时复用原序号 4，未比较它与当前可见窗口中的同序事实。重新发布已有成功前需核实仍在窗口中的重叠记录，拒绝同代冲突。保留正常增量和订阅交接的行为。

### F3 · blocker · native/internal/receipts/reader_signal.go:24–26,92–100 与 reader.go:207–214

Evidence: 验收 4、6、`research/receipt-priority.md` 及 `req:backend/desktop-sessions#readonly-receipts`。`TestStudioReceiptPublication`、`TestStudioReceiptRealLateStop` 的正常停止与发布复核通过。另对真实 CLI 产生的成功回执做受控损坏，原位将 `workflow-v1.json` 末字节改成 `!`，用 `os.Chtimes` 恢复原修改时间。这是损坏尾部实验，未声称正常 CLI 会这样写文件。

1. 两端的文件身份、长度和修改时间均与原文件一致。新读取器报无法核实工作流回执，零实例。已有读取器返回原序号 4 且无错误，`ReceiptsCurrent` 返回 true，`run/list` 仍有一个实例，`run/load` 仍有 `[2.1]`。两端均复现。文件未动、原位损坏且修改时间改变、原子替换损坏文件并恢复修改时间共六项对照均通过。
2. 复现命令同上，见 `$Q/published.go:749–805` 和 `published.log:59–63,71–75`。独立覆盖 `tail.json` 的 `TestR10DamagedTail` 另运行三次结果一致，见 `$Q/{tail,tail-confirm}.log`。

- R10 reopened: `sameFile` 仅凭上述三项相同即复用此前成功结果，跳过对已损坏来源的核实，与 F2 的增量重叠缺口不同。需在等长原位修改且保留修改时间时识别来源变化，撤回无法核实的投影，同时保留空闲读取的开销约束。

### Round 10 — 2026-12-27

Diff: `ev-r10-view` 相对 `ev-r10-base`，按 `ev-r10.paths` 核验 99 个文件。差异 546639 字节，13573 行，SHA-256 为 `a164c5e8e3485294c049c9cb1abaf9c5a8ecf0d091aab87184bd74cc0ff2d470`。复核前后 `python3 freeze.py ev-r10` 一致，`ev-r10.sha256` 全部通过。
Reviewer: specrune-check (check_evidence_revised)
Candidate: red
New: none
Reopened: F2, F3
Verified: F1, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F14, F15, F16, F17
Checks: 已对照任务原件、check.jsonl 全部引用、两仓桥接契约、候选规格和上游 `bd46f38ca9314e59270f06252b67c128f7c17ad7` 文档与样例，重放 Pi 14 份及 OpenCode 12 份快照。独立运行 `go test -p 1 -count=1 -v -tags=upstream` 覆盖 evidence、receipts、follow、upstream、ring、projects、webstudio、projection 八包，顶层 446 项通过，12 项因本机配置跳过，逐项对照主会话 `ev-r10-{case,dsh,extra,four}.log` 的通过记录。五包定向竞态 95 项通过，大小写敏感卷 1 项跳过。八包 go vet、gofmt、投影一致性、根项目和桌面服务类型检查、Biome、Prettier、13 项 Vitest 和 188 项 Node 测试通过。核对主会话大窗口、空闲、混合及四客户端回归。独立工作流发布探针 18 项中 8 项失败、10 项对照通过。v1 使用本地未发布 CLI 和合成宿主通知，新版双插件实包联调属于后续任务。本轮仓内仅追加本账本。
Promote: 活动发现、绑定归属与执行事实分别核验 → `req:backend/desktop-sessions#receipt-source`。候选规则与 `#readonly-receipts`、`#preview-authority` 兼容，F2、F3 仍有实现偏差。

Verdict: red

第十轮核实 15 项，F16 已通过。主会话重验 99 项文件与基线，无额外改动。44 组回归通过。独立复审报告的 F2 及 F3 均可稳定复现。主会话另用同一文件原位恢复、更早序号出现冲突、追加多个活动及原样恢复作对照。合计 28 个场景，16 个失败，12 个对照通过。已保存至 `tests/runs/12-26-app-host-evidence-r10/` 的 `restore` 组。按用户授权继续修复，剩余独立复审预算两轮。未写回本子任务的产品差异。

### F2 · 同代可见回执的完整核验

- Fix10 fixed: 在隔离副本 `$T/ev-fix10-view/native/internal/receipts`，`reader.go:248–283` 按当前代次和 `first - 1` 请求仍然可见的全部重叠序号。`window.go:191–207,211–247` 在合并前核对返回范围和连续顺序，不能用本地记录填补这次应核实的部分。缺口可再取一次快照。完整响应中同序事实冲突时立即撤回，保留原水位和已退出代次。正常裁剪遵循 CLI 返回的 `reset`，原样恢复后可以继续读取。待复审。
  Proof: red-first。取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`X=$T/reader-fix10.GPu2RZ2x`，设置 `export TMPDIR="$X" PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune" SPECRUNE_AUTO_UPDATE=0`。在 `$T/ev-r10-view/native` 执行 `go test -p 1 -tags=upstream -count=1 -v -overlay="$X/red.json" -run '^Test(Reader(CachesBySignalAndSerializes|RejectsPartialOverlap|DetectsPreservedModTime)|WorkflowReadCLI)$' ./internal/receipts`，只挂入两份新测试。真实 CLI 在序号 257 用停止替换心跳后又追加 34 条活动。`native/internal/receipts/transport_test.go:208` 预期拒绝，实际得到 `seq=291 events=256 err=<nil>`。`reader_test.go:100,156` 复现跳过重叠、缺项、重复、乱序和空增量仍交付旧事件。改在 `$T/ev-fix10-view/native` 去掉覆盖后通过，含 `transport_test.go:176–195,210–215` 以原序号取得 34 条真实增量，对照裁剪后完整窗口并检查恢复。见 `$X/{red,green,full}.log`。
  补测 `go test -p 1 -tags=upstream -count=1 -v -overlay="$X/new-paths.json" -run '^Test(EveryPosition|PreservedTimePaths)$' ./internal/receipts`，逐项替换 145 至 400 中的一个序号，合并均拒绝。相同窗口的读取器游标为 144，最早一条冲突仍拒绝。直接调用真实 CLI 核对 `after=0` 及裁剪场景，见 `$X/{cli-cursor,new-paths}.log`。

### F3 · 保留修改时间的文件更正与损坏

- Fix10 fixed: `native/internal/evidence/workflow_identity.go:35–42` 复用三平台已有的文件变更时间。`receipts/reader_signal.go:15–28,94–104` 在关闭普通文件句柄前取值，无法取值时停止使用该来源。读取命中、错误退避、CLI 前后核查和确认会话均复用同一比较，见 `reader.go:208–215,264–270`、`current.go:84–91`。仍只查看文件元数据。待复审。
  Proof: red-first。沿用 F2 的两组重跑命令。`native/internal/receipts/reader_test.go:195` 的 `TestReaderDetectsPreservedModTime` 原位等长损坏并恢复修改时间后，旧版返回 `seq=5 err=<nil> calls=1`，预期返回空窗口和 `ErrInvalid`。修后对损坏、恢复各只重查一次，连续轮询不再启动 CLI。另在原候选以 `-overlay="$X/old-paths.json"` 运行上项补测，`$X/paths.go:39,59` 显示 CLI 返回前损坏仍交付序号 5，确认前损坏仍调用解析器。修后两种情形均拒绝。见 `$X/{red,green,old-paths,new-paths}.log`。
  在修复副本执行 `python3 "$T/qa10-checked/replay.py" "$T/ev-fix10-view/native" restore`，真实本地 CLI 配合模拟 Pi 与 OpenCode 通知，28 组发布、损坏及原样恢复场景全过。文件未变时以 256 条夹具连续读取 500 次，三次均无新增 CLI 启动，修前与修后每次读取均值的中位数分别为 0.338 和 0.389 毫秒。见 `$X/{restore,old-idle,new-idle}.log`。
  两项共用检查在 `$T/ev-fix10-view/native` 执行。`go test -p 1 -count=1 -tags=upstream -v ./internal/receipts ./internal/evidence` 顶层 113 项通过。加 `-race -run '^Test(Reader|ConfirmSessions|Subscription|WorkflowReadCLI|ReceiptWindow|FullWindow|Pi.*Activity)'` 的定向竞态 35 项通过。两次均因本机卷不区分大小写跳过 `TestReaderDistinctCaseWorktrees`。两包 `go vet -p 1 -tags=upstream` 和六个改动文件的 `gofmt -l` 无输出。见 `$X/{full,race,vet,gofmt}.log`。本次仅在 macOS 实跑。

第十一轮交接。沿用用户授权的第 10 至 12 轮预算，本轮为第二次独立复审。冻结、基线和同代替换、保留时间的原位更改、完整裁剪窗口及耗时对照详见 verification.md 的「第十一轮候选」。核验对象为 `ev-r11.diff`，SHA-256 为 `0c98d8f6467162bd6c4bb5af3feec7468bc9d757ca9bfbc7444d4b0d20fe1973`。待复核 F2、F3。继续沿用第十轮的产品边界和已验证项。

### 第 11 轮核验记录

取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`Q=$T/check11.BJ7Ng0Z3`。本轮在 `$T/ev-r11-view/native` 设置 `TMPDIR="$Q"`、`PATH="$T/bridge-pack3-node:$PATH"`、`WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune"`、`WL_TEST_RELAY_PANEL="$PWD/.studio/panel"`、`WL_TEST_PI="$(command -v pi)"`、`WL_TEST_OPENCODE="$T/host-versions/oc267/opencode"` 及 `SPECRUNE_AUTO_UPDATE=0`。独立复现实验只在临时目录进行。先复查 Fix10 的两项 Proof，再检查其余差异。

- F2 R11 verified: 复核 `$T/reader-fix10.GPu2RZ2x/red.log` 中 `reader_test.go:100,156` 的残缺、重复、乱序应答和 `transport_test.go:208` 的同代冲突。候选 `native/internal/receipts/reader.go:248–283` 从可见首序号之前请求，`window.go:191–249` 先核验覆盖范围、连续性，再逐项比较。独立运行 `TestReaderRejectsPartialOverlap`、`TestWorkflowReadCLI`、`TestEveryPosition`，序号 145 至 400 逐一替换均拒绝，正常增量、裁剪及一致恢复通过。见 `$Q/{fixed,fixes-probe}.log`。
- F3 R11 verified: 复核上述 `red.log` 中 `reader_test.go:195` 和 `old-paths.log` 的 `paths.go:39,59`。候选 `native/internal/evidence/workflow_identity.go:35–42`、`receipts/reader_signal.go:15–28,94–104` 在关闭句柄前取得文件变更时间。`TestReaderDetectsPreservedModTime`、`TestPreservedTimePaths`、`TestStudioReceiptPublication`、`TestStudioReceiptRealLateStop` 均通过。原位等长损坏且恢复修改时间时，读取和确认均拒绝。运行 `python3 "$T/qa10-checked/replay.py" "$PWD" restore`，两端共 28 项通过，含同序改为停止或失败、追加活动、原样恢复及正常停止。见 `$Q/{fixed,fixes-probe,packages,restore}.log`。
- F1、F4、F5、F6、F7、F8、F10 R11 verified: `TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole`、`TestStreamsUnscopedResultsLeaveStageIntact` 及 `receiptRoles.test.mjs`、`receiptWindow.test.mjs` 通过。核对未确认指针、保留有效绑定的重复启动、别名、裁剪、角色、迟到结果和轮次。
- F9、F11、F12、F13、F14、F15、F17 R11 verified: `TestLiveSelection*`、`TestRingHistory*`、`TestReceiptsSameTaskKeepsPerClientResults`、`TestReceiptTemporaryScopeRequiresIndependentActivity`、`TestReceiptRingHistoryLifetime`、`TestReceiptVisitHasHostButNoConversation` 和 `TestRelayVisitsExplainReceiptOnlyClients` 通过。核对来源交接、临时根权限、独立历史、同名重建、逐客户端结果和对话限制。
- F16 R11 verified: 按 `research/receipt-priority.md`，独立运行 `python3 "$T/qa10-checked/replay.py" "$PWD" v1 lifetime capacity legacy` 的 17 组均通过。含两端四种信号各六个检查点、11 组授权交接与容量检查及旧版 32 项。常设 `TestLegacyTaskSwitchRemainsStatic`、`TestInstalledRelayFromStudio`、`TestExternalClientsConcurrent`、`TestExternalClientsFromShell` 均通过。0.18.0 与隔离的真实 Pi、OpenCode 和回环模型保持无回执时静态，人工接力另行核实。见 `$Q/{packages,replay,ui2}.log`。

### F18 · blocker · native/internal/follow/receipt_source.go:285–315、receipt_feed.go:95–104,146–157

Evidence: 验收 2、4、`research/receipt-priority.md` 第一项和 `req:backend/desktop-sessions#receipt-source` 要求当前绑定及同一运行的心跳。恢复原始旧指针后，已有观察者已识别到绑定变化，却又将未变窗口中的另一次运行交给新来源。

1. 在同一隔离会话启动 A1 并完成 2.1。暂存原始指针文件，再切到 B 完成 2.3，回到同代 A2 完成 1.1。每次都从工作流服务读取并核实进度。用 `os.Rename` 原样放回 A1 的指针，核实文件身份和修改时间均未改，CLI 仍确认当前任务为 A。A1 与 A2 的 `workflow_binding_id` 不同，公开窗口逐条未变，仍有序号 1、6、11 的 A1、B、A2 三次 bind。A1 与 A2 的运行号不同，恢复的指针早于中间 B 的绑定。
2. 两端已有观察者对 A2 旧批次的 `ReceiptsCurrent` 均返回 false，但随后的 `LiveBindings` 和 `run/list` 各有一项，`run/load` 仍为 A2 的 `[1.1]`。新建观察者也返回一项活动及同一步骤。下一次单独发出 active 时，核心另开运行，此时没有旧实例，随后新增执行只返回 `[1.3]`。保持 A2 未动、移走再原样放回 A2、同一绑定重复 start 共六项对照均通过，均维持原运行的 `[1.1]`。
3. 复现 `go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/pulse.json" -run '^TestR11BindingFreshPulse$' ./internal/follow`。见 `$Q/pulse.go:184–285`、`pulse.log:9–19,41–51`。用 `-overlay="$Q/visible.json" -run '^TestR11VisibleProof$/^(pi|opencode)$/^restored$'` 追加公开窗口核对，见 `visible.log:6–16,21–31`。

- R11 open: `matchPointer` 对绑定号只检查格式，时间检查只能识别过新的指针。新来源标识包含已更换的绑定号，却依然接收原运行的步骤。有证据表明绑定已更换且这一运行的归属无法确认时，应撤下自动选择和旧步骤，保留授权内静态图，允许其后新运行的心跳恢复跟随。此项仅针对有上述矛盾证据的情况。上游 `workflow_store.go:26` 的映射不随公开窗口交付，`workflow_receipts.go:247–282` 独立生成运行号。无需比较运行号与绑定号是否相等、读取私有映射、由桌面写回会话指针或推断协议中不可观察的中间过程。

### F19 · blocker · native/internal/receipts/reader_signal.go:15–27,70–104、reader.go:207–214

Evidence: 验收 2、4 及 v1「快照和增量」要求同时核对仓库和工作树。关联工作树本身未动，主工作树已丢失或更换时，已有读取器仍把原仓库的缓存当作当前可用回执。

1. 在临时目录建立真实 Git 主工作树及关联工作树，使用本地 v1 CLI 建立会话，核对窗口的 `repo` 与 `worktree` 不同，服务交付 2.1。保持会话指针和回执不动，分别移走关联工作树的 `.git` 文件、移走主工作树、在原主工作树路径换入另一仓库。后两种情形连关联工作树的 `.git` 文件也未改变。
2. Pi、OpenCode 共六项均复现。新读取器经 CLI 返回无法核实、零绑定和零实例。已有读取器仍返回序号 5 且无错，`ReceiptsCurrent=true`，`LiveBindings`、`run/list` 各一项，`run/load=[2.1]`。原地不动、下次读取前原样恢复 `.git` 共四项对照通过。各项放回原目录或原文件后，已有观察者与再次新建的观察者均可读取原 2.1。
3. 复现 `go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/linked.json" -run '^TestR11LinkedRepo$' ./internal/follow`。见 `$Q/linked.go:31–44,197–256`、`linked.log:8,13,18,31,36,41`。

- R11 open: 上游 `workflow_store.go:98–122` 会重新确定主工作树对应的仓库身份。已有读取器命中缓存时只比较工作树、SpecRune 目录、运行时目录和回执文件，遗漏了关联仓库的变化。在无法确认当前仓库身份时应撤下依赖该来源的活动与步骤，身份一致后可恢复。保留无变化时共用读取结果和有界扫描的约束。

### Round 11 — 2026-12-27

Diff: `ev-r11-view` 相对 `ev-r11-base`，99 个文件，552652 字节，13725 行。SHA-256 为 `0c98d8f6467162bd6c4bb5af3feec7468bc9d757ca9bfbc7444d4b0d20fe1973`。前后 `python3 freeze.py ev-r11` 一致，`ev-r11.sha256` 全部通过。
Reviewer: specrune-check (check_evidence_11)
Candidate: red
New: F18, F19
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F14, F15, F16, F17
Reopened: none
Checks: 核对任务原件、check.jsonl 全部引用、两仓桥接契约、候选规格、上游 `bd46f38ca9314e59270f06252b67c128f7c17ad7` 的文档与样例，重放 Pi 14 条及 OpenCode 12 条事件。独立运行 `go test -p 1 -count=1 -tags=upstream -v` 覆盖 evidence、receipts、follow、upstream、ring、projects、webstudio、projection 八包，顶层 448 项通过，12 项环境跳过已逐项核对主会话 `ev-r11-{case,dsh,extra,four}.log` 的通过记录。五包定向竞态 93 项通过，1 项因卷不区分大小写跳过。八包 go vet、gofmt、投影一致性、两处类型检查、Biome、Prettier、65 项 Vitest、188 项 Node 测试通过。核对主会话大窗口、空闲扫描和压力回归。独立 `pulse`、`linked` 两组共 18 项，其中 8 项失败、10 项对照通过。独立实跑平台为 macOS。v1 使用本地未发布 CLI 及合成宿主通知，新版双端插件实包联调属于后续任务。本轮仓内仅追加本账本。
Promote: 活动发现、绑定归属与执行事实分别核验 → `req:backend/desktop-sessions#receipt-source`。候选规则沿用 `#readonly-receipts` 和 `#preview-authority`，F18、F19 仍有实现偏差。

Verdict: red

第十一轮独立复审核验 F1 至 F17，新增 F18、F19。主会话再次确认 99 份文件的内容摘要、整体差异、基线和可应用性，无外部改动。46 组回归均有通过记录。另用同一真实 CLI 复现了两项阻塞，包含保留修改时间的原位变更、已裁剪的窗口和无修改的旧目录。详见 verification.md 与 tests/runs/12-26-app-host-evidence-r11/。用户追加预算仍有最后一轮。保持真实产品工作树不变，在隔离副本内进行修复。

### F19 · 缓存和会话确认同时核对仓库与工作树

- Fix11 fixed: 在隔离副本 `$T/ev-fix11-view/native/internal/receipts`，`reader_repository.go:15–78` 只从已授权工作树的普通 `.git` 文件读取至多 4096 字节的有效指向。按核心规则区分关联检出与子模块，兼容相对路径。只取主目录的物理身份与代次，不读取主仓库文件或调用 Git。`reader_signal.go:15–29,105–110` 让缓存、`current.go:45–47,71–89` 的会话确认与 CLI 调用前后共用此检查。`reader.go:73,189–216,237–246,257–289` 核对返回的 `repo` 与 `worktree`。身份丢失或变更时撤下可见回执，保留已确认的物理代次、水位和停止记录保护。相同失败仍退避，身份恢复后可立即重新核验。待复审。
  Proof: red-first。取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`X=$T/f19.uB9T4v4Z`，设置 `export TMPDIR="$X" PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune" SPECRUNE_AUTO_UPDATE=0`。先在只读 `$T/ev-r11-view/native` 执行 `go test -p 1 -count=1 -tags=upstream -v -overlay="$X/red.json" -run '^TestReaderRepository' ./internal/receipts`，只挂入新增测试。修前五组均失败，见 `$X/red.log`。用最终测试再次核对基线，`reader_repository_test.go:113,132,227,254` 原应拒绝却返回序号 5 或 22，`:161,218` 仍为损坏入口或失效会话解析程序。改在 `$T/ev-fix11-view/native` 去掉覆盖后五组通过，含保留修改时间改指、同名重建、冷热读取、主目录出现、确认及调用途中失效、恢复后拒绝旧活动。见 `$X/{red-final,green-final}.log`。
  两个副本分别执行 `python3 "$T/qa11-checked/replay.py" "$PWD" linked linkmore`。真实本地 v1 CLI 配合模拟 Pi、OpenCode 通知，修前 22 项仍返回旧 2.1、8 项对照通过。修后 30 项通过。修复副本另执行 `python3 "$T/regress11/qa/replay.py" "$PWD" transition`，16 项通过。合计 34 项身份失效均无选择和实例，12 项对照维持原进度，46 项原样恢复均可重读 2.1。见 `$X/{replay-red,replay-green,transition}.log`。
  修复副本执行 `go test -p 1 -count=1 -tags=upstream -v -run '^Test(Reader|ConfirmSessions|CurrentRequires|Subscription|WorkflowRead)' ./internal/receipts`，顶层 41 项通过，当前卷不区分大小写，跳过 `TestReaderDistinctCaseWorktrees`。换用 `-race -run '^Test(Reader(Repository|CachesBySignalAndSerializes|ScopeAndCancellation|RetainsScopeAcrossSignalLoss|RejectsRollbackAfterSignalLoss)|ConfirmSessions)'`，10 项通过。`go vet -p 1 -tags=upstream ./internal/receipts` 与四个文件的 `gofmt -l` 无输出。满窗 256 条，三组各 500 次空闲读取均无额外 CLI 启动。各组单次均值的中位数，普通工作树由 0.158 变为 0.163 毫秒，关联工作树由 0.168 变为 0.224 毫秒。见 `$X/{targeted,race,vet,gofmt,old-idle,new-idle}.log`。仅在 macOS 实跑。

### F18 · 当前绑定与同一运行的回执必须一致

- Fix11 fixed: 隔离副本 `$T/ev-fix11-view/native/internal` 中，`receipts/state.go:174–198` 仅在同一会话切到不同任务引用或代次时保留上一条可见绑定的时间。新运行不继承旧限制。`follow/receipt_source.go:61–84,249–263,301–329`、`receipt_binding.go:14–86` 和 `receipt_pending.go:77–79` 用已打开的指针与目录核对修改及变更时间。早于中间任务绑定、晚于本次核心依据、整目录移回而目录项未更新等矛盾只用于撤下来源。普通同伴写入不影响当前会话。`evidence/identity_windows.go:10–23` 统一为 Unix 纳秒。`receipts/reader.go:78`、`binding.go:29–96` 在同一观察范围内按窗口代次、会话和运行保留已见绑定号或否决序号，受可见心跳数限制。复核授权、当前窗口和文件信号，其他会话的写入不能恢复被否决的来源。最后一个授权撤回时释放。不读核心私有映射，不写指针。待复审。
  Proof: red-first。取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`X=$T/f18.q7qto94E`，设置 `export TMPDIR="$X" PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune" SPECRUNE_AUTO_UPDATE=0`，沿用本机 Go 缓存并用 `$X/home` 隔离 HOME。先在只读 `$T/ev-r11-view/native` 执行 `go test -p 1 -tags=upstream -count=1 -v -overlay="$X/red.json" -run '^TestReceiptBindingIntegrity$' ./internal/follow`。四项均在 `follow/receipt_binding_test.go:92` 得到两项任务和一份不应出现的执行记录。换用最终三份测试及相同时间夹具，以 `-overlay="$X/red-final.json" -run '^Test(ReceiptBindingIntegrity|ReceiptCLIBindingsAndUpstream)$'` 复跑，四项仍红。`receipt_integration_test.go:407,414` 另复现真实 CLI 全程只绑定一项任务、旧目录放回后沿用第二次绑定、同伴启动后仍误选。改在 `$T/ev-fix11-view/native` 去掉覆盖后全部通过。见 `$X/{red,red-final,green-final}.log`。
  两个副本的 native 目录分别运行 `python3 "$T/qa11-checked/replay.py" "$PWD" binding`。本地 v1 CLI 配合模拟 Pi、OpenCode 通知，修前 12 项失败、14 项对照通过。修后 26 项通过，含只改绑定号并保留修改时间、回到旧指针、裁剪和重复启动。另在修复副本运行 `go test -p 1 -tags=upstream -count=1 -v -overlay="$X/final-extra.json" -run '^TestR11BindingDirectory$|^TestR11(BindingFreshPulse|VisibleProof)$/^(pi|opencode)$/^restored$' ./internal/follow`，目录组合 12 项及原复审恢复探针 4 项通过。两端恢复 A1 后均无活跃项或 A2 实例，下一次心跳进入空的新运行。原样移回 A2 文件或目录也可能刷新变更时间，此时先静态，下一次同运行心跳恢复原进度。见 `$X/{red-real,final-real,final-extra}.log`。
  `receipts/binding_test.go:101` 在读取与确认之间替换回执信号，补充确认时复核前失败、修后通过。订阅交接、取消、旧查询、同秒不同序号、裁剪及重连见 `binding_test.go:13–123`、`state_test.go:419–452`。修复副本运行 `go test -p 1 -tags=upstream -count=1 -v -run '^Test(ReaderBinding|BindingHistory|Receipt|ObservedReceipt|PendingReceipt|LiveSelection|Streams|Studio.*Receipt)' ./internal/follow ./internal/receipts ./internal/webstudio`，顶层 62 项通过。前两包换用 `-race -run '^Test(ReaderBinding|BindingHistory|ReceiptBindingIntegrity|ReceiptCLIBindingsAndUpstream|ReceiptQueriesDoNotShareMutableRows|ObservedReceiptReturnsToTask|ReceiptsSameTaskKeepsPerClientResults|StreamsPriorBinding|StreamsRepeatBind|PendingReceipt)'`，12 项通过。均无跳过。`go vet -p 1 -tags=upstream ./internal/follow ./internal/receipts ./internal/evidence` 和 13 份文件的 `gofmt -l` 无输出。macOS 实跑，Windows 和 Linux amd64 仅交叉编译文件时间实现。见 `$X/{red-signal,green-signal,green,race,vet,gofmt,cross}.log`。

第十二轮交接。此轮为用户授权的新方向第三轮。核对 `ev-r12.diff`，105 项文件摘要通过，SHA-256 为 `909bceabeac754dbe7c3d1cfb9662f12a66aca11881642b4099047a915686aef`。F18、F19 修前和修后证据如上。第十一轮原始对照中的同一指针移走后立即放回，两个原件分别在 Pi 和 OpenCode 有一项即时恢复预期未满足。原始断言未改动。限制、补充对照及新心跳核对见 `verification.md` 第十二轮，需由本轮独立检查员结合验收范围核定。

### 第 12 轮核验记录

取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`Q=$T/check12.0I7HBbLn`。仅核对冻结的 `ev-r12-view` 相对 `ev-r12-base` 的变化。在 `$T/ev-r12-view/native` 设置 `TMPDIR="$Q"`、`PATH="$T/bridge-pack3-node:$PATH"`、`WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune"`、`WL_TEST_RELAY_PANEL="$PWD/.studio/panel"`、`WL_TEST_PI="$(command -v pi)"`、`WL_TEST_OPENCODE="$T/host-versions/oc267/opencode"`、`SPECRUNE_AUTO_UPDATE=0`，沿用本机 Go 缓存，隔离 HOME。先对照 Fix11 的两项 Proof，再检查完整候选。

- F18 R12 reopened。核实 `$T/f18.q7qto94E/red-final.log` 中 `receipt_binding_test.go:92`、`receipt_integration_test.go:407,414`。候选的 `TestReceiptBindingIntegrity`、`TestReceiptCLIBindingsAndUpstream`、`TestReaderBindingContinuity`、`TestReaderBindingsCheckSignal`、`TestStreamsPriorBindingBelongsToOneTransition`、`TestStreamsRepeatBindOnlyRefreshesBinding` 通过。`qa11-checked/replay.py` 的 binding 组 26 项及 `qa12-checked/replay.py` 的 directory 组 12 项通过。恢复 A1→B→A2 中的旧 A1 后，两端均能撤下 A2 进度。只绑定同代 A、同伴先于读取出现时仍可误报，详见下文。
- F19 R12 verified。核实 `$T/f19.uB9T4v4Z/red-final.log` 中 `reader_repository_test.go:113,132,161,218,227,254`。`native/internal/receipts/reader_repository.go:15–78`、`reader_signal.go:105–110`、`reader.go:237–289`、`current.go:45–47,71–89` 在缓存读取、确认和 CLI 调用前后核对仓库与工作树。`TestReaderRepository*` 五组、linked 和 linkmore 共 30 项、transition 16 项通过。覆盖关联入口失效、主仓库丢失或同名替换、冷热读取和原样恢复。见 `$Q/{fixed,compat,paired}.log`。
- F2、F3 R12 verified。`TestReaderRejectsPartialOverlap`、`TestReaderDetectsPreservedModTime`、`TestStudioReceiptRealLateStop` 及 `qa10-checked/replay.py` 的 restore 28 项通过。复核乱序、残缺、同序替换、保留修改时间的原位损坏与恢复。见 `$Q/{packages,v1}.log`。
- F1、F4、F5、F6、F7、F8、F10 R12 verified。`TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptTaskAliasRequiresSameDirectory`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole`、`TestStreamsUnscopedResultsLeaveStageIntact` 和 `receiptRoles.test.mjs`、`receiptWindow.test.mjs` 通过。覆盖待确认指针、同一绑定重复启动、裁剪、目录身份、评审角色、迟到结果及独立账本轮次。F20 发生在时间传给桌面服务之前，独立于 F10 的结论重放。
- F9、F11、F12、F13、F14、F15、F17 R12 verified。`TestLiveSelection*`、`TestRingHistory*`、`TestReceiptFactsAcrossClients`、`TestReceiptTemporaryScopeRequiresIndependentActivity`、`TestReceiptRingReleasesTemporaryProjects`、`TestReceiptRingHistoryLifetime`、`TestReceiptVisitHasHostButNoConversation` 和 `TestRelayVisitsExplainReceiptOnlyClients` 通过。复核独立授权、临时项目、目录替换、各来源结果和不提供原始对话的限制。
- F16 R12 verified。`TestLegacyTaskSwitchRemainsStatic` 及 `qa10-checked/replay.py` 的 v1 八项通过。交叉核对主会话 `ev-r12-{legacy,external,concurrent,relay018,four}.log`。0.18.0 与真实 Pi、OpenCode 在隔离家目录及回环模型下验证。没有 v1 回执时保留静态图，人工接力独立核验。

### F18 · blocker · native/internal/receipts/state.go:174–195、native/internal/follow/receipt_binding.go:35–46、native/internal/receipts/binding.go:60–95

Evidence: 验收 2、4 及 `req:backend/desktop-sessions#receipt-source`。同一会话两次显式绑定同一任务、同一代次，公开窗口清楚记录了两次不同的运行。恢复第一次的会话目录后，只要另一会话赶在首次复核前写入，看到过第一次绑定的观察者和新建观察者都会把第二次运行的步骤交给旧指针。

1. 两端分别用本地 v1 CLI 启动 A1、完成 2.1，原样移开会话目录。原会话再次启动 A2、完成 1.1。两次绑定号和运行号各自不同。原样恢复 A1 目录，随后另一会话绑定另一任务。完整窗口中本会话的两条 bind 位于序号 1、6，期间没有停止或撤销。恢复文件的修改时间早于第一次绑定，目录的修改时间因同伴写入而晚于第二次执行。
2. 观察过 A2 的读取器正确撤下旧来源。只观察过 A1 和新建的读取器均给出一项活动、一项选择和一个实例，`run/load=[1.1]`。仅追加一次 active，核心另开运行，三个读取器都不再返回这条进度。第二组实验在两次启动间额外等待 1.1 秒，另一个宿主启动并完成另一任务的 2.3，完整窗口为 1 至 14。前两类误报者各返回两个任务，含被恢复一方的 1.1。观察过 A2 的读取器只返回同伴的 2.3。追加一次心跳后均只保留同伴，再执行 1.3 时三者均只为 A 返回 1.3。
3. 运行 `go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/order.json" -run '^TestR12BindingOrder$' ./internal/follow`，再换成 `-overlay="$Q/pair.json" -run '^TestR12BindingPair$'`。见 `$Q/order.go:186–317`、`order.log:2–12,47–57,82–92,127–137`、`pair.go:202–343`、`pair.log:2–12,36–46`。两组共 6 项误报、20 项对照通过，主会话已独立复现。对照含没有同伴、维持当前指针、同一绑定重复启动、中间切换不同任务及停止后仅以心跳建立新运行。
4. `state.go:189` 只在任务引用或代次变化时设置 `PriorBoundAt`，遗漏同一代次公开窗口内两次不同运行的显式绑定。`receipt_binding.go:46` 会因同伴更新目录修改时间而放行。`binding.go` 的绑定号记忆仅在已经看到过 A2 时能拦住这次替换。现有 `receipt_integration_test.go:403–414` 在同伴写入之前已经读取过恢复后的目录，未覆盖该顺序。对有上述公开矛盾证据的来源，应撤下未确认的活动和旧步骤，同伴写入不能替本会话确认绑定。保留同一运行重复启动及停止后仅凭新心跳开启运行的语义。

原始对照的限制另记。`python3 "$T/qa12-checked/replay.py" "$PWD" original` 原样重放 R11 四份探针，22 项通过，pulse、moved 各在两端有一项 same-move 即时恢复断言失败，见 `$Q/original.log:166,170,241,245`。uncertainty 八项通过。保持同一文件、长度、修改时间和窗口，仅改变独立绑定号的对照中，变更时间均晚于现有依据。原指针放回时先静态，下一次心跳延续同一运行并恢复 1.1。换号后下一次心跳开启新运行，无旧步骤。公开窗口未交付绑定号与运行号的私有映射，无法据此要求移动后立即恢复。这四个断言单独不构成阻塞。F18 重开依据是上述可以核实的不同运行、显式绑定次序、原始指针及同伴写入导致的错误归属。

### F20 · blocker · native/internal/receipts/state.go:59,88–95、native/internal/follow/receipt_feed.go:146–157

Evidence: `req:backend/desktop-sessions#receipt-source` 要求其他来源同毫秒出现不同步骤时不推断先后和连线。任务甲的完成事件改变了任务乙与独立 DSH 来源的先后，导致浮窗和星环为乙显示无依据的当前步骤和已走连线。

1. 在同一工作树中为甲、乙分别绑定 Pi 和 OpenCode，交换两端各跑一次。构造乙的 v1 成功步骤 2.1 及同毫秒独立的 DSH 1.1。只向真实桌面工作流服务交付乙的两份报告。甲没有完成记录、早 2 毫秒完成或同毫秒在乙之后完成时，两端都没有当前步骤，连线未走，星环两项均为 `tied=true`。
2. 只在同一毫秒把甲的 v1 完成置于乙之前。`Streams` 用整个工作树共享的 `lastVisit` 将乙的时间从 `t` 改为 `t+1`。`report` 只发送改写后的时间。浮窗、星环均给出 `current=2.1`、`1.1→2.1 taken=true`，星环两项均为 `tied=false`。同窗序号能证明甲乙两个 v1 事件的先后，不能证明乙与窗口外 DSH 的先后。应保留原始时间以判断跨来源冲突，窗口内独立有据的次序和评审结论仍须保留。
3. 使用现有 `newReceiptProject` 构造 v1 窗口，运行 `go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/tie.json" -run '^TestR12Tie$' ./internal/follow`，见 `$Q/tie.go:24–109`、`tie.log:14–19,32–37`。再用 `-overlay="$Q/report.json" -run '^TestR12ExternalReport$'`，由 `externalReport` 将合成的 DSH `specrune-brainstorm` 调用传给工作流服务，由正常信号规则识别 1.1。见 `report.go:24–113`、`report.log:17–23,39–45`。两组分别有 2 项误报和 6 项通过的对照。这里使用合成输入、真实 Go 归并与 Node 工作流服务，未宣称在真实宿主上碰到同一毫秒。

- R12 open。现有桌面同毫秒用例直接注入相同时间，无法检出上游 Go 归并已经挪动了时间。

### Round 12 — 2026-12-27

Diff: `ev-r12-view` 相对 `ev-r12-base`，105 个文件，582844 字节，14626 行。SHA-256 为 `909bceabeac754dbe7c3d1cfb9662f12a66aca11881642b4099047a915686aef`。核验前后 `python3 freeze.py ev-r12` 一致，105 份候选文件摘要均通过。
Reviewer: specrune-check (check_evidence_12)
Candidate: red
New: F20
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F14, F15, F16, F17, F19
Reopened: F18
Checks: 核对任务原件、check.jsonl 全部引用、两仓桥接契约、候选规格和上游 `bd46f38ca9314e59270f06252b67c128f7c17ad7` 文档与两端样例。独立运行 `go test -p 1 -count=1 -tags=upstream -v` 覆盖 evidence、receipts、follow、upstream、ring、projects、webstudio、projection 八包，顶层 458 项通过，12 项环境跳过。五包定向竞态 100 项通过，1 项因卷不区分大小写跳过。交叉核对主会话 `ev-r12-{case,dsh,extra,four}.log` 的环境专项通过记录。八包 go vet、gofmt、投影一致性、两处类型检查、Biome、Prettier、67 项桌面 Node 测试通过。交叉核对主会话大窗口、空闲读取和跨端压力回归。独立实跑平台为 macOS。v1 绑定探针使用本地未发布 CLI 和合成宿主通知，新版插件实包联调属于后续任务。本轮仓内仅追加本账本。
Promote: 活动发现、绑定归属与执行事实分别核验 → `req:backend/desktop-sessions#receipt-source`。候选已沿用 `#readonly-receipts` 和 `#preview-authority`。F18 与 F20 分别偏离当前绑定和跨来源时间冲突的既定约束。

Verdict: red

主会话确认第 12 轮未通过。F1 至 F17、F19 已核验，F18 重开，F20 新增。没有拒绝、接受风险或延后阻塞项。主会话在相同隔离副本上用独立审查的 order、pair、tie、report 四份原件逐项核对，42 次执行的结果与检查员记录逐项相同。前两组共 6 次失败、20 个对照通过。后两组采用两种输入方式，均为 2 次失败、6 个对照通过。另有四个历史即时恢复断言与保守降级的差异，下一次心跳恢复的对照通过，详见 verification.md。52 组既有验证通过。补丁摘要、105 项文件摘要及基线经复核无变化。

用户授权的第 10 至第 12 轮已用完。按 .specrune/workflow.md 第 2.3 节及 specrune-review 暂停，保留任务进行中及同仓依赖。未应用未通过的候选，未启动第 13 轮或联调。隔离复现材料在 `tests/runs/12-26-app-host-evidence-r12/`。

### 第 13 轮前的修复范围

2026-12-27，用户选择按主会话建议执行。仅修 App 端的 F18、F20，保留上游和旧版兼容，修复与本地验证后追加一次独立复审，通过即按依赖进入联调。原始对照存于 tests/runs/12-26-app-host-evidence-r12/，未更改验收标准。

### F20 · 保留实际毫秒和同一回执窗口内的顺序

- Fix12 fixed: `native/internal/receipts/state.go:24–30,91–92` 保留完成事件的实际毫秒与核心序号。`native/internal/follow/receipt_feed.go:143–174,277–283` 和 `upstream.go:240,251` 对本次仍获准查看的同一任务按序编号，只把相对位置和该快照的摘要送入只读管道。`desktop/workflow-host/workspaces.ts:39–52`、`receiptOrder.ts:3–50` 与 `follow.ts:147–160,196–229,370–378,475–532,592–603` 核对快照、去重和判定当前步骤。`reviewLoop.ts:28–89`、`reviewReplay.ts:18–114` 保留同毫秒的独立评审结论和回修次序。`ring/visits.ts:36–56,143–182`、`launcherVisits.ts:50–62,80–157`、`launcher.ts:123–142` 对外部同时发生的不同步骤保留并列、截断最近轨迹，按已有顺序证据保留可确认的连线。待复审。
  Proof: red-first。取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`Q=$T/f20.vbzzsfWt`，在 `$T/ev-fix12-view` 沿用第 12 轮的 Node、隔离临时项目与测试 CLI。修前在 native 执行 `python3 "$T/qa12-checked/replay.py" "$PWD" tie report`，两组均在 Pi、OpenCode 的 same 失败，另外各 6 项通过。先运行 `go test -p 1 -count=1 -tags=upstream -v -run '^Test(ReceiptOrderAcrossSources|StreamsSequenceAndExpiry|StreamsTwoClientsOneTask)$' ./internal/receipts ./internal/follow`，`state_test.go:125,304` 检出时间多了 1 毫秒，`receipt_order_integration_test.go:94,97,111` 检出同窗时间失真、跨任务误选 2.1 和连线、相邻毫秒误报并列。仅恢复真实时间时，两端同窗仍误报并列。修前在 desktop 执行 `node --test workflow-host/receiptOrder.test.mjs` 失败，最终测试仅将两个夹具导入指向未改动的第 12 轮副本时，`receiptOrder.test.mjs:36,143` 再次检出缺失两次评审、同窗末步为 done。修后原始探针 16 项通过，Go 定向四包顶层 32 项和 Node 定向七文件 117 项均通过，无跳过。另核对同窗多步与独立 DSH 同时发生时只保留三条已证明的边、重复报告不丢轮次、窗口变化和撤下来源后重新计算。`npm run build:host`、`npm run typecheck:host`、Prettier 和 gofmt 通过。日志见 `$Q/{replay-red,go-red,go-interim,ts-red,ts-final-original,mixed-red,duplicate-red,signal-red,replay-green,go-green,ts-green}.log`。同毫秒冲突由合成事件进入实际 Go 与桌面服务，未在真实宿主中制造碰撞。

### F18 · 同一任务再次绑定及窗口裁剪

- Fix12 fixed: 隔离副本 `$T/ev-bind12-view/native/internal` 的 `receipts/state.go:72–87,141–162,189–207` 按宿主和会话保留上一运行最后一次可见的任务归属证据。只有显式 `bind` 才用它排除过旧的指针，同任务同代次也适用。重复启动保持原边界，停止后单靠心跳重连不继承它。核心对带任务的结果核对绑定与运行，裁剪后仅余该结果也可排除矛盾。无绑定的迟到结果不提供此依据，孤立结果和账本结论不能激活会话或生成步骤。`follow/receipt_binding.go:32–46` 只更新注释，文件时间仍只用于排除冲突。未读核心私有映射。待独立复审。
  Proof: red-first。取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`X=$T/f18-r12.SdU7Jp`。在上述副本的 `native/` 目录，用 `$T/bridge-pack3-node`、`WL_TEST_RECEIPTS_CLI=$T/v1checked/bin/specrune`、`SPECRUNE_AUTO_UPDATE=0` 和隔离主目录运行 `go test -p 1 -count=1 -tags=upstream -v -overlay="$X/r12.json" -run '^Test(StreamsSameTaskRebind|StreamsRetainedBindingEvidence|ReceiptCLIBindingsAndUpstream)$' ./internal/receipts ./internal/follow`。覆盖文件指向未修的 R12 状态实现。`receipts/binding_test.go:30,68` 丢失跨运行依据，`follow/receipt_integration_test.go:340–346,417–439` 的首绑观察者和同伴写入后新建的观察者均在第 428 行多选一项，误报 `1.1`。修复后去掉覆盖，三项均通过，见 `$X/r12-{red,green}.log`。
  两端用真实本地 CLI 和模拟宿主通知。修前 order、pair 共 6 例失败、20 例通过。仅比较显式绑定时，clipprior 仍有 4 例失败、6 例通过。最终执行 `python3 "$T/qa12-checked/replay.py" "$PWD" order pair uncertainty directory`、`python3 "$T/regress12/qa/replay.py" "$PWD" clipprior clipend clipbegin`、`python3 "$T/qa11-checked/replay.py" "$PWD" binding`，分别 46、24、26 例通过。最后一组首跑时，OpenCode 的 `duplicate-pulse` 在首次写夹具回执时出现 `hook-serve exit status 3`，尚未读取应用结果，原脚本未保留该次错误输出。原命令整组重跑通过。同伴的 `2.3` 保留，旧指针不再继承 `1.1`，重新心跳后仅新运行可累积进度。原指针移回后仍可能暂时静态，待同一运行新心跳恢复。两包定向 Go 42 项、其中竞态 5 项均通过，无跳过。`go vet -p 1 -tags=upstream` 检查两包，`gofmt -l` 检查四个文件，均无输出。见 `$X/{red-replays,clipprior-red,qa12-final,clip-green,qa11-final,qa11-repeat,focused-final,race}.log`。
  补核退出原因。上游集成源码 `core/internal/cli/hookserve.go:79–85,159–166` 将退出码 3 专用于桥接请求超过处理时限。该次超时在 `qa11-final.log:204–205`，保持原时限复跑通过见 `qa11-repeat.log:211–241`。

第十三轮交接。两项修复的先红后绿及专门测试见上。冻结 `ev-r13.diff` 的 109 项文件摘要核验一致，总差异 SHA-256 为 `2b6b94cb8fe8dc00ca67c9f76cf936075a76aa61a744a98a937b98149019535c`。主会话重新执行上轮四组原件，42 项全部通过。部分裁剪 24 项、指针移动与身份对照 8 项、两组界面组合共 3,168 项通过。保留原有即时恢复差异与两次 CLI 超时的说明，见 verification.md。用户授权本轮为一次独立复审。尚未应用候选。

### 第 13 轮核验记录

取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`Q=$T/check13.XHiBienj`。只审 `ev-r13-view` 相对 `ev-r13-base` 的冻结差异。在候选 `native/` 设 `PATH="$T/bridge-pack3-node:$PATH"`、`WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune"`、`SPECRUNE_AUTO_UPDATE=0`、`TMPDIR="$Q"`，隔离 HOME 并沿用本机 Go 缓存。先核对账本和 Fix12 两项 Proof，再检查其余路径。下述 v1 实测使用上游 `bd46f38ca9314e59270f06252b67c128f7c17ad7` 的本地 CLI 与合成宿主通知。新版插件实包联调仍属后续任务。

- F18 R13 verified。核实 `$T/f18-r12.SdU7Jp/r12-red.log` 中 `binding_test.go:30,68` 的缺失证据和 `receipt_integration_test.go:428` 的错误绑定。`native/internal/receipts/state.go:72–87,147–162,185–206` 区分同一会话的连续运行，仅显式绑定采用上次运行仍可见的时间下界，配合 `follow/receipt_binding.go:32–46` 排除旧指针。重复绑定和单独心跳不引入新的错误限制。独立复跑 `qa12-checked/replay.py` 的 order、pair、uncertainty 共 34 项通过，`regress12/qa/replay.py` 的 clipprior、clipbegin、clipend 共 24 项通过。原样移回指针时，历史四个即时恢复断言仍按第十二轮所记单列。仅能看见文件变更而无法确认绑定号与运行关系时先静态，后续心跳确认后再恢复，未把该限制计为即时恢复通过。
- F20 R13 verified。核实 `$T/f20.vbzzsfWt/{go-red,ts-final-original}.log` 中 `state_test.go:125,304`、`receipt_order_integration_test.go:94,97,111` 和 `receiptOrder.test.mjs:36,143` 的时间、连线及评审断言。`receipts/state.go:91–92` 保留实际毫秒，`follow/receipt_feed.go:143–174,277–283` 限定同窗同任务相对次序。核对 `desktop/workflow-host/receiptOrder.ts`、`follow.ts`、`reviewReplay.ts`、`reviewLoop.ts`、`launcherVisits.ts` 和 `ring/visits.ts`。原始 tie、report 共 16 项通过。合成同毫秒输入经过实际 Go 与桌面服务，其他任务未使本任务错选当前步骤或连线。同窗内有依据的先后和评审轮次保留。
- F2、F3、F19 R13 verified。核对共享窗口、水位、重放、同路径替换和关联工作树。检查 `TestReaderRepository*`、`TestReaderRejectsPartialOverlap`、`TestReaderDetectsPreservedModTime`、`TestStudioReceiptRealLateStop`，并交叉核对主会话 `ev-r13-{linked,linkmore,transition,restore,case}.log`。
- F1、F4、F5、F6、F7、F8、F10 R13 verified。核对指针、绑定、发布前裁剪、迟到结果、自定义角色和评审结论。覆盖 `TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptTaskAliasRequiresSameDirectory`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole`、`TestStreamsUnscopedResultsLeaveStageIntact` 和桌面回执测试。
- F9、F11、F12、F14、F15、F17 R13 verified。核对 `TestLiveSelection*`、`TestRingHistorySurvivesProjectSwitch`、`TestReceiptTemporaryScopeRequiresIndependentActivity`、`TestReceiptFactsAcrossClients`、`TestReceiptRingHistoryLifetime`、`TestReceiptRingReleasesTemporaryProjects`、`TestReceiptVisitsThroughWorkflowHost` 与 `TestReceiptVisitHasHostButNoConversation`。有效来源、授权、任务身份和只读会话边界均有相应对照。下述 F13 中已停止端的步骤被正确剔除，异常是保留端丢失活跃展示。
- F16 R13 verified。独立运行 `qa10-checked/replay.py` 的 v1 八项均通过，交叉核对主会话 `ev-r13-{legacy,external,concurrent,relay018,four}.log`。只有旧版日志或指针时自动路径保留静态图，既有人工接力独立核验。

两次首跑超时均在写入夹具时。directory 的 Pi other-session 在 `qa12-checked/probes/directory.go:226` 的 256 次心跳循环中退出，clipbegin 的 Pi old-peer 在 `regress12/qa/probes/clipbegin.go:241` 写入 247 帧时退出。上游 `core/internal/cli/hookserve.go:79–85,159–166` 将退出码 3 定义为处理超时。两组按原时限整组重跑，分别 12、4 项全过。见 `$Q/{replay12,clip12,directory-retry,clipretry}.log`。

### F13 · major · native/internal/ring/service.go:236–241、native/internal/ring/catalog.go:264–278

Evidence: 验收 4，候选 `.specrune/spec/backend/desktop-sessions.md:67,81,87,89` 的 `#readonly-receipts` 与 `#receipt-source` 要求一端结束时只移除该端活动，已登记项目打开详情、刷新列表时保留仍有效的当前步骤。任务 `research/receipt-priority.md:13` 明确保留已确认的另一会话。上游 `docs/workflow-receipts/hosts.md:45,48` 对活动和停止按当前运行判定。

1. 在已登记的同一项目、同一任务代次先后让两端绑定并报告心跳，各自提交配对成功的 2.1、2.3。先读星环 `live` 和 `task`，得到两端、两次访问及 `Live=true Current=2.3`。只停止执行 2.1 的一端。无论 Pi 还是 OpenCode 先停，直接读两次 `task`，或先读 `list` 再读两次 `task`，都只剩存活端的 2.3 访问，但返回 `Live=false Current=""`，列表也给出 `Live=false`。
2. `$Q/confirmedpeer.go:164–211,224–239` 在两次详情之后按实际时钟核对 v1 窗口。仓库、工作树、窗口代次和前八条事件完全不变，仅追加第 9 条 stop。存活端仍为同一运行、会话、任务和代次，心跳有效期还剩 89.7 秒，2.3 的结果匹配原请求，`LiveBindings` 返回且只返回该端。无新事件时调用一次 `live`，详情立即恢复为 `Live=true Current=2.3`。先刷新 `live`、两端均未停、两端均停止三组对照在交换宿主后都通过。
3. 复跑 `go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/confirmedpeer.json" -run '^TestR13ConfirmedPeer$' ./internal/webstudio`。见 `$Q/confirmedpeer.log:2–24,33–55,64–74`。分别换为 `realpeer.json` 和 `TestR13RealPeer`（真实 CLI，先核对来源），以及 `peer.json` 和 `TestR13RegisteredPeer`（合成窗口），结果相同。每份探针各有 4 项失败、6 项通过，三组均经实际 Go 星环读取及 Node 工作流服务。脚本、overlay 和日志均在 `$Q`。
4. `native/internal/follow/receipt_feed.go:72–85` 汇总全部有效来源标识。一端退出使整个摘要变化。详情因此直接清空活跃状态，列表也不再沿用先前的活动授权，并将非活跃卡片写回。随后 `native/internal/ring/snapshot.go:180–196` 仅在活跃时给出当前步骤。`desktop/src/workflow/ring/scene/monitor.js:366,458` 的操作可直接请求列表或详情。正常轮询会先请求 `live` 再请求详情（519、544、1296 行），可以恢复显示。影响限于下一次成功刷新活动之前，未观察到跨会话误归属或永久丢失。

- R13 reopened。已登记项目应保留先前已确认、当前仍有效的来源，并剔除已停止来源。保持独立的历史权限与临时预览边界，不用历史访问权发现活动。沿用星环刷新丢失有效当前步骤的 F13 编号，适用本轮 v1 路径，不要求恢复旧日志自动跟随。

### Round 13 — 2026-12-27

Diff: `ev-r13-view` 相对 `ev-r13-base`，109 个文件，621376 字节，15565 行。SHA-256 为 `2b6b94cb8fe8dc00ca67c9f76cf936075a76aa61a744a98a937b98149019535c`。核验前后运行 `python3 freeze.py ev-r13` 逐字节一致，`shasum -a 256 -c ../ev-r13.sha256` 均通过。
Reviewer: specrune-check (evidence_r13_check)
Candidate: red
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F14, F15, F16, F17, F18, F19, F20
Reopened: F13
Checks: 核对任务原件、check.jsonl 全部引用、两仓桥接契约、候选规格、上游 v1 说明与样例。独立在 macOS 运行 Go 定向测试（`$Q/fixed.log` 顶层 10 项通过，`$Q/old.log` 顶层 120 项通过，`TestReaderDistinctCaseWorktrees` 在本卷跳过，主会话 `ev-r13-case.log:171` 已在区分大小写的卷验证通过），三包定向竞态顶层 10 项通过，桌面 Node 69 项通过。八包 go vet、gofmt、两处类型检查、Biome 与 Prettier 通过。交叉核对主会话的全量测试（其中 `ev-r13-nativeup.log` 顶层 712 项、`ev-r13-racequiet.log` 顶层 439 项通过）及大窗口、空闲开销、压力和客户端专项日志。主会话 `TestWKWebViewFollow` 有 35 秒超时，本记录未把它计为通过，亦未据此断定候选回归。仓内仅追加本账本。
Promote: 活动发现、绑定归属与执行事实分别核验 → `req:backend/desktop-sessions#receipt-source`，与 `#readonly-receipts` 保持一致。F13 偏离现有条款。

Verdict: red

主会话确认第 13 轮未通过。F18 和 F20 均核验通过，20 项已核验 19 项。仅 F13 重开，未新增、拒绝或延后发现。主会话复跑上述三个原件共 30 项，逐项与检查结果一致。另将停止顺序反转，仅停止最新到达 2.3 的一端，保留 2.1 的活动与有效结果。两个宿主互换后仍有 4 项失败，另外 6 项通过。4 组均为同一个问题。真实 CLI 和工作流服务配合模拟宿主通知，尚未进行实包双宿主联调。

本次追加的一轮已用完。依照 .specrune/workflow.md 第 2.3 节和 specrune-review 的复审上限，保留任务进行中，等待用户决定。未应用候选，未进行下一轮修复或复审，未启动后续联调。测试记录和复现入口见本任务 verification.md。

### 第 14 轮前的修复范围

2026-12-27，用户明确授权只修 App 的 F13，再进行一次独立复审，通过后按依赖继续联调。保留已核验的 F18、F20、原有宿主兼容、回执协议和所有授权边界。以第十三轮四份复现脚本及原有回归为对照。

### F13 · 星环保留已登记任务中仍有效的会话

- Fix13 fixed: `native/internal/follow/observed.go:14–64` 从同一次目录读取按任务代次返回绑定，Pi 和 OpenCode 复用原有来源标识区分同一会话的不同运行。`native/internal/ring/catalog.go:107–146,274–302,340–365,414–421` 与 `service.go:203–209,236–265` 在刷新列表和读取详情时逐一复核上次活动发现已确认的来源，只保留仍匹配的会话。托管任务仍按指定代次选择。历史读取不触发活动发现，临时预览仍核对完整会话集合，投影返回前仍检查全部来源和结果指纹。待独立复审。
  Proof: red-first。在 `T=/private/tmp/wl-bridge.8BGlh9r7` 的 `$T/ev-fix13-view/native`，用隔离用户目录、已打包的工作流服务和第 13 轮的 v1 CLI 执行 `go test -count=1 -v -tags=upstream -run '^TestReceiptRingSurvivingPeer$' ./internal/webstudio`。修前 `native/internal/webstudio/receipt_upstream_test.go:167–179` 的断言失败。先停 Pi，详情仍有 OpenCode 的 2.3 访问，但 `Live=false Current=""`。先停 OpenCode，刷新列表后 Pi 的 2.1 同样失去活跃状态，连续读取未恢复。修后两种顺序及同会话替换运行对照通过。`native/internal/follow/receipt_live_test.go:16–47` 另核对同宿主两会话、心跳续期和重新绑定。复跑 `python3 "$T/qa13-checked/replay.py" "$PWD" peer realpeer confirmedpeer stoplatest` 共 40 项通过。follow、ring、webstudio 三包定向 `-race -tags=upstream` 顶层 20 项通过，无跳过。三包 go vet 和五份 Go 文件 gofmt 检查通过。见 `$T/regress13/impl/{red,replay-final,race-final,vet,gofmt}.log` 及 `final.sha256`。宿主通知为模拟输入，未进行双插件实包联调。

### 第 14 轮核验记录

取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`Q=$T/check14.zFCoBe21`。只审 `ev-r14-view` 相对 `ev-r14-base` 的冻结差异。对照两轮 109 份文件，基线相同，候选仅改动 Fix13 所列五份文件。先核对旧发现和 Fix13 的失败证据，再检查完整差异。以下探针均由外部 Go overlay 运行，隔离用户和临时目录。CLI 为上游集成提交 `bd46f38ca9314e59270f06252b67c128f7c17ad7` 的本地测试构建，宿主通知与原生日志为夹具，使用实际 Go 星环和打包的 Node 工作流服务。

- F13 R14 复核。核实 `$T/regress13/impl/red.log` 中 `native/internal/webstudio/receipt_upstream_test.go:173,176,178–179` 的失败断言。常设 `TestReceiptRingSurvivingPeer`、`TestObservedBindingsDistinguishPeerRuns` 和定向竞态通过。独立运行 `python3 "$T/qa14-checked/replay.py" "$PWD" peers lifetime restart`，原件 40 项、来源变化 24 项、重启 12 项均通过。交叉核对主会话 spread、growth、switching、crosshost、expiry，含 90 秒真实过期对照。原有两端仅停一端的丢失已修正。混合来源全部结束时仍有误报，见下文。
- F1、F4、F5、F6、F7、F8、F10 R14 verified。核对 `TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptTaskAliasRequiresSameDirectory`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole`、`TestStreamsUnscopedResultsLeaveStageIntact` 和桌面五份回执及轮次测试。待确认指针、裁剪、重复绑定、目录别名、评审角色、迟到结果和独立结论的回归通过。
- F2、F3、F18、F19、F20 R14 verified。核对窗口恢复、重叠更正、文件变更时间、发布前停止、关联仓库、同任务再绑及同毫秒排序。独立运行 `TestReaderRejectsRollbackAfterSignalLoss`、`TestReaderRejectsPartialOverlap`、`TestReaderDetectsPreservedModTime`、`TestStudioReceiptRealLateStop`、`TestReaderRepository*`、`TestStreamsSameTaskRebind`、`TestStreamsRetainedBindingEvidence`、`TestReceiptOrderAcrossSources`。交叉核对主会话 `ev-r14-{case,restore,order,pair,linked,linkmore,transition,prior,clipbegin,clipend,ties,edge}.log`。沿用第十二轮原指针移回后可先静态至下次心跳的结论。
- F9、F11、F12、F14、F15、F16、F17 R14 verified。核对 `TestLiveSelection*`、`TestRingHistorySurvivesProjectSwitch`、`TestReceiptTemporaryScopeRequiresIndependentActivity`、`TestReceiptRingHistoryLifetime`、`TestReceiptRingReleasesTemporaryProjects`、`TestReceiptVisitsThroughWorkflowHost`、`TestReceiptVisitHasHostButNoConversation`。交叉核对主会话 `ev-r14-{realv1,legacy,external,concurrent,relay018,four}.log`。浮窗仅按原活动来源选图，旧版 Pi 和 OpenCode 无回执时保留静态图，已登记历史、临时预览、手动接力及只读会话仍分别核验。

### F13 · major · native/internal/ring/catalog.go:137–146,274–302、native/internal/ring/service.go:203,236–250、native/internal/follow/observed.go:22–40

Evidence: PRD 验收 4 和候选 `.specrune/spec/backend/desktop-sessions.md:67,87,89` 要求停止后清除活跃状态，允许单独保留获授权的历史。已登记任务中同时观察到 Pi 或 OpenCode 与 Codex 或 DSH 时，双方都已结束仍可在列表与详情看到任务活跃。

1. 从子目录用真实 v1 CLI 把一组会话绑定到同一任务。回执端完成 2.1，原生端在当前回合报告 2.3。初次 `live` 和 `task` 确认两端和两次访问。给回执端发送 `stop`，给 Codex 当前回合追加 `task_complete` 或给 DSH 对应轮次追加 `turn/end`，保留原指针。独立检查第 6 条回执是同运行的停止事件，回执端 `LiveBindings` 为空。原生端热读、冷读的 `ActivityReader.Scan` 均为零，原生指针内容不变。每次请求重新取得工作区范围。
2. 直接两次读 `task`、先 `list` 再读详情、先结束原生回合再停止回执端三个场景，四种宿主组合全部得到 `Live=true Current=2.3`，列表也给出 `Live=true`。未新增事件时刷新一次 `live` 得到零项，详情立即变成 `Live=false Current=""`，同一条原生 2.3 历史仍可查看。原生端仍活跃、结束事件属于其他回合、原生指针解绑和先刷新活动四组对照均通过。见 `$Q/nativeend.go:96–113,165–175,209–284`、`nativeend.log:2–19,74–102`，共 12 次误报、16 项对照通过。
3. 用 `nativeend-before.json` 仅覆盖为第十三轮的五个文件。上述 12 个双方停止场景全部正确清除，原生端仍活跃或结束事件不匹配的 8 项则丢失活跃状态。合成窗口独立复核 `bothstop.go:116–173` 的 24 项也得到相同反转，详见 `$Q/{nativeend,bothstop}{,-before}.log`。本轮修复把普通会话的绑定当成保持活动的依据。`follow/workspace.go:145–165` 在登记历史读取纳入原生指针，`observed.go:35–39` 只给回执端附加运行身份。普通会话的键和宿主在回合结束后仍相等，`retainLive` 再次调用 `include`，`ring/snapshot.go:180–197` 把历史 2.3 标为运行中。此处只需复核已知活动，不能由历史浏览重新发现目标。
4. 另做反向对照 `$Q/reverse.go:235–284`，只结束原生端，保留 Pi 或 OpenCode。两轮各 28 项行为一致。刷新活动后仅回执端仍活跃，详情保留 2.1、2.3 两条访问。没有后续成功步骤、仅续心跳或 1.1 失败时，两轮均显示末次确认的原生 2.3。回执端新完成 1.1 后均立即改为 1.1。该对照核实活动来源和历史访问，未要求用较早的 2.1 替换较晚的历史步骤。F13 的重开依据为双方均停止后整项任务仍标为活跃。

在 `$T/ev-r14-view/native` 执行以下命令复现。将文件名换为 `*-before.json` 可对照上一轮。

```sh
export PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune" SPECRUNE_AUTO_UPDATE=0
export GOCACHE="$(go env GOCACHE)" GOPATH="$(go env GOPATH)"
export HOME="$Q/home" TMPDIR="$Q"
go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/nativeend.json" -run '^TestR14NativeEnd$' ./internal/webstudio
go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/bothstop.json" -run '^TestR14BothStop$' ./internal/webstudio
go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/reverse.json" -run '^TestR14NativeFirst$' ./internal/webstudio
```

- R14 reopened。沿用 F13。影响持续至下一次成功刷新活动。没有观察到会话串线、历史访问丢失或控制权限变化。

### Round 14 — 2026-12-27

Diff: `ev-r14-view` 相对 `ev-r14-base`，109 份文件，630006 字节，15818 行。SHA-256 为 `8ff174fea4459d2e256c723828fcf9fe8a90bdf6e3665983647dbbba77cb322d`。审前审后 `freeze.py` 重算与冻结差异逐字节相同，候选文件摘要均通过。
Reviewer: specrune-check (evidence_r14_check)
Candidate: red
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F14, F15, F16, F17, F18, F19, F20
Reopened: F13
Checks: 已核对任务原件、check.jsonl 全部引用、两仓桥接契约、候选规格、上游 v1 文档和样例摘要。独立 Go 定向 36 项、定向竞态 10 项、桌面 Node 69 项、三包 go vet 通过，见 `$Q/{fixed,race,desktop,vet}.log`。复跑 76 项通过，补充对照见 F13。交叉核对主会话构建、类型、格式、根工程 1384 项、桌面 561 项及 3 项条件跳过、Go 714 个顶层通过和竞态 441 个顶层通过，环境专项、256 条窗口与空闲开销见 `ev-r14-*.log`。未将待完成的其他组或 WK 重试计为通过。新版插件实包联调属后续任务。仓内仅追加本账本。
Promote: 活动发现、任务归属与执行事实分别核验 → `req:backend/desktop-sessions#receipt-source`。候选规格已有该约束。F13 的双方停止场景仍与此条款不符。

Verdict: red

第 14 轮核验 19/20，F13 仍需修复。没有新增、拒绝或延后发现。主会话复核两份独立构建上的全部三组对照，每版 80 项，逐项与复审记录一致。修前一端停止会使另一端失去活跃标记。修后这组已通过，但双方停止且原生任务指针保留时，直接读详情、列表或先停原生端仍会误报运行中。真实 CLI 配合模拟宿主通知的 28 项中 12 项误报，16 项对照通过。该判定可独立复现，不依赖窗口测试或机器负载。

本轮授权已用完。按 .specrune/workflow.md 第 2.3 节及 specrune-review，保留隔离候选，向用户交回账本。未应用至产品工作树，未开始新一轮修复、复审或联调。本次已启动的检查和复现资料归入 verification.md。

### 第 15 轮前的修复范围

2026-12-27，用户确认按建议继续。只修 App 的 F13，允许再做一轮独立复审，通过后继续联调。先核验双端活跃、仅回执端停止、仅原生端停止、双端停止四种组合及不同读取顺序。限制在星环读取已登记项目时核实既有原生活动，沿用回执协议、历史浏览与临时预览权限。第十四轮原始对照和重放说明在 `tests/runs/12-26-app-host-evidence-r14/independent/` 及上级目录。

### F13 · 已登记项目按原生回合和当前绑定分别核实活动

- Fix14 fixed: 星环在活动发现时保留各自的 Codex、DSH 回合游标。已登记项目直接打开详情或刷新列表，只核对先前发现的文件、工作树、回合和任务绑定。停止、过期、替换或换绑后撤下对应来源，保留其他有效来源和获授权的历史。投影返回前再次核实原生指针及回合，期间失效就舍弃本次响应，仍可用原标识读历史。历史读取不发现新回合，托管和临时预览沿用原授权。见 `native/internal/evidence/activity.go:61–164`、`activity_log.go:209`、`webstudio/launcher_activity.go:109–114`、`webstudio/ring.go:133–145`、`follow/observed.go:45–65`、`ring/catalog.go:144–161,306–313` 和 `ring/service.go:192–203,251–253,271–291`。仅修改隔离候选，待独立复审。
  Proof: red-first。在 `T=/private/tmp/wl-bridge.8BGlh9r7` 的 `$T/ev-fix14-view/native` 使用隔离用户目录与已构建的工作流服务，先执行 `go test -count=1 -tags=upstream -v -run '^TestReceiptRingNativeTurn$' ./internal/webstudio`。修前 `native/internal/webstudio/receipt_ring_turn_test.go:90,96,100–101` 的四对宿主、两种顺序共 8 项均通过初始及单端存活断言，双方结束且指针不变时列表或详情仍报 `Live=true`，详情保留 `Current=2.3`。补查发布时点时先运行 `TestRingNativeTurnDuringProjection`，同文件 `:209` 在投影期间解绑和改绑后仍发布运行中，恢复旧指针后也再次误报。修后以上 12 项、原双回执对照、`native/internal/evidence/activity_fork_test.go:46–81` 及发布时点 32 项均通过。四包定向 `-race -tags=upstream` 顶层 28 项通过、无跳过，go vet 与 9 份 Go 文件 gofmt 检查通过。见 `$T/regress14/impl/{red,binding-red,green,cursor,pending-red,pending,race,vet,gofmt}.log` 和 `final.sha256`。首版修复另通过第十四轮原件 80 项和补充 184 项，见 `replay-first.log`、`scenarios-first.log`。这些测试使用模拟宿主通知与日志，尚未做新版插件实包联调。

### 第 15 轮核验记录

取 `T=/private/tmp/wl-bridge.8BGlh9r7`、`Q=$T/check15.mtNJKZkN`。只审 `ev-r15-view` 相对 `ev-r15-base` 的冻结差异。按 111 条路径比较两轮基线，内容与缺失项均相同。两轮候选仅 Fix14 所列九份 Go 文件不同，逐份匹配 `$T/regress14/impl/final.sha256`。先核验 F13 和 Fix14 的失败证据，再核对其他 19 项及完整差异。独立探针在临时项目使用外置 Go overlay、上游集成提交 `bd46f38ca9314e59270f06252b67c128f7c17ad7` 的本地 v1 CLI、实际 Go 星环与已构建的 Node 工作流服务。宿主通知和原生日志使用夹具。

- F13 R15 复核。核实 `$T/regress14/impl/{red,binding-red,pending-red}.log` 中双方结束后仍报 `Live=true Current=2.3`、详情投影期间解绑或改绑仍发布旧活动等失败证据。独立运行 `TestReceiptRingNativeTurn`、`TestRingNativeTurnDuringProjection`、`TestReceiptRingSurvivingPeer` 和三项活动游标及来源身份测试，六项均通过。另用 `python3 "$T/qa15-checked/replay.py" "$PWD" all` 重放第十四轮原件 80 项、组合 104 项、原生双端 48 项、发布和在途变更各 32 项，共 296 项均通过。原先请求前双方结束、仅一端存活及详情投影期间换绑均得到修正。列表仍有两种误报，详见下文。
- F1、F4、F5、F6、F7、F8、F10 R15 verified。核对 `TestReceiptCLIBindingsAndUpstream`、`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`、`TestReceiptTaskAliasRequiresSameDirectory`、`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole`、`TestStreamsUnscopedResultsLeaveStageIntact` 及桌面回执、轮次和角色测试。待确认指针、裁剪、重复绑定、目录别名、评审角色、迟到结果和独立结论回归通过。
- F2、F3、F18、F19、F20 R15 verified。核对 `TestReaderRejectsRollbackAfterSignalLoss`、`TestReaderRejectsPartialOverlap`、`TestReaderDetectsPreservedModTime`、`TestStudioReceiptRealLateStop`、`TestReaderRepository*`、`TestStreamsSameTaskRebind`、`TestStreamsRetainedBindingEvidence`、`TestReceiptOrderAcrossSources`。窗口恢复、重叠更正、同修改时间变更、回执发布前停止、关联仓库、再绑和同毫秒排序回归通过。沿用第十二轮原指针移回后可先静态至下次心跳的结论。下述列表原生活动问题归入 F13。
- F9、F11、F12、F14、F15、F16、F17 R15 verified。核对 `TestLiveSelection*`、`TestRingHistorySurvivesProjectSwitch`、`TestReceiptTemporaryScopeRequiresIndependentActivity`、`TestReceiptRingHistoryLifetime`、`TestReceiptRingReleasesTemporaryProjects`、`TestReceiptVisitsThroughWorkflowHost`、`TestReceiptVisitHasHostButNoConversation` 和旧版对照。交叉核对 `$T/ev-r15-{realv1,legacy,external,concurrent,relay018,four}.log`。浮窗活动选择、已登记历史、临时权限、旧版静态回退、手动接力与只读会话均维持原边界。

### F13 · major · native/internal/ring/catalog.go:144–161,289–320、native/internal/ring/service.go:271–291、desktop/src/workflow/ring/scene/monitor.js:43–45,366–369,519–535,575–589,627–649,1296

Evidence: `prd.md:18–21,32,34` 验收 2、4 要求按当前绑定显示各任务、来源关闭后清除活跃展示。`design.md:5` 规定绑定改变后重新核对再发布，候选 `.specrune/spec/backend/desktop-sessions.md:67,75,89` 要求耗时读取后复核来源、停止后清除活跃状态。已登记项目的列表在换绑后仍可把旧任务标为活跃，已打开的手动历史列表也可在活动归零后继续显示「跟随中」。

1. 两任务对照。让 A 同时由 Pi 或 OpenCode 和 Codex 或 DSH 跟随，C 有独立回执。确认 A 有 2.1、2.3 两次访问，停止 A 的回执端，详情仍正确保留原生端 2.3。在 `list` 第二次读回执核验 C 时，用真实 CLI 将原生会话从 A 改绑到 C，或撤下原指针。独立检查绑定后首份列表仍报 A、C 均活跃，直接读 A 的详情和后续列表已正确撤下 A。在请求开始前就已换绑、没有变化、原任务重复绑定的 12 项对照均正确。R14、R15 各 20 项均有 8 项误报，见 `$Q/list.go:222–308`、`$Q/{list,list14}.log`。此项在上轮已存在。
2. 加入活跃的独立 Codex 任务 B。先确认 A 已换绑至 C，再结束 B，单独核实原生回合数从二降至一。按 A、B、C 顺序以 1 表示活跃，本次请求期间只可能出现 `111 → 011 → 001`。R15 四种宿主组合首份列表均返回 `101`，无法对应期间任何时刻。直接读 A 已不活跃，下一次列表为 `001`，重新发现也仅有 C。另 12 项对照通过。R14 同条件首份为 `111`，下一次为 `011`，仍误保留已停止的 B。见 `$Q/sequence.go:289–368`、`$Q/sequence{14,15}.log`。
3. 去掉回执读取包装及回调，直接使用正式 `receipts.Reader`。临时项目放入 3600 份小历史记录，让真实 CLI 改绑和 B 结束与列表读取自然重叠。四组变更均在请求开始后约 84–101 毫秒完成，返回列表用时约 108–128 毫秒，四组首份列表仍均为 `101`，请求前完成变更的四项对照均通过。见 `$Q/overlap.go`、`$Q/overlap.log`。此项是并发补证，前两组有固定变更时点。R15 三组共 44 项，16 项误报，28 项对照通过，主会话另行重放结果一致。
4. `catalog.go:289–306` 先取绑定，随后读历史并由 `follow/receipt_feed.go:115–145` 批量复核回执。`retainLive` 继续使用读取前的原生绑定，只重新核实回合。换绑不结束原生回合，旧来源因而仍能写入 `db.known` 并返回活跃卡片。详情的 `service.go:271–291` 另有 `follow/observed.go:45–65` 的原生绑定检查。没有观察到后续详情沿用错误活跃状态、步骤串线、历史丢失或控制权限变化。
5. 界面消费与另一个独立时序。既有 `monitor.js` 将手动项目列表存入 `archives`，历史行用 `t.live` 显示「跟随中」。周期性刷新活动摘要时没有同步这些历史行。核对主会话的 `$T/regress14/verification/ui/{check.py,observed.go,history15.log}`，其中 `observed.go:47–59` 在真实 WKWebView 已显示 Alpha 历史行后才结束唯一 Codex 回合。活动计数归零再等 3.3 秒，历史行仍为「跟随中」，进入详情和退回列表均显示「未完成」。这是列表显示后才停止的独立场景，未在窗口中注入上述在途换绑。该界面消费逻辑本轮未改动，主会话也在 R14 复现。未另起 WK 进程。

在 `$T/ev-r15-view/native` 下复现前三组。R14 对照在 `$T/ev-r14-view/native` 使用 `list14.json`、`sequence14.json`。

```sh
export PATH="$T/bridge-pack3-node:$PATH" WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune" SPECRUNE_AUTO_UPDATE=0
export GOCACHE="$(go env GOCACHE)" GOPATH="$(go env GOPATH)"
export HOME="$Q/home" TMPDIR="$T/physical-tmp"
go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/list.json" -run '^TestR15ListBinding$' ./internal/webstudio
go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/sequence15.json" -run '^TestR15ListSequence$' ./internal/webstudio
go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/overlap.json" -run '^TestR15ListOverlap$' ./internal/webstudio
```

- R15 reopened。沿用 F13。列表可向用户显示已失去绑定的任务仍在执行，已显示的历史行也可在活动清零后继续误报。直接打开详情或重新读取列表能够纠正。

### Round 15 — 2026-12-27

Diff: `ev-r15-view` 相对 `ev-r15-base`，111 份文件，647937 字节，16296 行。SHA-256 为 `04f7ab85d6398ae8d20f3612344673a296b71b27416ac5020f90545b499bb455`。审前审后 `freeze.py` 重算与冻结差异逐字节相同，候选 111 份文件摘要均通过。
Reviewer: specrune-check (evidence_r15_check)
Candidate: red
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F14, F15, F16, F17, F18, F19, F20
Reopened: F13
Checks: 核对任务原件、check.jsonl 全部引用、两仓桥接契约、候选规格、上游 v1 文档和样例重放。独立 Go 定向两组分别 6、107 个顶层通过，大小写敏感工作树一项在本卷跳过，已在主会话 `ev-r15-case.log` 核实通过。独立竞态 16 个顶层、桌面 Node 69 项、五包 go vet、296 项重放通过，见 `$Q/{f13,old,race,race-ring,node,vet,replay}.log`。交叉核对主会话原定 77 组退出码及报告，含根工程 1384 项、桌面 561 项及 3 项平台跳过、Go 717 个顶层、竞态 444 个顶层、真实 DSH 10 项和 WK 14 项。追加的失败探针及历史页 WK 证据单列于 F13。新版插件实包联调属后续任务。仓内仅追加本账本。
Promote: 活动发现、任务归属与执行事实分别核验 → `req:backend/desktop-sessions#receipt-source`。候选规格已有该约束。F13 的列表绑定复核与停止后展示仍不符合该条。

Verdict: red

第 15 轮仍为 19/20，只有 F13 重开。第十四轮的两端均停止且指针保留问题已修复。冻结候选 77 组原有与补充检查全部通过。主会话已重放本轮复审新增的 44 个场景，16 项错误和 28 项对照与检查方逐项一致。同一时间段内的三任务列表返回了从未同时成立的活动标记，真实并发写入在列表返回前已完成，下一次请求能纠正。另在原始 macOS 窗口测试环境中核实，手动进入历史页后结束原生回合，活跃数变为零再等 3.3 秒，原行仍显示「跟随中」，进入详情并返回后纠正。第十四、十五轮均可重现该界面问题。未发现跨会话控制授权变化或历史丢失。

按本轮用户授权、.specrune/workflow.md 第 2.3 节及 specrune-review，已用完追加的一轮。未修改冻结候选、未应用到产品工作树，未启动下一轮或联调。下一次应使列表和详情共用发布前的原生归属与回合校验，并让已显示的历史行随活动变化更新。用户的当前页面、选择、搜索与滚动位置应保留。

### 第 16 轮前的修复范围

2026-12-27，用户明确授权「你一直修复吧，直到完成为止」，并要求复核新版 SpecRune 内核。该授权覆盖当前工作及后续依赖的必要修复和独立复审，直至完成，无需逐轮追加。沿用现有验收条件，不降低复审标准。F13 本轮针对列表响应期间换绑、停止后仍显示「跟随中」的历史行，保留用户当前工作区、选择与访问范围。以第十五轮独立复审原件、真实窗口及全部既有检查为对照。通过后按依赖顺序联调，不在用户当前安装或上游工作树中做写入式试验。

### F13 · 历史列表与活动列表在读取完成时核对归属

- Fix15 fixed: 星环列表和详情共用原生回合、当前指针与任务目录代次检查。读取多个项目时，在返回前按项目复核先前选中的回执运行，只撤下失效来源，保留同任务的有效同伴和其它项目。单项目轮询没有新增回执查询。临时预览仍要求独立的活动或监控授权，历史读取不发现新会话。见 `native/internal/ring/catalog.go:133–150,174–186,326–344,359–496`、`ring/service.go:192–203,274–286`、`follow/observed.go:23–106`、`webstudio/ring.go:143–156`。手动打开的历史页按请求次序采纳正常返回的活动结果，原位更新当前页和抽屉内的标记，保留项目、搜索、分页、焦点、选区和滚动位置。见 `desktop/src/workflow/ring/scene/live.js:33–49`、`monitor.js:367–372,522–529,605–649`。只改隔离副本，待独立复审。
  Proof: red-first。在 `T=/private/tmp/wl-bridge.8BGlh9r7` 的 `$T/ev-fix15-view/native` 用隔离主目录、已打包服务和 `WL_TEST_RECEIPTS_CLI=$T/v1checked/bin/specrune`，先分组运行新增常设测试，见 `R=$T/regress15/impl` 的 `red-list.log`、`red-live-final.log`、`red-projects.log`、`red-wk-history.log`。为核对最终断言行号，另用第十五轮原始代码覆盖执行 `go test -count=1 -v -tags=upstream -overlay="$R/red-original.json" -run '^Test(RingNativeBindingDuringList|RingNativeTurnDuringLive|RingLiveAcrossProjects)$' ./internal/webstudio`。修前 `native/internal/webstudio/receipt_ring_turn_test.go:275` 在列表读取期间解绑、换绑均保留旧标记，恢复旧指针后再次误报。第 346、357 行保留已结束的对话、临时预览或宿主，甚至将旧回合列入新任务。第 426 行在另一项目读取期间停止回执、撤销指针、重建任务或停用项目后仍有旧来源。共 13 项失败，3 项对照通过。用原界面包运行 `TestWKWebViewRingHistory`，`ring_history_integration_darwin_test.go:14,56` 在活跃数归零后第二页 Alpha 仍为「跟随中」。见 `red-original.log`、`red-original-wk.log`。
  修后上述 16 项全部通过。第十五轮独立原件 `qa15-checked/independent/replay.py` 44 项和补充 `regress15/qa/replay.py` 80 项全部通过。WK 原始 `ui/check.py` 重放通过。新增测试曾在首次滚动后读到零，夹具改为先等选区与滚动事件就绪再解绑，保留全部断言和超时，新增解绑前滚动位置检查，随后连续三次通过。桌面两项构建、54 项场景测试、TypeScript、Prettier、Go 格式和 vet 检查通过。五包 `-tags=upstream` 顶层通过 386 项，未配置本机工具、插件包或面板的 12 项顶层及 27 项子测试跳过。四包定向 `-race` 顶层 42 项通过，无跳过。见 `$R/{upstream,race,replay-final,replay-extra-final,wk-final,wk-history-final,vitest-final}.log`、`$R/ui/final.log` 与 `$R/final.sha256`。宿主通知与会话记录为隔离夹具，尚未进行新版插件实包联调。

## 第 16 轮核验记录

2026-12-27。下文 `T=/private/tmp/wl-bridge.8BGlh9r7`，`Q=$T/check16.YdfYbw97`。已核对第 15 轮记录及 Fix15 的 Proof。修前 `regress15/impl/red-original.log` 的 13 个失败断言在 `receipt_ring_turn_test.go:275,346,357,426`，另 3 个对照通过。`red-original-wk.log` 中第二页 Alpha 在原生端停止后仍显示「跟随中」。本轮独立复跑上述 16 个 Go 子项全部通过。复跑 `qa16-checked/replay.py` 六组共 124 项全部通过，核对 `compare.py` 的修前 64 个失败及 60 个对照。原历史行停留、列表换绑和三任务交错已有修复。核对 `ev-r16-wk.log`、`ev-r16-uifix.log` 的真实窗口结果，包含打开抽屉、保持焦点和选区、解绑但总数不变的场景。本轮独立检查未另启动 WK。

- F1 R16 verified。真实 CLI 双会话中，排除待确认指针并保留同伴。见 `TestReceiptCLIBindingsAndUpstream`、`TestPendingReceiptAppearsDuringRead`。
- F2 R16 verified。同代重叠冲突、信号缺失、已退出代次、同一实体的别名、满额交接和连续订阅均通过。见 `TestReaderRejects*`、`TestSubscription*Alias*`、`TestReceiptDirectHistory*`。
- F3 R16 verified。工作台读服务返回后停止、原位等长损坏、撤权与写入确认均通过，见 `TestStudioReceiptRealLateStop`、`TestReaderDetectsPreservedModTime`、`TestStudioReceiptPublication`。下述星环活动列表沿用 F13。
- F4 R16 verified。工作台、浮窗、星环裁剪前缀和同任务其他来源变化均撤回过期投影。见 `TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients`。
- F5 R16 verified。`TestStreamsRepeatBindOnlyRefreshesBinding` 和真实 CLI 的重复启动保留同一运行，心跳到期不延长。
- F6 R16 verified。`TestReceiptTaskAliasRequiresSameDirectory` 通过。独立测试所在卷跳过的 `TestReaderDistinctCaseWorktrees` 在主会话 `ev-r16-case.log:171` 通过。
- F7 R16 verified。`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole` 和 `receiptRoles.test.mjs` 按完整工作流识别实现、评审、回修。
- F8 R16 verified。`TestStreamsUnscopedResultsLeaveStageIntact` 和桌面角色回放保留已知终态，无阶段结果不恢复旧游标。
- F9 R16 verified。`TestLiveSelection*` 中空闲指针不能维持自动选择，存活来源和显式受管范围保留。
- F10 R16 verified。`receiptRoles.test.mjs`、`observedRounds.test.mjs` 覆盖跨阶段复审、并列和混合历史，保留有独立证据的结论。
- F11 R16 verified。`TestRingHistorySurvivesProjectSwitch` 核实切回项目可复用仍获授权的历史标识，撤权与重建失效。
- F12 R16 verified。按回执优先范围检查 `TestRecreatedTaskRequiresFreshBinding`、`TestObservedFeedNeedsReceipts` 和 `TestReceiptHistoryReplacedDirectory`，旧端无法选择同名新任务。
- F14 R16 verified。`TestReceiptTemporaryScopeRequiresIndependentActivity`、`TestReceiptRingDropsLateScopeResponse`、`TestReceiptRevocationCancelsInFlightReaders` 覆盖临时范围与迟到投影。
- F15 R16 verified。`TestReceiptVisitsThroughWorkflowHost`、`TestReceiptVisitHasHostButNoConversation` 核实两端只读说明与空消息。
- F16 R16 verified。`TestObservedProjectLinkHistory`、`TestObservedReceiptReturnsToTask` 及主会话 `ev-r16-{legacy,external,concurrent,relay018,four,realv1}.log` 核对旧版静态回退、项目链接失效、有回执换绑和独立手动接力。
- F17 R16 verified。`TestReceiptRingReleasesTemporaryProjects`、`TestReceiptRingHistoryLifetime` 覆盖临时观察退出、名额释放与历史授权。
- F18 R16 verified。`TestReceiptBindingIntegrity`、`TestStreamsSameTaskRebind`、`TestStreamsRetainedBindingEvidence` 覆盖恢复旧指针与窗口裁剪。沿用第 12 轮同一原物移回后可能先静态至下一次心跳的边界。
- F19 R16 verified。`TestReaderRepository*` 核实关联主仓丢失、替换、恢复及停止水位。
- F20 R16 verified。`TestReceiptOrderAcrossSources` 与 `receiptOrder.test.mjs` 核实同毫秒的独立来源并列、同一快照按序号排序。

### F13 · major · native/internal/follow/workspace.go:99,129,165、native/internal/ring/catalog.go:389,402–408,445–455

Evidence: `prd.md:18–21,32,34`、`design.md:5` 和候选 `.specrune/spec/backend/desktop-sessions.md:67,75,89` 要求在耗时读取后复核各来源，停止后清除活跃展示。星环 `live` 会在两端依次停止后只列出先停止的一端。这一组合在整个请求期间从未成立。

1. `$Q/direct.go:103–226` 直接使用正式 `receipts.Reader`、真实 v1 CLI、合成宿主通知，无读取包装或回调。给最后读取的项目放入 3,200 份独立的归档任务文件，预热两次并确认两端活跃。单项目用同一任务的 Codex 回合 A 和 Pi 或 OpenCode 回执 B。双项目用不同工作树的 Pi 与 OpenCode，交换两端次序。开始正常 `live` 请求 15 毫秒后由 CLI 停止 B，再结束 A。按 A、B 排列只可能是 `11 → 10 → 00`。四次变更均在约 38–67 毫秒完成，约 125–169 毫秒返回的首次列表却都是 `01`，下一次均为 `00`。请求前完成两次停止的四项对照全部正确，见 `$Q/direct.log`。
2. `$Q/detail.go:211–272` 重放相同八项，在下一次活动轮询前按原标识打开详情并读取历史列表。四项并发均重现，详情及历史行此时已经 `Live=false`，当前步骤为空。单项目仍有 Codex 的 2.3 历史。四项提前停止对照正常。见 `$Q/detail.log`。该组和第一组覆盖同一行为。
3. `$Q/recheck.go:113–246` 在两个小项目上保留正式读取器和订阅，仅在复核 A 时控制写入时点，此时 B 已读两次。独立 Reader 分别确认 `11 → 10 → 00`。交换两端后，B 先停止再停 A、仅停 B、先停 B 再停原生同伴三类共六项仍显示 B。未变、只停 A、提前停两端共六项对照均通过。见 `$Q/final-recheck.log`。初版混合用例用错任务名，在准备阶段被拒。改由 CLI 绑定实际任务后重跑全组，前两类结果未变。
4. `Feed.catalog` 在扫描任务目录前读取回执，扫描后继续使用先前的匹配结果。`activeProjects` 认为最后一个目录的回执仍然有效，跳过该项目以及单项目的复核。原生端另用当前回合重验，回执端无该游标，直接进入活跃列表。`desktop/src/workflow/ring/scene/monitor.js:522–529,539–543` 使用此次返回的任务集合刷新活动和历史行。应在耗时读取完成后核对所有已选来源，避免后一次复核期间的变动与先前结果拼成从未同时存在的活跃组合。未观察到历史丢失或控制权限变化。

在 `$T/ev-r16b-view/native` 下执行以下命令。临时项目独立，使用集成提交的本机测试 CLI。三个 overlay 均只添加一个独立测试文件。

```sh
export PATH="$T/bridge-pack3-node:$PATH" TMPDIR="$T/physical-tmp" WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune" SPECRUNE_AUTO_UPDATE=0
export GOCACHE="$(go env GOCACHE)" GOPATH="$(go env GOPATH)"
export HOME="$Q/home"
go test -tags=upstream -count=1 -p 1 -overlay="$Q/direct.json" -v -run '^TestR16Direct$' ./internal/webstudio
go test -tags=upstream -count=1 -p 1 -overlay="$Q/detail.json" -v -run '^TestR16Detail$' ./internal/webstudio
go test -tags=upstream -count=1 -p 1 -overlay="$Q/recheck.json" -v -run '^TestR16Reverse$' ./internal/webstudio
```

- R16 reopened。沿用 F13。第十五轮历史列表和历史页原例已通过。活动列表仍可在单根及多根读取期间遗漏停止，下一次刷新可纠正。

### Round 16 — 2026-12-27

Diff: `ev-r16b-view` 相对 `ev-r16b-base`，116 份文件，675343 字节，17060 行。SHA-256 为 `04a1ff3755d8dfbe9785d37d1d96dcacec011dd427d66bfb25acb39ba28a6094`。审前审后重算与冻结差异及 116 份逐文件摘要均相同。相对上一轮的十份变更见 `delta15.diff`。
Reviewer: specrune-check (evidence_r16_check)
Candidate: red
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F14, F15, F16, F17, F18, F19, F20
Reopened: F13
Checks: 已读真实任务原件、检查清单全部引用、冻结规格、两仓桥接文档与上游 v1 规则。两份上游原生样例重放通过，标准样例与候选逐字节相同。独立 Go 定向两组分别通过 10、130 个顶层用例，另有一项卷条件跳过已核实专用环境通过。定向竞态 28 项、Node 69 项、界面 4 项、五包 vet 与上轮 124 项重放通过，见 `$Q/{f13,old,race,node,vitest,vet,replay}.log`。独立新增反例单列于 F13。交叉核对主会话 87 组最终状态，根工程 1384 项、桌面 562 项及 3 项平台跳过、Go 上游 720 项、竞态 447 项、DSH 10 项、窗口组 15 项含一项无界面联动。开发版 Goal 前台首次退出，原配置复跑通过，未当成 App 断言失败。新版插件实包联调属于后续任务。仓内仅追加本账本。
Promote: 分开核实活动发现、任务归属和执行事实 → `req:backend/desktop-sessions#receipt-source`。候选已有约束，F13 仍未满足耗时读取后的逐来源核验。

Verdict: red

第 16 轮复核 19/20，F13 重开。主会话重新核对冻结的 116 份文件、87 组最终结果和未覆盖项，工作树基准无漂移。独立的慢目录测试用正式 Reader 和真实 CLI，主会话复跑时两个来源均在请求后 40–65 毫秒内结束，活动列表在 127–160 毫秒后返回，4/4 仍仅显示最早停止的一端。4 项提前停止对照正常。主会话另复跑跨根 12 项，6 项失败。将排列扩至三项目、两种原生同伴、两种宿主次序，在回执复核期间触发指针切换或结束，84 项里 40 项错误。具体修前原件在 `$T/regress16/qa` 与 `$T/regress16/*-red.log`。

依照 2026-12-27 用户的持续修复授权继续。仅修 F13。目标是从同一次读取中选取曾同时有效的归属，任何耗时扫描后都检验所有选中来源，保留有效同伴，覆盖单项目及跨项目的两种先后顺序。未经独立核验的候选不应用到用户工作树。

### F13 · 星环在耗时读取后共同核对各项目的活动来源

- Fix16 fixed: 星环在目录和会话记录读取完成后，复核所有已选回执运行、原生回合、绑定指针、任务目录与授权。跨项目再确认一次，发现来源失效后再复核剩余集合，后续每轮至少减少一个来源或回合。列表直接采用核对结果，保留有效同伴，清除失效回执的活动标签及缓存。历史列表只保留先前确认的活动。复核只打开已选指针并复用回执缓存，单项目无回执且无回合游标时沿用刚读到的绑定。见 `native/internal/ring/inventory.go:18–196`、`ring/catalog.go:136–174,288–451`、`ring/service.go:192–203`、`follow/observed.go:50–93` 和 `follow/receipt_source.go:142–146,169–198`。仅修改隔离候选，待独立复审。
  Proof: red-first。在 `T=/private/tmp/wl-bridge.8BGlh9r7` 的 `$T/ev-fix16-view/native` 执行 `go test -count=1 -tags=upstream -v -run '^TestRingInventoryDuring' ./internal/webstudio`。修前 `native/internal/webstudio/receipt_ring_inventory_test.go:65,70,139` 共 6 项失败，回执先于原生回合停止后活动列表独留 Pi，历史行仍标为活跃，跨项目复核时停止或重启仍保留旧宿主。见 `$T/physical-tmp/fix16-red.HLl7l7Pe`。用修前覆盖层重复确认 6 项全红，见 `P=$T/physical-tmp/fix16-final.jwfUtyF8` 的 `pre.json` 和 `pre.log`。最终日志在 `R=$T/physical-tmp/fix16-confirmed.bziVEfeT`。新增回归 6 项全过，随机顺序再跑 6 轮通过，见 `green.log`、`repeat.log`。执行 `python3 "$T/regress16/qa/replay.py" "$PWD" all`，修前 192 项中 102 项失败，修后全部通过。含正式 Reader、真实 v1 CLI 与 3,200 份归档文件的首次活动列表及随后详情，以及三项目和五项目连续停止。见 `$T/regress16/*-red.log`、`$R/qa.log`。
  原外部重放中的 `list` 和 `sequence` 固定要求两次回执读取。中间版本 24 项因第三次复核中断，见 `$T/physical-tmp/fix16-previous.vEP1HK7E`。最终版执行原 `python3 "$T/qa16-checked/replay.py" "$PWD" list sequence` 共 36 项，其中 16 项通过，20 项因已选来源撤下后的第三次复核中断，见 `$R/original-counts.log`。主会话仅在外部副本放宽发生变化时的次数上限至 3，稳定场景仍严格为 2，业务断言和注入时点不变，见 `$T/regress16/previous/read-count.diff`。执行 `python3 "$T/regress16/previous/replay.py" "$PWD" all`，首次有 1 项在创建夹具时 `hook-serve` 退出码为 3，尚未创建读取器。第二次有 1 项未形成要求的交叠，变更耗时 226 ms，列表在 129 ms 时已返回。第三次串行全量 124 项通过，见 `$R/{previous,previous-rerun,previous-final}.log`。核对主会话 `$T/ev-r17b-view` 的六文件摘要一致，六组 124 项逐组通过，见 `$T/ev-r17b-{list,sequence,overlap,liveturn,early,lateowner}.log`。
  中间版监控预热的重复检查触发原有开销断言，见 `$P/warm-red.log`、`$P/race.log`。保留原监控测试和阈值，取消时舍弃整批候选。修后预热、九会话与取消测试连续两轮通过。`go test -count=1 -tags=upstream ./internal/{ring,follow,webstudio} -run 'Test(Ring|Receipt|Live|Registered|Temporary|Observed|Monitor|WarmMonitor|ReadOnly|Studio)'` 以及加 `-race` 各 90 项通过，无跳过。三包 go vet、6 份 Go 文件 gofmt 和摘要核对通过，见 `$R/{warm,target,race,vet,gofmt}.log`、`$R/final.sha256`。使用模拟宿主通知和日志，未进行新版插件实包联调。

## 第 17 轮核验记录

2026-12-27。下文 `T=/private/tmp/wl-bridge.8BGlh9r7`，`Q=$T/check17.CtcFtrLC`，`A=$T/qa17-checked`。先按真实账本复核 F1–F20。第 16 轮 F13 的 Fix16 有修前行为证据，`$A/impl/permanent-red.log` 中 `native/internal/webstudio/receipt_ring_inventory_test.go:65,70,139` 共六项在活动列表、历史状态和跨项目停止或重启处失败。冻结候选上独立重跑 `TestRingInventoryDuring*` 及原生回合、绑定、存活同伴与多根共 8 个顶层用例、36 个子项全部通过。

独立执行 `python3 "$A/replay.py" "$T/ev-r17b-view/native" all` 和 `python3 "$A/previous/replay.py" "$T/ev-r17b-view/native" all`，按用例名与两套修前原件逐项比较。第一套修前 102 项失败及 90 项对照，修后 192/192 通过。第二套修前 64 项失败及 60 项对照，修后 124/124 通过。核对 `$A/original`、`previous/read-count.diff`、`previous/recheck-red`，两份外部脚本仅在撤下来源时允许第二或第三次读取。稳定断言仍为两次，修前重跑这两组仍为 12 项失败、24 项通过。详见 `$Q/{f13,replay,previous,final-compare}.log`。

- F1 R17 verified。`TestReceiptCLIBindingsAndUpstream`、`TestPendingReceiptAppearsDuringRead` 核对待确认指针、双会话隔离与有效同伴。
- F2 R17 verified。`TestReaderRejects*`、`TestSubscription*Alias*`、`TestReceiptDirectHistory*` 覆盖同代冲突、代次退出、别名连续授权及满额交接。
- F3 R17 verified。`TestStudioReceiptPublication`、`TestStudioReceiptRealLateStop`、`TestReaderDetectsPreservedModTime` 核对工作台迟到响应、撤权与等长更正。
- F4 R17 verified。`TestReceiptClippedBeforePublication`、`TestReceiptFactsAcrossClients` 检查三处投影的窗口裁剪和来源变更。
- F5 R17 verified。`TestStreamsRepeatBindOnlyRefreshesBinding` 和真实 CLI 的重复启动保留同一运行及原心跳截止时间。
- F6 R17 verified。`TestReceiptTaskAliasRequiresSameDirectory` 通过。独立定向组所在卷跳过的 `TestReaderDistinctCaseWorktrees` 在主会话 `ev-r17b-case.log:171` 通过。
- F7 R17 verified。`TestReceiptCLITDD`、`TestProjectWorkflowDeterminesReceiptRole`、`receiptRoles.test.mjs` 核对项目工作流及实现、评审、回修归属。
- F8 R17 verified。`TestStreamsUnscopedResultsLeaveStageIntact` 和角色回放核对无阶段结果与已知终态。
- F9 R17 verified。`TestLiveSelection*` 核对空闲指针、有效同伴、显式监控及历史权限的分离。独立活动在读取中消失的情况归入 F14。
- F10 R17 verified。`observedRounds.test.mjs`、`receiptRoles.test.mjs` 核对跨阶段复审、并列及混合历史。
- F11 R17 verified。`TestRingHistorySurvivesProjectSwitch`、`TestRingHistoryTransfersOnlyRegisteredIdentities` 保留连续授权下的登记历史标识，撤权或重建后失效。
- F12 R17 verified。`TestRecreatedTaskRequiresFreshBinding`、`TestObservedFeedNeedsReceipts`、`TestReceiptHistoryReplacedDirectory` 验证重建后必须重新绑定，旧端历史不能恢复自动选择。
- F13 R17 verified。上述两套重放含正式 Reader、真实 CLI 和 3,200 份归档文件的单根与多根停止次序、列表首帧及随后详情。先停 B 再停 A 时没有独留 B，三根、五根及连续换绑亦通过。此处按原例核验任务执行来源。提供临时目录权限的独立活动另见 F14。
- F15 R17 verified。`TestReceiptVisitsThroughWorkflowHost`、`TestReceiptVisitHasHostButNoConversation` 核实宿主说明和空消息。
- F16 R17 verified。依照回执优先的确认范围，核对 `TestObservedProjectLinkHistory`、`TestObservedReceiptReturnsToTask` 和主会话旧版、并发、独立手动接力及真实 v1 日志，旧端仅保留已授权的静态浏览。
- F17 R17 verified。`TestReceiptRingReleasesTemporaryProjects`、`TestReceiptRingHistoryLifetime` 核对临时名额释放与登记历史存续。
- F18 R17 verified。`TestReceiptBindingIntegrity`、`TestStreamsSameTaskRebind`、`TestStreamsRetainedBindingEvidence` 核对旧指针恢复、重绑及裁剪界限。
- F19 R17 verified。`TestReaderRepository*` 核对关联主仓丢失、替换、恢复与停止水位。
- F20 R17 verified。`TestReceiptOrderAcrossSources`、`receiptOrder.test.mjs` 核对同毫秒独立来源并列及同一快照内按序号排序。

### F14 · blocker · native/internal/webstudio/ring.go:131–155、native/internal/ring/catalog.go:366–376、native/internal/ring/inventory.go:89–134、native/internal/webstudio/launcher_watch_read.go:129–133,157–166

Evidence: `prd.md:18–21,31,34` 和候选 `.specrune/spec/backend/desktop-sessions.md:75–79,89` 要求临时项目有独立可信的活动来源，耗时读取后逐一核对。原有 `TestReceiptTemporaryScopeRequiresIndependentActivity`、`TestReceiptRingDropsLateScopeResponse`、`TestReceiptRevocationCancelsInFlightReaders` 通过。但在有效 v1 回执仍存在、独立授权项目根的最后一个活动已结束或移至新根时，星环和浮窗仍能返回临时项目内容。三份独立 Go 覆盖层使用隔离的合成日志和真实 CLI，Pi 原生活动与回执会话身份不同。

1. `$Q/relayroot.go:126–254` 使用正式 Reader，不包装读取或注入回调。未登记、未显式监控的同一工作树有 3,200 份归档任务。Pi 子目录活动提供根，Pi 或 OpenCode 回执提供步骤。星环活动列表请求开始 20 ms 后先停独立 Pi，再停已绑定的 Codex。独立扫描确认原生活动依次为 `codex,pi → codex → 空`，在约 21–23 ms 时已全部结束。约 119–128 ms 时返回的首帧仅留下回执端，立即打开详情已拒绝，下次活动列表为空。仅有 Pi 独立授权时也重现。共 4/12 失败，提前停止、显式监控、仍有任一活动的 8 个对照通过。见 `$Q/relayroot.log`。
2. `$Q/launcher.go:127–250` 在正式工作流服务产生结果后暂停返回，通过 `watchActiveLauncher` 的发布回调检查首次投影。分别结束提供根的 Pi、Codex、DSH，或在 Pi 工作目录创建更近的项目根。独立扫描确认原根已不在授权集合后放行，两个回执宿主各四项仍返回 `temporary=true`、`active`、步骤 2.1、一次访问和来源，约 1.14 秒后才清空。共 8/14 失败，显式监控、同根另有活动、直接停止回执的 6 个对照通过。见 `$Q/launcher.log`。
3. `$Q/lastgrant.go:126–314` 保留原始活动发现结果，在最后一次发现返回后、目录与回执复核前结束独立 Pi 活动。两个宿主的冷热任务详情、工作流、任务文档、只读会话说明、监控文档、预热、步骤与轨迹共 18 项仍成功，下次请求全部拒绝。两个文档入口均返回合成 PRD 标记 `R17-marker`。会话接口仅返回说明，预热仅成功返回，未观察到实际对话或控制权限。当前项目或最近项目仅有历史权限时，另 4 项首次活动列表仍有记录，随后活动为空且合法的静态历史可读。共 22/32 失败，显式监控、独立同伴、提前停止、直接停止回执、在该时点结束 Codex 授权的 10 项对照通过。另独立运行 `TestRegisteredRingWithoutReceipts` 等 6 项登记、撤权与静态权限检查均通过。见 `$Q/{lastgrant,registered}.log`。
4. 星环在发现时把无回合游标的独立授权折为 `RequiresTurn` 布尔值。目录读取后只复核留下的原生回合、任务及回执，无法识别当初提供根的独立活动已经消失。`ring/service.go:132–142,266–288` 和 `ring/step_dialogue.go:96–129` 的临时权限复核仍依赖这次活动发现。浮窗由 `webstudio/launcher_activity.go:145–197` 周期发现授权，读服务返回及缓存复用路径只复核回执。主会话另在最终回执读取入口结束授权，核对 `$T/regress17/pre/end-trial2.log` 亦有 8/10 失败。各入口应在耗时操作后、返回内容前确认仍有独立来源指向同一实体根，保留仍有效的显式授权、其他活动与已登记历史权限。

在 `$T/ev-r17b-view/native` 执行以下命令可复现。三份覆盖层各自只添加独立测试文件。

```sh
export PATH="$T/bridge-pack3-node:$PATH" TMPDIR="$T/physical-tmp" WL_TEST_RECEIPTS_CLI="$T/v1checked/bin/specrune" SPECRUNE_AUTO_UPDATE=0
export GOCACHE="$(go env GOCACHE)" GOPATH="$(go env GOPATH)"
export HOME="$Q/home"
go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/relayroot.json" -run '^TestR17RelayRoot$' ./internal/webstudio
go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/launcher.json" -run '^TestR17LauncherGrant$' ./internal/webstudio
go test -p 1 -count=1 -tags=upstream -v -overlay="$Q/lastgrant.json" -run '^TestR17LastGrant$' ./internal/webstudio
```

- R17 reopened。沿用 F14。临时预览的独立来源在读取期间失效后，仍可发布依赖已撤销权限的内容。

### Round 17 — 2026-12-27

Diff: `ev-r17b-view` 相对 `ev-r17b-base`，118 份文件，685391 字节，17381 行，SHA-256 为 `22b4f3c3b772f26119ab27794c8e95d73bd08b6aabb073d5a532440487f554e7`。审前审后逐文件摘要与重新生成的差异均一致。与上轮相比的六份变更见 `delta16.diff`。
Reviewer: specrune-check (evidence_r17_check)
Candidate: red
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F15, F16, F17, F18, F19, F20
Reopened: F14
Checks: 真实任务材料、检查清单各引用、冻结规格、两仓桥接文档与上游回执样例均已核对。独立重放两个宿主样例、标准样例和两组 192、124 项，定向 Go 三组通过 8、129、6 个顶层用例，另有一项卷条件跳过已核对专用环境通过。竞态 36 项、Node 69 项及五包 vet 通过。见 `$Q/{upstream,f13,old,registered,race,node,vet,final-compare}.log`。核对 Goal 衔接版本的源码摘要，使用 `$T/regress16/source/package/specrune` 运行 `measure.py` 两轮。1、3、5 根各 40 次稳定读取均未增加 CLI 调用，停止时仅变化项目调用一次。两轮中位耗时依次为 3.64/12.58/20.60 ms 和 3.29/12.39/22.14 ms。见 `$Q/measure.log`。交叉核对主会话 92 组最终结果，含根工程 1384 项、桌面 562 项及 3 项平台跳过、Go 上游 722 项、竞态 449 项、DSH 10 项及窗口组 15 项。启动切换时的 ResizeObserver 提示已在撤销全部差异的基线复现，核对 `$A/retries/control-click.log`，本轮未另开 WK。真实客户端安装和联调归后继任务。新反例见 F14。本轮仓内仅追加本账本。
Promote: 临时活动根与任务回执须分别核对 → `req:backend/desktop-sessions#receipt-source`。候选已有相应约束，F14 尚未满足。

Verdict: red

主会话复核第 17 轮，2026-12-27。F13 检验通过。重新打开 F14。临时项目的读取许可来自监控范围或独立的本机活动，不能由仍未到期的工作流回执自我延续。独立活动在慢读取时结束后，原先的返回值仍可带有任务、实时步骤或已读取的合成文档。再读会拒绝。此处没有对话写入或控制授权。

用正式读取器、真实 CLI 和打包服务重放检查者的 12、14、32 个场景，分别复现 4、8、22 个错误。再用同一回执配合独立 Pi、两代 OpenCode、Codex 和 DSH 的原生格式，在目录扫描、浮窗投影、最终活动查询和最后读取回执的阶段撤销授权。扩展的 84、48、64、100 个场景分别复现 40、16、44、80 个错误。总计 354 项，214 项失败，140 项正常。含提前结束、仍有独立来源、只剩历史权限、子目录成为独立项目等对照。修前脚本和原件在 `$T/regress17/{qa,pre}`，见验收记录。复核发生在隔离副本。118 个文件尚未写入工作树。

依照用户持续修复到完成的授权继续。围绕同一授权条件统一复核活动列表、历史、临时读取与浮窗的返回。不得让回执、近期记录、旧的会话指针替代独立的实时来源。保留仍有效的其它来源与可浏览历史。

### 第 17 轮后主会话的修前交叉验证

### F14 · blocker · native/internal/webstudio/launcher_watch.go:145–162

- R17 open 补充。第 17 轮只读副本中，临时项目在投影结束、实际交付以前终止一端时，刚撤销的会话有机会借另一端的目录许可保留其访问记录。组合两个 Codex、两个 DSH、两种跨端次序，在两端都确实交付步骤 2.1、2.3 后分别停止或解绑其中一个，另有不变和双停对照。修前 24 项中 20 项红灯，四组不变对照均绿。中间版改为核对本机来源后，仍有 8 个仅解绑的场景在首帧漏掉另一端。每次均核对原始两个步骤已存在，保留来源不得继承离开的步骤。

Evidence: 验收 2、4，候选 `req:backend/desktop-sessions#receipt-source`。修前可用 `python3 "$T/regress17/peers/run.py" "$T/ev-r17b-view/native"`，详见 `peers/{strict-old,strict-c}.log`。

### F13 · major · native/internal/webstudio/launcher_watch_read.go:130–131,160–161 与 launcher_watch.go:145–162

- R17 reopened 补充。第 17 轮已经验证星环，浮窗在投影交付前遇到 Pi 或 OpenCode 停止时仍可能把另一端的有效活动一并清掉。合成 v1 窗口与真实打包服务初始显示 2.1、2.3，停止任一端后，首份完整返回是 chat，当前步骤为空。两种宿主次序、显式和临时根均出现。第 17 轮原件与第一版修复副本各有 8/16 红灯，不变和双停对照全部通过。本次属于同一个按来源撤销的问题。不得让撤销的端残留，也不能在有合法存续端时退回无步骤状态。

Evidence: 验收 4，候选 `req:backend/desktop-sessions#receipt-source`。使用 `python3 "$T/regress17/joint/run.py" "$T/ev-r17b-view/native"`，见 `joint/{solo-old,solo-d}.log`。均为本轮修复期间的自测，不计作独立复审。

### F14 · 独立活动失效时撤下实时内容，保留仍有权查看的历史

- Fix17 fixed: 星环和浮窗分别核对目录权限、任务绑定与活动来源。保留本轮已观察的 Pi、两代 OpenCode、Codex 和 DSH 本机回合，按原存储、会话、回合、工作目录及最近项目复核。星环在清单和最后一次回执读取后确认授权。历史列表和详情只复核已选来源，失去实时权限时清除标记。浮窗在首次绑定、缓存复用、投影交付与重新发布前核对来源、原工作树和任务目录身份，撤下停止、解绑或被替换的贡献。见 `native/internal/evidence/activity.go:124–213`、`evidence/relay_activity.go:30–109`、`webstudio/ring.go:114–153`、`ring/catalog.go:347–448`、`ring/inventory.go:42–208`、`ring/service.go:145–170,218–328`、`ring/monitor_warm.go:26–41`、`webstudio/launcher_activity.go:82–150` 和 `webstudio/launcher_watch.go:34–57,159–216`。已补 `req:backend/desktop-sessions#receipt-source`。仅修改隔离候选，待独立复审。
  Proof: red-first。在 `T=/private/tmp/wl-bridge.8BGlh9r7` 的 `$T/ev-fix17-view/native`，使用隔离用户目录、打包工作流服务及 `WL_TEST_RECEIPTS_CLI=$T/v1checked/bin/specrune`。先执行 `go test -count=1 -tags=upstream -v -run '^Test(Ring|Launcher)ActivityGrant$' ./internal/webstudio`，12 项中 9 项失败、3 项对照通过。其后分别先复现同宿主另一会话留下旧访问、提前失权仍调用投影一次和同名重建后仍返回旧步骤 2.3。见 `R=$T/physical-tmp/fix17.dbX4GEpm` 的 `red.log`、`peer-red.log`、`early-binding-red.log` 和 `recreated-red.log`。用 `go test -count=1 -tags=upstream -v -overlay "$R/before.json" -run '^Test(Ring|Launcher)ActivityGrant' ./internal/webstudio` 把最终断言与修前实现重放。`native/internal/webstudio/receipt_authority_test.go:115,136,151,157,206,249,284` 重现临时内容、历史标记、浮窗来源和失效步骤残留。含下方 F13 共 18 项，14 项红灯、4 项有效对照。撤去覆盖层后 18 项全过。见 `final-red.log` 和 `permanent-final.log`。执行 `python3 "$T/regress17/qa/run.py" "$PWD" cache '/^pi$/^pi$'` 与 `late '/^pi$'` 共 29 项，使用正式读取器和实际 CLI。再执行 `python3 "$T/regress17/peers/run.py" "$PWD"` 和同目录的 `recreate/run.py`，各 24 项通过。见 `$R/final-{cache,late,peers,recreate}.log`。

### F13 · 浮窗首次完整投影保留仍有效的同伴

- Fix17 fixed: 浮窗直接采用本轮导航选中的绑定，区分相同会话键的不同回执运行。初次投影失效时，先核对原有来源，只有来源减少且仍有有效同伴时才重新投影。重试限于原任务代次及存续的原始绑定。双方都撤销时清空结果。正常路径不增加回执查询。见 `native/internal/follow/observed.go:24–51`、`follow/upstream.go:83–166`、`webstudio/launcher_watch.go:61–82,183–214` 和 `webstudio/launcher_watch_read.go:65–157,181–190`。仅修改隔离候选，待独立复审。
  Proof: red-first。在上述环境中先执行 `python3 "$T/regress17/joint/run.py" "$PWD"`，16 项中 8 项错误退回空白状态。常设 `go test -count=1 -tags=upstream -v -run '^TestLauncherActivityGrantReceiptPeers$' ./internal/webstudio` 在停止一端、同键重启和 Codex 同伴三种情况下只调用一次投影并返回 chat。双停对照通过。将停止事件时间调整为实际撤销时刻以保持窗口有序，按最终断言再对照原实现，`native/internal/webstudio/receipt_authority_test.go:355` 仍为同三项失败。见 `$R/joint-red.log`、`joint-permanent-red.log`、`joint-original-red.log` 和 `final-red.log`。修后四项常设和 `joint/run.py`、`hybrid/run.py` 各 16 项均通过，见 `permanent-final.log`、`final-joint.log` 和 `final-hybrid.log`。
  共同检查。上述常设及 Pi、OpenCode 游标测试使用 `-count=3 -shuffle=on` 再跑三次通过。`go test -p 1 -tags=upstream -count=1 -v ./internal/{evidence,follow,upstream,webstudio,ring}` 共 394 个顶层测试通过，12 个顶层及 27 个子项因依赖本地安装或专用环境跳过。四个改动包加 `-race -run 'Test(Activity|NativeRelay|OpenCode|Pi|Ring|Receipt|Live|Registered|Temporary|Observed|Monitor|WarmMonitor|Launcher|Studio)'` 定向运行 143 个顶层测试均通过，无跳过。五包 `go vet -tags=upstream`、17 个 Go 文件 `gofmt -l` 和 18 个候选文件摘要核对通过。见 `$R/repeat-final.log`、`final-{go,race,vet}.log`、`go-status.log`、`gofmt-final.log`、`final.sha256` 和 `verify-final.log`。本次使用隔离日志和临时数据库，未更改本机安装，完整外部矩阵由主会话另记。

## 第 18 轮核验记录

2026-12-27。以下 `T=/private/tmp/wl-bridge.8BGlh9r7`，`E=$T/qa18-checked`。按本轮限制只读冻结源码、差异及留存证据，以轻量脚本独立比对。未运行测试、构建、宿主或窗口。下列通过和失败数字均来自既有日志。

逐段对照真实账本、Fix17 的两条 Proof 和最终常设断言。`$E/proof/final-red.log` 对同一组 18 项报 14 项失败、4 项对照通过。`permanent-final.log` 对应 18 项通过，`repeat-final.log` 有三次打乱顺序的复验。核对 `receipt_authority_test.go:115,136,151,157,206,249,284,355` 及 `proof/final.sha256` 对应的 18 份候选输入。五包记录为 394 项顶层通过、12 项顶层跳过，定向竞态 143 项通过。

另按分组和完整子项名配对 15 组 684 项。修前 372 项失败和 312 项对照，修后同名 684 项通过。独立核对原生授权 30 项、释放及迟到结果 100 项。对照 `$T/qa17-checked/{baseline,previous/baseline}` 与 `$E/other` 的重放，前两轮分别由 102、64 项失败变为 192/192 和 124/124 通过。重叠时序以成功进入目标区间的记录为准，未进入区间的尝试不计通过。

- F1 R18 verified。`follow/receipt_pending.go` 和会话确认路径隔离待确认绑定，核对 `TestPendingReceiptAppearsDuringRead` 和双会话 CLI 断言。
- F2 R18 verified。`receipts/reader.go` 按重叠事件及代次校验窗口，订阅交接保留连续观察的水位。核对同代冲突、别名和容量边界用例。
- F3 R18 verified。工作台交付时复核读取版本，核对 `TestStudioReceiptPublication`、`TestStudioReceiptRealLateStop` 及保留修改时间的等长更正。
- F4 R18 verified。`follow/receipt_feed.go:115–140` 核对来源及版本，`TestReceiptClippedBeforePublication` 覆盖交付前裁剪。
- F5 R18 verified。`receipts/state.go` 中同运行重复绑定不延长心跳。核对 `TestStreamsRepeatBindOnlyRefreshesBinding`。
- F6 R18 verified。任务别名需指向同一实体目录，核对别名与区分大小写卷的专用记录。
- F7 R18 verified。`follow/receipt_workflow.go` 与 `reviewSteps.ts` 按项目指南解析角色，核对 TDD、评审和回修断言。
- F8 R18 verified。无阶段的结果不能恢复旧步骤，核对 `TestStreamsUnscopedResultsLeaveStageIntact` 和终态回放。
- F9 R18 verified。`TestLiveSelection*` 对照有效同伴、空闲指针和授权范围，实时选择与历史浏览分离。
- F10 R18 verified。`reviewReplay.ts`、`observedRounds.test.mjs` 与角色回放覆盖跨阶段、同刻并列及混合历史。
- F11 R18 verified。`ring/service.go` 在切换项目时保留连续登记的历史标识，核对切换、撤权及重新登记对照。
- F12 R18 verified。核对 `TestRecreatedTaskRequiresFreshBinding`、重建后历史及旧版降级，目录同名不足以恢复绑定。
- F13 R18 verified。星环的历史及活动复核见上述 192、124 项。浮窗 `launcher_watch_read.go:65–157,181–190` 与 `launcher_watch.go:61–82,183–214` 按原运行缩小来源后再投影。`TestLauncherActivityGrantReceiptPeers` 修前停止、同键重启和原生同伴三项均在第 355 行返回 chat、一次调用、空步骤，双停对照通过。修后四项通过，前面三项首份完整结果仅留 2.3，覆盖两种次序、临时和显式根的 joint、hybrid 各 16 项也通过。
- F14 R18 复核 Fix17。独立原生活动失效、最后查询期间撤权、缓存重用、同名重建、历史仍可读但清除实时标记及同伴逐一解绑均有修前和修后对照。下文另列浮窗重新发布已缓存项目时遗漏的运行身份。
- F15 R18 verified。核对 `TestReceiptVisitsThroughWorkflowHost` 和 `TestReceiptVisitHasHostButNoConversation`，会话只提供宿主说明。
- F16 R18 verified。核对项目链接变化、旧版与手动接力记录。自动跟随依赖 v1，已授权静态任务仍可浏览。
- F17 R18 verified。核对 `releaseLive`、历史刷新、临时项目及上述 100 项释放与迟到返回。
- F18 R18 verified。核对 `consistentBinding`、指针恢复、同任务重绑及已裁剪证据的边界。
- F19 R18 verified。`receipts/reader_repository.go` 在信号未变时仍核对关联主仓，核对丢失、替换、恢复和停止水位。
- F20 R18 verified。`receipts/state.go` 保留毫秒时间与序号，`receiptOrder.ts` 和跨来源用例只在同一快照内按序号消除并列。

### F14 · blocker · native/internal/follow/receipt_source.go:364–370、native/internal/webstudio/launcher_activity.go:43–46,96–116,134–148、native/internal/webstudio/launcher_watch.go:34–56,119–179

Evidence: `prd.md:18–21,34` 验收 4 和候选 `.specrune/spec/backend/desktop-sessions.md:75,77,87,93` 要求重新连接只恢复身份一致的记录。以下为本轮静态核验的可达路径，未执行新用例。

1. 显式监控 A、B 两个项目，均只有有效 Pi 或 OpenCode v1 回执，无受管运行或原生回合。浮窗已收到 A 的会话 k 在运行 A1 的步骤 2.1 和 B 的活动。A1 停止后，同一会话 k 在同一任务目录以新运行 A2 连接，只有有效心跳，没有步骤。同时 B 停止。`receipts/state.go:178–190` 明确清除 A1 的记录并为 A2 建立新流。
2. 让下一次活动发现先于 A 的独立轮询返回。`webstudio/launcher_activity.go:212–214` 从发现完成起重新计时，`launcher_watch.go:230–248` 从投影发送后才重新计时，首次投影耗时即可产生该次序。`webstudio/receipt_discovery.go:67–92,103–120` 用同一观察器读完两个根，已看到 A2 和 B 退出。`follow/receipt_source.go:364–370` 只传宿主、会话、根及更新时间，未传运行。`launcher_activity.go:43–46,96–116,134–148` 比较 A 时，宿主与会话键不变，受管代次为空，也没有原生回合可供区分。B 的退出使列表从 [A,B] 变成 [A]，第 176–185 行会把新列表交给聚合器。
3. `launcher_watch.go:119–151` 将 A 判为同一来源，仅替换 target，保留 A1 的 project 和 bound。第 34–56 行跳过非 Workflow 宿主，Pi 和 OpenCode 均属此类，见 `client/clients.go:12–15`。显式根只剩 `ring/monitor_warm.go:26–41` 的 SameTask 检查，同一目录及任务代次仍会通过。第 163–179 行随即再次发布 A1 的 active、当前步骤 2.1、访问记录和旧来源。`webstudio/launcher.go:159–166,302–339` 将这些数据写入浮窗状态。A 后续成功轮询可以纠正，但本次发布已使用观察器确认被替换的运行。B 只触发重新发布，判断依据是同一轮发现已经读到 A2。
4. `receipt_authority_test.go:296–355` 直接调用 pollLauncher，覆盖单次投影中来源变更。还需在聚合发布时比较已观察的运行与缓存绑定，撤下失效贡献，保留仍有效的同伴。建议在 watchLauncher 或 watchActiveLauncher 层核对上述 [A,B] 到 [A] 的第一份返回，并以 A1 只续心跳作对照。本项不要求各项目同步轮询，也未观察到新增控制权限或原始对话泄露。

- R18 reopened。沿用 F14。浮窗已发现同会话的新运行后，重新发布的列表仍可能带出旧运行的活动步骤。

### Round 18 — 2026-12-27

Diff: `ev-r18b-view` 相对 `ev-r18b-base`，123 份文件，723080 字节，18411 行，SHA-256 为 `338923a56bb5d96f0b76a95b91b5d0f3c7190a896b173880eed1278ed5acefd7`。逐段在内存中比对差异与两份冻结副本，路径、123 份候选摘要、174 份证据摘要一致。核对 `delta17.diff` 与 `deltaWK.diff`，后者只含四份集成测试调整。
Reviewer: specrune-check (evidence_r18_check)
Candidate: red
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F15, F16, F17, F18, F19, F20
Reopened: F14
Checks: 核对真实任务及检查引用、候选规格、两仓桥接契约、上游回执文档与样例、Goal 两次衔接提交，按源码与原始日志核对上述各组。`$E/other/{summary,traces,crosscheck}.log` 记载 101 组最终 100 组通过，根工程 1384 项、桌面 562 项另有 Windows 专用 3 项跳过、Go 上游 728 项、竞态 455 项、DSH 10 项。Pi 与 OpenCode 各 8 项使用实际前台与合成回执，客户端插件安装及真实联调留给后继任务。窗口组先后 13/15、14/15，自动跟随复跑通过，ResizeObserver 告警在撤去本任务改动后亦复现。按 `$E/wk/driver.md` 与对应日志，新驱动三项星环各三次共 9/9，Follow 重复运行因用户干预停止，未取得结果。窗口组未单次全过，未据此另立阻塞项。本轮未打开窗口，仓内仅追加本账本。
Promote: `req:backend/desktop-sessions#receipt-source` 已约束缓存交付前核对运行。F14 尚未满足。

Verdict: red

主会话复核第 18 轮，2026-12-27。19 项通过，F14 重新打开。候选与送审文件一致，123 项摘要检查通过，工作树基准无漂移，尚未写入本任务代码。活动发现已看到同键新运行，另一项目变化引发整份列表发布时仍可恢复旧步骤和来源。

另用独立订阅确认项目 A 停止，随后放行项目 B 的首份投影。原来的 A 显示步骤 2.1，B 交付时仍处于 A 下次轮询之前。Pi 及 OpenCode 的停止分支均重发了 A 的 active、2.1 和私有来源，两组 A 保持活动的对照均正常。只运行低优先级串行无窗口探针，命令为 `python3 "$T/regress17/republish/replay.py" "$T/ev-r18b-view/native"`，原件见同目录 `old.go` 和 `before.log`。用测试 CLI 输出受控窗口，经过真实共享观察器和 watchLauncher。未改动安装。

按用户持续修复到完成的授权，继续修复本次发布点。核对同会话新运行与其他订阅已确认的停止，保留仍然有效的来源。不要让一个项目的慢查询拖住其它项目。本轮以后不再打开任何 App 或窗口，不做重复压力测试。此前的窗口记录不折算为新一轮的实窗结论。

### F14 · 浮窗重新发布整份列表时撤下失效的回执

- Fix18 fixed: 在隔离候选 `ev-fix18-view` 中，浮窗为早期绑定和最终投影分别保留参与回执的指针范围，按共享观察中仍有效的运行与可见记录核对，覆盖没有私有绑定的受管行。缓存核对不启动 CLI、不等正在执行的读取、不建立授权，也不改写共享绑定记录。看到撤销、换运行或窗口裁剪时清掉旧步骤、私有来源和去重依据，保留项目位置，由原订阅异步重算。重算前再次确认临时项目的独立活动，先保留原有的有效同伴。见 `native/internal/webstudio/launcher_watch.go:84–115,169–225,235–295`、`webstudio/launcher_watch_read.go:106–128`、`follow/upstream.go:94–110,156–169`、`follow/receipt_monitor.go:12–66`、`follow/receipt_source.go:142–168,265–277,341–348`、`follow/receipt_pending.go:20–43`、`receipts/cached.go:11–74`、`receipts/binding.go:48–62`。等待独立复审。
  Proof: red-first。令 `T=/private/tmp/wl-bridge.8BGlh9r7`、`R=$T/physical-tmp/fix18.t0RzJ7Xq`。在 `$T/ev-fix18-view/native` 使用临时用户目录、低优先级、`GOMAXPROCS=1`，串行执行无界面测试。常设用例使用受控 CLI 窗口、实际共享读取器和 `watchLauncher`。修前 `go test -p 1 -count=1 -tags=upstream -v -run '^TestLauncherWatchReceipt(Rediscovery|Sibling)$' ./internal/webstudio` 的 7 项中 5 项失败。同键重开和同运行裁剪在 `launcher_watch_receipts_test.go:155` 重发旧投影，另一订阅确认停止、受管行和同任务同伴在当时的第 245、253 行仍带旧步骤或私有来源。续心跳和不变两项对照通过。见 `$R/red.log`。修后同命令 7 项通过，见 `$R/first.log`。新增同内容恢复对照后，最终断言在第 155、253、259、267 行。`go test -p 1 -count=1 -tags=upstream -v -run '^TestLauncher(WatchReceiptRediscovery|WatchReceiptSibling|ActivityGrantReceiptPeers|WatchIndependentRootsAndCancellation)$' ./internal/webstudio` 的 8 项新场景、4 项原有同伴场景和独立根取消均通过，见 `$R/watch.log`。同参数分别以 `-run '^Test(CachedChecksAreReadOnly|ReaderBindingContinuity)$' ./internal/receipts` 和 `-run '^TestPendingReceipt(Versions|AppearsDuringRead)$' ./internal/follow` 验证缓存只读、绑定连续性和待确认指针，见 `$R/cached.log`、`$R/pending.log`。均无跳过。10 个变更文件的 `gofmt -l` 无输出。按本轮限制未运行完整构建、全套、压力或实窗测试。

## 第 19 轮核验记录

2026-12-27。按本轮约束，仅低优先级串行阅读源码、差异和原始记录，在内存逐段核对两份差异并重新计算文件摘要。下文 T 指 `/private/tmp/wl-bridge.8BGlh9r7`，E19、E18 分别指本仓 `tests/runs/12-26-app-host-evidence-r19`、`-r18`。所有运行数据均引自已有记录。未启动应用、客户端、窗口、构建或测试。

- F14 R19 verified。先核对 Fix18 的 Proof 与 E19 的 `worker-red.log`、`worker-watch.log`。修前 7 项中 5 项在发布断言失败，续心跳及不变对照通过。修后含相同内容恢复的 8 项均通过。见 `webstudio/launcher_watch_receipts_test.go:147–169,232–275`。按完整子项名对照 `focused-before.log`、`focused-after.log` 和 `old.go`、`more.go`，两端的 12 项错误均消除，4 项对照保留。无受管行私有绑定时也会记录参与投影的回执。另一项目触发发布时，`follow/upstream.go:156–169`、`follow/receipt_monitor.go:31–66`、`receipts/cached.go:19–74`、`webstudio/launcher_watch.go:194–225,247–278` 复核原有贡献，撤下同键旧运行、已裁剪记录、失效指针、信号或已停止回执。核对不启动 CLI，不等占用中的窗口，不推进共享绑定。保留有效行位置并由原项目重新读取。确认临时目录权限仍独立核验。
- F1 R19 verified。核对 `follow/receipt_pending.go:25–84`、`receipt_source.go:246–281,343–347` 及 `receipt_monitor.go:60–66`，待确认标记与指针版本须符合原先确认。E19 的 `worker-pending.log` 覆盖读取中新增标记及版本变化。
- F2 R19 verified。`receipts/reader.go:188–291`、`window.go:111–245` 及 `subscriptions.go` 保留重叠事件、水位和代次保护。对照别名、容量、跨视图交接与缓存只读断言。
- F3 R19 verified。`webstudio/service.go:106–111,162–208` 在只读响应后核验，`receipts/reader_signal.go:22–27,92–110` 比较原位更改。对照工作台迟到停止和原样恢复记录。
- F4 R19 verified。`follow/receipt_feed.go:77–86,115–140` 逐来源计算可见访问摘要。E19 的 clip、clipped 撤下已裁剪步骤，heartbeat、keep-beat 保留相同结果。
- F5 R19 verified。`receipts/state.go:178–202` 区分同运行重复绑定和心跳，核对 `TestStreamsRepeatBindOnlyRefreshesBinding`。
- F6 R19 verified。`follow/receipt_source.go:86–129` 复核目录实体和代次，E18 的 `other/traces.log` 另列区分大小写卷验证。
- F7 R19 verified。`follow/receipt_workflow.go` 与 `src/sources/specrune/reviewSteps.ts` 从完整指南选取评审，信号版本已更新。E18 的 `other/cycle.log` 有两端标准流程和 TDD 对照。
- F8 R19 verified。`receipts/state.go:216–281` 保留首次终态并配对结果，`desktop/workflow-host/follow.ts:493–526` 防止无步骤活动恢复旧游标。核对无阶段迟到用例。
- F9 R19 verified。`follow/upstream.go:112–155` 和 `receipt_feed.go:184–208,249–276` 只让原有活动绑定维持选择，核对 `TestLiveSelection` 系列。
- F10 R19 verified。`desktop/workflow-host/reviewReplay.ts:18–119` 区分有序评审和并列访问，核对 `receiptRoles.test.mjs` 与 `receiptOrder.test.mjs`。
- F11 R19 verified。`ring/service.go:49–80`、`webstudio/ring.go:182–196` 仅移交仍获授权的历史标识。核对切回与撤权用例。
- F12 R19 verified。`follow/receipt_source.go:86–114,321–351` 核对任务实体，旧指针不能代替新代次活动。对照同名重建和静态降级用例。
- F13 R19 复核 Fix17。星环 `ring/inventory.go:42–143` 和单根 `pollLauncherUpdates` 的存续同伴路径仍在。E19 的 `worker-watch.log` 中四项原有同伴对照通过。汇总时原生端退出的遗漏另见下文。
- F15 R19 verified。`ring/snapshot.go:241–253` 仅返回只读说明，保留原客户端提示与空消息断言。
- F16 R19 verified。`follow/workspace.go:29–36,78–99`、`webstudio/launcher_activity.go:117–138` 将自动观察与人工接力分开。E18 的 `other/legacy.log`、`realv1.log`、`four.log` 对照项目链接、真实 CLI 和人工接力。
- F17 R19 verified。`ring/service.go:147–158,301–313`、`receipts/subscriptions.go` 的撤权释放仍在，E19 的 `worker-cached.log` 核对释放后缓存不能重开授权。
- F18 R19 verified。`follow/receipt_binding.go:32–84`、`receipts/binding.go:47–98` 及 `cached.go:55–74` 保留同运行绑定矛盾。核对 `TestReaderBindingContinuity`、`TestCachedChecksAreReadOnly`。
- F19 R19 verified。`receipts/reader_repository.go` 及 `cached.go:65–70` 在复用时核验仓库和工作树，核对关联主仓丢失、替换、恢复记录。
- F20 R19 verified。`receipts/state.go:87–94`、`follow/receipt_feed.go:143–179` 保留真实时间与单任务相对序，`desktop/workflow-host/receiptOrder.ts` 限制同窗比较。核对跨任务和不同来源并列断言。

### F13 · major · native/internal/webstudio/launcher_watch.go:34–56,187–212 与 launcher.go:289–338

Evidence: PRD 验收 4、`req:backend/desktop-sessions#readonly-receipts` 第 61、67 行与 `#receipt-source` 第 93 行要求只撤下失效来源，保留同任务仍有效的同伴。本项为可达的静态反例，本轮没有执行新用例。

1. 明确监控 A、B，无受管运行。A 的同一任务有 Pi 的有效 v1 步骤 2.1 与 Codex 的原生步骤 2.3，已向浮窗交付且用户选中 A 并打开图页。令 B 的投影稍晚返回。只解除 A 的 Codex 绑定，例如移走 `codex_worker.json`，保留原生回合、Pi 绑定、心跳与项目目录。无需改变发现列表。可沿用 `webstudio/launcher_watch_receipts_test.go:176–239` 中等待 B 的方法，并用 `receipt_ring_turn_test.go:112–151` 提供原生回合。
2. B 返回时，`follow/binding.go:98–111` 对缺失指针返回空引用，`follow/observed.go:110–116` 返回失效。`launcher_watch.go:47–52` 已区分仅失去一个原生绑定的 `(owner.Key, false)` 与临时目录失权的 `("", false)`。汇总第 189–193 行丢弃该键，直接略过整个 A 和私有来源。第 199–212 行保留位置并安排重算的逻辑没有执行。此时 A 仍获授权，Pi 从未退出。
3. `webstudio/launcher_actions.go:127–138` 设置的手动选择，经 `launcher.go:159–166,245–263,289–296,320–338` 清空，当前项目变为 B，graph 或 orbit 退出到 list。A 随后恢复时，`find(previous)` 先命中 B，优先于已保存的 A，临时项目也已失去手选。界面持续停在 B。这一后果超出正常轮询间隔。
4. 同一分支覆盖 Codex 或 DSH 停止、解绑或改绑。留下的一端可以是 Pi、OpenCode 的回执，也可以是同宿主另一原生会话或另一原生宿主。临时根需仍有独立有效回合，例如只解绑且保留原生回合，或另有独立来源。若最后的临时目录依据已消失，仍应隐藏整个根。E18 的 `hybrid/joint.go` 和 `peers/peers.go` 只检查单根 `pollLauncher`，E19 的 `TestLauncherWatchReceiptSibling/peer` 两端均为回执，均未覆盖此分支。建议在汇总层核对 B 首次返回时 A 的位置、私有来源和随后有效步骤，同时断言手选和图页保持，并保留末端撤权、双停对照。

- R19 reopened。沿用 F13。另一项目刷新时仅失去原生贡献者却撤下整个仍有有效同伴的项目，导致当前选择与图页丢失。

### Round 19 — 2026-12-27

Diff: `ev-r19-view` 相对 `ev-r19-base`，127 份文件，19,086 行，745,695 字节，SHA-256 为 `1824df2e1462c64fb6988e28c6d9f4aa06e50463617582da4c4a44914be749b2`。另逐段核对相对 `ev-r18b-view` 的 `delta18.diff`，10 份 Go 文件，915 行，SHA-256 为 `3abe5ebe74147d8e513e667f73fbff215ae93ee5ed6374af822db4a889466e79`。
Reviewer: specrune-check (evidence_r19_check)
Candidate: red
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F14, F15, F16, F17, F18, F19, F20
Reopened: F13
Checks: 核对真实任务、账本及检查清单原文、候选规格、两仓桥接契约、上游 bd46f38c 和 Goal 14f3c975、98fffd90 的 v1 文档与样例。两份冻结差异在内存重建后与副本一致。127 份候选、10 份本轮增量、E19 的 21 份和 E18 的 174 份材料摘要一致。E19 的定向验证和限制见上。E18 的 `other/{summary,traces,crosscheck,large,idle,stress}.log`、`wk/driver.md` 等记录 101 组中最终 100 组通过，根 1,384 项，桌面 562 项另有 3 项仅适用 Windows，Go 上游 728 项、竞态 455 项、DSH 10 项。原窗口组两次分别 13/15、14/15，调整后的星环 9/9，Follow 额外复验被用户中止，无结论。以上不计为本轮重跑。新版安装及双插件自行投递的实机联调仍属后继任务。仓内只追加本账本。
Promote: 保留同一任务的有效贡献者已由 `req:backend/desktop-sessions#readonly-receipts` 和 `#receipt-source` 约束，无新增跨任务规则。

Verdict: red

主会话复核第 19 轮，2026-12-27。F14 已通过，重新打开 F13。完整候选及 127 份源文件摘要复核一致，可直接应用，尚未合入。用户授权持续修复到完成。

用内存中的界面状态和打包工作流服务复核第一份列表。A 有两个来源的 2.1 和 2.3，手选 A、打开图页。A 的一个原生绑定失效后放行 B。Pi 加 Codex、OpenCode 加 DSH 的解绑、停止和临时根仍获独立授权的 6 个场景均变成 B 的列表页。特意保留两端正常和临时根最后一项权限结束的 4 个对照均通过。再用两个 Codex、两个 DSH 分别解绑一个，及跨端临时项目分别停止其中一端，4 项均发生相同错误。共 14 项，10 个修前错误、4 个正常对照。来自 `$T/regress17/mixed/{selected.go,native.go,before.log,native-before.log}`，只运行指定的无界面测试。首个双原生夹具在第二次初始化测试项目时重置了模拟目录，未形成两端，已在两个项目准备好后再写入原生日志。无效夹具不计入上述数量。

按目录权限、当前任务身份和每项贡献来源分别处理。仅某个来源失效时不能清除仍有效的项目选择。最后的独立权限消失时仍须清除。保留对同名重建、换绑和同键新运行的约束。

### F13 · 浮窗重新发布列表时保留原生端退出后的有效同伴

- Fix19 fixed: 隔离候选 `ev-fix18-view` 的 `native/internal/webstudio/launcher_watch.go:35–87,96–125,199–246` 在发布前核对临时根的独立授权、当前任务身份和原有贡献者。失权或任务身份不符即撤下，单个原生来源失效时带上退出键，先清除旧步骤与私有来源，保留项目位置和手选图页。第 258–355 行由原订阅核对排队期间的变化，定时轮询与唤醒相遇时优先按原有效同伴重算，忽略已排队的旧通知和投影。原同伴全失效时清空，失败时也不能回退到失效端的旧图。未改变授权范围或工作流协议。等待独立复审。
  Proof: red-first。令 `T=/private/tmp/wl-bridge.8BGlh9r7`、`R=$T/physical-tmp/fix19.5rbFR5CM`。在 `$T/ev-fix18-view/native` 使用临时用户目录、低优先级与 `GOMAXPROCS=1` 串行执行。用 `launcher_watch_receipts_test.go:21–42` 控制 B 的返回，A 经打包工作流服务投影，直接检查 `watchLauncher` 和内存中 `monitorWindow.publish` 的结果。修前 `go test -p 1 -count=1 -tags=upstream -v -run '^TestLauncherWatchNativeWithdrawal$' ./internal/webstudio` 的解绑、换绑、临时根另有独立授权三项在当时的 `launcher_watch_native_test.go:122` 丢失手选图页，末端撤权、同键重开及双停三项对照通过，见 `$R/red.log`。修后同命令六项通过，见 `$R/first.log`。再补早期绑定后撤销、恢复指针、旧投影迟到的对照，最终断言见 `launcher_watch_native_test.go:58–94,116–156`。执行 `go test -p 1 -count=1 -tags=upstream -v -run '^TestLauncher(WatchNativeWithdrawal|WatchReceiptRediscovery|WatchReceiptSibling|WatchIndependentRootsAndCancellation|ActivityGrantRecreatedTask|ActivityGrantReceiptPeers)$' ./internal/webstudio`，新增七项、原回执八项、单根同伴四项及同名重建、独立根取消各一项共 21 项通过，无跳过，见 `$R/watch.log`。三份文件 `gofmt -l` 和差异空白检查无输出，摘要见 `$R/changes.sha256`。未运行界面、真实客户端、完整构建、全套或压力测试。

## 第 20 轮核验记录

2026-12-27。按用户对桌面负载的要求，本轮只做低优先级串行静态比对和日志复核。下文 T 指 `/private/tmp/wl-bridge.8BGlh9r7`，E20、E19、E18 分别指本仓 `tests/runs/12-26-app-host-evidence-r20`、`-r19`、`-r18`。Go 路径相对候选 `native/internal/`。运行结果均来自留存原件。

- F13 R20 verified。先核对 Fix19 的 Proof。E20 的 `worker-red.log` 中解绑、改绑、临时根保留独立授权三项均在原第 122 行丢失图页，另三项对照通过。`worker-first.log` 六项通过，`worker-watch.log` 增加早期通知后旧投影迟到的场景，七项通过。对应 `webstudio/launcher_watch_native_test.go:58–94,116–156`。按完整子项名配对 `before.log`、`native-before.log` 与 `after.log`，十项由失败转为通过，四项对照保持通过。两组混合宿主、同宿主双会话及跨原生宿主的首份列表先撤掉 2.3 和旧来源，手选 A 及图页保留，随后只显示原同伴的 2.1。失去最后一项临时授权则撤下 A 并退出图页。`webstudio/launcher_watch.go:35–87,108–125,199–248,272–355` 分别核对目录、任务和贡献者，忽略收窄前排队的通知，重算沿用原任务代次及存续绑定。核对 `launcher_watch_read.go:100–136`、`launcher.go:301–339` 和星环 `ring/inventory.go:42–143,158–204` 的选择与复核路径。
- F14 R20 verified。对照 E19 的五个失败断言及 E20 的 `r18-before.log`、`after.log`，两端合计十二项修前失败和四项对照现均通过。`follow/receipt_monitor.go:33–66` 和 `receipts/cached.go:19–74` 只复核已授权的共享窗口。已确认停止、同键换运行、指针或信号消失、受管行外部步骤失效均不会重发旧内容。核对 E20 的独立项目刷新、取消、同名重建及双停对照。
- F4 R20 verified。`follow/receipt_feed.go:77–86,115–140` 分开比较来源与可见记录。核对 `TestReceiptClippedBeforePublication` 及 E20 的 clip、clipped、heartbeat、keep-beat 和 refresh，窗口裁剪撤下旧步骤，正常心跳保留有效投影。
- F1 R20 verified。`follow/receipt_pending.go:25–84` 复核待确认标记和指针。E19 的 `worker-pending.log` 覆盖读取中出现标记、改写、禁用及取消。
- F2 R20 verified。`receipts/reader.go:188–287`、`window.go:111–245` 与 `subscriptions.go:131–187` 保留连续观察的水位、重叠序号及已退出代次。核对别名、部分释放、容量与冲突用例。
- F3 R20 verified。`webstudio/service.go:106–111,162–205` 在读响应交付前核对来源，不重发操作。`receipts/reader_signal.go:22–27,92–110` 核对原位更改。对应迟到停止及保留修改时间的损坏用例。
- F5 R20 verified。`receipts/state.go:178–202` 分离绑定和心跳，核对 `TestStreamsRepeatBindOnlyRefreshesBinding`。
- F6 R20 verified。`follow/receipt_source.go:86–128` 以物理目录和代次核对别名，核对 CLI alias、不同实体和 E18 的 `other/traces.log`。
- F7 R20 verified。`follow/receipt_workflow.go` 与 `src/sources/specrune/reviewSteps.ts` 按完整指南识别评审角色。E18 的 `other/cycle.log` 涵盖两端标准及 TDD 流程，信号版本已更新。
- F8 R20 verified。`receipts/state.go:216–281` 和 `desktop/workflow-host/follow.ts:493–526` 保留已确认终态。核对 `TestStreamsUnscopedResultsLeaveStageIntact` 的无步骤及迟到结果。
- F9 R20 verified。`follow/upstream.go:112–171`、`receipt_feed.go:184–208,249–276` 区分活跃绑定和登记历史。核对四项 `TestLiveSelection`。
- F10 R20 verified。`desktop/workflow-host/reviewReplay.ts:18–119` 独立处理账本结论和有序回修。核对 `receiptRoles.test.mjs` 与 `receiptOrder.test.mjs` 的重复、混合及并列用例。
- F11 R20 verified。`ring/service.go:49–80` 和 `webstudio/ring.go:182–196` 仅移交连续授权的历史标识。核对 `TestRingHistorySurvivesProjectSwitch`。
- F12 R20 verified。`follow/receipt_source.go:86–114,321–351`、`ring/monitor_warm.go:28–40` 核对目录实体。核对重建后新绑定及 E20 的 `TestLauncherActivityGrantRecreatedTask`。
- F15 R20 verified。`ring/snapshot.go:241–253` 返回只读说明。核对原客户端提示及无对话正文的两组断言。
- F16 R20 verified。`follow/workspace.go:29–36,80–99` 与 `webstudio/launcher_activity.go:117–138` 将旧版接力与自动观察分开。E18 的 `other/{legacy,realv1,four}.log` 覆盖项目链接、静态退回、v1 和原有四端接力。
- F17 R20 verified。`ring/service.go:147–158,301–313` 与 `receipts/subscriptions.go:81–125` 按观察者释放。核对临时项目释放、取消、交接及 E19 的缓存只读对照。
- F18 R20 verified。`follow/receipt_binding.go:32–84` 与 `receipts/binding.go:47–98` 核对同一运行的绑定矛盾。核对同任务再绑定、保留的前次证据和 E19 的 `worker-cached.log`。
- F19 R20 verified。`receipts/reader_repository.go:15–78` 和 `cached.go:63–73` 在复用时仍核对主仓库。核对关联仓库丢失、替换、恢复及停止水位五组用例。
- F20 R20 verified。`receipts/state.go:87–94`、`follow/receipt_feed.go:143–179` 与 `desktop/workflow-host/receiptOrder.ts` 保留实际毫秒，只在同任务同窗口比较相对次序。核对 `TestReceiptOrderAcrossSources` 与跨来源并列断言。

### Round 20 — 2026-12-27

Diff: T 下 `ev-r20-view` 相对 `ev-r20-base` 的完整差异共 128 个文件、19,306 行、753,744 字节，SHA-256 为 `ed9ffb546318e4ba22b230da14c68a7e5d2b1f5212f036f04af6f72be803ce06`。相对 `ev-r19-view` 的 `delta19.diff` 仅改动三个浮窗 Go 文件，499 行、18,299 字节，SHA-256 为 `8583fb09c49699cadcc6450461d8526cac74c9e7e497a4b67ec53ccdb8ada48a`。
Reviewer: specrune-check (evidence_r20_check)
Candidate: green
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10, F11, F12, F13, F14, F15, F16, F17, F18, F19, F20
Reopened: none
Checks: 依真实任务原文、检查清单、研究及候选规格核对，另对照两仓桥接契约和上游 bd46f38c、Goal 14f3c975 至 98fffd90 的读取协议及样例。在内存中逐段应用两份差异，315 和 18 个片段分别与基准和候选一致。128 份候选、3 份实施者摘要及 E20、E19、E18 各 26、21、174 份材料均匹配。E20 的 30 项附加对照和 21 项常设定向检查通过，无跳过。E18 的原始日志及 `other/{summary,crosscheck,traces,large,idle}.log` 记录根工程 1,384 项、桌面 562 项另跳过 3 项 Windows 专用、Go 上游 728 项、竞态 455 项、DSH 10 项。第 400 条保留 256 条，第 402 条后停止及损坏尾部均被拒绝。空闲活动、目录、绑定读取中位数分别为 0.346、0.780、0.557 毫秒。原窗口组两次为 13/15、14/15，调整驱动后星环 9/9，额外 Follow 被中止，无结论。未将不同轮次合并计作全套通过。新版安装及双插件自行投递留待后继联调。本轮未启动应用、窗口、客户端、测试、构建或既有脚本，仅追加本账本。
Promote: 活动发现、任务归属、回执和实时权限的独立核验已写入候选 `req:backend/desktop-sessions#receipt-source`，与 `#readonly-receipts` 和 `#preview-authority` 一致，无新增待提升规则。

Verdict: green

主会话复核第二十轮，2026-12-27。F13 已验证，20 项均有终结记录。核对主树漂移、候选增量、独立复审和 26 份本轮材料。完整差异 SHA-256 为 `ed9ffb546318e4ba22b230da14c68a7e5d2b1f5212f036f04af6f72be803ce06`，合入真实工作树后 128 个路径与冻结候选逐一相同。仅更新本任务交付，未提交、归档、发布或打开应用。转到第三项，由真实外部插件验证活动和已打包服务的进度。
