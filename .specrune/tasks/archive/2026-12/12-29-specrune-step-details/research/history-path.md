---
status: VERIFIED
sources:
  - path: SPECRUNE-BRIDGE.md
    lines: 28-36
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/.specrune/spec/plugins/workflow-lite-bridge.md#L42-L51
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/.specrune/spec/plugins/workflow-lite-bridge.md#L70-L78
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/.specrune/spec/sessions-memory.md#L200-L242
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/specrune/workflow.go#L136-L150
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/core/internal/specrune/workflow.go#L18-L25
  - path: https://github.com/52mzd/SpecRune/blob/f15bff64b4f3ae4791300cf018ba537998e8f0bc/.specrune/workflow.md#L278-L475
  - path: .specrune/spec/backend/desktop-sessions.md
    lines: 27-49
  - path: .specrune/tasks/archive/2026-12/12-29-specrune-step-request/prd.md
    lines: 12-16
  - path: .specrune/tasks/archive/2026-12/12-29-specrune-step-request/check.jsonl
    lines: 1-2
  - path: .specrune/tasks/archive/2026-12/12-29-specrune-step-request/implement.jsonl
    lines: 1-2
  - path: .specrune/tasks/archive/2026-12/12-29-specrune-step-request/research/original-prompt.md
    lines: 1-9
  - path: .specrune/sessions/20261229T033657-7143.md
    lines: 5-10
  - path: src/sources/specrune/signals.ts
    lines: 598-634
  - path: src/sources/specrune/steps.ts
    lines: 635-670
  - path: src/sources/specrune/projection.ts
    lines: 131-174
  - path: src/sources/specrune/projection.ts
    lines: 210-256
  - path: src/sources/specrune/projection.ts
    lines: 270-303
  - path: src/sources/specrune/cache.ts
    lines: 29-52
  - path: src/sources/specrune/stepDefinitions.ts
    lines: 31-50
  - path: https://github.com/52mzd/dsh-workflow-lite/blob/eb5cd5ab2a9064a248f55ad502b2b58d161e0e88/src/sources/specrune/stepDefinitions.ts#L31-L59
  - path: https://github.com/52mzd/dsh-workflow-lite/blob/eb5cd5ab2a9064a248f55ad502b2b58d161e0e88/desktop/workflow-host/taskDefinition.test.mjs#L97-L127
  - path: https://github.com/52mzd/dsh-workflow-lite/blob/eb5cd5ab2a9064a248f55ad502b2b58d161e0e88/src/sources/specrune/cache.ts#L49-L53
  - path: desktop/workflow-host/launcher.ts
    lines: 49-99
  - path: desktop/workflow-host/follow.ts
    lines: 162-177
  - path: desktop/workflow-host/follow.ts
    lines: 328-360
  - path: desktop/workflow-host/follow.ts
    lines: 416-449
  - path: desktop/workflow-host/follow.ts
    lines: 819-845
  - path: desktop/workflow-host/ring/canvas.ts
    lines: 11-33
  - path: desktop/workflow-host/ring/task.ts
    lines: 10-42
  - path: desktop/src/workflow/ring/scene/monitor.js
    lines: 673-699
  - path: desktop/src/workflow/goTasks.ts
    lines: 60-65
  - path: native/internal/webstudio/service.go
    lines: 118-143
  - path: native/internal/follow/workspace.go
    lines: 43-49
  - path: native/internal/follow/upstream.go
    lines: 237-255
  - path: native/internal/ring/records.go
    lines: 64-142
  - path: native/internal/ring/snapshot.go
    lines: 96-145
  - path: native/internal/follow/observed.go
    lines: 166-209
  - path: native/internal/evidence/scope.go
    lines: 47-116
  - path: native/internal/ring/service_test.go
    lines: 387-405
  - path: native/internal/ring/documents.go
    lines: 211-239
  - path: native/internal/follow/projection_history_test.go
    lines: 47-85
  - path: desktop/workflow-host/external.test.mjs
    lines: 492-589
  - path: desktop/workflow-host/ring.test.mjs
    lines: 291-309
  - path: tests/host/workflowSteps.spec.ts
    lines: 979-999
  - path: src/sources/specrune/restore.ts
    lines: 88-123
  - path: src/sources/specrune/task.ts
    lines: 173-185
  - path: native/internal/projection/README.md
    lines: 13-25
revision: c662add54e396dd3440b24751ffaee06c6684e5d
---

# 桌面历史步骤的来源和缺口

能复现的缺口发生在步骤解析和历史恢复。星环的列表直接遍历 `task.steps`，见 `desktop/src/workflow/ring/scene/monitor.js:673-699`。上游只提供任务身份、路径与阶段，归档目录可以继续读取。工作流定义和步骤证据由消费端组合。本地 `.specrune/workflow.md:278-475` 与上游版本逐字相同。以下仅检查项目内的归档、记录头和隔离的内存输入，未读取个人对话、启动界面或改写历史。无法据此断言用户看到的具体任务或它的各轮执行时间。

## 上一轮归档的实测

用 Node 直接调用 `launcherGraph`，选择 `12-29-specrune-step-request` 的真实归档路径和文件系统代次，关闭 live，隔离投影读取。未传原生会话时，完整定义有 14 步，历史图只有 1.1、1.3、2.2、3.4。前三项来自文档，末项是 finish 的预览。四项均为 pending，访问次数为零。见 `desktop/workflow-host/launcher.ts:49-99`、`ring/canvas.ts:11-33`、`src/sources/specrune/projection.ts:131-174`。

| 条件 | 可复现结果 |
|---|---|
| 真实归档的四条验收标准均为勾选状态，两份清单都有内容 | 给 `readObservedSteps` 一条隔离的启动事件，只得到 1.4。仅在内存里将勾选恢复为空框，即得到 1.4 和推断的 1.5。 |
| 同一归档保留 `research/original-prompt.md`，两份清单第 2 行都引用它 | 任务文档阅读器能找到报告，历史卡片的 `artifactEvidence` 只考虑需求、上下文和评审，缺少 1.2。派发单本身不能证明有报告或完成了执行。 |

在 `c662add` 下按 `git ls-tree -r --name-only` 列出已跟踪的归档目录，以每个目录的 `task.json` 计数。39 项均有已勾选验收项及两份非空清单，原 `inferCompletionCriteria` 命中 0 项。17 项保留非空调研报告。这是文档条件的统计，未检查各会话是否有 1.4 或 1.2 回执。现有 1.5 判定要求先有 1.4，且只匹配空框，还会跨小节取其他清单项。对中英文验收小节内的有效空框和已勾选框作同等处理，可以保留原来的启动、非占位内容及双清单限制。见 `signals.ts:614-634`、`steps.ts:647-654`、`tests/host/workflowSteps.spec.ts:979-999`。调研的文件范围见 `native/internal/ring/documents.go:211-239`，星环读取限制见 `desktop/workflow-host/ring/task.ts:10-42`。

## 已有步骤为什么会丢

- 已归档的 Codex 任务通常已清除绑定。本例的会话头保留任务名、平台和截止时间。星环按已登记项目、唯一任务、会话和时间上界恢复候选，再要求匹配的创建或激活操作。经典工作台的 `service.go:131` 经 `workspace.go:43-49`、`upstream.go:237-255` 只取绑定、仍有效的回执和 DSH 投影。缺少托管历史、当前绑定及投影时，该入口没有星环的会话头恢复步骤。关联会话只能作为查询候选，不能将头中的 Completed 当作所有步骤已执行。跨项目、重建同名目录、临时预览和截止时间后的操作仍须排除。
- `native/internal/evidence/scope.go:47-116` 能把指定任务的 `create --no-start --slug`、文档写入和上下文操作提取出来。`follow/observed.go:191-201` 仍会跳过首个匹配的普通创建或激活之前的全部事件。这能解释有明确目标的 1.0 和准备操作在此条件下消失。派发和无目标命令不能据此提前归属。
- 旧投影还有只保存在图里的步骤。按 `native/internal/follow/projection_history_test.go:47-85` 的形状在内存提供同代投影，图里为 1.0、1.2、2.1、2.3、3.3，步骤表仅有带时间的 2.1。对上述归档，直接传入完整投影的 `resolveSteps` 得到 8 卡。星环 `launcher.ts:61-72` 只转交步骤表，剩下 1.1、1.3、2.1、2.2。加入一条新的 1.4 后，`projection.ts:225` 也只使用步骤表取并集。工作台混合来源路径在 `follow.ts:819-833` 同样只传步骤表。这里缺少的是历史展示结构，不能为图中单独保留的编号填写执行时间或成功状态。

## 撤回差异及修复边界

`eb5cd5a` 与本次基线的 `signals.ts`、`steps.ts`、`projection.ts`、`follow.ts`、`records.go`、`observed.go` 没有差异。上述缺口早于撤回。撤回直接改变的是 `stepDefinitions.ts:31-50`。无标题、仅有标记、编号紧跟中文或标点的标题会丢失，后续 `follow.ts:177` 会过滤这些编号的真实证据。上游内核 `workflow.go:22,139-145` 只要求编号边界，首次匹配生效。旧测试覆盖 7.1 和 7.2 仅显示编号及重载。本仓库 14 条标题都完整，这处回归不能单独解释本例。

最小修复边界是保持按编号取首次定义和无标题编号显示，在 `resolveSteps` 统一保留投影图与记录的并集，并让合格的文档证据只补显示。现有 `follow.ts:353,444` 将实际状态单独传入，`restore.ts:108` 在无当前步骤时却把全部展示项送入 `followPatch`，后者在完成阶段会逐项标为 done。验证必须同时检查待执行状态、访问、流水、已走连线和真实记录，参见 `desktop/workflow-host/external.test.mjs:545-589`。恢复已结束的 Codex 调用另需沿用已有上界和归属检查，不能用文档代替它们。

判步规则变化需升 `SIGNALS_REV`。撤回前已用 7，当前为 6，下一未用值为 8。投影文件格式无需改动。共享逻辑同时进入 Go 嵌入包，生成和对照验证见 `native/internal/projection/README.md:13-25`。
