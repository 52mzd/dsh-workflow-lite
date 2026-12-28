# 执行与验证

- [x] 核对绑定阶段已通过、父任务 ready 状态、离线包和目标平台的可用性。对照官方预览与状态格式，确认空值边界。
- [x] 在原生层实现有限的任务与共享 Goal 查询并核验结果身份。与驱动资源分开测试，保证无隐式 shell、授权和模型执行。
- [x] 复用任务视图，为经典和星环增加同等入口及清晰的未就绪、过期和失败提示。避免全列表轮询和后台重复拉起进程。
- [x] 在 native 运行 go test -p=1 ./internal/hostkit ./internal/webstudio ./internal/follow，补充临时仓库真实 CLI 与驱动预览、状态用例。在 desktop 运行任务/双模式 Vitest、npm run typecheck:host、./node_modules/.bin/tsc --noEmit 和生产构建。
- [x] 核对上一步的绑定与回执回归。回滚时保留已升级的任务读取器和原有图层，移除新增查询入口和调用。
