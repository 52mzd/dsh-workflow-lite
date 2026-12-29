# 实施和验证

- [x] 开工核对父任务决定、前置依赖、工作区变动、目标规范与已有测试。
- [x] 核查 workspace、workflowGuide、taskProgram 和超长输出。先建立失败夹具，再接入受信查询和过期拒绝。
- [x] 在 native 运行 go test ./internal/webstudio，隔离验证可用内核，检查临时目录与真实工作区前后差异。
- [x] 重点检查native/internal/webstudio 的受信读取、桌面适配及其测试。 不操作用户窗口、真实模型或真实 Goal。记录证据，发生不兼容时撤回本阶段对应改动，保留其他改动。
