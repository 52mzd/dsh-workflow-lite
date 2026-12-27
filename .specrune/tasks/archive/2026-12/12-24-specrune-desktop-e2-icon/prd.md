# 桌面应用更名为 SpecRune 并更换 E2 图标

## Goal

用户打开安装包、桌面应用或工作台时能看到选定的 E2 羽翼图标和 SpecRune 名称。

## Confirmed Facts

- native/nsgo.yaml:1 注册原生应用的名称与图标。native/assets/export-icons.sh:4 从 Icon Composer 文件生成浅色、深色图。
- native/internal/webstudio/chrome.go:176 与 native/internal/webstudio/window.go:55 分别设置侧栏和窗口名称。
- desktop/src-tauri/tauri.conf.json:3 和 desktop/src-tauri/tauri.macos.conf.json:7 维护 Tauri 的名称和窗口标题。
- desktop/scripts/macos-bundle.mjs:25 在同一目录由名称推导 App 和 ZIP 的路径，现有两种打包产物需要分开。
- desktop/src/workflow/studio/WorkbenchHome.tsx:152 未打开工作区时显示软件名称。

## Requirements

- 复用用户选定的 E2 黄金比例版原始图层和颜色。原生和 Tauri 构建使用同一图案。
- 桌面软件名统一使用 SpecRune，涵盖窗口、菜单、工作台空状态、错误提示、可见版本名和打包。保留真实项目和工作流名称。
- 保持每种构建现有的应用标识和数据路径，避免同名打包覆盖。

## Deliverables

- 原生和辅助桌面构建的图标、名称、对应脚本和说明。
- 可验证的本机 macOS 原生应用。

## Acceptance Criteria

- [x] 原生 App 名称、窗口、菜单、工作台缺省名称为 SpecRune，不同项目仍显示自己的目录名。
- [x] 内置浅色和深色图标可由 E2 源文件生成，macOS 应用图标资源完整。
- [x] Tauri 和实验版脚本输出互不冲突，应用标识与原值一致。
- [x] 相关测试通过，原生 macOS 包通过本地签名校验。

## Out of Scope

不改上游 Workflow Lite 插件、协议、项目数据、用户配置或已有的安装。不重画 E2 图案。

## Open Questions

无。
