# Codex 使用 SpecRune 市场标识并迁移旧安装

## Goal

让 Codex 插件详情和桌面安装提示都显示 SpecRune，来源标识也与产品名一致。此项取代前一任务中保留旧标识的决定。

## Confirmed Facts

Codex 的插件详情使用市场的 name。只改 interface.displayName 仍会暴露组件的旧 ID。插件注册、缓存和 Hook 信任都与 ID 关联。上游 CLI 的独立安装器使用另一处目录和 specrune-local 标识。

## Requirements

用 Codex CLI 完成登记变更。沿用文件归属校验和失败回退，保留用户的其他设置。只处理桌面安装器拥有的安装。提示用户检查 Hook 信任。

## Acceptance Criteria

- [x] 新装和重复安装使用市场 specrune、显示名 SpecRune，桌面提示和路径不再采用旧组件名称。
- [x] 安装或修复可同版本迁移受管旧市场，只有一个插件生效，Hook 内容不变，不代用户授权。
- [x] 保护外部注册及用户修改，验证失败回退和卸载，覆盖真实 Codex CLI 和桌面回归。
- [x] 独立评审、测试证据和任务归档随原 PR 提交。

## Out of Scope

不改 CLI、其他宿主、桌面应用的包标识或组件名称，不合并 PR 或发布安装包。

## Open Questions

无。
