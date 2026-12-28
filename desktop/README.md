# SpecRune 桌面工作台

桌面应用的入口在 [native/](../native/README.md)。macOS、Windows 和 Linux 共用 NSGo 工作台。本目录提供原版 Workflow Lite 编辑器、符文星环、项目界面、工作流服务和宿主安装服务。

## 打开工作台

从[桌面构建任务](../.github/workflows/desktop.yml)手动构建后，下载并解压对应平台的压缩包。随包提供运行画布和项目服务所需的 Node.js。

| 平台 | 使用方式 |
| --- | --- |
| macOS Apple Silicon | 将 `SpecRune.app` 移至「应用程序」。此构建使用临时签名，未经公证。 |
| Windows x64 | 保留完整程序目录，运行 `SpecRune.exe`。系统需要 WebView2。 |
| Linux x64 | 保留完整程序目录和可执行权限。系统需要 NSGo 桌面运行环境和 WebKitGTK 6.0。 |

其他架构和离线资源的构建方法见[构建指南](../native/BUILD.md)。

1. 在「设置 → 本地客户端」确认 Codex、DSH、OpenCode 或 Pi 的路径。需要执行任务时，在对应客户端完成登录和模型配置。
2. 在「项目管理」选择工作区。进入「工作流」创建、编辑或导入工作流，在「SpecRune 任务」选择任务并关联到画布。
3. 预览计划后再执行，在确认框核对项目、客户端和模型。执行可能产生费用或修改工作区文件。需要把不同阶段交给不同客户端时，使用「多端接力」。

[会话跟随](../native/README.md#会话跟随)、[多端接力与审批](../native/README.md#多端接力与审批)、[桌面监控](../native/README.md#桌面监控)和[宿主安装](../native/README.md#宿主与-skills)均在同一工作台中使用。Pi 和 OpenCode 的自动跟随还需要[带回执组件的本地构建](../native/BUILD.md#为-pi-与-opencode-准备回执包)。普通构建保留静态任务图和手动接力。

## 迁移已有工作流

桌面工作台将资料保存在系统配置目录的 `app.workflowlite.studio` 下。DSH 插件与早期桌面版各自保存工作流库。安装工作台不会自动迁移或清除这些资料。

1. 在原应用中先「存为版本」，再从「工作流中心 → 工作流 → 导出」选择所需的版本、记忆和资源，下载 `.wflite.zip`。
2. 在工作台的「工作流中心 → 发现 → 选择文件」导入。核对资源路径，遇到同名工作流可「另存为新的」。
3. 检查工作区相对路径、外部脚本和客户端配置，再启用触发器。导出时勾选密钥会将明文写入包。客户端登录信息、历史会话和运行记录需单独保留。

## 开发与验证

从完整仓库根目录运行以下命令。准备工作和依赖版本见[首次启动](../native/BUILD.md#首次启动)。

```sh
pnpm install --frozen-lockfile --ignore-scripts
cd desktop
npm ci
npm run check:go-studio
```

`npm run build` 将工作台、独立监控页面及本地服务写入 `native/.studio/`。`npm run check:go-studio` 会重新构建，执行类型检查和无窗口测试。在 `native/` 运行 `make run` 启动开发版，`make packages` 生成当前平台的应用。

| 在本目录执行 | 用途 |
| --- | --- |
| `npm run upstream -- --fetch --check` | 获取上游主分支并试合并，检查工作台和监控页面的依赖，不替换工作区。 |
| `npm run upstream -- --verify` | 同时验证桌面工作台和上游插件。 |
| `npm run specrune` | 校验[项目服务的源文件和版本](panel/README.md)。传入源码目录可比对指定快照。 |
| `npm run dev` 后另开终端运行 `node tests/projects.mjs 9222` | 在独立测试浏览器中使用模拟数据验证项目列表、排序和分栏。 |
| `node tests/ring-memory.mjs 9222` | 在独立测试浏览器中检查星环退出后的内存释放。 |

浏览器测试需要单独的 Chrome 调试端口。工作台只通过应用内的本地页面访问原生服务。
