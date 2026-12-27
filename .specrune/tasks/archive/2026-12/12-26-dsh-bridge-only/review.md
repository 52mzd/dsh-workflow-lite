# Review ledger

## Findings

### F1 · blocker · native/internal/webstudio/dsh_bundle_ownership.go:183-208
Evidence: 预览只记录无后缀命令是否存在及其标识。普通装卸仍在 `dsh_plugin_change.go:86,191-207` 交给 DSH 和 pnpm 执行。`dsh_plugin_links.go:62-88` 的链接归属判断无法阻止包管理器先覆盖或删除外来命令。违反「只对预览确认且仍属于目标包的内容操作，冲突时保留原件」。
- R1 open: 隔离 HOME 和 DSH_HOME，新建 web 配置，用 DSH 0.3.0-rc.5 和 pnpm 11.29.1 实测。将 `node_modules/.bin/specrune-dsh` 分别设为内容为 `own command` 的普通文件或指向用户脚本的软链接，在现代包目录执行 `dsh plugin --profile web add --offline --ignore-scripts link:.` 均返回 0，原件被换成 pnpm shell 命令。另从成功安装开始，卸载前才置入这两种外来命令，`dsh plugin --profile web remove specrune-dsh-host` 均返回 0 且该路径消失。外部链接目标文件仍在。主会话的 `commands_test.go:25` 通过 `p.apply` 也在两包上复现无后缀、.cmd、.ps1、.exe 外来软链接丢失，见 `commands-{modern-red,compat}.log`。归属本任务的新包及普通装卸路径。两包均需在调用 CLI 前保护未知命令，覆盖安装和卸载，去掉现代包的 bin 声明仍需防止链接丢失。核对旧包遗留的普通命令脚本，避免按文件名直接删除。

### F2 · major · native/internal/webstudio/dsh_bundle.go:102-145
Evidence: `probeBridge` 仅在临时 sdk 配置中验证包。`dsh_legacy.go:48-65` 读取的全局和 profile 补丁由 `dsh_legacy_patch.go:102-106` 跳过不带 insert 的直接条目修改，`dsh_bundle.go:48-88` 未检查 disabled，`dsh_plugin_change.go:210-229` 最终验收只核对链接、清单与包本身。实际配置的四项注册可以被覆盖，安装状态仍显示成功。
- R1 open: 独立临时 web 配置的 `cordis.patch.yml` 写入两行 `- id: specrune-subagent-check` 和缩进两格的 `disabled: true`，用 rc.5 安装现代包后，`dsh --profile web --dump-config` 返回 0，check 条目带 `disabled: true`。另一份临时环境在 DSH_HOME 根补丁同一 ID 下写入 `config: {toolName: overridden_check}`，实际 check 工具名称被替换，provider 和 maxDepth 消失。归属本任务的四项安装验收。建议对这两层补丁中会直接禁用或覆盖四项目标的操作作静态冲突检查，提示核对并保留原文及无关配置。不要为了验收去执行用户 YAML。与旧兼容任务协调公共解析器的改动。

### F3 · major · native/internal/webstudio/dsh_bundle_ownership.go:139-150
Evidence: `bridge` 可识别两种包，已声明时直接设置 BridgeOnly，只对未声明的残留链接比较当前客户端应选用的包。`dsh_plugin_change.go:60-69` 在选用时将重复安装判为成功，`desktop/src/panel/DshPluginModel.ts:155-159,181-182` 在两套界面提示重启后四项生效。更换客户端后即使 DSH 已经跳过该包也会给出相同提示。
- R1 open: 临时 web 用 rc.5 安装 `0.18.0+bridge.82828ce1`，改用 rc.2 读取同一 profile 的 `--dump-config`，退出 0，标准错误明确提示 `engines.dsh: ^0.3.0-rc.3` 不兼容，配置中找不到 `specrune-subagent-check`。归属本任务的包匹配和状态展示。应区分归属已核实与版本适用，给出切换客户端或卸载重装的指引，保留已核实包的卸载通道，避免重复安装误报。无需改 SDK 选择或自动替换包。

## Rounds

### Round 1 — 2026-12-26
Diff: 隔离目录 `/private/tmp/wl-bridge.8BGlh9r7/stage` 相对同级 base 及 updated-base 两份说明的 `bridge.diff`，SHA-256 `bf7ecf2ba15bbe2a7119d08dcd637818d1ed08630b0743471c50fa7d91113e57`，按 `bridge.paths` 共 39 项。旧兼容任务在主工作树的在途残留状态修正尚未合入此快照。
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none
Checks: 已读任务材料、check.jsonl 引用规范和 verification.md。隔离 stage 的 native 目录执行 `go test -count=1 -tags=upstream -run 'TestDSH|TestPackagedDSHBridges' ./internal/webstudio ./internal/hostkit ./internal/follow ./internal/evidence` 通过。核对 check-bridge.log、bridge-gotest.log、bridge-race.log、real-full2.log、real-model-older.log 及 migration-real.log，常规检查、真实四项注册、独立面板、0.18.0/0.2.0 旧组合包 web 和 desktop 迁移与两轮装卸均有通过证据。审查时另以临时 HOME 和离线 CLI 复现上述三个边界问题。未改源码、资源或用户配置。
Verdict: red

### F2 · major · 补丁覆盖四项注册
- Fix1 fixed: `native/internal/webstudio/dsh_legacy.go:75` 在同一份全局和当前配置快照上调用 `dsh_bundle.go:101` 的静态检查。直接指定四个注册 ID 的补丁须先核对，提示层级、文件和 ID，保留原文，不执行用户 YAML。包及隔离解析结果都拒绝禁用项。安装后先核实链接，再报告并发新增的补丁冲突，见 `dsh_plugin_change.go:229-233`。待复审。
  Proof: 修复前 `native/internal/webstudio/dsh_bundle_status_test.go:36` 的五种覆盖均得到空错误提示，`:65` 的宿主和 check 禁用项均被接受，见 `f23-go-red.log`。修复后同一组断言、准备在线包前拦截、安装后覆盖及无关配置保留断言均通过。细化错误提示时 `dsh_plugin_test.go:448` 曾报缺失链接的提示被替换，调整检查顺序后该用例及 hostkit、webstudio、panel 全组通过，见 `f23-go-all-final2.log` 和 `f23-client-cli-final2.log`。

### F3 · major · 客户端切换后的宿主桥适用性
- Fix1 fixed: `native/internal/webstudio/dsh_bundle_ownership.go:147` 单列客户端匹配状态，`dsh_plugin_change.go:62` 拒绝对不匹配的已登记包重复报成功。共享面板 `desktop/src/panel/DshPluginModel.ts:157,184,214` 显示不匹配、切换客户端或卸载重装指引，保留已核实包的卸载入口和独立面板。待复审。
  Proof: 修复前 `native/internal/webstudio/dsh_bundle_status_test.go:95`（现 `:114`）的重复安装返回「DSH 已登记并选用此插件，未重复安装。」且无错误，`desktop/src/panel/DshPlugin.spec.tsx:337` 的本地及在线检查均得到「宿主桥 · 已选用」，见 `f23-go-red.log`、`f23-ts-red.log`。修复后 21 项面板测试、类型检查和格式检查均通过。以临时 HOME 和独立离线包 `0.18.0+bridge.82828ce1.1`、`0.18.0+bridge.948a38e0` 运行 `dsh_bundle_status_test.go:125`，DSH 0.3.0-rc.5 与 rc.2 双向切换都通过四项注册检查、检测不匹配、拒绝重复安装及卸载。独立面板实测也通过，见 `/private/tmp/wl-bridge.8BGlh9r7/f23-client-cli-final2.log` 和同目录 `f23-ts-green.log`。

### F1 · R1 修复记录

- Fix1 fixed: `native/internal/hostkit/dsh.go:71-112` 统一两包的分发清单与归档范围，去掉命令入口和对应的上游说明，现代包改用 `0.18.0+bridge.82828ce1.1`，兼容包逐字节不变。`native/internal/webstudio/dsh_legacy.go:89` 在普通装卸预览和执行前复查 `dsh_command.go:16-48` 的命令归属条件。保留普通脚本，遇到不可读目录、任意同目录链接、特殊文件或已装桥接包新增的命令声明时阻止调用包管理器。旧版已核实的启动器仍由单独的确认和备份事务处理。
  Proof: 红转绿。原包在 `native/internal/hostkit/dsh_integration_test.go:63` 的无 bin 断言失败。用 Go overlay 单独移除 `native/internal/webstudio/dsh_legacy.go:89` 的检查后，`native/internal/webstudio/dsh_command_test.go:109` 报 `unsafe command accepted at install=true for specrune-dsh: <nil>`。恢复后，两份固定源码再打包均与独立 panel 内归档逐字节相同，`TestPackagedDSHBridges` 通过。DSH 0.3.0-rc.5、rc.2 实测 `TestDSHCommandInstalledCLI` 在安装及卸载前分别阻止无后缀、.cmd、.ps1、.exe 及无关名称的外来软链接，普通文件装卸后原文保留。两版 web、tui 及实际 Desktop 旧版迁移、`TestDSHPreviousBundleMigration`、两包定向 `go test -race -tags=upstream` 和 `go vet -tags=upstream` 通过。证据见隔离目录中的 `F1pack-{red,green}.log`、`F1-no-guard.log`、`F1guard-restored.log`、`F1{modern,compat}.log` 和 `F1checks-final.log`。

### F1 · blocker · 普通命令与第三方包的同名入口
- R2 reopened: 已核实 `F1pack-red.log` 的 bin 断言、`F1-no-guard.log` 的 `dsh_command_test.go:109` 及两套 CLI 的修复后记录。两个候选包均已去掉 bin，单独存在的普通命令和外来软链接已受保护。仍有普通文件被覆盖的情形。`native/internal/webstudio/dsh_command.go:21-47` 只核实桥接包是否声明命令，允许普通命令文件继续进入 pnpm。在空白隔离 web 配置登记第三方 `some-pkg=link:<临时目录>`，其 package.json 声明 `{"name":"some-pkg","version":"1.2.3","bin":{"specrune-dsh":"run.js"}}`，入口为本地空 Node 脚本。分别在普通安装前、已成功安装后的卸载前将 `node_modules/.bin/specrune-dsh` 写为 `user command`，重新 inspect，带刚取得的 Revision 调用 apply。rc.5 和 pnpm 11.29.1 两次都返回成功，原文均被替换。临时 Go overlay 的 `TestR2Command` 第 79 行两条断言均失败。按保留用户命令与第三方配置的要求，需在调用前处理包管理器会重建其他包命令的冲突。不得按同名直接删除。

### F2 · major · 旧版卸载跳过补丁冲突
- R2 reopened: `f23-go-red.log` 第 36、65 行对应的直接补丁、禁用项均已通过修复后测试。全局和当前层普通装卸会被拦截。`native/internal/webstudio/dsh_plugin_change.go:42-46,54-56` 仍先执行带 LegacyRevision 的卸载，再检查 ManagementError。以 `seedPreviousDSH(t,p,data,"registered")` 建立旧组合包，当前 profile 的 cordis.patch.yml 加入 `- id: specrune-subagent-check` 和缩进两格的 `disabled: true`，重新 inspect 得到明确冲突提示及 LegacyRevision。使用这次返回的 LegacyRevision 调用 apply 仍会移除原宿主，返回「已卸载当前配置中的旧版 SpecRune。」及备份位置，临时 `TestR2Legacy` 第 66 行失败。当前界面已禁用按钮，原生确认请求仍能绕过该限制。应使旧版卸载入口也遵守设计中「全局或当前配置直接改写四项注册时不继续装卸」，保留其他可核实的旧版清理路径。

### F3 · major · 同一协议的客户端切换
- R2 reopened: 已核对 `f23-go-red.log`、`f23-ts-red.log`、`f23-client-cli-final2.log` 和 `f23-ts-green.log`，rc.5 与 rc.2 双向切换已修复。另用同为 rc.2 的两套程序复现仍会误报的路径。`native/internal/webstudio/dsh_bundle_ownership.go:143-151` 只比较选定协议的包路径，`dsh_plugin.go:282-285` 和 `dsh_plugin_change.go:60-72` 对已登记包的状态与重复安装都未核实实际解析来源，`desktop/src/panel/DshPluginModel.ts:157,193-194` 仍提示重启即生效。设置 `T=/private/tmp/wl-bridge.8BGlh9r7`，在 `$T/stage/native` 运行以下隔离检查。第二套程序会优先解析全局同名的 0.12.1。

```sh
PATH="$T/node-v24.24.0-darwin-arm64/bin:$PATH" \
WL_DSH_PLUGIN_PANEL="$PWD/.studio/panel" \
WL_REAL_DSH_PLUGIN="$T/old-dsh/dsh/lib/bin.js" \
WL_OTHER_DSH_PLUGIN=/opt/homebrew/bin/dsh WL_CONFLICT_DSH_PLUGIN=/opt/homebrew/bin/dsh \
go test -count=1 -v -run '^TestDSH(BridgeChangedClientCLI|ShadowedPluginCLI)$' ./internal/webstudio
```

`TestDSHShadowedPluginCLI` 成功检出新装冲突，`dsh_bundle_status_test.go:142` 却返回 BridgeOnly=true、ClientMismatch=false、Selected=true、无错误。另以临时 Go overlay 对同一个隔离 web 配置用两个程序分别读取 `--dump-config`。第一套恰好四项，第二套多出 specrune-panel，两次 apply 都回报「DSH 已登记并选用此插件，未重复安装。」且无错误，`TestR2Switch` 第 27 行失败。需对已登记宿主同样核对有效来源，冲突时避免误报就绪并保留已核实的卸载通道。

### F4 · blocker · native/internal/webstudio/dsh_legacy.go:138-169，dsh_plugin_change.go:213-225
Evidence: 独立面板已声明时，预检遗漏其 link: 声明和实际入口不一致的情形。事后仅检查声明未变，不能保护独立面板原件。违反 PRD 的「独立面板、第三方配置及其他 profile 保持原样」及「冲突时保留原件」。
- R2 open: 以 `TestDSHIndependentPanelCLI` 的方式建立临时 web 配置，使用 rc.5 和 pnpm 11.29.1。声明 `specrune-panel=link:A`，安装成功后将实际 `node_modules/specrune-panel` 改指 B，A、B 均为独立的 specrune-panel 1.2.3。重新 inspect 并按新 Revision 调用卸载，返回成功，原来指向 B 的链接变为指向 A。另一组试验在该路径放置同版本普通目录及自定义文件 custom.txt，分别执行安装和卸载，均成功且原路径变为 A 的链接，原位置不再能读到 custom.txt。临时 `TestR2Panel` 第 54 行失败。需在普通装卸前辨别独立面板已有入口与声明的冲突，保留正常一致的独立安装，不能只靠事后比对依赖字符串。

### Round 2 — 2026-12-26
Diff: `/private/tmp/wl-bridge.8BGlh9r7/stage` 相对 `base` 和逐文件 `updated-base`，独立按 42 项路径在内存重新生成差异，与 `bridge-r2.diff` 逐字节一致，SHA-256 `41f32607ae69c005a291a60789a9d29e10ddf01ad805c4f786bc1e6196cc3718`。
Reviewer: specrune-check
Candidate: red
New: F4
Verified: none
Reopened: F1, F2, F3
Checks: 先读本任务 ledger、PRD、设计、实施清单、verification.md、check.jsonl 与引用材料。核对前轮失败证明、修复日志，以及 check-bridge2、bridge-race2、real-*-r2、online-*-r2、migration-real-r2、actual-dsh-r2 的记录。隔离副本执行 gofmt -l、node --check、go vet -tags=upstream，以及开启已打包宿主资源的 `go test -count=1 -tags=upstream -run 'TestDSH|TestPackagedDSHBridges' ./internal/webstudio ./internal/hostkit ./internal/follow ./internal/evidence` 通过。另使用现有 Go 测试及临时 overlay，在临时 HOME、DSH_HOME 和配置实测上述边界，试验文件已随临时目录清理。未改源码、构建物、用户配置或任务状态。
Verdict: red

### F2 · R2 修复记录
- Fix2 fixed: `native/internal/webstudio/dsh_plugin_change.go:42-59` 先核对请求和快照，再统一检查配置冲突，最后才允许旧版卸载开始备份和写入。没有直接覆盖的旧配置仍可独立清理。待复审。
  Proof: 修复前 `native/internal/webstudio/dsh_bundle_status_test.go:187`（现 `:219`）在 global 与 profile 两项都报 `legacy confirmation bypassed patch conflict`，原生调用带当次 LegacyRevision 仍返回「已卸载当前配置中的旧版 SpecRune。」并生成备份，见 `f23-r2-red.log`。修复后两项均被拒绝，原补丁、清单和链接保留，备份数为零。解除冲突并重新确认后可正常卸载。旧版确认、清理和组合包迁移测试通过。真实 rc.5 与 rc.2 各自运行 web 未登记、tui 已登记混合配置迁移与两轮装卸，第三方插件和模型设置保留。见 `f23-r2-client-final.log`、`f23-r2-legacy-cli.log` 和 `f23-r2-native.log`。

### F3 · R2 修复记录
- Fix2 fixed: `native/internal/webstudio/dsh_plugin.go:286` 的状态入口和 `dsh_plugin_change.go:76-83` 的重复安装共用 `dsh_bundle.go:51-74` 的隔离解析检查。仅在已核实、已选用的桥接包上探测，核对一次性标识和四项注册，再检查快照变化。只读探测不下载，也不加载用户补丁。同协议遮蔽或无法确认加载时保留已核实包的卸载入口，`desktop/src/panel/DshPluginModel.ts:163,192-193` 提醒核对客户端来源和全局同名插件。待复审。
  Proof: 按 R2 两套 rc.2 的命令复现，WL_DSH_PLUGIN_PANEL 指向隔离副本 `$T/F23panel-final`。修复前 `native/internal/webstudio/dsh_bundle_status_test.go:156` 因状态缺少 `"bridgeUnverified":true` 失败，`:160` 报 `unexpected repeat install`，输出仍是「DSH 已登记并选用此插件，未重复安装。」且无错误。`desktop/src/panel/DshPlugin.spec.tsx:362` 的两种来源均得到「宿主桥 · 已选用」，见 `f23-r2-red.log`、`f23-r2-ui-red.log`。修复后无冲突 rc.2 正常确认，切到优先解析全局旧包的 rc.2 即提示未确认加载，拒绝重复安装并可卸载。另跑 rc.5 与 rc.2 双向切换、无法启动的客户端、空配置和未选用登记的回归均通过。面板 23 项、类型、格式、原生三组测试、定向 race 和 vet 通过。证据在 `/private/tmp/wl-bridge.8BGlh9r7/` 的 `f23-r2-client-final.log`、`f23-r2-ui-green.log`、`f23-r2-race.log` 和 `f23-r2-native.log`。

### F1 · R2 修复记录
- Fix2 fixed: 普通装卸前在 `native/internal/webstudio/dsh_command.go:20-74` 核对命令原件、包声明及现存入口。`dsh_command_sources.go:20-113` 检查直接依赖、作用域命令、未登记的残留包和无法核实的命令来源。`dsh_command_shim.go:29-112` 对命中的用户脚本及 Windows 别名停止装卸，按声明和完整脚本的路径归一化摘要识别已知 pnpm 启动脚本。已确认旧包的生成脚本随现有事务移入备份目录，校验原文、身份和权限，保留改写过的脚本，回退时不会覆盖其他窗口新写的文件。待复审。
  Proof: 修复前，rc.5 的 `native/internal/webstudio/dsh_profile_relink_test.go:77,81` 装卸均报 `unsafe change allowed <nil>`，`user command` 被替换，见 `F1F4-red.log`。删除第三方声明但保留安装链接时，临时 overlay `:87` 的普通脚本消失，见 `F1F4-untracked.log`，持久用例现位于 `:145-163`。旧版真实组合包还在 `dsh_previous_runtime_test.go:61` 报 `missing old command in preview`，见 `F1F4-old-shim-red.log`。修复后 rc.5、rc.2 均拒绝同名脚本和残留入口冲突，Web 与 Desktop 的旧版夹具和已发布 0.18.0 组合包通过脚本手改保护、原文备份及两轮装卸。命令回退、普通脚本、Windows 名称、竞态测试与 go vet 通过，见 `F1F4-pruning-{final,rc2}.log`、`prev-shim-{fixture,published}.log`、`F1F4-check-last.log`。

### F4 · R2 修复记录
- Fix1 fixed: `native/internal/webstudio/dsh_profile_dependencies.go:17-81` 在普通装卸前核对独立面板的清单、版本、直接目标及实际入口。保留已匹配的直接链接和可验证的本地精确版本。对不一致的目标、间接链接、现存普通目录和非 link: 声明指向的外部链接停止操作。待复审。
  Proof: 修复前，`native/internal/webstudio/dsh_profile_relink_test.go:77` 的四组面板装卸都返回成功，原 `:84`（现 `:87`）报 `independent panel relinked`，原 `:87`（现 `:90`）的 `custom.txt` 消失，见 `F1F4-red.log`。修复后 rc.5、rc.2 实测均保留冲突原件，正常独立面板两轮装卸和 `TestDSHIndependentPanelSources` 通过，见 `F1F4-rc5-final.log`、`F1F4-rc2-final.log` 及 `F1F4-pruning-{final,rc2}.log`。

### F1 · blocker · 命令归属与旧启动脚本
- R3 verified: 核对 `F1pack-red.log`、`F1-no-guard.log`、`F1F4-red.log`、`F1F4-untracked.log`、`F1F4-old-shim-red.log` 中的失败断言及对应通过记录。`native/internal/webstudio/dsh_command.go:20-74` 与 `dsh_command_sources.go:20-113` 在调用包管理器前检查第三方声明、未登记入口和命令原件。`dsh_command_shim.go:48-112` 核对已知启动脚本的完整内容和目标。重跑 rc.5、rc.2 的 `dsh_profile_relink_test.go:77-84,145-163`，两种装卸动作均保留用户脚本。用 npm 0.18.0 原件重跑 `dsh_previous_runtime_test.go:61-111` 的 web 与 desktop 迁移，手改命令使旧预览失效，恢复后原件进入备份，连续两轮装卸通过。

### F2 · major · 补丁冲突与旧版确认
- R3 verified: 核对 `f23-go-red.log` 和 `f23-r2-red.log` 的覆盖、禁用与旧版卸载失败断言。`native/internal/webstudio/dsh_bundle.go:128-151` 检查全局与当前配置，`dsh_plugin_change.go:51-55` 先处理冲突，随后才允许旧版事务。重跑 `dsh_bundle_status_test.go:200-237`，两层冲突均保留原补丁、清单和链接，未创建备份，解除冲突后经新预览可正常卸载。

### F3 · major · 更换客户端与实际加载来源
- R3 verified: 核对 `f23-go-red.log`、`f23-ts-red.log`、`f23-r2-red.log`、`f23-r2-ui-red.log` 中错误的成功状态和重复安装提示。状态与重复安装均经过 `native/internal/webstudio/dsh_bundle.go:59-74` 的隔离解析检查，`desktop/src/panel/DshPluginModel.ts:159-164,189-193` 分别提示版本不匹配与未确认加载。复跑 `dsh_bundle_status_test.go:125-166`，rc.5 切到 rc.2 以及两套 rc.2 之间切换均正确识别冲突，保留已核实包的卸载入口。`DshPlugin.spec.tsx:362` 本地和在线两项均有通过记录。

### F4 · blocker · 独立面板入口
- R3 verified: 已核对 `F1F4-red.log` 中错误重链接和丢失 custom.txt 的断言。`native/internal/webstudio/dsh_profile_dependencies.go:17-81` 在包管理器运行前核对声明和现存入口。重跑 rc.5、rc.2 的 `dsh_profile_relink_test.go:77-92`，装卸遇到目标不符或普通目录均停止，原链接和自定义文件保持不变。正常独立面板及本地精确版本用例通过。

### Round 3 — 2026-12-26
Diff: `/private/tmp/wl-bridge.8BGlh9r7/stage` 相对同级 `base` 和逐文件 `updated-base`，按 `bridge-r3.paths` 的 49 项路径在内存重建差异，与 `bridge-r3.diff` 逐字节一致，SHA-256 `8a3cf7aa2f89963e2c874cdd75836d84ead17ee360750fac954a72820f242508`。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4
Checks: 已复核任务材料、check.jsonl 引用规范及逐项失败证据。隔离副本的 gofmt、node --check、Prettier、两套 TypeScript 类型检查、四个 Go 包的 go vet -tags=upstream 和定向 TestDSH、TestPackagedDSHBridges 通过。另启用真实 CLI 检查命令、配套与独立面板、全局同名插件、客户端切换及旧包迁移。用 rc.5 运行 TestDSHBridgeFollowCLI，回环模型收到三个工具，同一只读实例从 2.1 运行中推进到 2.1 完成、2.2 运行中，无旧投影。核对 go-bridge3、check-bridge3、bridge3-race、bridge-{full,compat,desktop}-r3、online-*-r2 和 combined-patch 日志，含在线与离线归档一致、前端 482 项通过及 3 项 Windows 条件跳过、兼容任务 F10 的 web 与 desktop 组合验证。未在 Windows 原生运行。本轮仅追加本审查记录，未修改源码、构建物、用户配置或任务状态。
Verdict: green
