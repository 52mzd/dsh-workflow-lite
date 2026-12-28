# 步骤库验收记录

本次从 `30fd90d` 开始，程序提交为 `a3c799c`。核对默认工作流时使用 SpecRune `0.19.0-local.224.2`，上游版本和逐项依据见 [调研报告](research/step-artifacts.md)。本次只调整步骤库，保留工作台原有 CLI 与宿主版本。

## 验收结果

| 范围 | 实测结果 |
| --- | --- |
| 分组与标题 | 在隔离的中文页面复现旧版四个组和「创建任务」显示「不产出文件」。新版显示「基础」10 项、「specrune任务流步骤」14 项和「我的步骤」。英文标题为 SpecRune workflow steps。三组可分别折叠。旧偏好中已失效的常用组不会影响其他组。 |
| 文件与条件 | 逐个打开两种语言的 14 项，检查路径、条件和无固定产物的说明。创建任务列出 `task.json`、`prd.md` 和有条件预建的上下文清单。调研报告按主题命名。独立复审与修复均向 `review.md` 追加，候选结果与最终结论分开记录。末步列出会话记录和归档位置。 |
| 添加与复制 | 在中英文临时项目分别点击添加独立复审、实际拖入调研、右键快捷添加实现。每次经 `graph/load` 回读，节点总数依次为 1、2、3，均为步骤。复制配置上下文后保存为我的步骤，回读模板有两份清单提示，文件输出未设置。通用侦察和实现仍产生原有文件卡。 |
| 兼容与视图 | 1138 × 739 视口检查三组标题、14 个步骤标题和 14 个快捷入口的宽度，产物区域无横向溢出。普通、任务与旧版示例的中英文图数据逐一对照基线，六份一致。中英文说明和截图已同步。 |

## 验证环境与命令

- 使用 Node 24.24.0、pnpm 11.21.0。依次执行 `pnpm run build`、`pnpm run typecheck`、`pnpm run lint`、`pnpm test --maxWorkers=2 --minWorkers=1`。173 个文件 1420 项通过。改动涉及的 13 个前端和测试文件单独通过 Biome。全库仍有 5 条既有警告，位于 `src/host/rpc/graph.ts` 和 `src/host/triggers/graphs.ts`。
- 全库测试使用中文排序环境 `zh_CN.UTF-8` 和解析软链接后的临时目录。较早的检查遇到测试期间的文件变化、系统默认排序、临时目录软链接及已有触发器时间戳断言。最终按上述命令完整跑通，未修改相关主机实现或断言。
- 使用临时 HOME、私有无窗口浏览器、临时 DSH 数据和模拟模型执行 `tests/cdp-ui.mjs`，32 步通过。Chrome 帮助页会让测试页失焦，隔离脚本恢复唯一的本机测试页。删除动画另有一个失去 ID 的临时副本，布局检查同时比较已保存节点数和每个 ID。未关闭动画或跳过悬停断言。
- 在隔离副本执行桌面 `npm run specrune`、`npm run typecheck:host`、`tsc --noEmit` 和 `vitest run --maxWorkers=1 src/workflow workflow-host/taskExample.test.mjs workflow-host/delivery.test.mjs`。38 个文件 320 项通过。文档站完成 83 页构建。
- `tests/perf/bench-model.ts` 已在改动前后执行。另用 `tests/perf/canvas-scenarios.mjs --copies 16 --workflows 30` 前后各跑两次，400 张卡、671 条线。拖动、平移、模板和实例输入的帧间隔 p90 均为 16.7 ms。平移没有插拔节点。切换大图平均停稳时间从 291.5 ms 到 282 ms，打开列表从 93 ms 到 102 ms。两次样本仅用于排查明显退化。
- 在隔离构建目录用 `npm run package:go-studio -- macos_arm64` 生成 NSGo 验证包，解压后校验两份 arm64 可执行文件、应用签名、双语标题、产物文案和复审职责。使用本机临时签名，未经公证。未打开真实桌面窗口、安装应用、运行真实客户端、推送或发布。
- 程序包 `SpecRune-a3c799c-macOS-arm64.zip` 的 SHA-256 为 `35de625f1fc1c30d38787dfa5ba76aec6a6e8e61edb6ab769f1798bfbdbac6e3`。测试日志引用的临时目录在验收后清理。
