# 工作台与 SpecRune CLI 联调记录

2026-12-28 在 macOS arm64 上使用临时主目录、Git 仓库和独立构建副本。基础版为 `0.18.0`，增强版为 `0.18.1-local.18`（SpecRune `f495d2f2ac90`）。按 `task next` 依次完成绑定、查询和交接。三个子任务均已独立复审并归档，最后一次查询的就绪、阻塞和警告列表均为空。

## 三阶段核对

1. **绑定与回执**（`5abc55d`）。`TestPackagedTaskBindingAndFollow` 在 PATH 中另有旧程序时，用同一套内置 CLI 编译材料、绑定 Pi 和 OpenCode 会话并读取回执。绑定后尚无心跳时不跟随，收到有效活动后选中对应任务。旧绑定、错误来源、改绑和撤销另有回归覆盖。核对了两端 `local.16` 全局与项目安装的升级、卸载及保留改动，客户端是否已加载仍需单独确认。
2. **依赖与验收**（`dafe687`）。`TestSharedGoalDependencies` 核对 `task validate` 和父任务 `task next`。材料通过时仍可等待前置任务，前置完成归档后可就绪。Codex、DSH、Pi 和 OpenCode 的同版驱动均返回验收材料、必交文件、权限终点和轮次，`preview` 前后的 `status` 均为 `idle`，未触发验证脚本。项目切换、任务重建、改绑、资格失效及迟到回复均会使旧选择失效。临时预览不授予执行权限。
3. **终端交接**（`1bcd48a`）。经典和星环共用「依赖与 Goal」。默认到独立复审，0–2 次回修对应 1–3 轮复审，提交、完成和归档按选择核对。仅点击打开终端时请求唤起窗口，复制短期一次性命令是独立操作。四端实际驱动在无终端时均拒绝执行，在伪终端中均显示官方确认提示，断开后仍为 `idle`。启动和恢复保留本人确认。用受控状态及临时检查点核对恢复、停止、并发冲突和结果不明时不重发。归档在途且无法核实原绑定时只能回到原终端核对。

各阶段的详细证据见 `.specrune/tasks/archive/2026-12/` 下 `12-28-studio-cli-binding`、`12-28-studio-goal-status`、`12-28-studio-goal-hosts` 的 `verification.md`。

## 面板联调与回归

- 原可选测试假定初始化后已有任务。实测 `0.18.0` 自带引导任务，`local.18` 的 `task list --json` 返回 `tasks: null`，面板显示空列表。测试改用同一程序和隔离环境在临时仓库显式创建 `panel-verification`，加 `--no-start`，按标题定位后核对目录、PRD 正文及升级检查结果 `latest`。工作台的初始化行为不变。
- 在 `desktop/` 用 Node.js 24.22.0，分别设置临时 `HOME` 和 `TMPDIR`、`SPECRUNE_NO_UPDATE=1` 及指向 `local.18` 的 `WF_SPECRUNE`。`./node_modules/.bin/vitest run --maxWorkers=1 panel/host.test.mjs` 通过全部 36 项，Prettier 检查通过。另用 `0.18.0` 和 `0.18.1-local.16` 各跑可选用例，均通过。
- 父任务在独立副本使用 Node.js 24.24.0、同一 `WF_SPECRUNE` 和 `local.16` 离线包，执行 `vitest run --maxWorkers=1`。68 个文件共 642 项通过，8 项仅适用于 Windows 或需要真实 Codex，按条件跳过。Git 空白检查通过。
- 第三阶段独立副本的生产构建、主机及界面 TypeScript 检查、Go vet 与相关竞态检查通过。含上游测试的 Go 19 个包通过，797 项顶层用例通过，10 项受文件系统或客户端环境限制跳过。无增强包时另有 44 项通过，覆盖外部 CLI 降级、两套 DSH 桥、原会话托管和接力资格。增强包打包后 9 项集成用例通过，另复核改绑、会话忙闲及四端确认提示。
- macOS arm64、Linux x64、Windows x64 压缩包解压后与独立构建产物逐字节一致。三者各有 7 份基础归档，增强归档分别为 6、6、3 份。增强版标记和所有归档的 SHA-512 均符合 `native/internal/hostkit/packages.json`。Linux 和 Windows 仅交叉构建及静态核对，Windows 保留手动流程。

## 限制与回滚

未启动真实工作台、系统终端窗口或用户客户端，未输入确认码、调用真实模型或对用户运行执行停止。真实四客户端接力和系统窗口交互未做实机验收。未改动用户配置、上游或发布渠道。

需要回滚时依次撤回 `1bcd48a` 的终端交接、`dafe687` 的查询入口和 `5abc55d` 的绑定与资源选择，按需停在上一阶段。保留版本化缓存、用户配置、任务材料、会话和运行检查点。已交接的运行在原终端核实，不自动重试。
