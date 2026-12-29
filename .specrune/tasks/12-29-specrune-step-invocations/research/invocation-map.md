---
status: VERIFIED
sources:
  - path: src/client/model/library.ts
    lines: 89-166
  - path: src/sources/specrune/signals.ts
    lines: 346-365
  - path: src/sources/specrune/steps.ts
    lines: 83-105
  - path: tests/host/stepSignals.spec.ts
    lines: 576-596
  - path: tests/host/workflowSteps.spec.ts
    lines: 492-539
  - path: .specrune/workflow.md
    lines: 139-477
  - path: .specrune/config.yaml
    lines: 113-128
  - path: ~/.codex/agents/specrune-research.toml
    lines: 1-6
  - path: ~/.codex/agents/specrune-implement.toml
    lines: 1-8
  - path: ~/.codex/agents/specrune-check.toml
    lines: 1-8
  - path: ~/.agents/skills/specrune-review/SKILL.md
    lines: 87-91
  - path: ~/.agents/skills/specrune-finish-work/SKILL.md
    lines: 2-75
  - path: ../SpecRune/plugins/dsh/cordis.patch.yml
    lines: 14-32
  - path: ../SpecRune/plugins/dsh/agents/specrune-implement.md
    lines: 14-18
  - path: ../SpecRune/plugins/dsh/agents/specrune-research.md
    lines: 10-20
  - path: ../SpecRune/plugins/dsh/skills/specrune-workflow-canvas/SKILL.md
    lines: 41-64
  - path: ../SpecRune/core/internal/cli/codex_hook.go
    lines: 123-143
  - path: ../SpecRune/core/internal/cli/dispatch.go
    lines: 197-213
  - path: ../SpecRune/core/internal/specrune/config.go
    lines: 115-153
  - path: ../SpecRune/core/internal/specrune/dispatch_mode_test.go
    lines: 101-119
  - path: ../SpecRune/core/internal/specrune/scaffold.go
    lines: 581-640
  - path: ../SpecRune/core/internal/specrune/assets/skills/specrune-review/SKILL.md
    lines: 86-92
  - path: ../SpecRune/core/internal/specrune/assets/skills/specrune-break-loop/SKILL.md
    lines: 2-11
  - path: ../SpecRune/core/internal/specrune/assets/skills/specrune-brainstorm/references/codex-dispatch.md
    lines: 3-29
revision: cab44a42628a2d142230e588fb6fa1b487190f52
---

# 标准步骤的调用与条件

本仓库的预设和 CLI 见 `library.ts:89–166`。历史识别见 `signals.ts:346–365`、`steps.ts:83–105` 及 `stepSignals.spec.ts:576–596`、`workflowSteps.spec.ts:492–539`。下表描述标准流程中的分工，不证明某次运行已调用。相邻 SpecRune 版本为 `f15bff64b4f3ae4791300cf018ba537998e8f0bc`。工作区的 workflow、config 和本机安装文件独立于本仓库提交。

| 步骤 | 常规动作及条件 | 本仓库 workflow.md |
|---|---|---|
| 1.0 | 创建任务用 `specrune task create` | 278–291 |
| 1.1 | `specrune-brainstorm` 澄清需求，写验收标准 | 139–144、293–310 |
| 1.2 | 涉及至少五个文件、大型子系统、外部事实影响需求或阅读挤占上下文时按需调研。派发前用 `specrune dispatch <slug>` 记底单，`specrune_research` 调查并写报告 | 312–337 |
| 1.3 | `specrune task add-context` 配置清单，`specrune packages` 和 `specrune specs` 可查可用项 | 143、339–356 |
| 1.4 | 确认后用 `specrune task start` 激活 | 358–370 |
| 1.5 | 核对规划完成条件，无专属调用 | 372–376 |
| 2.1 | `specrune-before-dev` 读规范，`specrune_implement` 实现 | 167–208、380–388 |
| 2.2 | `specrune-review` 核对验收和问题记录，每轮用新的 `specrune_check` | 167–208、390–418 |
| 2.3 | 有待修问题时由 `specrune_implement` 修复，回 2.2 复审。派发实现代理时它还会加载 `specrune-before-dev` | 423–436 |
| 2.4 | 方向错误时回滚重规划，无专属调用 | 438–441 |
| 3.1 | 代价超预期、顽固或重复问题修复后，按需用 `specrune-break-loop` 复盘 | 445–449 |
| 3.2 | `specrune-update-spec` 核对规范，仅有可沉淀的新约定时改写 | 219–222、451–458 |
| 3.3 | `git commit` 提交代码与规范，无专属 SpecRune 调用 | 460–463 |
| 3.4 | 审查通过后 `specrune-finish-work` 核验并收尾。涉及 `specrune task finish`、`specrune session record`、`specrune task archive`，记录在归档前 | 172、465–478 |

## 适用边界

- 本机三个 Codex TOML 的 `name` 与 DSH 的 `toolName` 都用下划线，DSH 的 `provider` 用连字符（`cordis.patch.yml:14–32`）。内核 `codex_hook.go:123–143` 仅为实现和审查指定角色技能，调研没有同名技能。Codex 底单加 `--codex`，成功后另行启动代理（`dispatch.go:197–213`、`codex-dispatch.md:12–29`）。DSH 未收到导航时才用 `specrune context compile --role research` 补读（`specrune-research.md:10–20`）。
- `dispatch.mode` 默认 auto。research、implement、check 可分别覆盖，生效值为 inline 时主会话承担相应工作，第三阶段没有专属子代理（`config.yaml:113–128`、内核 `config.go:115–153`、`dispatch_mode_test.go:101–119`）。
- 仅本机安装的 `specrune-review/SKILL.md:91` 要求第三轮仍红时加载 `specrune-break-loop` 继续。仓库 `workflow.md:433–436` 和相邻内核 `specrune-review/SKILL.md:92` 要求停下交账本。故 2.3 没有固定复盘调用。3.1 的按需用途见内核 `specrune-break-loop/SKILL.md:2–11`。
- 3.4 本机 `specrune-finish-work/SKILL.md:49–75` 先记录再 finish，内核 `scaffold.go:630–640` 先 finish 再记录，均在归档前完成。DSH 画图指南 `specrune-workflow-canvas/SKILL.md:41–58` 给 1.0、1.3 分别点名 `specrune-next`、`specrune-before-dev`，标准工作流未要求这两步加载它们。
