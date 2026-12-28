# Review ledger

## Findings

None.

## Rounds

### Round 1 — 2026-12-28
Diff: staged tree `6e3e7f41d44f247e8738c7cccc9404f9722ba13b` vs HEAD `ea846b7c9742`
Reviewer: specrune-check
Candidate: green
New: none
Verified: none

Evidence:
- 调查基线 `2f712d812435` 和 HEAD 的 Git 文件树均为 `e3f81683c801`。暂存改动通过 `git diff --cached --check`，活动源码、锁文件、文档及构建入口未发现对 Tauri、Cargo、Rust 或旧版 desktop/nsgo 的依赖。核验了 desktop 的 npm 脚本、依赖与锁文件的一致性。独立运行面板和 Codex 校验，分别通过 4 和 25 个文件的摘要检查。
- `native/internal/web/assets.go` 和 `web_actions.go` 原样迁入，客户端夹具只有注释变化。`desktop/src/shell.ts:20,77` 与 `native/internal/webstudio/window.go:132-165,243` 保留主窗口来源和状态读取边界。核对 `desktop/src/workflow/studio/Decisions.tsx:17` 与 `native/internal/webstudio/execution.go:52` 的项目、运行、问题和答复字段，以及 `desktop/src/panel/DshPluginModel.ts:114` 的安装来源、版本和配置校验。工作区锁逻辑和历史目录未变。
- 核对两份干净快照的所有新增、修改和迁入文件与暂存版本一致。复查安装、构建、类型检查和测试日志，插件 1389 项通过，桌面 599 项通过、8 项跳过，另有新增服务校验用例通过。Go 12 个包的顶层测试 581 项通过、13 项跳过。根目录 lint 的 5 条警告位于本轮未改动的文件。
- `.github/workflows/desktop.yml:42-54` 与 `desktop/package.json:9-14` 均走原生工作台构建。检查 macOS arm64、Windows x64、Linux x64 压缩包目录，均有主程序、Node、独立工作台和监控页面、工作流及面板服务、宿主资源，无旧宿主或退役面板客户端。核对 4 份说明中的 49 个本地链接，含 10 个章节锚点。
- 本轮采用离线、无窗口检查，未启动应用或真实客户端，未改动本机配置、会话、历史档案及旧发布物。未运行远程 CI 或图形界面验收。
- 补充核对 `make-check.log`，最新全量桌面套件已包含新增用例，67 个测试文件中合计 600 项通过、8 项跳过。

主会话核验已暂存的 80 个新增、修改和移动后文件与验证副本逐字节相同，另有 100 个文件删除。补测结果见 [verification.md](verification.md)。此次为旧实现退役，没有引入新的工作流协议或需提升到项目规范的规则。

Verdict: green
