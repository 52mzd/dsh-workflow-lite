---
status: VERIFIED
sources:
  - path: native/go.mod
    lines: 3-42
  - path: native/internal/webstudio/clients.go
    lines: 11-11
  - path: native/internal/webstudio/writer.go
    lines: 14-34
  - path: native/internal/runner/interactive_test.go
    lines: 16-25
  - path: native/internal/webstudio/execution_test.go
    lines: 46-46
  - path: desktop/nsgo/execution_test.go
    lines: 154-172
  - path: desktop/nsgo/main.go
    lines: 25-139
  - path: desktop/scripts/build-go-studio.mjs
    lines: 7-118
  - path: desktop/scripts/build-host.mjs
    lines: 9-44
  - path: desktop/scripts/go-hosts.mjs
    lines: 63-99
  - path: desktop/go.html
    lines: 11-11
  - path: desktop/index.html
    lines: 10-10
  - path: desktop/src/workflow/GoStudio.tsx
    lines: 28-28
  - path: desktop/src/shell.ts
    lines: 14-106
  - path: desktop/src/main.tsx
    lines: 58-75
  - path: desktop/src/workflow/OriginalView.tsx
    lines: 182-182
  - path: desktop/tests/browser.mjs
    lines: 10-32
  - path: desktop/src-tauri/Cargo.toml
    lines: 9-27
  - path: desktop/src-tauri/build.rs
    lines: 1-4
  - path: desktop/src-tauri/src/main.rs
    lines: 1-31
  - path: desktop/src-tauri/src/commands.rs
    lines: 133-155
  - path: desktop/src-tauri/src/storage.rs
    lines: 34-46
  - path: desktop/src-tauri/src/engine/tests.rs
    lines: 9-10
  - path: desktop/src-tauri/tauri.conf.json
    lines: 2-5
  - path: desktop/scripts/macos-bundle.mjs
    lines: 9-14
  - path: desktop/scripts/package-nsgo-macos.mjs
    lines: 102-149
  - path: desktop/panel/installer.mjs
    lines: 135-135
  - path: desktop/package.json
    lines: 7-41
  - path: desktop/scripts/upstream.mjs
    lines: 163-166
  - path: .github/workflows/desktop.yml
    lines: 3-69
revision: 2f712d81243570e616514d0cdfbaa9de80633cba
---

# 移除实验壳的依赖边界

## 已核实

- 原生工作台由 desktop/scripts/build-go-studio.mjs:7-70,90-118 构建。go.html:11 加载 GoStudio，monitor.html 独立构建。保留共用工作流界面、workflow-host、panel、vendor、离线包和主题生成。desktop/scripts/build-host.mjs:14-28 用 desktop 自身依赖打包。go-hosts.mjs:63-99 会读取缓存或下载校验宿主包。
- native/go.mod:6,42 通过本地替换引用 desktop/nsgo，native/internal/webstudio/clients.go:11 使用其中的 web 包。旧入口 desktop/nsgo/main.go:117-139 读取 dist/index.html，使用同一 web 包。desktop/index.html:10 加载 src/main.tsx。两个入口共用 desktop/src/shell.ts:14-106 的消息桥，GoStudio.tsx:28 直接导入它。
- desktop/src-tauri/src/main.rs:5-31 分开窗口与 stdio 两个入口。desktop/package.json:16-19 关闭默认特性编译旧 NSGo 宿主。desktop/nsgo/main.go:35-67 开发时找 target/nsgo/debug/workflow-lite，发布时调用 wl-host。保留旧入口就必须保留 stdio、命令、存储和运行引擎。commands.rs:135-155 限制工作区授权并定位两个本地服务，storage.rs:35-46 将偏好和锁分离。native/internal/webstudio/writer.go:14-34 仍使用 app.workflowlite.desktop 锁目录，旧入口偏好另存 app.workflowlite.nsgo。
- src-tauri/src/engine/fixtures/client.cjs 的四个读取点为 desktop/src-tauri/src/engine/tests.rs:10、desktop/nsgo/execution_test.go:172、native/internal/runner/interactive_test.go:25 和 native/internal/webstudio/execution_test.go:46。旧入口还在 execution_test.go:154 查找宿主。
- desktop/nsgo/main.go:82 和 desktop/scripts/package-nsgo-macos.mjs:102-149 使用 128x128.png，后者还取 icon.icns。macos-bundle.mjs:9-14 从 tauri.conf.json:3 取产品名 SpecRune。另有 desktop/src/main.tsx:58 引用的 icon.svg。旧打包清单缺少 panel/installer.mjs:135 动态加载的 host-ownership.mjs，原生清单已包含它。
- .github/workflows/desktop.yml:3-69 未覆盖 native 路径，仍打包并上传实验应用。desktop/scripts/upstream.mjs:166 另有 Cargo 校验。desktop/tests/browser.mjs:10-32 模拟旧事件接口。

## 建议

保留旧入口时，将独立 Rust 宿主及共用夹具迁出原路径，更新启动、测试、打包和校验路径。删除窗口模块、构建钩子及 Cargo.toml:9-19 的可选窗口依赖并刷新锁文件。去掉 main.tsx:75 和 OriginalView.tsx:182 的拖拽区，保留 shell.ts:21-23,77-81 的来源限制，浏览器模拟仅在测试中注入。CI 可沿用 package.json:14 的无界面工作台检查，另验独立宿主及 Go 入口。以上为源码调查，未运行构建、测试或应用。
