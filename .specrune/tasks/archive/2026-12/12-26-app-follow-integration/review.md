# 联调插件安装与双宿主实时跟随 · 复审记录

2026-12-27。用户已授权持续修复和复审到完成。按用户反馈，后续复审只读候选、核对既有证据，不拉起桌面应用或窗口。当前交付范围和已知限制见[验收记录](verification.md)。

## Findings

### F1 · major · desktop/src/workflow/ring/scene/monitor.js:531,566–572,612–617,1337–1343

Evidence: PRD 第 3、4 项及 `req:frontend/index#studio-mode-parity` 要求断连重连后保持手选，复核前不得展示旧对话。`native/internal/ring/project.go:54–70` 在工作流服务暂时失败时返回 `unavailable`，与 `native/internal/ring/service.go:182–190` 的未授权或标识失效 `missing` 不同。前者不撤销任务身份。

- R1 open: 手选仍有权限的任务 A 并打开对话。一次 `live` 调用失败后，`suspendSelection` 正确清掉对话并设置 `data-checking`。下一次 `live` 成功且仍有 A，`task(A)` 暂时不可读时 `revalidate` 为真，直接执行 `discardSelection` 和 `goHome`，手选永久丢失。连续两次仅 `task(A)` 暂时失败也有同样后果。复核应覆盖下一次 `task(A)` 成功时仍为原 ID，等待时遮住内容且拒绝迟到对话，只能重新读取已确认的同一访问。对照 `missing`、范围撤销或同名换代必须清空旧选择，不能用新 ID 接续。

### F2 · major · desktop/src/workflow/GoStudio.tsx:381–392,417–438

Evidence: PRD 第 3、4 项及 `req:frontend/index#studio-mode-parity` 要求固定到工作区内的真实任务代次。`desktop/src/workflow/goTasks.ts:20–31` 只用工作区与 `ref` 解析图。`desktop/workflow-host/runtime.ts:399–408` 在列图时重新扫描，`src/sources/specrune/tasks.ts:199–204,389–408` 生成的 `sourceKey` 区分代次，但列表没有把代次交给首次选图的校验。

- R1 open: 工作台刚列出代次 A，将该目录移开并在同一 `ref` 新建 B，在下一次工作台刷新前点旧行「查看任务流」。首次打开没有 `prior`，`current()` 匹配的仍是 A 那行。此时 `graph/list` 已返回 B 的键，`openTemplate` 会加载 B，再以 A 的 `generation` 保存 B 的 `key`。`canvasObservation` 只比较来自 B 的两个键，可把 A 的回执配到 B 的图。首次自动选图也经过此路径。应在首次交付图之前核对所选代次，不能靠下一次轮询撤下。对照同代正常打开与同代归档迁移均应保留。

### F3 · major · desktop/src/workflow/GoStudio.tsx:484–508,725–727,773–796 与 desktop/src/workflow/studio/model.ts:100–111,129–131

Evidence: PRD 第 2、3、4 项及 `req:backend/desktop-sessions#receipt-source` 要求失去有效心跳后撤下依赖它的执行步骤。`native/internal/webstudio/window.go:208–248` 的 `studio_state` 直接查原生目录，`workflow_request` 另经 `service.go:182–205` 调用工作流服务，前者成功时后者仍可失败。`src/client/app/refresher.ts:44–54` 和 `useWorkflow.ts:700–760` 在读图失败时保留旧状态并正常结束 Promise。`src/client/ui/shell/WorkflowView.tsx:207–224,700` 仍绘制旧的 `state.progress`。

- R1 open: 在只有 Pi 或 OpenCode 的任务上自动跟随，先显示已确认的 2.2 评审，再让原生列表持续返回同代、同路径的 `stopped` 或 `expired`，同时让工作流服务的 `graph/load` 连续失败。新刷新分支每次均调用 `refreshProgress`，失败不会传至此处。工作台仍有任务行，画布保持可见，标题已显示「仅静态查看」，图中仍保留旧执行进度，跨多次轮询也不会撤下。现有 `Tasks.spec.tsx:121–139` 只断言任务行和刷新动作。需在失效后遮住未经确认的旧进度，保留选择并在同代静态图读取成功后恢复，兼顾仍有独立有效来源的对照。

### F4 · minor · native/README.md:154

Evidence: PRD 要求交付使用说明。`desktop/src/workflow/studio/Tasks.tsx:185,259–269` 只在 `fresh && autoTask(tasks)` 成立时提供「自动跟随」，`desktop/README.md:88` 已按这一顺序说明。

- R1 open: 新安装后项目还没有活动会话时，按第 3 步先点击「自动跟随」找不到入口。应先激活任务并继续一轮，在出现有效活动后再点击按钮。

## Rounds

### Round 1 — 2026-12-27

Diff: 隔离候选 `it-r1-view` 对 `it-r1-base`，共 53 个文件。`it-r1.diff` 的 SHA-256 为 `04b5753aeb6e420f50e755221547db80b2d511da7b7af4de46d6749c46d0aafa`。

Reviewer: specrune-check (integration_check_one)

Candidate: red

New: F1, F2, F3, F4

Verified: none

Reopened: none

Checks:

本轮首次复审，无旧条目。已按候选版本逐项核对差异、任务文档和检查清单、桥接契约、上游宿主插件及其 CLI 选择、前置任务第 20 轮和本轮既有日志。候选清单 53 项、`tests/runs/12-26-app-follow-integration-r1/SHA256SUMS` 83 项摘要均匹配。遵照本机负载限制，本轮仅作静态检查与摘要复核，未重跑脚本、构建、测试、客户端和窗口。下列实测值均来自既有记录。

1. **包与安装，已核对。** 对照 `packages.json`、准备及安装入口、来源保护、`archive-first`、`reproduce-1`、`hostkit-final-1`、`panel-final-1` 及升级两次记录。上游 `14f3c975` 的 `0.18.1-local.16` 为本地离线包。八份归档复核一致，匹配六种平台选择，缺件、损坏和空的显式来源拒绝使用。Pi 旧提示文件名的初次失败与复测结果均保留。两端安装、重复安装、卸载重装、项目和全局其他来源保护有记录。预览和安装只证实文件匹配，实际加载仍依赖信任、客户端版本及其优先使用的 `SPECRUNE_BIN`、PATH 和安装记录。未实测公网下载或异平台执行。说明顺序见 F4。
2. **双端执行及归档，主路径有证据，失效处理见 F3。** 核对 `planning-*`、`receipt-*`、`goal-pi-2`、`goal-opencode-1` 与观察代码。实包资源、Pi 1.6.0 和 OpenCode 2.6.7 从子目录启动，分别验证活动、实际 CLI、绑定与步骤。首次未绑定、指南、普通工具与退出码 7 不产生完成步骤。回环脚本模型提出动作，真实前台和评审账本确认 2.1 → 2.2 未通过 → 2.3 → 2.2 通过 → 3.3，3.4 完成后撤下并各归档一次。新观察器恢复图摘要 `6b95d7ebb3cf`、`cc259ab5ee56`，未重复步骤。没有外部付费模型表现或跨重启目标保证。
3. **交错、重放和恢复，部分通过，见 F1–F3。** `receipt-both-1`、`linked-both-1`、`peer-*` 和同名重建记录涵盖交错、同仓同名工作树及单方退出。Pi 的真实心跳 90 秒后过期并重连，OpenCode 异常退出后 2.578 秒收到 stop 并成功恢复，独立模式同样收到 stop，不能算作无通知过期实测。浮窗首次发布为 1111 / 1651 毫秒，完成后撤下为 584 / 782 毫秒，同一 1.2 秒轮询下 Codex / DSH 合成活动为 1244 / 1245 毫秒。均为单轮观察值，未测屏幕绘制时间。
4. **经典、星环、浮窗及只读权限，部分通过，见 F1–F3。** 对照实际选择、刷新、步骤对话、控制入口与 12 份脱敏状态回放、键盘处理器及服务端渲染。有效活动、人工固定、隐藏后复核、归档迁移和权限撤回有模型用例。两端外部步骤对话返回零条消息，不能以回执获得恢复、停止或发送权限。回放缺少星环连续暂时失败、首次打开跨代及列表成功但读图持续失败的组合。没有进行真窗口、鼠标或读屏器操作。
5. **原宿主和旧版，已核对。** 对照 `old-*`、`controls-controls-1`、面板和资源清单。旧 CLI 0.18.0 无 v1 时保留静态浏览和原人工接力。两个 DSH 桥及其私有 CLI 版本保持，Codex 项目安装保护及两端合成步骤 2.3 均有证据。既有记录含桌面类型检查和 110 项、共享 20 项、面板脚本 18 项、原生面板 9 个及离线资源 6 个顶层用例。未调用日常 Codex，未执行完整桌面和原生套件。

Promote: 长期规则已随候选写入 `req:backend/index#desktop-host-source` 和 `req:frontend/index#studio-mode-parity`。有效来源与只读权限沿用 `req:backend/desktop-sessions#receipt-source` 和 `#readonly-receipts`。本地版本、单轮耗时和受限验收范围留在任务记录，无新增待提升规则。

Verdict: red

主会话确认 R1。复核了星环失败重试、首次打开时列表与图的两个身份、同代读图失败后界面行为和说明中的入口顺序。要求 F1、F2、F3 在原候选与修订版分别跑断言，F4 逐项对照操作和入口。继续在隔离副本合并修复，原工作树保留前置任务结果，暂不应用此候选。

### Fix F4 · R1 · 2026-12-27

已修订隔离候选 `native/README.md:154`。在同一主会话激活任务并继续一轮，待列表更新并确认有效活动及「当前会话」标记后再点击「自动跟随」。尚无可跟随会话时用「查看任务流」打开静态图。

静态核对了 `desktop/src/workflow/studio/Tasks.tsx` 中的 `fresh && autoTask(tasks)`、按钮显示条件和手动打开入口，结合 `studio/model.ts` 的 `isAutoTask` 判断与 `desktop/README.md:88` 逐项比对。仅改说明，未执行构建、测试或客户端，未打开窗口。

### Fix F1 · R1 · 2026-12-27

- Fix1 fixed: F1 在 `desktop/src/workflow/ring/scene/monitor.js:569–607` 通过只读 `task-refresh` 复核手选任务。连续断线或暂不可读时保持遮罩、原任务和访次，清空对话并丢弃迟到回复。恢复时重新核对项目、任务、步骤和访次，身份失效或范围撤销时清空选择，不切换到同名任务。`native/internal/ring/service.go:90–108` 区分 `ready`、`unavailable`、`missing`，`native/internal/webstudio/ring.go:215–223` 在返回前拦截已切换范围的快照。原有 `task` 和其它读取入口保持原契约。
  Proof: red first — 主会话比对了两份相同的 `desktop/src/workflow/ring/scene/monitorRefresh.spec.js` 并串行无窗口回放。冻结的 R1 上 7 项中 6 项失败。先断线再暂不可读、连续两次暂不可读、连续两次 IPC 失败均在第 156 行的 `expect(host.hasAttribute('data-checking')).toBe(true)` 得到 false，另有第 186、187、209 行的失效、同名换代及归档对照失败。修订候选 7 项全部通过，含旧消息清除、迟到回复丢弃和同访次恢复。原生层 6 个顶层用例通过，含 `TestTaskRefreshRetainsOnlyAuthorizedIdentity` 与 `TestRingTaskRefreshRejectsInFlightScopeChange`。日志为 `tests/runs/12-26-app-follow-integration-r2/checks/` 下的 `r2-f1-2-red.log`、`r2-f1-2-green.log` 和 `r2-f1-go-1.log`。待下一轮独立复审。

### Fix F2 · R1 · 2026-12-27

- Fix1 fixed: F2 在 `desktop/workflow-host/runtime.ts:353–363` 只给桌面只读图条目附上该来源键实际对应的目录代次。`desktop/src/workflow/goTasks.ts:21–37` 和 `GoStudio.tsx:386–448,469–502` 在手选、自动、启动器及恢复入口按工作区、目录引用和代次核对。归档移动后可用原代次重新解析新键。缺少可比身份时拒绝配对。Go 与 Node 都使用设备号、文件号和创建时间。没有稳定文件号和创建时间的文件系统上，两侧各自产生的临时身份无法互认。未在其它平台实机验证，未修改 DSH 或通用 RPC。
  Proof: red first — 主会话核对同一组用例并串行复跑。冻结 R1 在 `desktop/src/workflow/goTasks.spec.ts:48` 接受了同路径重建的图，预期抛错却未抛。8 项中 3 项失败，另两项为调用参数差异，不计作换代证据。实际工作流服务在 `desktop/workflow-host/projection.test.mjs:91` 的目录代次断言得到 `undefined`。修订版分别通过 8/8 和 1/1，覆盖同代打开、移入归档、原路径重建、旧键拒绝及普通模板。日志为 `r2-f2-2-{red,green}.log` 和 `r2-f2-service-2-{red,green}.log`。待下一轮独立复审。

### Fix F3 · R1 · 2026-12-27

- Fix1 fixed: F3 在 `desktop/src/workflow/studio/model.ts:74–150` 和 `GoStudio.tsx:262–271,436–447,505–541` 区分原生任务行和已由图读取确认的内容。回执撤销后保留选择，遮住旧进度，持续重试，确认同源图后才显示。独立有效的 Codex、DSH 和完整定义保留原入口。`src/client/app/useWorkflow.ts:300–309,430–450,561–567,730–807` 只在图确实通过校验后确认刷新，旧请求、失败、换源或已取消的读取不能确认恢复。后续静态图已复核时，丢弃更早发出的同源重载、重开及保存回读结果。
  Proof: red first — 同一组无窗口用例在冻结 R1 的 `desktop/src/workflow/studio/Tasks.spec.tsx:171` 对 Pi 和 OpenCode 都得到 `unavailable=false`，14 项中 2 项失败。`tests/client/workflowChoice.spec.tsx:214,251,287` 共 5 项失败，读图失败未返回否定结果，迟到刷新写回旧评审，重新加载、重开同图及保存布局回读也覆盖了已复核的静态图。修订版分别通过 14/14 和 23/23，包括双端停用、过期、失去绑定、连续失败、重复核对相同内容及独立来源对照。主会话串行复跑日志为 `r2-f3-2-{red,green}.log` 和 `r2-f3shared-2-{red,green}.log`。未打开真实窗口，待下一轮独立复审。

### R1 证明文件位置

主会话补充勘误。F1 记录里的 `checks/` 是临时运行目录，正式保存位置与 F2、F3 相同，均为 `tests/runs/12-26-app-follow-integration-r2/logs/`，文件名未变。格式化仅移动行号。以下一轮送审文件为准，新的旧版对照见 `r2-desktop-3-red.log` 及 `r2-f2-service-3-red.log`。

### Round 2 — 2026-12-27

Diff: `it-r2-view` 对 `it-r2-base`，补丁 SHA-256 为 `d14d6921453ba9ccbce84b489568e6493fb32133dbfa4d33ae389ff93cc95f4b`。

Reviewer: specrune-check (integration_check_two)

Candidate: red

New: none

Verified: F2, F4

Reopened: F1, F3

- **F1 · major · R2 reopened**。PRD 第 3、4 项及 `req:frontend/index#studio-mode-parity` 要求手选不被打断。`r2-f1-2-{red,green}.log` 从 6 项失败到 7 项全过，`r2-f1-go-1.log` 6 个顶层用例通过。连续 IPC 失败、明确的 `unavailable`、对话迟到、同名换代及范围撤销均已核对。
  仍可丢失固定。手选已登记项目中任务 A，保持权限、目录代次及会话不变，2.1 开始使指纹改变，在 `task-refresh` 投影期间收到成功结尾。`native/internal/ring/snapshot.go:126–132` 发起投影，`follow/receipt_feed.go:73–85,108–139` 的回执版本随状态与访次改变。`ring/service.go:315–324` 已确认授权仍有效，只删缓存、保留签发 ID，却返回 `missing`。同文件 97–107 行照此交付，`desktop/src/workflow/ring/scene/monitor.js:572–586,413–435` 立即回首页并清空手选，下一次同 ID 可读也无法恢复。可用 `receipt_observer_test.go:58–106` 的前三个事件，在 `onCall` 补第四个事件。另见 `service.go:336–341` 和 `webstudio/receipt_ring_turn_test.go:153–215` 中原生轮次变化后同 ID 可重读的对照。应丢弃过时结果，对仍有权限的原代次遮罩重试，保留真正撤权时的清空行为。
- **F2 · major · R2 verified**。`r2-desktop-3-{red,green}.log` 中同路径换代从未抛错变成拒绝，另两项调用参数差异不作换代证明。`r2-f2-service-3-{red,green}.log` 的 `projection.test.mjs:91` 从缺代次变为通过。`desktop/workflow-host/runtime.ts:242–255,351–365`、`goTasks.ts:21–37` 和 `GoStudio.tsx:386–448,469–501` 在手选、自动、启动器和恢复时核对工作区、引用及代次，覆盖同代归档和旧键拒绝。无法互认目录身份时拒绝配对。
- **F3 · major · R2 reopened**。PRD 第 2–4 项及 `req:backend/desktop-sessions#readonly-receipts` 要求仅从仍有效的来源重算。`r2-f3-2-*`、`r2-f3shared-2-*` 分别由 2、5 项失败变为 14、23 项全过。单一 Pi 或 OpenCode 退出、过期、连续读图失败和旧响应迟到已核对。
  同代任务只有 Pi 贡献 2.1，OpenCode 后发有效心跳但没有步骤。手选「查看任务流」，图含 2.1。让 Pi 停止，同时保持列表读取成功、`graph/load` 连续失败。`native/internal/receipts/state.go:160–182` 清掉访次，`follow/receipt_feed.go:38–92,273–289` 的主要宿主不变，`follow/upstream.go:42–43` 不序列化来源和版本。主会话在冻结 R2 的补充对照 `integration/observer/peer_dropped.go` 与 `checks/r3-secondary-1-red.log` 证实两端互换时 `studio_state` 字节均不变。`GoStudio.tsx:111,523–526` 复用原行，读图失败不会撤回确认，`studio/model.ts:97–105,121–130` 仍允许展示旧进度。
  以新近绑定的 Codex 或 DSH 为主宿主，Pi 独有的 2.1 也可残留。此时任务行即使变化，前后主宿主均为原有工作流宿主，`needsProgressRead` 两分支都为假。`follow/workspace.go:165–186` 只选主要宿主，`webstudio/managed.go:217–219` 无托管历史时透传，`desktop/workflow-host/follow.ts:547–577,818–845` 合并同代记录，`runtime.ts:335–346` 仍将进度附到手选只读图。该入口无需接管实例。`peer-*` 只验证退出方无步骤的反向情形。应保留独立有效来源和手选，在贡献者变化后遮住未复核进度，避免暴露原始来源标识。

Checks:

本轮仅静态比对源码、规格、上游契约、前置任务第 20 轮与既有证据。补丁 210 个差异块与候选一致，68 份变更文件和 `tests/runs/12-26-app-follow-integration-r2/` 下 136 份材料摘要匹配。下列结果取自已有日志。未重跑测试、脚本、构建、客户端或窗口。

1. **安装与来源，已核对。** 对照清单、准备入口、宿主管理、`archive-first`、`reproduce-1`、`hostkit-final-1`、`panel-upgrade-*` 与 `panel-final-1`。固定上游 `14f3c975` 的本地离线 `0.18.1-local.16`，八份归档、六种平台选择、缺损拒用、旧版升级、预览、重复安装、卸载重装和项目及全局其他来源保护均有记录。Pi 取消信任后无新活动。在线回退需明确选择，未实测公网及跨平台运行。**F4 · minor · R2 verified**，`native/README.md:154` 先激活并继续一轮再启用自动跟随，与 `Tasks.tsx:185,259–269`、`desktop/README.md:88` 一致。
2. **双端流程，主路径通过，撤回见 F3。** `pack-3`、`r2-post-1`、`planning-*-2`、`receipt-*`、`goal-pi-3` 和 `goal-opencode-2` 覆盖 macOS arm64 实包资源、子目录加载和规划。Pi 1.6.0、OpenCode 2.6.7 使用回环脚本模型。宿主活动与 CLI 执行、评审证据分开核对，指南、普通工具、预览及退出码 7 不产生完成步骤。2.1 → 2.2 首审未过 → 2.3 → 2.2 复审通过 → 3.3，3.4 完成后撤下并归档。新观察器恢复实例摘要 `510d42068f64`、`8f026dc7fcbd`，各核对代次八次。
3. **交错与恢复，部分通过，见 F1、F3。** `receipt-both-1`、`linked-both-1`、`peer-*`、`crash-*` 与规划日志覆盖同仓、同名工作树、重建、重放及重连。Pi 经 90 秒过期恢复，OpenCode 异常退出 2.578 秒后收到 stop 并恢复，另一次同样有 stop，未实测该客户端静默过期。1.2 秒轮询下两端首次定位 960 / 1799 毫秒，完成撤下 511 / 1021 毫秒，Codex / DSH 合成活动定位 1241 / 1250 毫秒。均为单次监控采样。
4. **界面及隐私，部分通过，见 F1、F3。** 对照两份 `goal-*-ui`、`keyboard-1`、只读图、星环对话和控制入口。12 份脱敏状态回放覆盖自动、手选、隐藏返回、归档和重建。两端外部步骤无对话，回执不授予恢复、停止或发送权限。仅见证内存观察、处理器和界面模型，未见证实际窗口交互或绘制延迟。
5. **原宿主及旧版，已核对。** `controls-controls-2`、`old-*` 与安装记录覆盖 Codex、DSH 独立 2.3 判断、两版 DSH 桥及旧 CLI 0.18.0 无 v1 时的静态查看和人工接力。已核对三份类型检查、桌面 120 项、共享 43 项、图服务 16 项、面板脚本 18 项的通过记录。既有宿主对照为合成会话，未调用日常会话。

Promote: 既有 `req:backend/desktop-sessions#receipt-source`、`#readonly-receipts` 和 `req:frontend/index#studio-mode-parity` 已覆盖本轮要求，无新增规则。

Verdict: red

主会话确认第二轮。F2、F4 已验证。F1 在生成图时同一任务状态变化的情况下仍可能错误清除选择。F3 已用原候选的 `studio_state` 请求重现，Pi、OpenCode 各作为唯一有步骤的一端退出后，内部版本改变而传至工作台的内容完全相同。详见第三轮前测 `r3-secondary-1-red.log`。仅修订这两项的未覆盖分支，保留对应的正常恢复、撤权和独立宿主对照。

### Fix F1 · R2 · 2026-12-27

- Fix2 fixed: F1 在 `native/internal/ring/snapshot.go:77–83` 区分同代内容变化和身份失效。`native/internal/ring/service.go:231–265,305–316,348–391` 丢弃过时投影，核对原授权及物理代次。读取期间回执、贡献者或原生轮次有变，或同代任务移入归档，仍获授权时由 `task-refresh` 返回不带快照的 `unavailable`，保留遮罩并重试。最后一次回执读取后复核登记权限。撤权或换代返回 `missing` 并撤下原标识和缓存。原 `task` 遇到过时投影仍拒绝读取。规则补入 `req:backend/desktop-sessions#readonly-receipts`。
  Proof: red first — 主会话用最终测试文件在冻结 R2 回放。`native/internal/webstudio/receipt_ring_turn_test.go:251` 的 `TestRingTaskRefreshDuringProjection` 有 5/6 项误报 `missing`，分别为投影中结束、投影前结束、停止、独立宿主仍有效、原生轮次结束，旧 `task` 对照通过。第 601 行 `TestRingTaskRefreshRevokedDuringFinalReceipt` 在撤销唯一登记授权后误发 `ready`。`native/internal/ring/service_test.go:239,242` 的 `TestTaskRefreshRechecksIdentityDuringProjection` 有 4/6 项失败，归档误报失效、换代保留旧缓存、投影失败时项目停用或临时授权撤销仍允许重试。修订后 webstudio 17 个、ring 7 个顶层用例全部通过。证据见 `tests/runs/12-26-app-follow-integration-r3/logs/` 中 `r3-f1web-2-{red,green}.log`、`r3-f1ring-1-{red,green}.log`。

首次后测 `r3-combined-web-1-green.log` 有一项失败。测试给 Pi 停止事件沿用了最早绑定时间，早于 OpenCode 的事件，触发 `native/internal/receipts/state.go:130` 的时间顺序校验。修正夹具的停止时间，并增加 OpenCode 活跃、保有一条访次、仅该宿主参与恢复的断言。最终夹具在 R2 重现原失败，在修订版通过。以上均为无窗口回放，待独立复审。

F1 规格定位勘误。新增段落位于 `req:backend/desktop-sessions#receipt-source` 第 97–99 行，`#readonly-receipts` 是沿用的只读权限约束。

### Fix F3 · R2 · 2026-12-27

- Fix2 fixed: F3 在 `native/internal/webstudio/window.go:54–93,249–258` 为工作台任务行附加窗口内的数字版本。次要来源增加步骤、退出或更换运行时，即使主宿主和步骤文字不变也能察觉。仅更新心跳时版本稳定。最后一个有效来源退出时移除版本。内部指纹、会话、操作和运行标识均不传给界面。通用 RPC 与控制权限不变。
  `desktop/src/workflow/studio/model.ts:92–160` 和 `GoStudio.tsx:257–312,412–475,495–557` 按图上已确认的版本核对同代手选与跟随。版本变化后遮住旧进度，保留选择，拒绝迟到的旧版读取。断线前含回执的图在恢复后须重读。重选已挂载的同一实例不能代替读图。从另一实例切回已缓存的回执图时，若图与实例的版本不一致，重新核实该图。独立宿主仍可在核验通过后继续跟随。对应规格见 `req:frontend/index#studio-mode-parity`、`req:backend/desktop-sessions#readonly-receipts`。后者新增段落使 F1 对应的 `#receipt-source` 两段顺延至第 101–103 行。
  Proof: red first — 主会话在冻结 R2 上用 `TestQaStudioSecondaryWithdrawal` 复现 Pi、OpenCode 分别作为唯一有步骤的一端退出后，实际 `studio_state` 响应字节不变。`native/internal/webstudio/receipt_studio_state_test.go:80,90` 的 `TestStudioReceiptRevision` 双向均在同运行新增步骤和退出时失败。修订后这两项和 `TestStudioAndMonitorObserveOnlyLiveReceipts` 均通过，含稳定心跳及隐私对照。`desktop/src/workflow/studio/Tasks.spec.tsx:234,271` 在冻结 R2 上 18 项中 4 项失败，Pi、OpenCode 稳定版本被误遮罩，Codex、DSH 仍为主宿主时旧进度未遮罩。修订后 18/18 通过，覆盖手选、自动、挂载实例、断线后取消确认及独立宿主恢复。日志为 `tests/runs/12-26-app-follow-integration-r3/logs/` 下的 `r3-secondary-1-red.log`、`r3-f3web-1-{red,green}.log`、`r3-f3ui-1-{red,green}.log`。原生命令使用内存测试环境，前端为模型回放。跨实例返回缓存图的路径仅作静态核对，未启动真实窗口，也未做跨平台实机验证。待独立复审。

### Round 3 — 2026-12-27

Diff: `it-r3-view` 对 `it-r3-base`，72 份文件，相对第二轮变动 11 份。补丁 SHA-256 为 `55325dc5cda4e4c3a727ab07e4997b7fa7e12a337fc8990e7e36738bce212fdd`。

Reviewer: specrune-check (integration_check_three)

Candidate: red

Verified: F1, F2, F3, F4

Reopened: none

New: F5, F6

- **F1 · major · R3 verified**。核对 `ring/snapshot.go:77–83`、`ring/service.go:250–265,305–316,348–391` 和 `monitor.js:563–608`。已签发的手选任务按 `task-refresh` 重试。投影前后步骤变化、停止、同伴留存、原生轮次结束和同代归档均丢弃旧结果并保留仍有权限的原 ID。撤权和换代清空选择。Fix2 的 `r3-f1web-2-*`、`r3-f1ring-1-*` 分别核对到 6、4 个旧版断言失败，修后 17、7 个顶层用例通过。首轮连续断线、迟到对话及同访次恢复的 7 项回放仍通过。其他读取入口另见 F5。
- **F3 · major · R3 verified**。核对 `webstudio/window.go:54–93,249–258`、`GoStudio.tsx:257–312,412–475,495–557`、`studio/model.ts:92–160` 及共享读图逻辑。Fix2 的 `r3-secondary-1-red` 和 `r3-f3web-1-*` 证实双向退出及新增贡献从响应不变改为数字版本变化，单独续期保持稳定。模型 `r3-f3ui-1-*` 从 4 项失败到 18 项通过，覆盖独立主宿主、连续读图失败、挂载实例和断线。补充 `r3-covered-1-*` 从返回缓存图未遮罩到两端及无回执对照均通过。混合宿主的回执文字另见 F6。
- **F2 · major · R3 verified**。复核 `runtime.ts:242–255,352–365`、`goTasks.ts:21–37` 与本轮 `GoStudio.tsx:413–474,495–515`。保留工作区、引用、实际代次及来源键核对。第二轮 `r2-desktop-3-*` 与 `r2-f2-service-3-*` 的同名替换拒绝及同代归档对照仍适用。
- **F4 · minor · R3 verified**。`native/README.md:154` 先激活并继续一轮，等到有效活动后再启用跟随，与 `Tasks.tsx:185,259–269` 一致。

#### F5 · blocker · native/internal/ring/service.go:221–234,357–370,389–392

Evidence: PRD 第 4 项及 `req:backend/desktop-sessions#receipt-source` 要求最后一次回执查询后仍有历史读取权限。星环首次打开经 `desktop/src/workflow/ring/scene/monitor.js:472` 请求 `task`，画布经 `reader.js:45` 请求 `workflow`。两者在回执读取前核对权限，读取后的复核和失效标识清理仅对 `refreshView` 生效。移除扫描登记走 `native/internal/webstudio/projects.go:91–95`，不会改变 `webstudio/ring.go:214–224` 所比对的窗口根和最近项目。

- R3 open: 选取仅靠扫描登记获权、带有效 Pi 回执的项目，在投影完成后的末次回执读取期间移除唯一登记，保持回执内容不变。主会话冻结 R3 的 `observer/qa_removed.go` 与 `checks/r4-remove-1-red.log` 显示 `task` 仍返回 `ring.snapshot`，`workflow` 仍返回画布。重新登记后无需重新列出目录即可继续使用旧 ID。应在共享读取出口复核原授权，确实失权时丢弃结果、标识和缓存，保留仍有权查看同代历史时的正常重试。该夹具的 `task-docs` 未达触发点，`chat` 仅核对了共享路径，均未计作已复现。

#### F6 · major · desktop/src/workflow/studio/model.ts:53–62,139,163–180

Evidence: PRD 第 2、4、5 项及 `req:frontend/index#studio-mode-parity` 要求按已核实的回执说明活动、步骤和评审轮次。`native/internal/follow/receipt_feed.go:61–85` 保留有效回执，`follow/workspace.go:165–186` 可以另选更新的 Codex 或 DSH 为主要宿主。`receiptActivity` 要求两者同名，导致 `receiptText` 将有效回执误报为未核实。

- R3 open: 沿用 `Tasks.spec.tsx:241–248` 同代混合宿主行，Pi 已确认 2.2 第二轮通过，`receiptRevision=10`，主宿主依次为 Codex 和 DSH。主会话 `checks/r4-mixed-1-red.log` 的两项在覆盖层第 391 行均得到「Pi · 未核实本次活动，请在原会话继续一轮」。任务详情 `Tasks.tsx:77,96–100` 也调用同一函数，首个断言失败后未执行详情断言。应分别判断主宿主选择和回执活动，保留有效结果、失效原因及原有权限边界。

Checks:

本轮只读核对候选、两仓桥接与回执契约、前置任务第 20 轮、验收材料及主会话补充对照。候选 72 项与 `tests/runs/12-26-app-follow-integration-r3/SHA256SUMS` 的 174 项摘要均匹配。未执行测试、脚本、构建、客户端或窗口。下列实测均取自既有记录。

1. **安装与版本已核对。** `archive-first`、`reproduce-1`、`panel-final-1`、`hostkit-final-1`、`pack-4` 与 `r3-pack-compare-1` 覆盖离线八份归档、六种目标、缺损拒用、显式在线选择、预览和安装、升级、重装及其他来源保护。选定上游 `14f3c975` 的本地 `0.18.1-local.16`。插件优先使用启动环境的 `SPECRUNE_BIN`、PATH，读取端只用已校验的随包 CLI。`.17` 仅核对读取兼容性。
2. **双端流程已核对。** `planning-*-2`、`receipt-*`、`goal-pi-3`、`goal-opencode-2` 及第三轮回放覆盖 Pi 1.6.0、OpenCode 2.6.7 的真实加载、子目录启动、规划、2.1、2.2 未过、2.3、2.2 通过、3.3、3.4 完成及归档。实例摘要 `510d42068f64`、`8f026dc7fcbd` 重读一致。实际活动、回环脚本模型与 CLI 前台操作分开核对，指南或失败工具没有记功。
3. **交错与恢复已核对。** `linked-both-1`、`peer-*`、`removed-*`、`r3-peer-*` 及异常退出记录覆盖同仓同名工作树、贡献方与非贡献方退出、版本 1 → 2 和三种选择模式。Pi 实等 90 秒过期，OpenCode 异常退出 2.578 秒后收到停止并恢复，独立模式同样有停止，未测到静默过期。1.2 秒轮询下两端首次定位 960 / 1799 毫秒，完成撤下 511 / 1021 毫秒，合成 Codex / DSH 定位 1241 / 1250 毫秒。均为单次监控观测。
4. **界面与权限部分通过，见 F5、F6。** 12 份状态回放、键盘处理器及服务端渲染覆盖自动、固定、隐藏后复核、归档和重建。Pi、OpenCode 访次无对话正文，不授予恢复、停止或发送权限。没有实测窗口、读屏器和屏幕绘制耗时。
5. **原宿主与回退已核对。** `controls-controls-2`、`old-*`、`core-17-read-1` 及打包对照保留两版 DSH 桥、Codex 既有入口和旧版静态浏览及人工接力。已有桌面 124 项、共享 43 项、服务 16 项、面板脚本 18 项通过，另有类型、格式和 Go 静态检查记录。未实测公网、其他平台或付费模型，未重跑全套。

Promote: `req:backend/index#desktop-host-source`、`req:backend/desktop-sessions#receipt-source`、`#readonly-receipts` 和 `req:frontend/index#studio-mode-parity` 已包含约束，无新增待提升项。

Verdict: red

第三轮确认 F1 至 F4 已完成。补充对照在冻结的第三轮候选上复现 F5 和 F6。标识复用出现在首次点开任务和直接取图时，文字误报出现在两类主宿主共用同一份 Pi 回执时。按已授权持续修复至通过的范围继续，保留第三轮候选供前后对照。第四轮使用同一验收标准，继续在后台串行验证，不启用窗口。

### Fix F6 · R3 · 2026-12-27

- Fix3 fixed: F6 在 `desktop/src/workflow/studio/model.ts:53–72,166–188` 分开判断自动选图与回执文字。主宿主为 Codex 或 DSH 时，同代 Pi 或 OpenCode 回执有有效版本、任务仍在规划或进行中且活动状态可识别，任务详情和画布就按回执宿主显示步骤、操作结果及评审轮次。缺少步骤或轮次无效时不报评审通过。自动选图仍取原生层选中的主宿主，版本和单独的回执提示均不授予控制权限。过期、停止和改绑保留各自的原因。
  Proof: red first — 主会话核对两侧 `desktop/src/workflow/studio/Tasks.spec.tsx` 逐字节相同。冻结 R3 在第 320 行的四组组合均失败，Codex、DSH 分别配合 Pi、OpenCode 时，详情缺少 2.2 第二轮通过的文字，画布误报「未核实本次活动」，其余 20 项通过。修订后 24/24 通过，含首审未过、操作失败、只有活动、手选非当前任务、缺失或异常版本、无效轮次、缺少步骤、失效回执及冲突宿主对照。见 `r4-f6-2-red.log`、`r4-f6-2-green.log` 和格式检查 `r2-desktop-format-4.log`。本项以任务详情服务端渲染和画布模型回放验证，未启动实际窗口。待独立复审。

### Fix F5 · R3 · 2026-12-27

- Fix3 fixed: F5 在 `native/internal/ring/service.go:284–317,351–397` 统一星环各读取入口的收尾检查。末次回执读取后复核项目的历史访问权限、工作区和任务代次。回执同时变化或读取失败时也检查原授权，确已失效则丢弃结果、标识和缓存，重新登记不能恢复旧选择。仍有同代历史权限时保留原 ID 供重试，临时访问继续核对原活动，无需在正常读取时再次发现活动。
  Proof: red first — 主会话在冻结 R3 上回放 `native/internal/webstudio/receipt_ring_turn_test.go:553–672` 的 `TestRingTaskRefreshRevokedDuringFinalReceipt`，8 项中 7 项失败。第 667 行的 task、workflow、chat、task-docs 均返回已撤权的内容，第 671 行还确认这四项及撤权并停止、替换任务目录、替换 .specrune 目录均能复用旧 ID。修后相同回归 8/8 通过。五个入口分别覆盖保留登记、移除登记、移除登记且读取失败、仍有最近项目授权的 20 项对照通过。webstudio 18 个顶层用例、ring 21 个顶层用例均通过，含历史、临时访问及取消对照。见 `r4-f5-1-red.log`、`r4-f5-1-green.log` 和 `r4-ring-1-green.log`。本项使用原生服务回放，未启动窗口。待独立复审。

### Round 4 — 2026-12-27

Diff: `it-r4-view` 对 `it-r4-base`，补丁 `it-r4.diff` 的 SHA-256 为 `627b19386c05e71e997e6c19ff56a79eec75a5aa54cebb3b06856cb61bdd7443`。相对 R3 仅两份实现及两份测试变化。

Reviewer: specrune-check (integration_check_four)

Candidate: green

New: none

Verified: F5, F6, F1, F2, F3, F4

Reopened: none

- **F5 · blocker · R4 verified**。`native/internal/ring/service.go:205–230,246–260,284–395` 将详情、刷新、画布、对话和文档交给同一读取出口。最后一次读取回执后核对历史授权、物理目录及任务代次。结果有变或读取失败时也核对能否重试。撤权清除原标识和缓存，同代仍获授权时保留重试机会。核对 `r4-f5-1-{red,green}.log` 与 `receipt_ring_turn_test.go:553–672`，R3 第 667 行四个入口交付已撤权的响应，第 671 行七种情况复用原标识。R4 八项全过，另有五个入口的 20 项登记及独立授权对照通过。
- **F6 · major · R4 verified**。`desktop/src/workflow/studio/model.ts:53–72,122–144,166–188` 按主宿主选图，用同代有效版本识别另一端的回执。详情和画布共用提示，失效回执、无步骤或无有效轮次不显示评审通过。`r4-f6-2-{red,green}.log` 对照 `Tasks.spec.tsx:293–377`，R3 第 320 行在 Codex、DSH 分别搭配 Pi、OpenCode 时四项失败。R4 共 24 项通过，含未通过、停止、过期、冲突、手选和无控制权对照。
- **F1 · major · R4 verified**。`ring/scene/monitor.js:563–608,1344–1370` 和 `ring/service.go:99–109,307–316` 保留暂时不可读时的遮罩和原选择，失权时清空。核对 `r3-f1web-2-red`、`r3-f1ring-1-red` 与 R4 原生回归，投影中状态变化、同代归档、临时授权撤销及迟到回复的处理仍有效。
- **F2 · major · R4 verified**。`desktop/workflow-host/runtime.ts:242–255,352–365`、`goTasks.ts:21–37`、`GoStudio.tsx:412–475,495–515` 保留工作区、引用、代次和来源键匹配。`r2-desktop-3-*` 和 `r2-f2-service-3-*` 覆盖初次打开前同名重建及同代归档。
- **F3 · major · R4 verified**。`webstudio/window.go:72–93,249–258`、`studio/model.ts:106–164`、`GoStudio.tsx:257–312,529–566` 与 `src/client/app/useWorkflow.ts:729–807` 保留任一贡献者变化后遮罩、复核及拒绝迟到响应的处理。核对 `r3-f3web-1-*`、`r3-f3ui-1-*`、`r3-covered-1-*` 和 R4 的工作台版本及混合宿主对照。
- **F4 · minor · R4 verified**。`native/README.md:154` 先激活、再继续一轮，出现有效活动后启用自动跟随，与 `Tasks.tsx:185,259–269` 一致。

Checks:

只读比对候选补丁、任务文档、检查清单、两仓桥接契约、上游插件和既有日志。候选 72 项、`tests/runs/12-26-app-follow-integration-r4/SHA256SUMS` 的 199 项及 `logs/r4-checked.sha256` 的四项均匹配。遵照负载限制，未重跑脚本、测试、构建、客户端或窗口。以下实测按各自受测版本记录。

1. **安装与来源。** `archive-first`、`reproduce-1`、`hostkit-final-1`、`panel-final-1` 和 `panel-upgrade-2` 覆盖上游 `14f3c975` 的离线 `0.18.1-local.16`、八份归档、六种目标选择、预览、重复安装、升级、卸载重装、缺损拒用和其他来源保护。在线版需要明确选择。安装文件匹配与实际加载分开提示。Pi 取消信任后无新活动。
2. **真实客户端与实包服务。** `planning-*-2`、`receipt-*`、`goal-pi-3` 及 `goal-opencode-2` 记录 Pi 1.6.0 和 OpenCode 2.6.7 从子目录加载、绑定并提供活动。回环脚本模型、CLI 前台执行及评审账本分别核对。规划、2.1、2.2 未过、2.3、2.2 通过、3.3、3.4 完成及归档有记录。指南、预览和失败工具未记为完成。新观察器恢复实例摘要 `510d42068f64`、`8f026dc7fcbd`，无重复步骤。
3. **并发与恢复。** `receipt-both-1`、`linked-both-1`、`peer-*`、`removed-*` 和 `crash-*` 覆盖交错切换、同名工作树、贡献方退出及重连。Pi 实等 90 秒过期。OpenCode 异常退出后 2.578 秒收到停止，未实测静默过期。1.2 秒轮询下两端首次定位 960 / 1799 毫秒，完成撤下 511 / 1021 毫秒。合成 Codex / DSH 定位 1241 / 1250 毫秒。均为单次监控采样。
4. **界面与只读。** 结合真实服务观察、前轮 12 份状态回放、`keyboard-1` 和本轮组件静态渲染，核对经典、星环及浮窗自动选择、固定、隐藏返回、断线和归档。外部访次无对话正文，观察不提供恢复、停止或发送权限。未操作真窗口、鼠标或读屏器，未测屏幕绘制耗时。
5. **既有宿主和兼容。** `controls-controls-2`、`old-*`、`core-17-read-1` 及 `r4-pack-compare-1` 记录 Codex、DSH 的合成 2.3、两版 DSH 桥保留、旧 CLI 静态浏览与人工接力、.17 核心读取兼容和 macOS arm64 打包资源核对。R4 桌面 130 项、webstudio 18 个及 ring 21 个顶层用例通过。类型、格式和 Go 静态检查有记录。未核验公网、其他平台实机、付费模型或全量套件。

Promote: 候选 `req:backend/index#desktop-host-source`、`req:backend/desktop-sessions#receipt-source`、`#readonly-receipts` 及 `req:frontend/index#studio-mode-parity` 已覆盖本轮要求，无新增待提升项。

Verdict: green

主会话确认 F1 至 F6 均已验证，无新增或重开项。验收时已逐项复核候选和 199 份材料。复审后、写入实际工作树前，原隔离目录不可用。本次按同一任务的编辑记录及未变的原始工作树，逐轮还原候选并对照此前独立保留的清单。四轮 53、68、72、72 个路径分别相符，重算四份完整差异的 SHA-256 均与复审记录一致。交付只采用第四轮已核验内容。
