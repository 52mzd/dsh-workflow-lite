# 移除 Tauri 实验桌面端并保留 NSGo

## Goal
按用户要求移除不用的实现，只保留 native/ 工作台，停止构建和维护 Tauri 与旧版 NSGo 桌面入口。保留原生工作台、共用编辑器、四端会话及宿主桥。

## Confirmed Facts
- `desktop/src-tauri/src/main.rs:5-31` 在同一包中提供窗口入口和独立标准输入输出入口，`desktop/nsgo/main.go:47` 仍调用后者。
- `native/go.mod:42` 与 `native/internal/webstudio/clients.go:11` 依赖 `desktop/nsgo/web`。原生工作台还复用 desktop 的前端、服务、面板和离线包。
- `desktop/src/shell.ts:91-101` 和 `.github/workflows/desktop.yml` 仍依赖实验壳。
- 原始工作目录存在用户本地配置、会话和任务记录。当前代码与合并后的主线文件树相同。

## Requirements
- 删除实验壳、专用配置、依赖、窗口逻辑、打包路径和过时的维护指引。
- 保护仍在使用的共用组件、工作区授权边界、会话与数据，将仍需的 web 包和客户端测试夹具移到 native，删除旧入口专属 Rust 宿主。
- 持续集成只验证保留的桌面实现。验证使用独立目录和无界面流程。

## Acceptance Criteria
- [x] 活动代码、依赖锁文件和构建入口均不再依赖 Tauri、Rust 和旧 NSGo 可执行程序，桌面项目能从源码独立安装依赖。
- [x] 当前 NSGo 工作台、主窗口和浮窗、四端跟随、共用工作流与宿主功能保留，相关类型检查、单元测试和编译通过。
- [x] 构建脚本、持续集成和用户文档与保留的桌面入口一致，无失效路径。
- [x] 不启动用户应用，不改写本机配置、会话、安装目录、历史验收档案或旧发布物。

## Out of Scope
- 不改变 DSH 插件的公共接口、任务协议、桌面交互设计、数据归属、权限、发布设置和原有语言排序。
- 不合入额外的独立候选补丁，不对旧二进制执行卸载或数据迁移。

## Open Questions
