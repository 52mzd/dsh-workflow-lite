# Review ledger

## Findings

### F1 · major · native/internal/launcher/graph.go:147
Evidence: 现有 TestArcDesktopLiveSelection 在 arc_desktop_test.go:123–137 构造当前步骤 running、项目 waiting 的待审批场景。webstudio/launcher.go:248 也会单独更新项目状态。1440 × 900 下星环显示状态，stellar_scene_orbit.go:51–60 将此步骤投影为「等待中」，右侧流程卡片仅处理暂停，仍显示「运行中」。活动步骤状态为空时，星环按 liveStep 显示「运行中」，右侧却显示「待执行」。与同一真实步骤的状态一致性要求冲突。
- R1 open: 统一两处对当前步骤的显示状态计算，不覆盖已完成等终态。用同一待审批任务断言星环与流程画布的状态文本，并覆盖空状态和暂停。
- Fix1 fixed: 星环与流程卡共享 displayStep，在当前执行步骤上叠加暂停、等待和运行状态。终态与原始步骤数据不变，连线仍使用原有 liveStep。待独立复核。
  Proof: 修复前运行 TestDesktopStepStatusMatchesAcrossCanvases，native/internal/launcher/arc_desktop_test.go:57 在 approval 断言得到「运行中」而应为「等待中」，implicit-active 得到「待执行」而应为「运行中」，空状态等待及暂停的两个画布也均未通过。native/internal/launcher/graph.go:95、164 及 stellar_scene_orbit.go:51 共享显示逻辑后，七个子用例、完整 launcher 测试及 go vet 均通过。
- R2 verified: 已核对 Fix1 的红测证据和实际调用点。星环在克隆后的步骤列表上应用 displayStep，右侧画布在节点副本上使用同一函数。TestDesktopStepStatusMatchesAcrossCanvases 七个子例均通过，等待、暂停、隐式运行和终态文本相符，原始数据未改。

## Rounds

### Round 1 — 2026-12-22
Diff: working tree vs HEAD，native/internal/launcher、native/internal/webstudio/launcher*.go、native/README.md 的监控段落与 .specrune/spec/frontend/index.md。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none
Notes: go vet ./internal/launcher ./internal/webstudio、带 upstream 的桌面监控与宿主对话定向测试、git diff --check 均通过。已有测试核对待审批操作和动效，但未核对两个可视区域显示的状态文字。检查覆盖旧偏好兼容、临时项目授权、会话失效、缩放与旋转、透明输入范围、回退和收起锚点。未修改产品代码。
Verdict: red

### Round 2 — 2026-12-22
Diff: working tree vs HEAD，native/internal/launcher（含新增文件）、native/internal/webstudio/launcher*.go、native/README.md 监控段落及 .specrune/spec/frontend/index.md。
Reviewer: specrune-check，独立复核
Candidate: green
New: none
Verified: F1
Notes: 完整 launcher 测试、带 upstream 的 TestLauncher 系列、go vet、gofmt 与限定范围 git diff --check 均通过。1120 × 640 下的 12 条访问记录默认定位最新一次，滚动后可打开首次访问，两次按钮目标分别为 11 和 0。复核旧偏好、暂时降级、相机和暂停状态、临时项目权限、会话失效清理与透明区域命中。仅更新审查记录。
Verdict: green

## 实机验收
macOS 透明监控窗口实测 3440 × 1304 点，原生独立测试窗口验证 1120 × 640 和 1440 × 900 布局。可切换三套外观，收起保持浮窗位置，旋转后点击环上标签进入对应对话。临时目录分别启动真实 Codex CLI 和 DSH，观察两个客户端从 2.1 到 2.2 的步骤、访问时间与连线，四次访问均有可归属的消息，结束后撤出。实际 App 中点击 DSH 流程卡并读到对应消息，当前 Codex 项目的重复步骤可按轮次查看。之后统一了等待与暂停的显示状态，并让全桌面轨迹可滚动。最后一版完成启动器竞态检测、Go 全量 upstream 测试和 vet、桌面集成测试与本机点击回归。Windows、Linux 未实机验证。
