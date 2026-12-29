# 步骤调用说明验收

核对基线 `cab44a42628a2d142230e588fb6fa1b487190f52` 与独立复审的代码树 `d8097a55e6576406e10ccc09a3ec0a7cc2933a44`。业务改动、测试、规范和文档共 28 个路径。隔离副本来自基线存档和本次文件清单，逐个核对了新增、修改和删除。

## 五条验收结论

1. 需求探索显示 `brainstorm`，调研显示 `research`。本地 SpecRune 0.19.0-local.224.2 不识别 `specrune research` 子命令。调研详情标明 `specrune_research` 的职责，另列辅助命令 `specrune dispatch`、报告和派发底单路径。
2. 实现列出 `specrune-before-dev` 和 `specrune_implement`，独立复审列出 `specrune-review` 和 `specrune_check`，修复以 `implement` 为主并说明准备工作。子代理说明保留主会话承担的条件。六个技能和三个子代理的完整名称通过了既有识别规则的测试。
3. 调试复盘、更新规范、记录与归档分别显示 `break-loop`、`update-spec`、`finish-work`。复盘按需触发。1.0、1.3、1.4、3.4 保留 CLI，3.4 另列三条命令。步骤库、编辑和展示卡均可查阅短名，悬停或读屏可获取全名与条件。
4. 无窗口 Chrome 在独立 DSH 夹具中核对中文暗色、英文亮色、长标题、窄窗和缩放。长标题按可用宽度省略，调用短名完整显示。复测时未再出现收尾标题和 CLI 重叠。星环以真实模板、样式和阅读组件接入模拟数据，跟随、推断历史、同号自定义各 14 步，共 42 项通过。推断依据、调用说明和实际产物分开展示。
5. 取 44 份归档任务配合相同的模拟访问记录生成完整图和历史图，每组识别到 352 个主要调用。将 1.2 改为自定义“备份数据库”后没有调研标记。该计数验证展示规则，不代表真实派发次数。基础步骤、示例、个人模板、添加、拷贝、编辑、保存重开和历史只读均有回归覆盖。调用说明未写入需求、执行提示或用户文件，没有更改调度和历史取证逻辑。

## 构建和测试

- 插件 `pnpm run build:types`、`pnpm run build`、`pnpm run typecheck`、`pnpm run lint` 通过。原有五条警告位于 `src/host/rpc/graph.ts` 和 `src/host/triggers/graphs.ts`。初次在隔离副本仅运行 build 时缺少发布声明，补齐 build:types 后再次运行全部 175 份测试，1,492 项通过，其中打包守卫 19 项。
- 桌面前端和宿主类型检查通过。标记数据由共享模型提供，宿主无需加载组件样式。桌面 70 份测试，654 项通过，8 项按 Windows 或真实 Codex 环境条件跳过。
- 隔离运行 `tests/cdp-ui.mjs` 的 34 项交互全部通过。中英文截图使用 `tests/docs-shots.mjs library` 生成，确认最后一步和「我的步骤」均可见。文档站构建 83 页。
- `npm run package:go-studio -- macos_arm64` 通过。macOS arm64 应用为本地临时签名。`TestDesktopInstallFromKit` 和 `TestDesktopReceiptUpgrade` 在临时环境通过。压缩、解压后用 `codesign --verify --deep --strict` 校验，逐文件核对原包、解压包和打包输入中的界面资源。未启动、退出或替换日常 App。
- 首轮独立复审无发现。任务上下文、规范引用和差异检查通过。

## 大图性能

场景为 400 张卡和 671 条线。改动前取上一任务 `12-29-specrune-command-labels/verification.md` 的改动后结果，已核对该代码版本与本次基线的业务和测试文件相同。本次在无窗口环境运行两次 `tests/perf/canvas-scenarios.mjs` 和两次 `tests/perf/bench-model.ts`，下表为两次结果的均值。切图时间受机器负载影响。

| 场景 | 基线 | 本次 |
| --- | ---: | ---: |
| 整理排版 | 316.38 ms | 325.82 ms |
| 拖动一帧走线 | 1.63 ms | 1.68 ms |
| 切到大图 | 373 ms | 405 ms |
| 切到展示模式 | 1,345.5 ms | 1,355 ms |

两次切到大图分别为 364 ms 和 446 ms。均值比上次增加 32 ms。普通平移、缩小后平移和展示平移的元素增删均为 0。模板与实例各输入 30 字时，帧间隔第 90 百分位为 16.7 ms，最长按键间隔为 24 ms，与基线一致。
