# 发现活跃会话并核对任务绑定与执行回执 · 执行清单

## 开始前

- [x] 阅读本目录的 PRD、设计与 `research/observations.md`。本机桌面工作树已有在途改动，先核对相关模块和既有任务，使用含 NSGo Studio 的实际源码。
- [x] 核对依赖与用户授权。所有写入式试验使用独立临时仓库、配置和宿主目录，不改真实用户安装。

## 实施顺序

- [x] 先用两份真实 CLI 生成的临时指针覆盖 `LiveBindings` 的有、无、错配场景，整理核心样例和失败回执。
- [x] 检查 `evidence/activity.go`、`reader.go`、`follow/catalog.go`、`binding.go`、`follow/upstream.go`，加入独立的只读身份核验。
- [x] 接入 `webstudio/launcher_activity.go`，验证登记范围、临时预览、跨工作树隔离以及释放旧订阅。
- [x] 用有效、过期、缺失、重复和损坏事件驱动现有工作流服务，核对图实例和受管列表。

## 第九轮后的方案调整

- [x] 按用户确认的[回执优先方案](research/receipt-priority.md)移除自动观察对旧版命令的推断，分离显式接力和已授权的静态展示。
- [x] 对照第九轮 F16 与新 CLI，用两端验证同一工作树内的切换、链接失效、无回执降级和有效步骤不串线。

## 验证

从仓库根执行，按顺序处理失败。测试中的跳过项单独记录。

```sh
(cd desktop && npm run build:host)
(cd native && go test -count=1 -tags=upstream ./internal/evidence ./internal/follow ./internal/upstream ./internal/webstudio ./internal/ring)
```

额外记录两个同时活跃会话各自的来源和任务代次。对未知版本、权限拒绝和无效阶段给出可复现反例。

## 收尾与风险

- [x] 对照 PRD 逐项记录通过证据和未覆盖项。失败时按设计中的回退条件停止，保留本轮以外的改动。
- [x] 依照仓库工作流执行 `specrune-review`，检查问题修复与复审记录。确认授权范围后再完成、记录与归档。建任务本身不授权提交、推送或发布。
