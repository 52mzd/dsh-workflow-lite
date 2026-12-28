# 执行与验证

- [x] 确认任务可开工，核对工作台分支、打包脚本、离线版来源及摘要，记录无包构建基线。
- [x] 先用隔离项目覆盖旧 PATH 和新包共存、缺包、损坏、撤权和多会话。独立核对 .18 包，回归本机 .16 已安装状态、升级和卸载。
- [x] 复用 hostkit 建立统一程序选择，接到现有任务操作与回执路径。限制环境、输出、超时和目录范围，避免静默重试。
- [x] 补充现有界面与说明，验证双界面可用性和旧版兼容。回滚点是打包清单及程序解析逻辑，用户配置不变。
- [x] 在 native 运行 go test -p=1 ./internal/hostkit ./internal/receipts ./internal/follow ./internal/panel ./internal/webstudio 及指定真实 CLI 的 -tags=upstream 回执测试。在 desktop 运行 ./node_modules/.bin/vitest run --maxWorkers=1 scripts/go-hosts.test.mjs、相关面板与 Vitest 测试、npm run typecheck:host、./node_modules/.bin/tsc --noEmit 和构建。使用临时 HOME、受限并发，不启动图形程序。
