# 验证记录 · 发现活跃会话并核对任务绑定与执行回执

| 证据项 | 内容 |
| --- | --- |
| 状态 | VERIFIED · 仅覆盖下述基线事实和隔离试验 |
| 基线 | dsh-workflow-lite `2ce46cd62f` 的本地工作树，含当时尚未提交的改动 |
| 时间 | 2026-12-26 |
| 来源 | 下列源码入口和上次调研的隔离实验 |

## 源码入口

- `native/internal/evidence/activity.go:65` 和 `native/internal/evidence/reader.go:81` 目前只认识 DSH、Codex。
- `native/internal/follow/catalog.go:296` 与 `native/internal/webstudio/launcher_activity.go:86` 会过滤另两个宿主。`native/internal/follow/binding.go:43` 的 SessionKey 同时用于控制。

## 已观察到的行为

对真实 SpecRune CLI 生成的两个测试指针，当前 LiveBindings 同查返回 0。仅在临时 Go overlay 放行宿主过滤后，同查为 2，逐一查询均为 1，错误身份为 0。此处显式传入了活跃会话 ID，尚未证明自动发现。CLI 0.18.0 查询不存在的 9.9 仍可返回退出码 0。

## 证据边界

实验用临时项目和合成数据。进度回放、真实 CLI 测试和真实宿主加载分别记录。此处没有对计划中的功能作验收结论。
