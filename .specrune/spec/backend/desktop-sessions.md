# 桌面会话

## 自动预览与工作区授权分离 {#preview-authority}

**Trigger** 桌面监控或符文星环从外部 Codex 或 DSH 对话发现项目。

**Constraint** 沿用宿主查找最近 SpecRune 项目根目录的规则，允许从项目子目录启动。只有当前活跃会话的绑定可以选择任务。临时项目只可在浮窗或星环只读预览，不持久化目录、不授予工作区权限。星环区分已登记与临时会话的身份，降级时撤销旧读取标识和缓存。范围切换或活动结束时取消相应订阅。否则可能把空闲会话的历史进度展示给无关对话。

## 接管以确认归属为准 {#confirmed-resume}

**Trigger** 续接已有 Codex 会话，原客户端仍持有写入权。

**Constraint** 仅在原会话的恢复请求被明确拒绝、尚未发出指令时，允许检查当前用户的本机共享服务。核实线程已加载、工作区和授权相符，绑定后发送前再查空闲。服务可能将同时提交的输入合入已有轮次，因此须核对新轮次和首条用户消息的归属后才建立本机运行区间、响应审批或发送中断。未确认时保留提醒，不重发，不屏蔽外部进度。实现与回归测试见 `native/internal/runner/codex_shared.go` 和 `native/internal/runner/relay.go`。

## 派发的终态回执 {#codex-spawn-receipt}

**Trigger** Codex 桌面版以函数结果返回派发回执。

**Constraint** 依照调用来源和请求标识匹配回执。不能将失败或未知输出记作成功，也不能让已结束的失败派发挡住后续确实执行的步骤。由 `native/internal/evidence/codex.go` 识别执行事实，工作流服务统一判步。

## 托管交接与执行证据 {#managed-handoff}

**Trigger** 桌面应用按 SpecRune 任务在多个客户端之间自动交接。

**Constraint** 必须把角色和本轮实际执行分开记录。`native/internal/webstudio/management.go` 在交接前核实同一工作区、任务目录身份、工作流版本和会话归属，避免把上一轮的内容传给已改绑的客户端。`native/internal/runner/management.go` 要求阶段执行成功且结论明确，不能仅因回复写着「通过」就继续。推进授权仅适用于交接，每次客户端权限请求仍需单独处理。回修应回到同一实现会话，复审应独立于实现。

## 浮窗步骤与连线 {#observed-trail}

**Trigger** 任务已创建或激活但尚未读阶段指南，或同一张卡片被反复访问。

**Constraint** `desktop/workflow-host/follow.ts` 把有效会话命令计入最近轨迹，文档推断和调度意图不算执行。按真实时序选择连线。复审后直接汇总时，从审查连向汇总，按卡片位置连接会误报成修复失败。时间戳相同且指向不同步骤时不得猜测顺序。仅当同一条成功命令内有串行分段的证据时，最近轨迹可按分段顺序展示，原始时间和审查分支判定不变。旧版日志缺少派发回执时，最近轨迹不显示该请求。

## 从监控轨迹打开步骤对话 {#monitor-visit}

**Trigger** 从最近执行记录请求对话，或在对话打开时补回早期记录。

**Constraint** 最近轨迹是经过筛选的有限序列。应按当前授权的任务身份、步骤和实际执行时间确认唯一访问，刷新时保持已验证的访问标识。若发生歧义或权限失效，应清空内容，不能改为显示另一轮同名步骤的对话。验证见 step_dialogue_test.go 和 TestLauncherDialogueThroughWorkflowHost。

来源：arc-ring-monitor（2026-12-22）。补充 req:backend/desktop-sessions#observed-trail，沿用 req:backend/desktop-sessions#preview-authority 的权限范围。

切换轮次或监控视图时，完整记录里可能包含最近轨迹已过滤的单独派发。按总轮数倒推「上一步 / 下一步」会跳到另一轮的相邻步骤。各视图应等执行时间唯一匹配后再开放相邻导航。只有旧宿主整条轨迹都不提供时间，且本轮已成功读完时，才能按轮次定位。筛选规则见 `desktop/workflow-host/launcherVisits.ts`，跨视图验证见 `native/internal/launcher/observatory_folio_test.go`。

来源：ring-frosted-surfaces（2026-12-24）。沿用本节的任务身份和授权约束。
