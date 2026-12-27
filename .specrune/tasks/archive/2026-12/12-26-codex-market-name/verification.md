# Codex 市场显示名验收

在桌面分支 `2c0727d` 上验证。此版本的插件包含三个会话 Hook，测试沿用该分支的安装流程。

- 先加入回归断言，不改生成器。模拟 CLI 与真实 CLI 两个用例均读到 `Workflow Lite`，未达到 `SpecRune` 的预期。
- 修正显示名后，启用 `WF_CODEX` 和 `WF_SPECRUNE` 运行 `node --test desktop/panel/*.test.mjs`，30 项通过，无跳过。覆盖新装、重建旧版受管清单、同版更新、重复安装及配置保留。
- 用隔离的用户目录先执行基线生成器，再执行两次修正后的生成器。真实 Codex 的 `plugin/list` 依次返回 `Workflow Lite`、`SpecRune`、`SpecRune`。每次均保持安装且启用。`plugin/read` 均报告原市场 ID 和三个会话 Hook，配置与缓存里的 Hook 文件逐字节不变。
- 在 `desktop/` 运行主机打包、主机和前端 TypeScript 检查、Prettier 及 `npm test`。43 个测试文件共 321 项通过。面板用例也由完整套件运行，两组结果不相加。
