# 符文星环

符文星环和经典是主窗口的两种外观。在工作台选择「符文星环」，原生窗口在过渡遮蔽时把同一个 WebView 移入全宽布局。保留经典侧栏状态，星环内的操作由功能菜单和悬浮面板承载。切换模式独立于桌面监控和工作流画布的主题。

## 维护两种外观

- 在 Workspace 内挂载一次管理、编辑或执行组件，入口经 performAction 分发。共用授权、项目库、执行状态和保存流程。星环背景保持挂载，打开面板暂停渲染，关闭面板先重新确认任务授权。
- 工具栏新增动作改 studio/commands.ts，两个渲染器读取同一份清单。新增页面补齐 pageNames、经典导航和 RingConsole 的图标。只给星环增加的组件样式限定在 data-ring-shell 下。
- 验收时从两种外观进入新功能，检查操作、禁用条件、返回位置和只读限制。修改共享入口需要同步更新 commands.spec.ts 和原生往返测试。

- RingHome 延迟加载本地模块，ShadowRoot 隔离渲染样式。scene/orbit 驱动镜头和 WebGL，monitor 管理任务选择、只读请求和生命周期，reader 管理各轮次。离开首页时停止计时器和渲染。
- surface 在插槽里挂载原版 WorkflowView 和任务文档。派生图的布局只在当前视图内暂存。业务写操作走工作台，星环读取端不支持通用文件读写。
- studio_ring 在 Go 侧核验项目和任务身份。工作流服务只在请求包含 ring 标记时返回详情和完整访问顺序。内部会话标识用于关联实际访次，不发给 WebView。
- 打开任务沿用 `task`，选中后用 `task-refresh` 复核。断线或 `unavailable` 时保留选择并遮住详情，丢弃旧对话。只有 `ready` 返回相同项目和任务，且步骤与访次仍匹配时，才重新读取对话。`missing` 或身份不一致会清空选择。无窗口回归见 `scene/monitorRefresh.spec.js`。
- 在 desktop 下运行 npm run check:go-studio。构建后在 macOS 的 native 目录下运行 go test -count=1 -tags=integration -run TestWKWebViewRing ./internal/webstudio，可用隔离的项目和会话验证入口、步骤、画布与返回。

## 来源与分发

渲染和环形面板改编自 [agent-display](https://github.com/cyberdaddyleo/agent-display) 的神经星环，替换了模拟数据源、交互面板及任务投影。相关材料按 [PolyForm Noncommercial 1.0.0 与随附条款](LICENSE.txt) 分发，单独适用其许可。构建会将完整条款复制到 runtime/SPECRUNE_RING_LICENSE.txt，界面提供离线阅读。

Required Notice: Copyright (c) 2026 赛博老爸
