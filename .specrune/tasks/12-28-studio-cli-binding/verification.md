# 工作台 CLI 绑定验证

在 macOS arm64 使用隔离主目录和临时项目。没有启动桌面窗口、调用付费模型、修改日常客户端设置或安装全局 CLI。

- 核对本地交付包及锁定版本 `0.18.1-local.18`。对照两次离线重建，11 个归档逐字节一致。目标平台的资源选择、缺失、损坏、缓存和无包降级由 `go-hosts.test.mjs` 和 `receipts_test.go` 验证。
- 带旧 CLI 的环境中，用工作台授权路径编译任务材料并新建 Pi 和 OpenCode 绑定。只有公开活动事件到达后才跟随。通过 Go overlay 让程序误选 PATH，`TestPackagedTaskBindingAndFollow` 在预期的内置 CLI 断言失败，恢复后通过。
- 通过临时 Go overlay 将 `0.18.0` 放在客户端程序目录首位。两端分别用实际子进程环境运行 `specrune context --mode phase --step 2.1`。修复前两次都能读到文字但步骤缺失。修复后公开 `workflow.read` 分别读到对应宿主的 `guide 2.1`。保留自动化路径选择测试覆盖无外部 CLI、无关客户端和不可信位置。
- 使用本地 `.16` 和 `.18` 核对 Pi、OpenCode 全局和项目安装来源、升级和卸载、拒绝覆盖或降级与保留用户配置。另核对两版 DSH 桥的现有回归。没有据此断言真实客户端已加载。
- 桌面生产构建、前端与主机两套类型检查通过，Vitest 67 文件，605 项通过，8 项按环境条件跳过。含上游测试的 hostkit、panel、receipts、follow、webstudio 和 runner 均通过。修复后再跑相关路径。Windows 与 Linux amd64 仅做交叉编译验证。
- 规格引用与 Git 空白检查通过。无关的历史任务资料和本机文件保持不变。
