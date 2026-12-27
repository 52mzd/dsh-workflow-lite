# Review ledger

## Findings

### F1 · major · native/internal/webstudio/launcher_watch.go:98
Evidence: `launcher_warm.go:153–155` 在一次绑定校验失败后删除订阅，恢复依赖新的来源或视图信号。若绑定短暂失效，仅被预读轮询观察到，随后在监控下一次轮询前恢复，`launcher_watch_read.go:81–86,124–125` 复用来源指针和相同项目。此处丢掉整个更新，`launcher_activity.go:147–150` 也不重复发相同目标。项目和界面不再变化时，后台预读就此停止，直到用户操作才可能冷读。
- R1 open: 需要让仍有有效绑定的项目在相同快照下恢复预读。`launcher_warm_test.go:186–194` 直接调用两次 `l.sources.Set`，绕过了真实监控的去重，应覆盖实际的发布链路。

### F2 · major · desktop/workflow-host/launcherVisits.ts:67
Evidence: `native/internal/webstudio/managed.go:89–98,187–200` 会将多个客户端的托管完成记录合为一行，行的 Host 仅表示最后一次完成。单次来源保存在 Go 侧的 Managed 中，`native/internal/upstream/host.go:40` 不将它发给宿主。`desktop/workflow-host/follow.ts:171–178,236,395–396` 及此处把最后一个客户端复制到该行的全部访问，`launcher_watch_read.go:157–159` 原样采用。按 `native/internal/webstudio/ring_test.go:90–139` 的交接顺序，Codex 初审、DSH 修复、DSH 复审会在监控轨迹中全部标为 DSH。
- R1 open: 按步骤和实际执行时间使用可信的逐次来源，不能确认时保留未知。覆盖跨客户端托管交接与同毫秒来源冲突。

### F3 · blocker · native/internal/ring/snapshot.go:236
Evidence: `snapshot.go:70–74,116–119` 先读事件再调用宿主。若同一会话、同一 turn 在宿主返回前追加下一步及其回答，旧投影仍把被选中的步骤当作最后一步。`snapshot.go:236–259` 以投影返回后的当前时间作为上界，`evidence/dialogue_turns.go:47,61–72` 再读最新文件。普通切换步骤不在 `evidence/scope.go:14–23` 的任务边界内，绑定校验也仍然通过。于是新增回答会进入上一步正文，`monitor_trail.go:31–45` 还会把它选为上一步的最新摘录。违反 PRD 对追加日志不串轮的要求。
- R1 open: 同一次展示应使步骤边界和正文使用一致的日志版本，版本变化时重新确认或隐去。可在 `ring/service_test.go:27–35` 的 `mockHost.beforeReturn` 中为只有 2.2 的投影追加 2.3 及其回复，断言预览和历史均不将新回复归给 2.2。

### F4 · major · native/internal/ring/monitor_trail.go:31
Evidence: `webstudio/launcher_history.go:19–32` 每次轮询复用的只有步骤 ID 和时间。`ReadMonitorTrail` 检查新解析出的 token 非空后即丢弃它。若原访问消失，另一同种客户端的会话在同任务、同一步、同毫秒有一条记录，新快照中单独看它仍然唯一，`launcher/observatory_history.go:74–81` 的来源、时间和步骤检查全部通过，旧行会自动改为另一会话的摘录。对照 `launcher_preview.go:201–212` 和 req:backend/desktop-sessions#monitor-visit，刷新时必须保留已确认的访问标识。
- R1 open: 在原生读取侧为已展示的访问保留标识，失效后清空该行。覆盖同客户端、同时间、不同会话的连续两次刷新。

### F5 · major · native/internal/evidence/dialogue.go:165
Evidence: 新的常驻预读只在消息数超过 8192 或正文超过 8 MiB 时释放解析结果。`dialogue_turns.go:91–98` 给每个已结束的轮次追加一个窗口，`dialogue_switches.go:58` 给每次任务变化追加记录，这两项没有计入上限。连续写入只有开始、结束标记的轮次，最后保持一次活跃，即使正文为零，窗口数组也会持续增长。`dialogue.go:151` 每次轮询更新使用时间，活跃期间也不会过期。违反 PRD 对有界保留解析结果的要求。
- R1 open: 给保留的轮次、任务切换等解析数据设置预算，超限时延用可按需读取的降级路径。增加没有可见消息的大量轮次回归用例。

## Rounds

### Round 1 — 2026-12-24
Diff: `3e6b117f37a23cdc6ed669751ddf2110bd997d32` → tree `d82d1a7d262bb8c1ba02895957d80ec916ea40b1`，独立副本 `check1` 与 `check1.diff`
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4, F5
Verified: none
Notes: 副本内对 webstudio、evidence、ring、launcher 运行 `go test -count=3 -race -tags upstream`，筛选 LauncherWarm、Warm、MonitorTrail、RingManagedVisits、NativePreview、Peek、Folio、LauncherWatch、ObservedTrail，全部通过。树间 `git diff --check` 通过。核对主会话提供的原生、桌面和 Codex / DSH 实测日志，预热后悬停可快速显示。以上缺口由代码路径核出，未在本轮添加复现文件、启动桌面或打包。本轮只写此账本。

Verdict: red


### F1 · Fix1 fixed
预热校验失败即释放旧读取器。窗口仍需该任务时，下一周期用新读取器重新核验绑定。任务移出、权限范围收紧、隐藏或停止均取消重试。相同来源无需重复发布。
  Proof: red → green — `native/internal/webstudio/launcher_warm_test.go:44–69` 启动真实监控发布链路，仅推进窗口时钟，在监控两次轮询之间撤销并恢复 DSH 绑定。旧版第 63 行报 `unchanged watcher snapshot did not restart preparation with a fresh reader`。修复后行和来源指针保持不变，新读取器预热成功并复用事件来源。工作区 `go test -race -count=3 -tags upstream ./internal/webstudio -run 'LauncherWarm|LauncherWatch|LauncherDialogue'` 覆盖的用例三轮通过。

### F5 · Fix1 fixed
每份日志最多保留 8192 条消息、8192 个已结束轮次及跨轮共 8192 次任务切换。正文、轮次标识、目录、切换目标和待确认调用标识共用 8 MiB 预算。超限后仅保留文件标记，按需打开仍可读取。
  Proof: red → green — `native/internal/evidence/dialogue_warm_test.go:108–154` 在 check1 独立副本中用 8193 个空轮次、跨轮 8193 次切换、8192 个各 1024 字节的待确认调用标识复现。三项均在第 130 行报 `cached unbounded turn metadata without any visible messages`。修复后追加时跳过后台重扫，主动打开读到当前轮次，截短文件后恢复预热。工作区 `go test -race -count=3 -tags upstream ./internal/evidence -run 'WarmDialogue|WarmEvent|ReadVisit'` 覆盖的用例三轮通过。

### F3 · Fix1 fixed
事件投影随会话记录文件身份、已完整解析的字节位置和末尾校验。步骤正文和历史摘录只读到该位置。投影期间追加保留原回复，下一次从增量接续。文件替换、截断或旧位置校验失败时隐藏正文。已领先的预读缓存留给下次投影。
  Proof: red → green — `native/internal/ring/snapshot_dialogue_test.go:14–109` 在 check1 用 Go overlay 复现，按当时的接口传入 `[]Visit`。第 95 行十项断言均失败，冷热追加时 2.2 正文得到 `review/repair`，历史得到 `repair`，截断、同文件重写变长、换文件时两个入口都错误显示 `repair`。修复后追加只显示 `review`，2.3 下次可读 `repair`，仅追加正文不增加宿主调用。`native/internal/evidence/dialogue_version_test.go:15–66` 验证 DSH 压缩帧补全及预读领先时不回扫。工作区 `go test -count=3 -race -tags upstream -run '^(TestMonitorDialogueDuringProjection|TestProjectedDialogueUsesCommittedDSHFrames|TestLauncherDialogueThroughWorkflowHost)$' ./internal/evidence ./internal/ring ./internal/webstudio` 三轮通过。

### F2 · Fix1 fixed
宿主单独标明托管记录及其与外部会话重合的访问。监控按当前任务代次、步骤和执行毫秒查本机托管回执，外部来源冲突、回执冲突或缺失时客户端留空。会话键和逐次回执均不进入展示数据。
  Proof: red → green — `desktop/workflow-host/external.test.mjs:1084–1115` 原先三次托管访问均得到 DSH。修复后独有托管、两种来源顺序及同毫秒冲突均通过，`node --test workflow-host/external.test.mjs` 共 41 项通过。`native/internal/webstudio/launcher_managed_upstream_test.go:16–67` 用 check1 和 Go overlay 实测第 63 行四项全为 DSH。修复后冲突的两项留空，移除外部冲突后初审恢复 Codex，修复和复审仍为 DSH。`go test -count=3 -race -tags=upstream ./internal/webstudio -run 'LauncherManaged|RingManagedVisits|LauncherWatch'` 覆盖的用例三轮通过。

### F4 · Fix1 fixed
历史页签按步骤和时间保留每次核实的访问标识。列表移动时保留原行身份，访问丢失或出现歧义时隐去摘录。页签关闭释放订阅，标识只留在原生读取器内。
  Proof: red → green — `native/internal/ring/monitor_trail_test.go:11–47` 在 check1 按原接口传入 `[]Visit`，第 40 行切至同毫秒的另一条 Codex 会话错误返回 `visible`。`native/internal/launcher/observatory_folio_test.go:96–114` 原先第 108 行插入记录后订阅打开两次、关闭一次。修复后连续替换和同毫秒多会话均留空，原会话恢复时仍可显示，插入记录不重开订阅。`native/internal/webstudio/launcher_history_test.go:16–56` 验证 DSH 同时移位和换会话，关闭后重开才显示新会话。`go test -count=3 -race -tags=upstream ./internal/ring ./internal/webstudio ./internal/launcher -run 'MonitorTrail|MonitorDialogue|Folio|LauncherHistory|NativePreview|LauncherDialogue'` 覆盖的用例三轮通过。

### Round 2 既有发现复核

- F1 · R2 verified — `native/internal/webstudio/launcher_warm.go:132–166` 在仍被订阅时丢弃失效读取器并定时新建。核对 Fix1 第 63 行失败断言，`TestLauncherWarmRecoversBetweenSnapshots` 在同一行、同一来源下恢复，隐藏和任务失效用例均通过。
- F2 · R2 verified — `desktop/workflow-host/launcherVisits.ts:61–116` 分离托管与外部来源，`native/internal/webstudio/launcher_watch_read.go:167–190` 按任务代次、步骤和毫秒查回执。复核两侧失败日志和修复后测试，交接时首轮保留 Codex，外部或回执冲突时留空。
- F3 · R2 verified — `native/internal/ring/snapshot.go:74–76,259–265` 将事件读取位置传给正文和历史，`native/internal/evidence/dialogue.go:135–147,175–199` 校验文件及已提交边界。核对 Fix1 第 95 行的失败断言，`TestMonitorDialogueDuringProjection` 的十种情形及 DSH 分帧、预读领先用例通过。
- F4 · R2 verified — `native/internal/webstudio/launcher_history.go:35–47` 保留移动行的标识，`native/internal/ring/monitor_trail.go:44–55,79–84` 拒绝同毫秒的其他会话。核对第 40 行和第 108 行的失败日志，Codex 替换、DSH 移位替换与页签订阅用例均通过。
- F5 · R2 verified — `native/internal/evidence/dialogue.go:210–237` 计入已结束轮次、跨轮任务切换、待确认调用标识等元数据。核对 Fix1 第 130 行的失败断言，`TestWarmDialogueBoundsMetadata` 三个零消息样例均通过，确认超限不保留解析数组、主动打开可读、截断后可重新准备。

### F6 · blocker · native/internal/ring/step_dialogue.go:112
Evidence: 从轨迹悬停或打开正文后，`webstudio/launcher_preview.go:204–217`、`webstudio/launcher_dialogue.go:144–146` 会同时传入原始时间和已确认的 token。已登记任务中，第二个会话迟到地报告相同步骤和毫秒时，`desktop/workflow-host/launcherVisits.ts:77–83` 合并为一行，`ring/visits.ts:142–149` 仍返回两个 owner，同步骤不会设置 tied。原会话的 token 保持有效，`step_dialogue.go:112–130` 直接按 token 返回，跳过唯一性检查。此时历史摘录会按 `monitor_trail.go:43–49` 隐藏，悬停和从轨迹打开的正文却仍展示，违反 req:backend/desktop-sessions#monitor-visit。
- R2 open: 将带执行时间的请求统一做唯一性检查，再校验已有 token，保留仅按轮次选取的能力。可在 `step_dialogue_test.go:TestMonitorDialogueRoundResolution` 给原访问补入同毫秒的另一会话，用原 At 和 Token 再读，断言无正文。现有预览测试第 144 行人为插入两条可见行，未覆盖宿主合并后的输入。

### F7 · major · native/internal/evidence/dialogue_turns.go:53
Evidence: 悬停和完整对话将可取消的请求交给 ReadStep，`ring/snapshot.go:268` 经 ReadVisitAt 读取时却换成 `context.Background()`。未命中缓存、日志替换或超限后重读时，`evidence/dialogue.go:168–176,263–267` 的逐行检查永远观察不到取消。`webstudio/launcher_preview.go:68–76` 直到整次读取结束才释放共享读取器，切换后的新访问和预热也要等待。PRD 要求取消、隐藏或收紧范围后及时释放。
- R2 open: 让主动请求的上下文到达正文解析循环。现有 `launcher_dialogue_test.go:222–262` 在宿主调用时模拟超时与取消，应补充投影已完成、正文冷读时取消的回归用例，确认不继续扫描且下一次仍可读取。

### F8 · blocker · native/internal/ring/monitor_warm.go:51
Evidence: 同一项目有 A、B 两个活跃会话绑定同一任务时，此处只在整批开始前复验一次。`evidence/dialogue.go:58–65` 串行解析各会话，中间仅检查 ctx。若 A 的长日志解析期间 B 解绑但仍保持活跃，且 A 仍是当前任务，`webstudio/launcher_activity.go:32–34` 的活动会话集合和 `launcher_warm.go:98–116` 的任务键均不变，ctx 不会取消。B 的正文仍被打开和解析，`ring/service.go:180` 才在整批结束后拒绝返回。违反 PRD 中未绑定对话不提前读取的验收项。
- R2 open: 在上一份日志可能耗时的情况下，打开下一份前重新核对当前绑定。回归用例应断言 B 未被打开或解析，单独断言最后返回 ErrInactive 不能验证这一点。

### Round 2 — 2026-12-24
Diff: `3e6b117f37a23cdc6ed669751ddf2110bd997d32` → tree `0057c9f0edd8a1fa83d41d666d054e85344c41f2`，独立副本 `check2`，树间差异与 `check2.diff` 逐字节相同，`git diff --check` 通过
Reviewer: specrune-check
Candidate: red
New: F6, F7, F8
Verified: F1, F2, F3, F4, F5
Notes: 副本内 `go test -race -count=3 -tags upstream` 定向覆盖 webstudio、ring、launcher、evidence、follow 的预读、授权、绑定、增量、正文、轨迹、布局、取消和超时用例，均通过。核对主会话的 `check2-native.log` 与 `check2-desktop.log`，构建、格式、vet、类型、单元、竞态及集成检查完成，桌面 351 项及宿主 121 项通过。实测日志中，已预热 Codex 首次悬停至正文为 184–185 ms，隔离 DSH 为 125 ms，静止悬停更新为 1.568 s。新发现来自代码路径复核，现有测试没有触发上述条件。本轮仅追加本账本，未添加复现文件，未启动桌面或打包。

### F9 · minor · native/internal/launcher/observatory_cards.go:119
Evidence: 用签名构建 090619 在 3440 × 1304 的桌面查看四次 2.2 访问时，最近两次应显示 09:04:40 和 09:05:23。实际倒数第二个时间的开头被滚动窗口裁掉。系统控件树中该行确实包含完整八字符。属于 PRD 中步骤菜单文字可读性和长列表偏差。
- R2 open: 让多轮按钮区以完整按钮为宽度和初始滚动边界，优先选择能够区分各次访问的紧凑时间。保留滚动查看早期轮次、悬停提示完整时刻与原访问定位。测试至少包括三轮以上和跨分钟重复访问。

Verdict: red

### F6 · Fix1 fixed
悬停、轨迹打开的正文和历史摘录共用同一个访问校验。请求带执行时间时先按步骤和毫秒确认唯一访问，再核对已选标识。按轮次手动选择仍可凭标识刷新，补入更早的记录后保持原选择。
  Proof: red → green — `native/internal/ring/step_dialogue_test.go:95–119` 在修复前的工作区及 check2 的 Go overlay 中均复现。第 110 行用 20 毫秒和另一轮的标识 b 得到 40 毫秒的 `review 2`，第 116 行在第二个会话补报相同步骤和毫秒后，标识 a 仍得到 `review 1`。修复后两种请求均无标识和正文。加入 15 毫秒的访问后原访问移到第 2 轮，单独手选 a 仍可读。工作区 `go test -race -count=3 -tags upstream` 在 ring 和 webstudio 覆盖 MonitorDialogue、MonitorTrail、LauncherDialogue、NativePreview、LauncherHistory，三轮通过。

### F7 · Fix1 fixed
主动读取将请求的上下文从 ReadStep 经对话查询传到逐行解析。取消后丢弃未完成的读取，后续可重新读取。历史摘录共用同一请求的上下文，保留可选读取和超限跳过策略。
  Proof: red → green — `native/internal/ring/step_dialogue_test.go:137–170` 仅在宿主返回投影后开始计数，在第 16 次检查时取消。修复前的工作区及 check2 的 Go overlay 均在第 161 行报 `canceled=<nil>, err=<nil>, messages=65`。修复后取消返回 ErrInactive，标识及正文为空，取消后检查次数少于 32。重试得到从 visible 到 suffix 的全部 65 条消息，两次共调用宿主一次。`native/internal/evidence/dialogue_warm_test.go:101–107` 断言历史读取保留超限标记，主动读取仍得到全部 8193 条消息。工作区 `go test -race -count=3 -tags upstream -run 'MonitorDialogue|MonitorTrail|Conversation|ProjectedDialogue|WarmDialogueHonorsCancellation|ReadVisit|LauncherDialogue|NativePreview|LauncherHistory' ./internal/ring ./internal/evidence ./internal/webstudio` 三轮通过。

### F9 · Fix1 fixed
多轮访问按整组选择时间精度。三次及以上能用时分区分时显示时分，否则保留秒，仍有重复时显示毫秒。窗口宽度、初始位置和滚动停靠按完整按钮和按钮间距计算。窄卡减少可见数量，保留所有轮次、悬停完整时刻和原访问定位。
  Proof: red → green — `native/internal/launcher/observatory_folio_test.go:171–240` 修复前五组均失败。253 点宽四次访问选末次时，第 219 行显示 09:04:40 的按钮横跨 [−17.619995, 48.380005]，窗口仅 [0, 116]。选中间轮次时左右各裁掉一项，同秒访问在第 227 行显示相同时间。修复后同宽可容纳三个时分或两个时分秒按钮，窄卡、三至五轮、跨分钟、毫秒、悬停全文及滚回首轮打开原访问均通过。`go test -count=3 -race -tags upstream ./internal/launcher -run '^Test(Folio|Flow|DirectoryTextKeeps)'` 三轮通过。

### F8 · Fix1 fixed
每份对话日志打开前复核同一任务的活跃绑定。无共享监控来源时，独立事件扫描也在会话之间复核。预读失效时在锁内释放对话缓存，取消普通预览保留有效预读。
  Proof: red → green — `native/internal/ring/monitor_warm_test.go:76–132,134–184` 以 Go overlay 在 check2 复现。A、B 保持活跃，解析 A 时移除 B 的绑定。第 104、107 行记录旧版即使返回 ErrInactive 也已打开两份日志、残留两份缓存。无共享来源时两个 64 行日志在第 160 行计得 141 次上下文检查。修复后解析循环只观察到 A，失效后缓存为空。第 110、117、129 行验证单会话仍只查询三次活动范围、取消预览保留缓存、最后一份读取中解绑也清空缓存。第 159、181 行确认备用路径只扫一份，恢复后两份日志各追加一行的总检查数低于一次全扫。工作区 `go test -race -tags upstream -count=3 ./internal/ring ./internal/evidence -run '^(TestWarmMonitor.*|TestWarmDialogueIncrementalAndReplaced|TestWarmDialogueHonorsCancellationAndRetentionLimit|TestProjectedDialogueUsesCommittedDSHFrames|TestMonitorDialogueDuringProjection)$'` 三轮通过。

### Round 3 既有发现复核

- F6 · R3 verified — `native/internal/ring/step_dialogue.go:118–138` 先按步骤及执行毫秒排除歧义，再核对原标识。已对照 Fix1 指向的 `step_dialogue_test.go:110,116` 两项失败断言。用错误时刻的标识、迟到的同毫秒访问均无正文，单独按标识选轮仍能读到原访问。
- F7 · R3 verified — `native/internal/ring/snapshot.go:268`、`native/internal/evidence/dialogue_turns.go:49–53` 透传请求上下文，解析器在 `dialogue.go:269–272` 每行检查取消。对照 Fix1 的第 161 行失败断言，冷读中途取消后无标识或正文，重试得到完整 65 条消息，未再次请求宿主。
- F8 · R3 verified — `native/internal/ring/monitor_warm.go:42–62`、`native/internal/evidence/dialogue.go:61–70` 在各次读取间复核实时绑定，预读失效时 `step_dialogue.go:68–76` 在解锁前清空缓存。复核 Fix1 的第 104、107、160 行失败条件，解析 A 时解除 B 的绑定只会打开 A，备用事件扫描与恢复后增量用例通过。
- F9 · R3 verified — `native/internal/launcher/observatory_cards.go:97–187` 按整组选取可区分的时间精度，初始位置与停靠间距使用完整按钮宽度。核对 Fix1 的裁切及同秒重名断言，`observatory_folio_test.go:177–246` 五组定向测试通过，覆盖窄卡、居中、跨分钟及毫秒、完整提示和回到首轮。以上四项均在 check3 独立副本通过三轮竞态复测。

### F10 · major · native/internal/webstudio/launcher_preview.go:208–210
Evidence: `launcher/observatory_now.go:30` 的项目最新回复与 `launcher/peek_detail.go:93` 的悬停正文共用此入口。每次返回后，`launcher_preview.go:152` 按 1.2 秒间隔再次调用 ReadStep。`evidence/dialogue_turns.go:53` 固定传入 optional=false。遇到超过 8192 条消息、8192 个轮次或 8 MiB 保留预算的日志，`evidence/dialogue.go:174–181,194–203,251–257` 会清空超限标记的文件信息，从位置零重新解析，然后又只留下标记。文件完全没变也会循环全量解析。完整对话的定时刷新同样走这条路径（`launcher_dialogue.go:117,152`）。违反 PRD 增量跟进及设计中避免每次轮询全量扫描的要求。
- R3 open: 区分首次点击和自动刷新。让自动摘要、悬停及打开后的定时刷新在日志超限时避免反复冷读，保留主动打开并再次核验授权的能力。`evidence/dialogue_warm_test.go:75–108` 已验证超限后预热和历史摘录跳过、主动读仍返回 8193 条消息，可用相同样本连续轮询两次并按解析行数断言。

### F11 · major · native/internal/follow/observed.go:70
Evidence: 已登记项目的任务可有已脱离当前绑定的过往会话。投影前，`ring/snapshot.go:92–101` 遍历对应的会话记录，逐个调用 RecordedSession。这里仍用 `reader.Read`，`evidence/reader.go:71–72` 使用 context.Background()，外层循环也没有取消检查。若用户在读取第一份历史事件日志时切换或关闭预览，后面的历史文件仍会被逐一打开并扫描。这段时间 `webstudio/launcher_preview.go:68–76` 一直占用同一任务的读取通道，新的选择和预读都要等。该路径发生在 F7 已修正的投影后正文解析之前，违反 PRD 对取消后及时释放的要求。
- R3 open: 把同一请求的上下文传给历史会话的事件读取并在取消时结束遍历。可在 `ring/service_test.go:230–249` 的历史记录夹具上保留一个活跃绑定，再加入两份独立历史，验证第一份扫描中取消后第二份未打开，随后能重试。

### Round 3 — 2026-12-24
Diff: `3e6b117f37a23cdc6ed669751ddf2110bd997d32` → tree `78229d4df83b66c926937ed6576633ea39622361`。树间差异与 `check3.diff` 逐字节一致，隔离副本的 72 个变更文件逐个与树中对象一致，`git diff --check` 通过。
Reviewer: specrune-check
Candidate: red
New: F10, F11
Verified: F6, F7, F8, F9
Notes: 核对已更新的按需默认行为、设置持久化、临时与已登记范围、增量读取、来源和轮次、透明区域、中性黑影、增强对比度及多轮按钮。副本内对 ring、launcher、evidence、webstudio、follow 分批运行 `go test -race -count=3 -tags upstream` 定向用例，均通过。主回归日志显示原生格式、vet、普通和上游测试、竞态及集成检查完成，桌面构建、格式、类型检查、351 项桌面测试和 121 项宿主测试通过。核对签名构建和实际测量日志，Codex 按需悬停正文读取量为零，点击约 2.08 秒。启用后同轮悬停约 214 毫秒、点击约 99 毫秒，静止时同轮更新得到确认。隔离 DSH 启用后悬停约 119 毫秒，换轮 8–9 毫秒，静止更新约 1 秒。F10、F11 来自当前代码及测试覆盖范围核查，现有用例未检验这两条路径。本轮仅追加本账本，未修改副本，未运行桌面、实际会话或打包。
Verdict: red

主审已向用户同步前三轮记录。按最新的资源取舍要求，F10、F11 单独拆成 12-24-monitor-read-budget，核实前保持 open。常规三轮审查到此结束。新增范围的检查要核对两项修复的复现、选择的默认行为、用户可见的结果和整体交付，不降低原验收标准。

## 后续任务 12-24-monitor-read-budget 的修复记录

### F10 · major · native/internal/webstudio/launcher_preview.go:208–210
Evidence: 原任务第三轮发现已标记超限的日志在项目摘要、悬停与打开后的定时刷新仍会全量解析。
- Fix1 fixed: 自动读取避开已确认的超限日志。主动打开可读取一次，后续按绑定、唯一访问、步骤与归档边界、起始提问资格、工作区、文件及投影版本检查。只有未变时才沿用界面已有的最多 32 条，变化清除并提示重新打开。
  Proof: red → green — native/internal/ring/step_dialogue_budget_test.go:63,72,77 在已预热的 8193 条 Codex 消息上，原版两次预览与两次轮询各经过 8206 次取消检查、返回 8193 条，追加后为 8209 次和 8194 条。修复后各 8 次、追加后 10 次，均返回 0 条正文，两次主动打开分别得到 8193、8194 条。84–96 行覆盖边界、同毫秒歧义。webstudio/launcher_dialogue_budget_test.go:32,44,63,65 原版悬停和追加均自动发布 32 条，点击无提示。修复后 DSH 悬停提示按需查看，点击显示最近 32 条及刷新提示，补录保留原时刻，追加清空，重开可见新消息，解绑退出。evidence/dialogue_budget_test.go:26–73 还验证冷点击、嵌套项目、投影中追加及同时间同大小换文件。相关包定向竞态三轮通过。

### F11 · major · native/internal/follow/observed.go:70
Evidence: 原任务第三轮发现已登记项目的历史事件读取与外层循环没有处理请求取消。
- Fix1 fixed: 传入同一请求上下文，逐行读取、过滤及遍历历史会话时处理取消，末项中断也不再投影部分结果。
  Proof: red → green — native/internal/ring/snapshot_history_test.go:15–80 保留一个活跃绑定与两份或一份历史，在首份日志第 16 次检查取消。原版第 58 行打开两份历史，61 行未取消且得到 1 条正文，64 行仍投影 1 次。修复后只创建一个历史游标，返回 ErrInactive、空标识和空正文，投影 0 次。重试恢复 1 或 2 条访问、30 毫秒的 visible 正文与活跃会话，不变轮询不重复投影。go test -count=20 -race -tags=upstream ./internal/ring -run '^TestMonitorDialogueHistoryCancellation$' 通过。


后续任务 R1 已验证 F11。F10 因第 9 份日志与预读竞争而重新打开。

### F10 · Fix2

- Fix2 fixed: 自动读取只更新已有日志或占用空位，满 8 份后改由主动点击选择。已打开的超限日志仍复核授权、访问标识、步骤窗口、工作区、文件和投影版本，标记被移出时也能确认同一次展示，有空位才恢复小标记。
  Proof: red → green — 在工作区及 0ac33487 的隔离副本用 go test -mod=readonly -overlay 加入相同的失败用例。native/internal/ring/step_dialogue_budget_test.go:99–215 创建 9 个绑定和对应日志。A、H 各 8193 条，I 为超限与普通两组。原版 170–174 行 I 首次悬停分别 8230 / 1062 次取消检查，预热 A–H 22650 次，历史 A/H/I 8236 / 1068 次。点开后再预热，196 行超限 I 出现 poll lost I: unchanged=false messages=0，199 行第二次刷新又扫描 8230 次。普通 I 两轮各重扫 1062 次。修复后两组两轮悬停和轮询各 32 次，预热各 74 次，历史各 38 次。188 行点击各扫描一次，分别取 8193 条、1 条。202–212 行追加后分别 34 / 36 次，超限清空，普通增量，撤销后都无正文与标识。native/internal/evidence/dialogue_budget_test.go:52–84 另模拟标记被移出后其他 8 个会话填满的情形。原版 71 行 retained=false, want true。修复后不占第 9 个位置也能保留未变展示，有空位仅恢复标记，嵌套工作区、追加和替换仍失效。定向竞态三轮通过。

## 12-24-monitor-read-budget 的验收结果

- F10 verified — 子任务 R2 对照第九份日志的原失败断言、竞争回归以及单份超限样本，自动读取不置换，点击和追加的行为符合验收要求。
- F11 verified — 子任务 R1、R2 均核对历史事件中断、末份中断和重试成功。主审复核了同一隔离交付树。
- 子任务 R2 复核完整交付 3e6b117f 至 77c168cf，F1 到 F9 的原结论仍然成立，无新问题。沿用该轮 Candidate: green，保留前面三轮审查原始记录。
Verdict: green
