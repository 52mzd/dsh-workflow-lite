# 父任务复审记录

## Findings

### F1 · minor · .specrune/tasks/12-26-app-host-follow/verification.md:26

Evidence: 父任务的总验收摘要先写打开「自动跟随」，随后才写激活任务和继续一轮。首次使用且项目没有活动会话时，`desktop/src/workflow/studio/Tasks.tsx:185,259–269` 因 `fresh && autoTask(tasks)` 不成立而不显示按钮。联调子任务 F4、`desktop/README.md:88` 和 `native/README.md:154` 已核实可用顺序。

- R1 open: 建议按实际入口调整父任务摘要。先在 Pi 或 OpenCode 主会话激活任务并继续一轮，待「SpecRune 任务」显示有效活动后再点「自动跟随」。此项仅涉及验收文字。

## Rounds

### Round 1 — 2026-12-27

Diff: 以四阶段冻结清单及实际工作树为准。联调第 4 轮补丁 `627b19386c05e71e997e6c19ff56a79eec75a5aa54cebb3b06856cb61bdd7443` 反向应用预检通过。未将工作树里其他并行改动归入本任务。
Reviewer: specrune-check (parent_check_one)
Candidate: red
New: F1
Verified: none
Reopened: none

Checks:

1. 三个子任务均为 `completed`，依赖顺序及第 3、20、4 轮末次复审记录相符。`status-4.log` 无待办、阻塞或告警。联调 `receipt-both-1`、`goal-pi-3`、`goal-opencode-2`、`crash-*` 记录真实 Pi 1.6.0 和 OpenCode 2.6.7 加载、激活、停止和重连。Pi 实等 90 秒过期，OpenCode 异常退出后 2.578 秒收到停止通知。
2. `linked-both-1`、`planning-*-2`、`peer-*`、`removed-*` 覆盖同仓交错、同名工作树、目录重建和同伴退出。核对 `runtime.ts:352–365` 与 `goTasks.ts:21–37` 的代次匹配、原生第 20 轮 30 项对照及两端选图回放。两端各 1 个活动会话，实例 `510d42068f64`、`8f026dc7fcbd` 均首审未过、回修、二审通过，重读保持原实例。双端共用任务时撤回失效贡献并保留有效同伴和手选。
3. 核对 `receipts/state.go:228–282`、`follow/receipt_feed.go:143–179`、`workspaces.ts:128–174`、`runtime.ts:294–300` 及两仓桥契约。规划、预览、指南、请求和失败工具没有生成成功步骤。四端只读回放记录 10,392 个请求、零控制事件。经典、星环、浮窗实测读数与脱敏回放分开核对，覆盖贡献方退出和撤权。手动接力另行核验。
4. macOS arm64 联调使用打包资源、真实客户端和本机脚本模型。1.2 秒周期下 Pi、OpenCode 首次定位为 960、1799 毫秒，完成撤下为 511、1021 毫秒。Codex、DSH 合成对照均读到 2.3 后停止。独立 DSH 记录覆盖三版真实客户端、原面板及其他来源保护。原 12 份锁保留，本地回执版锁定 `.16` 的 8 份归档，`.17` 仅对照读取，旧版无回执时静态浏览。后续三份打包记录的 Node 和工作流服务摘要一致，6 份面板脚本与工作树匹配。

静态检查 `tests/runs/12-26-app-host-follow-r4/`。父目录 `SHA256SUMS` 摘要 `1115b5aa9f1e1fc65cc1a1148cfba5ef38b390aedb60b7bd9f2509a98f107228`，20 项匹配。四阶段 49、13、128、72 个路径去重得 232 项，与 `verified-tree-4.sha256` 逐一匹配，清单摘要 `1b906f017d76d114510d088b3894e76744fb4b670405d05eadcdb4f3d4f8962d`。另查 19 份子任务清单、1,432 条记录，含重复材料。联调末轮记录桌面 130 项、webstudio 18 项、ring 21 项通过。

按本轮范围仅核对源码、补丁、规格、已有记录与摘要。未运行测试、构建、客户端、窗口或项目脚本，未复建缓存。原窗口组有告警，额外跟随检查中止。上述计时仅为监控服务单次采样。除 F1 外未发现新的跨环节问题。

Promote: 无新增。现有 `req:backend/desktop-sessions#readonly-receipts`、`#receipt-source`、`req:backend/index#desktop-host-source` 和 `req:frontend/index#studio-mode-parity` 已覆盖相关约束。

Verdict: red

确认四项验收的产品依据齐备。仅修正 F1 的摘要步骤顺序，不调整产品逻辑或既有使用说明。新一轮聚焦说明与实际入口是否一致。

### Fix F1 · R1 · 2026-12-27

- Fix1 fixed: F1 已修正 `verification.md:26` 第一句的操作顺序。先在 Pi 或 OpenCode 主会话激活任务并继续一轮，确认该任务标有「当前会话」且回执显示「收到活动」后，再点击「自动跟随」。已静态核对 `desktop/README.md:88`、`native/README.md:154` 和 `desktop/src/workflow/studio/Tasks.tsx:94–100,185,259–269`。仅修正文案，未改产品逻辑。

### Round 2 — 2026-12-27

Checks:

- F1 · R2 verified: `verification.md:26` 已改为主会话激活并再对话一轮，待「当前会话」和「收到活动」出现后点击「自动跟随」。与 `desktop/README.md:88`、`native/README.md:154` 及 `desktop/src/workflow/studio/Tasks.tsx:94–100,185,259–269` 一致。列表未刷新或无可选会话时按钮不显示。
- 三个子任务均完成且末轮复审通过。逐项对照父任务四项验收与子任务记录，原有安装、活动与停止、交错与换代、二审与固定、三视图只读、延迟与降级及 Codex、DSH 对照依据仍有效。联调第 4 轮差异反向应用预检通过，`verified-tree-4.sha256` 摘要与首轮相同，232 项均匹配。
- `verification.md:52–54` 的复建记录与缓存一致。父任务 20 份材料及复建 5 份材料摘要均匹配。12 份原包和 8 份本地包的 SHA-256 与记录、SHA-512 与包锁一致，打包清单的 10 份归档及版本标记均匹配。本轮仅静态核对，未启动程序窗口或重跑测试、构建。原窗口组告警和中止记录保留。

New: none
Verified: F1
Reopened: none
Promote: 无新增。操作顺序与本机复建记录未引入新契约。
Candidate: green

Verdict: green

主会话确认父任务四项验收均有依据，首次使用说明与实际入口一致。三个子任务均已完成，没有未处理的发现。四阶段共 232 个交付路径、原有 12 份包和新增 8 份离线包均已复验。真实客户端、脚本模型及未重跑的窗口检查按验收记录分别列示。保留本地工作树及父子任务关系。

复盘中耗时最多的是两端同时更新同一任务时，如何在一端退出、重连或切换项目后准确保留另一端的进度。前期逐次修复单个显示问题，反复启动窗口，增加了复审轮次并干扰用户工作。后续把退出顺序、迟到响应和手选固定放入无窗口回放，使同一批场景能够在三个入口逐项对照。
