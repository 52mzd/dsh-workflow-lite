# SpecRune App 自动跟随 OpenCode 与 Pi 工作流 · 执行清单

## 开始前

- [x] 阅读本目录的 PRD、设计与 `research/observations.md`。本机桌面工作树已有在途改动，先核对相关模块和既有任务，使用含 NSGo Studio 的实际源码。
- [x] 核对依赖与用户授权。所有写入式试验使用独立临时仓库、配置和宿主目录，不改真实用户安装。

## 实施顺序

- [x] `12-26-app-readonly-sessions` 可先使用临时夹具，与核心 `12-26-workflow-receipts` 并行。
- [x] `12-26-app-host-evidence` 需要核心回执字段及正反例。确认双方使用同一份版本化样例。
- [x] `12-26-app-follow-integration` 联调 `12-26-pi-plugin-events` 与 `12-26-opencode-plugin-events` 的实包，先 Pi 再 OpenCode。
- [x] 用 `task next` 和各子任务的验收记录核对完成情况。记录真实宿主与模拟数据的差别，最后再收尾父任务。

## 验证

从仓库根执行，按顺序处理失败。测试中的跳过项单独记录。

```sh
specrune task next 12-26-app-host-follow --json
(cd desktop && npm run check:go-studio)
```

每一端至少提供一次安装、自动选图、失败修复与复审、归档、断连和重新连接的记录，列出运行版本、有效会话数、图实例和只读控制断言。

## 收尾与风险

- [x] 对照 PRD 逐项记录通过证据和未覆盖项。失败时按设计中的回退条件停止，保留本轮以外的改动。
- [x] 依照仓库工作流执行 `specrune-review`，检查问题修复与复审记录。确认授权范围后再完成、记录与归档。建任务本身不授权提交、推送或发布。
