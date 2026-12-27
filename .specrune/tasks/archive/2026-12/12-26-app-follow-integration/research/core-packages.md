# 内核能力、客户端入口与离线制品

| 证据 | 取值 |
| --- | --- |
| 状态 | VERIFIED，2026-12-27，本地 macOS arm64。仅覆盖源码、离线打包、CLI 与隔离的脚本模型 |
| 上游 | SpecRune `14f3c97519ef98a1133852574b806a73b12bcc5c`，归档提交 `98fffd909f5e05e29229d1f320d15dcbe382e3ae`，两者的 core、plugins、npm、LICENSE 与协议说明一致 |
| 比较基准 | SpecRune `bd46f38ca9314e59270f06252b67c128f7c17ad7`，Workflow Lite `2ce46cd62f` 加同仓已验收的三个前置任务 |
| 依据 | 上游 `docs/workflow-receipts/{README,hosts}.md`、`core/internal/{cli/hookserve,specrune/workflow_goal}.go`、`npm/cli/lib/goal-{runner,control}.mjs`、`plugins/pi/src/extension.ts` 与 `plugins/opencode/src/plugin.ts`，本仓 [原生观察验证记录](../../12-26-app-host-evidence/verification.md) |
| 现场结果 | 按上游 `npm/stage.mjs` 分别使用两插件、全插件清单，从干净提交离线生成本地版 `0.18.1-local.16`。两次选出的相同八个归档逐字节相同。Go 1.27.3，Node 24.24.0，npm 11.20.0。上游没有对应正式发行标签 |

## 已验证与未验证的范围

- 上游 `12-26-pi-plugin-events` 与 `12-26-opencode-plugin-events` 归档中的 `0.18.1-local.12` 校验值均已在基准提交复现。标准样例 Pi 14 条、OpenCode 12 条，各含失败、指南与停止。第 2 条工具开始在绑定以前，第 4 条工具结束不能补算为新任务的成功。
- 内核 `workflowReceipts=1` 提供 `workflow.read`、`workflow.record`。受控前台还需 `goalWorkflow=1`。新上游同时具备两项。原基准没有后一项。新上游的 `session.context` 即使请求 stable 也会生成项目快照。读取侧使用 `workflow.read`，保持应用只读边界。
- 在真实 CLI 和本地脚本回复下运行两种前台命令，标准流程与 TDD 各按红灯、回修、二审绿灯、完成及归档推进。动作和阶段由有效前台操作确认，轮次与裁决来自账本。独立前台没有自动标记外部客户端为活跃。单纯的工具运行结果只有动作和状态。获取一份步骤指南不等于执行这一步。
- 活动信号只限尚未停止、有效期内、本次任务运行的绑定，过期上限 90 秒。需要区分插件安装、实际加载和有效活动。上游 Pi 和 OpenCode 都可能在任务首次绑定前发送 active，开始新回合时按会话核对。终态后迟来的工具结果不能恢复旧运行。项目停用标记、同名任务重建、工作树切换和未受信任的项目不能授予新的权限。
- 两端插件优先解析 `SPECRUNE_BIN` 和 PATH，随后才考虑安装时注入的二进制或项目记录。App 读取器只使用随包校验过的绝对路径。外部旧 CLI 可造成宿主已经安装但没有回执。安装成功与收到活动的提示有不同含义。
- 上游实测 Pi 1.6.0、OpenCode 2.6.7。Pi 的项目扩展需要用户信任。OpenCode 1.18.13 使用旧版 server 入口，可能以成功状态退出但没有加载新版 setup。以上为上游兼容记录，本仓端到端测试的版本和结果以本任务验收为准。

## 本地校验清单

仅用于核对上述八个实际生成的归档。Windows 与 Linux 二进制没有在目标机运行。

```text
62c6a5f80b46f23c48e14258b145252949f6e1ee3eb8d50f9affd9af063aa750  specrune-darwin-arm64-0.18.1-local.16.tgz
43b3776c734409fafeb7b4f0c27870f970238b7ce3b2e4e51e592c195b647b17  specrune-darwin-x64-0.18.1-local.16.tgz
e64c86e832c2242220f31164670b0dd1d8721adfcd3c438722224da78e8e71ef  specrune-linux-arm64-0.18.1-local.16.tgz
8c8fac29c37203122a11c0185e95d264537be124353cb3bc185d98bd9b2cadde  specrune-linux-x64-0.18.1-local.16.tgz
05ceb7f5cd0502593ae2a1b166a0dab2bbe38ced2b3d86b6977e0efb0bb05d4e  specrune-opencode-0.18.1-local.16.tgz
6a97500fc68bce316fe3fcff979d5b8e13cca914abb2137e685559f26f304006  specrune-pi-0.18.1-local.16.tgz
ca2aae2efd27d95552d1f5a897da79ec141d0b7da167b5adec3a323a0e2a5082  specrune-windows-arm64-0.18.1-local.16.tgz
d071f43fed6c96a213165bb376203031ad2ad1b6348a767b208d1ec8721cc018  specrune-windows-x64-0.18.1-local.16.tgz
```

## 受控前台的实际客户端实测

在独立临时仓库运行上游 `docs/goal-guard/hosts.py` 提供的合成任务与终端夹具，替换其脚本宿主。Pi 1.6.0 和 OpenCode 2.6.7 各通过了预览、实现、首审红灯、回修、二审绿灯、提交、完成与归档。两端都由包内前台依次启动真实客户端，四次提议请求全部到达本机回环兼容接口，工具数量为零。两端均不访问真人会话，不使用付费模型。提交和归档只发生在自动清理的临时仓库。

- 固定包版本、常规可执行文件与本地回环地址。Pi 使用独立 `PI_CODING_AGENT_DIR`，在 `settings.json` 指明默认提供方和模型。OpenCode 需将提供方、唯一允许的模型地址和默认模型写到测试专用的 `OPENCODE_CONFIG`。仅传 `OPENCODE_CONFIG_CONTENT` 会被上游用于限制工具的策略覆盖。
- 两次预览均成功且没有模型调用。上游终端脚本只收集以 reason 开头的单行 JSON 事件，预览输出为缩进 JSON。首次 Pi 探针对预览的返回事件数量预期有误，已纠正探针后按原包重跑。通过结果是独立内核可行性证据。另需验证从 App 安装的宿主插件真正加载、开始活动并为当前绑定提供心跳。

## 活动过期的独立验证

用上述两个真实客户端分别跑一次标准前台，读侧同时运行本仓第十七轮的 Go 观察器与打包服务。在未收到活动时看不到实时绑定，给同一会话写测试心跳后可见首轮红灯和第二轮绿灯。真实等待 90 秒到期会清掉活跃标志，恢复心跳后显示第二轮，停止和归档后均无活动。16 次读取逐次比对 .specrune 文件集合、内容和修改时间均相同。这里的心跳由夹具提供，完整联调须有客户端插件自己发出的活动。

## 核对中的上游变化

2026-12-27。所选提交为 `14f3c975`，与最新已归档的 `98fffd90` 在本次打包需要的文件上一致。另看过本地 `feature/goal-reliable-resume` 的在途改动。截至检查时，额外的 `goalRecheck` 随 `session.context` 返回，`workflow.read` 仍使用原始协议一窗口。两端插件的 src、工作流读取实现及协议说明与当前基准一致。该分支另外改动了 Goal 的前台命令、技能说明、测试和打包脚本。后续接续功能及其包资源未纳入这个版本。App 不能从评审通过推断其他步骤已执行或验收已重做，也不接管恢复或自动提交。

### 续跑分支归档后的实测

2026-12-27。独立分支归档为 `f3a68a432eb73dea8859579c8fbabaab44307877`。与功能提交 `4c56a2fc29f251c8e0d52abe94ff66d151d9ea01` 的 core 目录一致，上游称这一批测试包为 `0.18.1-local.17`。再次比较所选 `14f3c975`，工作流记录与读取实现、两个插件的 src 和协议文档一致。hook 上下文增加 `goalRecheck=1`。前台驱动增加交付依据与续跑检查，安装时也需要新的 `goal-plan.mjs`。独立接续能力不由 App 控制。

用上述功能提交的 core 源码和 Go 1.27.3 在隔离副本编译 CLI。旧 CLI 与当前打包的 macOS arm64 回执归档内容逐字节一致。通过测试覆盖层分别在 Pi、OpenCode 的临时任务中执行真实的守卫授权、实现、评审及账本写入，再对下一步为 commit 的任务执行收尾 recheck。两套 CLI 分别在复验前、复验中和确认后请求 `workflow.read`，三个阶段的 v1 响应逐字节相同，序号为 6。App 的实际严格解码和窗口合并均通过，2.2 只有一次第一轮通过。内核 `TestGoalRecheck` 同轮通过。证据位于第二轮 `logs/core-17-{build,read-1}.log`、`observer/recheck.go` 及 `observer/read17.go`。

此对照验证收尾复验与读取兼容性。实际安装和宿主全流程仍使用 `.16` 测试包。这里没有安装 `.17` npm 包，不能据此承诺不同版本的前台续跑功能互通。
