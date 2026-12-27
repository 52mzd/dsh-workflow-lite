# DSH 新装只启用 SpecRune 宿主桥和三个子代理工具 · 执行清单

## 开始前

- [x] 阅读本目录的 PRD、设计与 `research/observations.md`。本机桌面工作树已有在途改动，先核对相关模块和既有任务，使用含 NSGo Studio 的实际源码。
- [x] 核对依赖与用户授权。所有写入式试验使用独立临时仓库、配置和宿主目录，不改真实用户安装。

## 实施顺序

- [x] 先读已有兼容任务的 PRD 与工作区差异，以新包无 `panel/`、旧包配套、独立面板和混合配置建立基线。
- [x] 核对 `desktop/scripts/go-hosts.mjs`、`native/internal/hostkit/{kit,extract}.go` 与包清单，确认旧缓存不会被当作新包。
- [x] 修改 `dsh_plugin_change.go` 的命令及后置条件，检查 `dsh_plugin.go`、`dsh_plugin_links.go` 和安装文案。
- [x] 在两个临时 profile 重装、卸载和模拟中断，再用真实 DSH 及 App 检查四项注册和无桥跟随。

## 验证

从仓库根执行，按顺序处理失败。测试中的跳过项单独记录。

```sh
(cd native && go test -count=1 ./internal/hostkit ./internal/webstudio ./internal/panel)
(cd desktop && npm run check:go-studio)
```

按 `native/internal/webstudio/dsh_plugin_integration_test.go` 的环境开关，在隔离用户目录用已核验的宿主包执行 `TestDSHPluginInstalledCLI`。区分常规测试和需要显式打开的真实 CLI 用例。

## 收尾与风险

- [x] 对照 PRD 逐项记录通过证据和未覆盖项。失败时按设计中的回退条件停止，保留本轮以外的改动。
- [x] 依照仓库工作流执行 `specrune-review`，检查问题修复与复审记录。确认授权范围后再完成、记录与归档。建任务本身不授权提交、推送或发布。
