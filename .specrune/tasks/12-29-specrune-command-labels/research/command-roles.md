---
status: VERIFIED
sources:
  - path: src/client/model/library.ts
    lines: 90-116
  - path: src/client/i18n/library.ts
    lines: 150-230
  - path: .specrune/workflow.md
    lines: 132-226
  - path: .specrune/workflow.md
    lines: 267-478
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/cli/task.go#L104-L146
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/cli/dispatch.go#L197-L209
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/cli/cli.go#L256-L309
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/specrune/scaffold.go#L618-L645
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/specrune/assets/skills/specrune-break-loop/SKILL.md#L1-L11
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/specrune/assets/skills/specrune-finish-work/SKILL.md#L39-L80
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/cli/context.go#L236-L247
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/specrune/workflow.go#L136-L164
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/cli/workflow_runtime_source_test.go#L36-L53
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/.specrune/spec/plugins/workflow-lite-bridge.md#L11-L34
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/.specrune/spec/plugins/workflow-lite-bridge.md#L70-L78
revision: f6acbdc536098b4358ff2b4a01bef78ccb2c5e06
---

# 默认步骤与 SpecRune 指令

本机 `specrune --version` 为 `v0.19.0-local.224.2`。核对了根命令及 `task`、`dispatch`、`context`、`workflow` 的帮助。上游定位采用相邻仓库 `../SpecRune` 的 `f15bff64`，未假定它与安装包来自同一次构建。本项目的 `.specrune/workflow.md` 未受 Git 跟踪，核对时文件的 Git 对象哈希为 `43fc4ee8f5c1923617c3692dcaae68c93cad4edd`。

## 14 步核对

以下按命令是否直接完成该步的主要动作归类。由步骤职责可归纳出 **4 步有直接命令，1 步有专用准备命令**。这是对预设的分类，不能据此断言某次运行执行过这些命令。命令均省略前缀 `specrune` 和参数。步骤名称见 `src/client/model/library.ts:90-116` 和 `src/client/i18n/library.ts:150-230`，末列为本项目 `.specrune/workflow.md` 行号。

| 步骤 | 主要职责和命令 | 行号 |
|---|---|---|
| 1.0 创建任务 | CLI `task create` 创建任务 | 278–291 |
| 1.1 需求探索 | `specrune-brainstorm` 技能指导澄清与编写需求 | 141–142、293–310 |
| 1.2 调研 | research 子代理核实事实。CLI `dispatch` 只记录派发底单，Codex 用 `--codex` | 312–337 |
| 1.3 配置上下文 | CLI `task add-context` 写清单。`packages`、`specs` 协助选材 | 143、339–356 |
| 1.4 激活任务 | CLI `task start` 在确认后激活并绑定 | 358–370 |
| 1.5 检查规划完成条件 | 助手核对需求、设计、清单与激活状态。`task validate` 只校验清单 | 372–376 |
| 2.1 实现 | `specrune-before-dev` 技能与 implement 子代理 | 169、380–388 |
| 2.2 独立复审 | 新的 check 子代理按 `specrune-review` 审查，主会话确认结论 | 170、390–421 |
| 2.3 修复并复审 | implement 修复，回到 2.2 独立复核 | 171、423–436 |
| 2.4 回退 | 助手根据已确认范围回退并重新规划 | 438–441 |
| 3.1 调试复盘 | 助手按需复盘。`specrune-break-loop` 适用于顽固问题，当前步骤未强制指定技能 | 445–449 |
| 3.2 更新规范 | `specrune-update-spec` 技能。CLI `specs --check` 仅查规范引用 | 221–222、451–458 |
| 3.3 提交并创建 PR | 版本控制与按需创建 PR，未见 SpecRune 主命令 | 460–463 |
| 3.4 记录与归档 | 预设对应 CLI `task finish`、`session record`、`task archive`，具体安排见下 | 172、224、465–478 |

上游 `core/internal/cli/task.go:104-146` 说明任务命令范围，`dispatch.go:197-209` 说明底单，`cli.go:256-309` 区分上下文编译、规范检查和会话记录。项目指南第 177–209 行也允许部分或全部 2.1–2.3 在主会话完成。3.1 与复盘技能的关联来自上游 `specrune-break-loop/SKILL.md:1-11` 的适用条件。

## 收尾差异与接口

上游 `core/internal/specrune/scaffold.go:618-645` 和本仓库 `src/client/i18n/library.ts:219-230` 让 3.3 包含有条件的 PR，3.4 包含完成、记录、归档。本项目指南只在 3.3 写提交，在复审通过后提及 `task finish`，3.4 正文只列 `task archive`。上游 `specrune-finish-work/SKILL.md:39-80` 解释了先记录再归档的原因，归档会清除任务绑定。

在已核对的 CLI 和 `specrune-task` 服务中未见按步骤提供结构化命令的接口。`context --mode phase --step N.N` 读取项目指南的标题与正文，返回文本。依据见上游 `core/internal/cli/context.go:236-247`、`core/internal/specrune/workflow.go:136-164` 与 `core/internal/cli/workflow_runtime_source_test.go:36-53`。桥接契约 `.specrune/spec/plugins/workflow-lite-bridge.md:11-34,70-78` 只提供任务事实与变更订阅，步骤含义由消费者按项目判断。
