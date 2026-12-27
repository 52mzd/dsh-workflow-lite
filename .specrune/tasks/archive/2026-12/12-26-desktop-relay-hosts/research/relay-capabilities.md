---
status: VERIFIED
sources:
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 3-15
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 53-57
  - path: .specrune/spec/frontend/index.md
    lines: 105-109
  - path: .specrune/spec/backend/index.md
    lines: 84-90
  - path: desktop/workflow-host/workspaces.ts
    lines: 8-32
  - path: desktop/workflow-host/workspaces.ts
    lines: 105-146
  - path: native/internal/follow/catalog.go
    lines: 293-323
  - path: native/internal/follow/binding.go
    lines: 14-91
  - path: native/internal/evidence/binding.go
    lines: 23-91
  - path: native/internal/webstudio/binding.go
    lines: 145-243
  - path: native/internal/webstudio/binding_cli.go
    lines: 21-79
  - path: native/internal/webstudio/plans.go
    lines: 63-114
  - path: native/internal/webstudio/plans.go
    lines: 116-299
  - path: native/internal/webstudio/execution.go
    lines: 37-120
  - path: native/internal/webstudio/execution.go
    lines: 155-304
  - path: native/internal/webstudio/history.go
    lines: 45-51
  - path: native/internal/webstudio/managed.go
    lines: 57-99
  - path: native/internal/webstudio/management.go
    lines: 76-130
  - path: native/internal/webstudio/launch.go
    lines: 57-61
  - path: native/internal/webstudio/clients.go
    lines: 26-65
  - path: native/internal/webstudio/execution_test.go
    lines: 360-383
  - path: native/internal/runner/relay.go
    lines: 91-117
  - path: native/internal/runner/relay.go
    lines: 234-359
  - path: native/internal/runner/management.go
    lines: 21-35
  - path: native/internal/runner/interactive.go
    lines: 23-71
  - path: native/internal/runner/discovery.go
    lines: 82-102
  - path: native/internal/runner/discovery_unix.go
    lines: 27-48
  - path: native/internal/runner/discovery_windows.go
    lines: 25-47
  - path: native/internal/runner/installed_windows.go
    lines: 13-25
  - path: native/internal/runner/cli.go
    lines: 37-94
  - path: desktop/src/model.ts
    lines: 12-22
  - path: desktop/src/model.ts
    lines: 97-106
  - path: desktop/src/model.ts
    lines: 188-198
  - path: desktop/src/sessions.ts
    lines: 15-43
  - path: desktop/src/workflow/StudioHost.ts
    lines: 54-75
  - path: desktop/src/workflow/studio/Clients.tsx
    lines: 108-187
  - path: desktop/src/workflow/studio/RelaySteps.tsx
    lines: 233-242
  - path: desktop/src/workflow/studio/relayPlans.ts
    lines: 73-82
  - path: desktop/src/workflow/studio/WorkbenchHome.tsx
    lines: 114-127
  - path: desktop/src/workflow/studio/Sessions.tsx
    lines: 33-108
  - path: desktop/src/workflow/studio/Sessions.tsx
    lines: 324-357
  - path: desktop/src/workflow/studio/ManagedDialog.tsx
    lines: 139-160
  - path: desktop/src/workflow/studio/ManagedPlan.ts
    lines: 22-54
  - path: desktop/src/workflow/studio/ProjectHostModel.ts
    lines: 15-18
  - path: desktop/src/workflow/studio/ProjectHosts.tsx
    lines: 54-55
  - path: desktop/src/workflow/studio/ProjectSetup.tsx
    lines: 26-38
  - path: desktop/src/workflow/studio/ClientMark.tsx
    lines: 6-10
  - path: desktop/src/panel/Hosting.tsx
    lines: 9-15
  - path: desktop/src/panel/bridge.ts
    lines: 1-5
  - path: native/internal/hostkit/packages.json
    lines: 17-22
  - path: native/internal/hostkit/kit.go
    lines: 101-106
  - path: native/internal/panel/routing.go
    lines: 70-72
  - path: native/internal/panel/hosts.go
    lines: 24-32
  - path: desktop/scripts/go-hosts.mjs
    lines: 18-40
  - path: desktop/scripts/build-go-studio.mjs
    lines: 95-115
  - path: desktop/scripts/package-go-studio.mjs
    lines: 47-58
  - path: desktop/src-tauri/src/panel.rs
    lines: 143-145
  - path: desktop/panel/host.mjs
    lines: 188-201
  - path: desktop/panel/host.mjs
    lines: 341-356
  - path: desktop/panel/host.mjs
    lines: 421-489
  - path: desktop/panel/subprocess.mjs
    lines: 117-148
  - path: desktop/panel/host-ownership.mjs
    lines: 129-241
  - path: desktop/panel/installer.mjs
    lines: 53-68
  - path: desktop/panel-adapter.ts
    lines: 5-45
  - path: desktop/panel/vendor/panel/lib/index.js
    lines: 85-124
  - path: desktop/panel/vendor/panel/lib/client.js
    lines: 51-68
  - path: desktop/scripts/specrune.mjs
    lines: 137-143
revision: 2ce46cd62fc500eb5f27672bf4295d8ab0087eb6
---

# 桌面宿主能力与已有会话的接入位置

调研基于上述版次及 12 月 26 日未提交的桌面工作树。用户后续明确要求 OpenCode 和 Pi 的已有会话接管，本报告按这一补充记录。以下是源代码基线和实施建议，不是产品验收结果。

## 可核实的现状

- 客户端安装、对话观察、接力执行和续接是四条路径。当前工作流服务已将 ObservedHost 扩展至 Pi、OpenCode，target 仍拒绝单纯观测到的 ID。原生 follow/catalog.go:296 目前只认两端，follow/binding.go:43-49 对控制键只允许两端，而且会无条件删除 session- 前缀。只改列表不足以连通流程图，也不能证明当前有权写入该会话。
- studio_bound_sessions 从 ws.boundSessions 调用 follow.BindingCandidates，检查活跃任务、唯一代次、当前绑定、时间、原会话元数据和工作区。evidence/binding.go:30-36 遇到新端一律返回 UnknownSession，子目录即便可跟随也不可直接恢复。studio_sessions 从本机报告读取，按工作区身份与阶段检查续接资格，失效时清空该行会话号且保留原序号。前端 Sessions.tsx:55-91 用宿主＋会话号去重，同时核对任务和代次。
- studio_continue 只追加一轮，会在原生弹窗确认。plans.go:222-227 对外部目标重新核实完整候选，对本地报告只再验证绑定。因此同一目标同时出现在两张表时，不能只加强外部入口。plans.go:231-299 在 Prepare、Bind 再次核实，首次绑定由 binding_cli.go:57-79 的公开 CLI 完成，拒绝覆盖已有绑定。runner/relay.go:234-255 普通接力是每阶段独立会话、逐步确认或自动交接，传递前一步末 16000 字节。自动托管另有三角色规则，沿用同一个 validStage 和 verifyExternal。
- UI 的两端假设散落在 RelaySteps 选项、relayPlans 反序列化、Clients 默认执行与 SDK 表单、WorkbenchHome 标题和 Sessions 筛选。Sessions 把所有非 DSH 都计为 Codex。ManagedDialog 直接读取相同候选集。StudioHost 的画布选择器以会话号单独索引，Sessions 页面才以宿主＋会话号索引。若把新端全部放入工作流默认执行，可能与原有会话短标识相撞。
- macOS、Windows 的 desktopClients 及 Windows 注册安装枚举都把非 DSH 路径当作 Codex 候选。runner/cli.go:53 头部执行命令也把非 DSH 当作 Codex。仅放开 ResolveForWorkspace 会导致缺少 Pi 或 OpenCode 时误启动 Codex。
- 桌面面板含受锁文件校验的上游快照。Vite 使用 desktop/panel-adapter.ts 处理 client.js，私有 stdio 侧通过 host.mjs 导入 index.js。两者都有 Claude Code 清单。Go Studio 分平台打包时另调用 go-hosts.mjs 复制宿主归档。去掉 UI 入口仍可能留下无内置包的旧查询分支或离线资源。

## 建议的能力边界与实现顺序

1. 统一四端名称、协议、可执行路径、模型配置、图标与错误展示。普通接力与用户确认的单轮续接支持四端。默认工作流执行、自动多轮托管独立设能力判断，未明确扩充时保留原两端。Go 的 executionPlan.validate、validateManagement、launch.go 及 UI 的 ManagedPlan、StudioHost 必须分别守门。只读跟随可继续独立开发，不直接把外部观察行提升为受控目标。
2. 新增受信任原生会话解析，复用 studio_bound_sessions 和 studio_sessions。通过客户端本地可信元数据源核对宿主、完整原生 ID 和真实 cwd，拒绝跨工作树、同名重建、目录链接、含糊别名、活动中或状态无法核实等情况。向网页只返回原有 boundSession 字段或安全的不可用理由，不能收网页提供的会话文件路径。发现临时项目不能授予写权限。需特别区分只读会话键与原生可恢复 ID，严禁把经截断、替换或哈希的观察标识当原始恢复参数。已有会话按客户端宿主和原生 ID 匹配已授权项目与当前任务，绑定过期不自动改绑。
3. 针对 OpenCode 和 Pi，在 plans.go:108-114 的本机历史检查及 verifySession:222-227 的两条续接分支共享独立的原会话验证。列表结果只作候选，确认后锁定工作区，在 load、Prepare、客户端确实打开所选会话之后的 Bind、发出 prompt 前重新核验。优先通过客户端明确的恢复协议，禁止自动选择最近、缺失后新建、分叉、失败重发或打断未确认归属的会话。协议和验收细节见同任务 relay-cli 调研。若无法取得可靠空闲依据，明确提示关闭原会话后重试，并如实说明保障边界。
4. 保留每阶段独立的新接力语义和审批。扩展可信二进制发现及交互适配器，不放开旧的头部执行器和共享控制接口。扩展 clientInfo、clientName、history、每步引擎及实际阶段记录。审查 managed.go:57-99 中以 SessionKey 建立受管时间窗的逻辑，防止只扩了控制键后，屏蔽仍有价值的外部回执。工作流图只接受同工作区、任务代次、会话和运行的可信执行回执。
5. 经典和星环使用同一工作区组件，接力选择、保存重载、运行记录、四端筛选、接管提示和状态一致。保持通用 Host 与可接力类型的边界，处理 model.ts:196 中按 host 读取配置时新端缺键的情况。工具栏、画布继续使用自己的受控类型，先按能力过滤再按 ID 去重。
6. 移除 Claude 的 ProjectHostModel、ProjectHosts、ProjectSetup、ClientMark、旧 panel/bridge 与 Hosting 入口，以及 NSGo、Tauri、Node 路由、子进程包名、旧专属所有权逻辑和归档清单。保留共享技能与 Codex 卸载保护。通过面板适配层过滤已锁定的上游 UI 和服务端旧查询，不动上游文件或手工改摘要。验证无 kit 的旧查询不会执行该安装器，显式 GET、POST、skills 请求都被拒绝。重建两种平台的资源并核对实际分发包。
7. 负例覆盖旧计划、客户端缺失或无法确认身份、原会话 ID 同名但宿主不同、工作区切换、任务改绑、活动中、回复错误会话号、审批后撤权、确认后中断以及重启后只读回看。统计回环模型收到的请求数，确认拒绝时发送为零，合法接管是同一原会话仅追加一轮。Windows 单列编译和真实运行结果。
