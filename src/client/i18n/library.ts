/**
 * dsh-workflow-lite — 步骤库文案：内置步骤、自定义步骤与它们的详情。
 *
 * 左侧步骤库的列表、预设提示词与起手步骤，以及单个步骤库条目的详情页。
 *
 * @module @xiaoso/dsh-workflow-lite/client/i18n/library
 */

/** 中文（默认）。 */
export const zh = {
  // ── 步骤库 ──────────────────────────────────────────────────
  'lib.title': '步骤库',
  'lib.hint': '拖到画布上使用',
  'lib.tasks': 'specrune任务流步骤',
  'lib.custom': '我的步骤',
  'lib.newCustom': '新建我的步骤',
  'lib.customEmpty': '点上面的「＋」新建一个，或选中画布上的步骤，点「存为我的步骤」。',
  'lib.broken': '模板文件有问题',
  'lib.noDescription': '还没写描述',
  'lib.blank': '空白步骤',
  'lib.blankDesc': '从零写提示词',
  'lib.collapse': '收起步骤库',
  'lib.basic': '基础',
  'lib.memory': '记忆',
  'lib.memoryDesc': '新建一条，或选已有的',
  'preset.scan.label': '侦察',
  'preset.scan.desc': '读代码，摸清现状',
  'preset.scan.prompt':
    '先把现状摸清楚：读相关代码/文档，把事实与假设分开列出来。\n不要修改任何文件。',
  'preset.scan.rule': '一份现状说明：关键文件路径、现状行为、可疑点；事实与假设分开写。',
  'preset.implement.label': '实现',
  'preset.implement.desc': '按计划动手改',
  'preset.implement.prompt': '按上游的计划实现。\n改完自己跑一遍验证命令并把结果贴出来。',
  'preset.implement.rule': '改动说明：改了哪些文件、为什么这么改、如何验证，附上验证命令的输出。',
  'preset.review.label': '审查',
  'preset.review.desc': '独立检查，给出通过与否',
  'preset.review.prompt':
    '独立审查上游的产出：不要信任作者的自我评价，直接看代码与运行结果。\n最后一行必须写 `VERDICT: pass` 或 `VERDICT: fail`。',
  'preset.review.rule': '问题清单（每条给出位置与理由）+ 明确结论。',
  'preset.fix.label': '修复',
  'preset.fix.desc': '按审查结论逐条修',
  'preset.fix.prompt': '按上游的审查结论逐条修复。\n不要顺手做审查里没提的重构。',
  'preset.fix.rule': '修复说明：逐条对应审查清单，写清改法与验证结果。',
  'starter.fixNote':
    '按 review.md 的问题清单逐条修复：修好的条目在原文件里打钩 [x]，修不了的在条目下写明原因；改法与验证结果写进 fix-notes.md。',
  'starter.recheckNote': '重新审查时对照 review.md 里的勾选与 fix-notes.md，逐条确认真的修好了。',
  'starter.askGoal': '这次要做什么？',
  'starter.askGoalHint': '一两句话说清目标和范围，侦察和实现都照着它来。',
  'starter.askGoalPlaceholder': '比如：给导出功能加上 CSV 格式',
  'starter.askStrict': '审查要多严格？',
  'starter.askStrictHint': '严格 = 小问题也记成未通过。',
  'starter.strict.loose': '宽松',
  'starter.strict.normal': '标准',
  'starter.strict.strict': '严格',
  'starter.rulesLabel': '团队约定',
  'starter.rulesDesc': '没连线：交给每一步',
  'starter.rulesText':
    '- 文档和说明用中文写\n- 改代码前先读懂相关测试，改完跑一遍\n- 不改公共接口；非改不可时在计划里写明原因',
  'starter.contextLabel': '项目资料',
  'starter.contextDesc': '侦察和实现时参考',
  'starter.contextSrc': '主要代码在这里，先看目录结构',
  'starter.contextReadme': '项目是做什么的、怎么跑起来',
  'starter.contextUrl': '提交信息按这个规范写',
  'starter.example.default': '默认流程',
  'starter.example.tasks': '任务流示例',
  'starter.tasks.prd': '任务 PRD',
  'starter.tasks.design': '设计文档',
  'starter.tasks.implement': '实施计划',
  'starter.tasks.review': '审查报告',
  'starter.tasks.resourceNote': '相对路径占位：把 <task> 换成实际任务目录',
  'starter.tasks.documentNote':
    '若路径中仍有占位符，先换成实际任务目录。先读已有文档，保留原文和历史记录。',
  'starter.tasks.createDesc': '复用关联任务，或准备新任务',
  'starter.tasks.createPrompt':
    '已关联任务时，先读已有资料，沿用当前任务，不另建任务或覆盖文档。未关联时，按本次目标和范围准备新任务的计划。',
  'starter.tasks.explorePrompt':
    '复用关联任务已有的需求、设计和实施计划，不覆盖已有文档。确认目标、范围和可验证的验收标准，按需补充缺失的内容。未关联时可在本次任务目录创建计划。',
  'starter.tasks.researchPrompt':
    '需要调研时，核对资料与现有实现，记录来源和取舍。否则继续下一步。',
  'starter.tasks.activatePrompt':
    '核对已有的任务关联。需要激活新任务时，先向用户说明目标和验收标准，得到确认后再激活。',
  'starter.tasks.reviewPrompt':
    '每轮都独立审查当前改动，先核实审查报告中未解决或已修复的问题，再按验收标准和规范复查。只追加审查记录，不修改代码。\n全部问题已处理且没有新增阻塞或重要问题时，最后一行写 `VERDICT: pass`，否则写 `VERDICT: fail`。',
  'starter.tasks.fixPrompt':
    '先核对审查轮数，默认上限为 3 轮。已达上限或无法继续时停止修改，说明原因，最后一行写 `VERDICT: fail`。否则逐项修复，在审查报告中追加修复记录和验证证据，保留问题待复核。修好后最后一行写 `VERDICT: pass`，交回独立审查。',
  'starter.tasks.rollbackDesc': '停止并报告，按要求回滚',
  'starter.tasks.rollbackPrompt':
    '停止执行，保留现有改动，向用户报告未解决的问题并等待指示。仅在用户明确要求回滚时，核对范围后撤回指定的改动，保留其他工作。',
  'starter.tasks.retroDesc': '按需复盘调试过程',
  'starter.tasks.retroPrompt': '按需复盘耗时的调试过程，记录根因和预防措施。无需复盘时直接继续。',
  'starter.tasks.specPrompt': '先读相关规范。只有新增可复用的契约或约定时才更新，避免重复。',
  'starter.tasks.commitDesc': '准备提交说明，按要求提交',
  'starter.tasks.commitPrompt':
    '核对本次改动及验证结果，拟写提交说明。仅在用户明确要求时才提交指定改动，不推送或发布。',
  'starter.tasks.reportPrompt':
    '逐项核对验收标准，汇总产物、验证证据、剩余风险和待用户决定的事项。不擅自完成或归档任务，不发布。',
  'preset.report.label': '汇总',
  'preset.report.desc': '写给人看的结论',
  'preset.report.prompt':
    '汇总本次的全部产出，给出人读的结论。\n产出：一段结论 + 关键证据；说清哪些已验、哪些未验、哪些是环境所限。',
  // 以下旧预设文案仍用于精确识别任务流示例。
  'preset.create-task.label': '创建任务',
  'preset.create-task.desc': '建任务目录与 prd 骨架',
  'preset.create-task.prompt': '建任务目录与 prd 骨架，写清目标与范围。',
  'preset.explore.label': '需求探索',
  'preset.explore.desc': '把需求问清楚，写下验收标准',
  'preset.explore.prompt':
    '把需求问清楚：目标、范围、不做什么，逐条写下可验证的验收标准。\n先别急着写方案或改代码。',
  'preset.research.label': '调研',
  'preset.research.desc': '查资料，定取舍',
  'preset.research.prompt': '查清这个问题的事实与可选做法：读文档、看现成实现，把取舍写清楚。',
  'preset.context.label': '配置上下文',
  'preset.context.desc': '挑规范与技能，定注入内容',
  'preset.context.prompt': '挑出这次要遵守的规范与要用的技能，写清哪些必须读、哪些不用。',
  'preset.activate.label': '激活任务',
  'preset.activate.desc': '把会话绑到这个任务上',
  'preset.activate.prompt': '确认当前会话绑定的任务，缺什么补什么。',
  'preset.criteria.label': '完成标准',
  'preset.criteria.desc': '写清验收条件',
  'preset.criteria.prompt': '写清这次怎么算完成：可验证的条件，逐条列出来。',
  'preset.rollback.label': '回滚',
  'preset.rollback.desc': '撤销这一步的改动',
  'preset.rollback.prompt': '把这一步的改动完整撤回，说明撤回了什么、为什么。',
  'preset.retrospective.label': '调试复盘',
  'preset.retrospective.desc': '把这次的问题归因',
  'preset.retrospective.prompt': '复盘这次卡住的地方：根因是什么、下次怎么避免。',
  'preset.spec-update.label': '更新规范',
  'preset.spec-update.desc': '把学到的写回规范',
  'preset.spec-update.prompt': '把这次学到的契约、约定或坑写进对应规范，别写进任务记录。',
  'preset.commit.label': '提交',
  'preset.commit.desc': '提交这一轮的改动',
  'preset.commit.prompt': '把这一轮的改动提交，写清提交信息。',
  'lib.input': '用户输入',
  'lib.inputDesc': '执行前问用户一个问题，填空或选项',
  'lib.resource': '资源',
  'lib.resourceDesc': '文件、文件夹、网址、Skill 或一段自定义提示词，连到步骤上',

  // ── 步骤库条目的详情 ────────────────────────────────────────
  'step.calls': 'SpecRune 调用说明',
  'step.callSkill': '技能',
  'step.callAgent': '子代理（Codex）',
  'step.callSkillTitle': '可调用的技能',
  'step.callAgentTitle': '可调用的子代理（Codex）',
  'step.callBrainstorm': '澄清需求和范围，写出可验证的验收标准。',
  'step.callResearch': '需要查证代码或外部资料时，按需调研并写报告。项目可指定由主会话调研。',
  'step.callBeforeDev': '动手前阅读任务材料和项目规范，明确改动范围。',
  'step.callImplement': '按计划实现并验证改动。项目可指定由主会话实现。',
  'step.callReview': '核对验收标准和规范，记录复审发现和候选结论。',
  'step.callCheck': '派发时每轮由新的子代理独立复审。项目也可指定由主会话复审。',
  'step.callFix': '有待修问题时，逐项修复并交回独立复审。项目可指定由主会话修复。',
  'step.callFixPrep': '派发修复任务时，实现子代理先阅读任务材料和项目规范。',
  'step.callBreakLoop': '调试耗时超出预期或问题反复出现时，按需复盘根因和预防措施。',
  'step.callUpdateSpec': '核对现有规范，仅在有新约定或条款失效时更新。',
  'step.callFinishWork': '复审通过后核对验收证据，归档前记录会话。',
  'step.cliLabel': 'SpecRune CLI 指令',
  'step.cliCommands': 'SpecRune 指令',
  'step.cliHelper': 'SpecRune 辅助指令',
  'step.cliCreate': '按标题、标识和交付说明创建任务。',
  'step.cliDispatch': '仅记录调研派发信息。Codex 使用 --codex 核对会话与任务的绑定。',
  'step.cliContext': '将规范或调研报告加入实现或检查清单。',
  'step.cliStart': '确认计划后，激活指定任务并绑定当前会话。',
  'step.cliFinish': '将当前任务标为已完成，保留会话绑定。',
  'step.cliRecord': '保存本次会话的工作记录。',
  'step.cliArchive': '归档指定任务，清理相关会话绑定。',
  'step.taskArtifacts': 'SpecRune 任务产物',
  'step.taskGuide': '项目流程见 .specrune/workflow.md',
  'step.taskPaths':
    '路径默认相对 .specrune/tasks/<MM-DD-slug>/，以 .specrune/ 开头的路径相对项目根目录。',
  'step.onlineDocs': '在线任务的需求、设计和计划见关联 issue。',
  'step.taskNote': '添加或复制时会保留产物说明，不会自动添加写入文件的资源卡。',
  'step.request': '需求',
  'step.requestPlaceholder': '这一步需要做什么？（可选）',
  'step.requestHint': '需求可留空，执行时会保留这一步的内置规则。',
  'step.copyRequest': '复制需求',
  'step.requestHeading': '用户需求',
  'taskPreset.create-task.label': '创建任务',
  'taskPreset.create-task.desc': '建立任务目录和需求骨架',
  'taskPreset.create-task.prompt':
    '核对目标和范围，复用已有任务。确需新建时，确认标题、任务标识和交付内容，再通过 SpecRune 创建。不要手动改写任务元数据。',
  'taskPreset.create-task.artifacts':
    'CLI 新建 `task.json` 和本地 `prd.md` 骨架。有会话身份时可绑定任务。\n仅在检测到子代理平台目录时预建空的 `implement.jsonl` 和 `check.jsonl`。',
  'taskPreset.explore.label': '需求探索',
  'taskPreset.explore.desc': '明确范围和验收标准',
  'taskPreset.explore.prompt':
    '对照现有代码和任务材料澄清需求，逐项确认范围、限制和验收标准，保留已有结论。',
  'taskPreset.explore.artifacts':
    '更新 `prd.md`，写明需求和可验证的验收标准。\n有技术决策时编写 `design.md`，需要有序计划时编写 `implement.md`。',
  'taskPreset.research.label': '调研',
  'taskPreset.research.desc': '按主题核实事实和来源',
  'taskPreset.research.prompt':
    '根据尚未确认的问题决定是否调研。逐一核实来源，在证据卡中注明结论状态、来源位置和对应版本。用实际主题标识替换占位符。',
  'taskPreset.research.artifacts':
    '按需调研，可重复。每个主题一份 `research/<slug>.md`，以证据卡开头，供上下文清单引用。\n派发前由 CLI 生成 `.dispatch/<slug>.json` 底单，不手动改写。',
  'taskPreset.context.label': '配置上下文',
  'taskPreset.context.desc': '整理实现和检查清单',
  'taskPreset.context.prompt':
    '为实现和检查分别筛选相关规范与调研报告，用 SpecRune 补充上下文。保留有效条目，不加入源代码路径。',
  'taskPreset.context.artifacts':
    'CLI 创建或追加 `implement.jsonl` 和 `check.jsonl`，每行一条，写明文件路径和引用原因。',
  'taskPreset.activate.label': '激活任务',
  'taskPreset.activate.desc': '确认计划并激活任务',
  'taskPreset.activate.prompt':
    '先向用户展示任务标识、目标和验收标准。仅在用户明确确认后，通过 SpecRune 激活指定任务。不手动改写任务状态或会话指针。',
  'taskPreset.activate.artifacts':
    'CLI 更新 `task.json` 的状态和分支。\n有会话身份时，CLI 创建或更新 `.specrune/.runtime/sessions/<context-key>.json`。',
  'taskPreset.criteria.label': '检查规划完成条件',
  'taskPreset.criteria.desc': '核对计划、清单和状态',
  'taskPreset.criteria.prompt': '只读核对规划是否完整。列出未满足的条件，缺项时返回规划阶段。',
  'taskPreset.criteria.artifacts':
    '无固定新文件。核对 `prd.md` 的验收标准、必要的 `design.md`、`implement.jsonl` 和 `check.jsonl` 的有效条目，以及任务激活状态。',
  'taskPreset.implement.label': '实现',
  'taskPreset.implement.desc': '按任务计划改代码并验证',
  'taskPreset.implement.prompt':
    '按任务约定的范围修改代码，运行相关检查，报告结果和剩余风险，不提交改动。',
  'taskPreset.implement.artifacts':
    '先读 `prd.md`、`implement.jsonl` 及已有的 `design.md` 和 `implement.md`。缺少上下文时由主会话通过 SpecRune 补充 `implement.jsonl`。无固定变更报告。',
  'taskPreset.review.label': '独立复审',
  'taskPreset.review.desc': '核实旧问题并独立检查',
  'taskPreset.review.prompt':
    '每轮独立复审。先核实旧问题，再按验收标准和规范检查改动，记录位置和证据，不修改代码。仅当旧问题已全部处理且无新增阻塞或重要问题时，才将本轮 Candidate 记为 green，否则记为 red。',
  'taskPreset.review.artifacts':
    '读取任务材料、`check.jsonl` 和已有记录。首轮新建 `review.md`，后续保留历史。\n复审者只追加本轮发现和 `Candidate: green|red`。主会话确认后写入最终 `Verdict: green|red`。',
  'taskPreset.fix.label': '修复并复审',
  'taskPreset.fix.desc': '修复问题并交回独立复审',
  'taskPreset.fix.prompt':
    '逐项修复未解决的问题，交回 2.2 独立核实，不自行关闭问题。连续三轮未通过时重新核对需求、规范和记录，调整方案后继续复审。',
  'taskPreset.fix.artifacts':
    '修改代码，在同一份 `review.md` 追加修复记录。改变运行行为的阻塞或重要问题需附验证证据。',
  'taskPreset.rollback.label': '回退',
  'taskPreset.rollback.desc': '确认回退范围并重新规划',
  'taskPreset.rollback.prompt':
    '方案有误时先说明原因和受影响范围。仅在用户明确要求并确认范围后撤回指定改动，保留其他工作，再重新规划。',
  'taskPreset.rollback.artifacts': '按需回退，无固定文件。',
  'taskPreset.retrospective.label': '调试复盘',
  'taskPreset.retrospective.desc': '查明根因和预防措施',
  'taskPreset.retrospective.prompt':
    '调试耗时超出预期时，回顾问题、根因和可行的预防措施。无需复盘时跳过。',
  'taskPreset.retrospective.artifacts': '无固定复盘文件。按需将结论落实到相关规范和回归测试中。',
  'taskPreset.spec-update.label': '更新规范',
  'taskPreset.spec-update.desc': '核对新增约定和失效条款',
  'taskPreset.spec-update.prompt':
    '先读目标规范，核实哪些约定可复用，哪些现有条款已失效，避免重复记录。',
  'taskPreset.spec-update.artifacts':
    '按需更新项目根目录下 `.specrune/spec/` 中的对应文档。没有新增约定或失效条款时，在会话记录中注明跳过原因。',
  'taskPreset.commit.label': '提交并创建 PR',
  'taskPreset.commit.desc': '核对改动和提交范围',
  'taskPreset.commit.prompt':
    '核对变更范围和验证结果，拟写提交与 PR 说明。仅在相应操作已获明确授权时才提交、推送任务分支或创建 PR。不得推送到基准分支，合并由用户决定。',
  'taskPreset.commit.artifacts':
    '代码与规范一起提交，无固定新文件。仅当有远端且采用 PR 流程时，才涉及推送任务分支和创建 PR。',
  'taskPreset.archive.label': '记录与归档',
  'taskPreset.archive.desc': '核对验收并归档任务',
  'taskPreset.archive.prompt':
    '逐项核对 prd.md 的验收标准和证据。仅在验收通过且获得明确授权后，通过 SpecRune 完成任务、记录会话并归档。不要手动改写内部记录、移动目录或擅自推送。',
  'taskPreset.archive.artifacts':
    'CLI 更新 `task.json`，写入 `.specrune/sessions/<id>.md`，清理相关会话指针，将整个任务目录移入 `.specrune/tasks/archive/<YYYY-MM>/`。\n采用 PR 流程时，合并前核对记录和归档提交是否已随任务分支推送。',
  'step.builtin': '内置',
  'step.mine': '我的步骤',
  'step.readonlyNote':
    '内置步骤不能修改。拖到画布上之后，那一份可以随意改；想要自己的版本，就复制成「我的步骤」。',
  'step.addToCanvas': '添加到画布',
  'step.copyToMine': '复制为我的步骤',
  'step.save': '保存',
  'step.saving': '保存中…',
  'step.unsaved': '未保存',
  'step.saved': '已保存',
  'step.created': '已创建',
  'step.deleted': '已删除',
  'step.delete': '删除这个步骤',
  'step.deleteConfirm': '删除后不可恢复',
  'step.deleteTitle': '删除「{name}」这个我的步骤？',
  'step.id': 'ID',
  'step.idHint': '拖到画布上时就是这个步骤的 ID，也是文件名：templates/nodes/<ID>.json。',
  'step.labelPlaceholder': '步骤名称',
  'step.loading': '读取中…',
  'step.newTitle': '新建我的步骤',
  'step.noFile': '不产出文件',
  'step.noOutput': '未声明产出',
} as const

/** 英文。键与 `zh` 同构，少一个键或多一个键都过不了类型检查。 */
export const en: Record<keyof typeof zh, string> = {
  // ── 步骤库 ──────────────────────────────────────────────────
  'lib.title': 'Step library',
  'lib.hint': 'Drag onto the canvas to use',
  'lib.tasks': 'SpecRune workflow steps',
  'lib.custom': 'My steps',
  'lib.newCustom': 'New step of my own',
  'lib.customEmpty':
    'Use the + above to create one, or select a step on the canvas and choose "Save to my steps".',
  'lib.broken': 'Template file has problems',
  'lib.noDescription': 'No description yet',
  'lib.blank': 'Blank step',
  'lib.blankDesc': 'Write a prompt from scratch',
  'lib.collapse': 'Collapse library',
  'lib.basic': 'Basics',
  'lib.memory': 'Memory',
  'lib.memoryDesc': 'New, or pick an existing one',
  'preset.scan.label': 'Recon',
  'preset.scan.desc': 'Read the code, map the current state',
  'preset.scan.prompt':
    'Establish the current state first: read the relevant code and docs, and list facts separately from assumptions.\nDo not modify any file.',
  'preset.scan.rule':
    'A state-of-play note: key file paths, current behaviour, suspicious spots; facts kept apart from assumptions.',
  'preset.implement.label': 'Implement',
  'preset.implement.desc': 'Make the changes per the plan',
  'preset.implement.prompt':
    'Implement per the upstream plan.\nRun the verification command yourself and paste the result.',
  'preset.implement.rule':
    'A change note: which files changed, why, and how to verify, with the verification output attached.',
  'preset.review.label': 'Review',
  'preset.review.desc': 'Check independently, give a verdict',
  'preset.review.prompt':
    "Review the upstream work independently: do not trust the author's self-assessment; read the code and run things yourself.\nThe last line must be `VERDICT: pass` or `VERDICT: fail`.",
  'preset.review.rule':
    'A problem list (each with location and reasoning) plus a clear conclusion.',
  'preset.fix.label': 'Fix',
  'preset.fix.desc': 'Fix each review finding',
  'preset.fix.prompt':
    'Fix each item from the upstream review.\nDo not refactor anything the review did not raise.',
  'preset.fix.rule':
    'A fix note mapping item by item to the review list, with the change and the verification result.',
  'starter.fixNote':
    'Fix review.md item by item: tick [x] each fixed item in the file itself and explain under any item you could not fix; record how you fixed and verified each one in fix-notes.md.',
  'starter.recheckNote':
    'When re-reviewing, check the ticks in review.md against fix-notes.md and confirm each fix for real.',
  'starter.askGoal': 'What should this run do?',
  'starter.askGoalHint':
    'One or two sentences on goal and scope; scouting and implementing follow it.',
  'starter.askGoalPlaceholder': 'e.g. add CSV to the export feature',
  'starter.askStrict': 'How strict should the review be?',
  'starter.askStrictHint': 'Strict = even small issues fail the review.',
  'starter.strict.loose': 'Lenient',
  'starter.strict.normal': 'Standard',
  'starter.strict.strict': 'Strict',
  'starter.rulesLabel': 'Team rules',
  'starter.rulesDesc': 'Not linked: handed to every step',
  'starter.rulesText':
    '- Write docs and notes in English\n- Read the related tests before changing code, run them afterwards\n- Do not change public interfaces; if you must, say why in the plan',
  'starter.contextLabel': 'Project context',
  'starter.contextDesc': 'Reference for scouting and implementing',
  'starter.contextSrc': 'Main code lives here; skim the layout first',
  'starter.contextReadme': 'What the project does and how to run it',
  'starter.contextUrl': 'Write commit messages to this spec',
  'starter.example.default': 'Default flow',
  'starter.example.tasks': 'Task flow example',
  'starter.tasks.prd': 'Task PRD',
  'starter.tasks.design': 'Design doc',
  'starter.tasks.implement': 'Implementation plan',
  'starter.tasks.review': 'Review report',
  'starter.tasks.resourceNote':
    'Relative-path placeholder: replace <task> with the real task folder',
  'starter.tasks.documentNote':
    'Replace any remaining path placeholder with the actual task folder. Read existing documents first and preserve their contents and history.',
  'starter.tasks.createDesc': 'Reuse the linked task or plan a new one',
  'starter.tasks.createPrompt':
    'If a task is linked, read and reuse its existing materials. Do not create another task or overwrite its documents. Otherwise, prepare a new plan based on the goal and scope.',
  'starter.tasks.explorePrompt':
    'Reuse the linked requirements, design and implementation plan. Do not overwrite existing documents. Confirm the goal, scope and testable acceptance criteria, filling gaps as needed. If no task is linked, you can create a plan in the task folder for this run.',
  'starter.tasks.researchPrompt':
    'If research is needed, check sources and existing implementations and record the trade-offs. Otherwise, continue to the next step.',
  'starter.tasks.activatePrompt':
    'Check the current task link. Before activating a new task, explain the goal and acceptance criteria to the user and wait for confirmation.',
  'starter.tasks.reviewPrompt':
    'Review the current changes independently each round. Verify open and fixed findings first, then check the acceptance criteria and specs. Append to the review report without changing code.\nIf all findings are resolved and there are no new blockers or major issues, end with `VERDICT: pass`. Otherwise, end with `VERDICT: fail`.',
  'starter.tasks.fixPrompt':
    'Check the review budget first. The default limit is 3 rounds. If the limit has been reached or progress is blocked, stop editing, explain why and end with `VERDICT: fail`. Otherwise, fix each finding and append the fixes and evidence to the review report. Leave verification to a fresh review. Once fixed, end with `VERDICT: pass`.',
  'starter.tasks.rollbackDesc': 'Stop and report. Roll back on request.',
  'starter.tasks.rollbackPrompt':
    'Stop execution, preserve the changes, report outstanding findings and wait for instructions. Roll back only if the user explicitly requests it. Confirm the scope and revert only the specified changes, preserving all other work.',
  'starter.tasks.retroDesc': 'Review debugging if needed',
  'starter.tasks.retroPrompt':
    'If needed, identify the cause of a lengthy debugging session and how to prevent a recurrence. Otherwise, continue.',
  'starter.tasks.specPrompt':
    'Read the relevant specs. Update them only for new, reusable contracts or conventions. Avoid duplication.',
  'starter.tasks.commitDesc': 'Draft a message. Commit on request.',
  'starter.tasks.commitPrompt':
    'Check the changes and verification results and draft a commit message. Commit the specified changes only if the user explicitly requests it. Do not push or publish.',
  'starter.tasks.reportPrompt':
    'Verify each acceptance criterion and summarise the deliverables, evidence, risks and outstanding decisions. Do not complete or archive the task without explicit permission. Do not publish.',
  'preset.report.label': 'Summarise',
  'preset.report.desc': 'Write the conclusion for a human',
  'preset.report.prompt':
    'Summarise all the output of this run for a human reader.\nOutput: one conclusion plus the key evidence; state plainly what was verified, what was not, and what the environment prevented.',
  // 以下旧预设文案仍用于精确识别任务流示例。
  'preset.create-task.label': 'Create task',
  'preset.create-task.desc': 'Set up the task folder and PRD',
  'preset.create-task.prompt':
    'Create the task folder and the PRD skeleton: state the goal and scope.',
  'preset.explore.label': 'Requirement exploration',
  'preset.explore.desc': 'Clarify the requirements, write the acceptance criteria',
  'preset.explore.prompt':
    'Get the requirements clear: the goal, the scope, and what is out of scope; write down verifiable acceptance criteria one by one.\nDo not jump to a design or code yet.',
  'preset.research.label': 'Research',
  'preset.research.desc': 'Look things up, weigh the options',
  'preset.research.prompt':
    'Establish the facts and the available approaches: read docs and existing implementations, and write down the trade-offs.',
  'preset.context.label': 'Configure context',
  'preset.context.desc': 'Pick the specs and skills to inject',
  'preset.context.prompt':
    'Pick the specs to follow and the skills to use for this task: say what must be read and what can be skipped.',
  'preset.activate.label': 'Activate task',
  'preset.activate.desc': 'Bind the session to this task',
  'preset.activate.prompt':
    'Confirm which task this session is bound to and fill in anything missing.',
  'preset.criteria.label': 'Done criteria',
  'preset.criteria.desc': 'Write the acceptance conditions',
  'preset.criteria.prompt': 'Write down what counts as done: verifiable conditions, one per line.',
  'preset.rollback.label': 'Roll back',
  'preset.rollback.desc': 'Undo the changes from this step',
  'preset.rollback.prompt':
    "Undo this step's changes completely, and say what was reverted and why.",
  'preset.retrospective.label': 'Retrospective',
  'preset.retrospective.desc': 'Attribute what went wrong',
  'preset.retrospective.prompt':
    'Look back at where this got stuck: what the root cause was and how to avoid it next time.',
  'preset.spec-update.label': 'Update specs',
  'preset.spec-update.desc': 'Write what was learned back into the specs',
  'preset.spec-update.prompt':
    'Write the contracts, conventions or gotchas learned here into the matching spec, not into the task notes.',
  'preset.commit.label': 'Commit',
  'preset.commit.desc': 'Commit this round of changes',
  'preset.commit.prompt': "Commit this round's changes with a clear message.",
  'lib.input': 'User input',
  'lib.inputDesc': 'A question asked before running: text or options',
  'lib.resource': 'Resource',
  'lib.resourceDesc': 'Files, folders, URLs, skills or custom text, linked to steps',

  // ── 步骤库条目的详情 ────────────────────────────────────────
  'step.calls': 'SpecRune call reference',
  'step.callSkill': 'Skill',
  'step.callAgent': 'Subagent (Codex)',
  'step.callSkillTitle': 'Available skill',
  'step.callAgentTitle': 'Available subagent (Codex)',
  'step.callBrainstorm': 'Clarify requirements and scope, then write testable acceptance criteria.',
  'step.callResearch':
    'When facts need checking, investigate the code or external sources and write a report. The project can assign research to the main session.',
  'step.callBeforeDev':
    'Read the task documents and project specs to confirm the scope before coding.',
  'step.callImplement':
    'Implement the plan and verify the changes. The project can assign this work to the main session.',
  'step.callReview':
    'Check the acceptance criteria and specs, then record findings and a proposed verdict.',
  'step.callCheck':
    'Each delegated review uses a fresh subagent. The project can also assign reviews to the main session.',
  'step.callFix':
    'Fix open findings and return the changes for independent review. The project can assign fixes to the main session.',
  'step.callFixPrep':
    'When fixes are delegated, the implementation subagent first reads the task documents and project specs.',
  'step.callBreakLoop':
    'If debugging takes longer than expected or a problem keeps recurring, review the root cause and ways to prevent it.',
  'step.callUpdateSpec': 'Update the specs only when conventions are new or outdated.',
  'step.callFinishWork':
    'After review passes, verify acceptance evidence and record the session before archiving.',
  'step.cliLabel': 'SpecRune CLI commands',
  'step.cliCommands': 'SpecRune commands',
  'step.cliHelper': 'SpecRune helper command',
  'step.cliCreate': 'Creates a task with a title, slug and description of the deliverables.',
  'step.cliDispatch':
    'Only records the research assignment. In Codex, --codex checks that the session is bound to the task.',
  'step.cliContext': 'Adds a spec or research report to the implementation or review manifest.',
  'step.cliStart': 'After plan approval, activates the task and binds it to the current session.',
  'step.cliFinish': 'Marks the current task as complete and keeps the session binding.',
  'step.cliRecord': 'Saves a record of the work done in this session.',
  'step.cliArchive': 'Archives the specified task and clears its session bindings.',
  'step.taskArtifacts': 'SpecRune task artifacts',
  'step.taskGuide': 'See .specrune/workflow.md for the project workflow.',
  'step.taskPaths':
    'Paths are relative to .specrune/tasks/<MM-DD-slug>/ unless they start with .specrune/ at the project root.',
  'step.onlineDocs': 'Online tasks keep requirements, design and plan in the linked issue.',
  'step.taskNote':
    'Adding or copying this step keeps the artifact notes without adding file output cards.',
  'step.request': 'Request',
  'step.requestPlaceholder': 'What should this step do? (optional)',
  'step.requestHint': 'The request is optional. This step’s built-in instructions always apply.',
  'step.copyRequest': 'Copy request',
  'step.requestHeading': 'User request',
  'taskPreset.create-task.label': 'Create task',
  'taskPreset.create-task.desc': 'Set up the task and PRD',
  'taskPreset.create-task.prompt':
    'Confirm the goal and scope. Reuse an existing task if available. For a new task, confirm the title, slug and deliverables before creating it through SpecRune. Do not edit task metadata by hand.',
  'taskPreset.create-task.artifacts':
    'The CLI creates `task.json` and a local `prd.md` outline. It can bind the task when a session identity is available.\nIt creates empty `implement.jsonl` and `check.jsonl` files only if it detects a subagent platform directory.',
  'taskPreset.explore.label': 'Explore requirements',
  'taskPreset.explore.desc': 'Define scope and acceptance criteria',
  'taskPreset.explore.prompt':
    'Check the request against the code and existing task materials. Clarify scope, constraints and acceptance criteria, preserving previous decisions.',
  'taskPreset.explore.artifacts':
    'Update `prd.md` with requirements and testable acceptance criteria.\nWrite `design.md` for technical decisions and `implement.md` when an ordered plan is needed.',
  'taskPreset.research.label': 'Research',
  'taskPreset.research.desc': 'Verify facts and sources by topic',
  'taskPreset.research.prompt':
    'Decide whether open questions need research. Verify each source. Include the status, source locations and revision in the evidence card. Replace each placeholder with the actual topic slug.',
  'taskPreset.research.artifacts':
    'Research is optional and repeatable. Each topic gets a `research/<slug>.md` report with an evidence card at the top for reference in the manifests.\nThe CLI generates `.dispatch/<slug>.json` before dispatch. Do not edit it by hand.',
  'taskPreset.context.label': 'Configure context',
  'taskPreset.context.desc': 'Curate both context manifests',
  'taskPreset.context.prompt':
    'Select relevant specs and research reports separately for implementation and review. Add them through SpecRune. Keep valid entries and exclude source code paths.',
  'taskPreset.context.artifacts':
    'The CLI creates or appends to `implement.jsonl` and `check.jsonl`. Each line contains one file path and the reason for including it.',
  'taskPreset.activate.label': 'Activate task',
  'taskPreset.activate.desc': 'Confirm the plan before activation',
  'taskPreset.activate.prompt':
    'Show the user the task slug, goal and acceptance criteria. Activate the specified task through SpecRune only after explicit confirmation. Do not edit task status or session pointers by hand.',
  'taskPreset.activate.artifacts':
    'The CLI updates the status and branch in `task.json`.\nWith a session identity, the CLI creates or updates `.specrune/.runtime/sessions/<context-key>.json`.',
  'taskPreset.criteria.label': 'Check plan readiness',
  'taskPreset.criteria.desc': 'Check the plan, manifests and status',
  'taskPreset.criteria.prompt':
    'Check readiness without making changes. List any gaps and return to planning if anything is missing.',
  'taskPreset.criteria.artifacts':
    'No fixed new file. Check acceptance criteria in `prd.md`, any required `design.md`, valid entries in `implement.jsonl` and `check.jsonl`, and task activation.',
  'taskPreset.implement.label': 'Implement',
  'taskPreset.implement.desc': 'Follow the plan and verify changes',
  'taskPreset.implement.prompt':
    'Change the code within the agreed scope, run relevant checks, and report results and remaining risks. Do not commit.',
  'taskPreset.implement.artifacts':
    'First read `prd.md`, `implement.jsonl` and any existing `design.md` and `implement.md`. The main session uses SpecRune to add missing context to `implement.jsonl` if needed. No fixed change report.',
  'taskPreset.review.label': 'Independent review',
  'taskPreset.review.desc': 'Recheck findings and review changes',
  'taskPreset.review.prompt':
    'Review independently each round. Verify prior findings, then check changes against acceptance criteria and specs. Record locations and evidence without editing code. Mark the Candidate green only if all prior findings are resolved and there are no new blockers or major issues. Otherwise mark it red.',
  'taskPreset.review.artifacts':
    'Read task materials, `check.jsonl` and prior findings. Create `review.md` in the first round and preserve its history.\nAs reviewer, append only this round’s findings and `Candidate: green|red`. The main session confirms the result and records the final `Verdict: green|red`.',
  'taskPreset.fix.label': 'Fix and re-review',
  'taskPreset.fix.desc': 'Fix findings and request verification',
  'taskPreset.fix.prompt':
    'Fix open findings and return to 2.2 for independent verification. Leave findings open for the reviewer. After three failed rounds, revisit the requirements, specs and review history, change approach and continue the review.',
  'taskPreset.fix.artifacts':
    'Change code and append fixes to the same `review.md`. Include verification evidence for blockers or major issues that change runtime behaviour.',
  'taskPreset.rollback.label': 'Roll back',
  'taskPreset.rollback.desc': 'Confirm scope and replan',
  'taskPreset.rollback.prompt':
    'If the approach is wrong, explain why and identify affected changes. Revert only the specified changes after the user explicitly requests it and confirms the scope. Preserve other work and replan.',
  'taskPreset.rollback.artifacts': 'Roll back only when needed. No fixed file.',
  'taskPreset.retrospective.label': 'Debug retrospective',
  'taskPreset.retrospective.desc': 'Identify causes and prevention',
  'taskPreset.retrospective.prompt':
    'If debugging took longer than expected, identify the root cause and ways to prevent a recurrence. Otherwise, skip this step.',
  'taskPreset.retrospective.artifacts':
    'No fixed retrospective file. Update relevant specs and regression tests as needed.',
  'taskPreset.spec-update.label': 'Update specs',
  'taskPreset.spec-update.desc': 'Check new and outdated conventions',
  'taskPreset.spec-update.prompt':
    'Read the target specs first. Identify reusable conventions and stale rules. Avoid duplicate entries.',
  'taskPreset.spec-update.artifacts':
    'Update relevant documents under `.specrune/spec/` at the project root as needed. If no convention is new and no rule is stale, note why in the session record.',
  'taskPreset.commit.label': 'Commit and open PR',
  'taskPreset.commit.desc': 'Review the changes to include',
  'taskPreset.commit.prompt':
    'Check the scope and verification results. Draft the commit and PR descriptions. Commit, push the task branch or open a PR only with explicit authorisation for each action. Never push to the base branch. Leave merging to the user.',
  'taskPreset.commit.artifacts':
    'Code and specs belong in the same commit. No fixed new file. Pushing the task branch and opening a PR apply only with a remote and a PR workflow.',
  'taskPreset.archive.label': 'Record and archive',
  'taskPreset.archive.desc': 'Verify acceptance and archive the task',
  'taskPreset.archive.prompt':
    'Check the evidence for every acceptance criterion in prd.md. Only after acceptance and explicit authorisation, use SpecRune to finish the task, record the session and archive the task. Do not edit internal records or move directories by hand, or push without permission.',
  'taskPreset.archive.artifacts':
    'The CLI updates `task.json`, writes `.specrune/sessions/<id>.md`, clears matching session pointers and moves the entire task directory to `.specrune/tasks/archive/<YYYY-MM>/`.\nFor a PR, check before merging that the record and archive commits have been pushed on the task branch.',
  'step.builtin': 'Built-in',
  'step.mine': 'My step',
  'step.readonlyNote':
    'Built-in steps cannot be edited. Once dropped on the canvas, that copy is yours to change; for your own reusable version, copy it to My steps.',
  'step.addToCanvas': 'Add to canvas',
  'step.copyToMine': 'Copy to my steps',
  'step.save': 'Save',
  'step.saving': 'Saving…',
  'step.unsaved': 'Unsaved',
  'step.saved': 'Saved',
  'step.created': 'Created',
  'step.deleted': 'Deleted',
  'step.delete': 'Delete this step',
  'step.deleteConfirm': 'This cannot be undone',
  'step.deleteTitle': 'Delete your step "{name}"?',
  'step.id': 'ID',
  'step.idHint':
    'The step ID once dropped on the canvas, and the file name: templates/nodes/<ID>.json.',
  'step.labelPlaceholder': 'Step name',
  'step.loading': 'Loading…',
  'step.newTitle': 'New step of my own',
  'step.noFile': 'No file output',
  'step.noOutput': 'Output undeclared',
}
