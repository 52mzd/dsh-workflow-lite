# 桌面会话

## 自动预览与工作区授权分离 {#preview-authority}

**Trigger** 桌面监控或符文星环从外部 Codex、DSH、OpenCode 或 Pi 对话发现项目。

**Constraint** 沿用宿主查找最近 SpecRune 项目根目录的规则，允许从项目子目录启动。只有当前活跃会话的绑定可以选择任务。临时项目只可在浮窗或星环只读预览，不持久化目录、不授予工作区权限。星环区分已登记与临时会话的身份，降级时撤销旧读取标识和缓存。范围切换或活动结束时取消相应订阅。否则可能把空闲会话的历史进度展示给无关对话。

## 接管以确认归属为准 {#confirmed-resume}

**Trigger** 接管已绑定的原生会话，或通过应用历史继续原会话。

**Constraint** 续接 Codex 时，仅在原会话的恢复请求被明确拒绝、尚未发出指令时，允许检查当前用户的本机共享服务。核实线程已加载、工作区和授权相符，绑定后发送前再查空闲。服务可能将同时提交的输入合入已有轮次，因此须核对新轮次和首条用户消息的归属后才建立本机运行区间、响应审批或发送中断。未确认时保留提醒，不重发，不屏蔽外部进度。实现与回归测试见 `native/internal/runner/codex_shared.go` 和 `native/internal/runner/relay.go`。

OpenCode 与 Pi 可以在新进程中恢复仍由另一端使用的会话。发起接管前须核对项目根目录、任务、原生会话创建时间及当前分支的完成状态。创建时间晚于原绑定或应用记录的阶段时，不能让同 ID 新会话承接旧指令。确认后至发送前再次核验，失败时保留原会话，不改发到新会话。见 `native/internal/webstudio/relay_resume_identity_test.go`、`native/internal/evidence/pi_store_test.go` 和 `native/internal/evidence/relay_session_test.go`。

接力与接管中的工具审批只授权一次。若工具参数或扩展确认文本含可识别的凭据、完整聊天记录，或者缺少能说明操作的参数，拒绝请求。不能把敏感原文交给界面，也不能隐去关键动作让用户批准。见 `native/internal/runner/interactive_approval_test.go`。

## DSH 工作流的客户端选择 {#dsh-runtime-choice}

**Trigger** 检测、审批或启动 DSH 工作流，包含续接已有会话。

**Constraint** 命令行和桌面版可能报告相同的初始化版本而支持不同的会话操作。检测必须隔离配置写入，不能触碰实际会话。仅在自动选择且能确认缺少所需能力时，才可在审批前选择经验证的桌面版程序。手选程序、未知结果、超时和审批后变化均不可静默换用其他程序。实际进程在绑定或续接前还要核对一次。发送后即使没有回执也不自动补发，否则同一任务可能重复执行。验证见 `native/internal/runner/dsh_sdk_test.go`、`native/internal/webstudio/dsh_sdk_test.go` 与 `native/internal/webstudio/execution_test.go`。

来源为 dsh-legacy-host-compat（2026-12-26）。

## 派发的终态回执 {#codex-spawn-receipt}

**Trigger** Codex 桌面版以函数结果返回派发回执。

**Constraint** 依照调用来源和请求标识匹配回执。不能将失败或未知输出记作成功，也不能让已结束的失败派发挡住后续确实执行的步骤。由 `native/internal/evidence/codex.go` 识别执行事实，工作流服务统一判步。

## 托管交接与执行证据 {#managed-handoff}

**Trigger** 桌面应用按 SpecRune 任务在多个客户端之间自动交接。

**Constraint** 必须把角色和本轮实际执行分开记录。`native/internal/webstudio/management.go` 在交接前核实同一工作区、任务目录身份、工作流版本和会话归属，避免把上一轮的内容传给已改绑的客户端。`native/internal/runner/management.go` 要求阶段执行成功且结论明确，不能仅因回复写着「通过」就继续。推进授权仅适用于交接，每次客户端权限请求仍需单独处理。回修应回到同一实现会话，复审应独立于实现。

## 浮窗步骤与连线 {#observed-trail}

**Trigger** 任务已创建或激活但尚未读阶段指南，或同一张卡片被反复访问。

**Constraint** `desktop/workflow-host/follow.ts` 把有效会话命令计入最近轨迹，文档推断和调度意图不算执行。按真实时序选择连线。复审后直接汇总时，从审查连向汇总，按卡片位置连接会误报成修复失败。时间戳相同且指向不同步骤时不得猜测顺序。同一条成功命令的串行分段可按分段顺序展示。工作流回执在同一核验窗口内可按序号还原先后，其他来源仍按原时间判断并列。旧版日志缺少派发回执时，最近轨迹不显示该请求。

历史图可能比执行记录更完整。按同一任务、同一代次保留旧图和新记录中的步骤。文档只能补充展示，撤回材料时保留仍有其他依据的步骤。单凭图或文档不能恢复执行时间、已走连线或会话访问。回看归档时，只在选中的项目和任务内核实会话归属，时间上界缩短或换绑后须撤回失效记录。验证见 `desktop/workflow-host/external.test.mjs` 和 `native/internal/webstudio/archive_history_upstream_test.go`。

项目可以为同一编号指定不同操作。命令、文件写入、技能和派发没有明确步骤编号时，只能对应到指南中含义相符的步骤。显式编号及直接回执保留项目编号和实际时间。验证见 `desktop/workflow-host/customGuide.test.mjs`。

来源：12-29-specrune-step-details（2026-12-29）。补充 req:backend/desktop-sessions#preview-authority。

## 从监控轨迹打开步骤对话 {#monitor-visit}

**Trigger** 从最近执行记录请求对话，或在对话打开时补回早期记录。

**Constraint** 最近轨迹是经过筛选的有限序列。应按当前授权的任务身份、步骤和实际执行时间确认唯一访问，刷新时保持已验证的访问标识。若发生歧义或权限失效，应清空内容，不能改为显示另一轮同名步骤的对话。验证见 step_dialogue_test.go 和 TestLauncherDialogueThroughWorkflowHost。

来源：arc-ring-monitor（2026-12-22）。补充 req:backend/desktop-sessions#observed-trail，沿用 req:backend/desktop-sessions#preview-authority 的权限范围。

切换轮次或监控视图时，完整记录里可能包含最近轨迹已过滤的单独派发。按总轮数倒推「上一步 / 下一步」会跳到另一轮的相邻步骤。各视图应等执行时间唯一匹配后再开放相邻导航。只有旧宿主整条轨迹都不提供时间，且本轮已成功读完时，才能按轮次定位。筛选规则见 `desktop/workflow-host/launcherVisits.ts`，跨视图验证见 `native/internal/launcher/observatory_folio_test.go`。

来源：ring-frosted-surfaces（2026-12-24）。沿用本节的任务身份和授权约束。

## 只读回执与控制权限 {#readonly-receipts}

**Trigger** 工作流服务接收 Pi 或 OpenCode 的外部回执，或外部标识与受管会话重名。

**Constraint** 观察来源只参与已授权工作区和当前任务代次内的进度计算。控制请求须独立核实受管目标和工作区。丢失来源或更换运行后，应从仍然有效的记录重算进度和流水，不能让同一任务的其他会话续用已撤销记录。重启后按明确的修复和复审顺序还原轮次，缺少顺序证据时不能推断轮次、评审结论或跨会话的活动步骤。见 `desktop/workflow-host/observedSessions.test.mjs`、`observedRounds.test.mjs`。

来源为 app-readonly-sessions（2026-12-26）。

同一条原生会话可以先后处理多个任务。无法确认结果的复合命令也可能中途切换任务，须停止把后续步骤归给前一个任务。跨轮刷新以原生会话的创建时间区分重建与追加，避免同名新记录继承旧进度。见 `native/internal/webstudio/relay_external_integration_test.go` 与 `native/internal/follow/relay_integration_test.go`。

同一项目中并发对话要分别核验任务绑定。未绑定的对话不能继承同目录其他会话的步骤。当某一端结束时，只移除它的活动状态。见 `native/internal/webstudio/relay_concurrent_integration_test.go`。

补充自 desktop-relay-hosts（2026-12-27）。

工作台的 `studio_state` 仅为具有有效回执的任务行附加窗口内的数字版本 `receiptRevision`。版本涵盖同一任务代次的所有有效来源和步骤记录。任一来源退出、重新绑定或贡献变化时，即使主宿主和步骤文字未变，版本也要变化。最后一个来源退出时移除版本。仅刷新心跳时保持版本稳定。原始会话、运行、操作标识和内部指纹不得传给工作台。版本不能用于授予权限。回归见 `native/internal/webstudio/receipt_studio_state_test.go`。

补充自 12-26-app-follow-integration（2026-12-27）。

## 工作流回执的来源核验 {#receipt-source}

**Trigger** 原生层通过 SpecRune 工作流回执发现活动、恢复步骤或更新已有监控。

**Constraint** 先确定有权查看的项目范围。临时预览需要独立可信的活动来源，回执不能自行授予目录权限。仅用经过应用校验的 CLI 读取版本化窗口。按仓库、工作树、当前指针、任务目录身份和运行核对归属，活跃状态还需本次运行未过期的心跳。耗时读取后重新核对每个来源，撤销或更换的来源不得借同一任务的其他会话保留旧记录。仅有旧指针或无法核验窗口时保留已有权限内的静态内容。

**Constraint** Pi 和 OpenCode 自动跟随只接受核心的工作流回执 v1。自动选图和展示 Pi、OpenCode 执行步骤都需要当前绑定及同一运行的有效心跳。已登记项目仍可查询原本有权查看的历史文档。原生活动可提供独立核实的项目根，不能用原生命令、项目链接当前的目标、旧版指针或日志补回绑定、步骤或心跳。没有可用的 CLI、没有回执或读取失败时，保留授权内的静态任务图，其他有据可查的会话仍可显示。

**Constraint** 工作台、浮窗和星环各自管理授权。同一物理工作树连续观察期间，共享序号进度及已退出的窗口代次。单个视图退出、授权交接或切换同一目录的路径拼写都不能使旧快照重新生效。最后一处授权结束时释放缓存和读取名额，下一次授权重新核对目录。大小写相近但实际目录不同的项目保持隔离。每个窗口最多记住 256 个代次，每个读取器最多同时保留 64 个根路径。满额时不得淘汰已核实来源来接纳新数据。两个视图同时持有原路径时，其中一个切换到同一目录的别名，另一个随后退出，仍属连续观察。

**Constraint** 同一会话重新绑定原任务，任务代次可能不变。显式绑定会重写指针。检查新运行的绑定时，若指针早于同一会话上一次运行仍可见的绑定证据，其他会话写入同一目录也无法消除这个矛盾。仅有新心跳时不要求改写指针，窗口裁剪掉的信息不作推断。公开窗口和当前指针已经互相矛盾时，撤下该会话的自动选择和执行进度。待核心重新确认后按实际运行恢复。文件时间只能用于排除冲突，不能用来认领步骤。保留其他仍可核验的会话。

**Constraint** 复用缓存和确认会话时也要核对关联工作树所属的仓库。主工作树丢失、被替换或无法核验时撤回旧结果。恢复原仓库后可以重新核验，仍要遵守已确认的停止和撤销记录。

**Constraint** 回执文件只用来发现变化。即使文件大小和修改时间未变，原位更正或损坏也要触发重新核验。其余来源身份有效且文件未变时共享已有读取结果。文件变化时，通过 CLI 核对当前窗口与上次窗口仍然重叠的每个事件。同代同序号的内容一旦冲突，撤回依赖它的展示。恢复与原记录一致的窗口后可继续跟随。新增事件或心跳不能使有冲突的记录重新生效。

**Constraint** 已有手动接力单独核验用户指定的会话、项目和受管记录。手动轮询可延续同源的部分步骤。自动跟随取得的是当前完整回执窗口，按仍有效的来源重算步骤、当前节点和评审轮次。切换、撤销或更正后不得沿用已失效的记录。自动观察不能授予接力或控制权限。

**Constraint** 星环在已登记项目中分别核实实时来源和历史读取范围。打开详情、刷新列表时保留仍有效的当前步骤，停止后清除活跃状态。无论先打开活动、目录、列表还是详情，交接时都要核对已观察工作树仍有的授权。切换项目也要保留连续授权期间的停止序号。独立活动可以延续观察，不能延续已撤销的历史标识。历史权限不能触发活动发现。切换项目时取消旧请求，保留仍有权读取的历史任务标识，切回时重新核验。临时预览和撤权后的标识不能沿用。

**Constraint** 以同一窗口的序号去重和排序，保留原始毫秒时间。只在同一任务、同一份已核验快照内比较相对顺序，其他任务的事件不得推移本任务的时间。请求、阅读指南或失败不足以证明阶段成功。按项目完整指南识别评审步骤，评审还需配对结果和该轮账本结论。其他来源同毫秒出现不同步骤时，不推断它们的先后和连线，保留有独立证据的评审顺序与结论。没有步骤编号的操作不得恢复旧步骤的活跃状态。裁剪后的窗口重新计算可见轮次，不补写丢失的修复经过。只向工作流服务传递限定到当前任务代次的步骤、时间、快照内相对顺序、状态和已核验结论，原始会话键和操作参数留在来源侧。

**Constraint** 星环和浮窗在首次通知绑定、交付实时内容或复用缓存前，须确认项目仍在显式监控范围内，或原有独立活动仍指向同一工作树。最后一次回执查询也可能跨过活动结束的时刻，查询后须复核目录权限。历史权限不能延续实时标记。一端退出时，当次仅用原先已确认且仍有效的来源重算，不接纳同名的新任务或同会话的新运行。

来源为 app-host-evidence（2026-12-27）。验证见 `native/internal/receipts`、`native/internal/follow/{receipt_source,receipt_live,receipt_boundary_integration,receipt_integration,receipt_order_integration}_test.go`、`native/internal/webstudio/{receipt_authority,receipt_direct_history,receipt_handoff,receipt_legacy_integration}_test.go` 和 `desktop/workflow-host/{receiptWindow,receiptRoles,receiptOrder}.test.mjs`。沿用本页的临时预览和只读权限约束。

星环通过 `studio_ring` 的 `task-refresh` 复核已签发的任务标识，沿用 `task` 的授权和代次检查。只有 `state=ready` 携带 `task` 快照。读图暂时失败，或读取期间步骤、有效来源、原生轮次发生变化时，丢弃旧图并复核原授权和任务代次。仍有权读取同一任务时返回 `unavailable`，下一次刷新重新取图。已登记的同代任务移入归档后可以继续查看。临时预览仍须核对原活动授权。

传输失败或活动列表未列出某任务都不能证明权限已撤销。最后一次回执查询返回后也要核对历史权限。标识失效、权限撤销或请求交付前范围改变返回 `missing`，不得用同名新任务接续。见 `TestTaskRefreshRetainsOnlyAuthorizedIdentity`、`TestRingTaskRefreshRejectsInFlightScopeChange`、`TestRingTaskRefreshDuringProjection`、`TestTaskRefreshRechecksIdentityDuringProjection` 和 `TestRingTaskRefreshRevokedDuringFinalReceipt`。

来源为 12-26-app-follow-integration（2026-12-27），重试和遮罩见 req:frontend/index#studio-mode-parity。

## 共享 Goal 的查询边界 {#studio-shared-goal}

材料检查通过时，前置任务仍可能未完成。依赖按同代 CLI 对父任务的查询展示，归档的前置任务由核心判断。验收预览可能保存本地材料快照，只在用户请求时生成。运行状态由同版本的共享驱动解释，和会话心跳、桌面托管分别呈现。

查询结果本身不带完整的工作树与会话身份。调用前后核实工作树、任务代次、真实客户端会话和当前绑定。同一个会话重新绑定同名任务也要丢弃旧结果。已完成但未归档的叶任务保留原绑定时允许查看状态，禁止发起新预览。页面只持有临时选项和可展示的事实，查看权限不能转为执行授权。验证见 `native/internal/webstudio/goal_integration_test.go`、`native/internal/webstudio/goal_test.go` 和 `desktop/src/workflow/studio/TaskGoal.spec.tsx`。

来源为 12-28-studio-goal-status（2026-12-28）。

## 共享 Goal 的终端交接 {#studio-goal-terminal}

共享驱动为每个步骤建立新会话。原会话托管、跨客户端接力和 Codex 原生目标使用各自的授权。工作台只交接单个已绑定任务，不自行推进驱动步骤。启动与预览使用相同的材料、范围和预算。点击后和终端实际接入时都需重验工作树、绑定、材料、客户端、依赖和运行，并与现有写入及作业互斥。预览列出的同名文件仍可能换了内容，不能只比较路径。

只有用户点击打开终端才可唤起窗口。备用命令只携带当前应用的短期一次性交接标识。服务端在真实终端上运行官方驱动，用户本人输入确认码。改选、重查和项目切换撤销尚未领用的命令，查看进度不打断已交接的运行。旧检查点缺少参数或轮次时禁止自动补默认值。停止在原生确认后按当前绑定、运行和修订复查，只请求一次撤权。状态不明时保留现场并提示重新查询。归档操作已经在途时，核心允许按原路径和会话标识查询已移走的任务，响应无法独立证明原绑定。此时只提示在原终端核实，禁止工作台恢复或停止。会话忙闲以本次查询末尾核实的结果为准，忙碌时仍可查看和单独核实停止资格。

验证见 `native/internal/goalterm`、`native/internal/sharedgoal/actions_test.go`、`native/internal/webstudio/goal_action_integration_test.go`、`native/internal/webstudio/goal_window_test.go` 和 `desktop/src/workflow/studio/TaskGoal.spec.tsx`。

来源为 12-28-studio-goal-hosts（2026-12-28）。
