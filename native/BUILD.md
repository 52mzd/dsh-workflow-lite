# 构建 SpecRune 桌面版与同步上游 Workflow Lite

在完整仓库中开发，保留根目录的 `src/`、`desktop/` 和 `native/`。准备 Go 1.27.5、满足[根目录要求](../package.json)的 Node.js（建议 24.24.0）、pnpm 和 npm。NSGo CLI 使用 [go.mod](go.mod) 固定的 v0.7.0。打包还需要 curl 和 tar，Linux 主机打包 Windows 时需要 unzip。macOS 构建需要 Xcode Command Line Tools。

## 首次启动

从仓库根目录分别安装原版编辑器和桌面工作区的依赖。跳过根目录安装会导致共享源码无法解析依赖。

```sh
pnpm install --frozen-lockfile --ignore-scripts
cd desktop
npm ci
cd ../native
make run
```

`make run` 先构建原版 WebView 页面和工作流服务，再启动 Go。也可在 `desktop/` 运行 `npm run build:go-studio`，随后在 `native/` 运行 `go run .`。源码模式使用本机 Node，打包版使用随程序附带的 Node。只改 Go 时无需重建前端。

首次构建会下载[已锁定的基础资源和 pnpm](internal/hostkit/packages.json)，校验后缓存在 `.nsgo/hosts/`，后续构建会重新核对摘要。每个目标的 `panel/hostkit/` 包含目标平台的 CLI、Codex、Pi、OpenCode、两种 DSH 宿主桥和 pnpm，归档内保留上游许可证。用户选择在线时也只下载锁定的适配器版本。应用只为 DSH 子进程提供随包 Node.js 和本地 pnpm。Windows 还会从 `cmd/pnpm` 编译对应架构的启动器，避免批处理拆分路径参数。应用不修改系统 PATH。应用数据目录下的 `hosts/` 存有已登记的插件、Hooks 和 DSH 链接引用的程序，清理构建缓存时请保留。

### 为 Pi 与 OpenCode 准备回执包

工作台可选用 SpecRune 提交 `f495d2f2` 的本地版 `0.18.1-local.18`。完整提交号和 11 个归档的 SHA-512 在[资源锁](internal/hostkit/packages.json)的 `receipts` 中。此版尚未发布，构建不会联网获取它。

1. 已有离线包时，将 `WL_SPECRUNE_RECEIPT_PACKAGES` 指向原名归档所在的目录。每个目标需有 Pi、OpenCode 和对应平台的包，如 `specrune-darwin-arm64-0.18.1-local.18.tgz`。macOS 和 Linux 还需同版的 `specrune`、`specrune-codex`、`specrune-dsh-host`。跨平台打包需同时准备构建机和目标平台的归档。共享 Goal 资源与已发布的宿主安装器分开保存。
2. 未指定变量时，构建脚本查找 `native/.nsgo/hosts/0.18.1-local.18/`。可在 macOS 从仓库根目录运行以下命令。本地 SpecRune 仓库需有上述提交和父提交 `f3a68a43`。脚本在临时克隆中还原发行时的版本信息，使用 Go 1.27.3 编译六个平台 CLI，Go 1.27.1 构建 Codex Goal 资源。工具链和依赖应已缓存，脚本设置 `GOPROXY=off`。实测 Node.js 24.22.0、npm 11.19.1。用第二个参数指定不存在的新目录可保留旧缓存。

```sh
node desktop/scripts/go-hosts-prepare.mjs /path/to/SpecRune
(cd desktop && npm run build:go-studio)
```

显式目录优先。目录缺件、摘要不符或指定目录不可用时构建失败。未指定目录且没有本地版缓存时，仍可构建原版 `0.18.0`，Pi 和 OpenCode 只保留静态任务图和原有手动接力。打包后请检查 `panel/hostkit/receipt-version` 和 `panel/hostkit/receipts/`。应用会再次验证归档和解包后的文件。Codex 原生集成和两套 DSH 桥仍用原有安装包。明确选择在线安装 Pi 或 OpenCode 取得的是已发布的 `0.18.0`，不支持回执，也不能覆盖新版安装。

在 `native/` 中运行以下命令可验证工作台从写入任务绑定到接收活动回执的路径。测试仅使用临时用户目录和合成的活动事件。

```sh
WL_TEST_ENHANCED_PANEL="$PWD/.studio/panel" go test -count=1 -run TestPackagedTaskBindingAndFollow ./internal/webstudio
```

### 验证共享 Goal 查询与终端交接

在 `native/` 中使用已构建的增强包运行下列检查。四个共享驱动从独立的本地缓存加载，同代 CLI 只用于本次操作，不替换任何客户端插件。Windows 保留任务依赖与手动流程。

```sh
WL_TEST_ENHANCED_PANEL="$PWD/.studio/panel" go test -count=1 -p=1 ./internal/hostkit ./internal/sharedgoal ./internal/goalterm ./internal/webstudio
```

集成用例创建临时 Git 项目和独立的会话目录，检查归档前后的依赖、绑定身份、预览与运行状态。实际驱动在没有终端时必须拒绝启动。非空检查点、恢复和停止使用受控响应验证。终端包在独立伪终端中验证一次性交接与断开，打开系统终端的调用由替身接收。测试不会启动图形应用、提交到真实项目或向模型授权。

终端辅助入口与工作台使用同一可执行文件，打包时需要保留 `--studio-goal-terminal` 参数。它在初始化图形窗口前处理连接，只交接真实前台终端的标准流。共享驱动始终由工作台按照原工作区和已核实的客户端选择调用。启动与恢复不接受标准输入管道，无法自动确认。

## 交付桌面程序

从 `native/` 运行。程序目录位于 `dist/studio/`。macOS 产物为 `SpecRune-<版本>-macos_<架构>/SpecRune.app`。首次打包会下载指定架构的 Node.js 24.24.0 官方发行包，按[固定的校验值](../desktop/scripts/go-node.mjs)验证后在本机缓存。打包脚本只从发行包提取运行时和许可证。

| 命令 | 目标 |
| --- | --- |
| `make packages` | 当前平台与架构 |
| `make mac` | macOS Apple Silicon、Intel |
| `make windows` | Windows x64、ARM64 |
| `make linux` | Linux x64、ARM64 |
| `make files` | 上述六个桌面目标，需在 Mac 上运行 |

没有 Make 时可在 `desktop/` 运行 `npm run package:go-studio -- macos_arm64`，多个目标用逗号分隔。请随程序一起分发整个目录。单独运行 NSGo 的裸构建命令不会装配前端和服务。macOS 使用临时签名，未做公证。Windows 需要 WebView2，Linux 需要 NSGo 桌面依赖和 WebKitGTK 6.0。

[桌面构建任务](../.github/workflows/desktop.yml)在拉取请求中运行无窗口检查。手动运行时额外生成 macOS arm64、Windows x64 和 Linux x64 三个压缩包。各平台运行时和服务均随包提供。托管构建机默认使用已发布的宿主资源。

## 节日开屏

正式桌面程序按本机日期播放《恭贺新年》。每年 12 月 25、26 日合计前三次冷启动播放，1 月 1 日独立计算前三次。两段日期沿用各自的启动记录，升级不重置次数。其余日期和各时段第四次起直接进入工作区。托盘唤回、切换外观和项目都不占用次数。

按任意普通键或点击即可进入，播完停在贺图。系统开启减少动态效果或视频无法解码时显示当期静态贺图。没有可用媒体时直接进入。次数按用户记录在配置目录的 `app.workflowlite.studio/holidays/<年份>/<节日>/`，保留旧版 `spring/` 记录，独立计数。

构建时仅从 `media/holidays/new-year/` 复制 `film.mp4` 与 `poster.jpg` 到 `.studio/holidays/new-year/`。圣诞影片暂时保留在源码仓库，不随应用分发。正式包的 `holidays/` 与 `ui/` 平级，供原生播放器离线读取。更新片源时同步替换对应的末帧贺图，保留 16:9 比例和内嵌音轨。

`make run` 是开发模式，跳过开屏。运行 `go test -count=1 -run '^TestSpring' ./internal/webstudio` 可以用模拟日期和临时目录检查次数、按键、转场和降级行为。验收实际播放器时使用 `make packages` 生成的程序，在对应节日用独立测试账户连续启动四次，每次用「退出」完全关闭。

## Windows 主程序与桌面监控验收

Windows 以 NSGo 多窗口方式启动。应用在首次创建 WebView2 前为当前进程设置 `WEBVIEW2_DEFAULT_BACKGROUND_COLOR=00000000`，主工作台单独指定不透明底色。该变量可能由子进程继承，不写入系统设置。监控窗口复用 macOS 的星环页面、节点投影和手势处理。

主窗口请求系统 Acrylic。监控窗口的玻璃面板由 NSGo 绘制，依赖图形后端的混合能力，与 macOS 原生材质有差异。窗口启动时会用一张离屏小图检查叠加效果，不读取桌面。若混合异常，使用中性半透明面板和可复用光点纹理。启用高对比度时检查实色面板和文本对比度。

主程序的经典工作台和完整符文星环共用项目、编辑器与命令。星环优先使用 WebGL，显卡或系统策略不支持时使用 Canvas 2D 绘制同一份点、线和文字，保留旋转、缩放和点选，省略辉光后处理。打开其他页面或流程图超过 1.5 秒会释放星环的临时绘图缓冲，回到星环时重新生成。桌面监控有独立的透明窗口与降级路径。

主窗口运行中若丢失 WebGL 上下文，先等待 3 秒。期间恢复时沿用原画布并按最新窗口尺寸重绘。超过 3 秒且 Canvas 2D 可用时，本次星环改用软件绘制，保留镜头、已选步骤和暂停状态。再次进入星环会重新尝试 WebGL。验收时分别检查短暂丢失和持续丢失，确认恢复后只有一张星环画布，能继续旋转、打开流程图并返回。

在可见的 Windows 桌面完成 `make studio` 后，从 `native/` 运行以下命令。保留测试窗口在前台。两个检查各用一个独立的临时目录，无需打开个人项目或连接真实会话。

```sh
go test -count=1 -v -tags=integration -run '^TestWebView2Studio$' ./internal/webstudio
go test -count=1 -v -tags=integration -run '^TestWebView2Orbit$' ./internal/webstudio
```

也可在构建机设置目标 `GOOS=windows` 和 `GOARCH=amd64` 或 `arm64`，执行 `go test -c -trimpath -tags integration -o Verify-WebView2.exe ./internal/webstudio`。将它放到对应架构的 `SpecRune.exe` 旁，保留 `wl-node.exe` 和整个 `resources` 目录，在目标机运行以下命令。

```powershell
.\Verify-WebView2.exe -test.run=TestWebView2Studio -test.v -test.timeout=70s
.\Verify-WebView2.exe -test.run=TestWebView2Orbit -test.v -test.timeout=70s
```

主程序检查经典工作台、星环首帧、窄窗操作区、历史任务、文档、原版工作流图、项目管理和编辑器。返回星环时再次检查画面和步骤选择，最后退出到经典。输出中的 `first webgl frame` 或 `first canvas frame` 表示实际绘制路径。macOS 可用 `go test -count=1 -v -tags=integration -run '^TestWKWebViewStudio' ./internal/webstudio` 检查相同路径和禁用 WebGL 的场景。

要观察多次往返后的内存，在便携目录的命令提示符里运行以下命令。测试在同一窗口完成 8 轮，记录首次打开经典界面、每次返回和最后静置 15 秒后的结果。

```bat
set "WL_STUDIO_MEMORY=1"
Verify-WebView2.exe -test.run=TestWebView2Studio -test.v -test.timeout=210s
set "WL_STUDIO_MEMORY="
```

每条记录累加自检进程及其内置 Node 和 WebView2 子进程的[私有提交量](https://learn.microsoft.com/en-us/windows/win32/api/psapi/ns-psapi-process_memory_counters_ex)。该指标与物理内存、显存和 macOS 的内存占用口径不同。缺少子进程或无法读取计数器时会报样本不完整，不能按零计算。通过表示流程跑通且取得样本，是否持续增长需要结合多轮趋势判断。

监控检查星环预览、回溯中的项目和步骤刻字的投影与点选，并交替改变后方窗口的颜色，检查星环四角透明、中心可见。还需在正式应用中核对主工作台底色、主窗口关闭后继续监控、月相拖动与吸附、缩放与旋转、不同缩放比例下的定位，以及空白区域能否点击其他程序。

主程序和监控均依赖 WebView2 和 DirectComposition。若 WebView2 启动阶段超时，先检查运行时、图形驱动及远程桌面或兼容层的合成支持。此时网页尚未运行，Canvas 2D 也无法接管。交叉编译和浏览器截图无法验证 Windows 桌面合成。

要检查退出星环后任务文档和画布能否释放，在 `desktop/` 运行 `node tests/ring-memory.mjs 9222`，端口指向启用了 DevTools 的 Chrome。脚本在独立的浏览器上下文运行生产构建，加载后移除三个任务界面并执行垃圾回收。结果检查已退出的页面对象是否仍被引用，进程总内存和显存需要另行测量。

## 同步 SpecRune 服务

在 `desktop/` 运行 `npm run specrune`，核对随包的面板服务文件和版本。新版 SpecRune 已将面板从 DSH 插件移出。需要对比原始源码时，使用[面板记录](../desktop/panel/README.md)中指定的版本，执行 `npm run specrune -- --check /path/to/SpecRune`。升级时指定含该服务的源码目录，运行 `npm run specrune -- --sync /path/to/SpecRune` 后再次检查，保留上游许可证。Go 桌面版打包服务端路由和私有管道适配器，项目界面在 `desktop/src/workflow/studio/` 中维护。构建会检查工作台包含原版画布、项目管理及宿主安装界面。

Codex 安装器单独同步。在 `desktop/` 运行 `npm run specrune:codex -- --check ../../SpecRune` 对照源文件，用 `npm run specrune:codex -- --sync` 更新[本地快照](../desktop/panel/README.md#codex-本地安装)。项目模式和桌面版的 Goal 使用仓库内的快照，按目标平台编译 Goal。全局模式组合锁定的上游适配器和本地插件注册逻辑。Windows 仅打包基础宿主组件。

DSH 的任务管理服务保留在应用内部。DSH 客户端只链接宿主桥，无需再提供任务面板或进程内任务服务。旧的 Workflow Lite 订阅和历史投影可继续使用。

DSH 使用由应用构建的候选包，版本与源码提交见 [资源锁](internal/hostkit/packages.json)。内置构建和用户选择在线安装时，均校验 GitHub 归档，使用 [同一个打包器](internal/hostkit/dsh.go) 提取运行文件与许可证，再校验产物。两种候选包都不声明命令，也不包含旧版安装工具。当前候选包尚未发布到 npm。更新时需同时核对上游入口、工具协议、许可证、归档摘要和产物摘要，版本变化时使用独立缓存目录。

- DSH 0.3.0-rc.3 起使用新版工具协议。为保留其他配置仍在使用的旧目录，关闭启动时自动隔离旧安装的选项。
- DSH 0.2.x 及 0.3.0-rc.0 至 rc.2 使用旧工具协议的候选包，移除旧面板、面板跟随记录和旧安装命令。保留上游定位 CLI 的顺序。显式指定的程序优先，兼容包再查 PATH 和应用安装记录，新版先查相邻的平台包。
- 更换来源或客户端需重新预览。实际解析可能优先命中全局同名包，安装器先在独立的 SDK 配置中验证加载来源。全局或当前配置的补丁如果直接改写四项注册，装卸操作会暂停。pnpm 在装卸时也会清理其他命令链接，若命令目录有链接、特殊文件或可能被覆盖的脚本，或独立面板的声明与实际入口冲突，先在 DSH 中核对。命令中断时只回退本次可验证的登记与链接，核对操作日志中的备份位置后再试。

在 `native/` 完成 `make studio` 后，可在临时用户目录验证安装与卸载。设置 `WL_TEST_CODEX` 为实际 Codex CLI 的绝对路径，设置 `WL_REAL_DSH_PLUGIN` 为独立 DSH CLI 的绝对路径。桌面配置测试还需指定 `WL_REAL_DESKTOP_DSH_PLUGIN` 为 DeepSeek Harness Desktop 内置 CLI 的绝对路径。默认验证离线资源，另设 `WL_TEST_ONLINE=1` 和 `WL_DSH_PLUGIN_SOURCE=online` 以验证线上版本。

```sh
go test -count=1 -tags=upstream -run TestDesktopInstallFromKit ./internal/panel
export WL_DSH_PLUGIN_PANEL="$PWD/.studio/panel"
go test -count=1 -tags=upstream -run TestPackagedDSHBridges ./internal/hostkit
go test -count=1 -tags=upstream -run 'TestDSH.*CLI$' ./internal/webstudio
go test -count=1 -tags=upstream -run 'TestDSHFeedWithoutPanel|TestDSHHistoryCannotReplaceCodexCursor' ./internal/follow
```

SDK 验收只向本机模拟模型发送临时会话，检查模型收到的三个工具。`TestDSHBridgeFollowCLI` 需要 Git，在一次性仓库中执行任务绑定和两个步骤的指南命令，核对独立应用的只读实例。Web 和终端另查实际加载清单。桌面配置由 Electron 专用，命令行验收检查其已选组合包和实际链接。可将 `WL_REAL_DSH_PLUGIN` 单独设为桌面版命令行来验证其 SDK。另设 `WL_CONFLICT_DSH_PLUGIN` 指向会优先加载全局同名插件的 DSH，验证冲突时没有创建目标配置。用 `WL_OTHER_DSH_PLUGIN` 指定另一套客户端可检查切换后的安装状态和卸载。`TestDSHPreviousPackageCLI` 默认用测试包模拟旧版，也可给 `WL_ORIG_DSH_NPM` 指定已校验的 npm 0.18.0 包解压目录，复验原版命令脚本的确认、备份与更新。

安装好本机 SpecRune CLI、Git 并完成 `make studio` 后，在 `native/` 运行 `WL_REAL_SPECRUNE=1 go test -tags=upstream ./internal/webstudio`，用临时目录验证项目创建、初始化和归档。macOS 可用 `go test -count=1 -tags=integration -run TestWKWebView ./internal/webstudio` 验证 WebView 内跨项目读取任务与归档文档。

### 隔离验证四端接力与原会话续接

完成 `make studio` 后，在 `native/` 运行。请将路径改为要验证的 CLI 的绝对路径，确保 `PATH` 中可以找到 Node.js 和 SpecRune CLI。外部注入场景使用 OpenCode 2.x 和 Pi 的本地插件。

```sh
export WL_TEST_RELAY_PANEL="$PWD/.studio/panel"
export WL_DSH_PLUGIN_PANEL="$WL_TEST_RELAY_PANEL"
export WL_TEST_CODEX="$(command -v codex)" WL_REAL_DSH_PLUGIN="$(command -v dsh)"
export WL_TEST_OPENCODE="$(command -v opencode)" WL_TEST_PI="$(command -v pi)"
go test -count=1 -v -tags=upstream -timeout=8m ./internal/runner ./internal/webstudio \
  -run '^Test(InteractiveInstalledClients|InstalledRelayFromStudio|InstalledFourClientRelay|ExternalClientsFromShell|ExternalClientsConcurrent)$'
```

测试在一次性用户目录里启动实际客户端，模型只在本机响应，不需要线上密钥。检查每项输出，未提供客户端的场景会跳过。可另设 `WL_TEST_PI_EXTENSION` 指向扩展的 `extension.ts`，单独验证 Pi 启动和续接时的注入。DSH 安装目录旁的同名插件可能优先加载，遇到冲突请在独立的 CLI 安装目录复测。OpenCode 1.x 可单独运行前两项。四端以及外部启动的集成用例面向 macOS 和 Linux。

### 联调工作流回执

在装有回执包的应用中打开「设置 → 宿主安装」，选择「项目」或「全局」检查 Pi 和 OpenCode。已安装且文件匹配只证明受管文件和备用 CLI 一致。全局安装把备用 CLI 注入宿主文件。项目安装把它写在本机的 `.specrune/.state/plugins/`，项目扩展保留可跨机器使用的模板。插件优先使用客户端进程的 `SPECRUNE_BIN`，其次查找 PATH，再使用备用 CLI。请在启动客户端的同一环境核对这两项及 `specrune version`。自定义插件目录或原生包应通过原安装入口管理，避免两份同时加载。

1. 确认 Pi 已信任该项目，OpenCode 支持新版 `setup` 入口。上游验证过 Pi 1.6.0 和 OpenCode 2.6.7。OpenCode 1.18.13 即使正常退出也可能没有加载插件。
2. 在已启用的测试项目中临时设置 `SPECRUNE_PLUGIN_DEBUG=1`，重启客户端，发起一次对话，在本机核对「注入 STABLE」和「注入易变段」。随后关闭调试，不分享原始日志。项目根的 `.specrune-disabled` 会停用注入及上报。
3. 在同一主会话的 shell 工具里用 `specrune task start <任务>` 激活测试任务，另起一轮用 `specrune task current --json` 核对绑定。首次活动可能先于绑定。等本次绑定收到有效活动后再核对选图。普通工具成功或读取阶段指南都不能证明该步骤已完成。自动跟随仅用随包 CLI 的 `workflow.read` 核实进度。

完整应用的安装测试可在 `native/` 指定 `WL_TEST_RECEIPT_APP` 为 macOS 应用包的绝对路径，直接使用包内 Node、面板和安装归档，无需启动窗口。未指定时使用 `.studio`。仅旧包的构建跳过升级测试。实际客户端是否加载需要另行验证。

```sh
WL_TEST_RECEIPT_APP=/path/to/SpecRune.app go test -count=1 -tags=upstream -v \
  -run '^TestDesktop(InstallFromKit|ReceiptUpgrade)$' ./internal/panel
```

在 `desktop/` 运行 `npm run build:host` 后，进入 `native/` 执行下面的命令。将示例路径替换为已核对来源且支持工作流回执 v1 的 SpecRune CLI 绝对路径。

```sh
WL_TEST_RECEIPTS_CLI=/path/to/specrune go test -count=1 -tags=upstream -v \
  ./internal/receipts ./internal/follow ./internal/webstudio ./internal/ring
```

未设置该变量时，依赖真实 CLI 的回执测试会跳过。测试在一次性目录中生成双会话绑定、写入合成宿主通知、校验窗口裁剪与损坏恢复，并检查派生实例。测试不连接用户会话，也不验证宿主是否已加载插件。应用运行时只使用校验过的随包 CLI，不读取此测试变量。

验证旧版降级时，沿用上一节的隔离目录、Pi 和 OpenCode 2.x。旧版测试显式选用同一面板中保留的 0.18.0 CLI 和两个插件。另跑以下用例，检查客户端实际切换到另一任务后，移除、更改或重建项目链接不会给原任务增加步骤。仅配置新版 CLI 或仅执行指南也不能证明阶段成功。

```sh
go test -count=1 -tags=upstream -v ./internal/webstudio -run '^TestLegacyTaskSwitchRemainsStatic$'
```

## 同步上游

1. 在 `desktop/` 运行 `npm run upstream -- --fetch --check`。该命令获取 upstream/main、报告桌面依赖和试合并结果，不会替换工作区。省略 `--fetch` 时只使用本地引用。试合并只检查已提交的 HEAD。
2. 在独立分支合并所需的上游提交并检查冲突。若相关依赖版本有变化，核对桌面端的依赖声明和锁文件。无需把上游组件复制到 Go 项目。
3. 在 `desktop/` 运行 `npm run check:go-studio`。它会从当前源码重建前端和工作流服务，校验打包结果包含原版 WorkflowView、Canvas 和 RunView，运行前后端 TypeScript 检查、桌面测试与 Go 测试。测试覆盖项目扫描与切换、客户端设置、执行记录和三个桌面环境下模拟的原生搜索。macOS 另可在 `native/` 运行 `go test -count=1 -tags=integration ./internal/webstudio`，在独立目录中验证真实 WKWebView 的页面导航、编辑、保存、自动增加步骤、切换完整流程和跨客户端跟随。
4. 重新运行打包命令。每个构建都固定使用当时的源码版本，不从运行中的应用拉取远程代码。

桌面开发采用 [NSGo WebView](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/docs/architecture/native-views.md)。`make web`、`make android`、`make ios-simulator`、`make ios` 构建独立的原生控件实验，未集成桌面服务。
