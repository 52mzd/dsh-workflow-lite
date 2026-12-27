# Review ledger

## Findings

### F1 · major · native/internal/launcher/view_footer.go
- R1 open：已登记项目在星环预览也被导向临时项目分支，缺失打开完整工作流入口。新增 TestRingGraphAndVisitButtons，修复前明确失败，按钮派发 list 而非 open /project。
- R1 fix：已登记项目在预览提供「完整工作流」，临时项目保留原有只读限制。修复后测试通过并在真实窗口看到正确入口。

### F2 · blocker · native/internal/launcher/ring_hover.go
- R1 open：NSGo WindowPointerPainted 会按事件处理器判断命中，透明根容器监听进出导致整片桌面被遮挡。TestRingHoverPreviewAndPin 在透明间隙悬停，使用旧根监听器的隔离 overlay 失败，得到 list 而非 compact。
- R1 fix：仅在玻璃标题、面板和圆按钮监听，跨间隙共享退出延时。修复后自动化测试通过。在 macOS 窗口中实测 368×80 悬停展开至 460×500，离开收起，再次移入并点击固定，离开后保持展开。

## 实测
- 首次接入发现对话标题同时提供两种文本来源可致崩溃，修正后验证真实 Codex 与 DSH 两个会话并发跑通。
- 复测使用独立的两个临时 SpecRune 项目和真实本机客户端。NSGo 自动化控件依次打开流程图、星环和对应步骤，检查两个宿主都出现 2.1 实现至 2.2 审查、两步一条边，步骤实际时间与对话一致，各步可见消息更新，结束后项目移除。
- 本次会话在打包后的正式应用中自动显示。点击进度盘、审查及流程图，在 macOS 上确认了实际图、对话和权限入口。

## Round 2
- F1 Proof: native/internal/launcher/view_footer.go:98。修前 TestRingGraphAndVisitButtons 派发 list，期望 open /project。修正后普通项目恢复完整图入口，临时项目保留只读预览。
- F2 Proof: native/internal/launcher/ring_hover.go:33。覆盖旧根监听后 native/internal/launcher/ring_interaction_test.go:34 得到 list，期望 compact。修正后同一测试保持收起。

Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2

## 主会话验收
Verdict: green

- 宿主 117 项通过，桌面前端 319 项通过、1 项跳过。宿主类型检查、Go 全量 upstream 测试及 vet 通过。已跑原生交互、星环和会话定向竞态检查及 macOS 集成测试。
- macOS arm64 应用通过签名验证，真实窗口切换原版、弧光浮窗、弧光全桌面和弧光星环，重启后恢复第四套外观。实测悬停、固定、拖动后恢复位置、打开当前任务的星环、对话与流程图。其他平台未上机。
- 对话展示限最近 32 条，每条最大 4096 字节。步骤预览沿用 14 步的窗口。真实客户端在隔离临时目录验证，正式项目未写入演示记录。
