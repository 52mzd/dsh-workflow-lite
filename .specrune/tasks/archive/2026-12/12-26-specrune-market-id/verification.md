# Codex 市场标识验收

## 真实安装

在 macOS 用隔离的 CODEX_HOME 和 Codex CLI 0.180.0-alpha.5.1，从桌面基线 2c0727d 安装旧插件。再执行新安装器两次并卸载。通过 Codex app-server 的 plugin/list 与 plugin/read 核对。

| 阶段 | 市场 ID | 显示名 | 插件 | 会话 Hook |
| --- | --- | --- | --- | --- |
| 原安装 | workflow-lite-local | Workflow Lite | 已启用 | 3 |
| 同版迁移 | specrune | SpecRune | 已启用 | 3 |
| 再次安装 | specrune | SpecRune | 已启用 | 3 |

迁移后的 Hook 文件与原件一致。重复安装后配置逐字节不变。卸载后无在用注册。此分支只有三个会话 Hook，未引入其他分支的 Goal 功能。

## 回归与边界

- 启用 WF_CODEX 和 WF_SPECRUNE 运行 Node 面板测试，39 项通过，无跳过。桌面全量 Vitest 共 43 个文件、330 项通过，两套统计有重叠。
- 通过桌面主机打包、主机和前端 TypeScript 检查、四个 JS 模块 Prettier 检查、Go internal/panel 测试及 git diff --check。
- 覆盖迁移中注册失败回退、丢失归属、编辑缓存、重复安装和直接卸载。同名 MCP 服务和已禁用的其他来源可保留。外部市场、已启用的其他同名插件及含自定义键的旧注册会在变更前停止。
- 首轮评审的失败用例及修复证据见 review.md。前一提交 170e1a5 处理 Windows 临时目录路径，远端 Windows、Linux 通过。macOS 当次因 GitHub 未分配到运行器取消。最终提交的远端状态以 PR 检查为准。
