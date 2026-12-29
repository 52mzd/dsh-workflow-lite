# 精简桌面监控外观

## Goal

桌面监控只提供「specrune」和「Specrune Ring」，删除「弧光 · 星环」入口及专属行为。

## Confirmed Facts

- native/internal/launcher/arc_float.go:20–24 列出三款外观，view.go:463–466 另有顶栏名称。
- native/internal/launcher/model.go:43–100 以空值保存原版，arc-desktop 表示全桌面，目前在无法全桌面时退回弧光。
- native/internal/webstudio/launcher.go:53–82 单独解析外观和固定偏好，将旧 arc 迁移为 arc-ring。

## Requirements

设置和监控中使用指定大小写，默认继续使用原版。保留两款外观各自的月相、图钉与窗口交互。全桌面不可用时临时使用 specrune，保留全桌面偏好，恢复可用时仍能打开。保留其他设置和项目数据。

## 验收标准

- [x] 设置的可见文字和辅助名称只提供 specrune 与 Specrune Ring，无弧光选项或专属设置。
- [x] 旧 arc 和 arc-ring 随默认外观使用 specrune，arc-desktop 恢复为 Specrune Ring，未配置或无效值仍使用 specrune，不能通过旧命令重新选中弧光。
- [x] 全桌面不可用时可使用 specrune，原偏好不丢，恢复支持后 Specrune Ring 可正常使用。
- [x] 两款保留外观的悬停、固定和收起可用，测试与使用说明同步。

## 交付物

- 桌面监控实现与回归测试。
- 使用说明及项目约定。

## Out of Scope

不更改工作台模式、产品名、权限、工作区数据、会话或渲染风格，不替换安装版。无需新存储、审计或网络请求。

## Open Questions

无。用户已确认旧弧光切到 specrune，保留浮窗体验。
