# Codex 本地插件市场使用 SpecRune 显示名

## Goal

让用户在 Codex 插件列表中看到 SpecRune。保留现有安装和 Hook 的身份。

## Confirmed Facts

- 桌面分支 `2c0727d` 的 `desktop/panel/codex-plugin.mjs` 在生成市场清单时将 `interface.displayName` 设为 `Workflow Lite`。同文件的插件描述已经使用 SpecRune。
- Codex 用内部标识 `specrune@workflow-lite-local` 注册插件。市场清单的内容摘要也在安装记录中。

## Requirements

只修改市场展示名称，并验证安装器会更新它管理的旧清单。保留市场标识、注册目录、插件 ID 和 Hook 内容。

## Acceptance Criteria

- [x] 新安装的市场名称为 SpecRune，内部标识不变。
- [x] 只有显示名称不同的受管旧安装可以原版本更新，再次安装不会更改配置。
- [x] 运行桌面宿主测试，并用隔离目录与真实 Codex CLI 验证结果。评审和归档随同一 PR 提交。

## Out of Scope

不升级宿主版本、不发布桌面包、不迁移用户配置，不引入桌面分支以外的功能。

## Open Questions

无。
