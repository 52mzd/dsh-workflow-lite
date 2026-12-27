# 验证记录 · DSH 新装只启用 SpecRune 宿主桥和三个子代理工具

| 证据项 | 内容 |
| --- | --- |
| 状态 | VERIFIED · 仅覆盖下述基线事实和隔离试验 |
| 基线 | dsh-workflow-lite `2ce46cd62f` 的本地工作树，含当时尚未提交的改动 |
| 时间 | 2026-12-26 |
| 来源 | 下列源码入口和上次调研的隔离实验 |

## 源码入口

- `native/internal/webstudio/dsh_plugin_change.go:107` 仍会追加 `link:./panel`，`native/internal/webstudio/dsh_plugin_change.go:191` 的验收要求配套面板。
- `desktop/scripts/go-hosts.mjs:18` 与 `native/internal/hostkit/packages.json:2` 同时决定离线包和校验摘要。当前桌面资源锁定 0.18.0。
- `src/index.ts:290` 的旧订阅与 `native/internal/follow/upstream.go:271` 的独立观察路径分开。

## 已观察到的行为

上游默认注册已去掉面板，但当前 App 的 0.18.0 内置 DSH 归档仍含面板。用真实工作流服务、临时任务指针和合成 DSH 回执，在没有 Cordis 服务与历史投影的情况下，同一实例从 2.1 运行中更新为 2.1 已完成、2.2 运行中。此实验没有验证未来新版包的实际安装。

## 证据边界

实验用临时项目和合成数据。进度回放、真实 CLI 测试和真实宿主加载分别记录。此处没有对计划中的功能作验收结论。
