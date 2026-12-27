# Review ledger

## Findings

### F1 · blocker · native/internal/evidence/relay_evidence.go:48
Evidence: 任务归属须符合 PRD 第四项验收和 req:backend/desktop-sessions#readonly-receipts。Pi 和 OpenCode 共用的 relayCommand 把含 && 的切换命令整体丢弃。同一会话在已存在的 A、B 两个任务间依次成功执行 `specrune task start A`、`specrune task start B && pwd`、`specrune context --mode phase --step 2.3`、`specrune task start A`，最后指针属于 A。传给 scope.go:69–116 的事件只有 A、2.3、A，own 在中间仍为真，relay_evidence.go:115–125 会把 B 的回修算给 A。
- R1 open: 将切换边界和可证实的步骤分开处理。即使无法为混合命令记成功步骤，也要阻止后续回执继续归入先前任务。两个客户端都需覆盖上述 A → B → A。
- Fix1 fixed: `native/internal/evidence/relay_evidence.go:31–119` 将复合命令中可能执行的任务切换保留为内部边界。即使最后一条命令失败、缺少可读输出或工具指定的目录不符，也不沿用先前任务。仅明确的单条成功命令可记录步骤，确认切回后恢复归属。
  Proof: red first — `native/internal/evidence/relay_session_test.go:149,292` 修复前在 Pi 和两种 OpenCode 库均得到 `[1.4 2.3 1.4 1.1 1.2 1.4 1.3 1.4 3.2]`，误计 2.3、1.2、1.3。修复后均为 `[1.4 1.4 1.1 1.4 1.4 3.2]`。同文件第 155、300、328 行的空输出及 shell 包装断言同样先失败后通过。

### F2 · major · native/internal/evidence/opencode_receipts.go:23
Evidence: 设计要求切换目录时禁止继承进度。OpenCode 两种库的查询分别在第 23、44 行只检查 workdir。使用 relay_session_test.go 的表结构在内存 SQLite 运行源码中的两条查询，项目和消息根均为 /here，成功的 2.1 命令带 `state.input.cwd=/foreign`，两次均得到 (/here, /here)，第 106–110 行通过目录校验。改用 workdir 则均得到 (/here, /foreign)。实时 ACP 在 runner/interactive_opencode.go:166–168、180–182 对两种字段都拒绝，回读时却能把外部项目步骤加入本项目。
- R1 open: 两种库均独立验证 cwd 和 workdir，任一提供的目录不符即拒绝。覆盖仅传 cwd 及两字段冲突。
- Fix1 fixed: `native/internal/evidence/opencode_receipts.go:25–26,46–47,109–113` 从两个版本的工具记录分别读取 cwd 和 workdir，逐项与已验证的会话目录核对。
  Proof: red first — `native/internal/evidence/relay_session_test.go:135–136` 的 v1、v2 修复前均得到 `[2.1 2.2 1.1 1.2 3.1]`。仅 cwd 指向外部和 cwd、workdir 冲突的回执均被过滤后，两次读取都得到预期的 `[2.1 2.2 3.1]`。

### F3 · blocker · native/internal/evidence/pi_store.go:116
Evidence: PRD 第三项验收及 research/existing-sessions.md 的实施建议第 3、4 项要求确认前后核对当前分支最后完成的消息。Pi v3 的用户消息 u 后有已完成的 assistant 消息 a。若确认期间在原文件追加一个 parentId 指向 u 的 model_change 节点，当前分支最后消息已变回 u。piRecord 未读 parentId，第 157–174 行跳过元数据仍选 a。relay_session.go:24–26、79–86 根据同一文件和同一个 a 继续认定已完成且授权匹配。runner/interactive_pi.go:124–131 检查的 RPC 空闲状态也无法证明原分支完成。只读端 pi_receipts.go:45 已拒绝此类非线性记录。
- R1 open: 校验尾部元数据所属的父链和当前分支的实际末条消息，无法核实时停止。覆盖确认期间元数据接在 a 后和改接 u 后的两种情形。
- Fix1 fixed: `native/internal/evidence/pi_store.go:146–174` 在原有 1 MiB 尾读范围内从最后一条元数据逐级核对 `parentId`，直到最近一条消息。改接、缺失标识、循环或超出读取范围时停止续接。同一条已完成回复后追加正常元数据仍保留原授权。
  Proof: red first — `native/internal/evidence/pi_store_test.go:53` 的 `TestPiResumeMetadataChain/reparented_to_user` 和 `reparented_below_leaf` 修复前均报 `unverified branch: matched=true, err=<nil>`。隔离副本中取消父标识传递后同一断言再次失败，修复后全部 8 个子用例通过 `go test -race`。

### F4 · major · native/internal/follow/upstream.go:283
Evidence: req:backend/desktop-sessions#readonly-receipts 要求更换运行后撤销上一来源的进度。原生第 283–287 行构造外部会话时未传 Started。若同一任务、同一会话 ID 在相邻轮询之间换成创建时间不同的新记录，desktop/workflow-host/follow.ts:508 的来源键仍相同，第 284 行会合并上一轮步骤。在内存直接调用 taskHistory 和 observedProgress，旧记录只有 2.2，新记录只有 2.1，两端按原生数据均得到 [2.1, 2.2]，传入新 started 均仅得到 [2.1]。observedSessions.test.mjs:179 的 started 由测试手填，未覆盖原生传输。
- R1 open: 向服务传递已核验的客户端会话创建时间或等价的稳定运行标识。验证同一运行的短轮询保留历史，同 ID 换运行时清除旧步骤。
- Fix1 fixed: `native/internal/evidence/pi_receipts.go:124–125` 和 `opencode_receipts.go:92` 读取已核验的原生创建时间，经 `relay_evidence.go:186` 和 `native/internal/follow/upstream.go:285` 传给 Session.Started。Pi 仅在创建时间相同时复用已读取的记录。
  Proof: red first — `native/internal/follow/relay_integration_test.go:44,57–61` 使用 Pi v3、OpenCode v1/v2 合成原生记录调用 Go Feed 和工作流服务。修复前 Started 为 0，换运行后 graph/load 返回 `map[2.1:{running} 2.2:{done}]`。修复后三者均在同一运行的短轮询保留 2.1 和 2.2，换运行后只剩 2.1。两包均通过 `go test -race -tags=upstream` 和 `go vet -tags=upstream`。

## Rounds

### Round 1 — 2026-12-26
Diff: /private/tmp/wl-relay.xrBMJxvG/changes.txt 列出的 147 条路径与同目录 base 逐文件对照，另核对本任务文档。
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4
Verified: none
Checks: 直接核对 Go、TypeScript、离线包四端能力清单通过。内存 SQLite 和工作流服务分别复现 F2、F4。复核 validation.md 及 race-app、final-ui、native-final、wk-all、relaypack 日志。按分工未重跑构建或实装客户端。
Verdict: red

## Findings — R2

### F1 · blocker · native/internal/evidence/opencode_receipts.go:35,55
- R2 reopened: 原来的短命令复现已修复。核对 relay_session_test.go:149,155,292,300,328、full-switch-red.log 和 race-latest.log 后，确认短命令的同会话 A → B → A 在两个实装客户端都通过。两版 OpenCode 查询仍会在 relay_evidence.go:84 的长命令保护之前剔除整行。内存 SQLite 执行两条原查询，依次插入 `specrune task start test`、`specrune task start neighbor && cat <<'EOF'` 加换行及 4096 个 x 的 here-document、2.3、重新启动 test，均只返回第 0、2、3 条。改为 8 个 x 就返回全部四条。scope.go:69–116 仍会把 2.3 归给 test。应在限制命令大小的同时保留潜在的切换边界，补两版原生查询的回归。
- Fix2 fixed: `native/internal/evidence/opencode_receipts.go:16–27,48,68,120–123` 两代查询均限制传给 Go 的命令为 4096 字节。超限时在 SQLite 中忽略大小写检查完整命令，可能切换任务时只返回内部边界，不将截断内容计作成功步骤。
  Proof: red first — `native/internal/evidence/relay_session_test.go:162–178` 的 `TestOpenCodeNativeStore` 在两代库分别覆盖长文本前后启动任务及混合大小写创建任务。修复前六个用例在第 176 行均报 `visits = [1.4 2.3 1.4], want [1.4 1.4]`。修复后六项均符合预期，第 178 行的普通长文本、补空格超长步骤均保留后续合法的 2.3。隔离运行 `go test -count=1 ./internal/evidence` 通过。

### F2 · major · native/internal/evidence/opencode_receipts.go:25–26,46–47,109–113
- R2 verified: 两版查询各自返回 cwd 和 workdir，Go 逐项核对。relay_session_test.go:123–136 覆盖只有 cwd、两种字段冲突和两者均匹配的情况。核对修复前错误步骤的 Proof 和 race-latest.log，两版 TestOpenCodeNativeStore 均通过。

### F3 · blocker · native/internal/evidence/pi_store.go:146–174
- R2 verified: 尾部元数据逐项比对父节点，无法追溯到最后回复时拒绝。pi_store_test.go:29–36,47–53 分别断言同分支成功、改接用户消息和无法核验的尾部失败。核对 Proof 的失败断言及 race-latest.log 中全部 8 项通过记录。

### F4 · major · native/internal/follow/upstream.go:285
- R2 verified: pi_receipts.go:124–125、opencode_receipts.go:92 取得原生创建时间，经 relay_evidence.go:186 和 upstream.go:285 传给工作流服务。relay_integration_test.go:43–61 直接检查 Started 及图内状态。核对 Proof、fix-identity.log 和 race-latest.log，Pi v3 与 OpenCode 两版均保留同一运行的短轮询进度，换运行时清除旧步骤。

### F5 · blocker · native/internal/webstudio/binding.go:185–201
Evidence: PRD 第三项验收及 research/relay-capabilities.md 建议第 2 项要求接管拒绝同名重建。保留任务指针和应用报告，在首次打开确认框前将原生会话替换成同目录、同 ID、创建时间比指针和原阶段结束时间晚一天、末条正常完成的新会话。外部入口只比对任务目录代次和指针，保存阶段入口 plans.go:120–130,241–252 只传任务、宿主和会话号。relay_session.go:24–26 的 created 仅在本次确认前后比较，两个入口都会把新会话的证明当成原会话。F4 的只读来源区分不能替代接管核验。
- R2 open: 对两种原生来源独立核实会话创建时间与原绑定或保存阶段相容，拒绝创建时间明确晚于原证据的目标。覆盖列表与实际续接、无发送和正常同一会话继续追加。
- Fix1 fixed: `native/internal/evidence/relay_session.go:24–28` 按原生创建时间判断会话在原记录时是否已存在。`native/internal/webstudio/binding.go:189–199` 核对指针 last_seen_at，整秒值按该秒末核验，毫秒非零时保留精度，文件修改时间不作凭据。`plans.go:115–139,249–265` 对历史列表、详情和实际续接均核对原步骤 SessionAt，仅缺失时用 EndedAt，无时间或时间矛盾则拒绝。
  Proof: red first — `native/internal/webstudio/relay_resume_identity_test.go:138,142,146,156,199–200` 的 OpenCode 和 Pi recreated 修复前均有两个列表各误返 1 条、详情可续接、两路 studio_continue 均误入确认框。用临时 Go overlay 令 `relay_session.go:27` 恒为真后相同断言再次失败。恢复后 22 个子用例全部通过，拒绝时未进入确认或启动任务，正常追加后重新确认可通过 Bind，确认期间改绑则停止。两包相关用例通过 `go test -tags=upstream`。

### F6 · major · native/internal/runner/interactive_opencode.go:214–222
Evidence: PRD 第 45 行明确审批不得打印密钥或整段对话。把 interactive_clients_test.go:121 的正常单次批准样例的 rawInput 改成 `{"command":"pwd","headers":{"Authorization":"Bearer SYNTHETIC"},"messages":[{"role":"user","content":"SYNTHETIC"}]}`，整个对象会原样拼入审批。interactive_pi.go:276–287 对工具输入和扩展确认文本也直接传递。interactive_tools.go:11–21 只限制大小和非空，desktop/src/workflow/studio/Decisions.tsx:66 直接显示 q.message。
- R2 open: 两协议在构造审批前识别明确敏感字段及完整消息数据。无法安全说明操作时拒绝本次请求，避免让用户在动作内容不清楚时批准。用合成数据覆盖普通命令、敏感参数与拒绝后不执行。
- Fix1 fixed: `native/internal/runner/interactive_tools.go:17–70` 在构造审批前检查嵌套参数、命令、标题及 Pi 扩展确认文本，含明确凭据、对话记录或缺少具体命令的 shell 请求直接拒绝。`interactive_opencode.go:213–232` 与 `interactive_pi.go:265–298` 返回各自的取消回执，不授予工具权限。正常请求完整显示操作并保留单次审批。
  Proof: red first — `native/internal/runner/interactive_approval_test.go:29–30,40–48,98–99` 修复前在两端的 nested_header、messages 和 Pi 的 private_title、private_message 用例中均报 `questions=1 declined=false`，回执错误允许，Pi 工具也被标记为已批准。修复后敏感请求无弹窗、无输出、无授权，普通 `specrune context` 仍可见并只批准一次。隔离 `go test -race -tags=upstream` 通过 11 项相关测试，含 47 个新增子用例，见 approval-f6-red、approval-f6-edge-red、approval-f6-race 日志。

### F7 · major · native/internal/webstudio/relay_external_integration_test.go:32–35,68–76,130–165
Evidence: PRD 第四项验收要求隔离实装客户端与本地模型覆盖无绑定和并发隔离。该测试两种客户端依次运行，每次只存在一条活动会话。relay_four_integration_test.go:65–143 验证串行交接。desktop/workflow-host/observedRounds.test.mjs:83 覆盖合成回执的时间并列，未经过两种原生存储和同项目活跃会话选择。已核对本轮验证记录，尚缺同时运行的实装证据。
- R2 open: 在同一隔离项目里同时保持两个真实客户端活跃，先检查未绑定的会话无法认领另一个会话的任务，再检查各自绑定不同任务时的归属、步骤隔离及结束后的清理。记录执行结果。
- Fix1 fixed: `native/internal/webstudio/relay_external_integration_test.go:38–141` 为同一隔离项目中的实装 OpenCode 和 Pi 分别提供本地模型，工具执行后独立暂缓最终回复。`relay_concurrent_integration_test.go:95–136` 交换两端的启动顺序，检查未绑定端只显示对话、分别绑定后 demo 只出现 1.4 → 2.1 且 other 只出现 1.4 → 2.2、忙碌时不可接管、先后退出后仅保留仍活跃的会话并最终清空。
  Proof: mutation — `/private/tmp/wl-relay.xrBMJxvG/concurrent.log` 中 `TestExternalClientsConcurrent/opencode-first` 和 `pi-first` 均通过。临时 Go overlay 只移除 `native/internal/follow/upstream.go:196` 的 `slices.Contains(sessions, b.binding.Key)` 条件，`f7-red.log` 中两方向均在 `native/internal/webstudio/relay_concurrent_integration_test.go:108` 断言失败，未绑定的 Pi 和 OpenCode 分别误得 `"active" "Relay"`。核对原文件和两份测试与通过时的隔离副本逐字节一致。

## Rounds — R2

### Round 2 — 2026-12-26 UTC
Diff: /private/tmp/wl-relay.xrBMJxvG/changes.txt 的 151 条路径对照同目录 base，另核对 .specrune/spec/backend/desktop-sessions.md 及本任务记录。
Reviewer: specrune-check
Candidate: red
Reopened: F1
New: F5, F6, F7
Verified: F2, F3, F4
Checks: 以 SQLite 内存库复现长命令缺失。运行前端客户端能力、上游面板适配及三平台打包清单检查。独立校验 verified 目录中 macOS arm64、Windows x64/arm64 的 21 个归档摘要、SQLite 许可证和 Windows 各三个 PE 程序的架构，三包均无 Claude 安装包。复核 validation.md、full-switch-red、fix-identity、race-latest、final-ui、native-final、wk-all 和 relaypack 日志。按分工未运行客户端或重建发行包，Windows 仅核对交叉构建与文件。仅追加本记录。
Verdict: red

## Findings — R3

### F1 · blocker · native/internal/evidence/relay_evidence.go:61,79–84,102–119
- R3 reopened: 已核对两次修复的 Proof，原短命令、两代 OpenCode 的超长命令和切换前后各项对照均通过。仍有实际切换未被识别。短命令只检查小写 `specrune`，解析时仅拆开 `env` 等少数包装，`command specrune task start .specrune/tasks/other && pwd` 没有留下切换边界。根据 scope.go:69–116，原任务仍被视为后续阶段的归属方，违反 req:backend/desktop-sessions#readonly-receipts。
  Evidence: 在隔离副本中，仅在编译测试时通过标准输入把 relay_session_test.go:41 的命令分别换成 `command specrune task start neighbor && pwd` 和 `SpecRune task start neighbor && pwd`。TestOpenCodeNativeStore/1、/2 及 TestPiNativeStore 两次均在第 149、318 行得到 `[1.4 2.3 1.4 1.1 1.4 1.4 3.2]`，预期 `[1.4 1.4 1.1 1.4 1.4 3.2]`。未改源码或测试文件。
  Evidence: 对照主会话隔离实测的 switch-command.go、switch-command.log，OpenCode 和 Pi 均在下一步前核实指针已切到 other。回到 demo 后，监控和星环均显示 `1.4 → 2.1 → 2.3 → 1.4 → 2.2 → 2.3 → 2.2`，多出的第一条 2.3 属于 other。switch-case.go、switch-case.log 中混合大小写仅 Pi 实际切换并复现，OpenCode 在该次试验没有切换。建议保留此类潜在切换边界，无法确认归属时暂停计步，直到再次确认归属。两个原生来源均需覆盖。
- Fix3 fixed: `native/internal/evidence/relay_evidence.go:54–217` 分开判断明确的单条命令和可能切换任务的调用。后者检查命令包装、路径、大小写、扩展名、嵌套脚本及控制流，只暂停归属。Pi 和 `opencode_receipts.go:16–72` 的两代查询均在 4096 字节上限外保留可能的边界，超长或失败的命令不能计步。
  Proof: red first — `native/internal/evidence/relay_session_test.go:341–367` 的 command、mixed_case、nested_failure 和 conditional 在 OpenCode v1、v2 和 Pi 均误得 `[1.4 2.3 1.4 2.2]`，修复后均为 `[1.4 1.4 2.2]`。超长分段引号同样先失败后通过。第 166 行的两版 error 状态由 `[1.4 2.3 1.4]` 恢复为 `[1.4 1.4]`。见 `/private/tmp/wl-relay.xrBMJxvG/r4-f1-{red,edge-red,error-red,green,race,upstream}.log`，整个 evidence 包通过普通、竞态及 upstream 测试和 go vet。

### F2 · major · native/internal/evidence/opencode_receipts.go:37–38,57–58,126–130
- R3 verified: 两代查询均读取 cwd、workdir 并分别核验。核对原 Proof 后重跑 TestOpenCodeNativeStore，两版均排除了仅 cwd 指向其他目录或两项冲突的命令。

### F3 · blocker · native/internal/evidence/pi_store.go:146–174
- R3 verified: 复核原 Proof 并重跑 TestPiResumeMetadataChain。尾部元数据按父节点回溯到最近完成回复，改接用户消息、父节点无法核实和超出尾读范围均拒绝，同分支追加保留授权。

### F4 · major · native/internal/follow/upstream.go:285
- R3 verified: 复核原 Proof 并重跑 TestRelayFeedRunIdentity。原生创建时间经 relay_evidence.go:186 传入工作流服务，Pi v3 和 OpenCode 两版都在同一运行的短轮询保留进度，同 ID 换运行后清除旧步骤。

### F5 · blocker · native/internal/webstudio/binding.go:189–199、plans.go:115–139,249–265
- R3 verified: 对照原 Proof 和 race-latest.log 中 22 个子用例，重跑 TestRelayResumeIdentity 通过。外部入口按指针时间核验，保存阶段用原会话记录时间，缺失时用结束时间。创建时间晚于相应凭据则列表及直接续接均拒绝，原会话正常追加后需重新确认。指针只有秒精度时的限制已在 validation.md 说明。

### F6 · major · native/internal/runner/interactive_tools.go:17–26,48–62
- R3 reopened: 已复核原 Proof、approval-f6-red.log 和 approval-f6-race.log，重跑原有隐私用例通过。仍有明确凭据和缺少操作参数的审批进入界面，违反 PRD 第 45 行及 req:backend/desktop-sessions#confirmed-resume。凭据规则未识别 curl 的用户密码选项，非 shell 工具只拒绝 nil 输入，空对象仍可获批。
  Evidence: 通过编译器标准输入给 interactive_approval_test.go 的 TestRelayToolApprovalPrivacy 增加两组纯合成审批帧。其一为 bash，命令文本为 `curl --user alice:SYNTHETIC https://example.test`。其二为 edit，标题仅 `edit`，输入为 `{}`。OpenCode 的待处理工具分别为 execute、edit，Pi 为 bash、edit。两端各两项均报 `questions=1 declined=false`。Ask 收到的消息保留完整合成凭据或只有工具名和空对象，原测试的同意回调使两端均返回允许。普通命令和嵌套 Authorization 对照均通过。界面在 desktop/src/workflow/studio/Decisions.tsx:66 显示该消息。未运行示例命令或访问网络。建议在生成审批前拒绝明确带密码的请求和无法说明实际编辑动作的请求，覆盖两端无弹窗、无授权。

- Fix2 fixed: `native/internal/runner/interactive_tools.go:20–60,65–117` 在两端共用的审批入口检查用户和代理用户选项所带的口令，覆盖短选项、引号、分开的参数、嵌套文本、标题和 Pi 扩展确认。工具须提供实际参数，编辑须有可识别的文件目标或补丁。拒绝时不发问、不输出内容，各端只返回取消回执。
  Proof: red first — `native/internal/runner/interactive_approval_test.go:29–30,40–48,63,78,131–132,145–147` 的 `empty_edit`、`user_password` 及 Pi 扩展确认等 37 个子用例在修复前报 `questions=1 declined=false` 和错误授权。另有 9 个引号、续行、分字段参数及纯工具名用例先失败。修复后 109 个审批子用例均通过，`pwd`、`specrune context`、附带说明的 `git status -u` 和普通文件编辑只审批一次。见 `/private/tmp/wl-relay.xrBMJxvG/` 下 `r4-f6-red.log`、`r4-f6-edge-red.log` 和 `r4-f6-final-race.log`。runner 整包通过 `go test -race -tags=upstream` 与 `go vet -tags=upstream`，本组未启用实装客户端。
  Proof: red first — 补查 `native/internal/runner/interactive_approval_test.go:105–124,127,143,153–154` 的 `path_alone`、`empty_change`、`partial_change`、`missing_new` 等，两端共 26 项在修复前报 `questions=1 declined=false`，见 `r4-f6-file-red.log`。`native/internal/runner/interactive_tools.go:99–135` 逐项核验替换前后的文本，写入须提供目标及字符串内容。两版 OpenCode 与 Pi 的合成帧覆盖添加、删除、写空文件及补丁，空字符串与缺失字段分别断言。149 个审批子用例及 runner 整包竞态检查、静态检查通过，见 `r4-f6-file-green.log`、`r4-f6-file-race.log` 和 `r4-f6-file-vet.log`。前一条 Proof 的 Pi 授权及扩展确认现位于测试文件第 153–154、167–169 行。

### F7 · major · native/internal/webstudio/relay_concurrent_integration_test.go:95–136
- R3 verified: 对照临时变体及 f7-red.log、concurrent.log、race-latest.log、packaged-hosts.log。去掉 upstream.go:196 的活动会话筛选后两种启动顺序均在第 108 行错误显示另一会话的任务。现有代码两种顺序均通过，实装用例覆盖未绑定、同项目不同任务、忙碌拒绝和先后结束。

## Rounds — R3

### Round 3 — 2026-12-26 UTC
Diff: /private/tmp/wl-relay.xrBMJxvG/changes.txt 中 154 个产品文件逐项对照同目录 base，均与 build、release-build 的文件内容一致。另核对本任务文档及 .specrune/spec/backend/desktop-sessions.md。
Reviewer: specrune-check
Candidate: red
Reopened: F1, F6
New: none
Verified: F2, F3, F4, F5, F7
Checks: 隔离副本的 evidence、follow、runner、webstudio 定向 Go 测试与 go vet 通过，桌面两套 TypeScript 检查和 11 个文件共 120 个定向测试通过。另用内存测试输入复现 F1、F6。独立核对三包共 21 个归档摘要、SQLite 许可证、macOS 签名及 Windows 两架构共 6 个程序，均未发现 Claude 安装包。复核 long-switch、long-switch-red、v1-checked、nonrace-checked、wk-current、final-ui、relaypack-current、compile-windows 及上述隔离日志。未启动用户客户端、未重建发行包，Windows 未实机运行。只追加本记录。

R3 行号补充：F2 中 cwd、workdir 的两组查询列准确位置为 `native/internal/evidence/opencode_receipts.go:38–39,59–60`，逐项验证在第 126–130 行。
Verdict: red

## 追加复核授权 · 2026-12-27 UTC

用户要求「继续把这两个问题修复掉，复核到通过为止，再用真实的 OpenCode 和 Pi 会话实际跑一遍，没问题就打开 app 给我体验下。」自 R4 起继续修复并独立复核至通过。

## Findings — R4

### F1 · blocker · native/internal/evidence/opencode_receipts.go:24,49–52,67–70、pi_receipts.go:60,77–89、relay_evidence.go:34–46
- R4 reopened: 三次修复的 Proof 和已有回归均已核实。普通、超长、大小写混合、条件、包装与嵌套命令在有终态的测试中通过。r4-installed-red.log 和 r4-latest-race.log 均先确认原生指针已切到 other，修复后两端都只出现原任务的 1.4 → 2.1 → 1.4 → 2.2 → 2.3 → 2.2。仍有缺失回执时的跨任务误计，违反 PRD 第四项验收和 req:backend/desktop-sessions#readonly-receipts。
  Evidence: 用临时 Go overlay 仅向 relay_session_test.go 的原生记录夹具追加输入，按毫秒分别在 100000 启动 test，101000 调用 `command specrune task start neighbor && pwd`，102000 开始下一轮用户消息，103000 执行 2.3，104000 重新启动 test，105000 执行 2.2。最后绑定时间为 104000。模拟切换后写入结果前中断，OpenCode 记录保持 running 且无结束时间，Pi 的工具请求没有对应的 toolResult。两个版本的 OpenCode 查询跳过整行，Pi 在后续消息到来时清空未决请求。三种存储均得到 `[1.4 2.3 1.4 2.2]`，预期 `[1.4 1.4 2.2]`。scope.go:85–114 没收到切换边界，误将没有归属证据的 2.3 计入 test。
  Evidence: 相同时序改为单独的 `specrune task start neighbor`，结果缺少 exit 或 isError 时，relay_evidence.go:37 丢弃直接切换命令，三者再次误计 2.3。两版 OpenCode 的复合切换已完成、所属助手消息带有错误时也复现。完整切换回执的对照组均正确阻断归属。未完成的是普通 pwd 时，三者也均保留了本任务的合法 2.3。
  Repro: `sh /private/tmp/wl-relay.xrBMJxvG/r4-review-18bc3xsf/rerun.sh` 默认检查隔离的 build/native，可另传 native 目录的绝对路径。同目录 lost_switch.log、switch_no_status.log、switch_parent_error.log 分别含 3、3、2 次失败，switch_completed.log 和 non_switch_incomplete.log 为对照组。此处是合成原生记录的回归，未对真实客户端施加中断。建议将可能发生的切换保留为内部边界，缺少回执时不计成功，不把后续步骤继续归给旧任务，直至再次核实归属。
- Fix4 fixed: `native/internal/evidence/opencode_receipts.go:24–71,107–147` 两代查询保留未完成工具和失败父消息中的切换请求，按请求时间中断归属，跨越后续切换的延迟结果不计步。`pi_receipts.go:57–113,148–152` 在请求时保留内部边界，跨增量读取隔离未确认的同批结果，只有唯一匹配的成功切换可恢复归属。`relay_evidence.go:34–49,275–284` 保留之前已确认的步骤，并标明当前已脱离。
  Proof: red first — R4 原脚本在修复前有 8 项误得 `[1.4 2.3 1.4 2.2]`，修复后 15 项均通过。仓库 `native/internal/evidence/relay_session_test.go:375–395,442–489` 在两代 OpenCode 和 Pi 的 unfinished_direct、unfinished_wrapped、missing_exit、parent_error_wrapped 及 Pi 同批未决切换中，修复前均误得 `[1.4 2.1 2.3 1.4 2.2]`，修复后增量读取和重新加载均为 `[1.4 2.1 1.4 2.2]`。第 188–200、397–415 行另覆盖延迟回执、同毫秒创建和并发切换。见 `/private/tmp/wl-relay.xrBMJxvG/r5-f1-{overlay-red,overlay-green,red,green,race}.log`。整个 evidence 包通过普通测试、`go test -race -tags=upstream` 和两种模式的 go vet。

### F2 · major · native/internal/evidence/opencode_receipts.go:44–45,63–64,129–132
- R4 verified: 核对原 Proof 并重跑 TestOpenCodeNativeStore，两版分别读取和校验 cwd、workdir，仅 cwd 指向外部或两项冲突的步骤均被排除。

### F3 · blocker · native/internal/evidence/pi_store.go:146–181
- R4 verified: 原 Proof 和 TestPiResumeMetadataChain 的 8 个子项均核对通过。相同回复后追加可追溯的元数据仍可续接，改接用户消息、缺失父节点、循环和超出读取范围均拒绝。

### F4 · major · native/internal/evidence/relay_evidence.go:281、native/internal/follow/upstream.go:283–287
- R4 verified: 核对原 Proof、fix-identity.log 和当前创建时间的传递，重跑 TestRelayFeedRunIdentity 通过。Pi 与 OpenCode 两种库均区分短轮询和同 ID 的另一轮运行。

### F5 · blocker · native/internal/webstudio/binding.go:189–199、plans.go:124–139,249–265
- R4 verified: 核对原 Proof，重跑 TestRelayResumeIdentity 通过。两个入口分别按指针时间和原阶段时间判断归属，确认前后比对原生文件及末条已完成消息。22 个子项及整秒指针的已知精度限制与记录一致。

### F6 · major · native/internal/runner/interactive_tools.go:17–62,65–151
- R4 verified: 原 Proof、r4-f6-red、r4-f6-edge-red、r4-f6-file-red 及 r4-approval-installed-red 的错误授权均有对应断言。已重跑 TestRelayToolApprovalPrivacy 和 TestPiExtensionApprovalPrivacy，r4-f6-file-race 记录 149 个子项通过。两端的带口令选项、空编辑及不完整的修改均在询问前被拒绝。r4-latest-race、r4-v1 和 r4-real-edits-v1/v2 记录了真实客户端拒绝敏感请求，普通文件写入和编辑只批准一次，审批展示目标与修改内容。

### F7 · major · native/internal/webstudio/relay_concurrent_integration_test.go:95–136
- R4 verified: 对照原 Proof、f7-red.log 和 r4-latest-race.log。移除活动会话筛选时两种启动顺序均在第 108 行误获另一会话的任务，当前两种顺序均通过。检查了并发绑定前后、分别计步、忙碌拒绝及先后结束时的清理断言。

## Rounds — R4

### Round 4 — 2026-12-27 UTC
Diff: /private/tmp/wl-relay.xrBMJxvG/changes.txt 中 154 个产品文件与 base 逐项对照，均与 build、release-build 一致。与 r3-snapshot 相比仅 r4-only.txt 中 8 个文件变化。另核对任务文档、两侧桥契约及 check.jsonl 所列规范和调研。
Reviewer: specrune-check
Candidate: red
Reopened: F1
New: none
Verified: F2, F3, F4, F5, F6, F7
Checks: 隔离副本的 evidence、follow、runner、webstudio 定向 go test -race -tags=upstream 与 go vet 通过。桌面两套 TypeScript 检查及 13 个文件共 161 个定向测试通过。首次临时副本缺少 skills 夹具，补齐后复跑通过。另以临时测试输入复现 F1。独立核对三包共 21 个插件归档摘要、SQLite 许可证、macOS 签名、Windows 两架构各三个程序和 Claude 安装包移除。复核实装、四端接力、原会话续接、并发、WKWebView、构建与 r4-nested-diag.log 的上游限制。未重新启动真实客户端或在 Windows 实机运行，仓库仅追加本记录。
主会话补验：实装 OpenCode 2.6.7、Pi 1.6.0 激活 demo，切至 other 后核对实际指针，再切回 demo。仅在隔离测试数据副本模拟回执遗失。完整副本均保留原任务的 6 步，异常副本有 8 例在第三步多出 other 的 2.3。见 /private/tmp/wl-relay.xrBMJxvG/r5-replay-red.log 和 r5-direct-red.log。
Verdict: red

## Findings — R5

### F1 · blocker · native/internal/evidence/opencode_receipts.go:24–71,107–148、pi_receipts.go:57–113,148–152、relay_evidence.go:34–49,275–284
- R5 verified: 核对 Fix4 的 Proof、r5-f1-overlay-red.log 中 8 次误计及 r5-f1-red.log 的增量和全量错误断言。独立重跑 R4 原脚本，三种存储共 15 项通过。切换请求中断、终态不明确、所属助手消息失败后均未把相邻任务的 2.3 计入原任务。完整切换的结果正确，普通 pwd 中断时原任务的 2.3 仍然保留。
  Evidence: 对照当前实现和 relay_session_test.go:188–200,375–415,430–492。两代 OpenCode 按请求时间保留可能的切换，排除跨越后续切换才完成的结果。Pi 将待确认的切换保留到增量读取，不能由同批其他调用的结果解除。重跑 TestOpenCodeNativeStore、TestPiNativeStore 和 TestRelayUncertainSwitch 均通过，包含此前短命令、超长命令、大小写、包装和条件分支的回归。
  Evidence: 核对 r5-replay-{red,green}.log 与 r5-direct-{red,green}.log。实装两端先核实指针切到 other，再在隔离记录副本上模拟丢失结果。修复前 14 组中 8 组多出 other 的 2.3，修复后含完整对照均只保留 demo 的 1.4 → 2.1 → 1.4 → 2.2 → 2.3 → 2.2。r5-case-{long,simple,nested,mixed}.log 覆盖两端长命令、直接和嵌套切换，混合大小写仅验证 Pi。

### F2 · major · native/internal/evidence/opencode_receipts.go:45–46,64–65,128–130
- R5 verified: 核对原 Proof。重跑两版 TestOpenCodeNativeStore，cwd 和 workdir 各自核验，单项越界及两项冲突的步骤均被排除。

### F3 · blocker · native/internal/evidence/pi_store.go:146–181
- R5 verified: 核对原 Proof。重跑 TestPiResumeMetadataChain 的 8 个子项，末条完成回复后的同分支元数据可用，改接、父节点缺失、循环和无法追溯的尾部均拒绝。

### F4 · major · native/internal/evidence/relay_evidence.go:276、native/internal/follow/upstream.go:283–287
- R5 verified: 核对原 Proof。重跑 TestRelayFeedRunIdentity 的三个来源，原生创建时间经 Feed 传给服务。同一运行短轮询保留历史，同 ID 换运行清除旧进度。

### F5 · blocker · native/internal/webstudio/binding.go:189–199、plans.go:124–139,249–265
- R5 verified: 核对原 Proof。重跑 TestRelayResumeIdentity 的 22 个子项。任务指针和应用阶段各自核对原生创建时间，确认后核对同一文件和末次完成回复。重建、未完成或改绑均阻止发送。整秒指针无法辨别同一秒内的先后，validation.md 已注明。

### F6 · major · native/internal/runner/interactive_tools.go:17–62,65–151
- R5 verified: 对照原 Proof、r4-f6-{red,edge-red,file-red}.log 和 r4-approval-installed-red.log。重跑两项审批测试共 149 个子项，带口令、完整聊天记录和缺少实际编辑内容的请求均在询问前拒绝。r5-latest-race.log、r5-v1.log 和 r5-real-edits-v{1,2}.log 记录了两版 OpenCode 和 Pi 的敏感请求拒绝及普通写入和编辑审批，展示目标与修改内容。

### F7 · major · native/internal/webstudio/relay_concurrent_integration_test.go:95–136
- R5 verified: 对照原 Proof 和 f7-red.log 第 108 行的两次错误归属。r5-latest-race.log 中 TestExternalClientsConcurrent 的两种启动顺序均通过。断言覆盖未绑定、同项目分任务计步、忙碌拒绝和先后结束后的清理。

## Rounds — R5

### Round 5 — 2026-12-27 UTC
Diff: /private/tmp/wl-relay.xrBMJxvG/changes.txt 的 154 条路径与 base 逐项对照，当前文件与 build、release-build 一致。相较 r3-snapshot 有 9 项差异，相较 r4-evidence-snapshot 仅 r5-only.txt 所列四项变化。另核对任务文档、两侧桥契约、check.jsonl 中的规范和调研。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4, F5, F6, F7
Checks: 独立重跑 R4 复现及对照脚本，四个 Go 包的定向 go test -race -tags=upstream 与 go vet 通过。两套桌面 TypeScript 检查和 13 文件 162 个定向测试通过。隔离日志位于 /private/tmp/wl-relay.xrBMJxvG/r5-review.vKNeg9sk。核验三包共 21 个归档摘要、SQLite 许可证、macOS 签名、两个 Windows 包各三个程序的架构，均无 Claude 安装包。复核 r5-unit、r5-vet、r5-iteration、r5-compile-win-*、r5-latest-race、r5-v1、r5-wk-packed 及 r5-busy-click 日志，覆盖四端接力、外部并发、原会话续接、实时星环、原版画布及经典界面的忙碌拒绝与取消。实装客户端、WKWebView 和构建由主会话运行，本轮未另行启动用户客户端或在 Windows 实机执行。仓库仅追加本记录。
Verdict: green

## Findings — 合并验收

### F8 · major · native/internal/webstudio/launcher_watch.go:210–269
Evidence: 四端接力与外部自动跟随合入同一分支后，在干净构建副本执行 `go test -count=5 -tags=upstream ./internal/webstudio -run '^TestLauncherWatchNativeWithdrawal$/^late$'`，在 launcher_watch_native_test.go:74 等不到 A 的两端绑定。单独用临时 Go overlay 记录事件，首次绑定到达时回执缓存门闩忙，发布器把仍有效的绑定清空并等待下一轮。测试中 A 的投影等待用户界面收到初始绑定，因而稳定复现超时。
- 合并验收 open: 在不放宽权限、不阻塞共享发布器的条件下保证首条通知可见，核对退出、撤销与迟到的结果。

### Round 6 — 2026-12-27 UTC
Diff: 170c5b5 之后的合并验收，桌面打包资源及回归补全。
Reviewer: main session integration checks
Candidate: red
New: F8
Verified: F1–F7 沿用 R5 独立复核
Verdict: red

### F8 · 合并验收回修
- Fix1 fixed: `native/internal/webstudio/launcher_watch.go:142,154–179,203–205,221–227` 仅让发出带回执的早期绑定通知的项目线程等待本次核验。发布器按原规则核对权限和缓存，发布或丢弃通知后释放等待，订阅取消时线程也能退出。其余项目和最终投影沿用原有流程。
  Proof: red first — 修复前 `native/internal/webstudio/launcher_watch_native_test.go:74` 的 `TestLauncherWatchNativeWithdrawal/late` 两次均报 missing launcher publication。新增 `native/internal/webstudio/launcher_watch_test.go:34–68` 的 `TestLauncherWatchBindingBeforeReread` 在第 52 行检测到首次绑定核验完成前已读两次。修复后两项各连续通过 30 次。隔离副本 `go test -tags=upstream ./internal/webstudio -run '^TestLauncherWatch'` 普通模式 3 轮、`-race` 模式 2 轮及 `go vet -tags=upstream ./internal/webstudio` 通过。见 `/private/tmp/sr-publish.dmKQRrXb/f8-{before,probe-red,high,watch,race,vet}.log`。

## Findings — R7

### F8 · major · native/internal/webstudio/launcher_watch.go:154–179,221–240,244–273
- R7 verified: 核对 Fix1 的 Proof。f8-before.log 在 launcher_watch_native_test.go:74 两次未收到初始绑定，f8-probe-red.log 在 launcher_watch_test.go:52 观察到提前读取两次。f8-high.log 中两项各通过 30 次。带回执的早期绑定在发布器按原权限检查缓存前不会触发同一线程的下一次读取。发布和丢弃通知均释放等待，取消订阅可独立退出。最终投影与其他项目无需等待该线程。独立重跑两轮带竞态检测的 TestLauncherWatch 全组，覆盖双来源迟到、撤销、同名新运行、跨项目独立和取消，均通过。

## Rounds — R7

### Round 7 — 2026-12-27 UTC
Diff: cabb0c8 的 git diff --cached 共 8 个文件，逐字节比对 /private/tmp/sr-publish.dmKQRrXb/final 一致。另核对本任务验收记录。F1–F7 沿用 R5 已核验状态。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F8
Checks: git diff --cached --check、隔离副本 go test -count=2 -race -tags=upstream ./internal/webstudio -run '^TestLauncherWatch' 和 go vet -tags=upstream ./internal/webstudio 均通过。核对 Tauri 资源表中 6 个面板脚本、所需内置模块及图标，3 个变更的 JS 文件通过 node --check。核对宿主范围、预览和写入确认、DSH 握手及界面断言。复核 f8-*、root-24-*、root-realpath、desktop2、rust、go-checked、skills-codex、clients-final、race-clients-final 日志。桌面 596 项通过、3 项跳过，Rust 23 项通过、3 项忽略。实装 OpenCode 2.6.7 和 Pi 1.6.0 的打包回执及双顺序并发由主会话验证。OpenCode 1.18.13 插件兼容限制和 Windows 未实机运行已记录。本轮未启动真实客户端，仅追加本账本。
Verdict: green
