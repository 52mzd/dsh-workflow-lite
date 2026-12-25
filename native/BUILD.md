# 构建 SpecRune 桌面版与同步上游 Workflow Lite

在完整仓库中开发，保留根目录的 `src/`、`desktop/` 和 `native/`。准备 Go 1.27.5、Node.js 24 或更高版本和 npm。NSGo CLI 使用 [go.mod](go.mod) 固定的 v0.7.0。打包还需要 curl 和 tar，Linux 主机打包 Windows 时需要 unzip。macOS 构建需要 Xcode Command Line Tools。

## 首次启动

从仓库根目录安装桌面工作区已有的依赖。

```sh
cd desktop
npm ci
cd ../native
make run
```

`make run` 先构建原版 WebView 页面和工作流服务，再启动 Go。也可在 `desktop/` 运行 `npm run build:go-studio`，随后在 `native/` 运行 `go run .`。源码模式使用本机 Node，打包版使用随程序附带的 Node。只改 Go 时无需重建前端。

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

## 节日开屏

正式桌面程序按本机日期播放《恭贺新年》。每年 12 月 25、26 日合计前三次冷启动播放，1 月 1 日独立计算前三次。两段日期沿用各自的启动记录，升级不重置次数。其余日期和各时段第四次起直接进入工作区。唤回已隐藏的窗口、切换外观和项目都不占用次数。

按任意普通键或点击即可进入，播完停在贺图。系统开启减少动态效果或视频无法解码时显示当期静态贺图。没有可用媒体时直接进入。次数按用户记录在配置目录的 `app.workflowlite.studio/holidays/<年份>/<节日>/`，保留旧版 `spring/` 记录，独立计数。

构建时仅从 `media/holidays/new-year/` 复制 `film.mp4` 与 `poster.jpg` 到 `.studio/holidays/new-year/`。圣诞影片暂时保留在源码仓库，不随应用分发。正式包的 `holidays/` 与 `ui/` 平级，供原生播放器离线读取。更新片源时同步替换对应的末帧贺图，保留 16:9 比例和内嵌音轨。

`make run` 是开发模式，跳过开屏。运行 `go test -count=1 -run '^TestSpring' ./internal/webstudio` 可以用模拟日期和临时目录检查次数、按键、转场和降级行为。验收实际播放器时使用 `make packages` 生成的程序，在对应节日用独立测试账户连续启动四次，每次用「退出」完全关闭。

## 同步 SpecRune 服务

在 `desktop/` 运行 `node scripts/specrune.mjs --check ../SpecRune`，核对插件文件和版本。升级时运行 `node scripts/specrune.mjs --sync ../SpecRune` 后再次检查，保留上游许可证。Go 桌面版打包服务端路由和私有管道适配器，项目界面在 `desktop/src/workflow/studio/` 中维护。构建会检查独立的插件页面没有混入 Go 版。

安装好本机 SpecRune CLI、Git 并完成 `make studio` 后，在 `native/` 运行 `WL_REAL_SPECRUNE=1 go test -tags=upstream ./internal/webstudio`，用临时目录验证项目创建、初始化和归档。macOS 可用 `go test -count=1 -tags=integration -run TestWKWebView ./internal/webstudio` 验证 WebView 内跨项目读取任务与归档文档。

## 同步上游

1. 在 `desktop/` 运行 `npm run upstream -- --fetch --check`。该命令获取 upstream/main、报告桌面依赖和试合并结果，不会替换工作区。省略 `--fetch` 时只使用本地引用。试合并只检查已提交的 HEAD。
2. 在独立分支合并所需的上游提交并检查冲突。若相关依赖版本有变化，核对桌面端的依赖声明和锁文件。无需把上游组件复制到 Go 项目。
3. 在 `desktop/` 运行 `npm run check:go-studio`。它会从当前源码重建前端和工作流服务，校验打包结果包含原版 WorkflowView、Canvas 和 RunView，运行前后端 TypeScript 检查、桌面测试与 Go 测试。测试覆盖项目扫描与切换、客户端设置、执行记录和三个桌面环境下模拟的原生搜索。macOS 另可在 `native/` 运行 `go test -count=1 -tags=integration ./internal/webstudio`，在独立目录中验证真实 WKWebView 的页面导航、编辑、保存、自动增加步骤、切换完整流程和跨客户端跟随。
4. 重新运行打包命令。每个构建都固定使用当时的源码版本，不从运行中的应用拉取远程代码。

桌面开发采用 [NSGo WebView](https://github.com/nsgo-dev/nsgo/blob/v0.7.0/docs/architecture/native-views.md)。`make web`、`make android`、`make ios-simulator`、`make ios` 构建独立的原生控件实验，未集成桌面服务。
