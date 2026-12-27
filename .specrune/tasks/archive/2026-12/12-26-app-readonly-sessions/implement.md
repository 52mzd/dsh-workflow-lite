# 让画布接收 OpenCode 和 Pi 的只读会话 · 执行清单

## 开始前

- [x] 阅读本目录的 PRD、设计与 `research/observations.md`。本机桌面工作树已有在途改动，先核对相关模块和既有任务，使用含 NSGo Studio 的实际源码。
- [x] 核对依赖与用户授权。所有写入式试验使用独立临时仓库、配置和宿主目录，不改真实用户安装。

## 实施顺序

- [x] 用 `desktop/workflow-host/fixture.mjs` 复现两个新宿主只有静态图的现状，保留 Codex、DSH 对照组。
- [x] 分离 `workspaces.ts` 的只读与受管输入，检查 `sessions.ts`、`runtime.ts`、`follow.ts` 所有控制调用。
- [x] 覆盖合法、空、错误工作区、同 ID、重复与乱序、二审和解绑。用 graph/list、graph/load、run/list 与控制拒绝共同断言。

## 验证

从仓库根执行，按顺序处理失败。测试中的跳过项单独记录。

```sh
(cd desktop && npm run build:host && npm run typecheck:host && npm test)
(cd native && go test -count=1 -tags=upstream ./internal/follow ./internal/upstream)
```

验证图节点状态、轮次、实例 ID、受管地址簿和落盘行为。仅画出节点不算通过。

## 收尾与风险

- [x] 对照 PRD 逐项记录通过证据和未覆盖项。失败时按设计中的回退条件停止，保留本轮以外的改动。
- [x] 依照仓库工作流执行 `specrune-review`，检查问题修复与复审记录。确认授权范围后再完成、记录与归档。建任务本身不授权提交、推送或发布。
