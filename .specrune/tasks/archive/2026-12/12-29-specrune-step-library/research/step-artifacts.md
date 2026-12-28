---
status: VERIFIED
sources:
  - path: ../SpecRune/.worktrees/goal-review-224/.specrune/workflow.md
    lines: 54-113
  - path: ../SpecRune/.worktrees/goal-review-224/.specrune/workflow.md
    lines: 270-507
  - path: ../SpecRune/.worktrees/goal-review-224/core/internal/specrune/store.go
    lines: 131-163
  - path: ../SpecRune/.worktrees/goal-review-224/core/internal/specrune/store.go
    lines: 564-589
  - path: ../SpecRune/.worktrees/goal-review-224/core/internal/specrune/store.go
    lines: 689-748
  - path: ../SpecRune/.worktrees/goal-review-224/core/internal/specrune/store.go
    lines: 1036-1043
  - path: ../SpecRune/.worktrees/goal-review-224/core/internal/specrune/ops.go
    lines: 16-49
  - path: ../SpecRune/.worktrees/goal-review-224/core/internal/specrune/taskdoc.go
    lines: 15-24
  - path: ../SpecRune/.worktrees/goal-review-224/core/internal/specrune/assets/skills/specrune-brainstorm/SKILL.md
    lines: 76-81
  - path: ../SpecRune/.worktrees/goal-review-224/core/internal/specrune/assets/skills/specrune-break-loop/SKILL.md
    lines: 46-53
  - path: ../SpecRune/.worktrees/goal-review-224/plugins/codex/agents/specrune-research.toml
    lines: 24-26
  - path: .specrune/workflow.md
    lines: 390-478
  - path: src/client/model/library.ts
    lines: 38-177
revision: d1c32a80b2d81386ea039273a204002578ad8bcf
---

# SpecRune 默认任务流的 14 步

隔离 HOME 和临时 Git 仓库中，`specrune v0.19.0-local.224.2` 初始化的工作流与本机 SpecRune 上述版本的 `.specrune/workflow.md` 逐字相同。表中行号对应这份新版文件。文件名默认相对 `.specrune/tasks/<MM-DD-slug>/`。在线追踪的任务正文由关联 issue 的 prd、design、implement 分节承载（`taskdoc.go:15-24`）。

| 步骤 | 实际写入或操作 | 引用及条件 | 行号 |
| --- | --- | --- | --- |
| 1.0 创建任务 | 新建 `task.json` 和本地 `prd.md` 骨架 | 检测到子代理平台目录才预建空的 `implement.jsonl`、`check.jsonl`。有会话身份时可绑定 | 54–71、272–285 |
| 1.1 需求探索 | 更新 `prd.md`，写清需求和验收标准 | 有技术决策时编写 `design.md`，需要有序计划时编写 `implement.md` | 109–113、287–304 |
| 1.2 调研 | 按主题写带证据卡的 `research/<slug>.md` | 可选、可重复。派发前生成 `.dispatch/<slug>.json` 底单，报告供清单引用 | 306–331 |
| 1.3 配置上下文 | 创建或追加 `implement.jsonl`、`check.jsonl` | 引用规范和调研报告，逐行写路径及原因 | 68–71、333–350 |
| 1.4 激活任务 | 更新 `task.json` 状态与分支 | 有会话身份时写入或更新 `.specrune/.runtime/sessions/<context-key>.json` | 86–95、352–366 |
| 1.5 检查规划完成条件 | 只核对，无固定新文件 | 查 `prd.md` 验收条件、必要的 `design.md`、两份清单及激活状态 | 368–372 |
| 2.1 实现 | 修改项目代码，缺上下文时补 `implement.jsonl` | 读该清单、`prd.md` 及已有的 `design.md`、`implement.md`，无固定变更报告 | 376–384 |
| 2.2 独立复审 | 首轮建立 `review.md`，后续追加发现和结论 | 读任务材料、`check.jsonl` 和既有记录，先核验旧问题 | 386–424 |
| 2.3 修复并复审 | 修改代码，向同一 `review.md` 追加修复记录 | 改变运行行为的严重问题需附验证证据，回到 2.2 核实 | 426–439 |
| 2.4 回退 | 按需撤回错误改动，重新规划 | 无固定文件 | 441–444 |
| 3.1 调试复盘 | 按需记录根因和预防措施 | 无固定复盘文件，可落实到相关规范和回归测试 | 448–452 |
| 3.2 更新规范 | 按需修改 `.specrune/spec/` 下对应文档 | 先读目标规范。没有新增约定或失效条款时，在会话记录注明原因 | 454–470 |
| 3.3 提交并创建 PR | 一起提交代码与规范，无固定新文件 | 有远端且走 PR 流程时推送任务分支并开 PR，合并由用户决定 | 472–483 |
| 3.4 记录与归档 | 完成任务，更新 `task.json`，写 `.specrune/sessions/<id>.md`，整目录移入 `.specrune/tasks/archive/<YYYY-MM>/` | 先逐项核对 `prd.md`。归档清理会话指针，走 PR 流程时在合并前推送记录与归档提交 | 73–84、485–507 |

临时仓库实测 `task create --no-start` 在无平台目录时只建两份文件，增加 `.codex/` 后再建任务会多出两份零字节清单。两种情况下 `task add-context` 均成功写入清单（`store.go:131-163,564-589`、`ops.go:16-49`）。探索阶段的可选文档见 `specrune-brainstorm/SKILL.md:76-81`，报告命名见 `specrune-research.toml:24-26`，复盘见 `specrune-break-loop/SKILL.md:46-53`。

本仓库在派发版本 `30fd90d0` 使用的旧文档要求第三轮仍未通过时交回用户，3.3 只写提交，3.4 只写验收归档（`.specrune/workflow.md:420-436,460-478`）。新版第三轮仍未通过时改换策略继续复审，补充了 PR 和会话记录。侧栏旧预设的 `changes.md`、`fix-notes.md`、`research-notes.md` 和通用汇报来自 `src/client/model/library.ts:38-101,160-177`，新版默认任务流没有这些固定产物。
