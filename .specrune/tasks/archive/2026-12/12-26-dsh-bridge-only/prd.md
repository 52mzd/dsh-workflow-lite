# DSH 新装只启用 SpecRune 宿主桥和三个子代理工具

## Goal

移除桌面安装器对旧任务面板的强制依赖，安全兼容既有安装，并验证独立 App 无需旧进程内服务也能跟随 DSH 任务。

## 接手顺序

独立交付。先核对同仓 `12-26-dsh-legacy-host-compat` 对旧装配和 SDK 选择的在途修改。复用其归属判定及备份，协调同一文件的编辑。若旧兼容任务还在进行，先做离线包与回归夹具。核心侧 [#211](https://github.com/SpecRune/SpecRune/pull/211) 已合并，实际打包前仍要核对可用制品。

## Confirmed Facts

- `native/internal/webstudio/dsh_plugin_change.go:107` 仍会追加 `link:./panel`，`native/internal/webstudio/dsh_plugin_change.go:191` 的验收要求配套面板。
- `desktop/scripts/go-hosts.mjs:18` 与 `native/internal/hostkit/packages.json:2` 同时决定离线包和校验摘要。当前桌面资源锁定 0.18.0。
- `src/index.ts:290` 的旧订阅与 `native/internal/follow/upstream.go:271` 的独立观察路径分开。

## Requirements

- 新装保持 SpecRune 宿主桥与 implement、check、research 三个子代理工具。同步更新打包、命令、状态、安装后验收及两套 UI 提示。
- 升级、卸载要区分配套链接、独立面板和来源未知项。只对预览确认且仍属于目标包的内容操作，冲突时保留原件。
- 保留旧版可选订阅和历史投影读取能力，用独立 App 直接跟随验证旧服务不再是依赖。

## 交付物

- 无面板的宿主资源、校验清单及安装验收逻辑。
- 新装、迁移、故障回退与无桥跟随的隔离用例和操作说明。

## 验收标准

- [x] 空白隔离配置安装后，DSH 实际加载的 SpecRune 条目恰好为宿主桥和三项工具，依赖、补丁和命令里均不新增面板。
- [x] 覆盖本地离线包和显式选择的在线来源。预览、执行、校验使用同一来源与版本，断网、摘要出错或命令中断均可安全重试。
- [x] 旧组合包迁移、重装和卸载可重复。独立面板、第三方配置及其他 profile 保持原样。用户拒绝或归属已变化时零清理。
- [x] 无旧服务、无历史投影时，独立 App 可从 DSH 绑定和日志更新同一流程图。保留的历史记录不能抢占当前任务。
- [x] 经典与星环的安装状态及提示一致，其他宿主安装回归通过。列出测试包实际版本、四项注册清单和回退证据。

## Out of Scope

不重做历史补丁修复、SDK 运行时选择，不删除用户独立面板或旧 Workflow Lite 消费者，不更换独立 App 内部使用的管理界面和工作流服务。不发布包，不动真实 DSH 配置。

## Open Questions

无阻塞规划的问题。开始实施前按项目工作流确认范围与前置条件。
