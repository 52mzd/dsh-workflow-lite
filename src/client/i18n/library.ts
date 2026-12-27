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
  'lib.builtin': '常用步骤',
  'lib.tasks': '任务流步骤',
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
  'preset.research.rule': '一份调研说明：问题、事实、可选做法与取舍，标明来源。',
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
  'lib.builtin': 'Common steps',
  'lib.tasks': 'Task-flow steps',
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
  'preset.research.rule':
    'A research note: the question, the facts, the options and the trade-offs, with sources.',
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
