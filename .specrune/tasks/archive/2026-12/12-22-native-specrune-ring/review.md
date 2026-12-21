# Review ledger

## Findings

### F1 · major · native/internal/ring/project.go:76

Evidence: 验收要求保留真实步骤和轮次。工作台会过滤接管时段的原始日志，并由 `native/internal/webstudio/managed.go:165-183` 用 `managed:<generation>` 报告已核实的阶段。在隔离的工作流宿主夹具里输入托管的 2.1、2.2、2.3、2.2，得到四个访次，内部归属均为 `codex_managed:<generation>`。Go 仅匹配 `external:`，且 `snapshot.go:85-105,133-138` 在托管合并前建立归属表，最终丢弃全部四次。
- R1 open: 保留已确认的托管访次和轮次，按各阶段的真实宿主展示。无法确证会话时仅隐藏对话。补跨层断言覆盖接管后重复审查。
- R1 fix: 按同任务的阶段、时间及宿主保留托管执行，没有可靠归属时不提供对话。
  Proof: native/internal/webstudio/ring_test.go:137 修复前断言 lost confirmed managed visits: []，真实工作流服务与夹具复现，修复后验证三次访次和各阶段宿主通过。
- R2 verified: 托管记录按任务代次、阶段和完成时间核验，每个阶段保留对应的宿主。TestRingManagedVisits 和 TestRingManagedVisitsThroughWorkflowHost 均通过，重复的 2.2 记为第二轮，托管标识不能用来读取对话。

### F2 · major · desktop/src/workflow/ring/scene/monitor.js:601

Evidence: `backend/desktop-sessions.md#observed-trail` 要求同刻不同步骤不得猜测次序。隔离夹具中两个客户端都在 101 毫秒分别提交 2.1 和 2.2，`launcher.ts:102-113` 返回空的 current，两个访次均为 tied。项目行、标题和默认阅读栏仍在 `monitor.js:601,663` 和 `reader.js:270` 回退到数组末项。此时画布的 taken 还包含仅凭这两条记录生成的 2.1→2.2。
- R1 open: 星环各处一致处理同刻冲突，不按客户端顺序选当前步骤，也不将仅凭冲突记录得出的连线标成已走过。保留同一条串行命令的已知顺序。
- R1 fix: 同刻冲突不从数组末尾猜测当前步骤，去掉未证实的条件线，保留同一指令的真实顺序。
  Proof: desktop/workflow-host/ring.test.mjs:191 修复前期望空数组，实际 taken 包含 2.1→2.2。修复后冲突与可确定顺序的用例均通过，并补 selection.spec.ts。
- R2 verified: 项目行、标题和默认阅读栏共用 currentStep，末次同刻冲突时不选择步骤。filterTiedEdges 同时影响步骤图和画布，保留同一条串行命令以及独立确认过的连线。已核对宿主断言和两种排列的前端测试。

### F3 · major · desktop/workflow-host/launcher.ts:59

Evidence: 验收要求显示真实执行，`backend/desktop-sessions.md#codex-spawn-receipt` 和 `#observed-trail` 要求区分请求与执行。在隔离夹具中仅传入 `{tool:'specrune_check',at:101,unconfirmed:true}`，得到空的 visits，但 2.2 的 recorded 为 true，status 为 done，画布同样标为已完成。原因是 `follow.ts:207-231` 仅从最近轨迹排除了旧请求，星环将原有兼容图的全部记录直接计作执行证据。
- R1 open: 在星环区分未确认请求与真实执行，补测步骤、统计和画布状态。保留 `external.test.mjs:1106-1136` 约定的既有浮窗行为。
- R1 fix: 仅星环在生成步骤和图之前排除未确认的派发。
  Proof: desktop/workflow-host/ring.test.mjs:217 修复前仅派发请求也返回 2.2 recorded=true/status=done，空结果断言失败。修正后与无请求结果相同，普通宿主回归通过。
- R2 verified: launcherGraph 只对星环请求在 observedProgress 前过滤未确认派发，步骤、统计和画布均使用过滤结果。已核对仅请求、后续实现、保留光标和文档推断四种断言，原浮窗仍沿用现有调用路径。

### F4 · major · desktop/src/workflow/ring/scene/monitor.js:512

Evidence: 验收要求两种视图共用项目库和权限。当前工作区 A，从仅由扫描目录收录的项目 B 打开归档任务和文档，进入项目管理移除该目录后回到星环，原内容仍能显示。按代码路径，`resume():1237-1247` 隐藏时仅暂停画布，恢复时可先重挂缓存图，已有任务跳过项目列表刷新。只要归档任务未活跃，`tick()` 就永远跳过任务核验，已撤销的 B 的对话和文档继续保留。Go 会拒绝新的读取请求，但此时前端没有发起请求。
- R1 open: 恢复星环时也验证已打开的归档任务，授权失效清空阅读器、对话和画布，防止切页前的迟到响应重建内容。补测移除项目后返回。
- R1 fix: 离开视图使读请求过期，返回时验证包括归档在内的任务身份，失败清空内容。Go 也在响应时核验最近项目。
  Proof: native/internal/webstudio/ring_test.go:172 修复前移除项目后 stale project response accepted，修复后在竞态检查通过。TestWKWebViewRing 模拟从另一项目撤销归档任务权限并确认清空文档和画布。隔离副本移除 monitor.js:532 的 revalidate 分支，native/internal/webstudio/ring_integration_darwin_test.go:84 未返回 history，恢复后通过。
- R2 verified: 返回星环时先遮蔽旧内容并重新核验归档任务。失去任务权限后 discardSelection 清空阅读栏、对话和画布，旧的选中请求按代次失效。已复跑最近项目移除的 Go 测试，并核对 TestWKWebViewRing 通过记录。

### F5 · major · native/internal/ring/catalog.go:83

Evidence: 共享权限验收要求临时项目只显示授权内的内容。当前工作区为 A，项目 B 仅由扫描目录收录，B 中的活跃任务只有一个正在运行的外部客户端。打开该任务的「会话记录」，再移除扫描目录。保持临时预览开启，B 仍活跃时，`catalog.go:221-247,261-276` 把同一任务 ID 作为临时项目重新返回。`service.go:124-130` 此时已禁止读取会话记录，但只含 id 和 task 的记录不贡献额外访次，`snapshot.go:187` 的版本也未包含临时权限。恢复时任务请求仍成功且版本可相同，`monitor.js:546-565` 跳过阅读栏更新，原有会话记录仍可见。这与 F4 所述任务已完全不可访问的情形不同。
- R2 open: 将临时预览和正式授权的读取身份分开，降权时使原阅读器和缓存失效。补测同一个活跃任务从已收录变为临时预览，确认原会话记录消失且仍可重新进入临时预览。
- R2 fix: 绑定授权来源和活跃会话集合。降级会使旧 ID、记录和投影失效，前端按新的身份重新选择临时任务。
  Proof: native/internal/ring/service_test.go:289-369 的 TestRegisteredLiveTaskDowngradesToTemporary 修复前在第 338 行报 temporary preview reused the revoked registered task ID，修复后通过。已覆盖会话增减、重新登记及旧 ID 的所有读取路径。
- R3 verified: 已复跑 TestRegisteredLiveTaskDowngradesToTemporary。降级后项目与任务均改用临时标识，旧任务的四种读取均被拒绝，缓存清除。临时预览仍可读任务文档，无法读取会话记录或列出历史任务。增减活跃会话使临时标识失效，仅改变扫描顺序不影响标识。前端核验旧任务失败时清空阅读栏、对话和画布。

## Rounds

### Round 1 — 2026-12-22

Diff: working tree vs b297a63，限本次星环集成，含未跟踪源码。
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4
Verified: none
Notes: 已通过 desktop 两套 tsc --noEmit、工作流宿主 ring.test.mjs 5 项、星环 projection.spec.ts 5 项、Go ring 包 vet 与带 upstream 的测试。F1 至 F3 另用隔离宿主夹具复现，F4 由页面生命周期和权限路径确认。未启动真实应用，未读取日常会话。主工作台的项目管理、编辑和启动仍沿用同一组入口。视图选择和许可说明保留在任务与模块内。

### Round 2 — 2026-12-22

Diff: working tree vs b297a63，限星环集成及共享入口，含未跟踪源码。
Reviewer: specrune-check
Candidate: red
New: F5
Verified: F1, F2, F3, F4
Notes: desktop 主程序和宿主两套 tsc --noEmit、星环 7 项前端测试、Go ring 包 vet、带 upstream 的 ring 和 webstudio 包 TestRing 系列均通过。核对已有 macOS 集成测试通过日志，未重建应用或启动 GUI。F5 由权限与缓存路径交叉检查发现。仅追加本台账，未读取日常会话或原型索引。

### Round 3 — 2026-12-22

Diff: working tree vs b297a63，限星环集成、全窗模式和共享工作台入口，含未跟踪源码。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4, F5
Notes: 已复核托管轮次、同刻冲突、未确认派发及权限撤销。原生全窗复用同一 WebView，两种外观共用命令、项目管理、编辑和执行入口。已检查黑洞过渡、减少动态效果和独立弹层。模式和镜头保留在工作区之外。核对 TestWKWebViewRing 的跨工作区断言，修正前报 workspace switch discarded the ring，修正后两次切换、返回所选步骤及撤销归档权限均通过。复跑 desktop 两套 tsc --noEmit、27 项前端测试、Go ring 包 vet 和带 upstream 的星环相关竞态测试，均通过。分发许可与源文件一致。本轮仅追加台账，未启动 GUI 或读取日常会话。

## 主会话验收

Verdict: green

- 已修复并验证 F1–F5。另补跨工作区往返测试，旧版 TestWKWebViewRing 在切换工作区时报 workspace switch discarded the ring，镜头移至 App 后两次实测通过。项目管理与工作流面板均保留星环，回到经典时释放场景。
- 在独立索引快照完成插件构建、类型检查、lint 和 1377 项测试。桌面两套类型检查通过，319 项前端测试通过，1 项按需启用的 Codex CLI 测试在隔离环境单独跑通，宿主 117 项通过。Go 全量 upstream、vet、定向竞态检查和规格引用检查通过。
- macOS arm64 构建及本地签名验证通过。隔离 WKWebView 验证跨工作区、文档和只读工作流、撤销授权、管理面板、编辑保存、会话、接力。显示器休眠时 WKWebView 会报告隐藏，经典跟随测试首次按设计停止轮询，测试中模拟可见后，Codex 与 DSH 夹具验证通过。其余平台仅做模拟布局与定向交叉编译。
- 仅提交本次桌面程序可构建基线、共享源码和任务规范。正式发布、与该程序无关的 Tauri 打包改动、桌面悬停组件均不在范围内。
