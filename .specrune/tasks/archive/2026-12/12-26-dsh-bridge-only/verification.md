# DSH 宿主桥验收

2026-12-26，macOS arm64。基于本机未提交的 NSGo 工作台和旧版兼容任务的代码，在独立源码副本中构建。所有写入式验证使用临时 HOME、DSH_HOME、配置和工作目录。没有更改本机的 DSH 安装或用户会话，也没有发布包。

## 安装来源和加载结果

npm 的 0.18.0 仍附带面板。以下两个版本是应用的候选制品，均使用应用自带的 SpecRune CLI 0.18.0 和 pnpm 11.29.1。源码、产物和 CLI 的 SHA-512 由 `native/internal/hostkit/packages.json` 固定。切换为正式 npm 发行包前需另行核对。

| 客户端 | 候选包 | 上游来源 | 实测 |
| --- | --- | --- | --- |
| DSH CLI 0.3.0-rc.5 | 0.18.0+bridge.82828ce1.1 | [82828ce1](https://github.com/SpecRune/SpecRune/commit/82828ce1f5629e41561e3d023c7ad7878c71eae9) | 本地、在线，Web 与终端，SDK 回环模型 |
| 独立 DSH CLI 0.3.0-rc.2 | 0.18.0+bridge.948a38e0 | [v0.18.0](https://github.com/SpecRune/SpecRune/commit/948a38e0d33540f5b5826ccdc65e804c13094d76) 的兼容入口，打包时剔除面板 | 本地，Web 与 SDK 回环模型 |
| Desktop 内置 0.2.2-rc.5 | 0.18.0+bridge.948a38e0 | 同上 | 本地、在线，真实 desktop 安装和独立 SDK 回环模型 |

Web、终端和 SDK 的有效配置按注册项逐一核对。Desktop 只允许 Electron 导出 desktop 运行配置，实际核对了 desktop 清单、选用状态、直接链接、四项补丁和同一启动器的 SDK。未读取正在运行的桌面会话。三套启动器均向本地模拟模型提供且只提供下表中的三个 SpecRune 工具。

| 注册 ID | 包 | 工具名 |
| --- | --- | --- |
| specrune | specrune-dsh-host | 宿主桥 |
| specrune-subagent-implement | @deepseek-ai/dsh-tool-subagent | specrune_implement |
| specrune-subagent-check | @deepseek-ai/dsh-tool-subagent | specrune_check |
| specrune-subagent-research | @deepseek-ai/dsh-tool-subagent | specrune_research |

- `TestPackagedDSHBridges` 使用真实 Node 导入两包，移除 CLI 覆写和 PATH 干扰后定位到应用 CLI。显式在线下载两个固定提交，核对源码、重建归档、验证摘要并与离线包逐字节比较。兼容包保留上游优先查找 PATH 的顺序。新版关闭自动隔离其他配置共享文件的行为。
- `TestDSHPluginInstalledCLI`、`TestDSHBridgeModelCLI`、`TestDSHIndependentPanelCLI`、`TestDSHLegacyInstalledCLI` 和 `TestDSHShadowedPluginCLI` 分别验证装卸、模型工具、独立面板、旧装配与全局冲突。隔离的新版 DSH 仅执行主包的离线链接命令。本机另有全局旧插件优先被解析的 CLI，实际验证其会在写入目标配置前停止。用 Go overlay 暂时绕过来源检查时，冲突测试确实失败，撤销覆盖后通过。
- 另用 `TestDSHPreviousPackageCLI` 对 npm 0.18.0 主包和随附 0.2.0 面板在独立 web 与 desktop 配置实测旧链接，确认迁移后连续两次安装、卸载，均未回装面板。保留启动脚本的头尾，只在中间加一行，原预览失效，命令及两个链接均原样保留。恢复原件再单独确认后，启动脚本完整转入备份。旧装配回归包括宿主 0.9.4、面板 0.1.1，临时 desktop、web、tui 中确认卸载后各执行两轮安装及卸载，保留同一段内的 zen-remote、llm-deepseek、独立面板和其他配置。0.18.0 的应用缓存和机器级组合包由 `TestDSHPreviousBundleMigration` 和 `TestDSHRegisteredMachineBundle` 模拟。核对注册与残留两种状态、命令链接、独立面板、入口或链接改变、取消及旧确认重放。
- `TestDSHSourceRetry` 覆盖断网、旧包摘要、在线错误内容、取消和用户选择重试。应用不会悄悄切换来源。`TestDSHPluginBridge` 模拟命令退出 44、缺链接和未选用组合包，先复现残留，再验证只撤销本次登记与新链接，保留同时新增的其他依赖并能重新安装。归属有变时保留现场。备份在当前配置目录的 `.specrune-backup-…`。
- `TestDSHFeedWithoutPanel` 用真实工作流服务与合成 DSH 回执，未启动旧任务服务且无投影时，同一实例从 2.1 运行中更新至 2.1 已完成、2.2 运行中。失败、未确认与其他会话的迟到投影不能移动当前游标。断开后仅恢复历史。保留原 Workflow Lite 消费者。`TestDSHBridgeFollowCLI` 在三套真实 SDK 中向回环模型请求指令。分别在一次性仓库执行 `specrune task start example`、`specrune context --mode phase --step 2.1` 和 `2.2`。应用从实际绑定与会话日志读到同一实例的更新，核对没有受管会话标识和投影写入。
- `TestDSHCommandInstalledCLI` 实测两包在有无后缀的用户命令、无关名称的命令链接下的装卸。无冲突的普通文件保持原文，遇到链接时在调用 DSH 前停止。`TestDSHProfileRelinkCLI` 验证其他包声明的同名命令、与独立面板声明不符的软链接和目录都在操作前保留原件。用 macOS 验证 .cmd、.ps1、.exe 名称，未运行 Windows 原生客户端。全局及配置内的四项直接补丁由 `TestDSHBridgePatchOverrides` 和 `TestDSHBridgeChangedClient` 覆盖。给 `WL_REAL_DSH_PLUGIN` 和 `WL_OTHER_DSH_PLUGIN` 分别指定 rc.5 与 rc.2，交换后重复运行 `TestDSHBridgeChangedClientCLI`。两个方向都提示不匹配、拒绝重复安装并允许卸载已确认归属的包。两套 rc.2 间切换也验证了全局旧版 0.12.1 遮蔽当前宿主桥时会提示未确认加载。

## 回归与复现

常规 `go test -count=1 ./internal/hostkit ./internal/webstudio ./internal/panel` 通过。桌面 `npm run check:go-studio` 通过，含两次类型检查、前端 58 个文件 482 例通过、3 例 Windows 专属条件跳过、8 个 Go 包。前端在独立浏览器中用模拟原生桥检查经典与星环共用的安装页。应用的真实原生确认与命令执行由 Go 测试覆盖。其他宿主的隔离装卸含 Codex、Claude Code、Pi 和 OpenCode，用 `WF_CODEX` 和 `WL_TEST_CODEX` 显式指定真实 Codex CLI。定向 Go 竞态检查、go vet 和改动的前端文件格式检查均通过。改动的 Go 包也在 Windows 和 Linux amd64 交叉编译通过。macOS arm64 本地临时打包、签名校验和三项真实 WKWebView 测试（Follow、ProjectPanel、RingLive）通过。

真实工具测试在缺少显式环境变量时跳过。本次已单独启用上述 DSH 用例，环境开关和复现命令见 [构建说明](../../../../../native/BUILD.md#同步-specrune-服务)。本次没有启动实际模型、修改系统客户端、替换已安装应用或发布新版本。

## 与旧版兼容任务的交接

第三轮复核的 49 个文件保留了 `12-26-dsh-legacy-host-compat` 的残留状态、旧版归属与备份、运行时自动选择和手选限制。旧组合包在兼容任务的基线中仍有五项注册，本任务完成后的新装改为四项。另在相同隔离环境合入其手工卸载后只剩成对注释的最新解析逻辑，Web 和 Desktop 两轮装卸均保留了注释、zen-remote 与模型项的原始字节。冷缓存重打包的两个归档与离线包字节相同。为保护并行任务的审查快照，先固定通过验收的增量，写回时逐文件核对并发改动。无提交、归档、推送或发布。

## 合入实际工作树后的复核

旧版兼容任务已完成并记录于 [兼容任务验收](../12-26-dsh-legacy-host-compat/verification.md)。其 43 个文件中有 14 个与本次共用。写入前逐一比对这 14 个文件和桥接任务使用的基线。写入后再次核对其余 29 个文件均未改变，且本次 49 个文件均与第三轮通过版本相同。两套离线包再次通过锁定摘要检查。

主工作树重新执行 `npm run check:go-studio`，58 个文件的 482 项桌面测试及 8 个 Go 包通过，3 项 Windows 专属测试在本机跳过。另跑常规 hostkit、webstudio、panel 测试和上述三包及 follow 的 `go vet -tags=upstream` 均通过。启用隔离真实 DSH 配置后，`go test -count=1 -tags=upstream -run '^TestDSH.*CLI$' -v ./internal/webstudio` 的 10 个顶层用例全部通过，包含桥接工具、会话跟随、切换客户端、旧包升级、独立面板和第三方入口保护。
