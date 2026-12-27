# Review ledger

承接 12-24-ring-live-prefetch 的 F10、F11，保留原编号。默认只跟随步骤，主动点开或明确开启预览后读取对话。

## Findings

### F10 · major · native/internal/webstudio/launcher_preview.go:208–210
Evidence: 原任务第三轮发现已标记超限的日志在项目摘要、悬停与打开后的定时刷新仍会全量解析。
- Fix1 fixed: 自动读取避开已确认的超限日志。主动打开可读取一次，后续按绑定、唯一访问、步骤与归档边界、起始提问资格、工作区、文件及投影版本检查。只有未变时才沿用界面已有的最多 32 条，变化清除并提示重新打开。
  Proof: red → green — native/internal/ring/step_dialogue_budget_test.go:63,72,77 在已预热的 8193 条 Codex 消息上，原版两次预览与两次轮询各经过 8206 次取消检查、返回 8193 条，追加后为 8209 次和 8194 条。修复后各 8 次、追加后 10 次，均返回 0 条正文，两次主动打开分别得到 8193、8194 条。84–96 行覆盖边界、同毫秒歧义。webstudio/launcher_dialogue_budget_test.go:32,44,63,65 原版悬停和追加均自动发布 32 条，点击无提示。修复后 DSH 悬停提示按需查看，点击显示最近 32 条及刷新提示，补录保留原时刻，追加清空，重开可见新消息，解绑退出。evidence/dialogue_budget_test.go:26–73 还验证冷点击、嵌套项目、投影中追加及同时间同大小换文件。相关包定向竞态三轮通过。

### F11 · major · native/internal/follow/observed.go:70
Evidence: 原任务第三轮发现已登记项目的历史事件读取与外层循环没有处理请求取消。
- Fix1 fixed: 传入同一请求上下文，逐行读取、过滤及遍历历史会话时处理取消，末项中断也不再投影部分结果。
  Proof: red → green — native/internal/ring/snapshot_history_test.go:15–80 保留一个活跃绑定与两份或一份历史，在首份日志第 16 次检查取消。原版第 58 行打开两份历史，61 行未取消且得到 1 条正文，64 行仍投影 1 次。修复后只创建一个历史游标，返回 ErrInactive、空标识和空正文，投影 0 次。重试恢复 1 或 2 条访问、30 毫秒的 visible 正文与活跃会话，不变轮询不重复投影。go test -count=20 -race -tags=upstream ./internal/ring -run '^TestMonitorDialogueHistoryCancellation$' 通过。

### F10 · major · native/internal/evidence/dialogue.go:168–195,210–214

- R1 reopened — 已对照 Fix1 指向的失败断言。单份 8193 条日志的两次预览、两次未变轮询均为 8 次检查，追加为 10 次，均无正文。主动打开、重开分别读到 8193、8194 条。DSH 限量显示和修订、换文件、嵌套工作区、窗口及歧义用例均通过。超限标记仍与整份缓存争用 8 个位置，超过容量时会丢掉有效的已选正文，并恢复自动全量扫描。
  Evidence: `webstudio/launcher_warm.go:38–56,130–164` 的定时预读与主动选择共用读取器。`ring/catalog.go:240–247,264–268` 允许同任务有 9 个活跃绑定 A 至 I，`ring/monitor_warm.go:41,62` 每轮只准备前 8 个。预读 A 至 H 后点击超限的 I，`evidence/dialogue.go:158–185,212` 按最久未用顺序淘汰 A，留下 B 至 I。下一轮再依次预读 A 至 H，B 至 I 会依次被淘汰。即使 I 的授权、时间、文件、工作区和投影完全未变，第 173 行也因缓存项为空而无法沿用已选正文。`webstudio/launcher_dialogue.go:148–158` 清除正文和 Previous，再次自动刷新将从第 178 行新建空游标，在第 195 行全量扫描 I。悬停 I 与后台预读交替执行也会反复全扫。该路径违反子任务“无变化的定时刷新中保持可读”和“不重复从头扫描”。现有 `ring/step_dialogue_budget_test.go:35–78` 只绑定一份日志，未覆盖淘汰。
  建议在固定预算下让自动读取和预读共用容量分配规则，保留对已选版本的独立校验。加入 9 份绑定的交替预读、悬停、主动打开和轮询用例，断言未变时正文保留、自动读取不重扫，追加或撤销后清除。上述淘汰路径依据代码及顺序推演，未在副本添加复现文件。

### F11 · major · native/internal/follow/observed.go:70–75

- R1 verified — 对照 Fix1 中 `ring/snapshot_history_test.go:58,61,64` 三处原失败断言。`evidence/log.go:77–83` 在逐行读取时处理取消，`follow/observed.go:70–75` 透传上下文并中止筛选，`ring/snapshot.go:93–109` 在下一份及末份之后阻止不完整投影。两份和单份历史用例均只创建一个历史游标，取消不返回标识和正文，宿主调用为零。重试恢复正确访问，不变轮询复用投影。

## Rounds

### Round 1 — 2026-12-24
Diff: 子任务 `78229d4df83b66c926937ed6576633ea39622361` → `0ac33487e0f60dbe84e760555b404d4553705ea1`。完整交付 `3e6b117f37a23cdc6ed669751ddf2110bd997d32` → 同一目标树。两份树间差异均通过 `git diff --check`，完整补丁与 `resource1.diff` 逐字节相同，隔离副本的 76 个变更文件与目标树对象一致。
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F10
Verified: F11
Notes: F1–F9 既有结论仍成立。核对了相同快照下的预读恢复、逐次托管来源、投影与日志位置一致、历史访问身份、元数据预算、同毫秒歧义、正文解析取消、逐份绑定复核及多轮按钮可见性。隔离副本内对子任务四项回归和 evidence、ring、webstudio、follow、launcher 的相关用例运行 `go test -race -count=3 -tags=upstream`，全部通过。父任务的默认步骤、手动打开、可选实时预览及关闭清理、原生布局和黑色字影、增强对比度和范围收紧均有覆盖。交付日志显示原生格式、vet、普通及上游测试、竞态和集成检查通过，桌面构建、类型检查、351 项桌面及 121 项宿主测试通过。
实测记录：`check-done-*.log` 中 Codex 和隔离 DSH 默认悬停的正文读取均为零。相同的 1519.626 MiB Codex 步骤日志，首图采样中默认和启用预读的 CPU 时间为 3.687 秒和 5.753 秒。该数字只用于对照监控驱动。默认点击 2.086 秒定位到访问，该样例消息数为零。开启后已预热悬停 178–184 毫秒，另一次静止测试确认同一访问下得到 1 条消息。DSH 默认点开 16 毫秒、预热悬停 120 毫秒、换轮 8–9 毫秒、静止追加 994 毫秒。本轮仅复核交付日志及隔离副本，未启动 App、打包、读取私人会话或修改源码，仅追加本账本。
Verdict: red

### F10 · Fix2

- Fix2 fixed: 自动读取只更新已有日志或占用空位，满 8 份后改由主动点击选择。已打开的超限日志仍复核授权、访问标识、步骤窗口、工作区、文件和投影版本，标记被移出时也能确认同一次展示，有空位才恢复小标记。
  Proof: red → green — 在工作区及 0ac33487 的隔离副本用 go test -mod=readonly -overlay 加入相同的失败用例。native/internal/ring/step_dialogue_budget_test.go:99–215 创建 9 个绑定和对应日志。A、H 各 8193 条，I 为超限与普通两组。原版 170–174 行 I 首次悬停分别 8230 / 1062 次取消检查，预热 A–H 22650 次，历史 A/H/I 8236 / 1068 次。点开后再预热，196 行超限 I 出现 poll lost I: unchanged=false messages=0，199 行第二次刷新又扫描 8230 次。普通 I 两轮各重扫 1062 次。修复后两组两轮悬停和轮询各 32 次，预热各 74 次，历史各 38 次。188 行点击各扫描一次，分别取 8193 条、1 条。202–212 行追加后分别 34 / 36 次，超限清空，普通增量，撤销后都无正文与标识。native/internal/evidence/dialogue_budget_test.go:52–84 另模拟标记被移出后其他 8 个会话填满的情形。原版 71 行 retained=false, want true。修复后不占第 9 个位置也能保留未变展示，有空位仅恢复标记，嵌套工作区、追加和替换仍失效。定向竞态三轮通过。

### Round 2 既有发现复核

- F10 · R2 verified — 已对照 Fix2 的失败断言与目标树。 `native/internal/evidence/dialogue.go:172–205,225–233` 在自动读取满 8 份时保留已有位置，只有主动打开可置换一份。已选超限日志按原访问、窗口、工作区及文件、投影版本确认，即使标记被移出也不占第 9 个位置。 `native/internal/ring/step_dialogue_budget_test.go:99–215` 两组各三轮竞态复测一致。A 至 H 预热后，I 的悬停与轮询各 32 次检查，预热 74 次，历史 A/H/I 38 次。点击超限 I 为 8230 次、8193 条正文，普通 I 为 1062 次、1 条正文。之后两次未变轮询继续保留展示。追加后分别 34、36 次，超限清空、普通增量，撤销后均无正文及访问标识。 `native/internal/evidence/dialogue_budget_test.go:52–107` 复核移出标记、占满及释放位置、嵌套工作区、投影后追加和同大小同时间换文件。单日志 8193 条、步骤边界和同毫秒歧义，以及 DSH 悬停提示、点击后展示最近 32 条、重开读到追加内容的用例均通过。
- F11 · R2 verified — 复核 Fix1 及 R1 结论。 `native/internal/follow/observed.go:70–75` 将取消信号传至逐行读取和过滤，`native/internal/ring/snapshot.go:93–109` 在下一份历史及最后一份结束时检查取消。 `native/internal/ring/snapshot_history_test.go:15–80` 的两份、单份历史用例均在第一份中断，只创建一个历史游标，无投影、访问标识或正文。重试恢复 30 毫秒的原访问与完整会话，未变轮询复用投影。

### Round 2 — 2026-12-24
Diff: 本轮 `0ac33487e0f60dbe84e760555b404d4553705ea1`、子任务 `78229d4df83b66c926937ed6576633ea39622361`、整体交付 `3e6b117f37a23cdc6ed669751ddf2110bd997d32` 分别对比目标树 `77c168cf7fadf306153813ec855ed3bda6ccc5bc`。三份 `git diff --check` 均通过，完整二进制补丁与 `resource2.diff` 字节一致，隔离副本 76 个变更文件与树对象逐一匹配。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F10, F11
Notes: 按两份 PRD、设计和 check.jsonl 的三份规范检查，父任务 F1–F9 既有结论仍成立。相同快照恢复、托管与外部逐次来源、投影和正文一致性、历史访问身份、元数据预算、同毫秒歧义、正文取消、逐份复核绑定、完整轮次按钮均有回归覆盖。旧配置默认关闭，项目和记录摘要不主动读对话，保留点开查看。开启后可在月相预热，关闭、隐藏、范围收紧和皮肤回退会取消订阅。复核菜单定位、长列表、透明输入区域、黑色字影和增强对比度。
检查：在 resource2/native 对 evidence、ring、follow、launcher、webstudio 跑 `go vet -mod=readonly -tags=upstream`，定向 `go test -mod=readonly -race -count=3 -tags=upstream` 通过，另对 launcher 的目录、月相、流程图、星环命中与切换用例复跑两轮竞态，均通过。交付日志 resource2-native.log、resource2-desktop.log 显示格式、普通及上游测试、竞态、集成、构建和宿主类型检查通过，桌面 351 项、宿主 121 项通过。构建日志有 Vite 包体大小及第三方模块指令警告。
实测范围：复核 check-checked-*.log。Codex 与隔离 DSH 默认悬停均无正文读取。按 body 和 prepared 两次同为 1520.252 MiB 的步骤日志对照，首图阶段监控驱动 CPU 时间为 3.700 秒与 5.739 秒，默认点击 2.063 秒，开启后预读就绪 3.144 秒，悬停 185 毫秒、点击 103 毫秒，两次都定位第 4 轮并取得 1 条消息。另一次静止更新确认同一访问。DSH 默认点击 17 毫秒，预热后悬停 121 毫秒，换轮 8–10 毫秒，静止追加 998 毫秒。这些耗时只反映采样的监控驱动和访问，不代表整机或桌面应用总开销。仅向本账本追加记录，未启动 App、打包、读取私人对话或编辑代码。
Verdict: green

主审复核 77c168cf 的隔离补丁与验收日志。自动读取不置换第九份，已选未变可保留，失效内容不沿用。F10、F11 均已验证，父任务 F1 到 F9 无回归。签名 App 重新打开后设置仍关闭，实际点开审查并从第 4 轮回到第 1 轮再回到第 4 轮，确认正文随选中访问变化，加载状态正常结束。
