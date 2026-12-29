/**
 * dsh-workflow-lite — 步骤库的内容，与「库 → 画布」的拖放载荷。
 *
 * 内置步骤是**起点不是规范**：开箱即用的提示词骨架，插进图里之后随便改。没有它们，
 * 一张新图只能从空白提示词写起。文案全部走 locale 词典（键名在这里，正文在 `i18n/library.ts`）。
 *
 * @module @xiaoso/dsh-workflow-lite/client/model/library
 */

import { presetAppearance } from '../../shared/appearance.ts'
import { defaultView } from '../../shared/display.ts'
import type {
  Handoff,
  InputData,
  InputKind,
  NodeData,
  Point,
  WorkflowNode,
  WorkflowSettings,
} from '../../shared/types.ts'
import { INPUT_TYPE, NODE_TYPE, RESOURCE_TYPE } from '../../shared/types.ts'
import type { LocaleKey, T } from '../i18n.ts'
import { COL_STEP, NODE_W } from './layout.ts'

export type StepPreset = {
  /** 建议的节点 id（撞名由 `uniqueNodeId` 加序号）。 */
  id: string
  labelKey: LocaleKey
  descKey: LocaleKey
  promptKey: LocaleKey
} & (
  | { task?: never; output: string | false; ruleKey?: LocaleKey }
  // 原生任务产物仅作说明，不得展开成普通步骤的写入契约。
  | {
      task: {
        number: string
        appearance: string
        artifactsKey: LocaleKey
        paths: 'plan' | 'task' | 'none'
      }
      output?: never
      ruleKey?: never
    }
)

/** 呈现顺序 = 一条常见主线的顺序。 */
export const BASIC_PRESETS: readonly StepPreset[] = [
  {
    id: 'scan',
    labelKey: 'preset.scan.label',
    descKey: 'preset.scan.desc',
    promptKey: 'preset.scan.prompt',
    ruleKey: 'preset.scan.rule',
    output: 'scan-notes.md',
  },
  {
    id: 'implement',
    labelKey: 'preset.implement.label',
    descKey: 'preset.implement.desc',
    promptKey: 'preset.implement.prompt',
    ruleKey: 'preset.implement.rule',
    output: 'changes.md',
  },
  {
    id: 'review',
    labelKey: 'preset.review.label',
    descKey: 'preset.review.desc',
    promptKey: 'preset.review.prompt',
    ruleKey: 'preset.review.rule',
    output: 'review.md',
  },
  {
    id: 'fix',
    labelKey: 'preset.fix.label',
    descKey: 'preset.fix.desc',
    promptKey: 'preset.fix.prompt',
    ruleKey: 'preset.fix.rule',
    output: 'fix-notes.md',
  },
  {
    id: 'report',
    labelKey: 'preset.report.label',
    descKey: 'preset.report.desc',
    promptKey: 'preset.report.prompt',
    output: false,
  },
]

/** 任务步骤和示例共用编号、顺序与外观。第三列决定路径说明，末两列覆盖可编辑示例的提示和说明。 */
const TASK_STEPS = [
  ['1.0', 'create-task', 'plan', 'starter.tasks.createPrompt', 'starter.tasks.createDesc'],
  ['1.1', 'explore', 'plan', 'starter.tasks.explorePrompt'],
  ['1.2', 'research', 'task', 'starter.tasks.researchPrompt'],
  ['1.3', 'context', 'task'],
  ['1.4', 'activate', 'task', 'starter.tasks.activatePrompt'],
  ['1.5', 'criteria', 'plan'],
  ['2.1', 'implement', 'plan'],
  ['2.2', 'review', 'plan', 'starter.tasks.reviewPrompt'],
  ['2.3', 'fix', 'task', 'starter.tasks.fixPrompt'],
  ['2.4', 'rollback', 'none', 'starter.tasks.rollbackPrompt', 'starter.tasks.rollbackDesc'],
  ['3.1', 'retrospective', 'none', 'starter.tasks.retroPrompt', 'starter.tasks.retroDesc'],
  ['3.2', 'spec-update', 'none', 'starter.tasks.specPrompt'],
  ['3.3', 'commit', 'none', 'starter.tasks.commitPrompt', 'starter.tasks.commitDesc'],
  ['3.4', 'report', 'plan', 'starter.tasks.reportPrompt'],
] as const

export const TASK_PRESETS: readonly StepPreset[] = TASK_STEPS.map(([number, appearance, paths]) => {
  // 3.4 沿用示例的汇总图标，语义是记录与归档。
  const slug = appearance === 'report' ? 'archive' : appearance
  return {
    id: `tasks-${slug}`,
    labelKey: `taskPreset.${slug}.label`,
    descKey: `taskPreset.${slug}.desc`,
    promptKey: `taskPreset.${slug}.prompt`,
    task: { number, appearance, paths, artifactsKey: `taskPreset.${slug}.artifacts` },
  }
})

/** 添加、拖放、复制和就地添加都用同一个预设标识。 */
export const PRESETS: readonly StepPreset[] = [...BASIC_PRESETS, ...TASK_PRESETS]

// 只用于已识别预设的展示。命令名供库和画布复用，参数占位与用途仅在详情中展开。
function cliGroup(
  kind: 'direct' | 'helper',
  ...entries: [command: string, args: string, purpose: LocaleKey][]
) {
  return { entries, commands: kind === 'direct' ? entries.map(([command]) => command) : [] }
}

const TASK_CLI = new Map([
  [
    'tasks-create-task',
    cliGroup('direct', [
      'specrune task create',
      '"<title>" --slug <slug> --description "<description>"',
      'step.cliCreate',
    ]),
  ],
  [
    'tasks-research',
    cliGroup('helper', ['specrune dispatch', '<slug> [--codex]', 'step.cliDispatch']),
  ],
  [
    'tasks-context',
    cliGroup('direct', [
      'specrune task add-context',
      '<task> <implement|check> <file>',
      'step.cliContext',
    ]),
  ],
  ['tasks-activate', cliGroup('direct', ['specrune task start', '<task>', 'step.cliStart'])],
  [
    'tasks-archive',
    cliGroup(
      'direct',
      ['specrune task finish', '', 'step.cliFinish'],
      ['specrune session record', '--title "<title>"', 'step.cliRecord'],
      ['specrune task archive', '<task>', 'step.cliArchive'],
    ),
  ],
])
const NO_COMMANDS: readonly string[] = []

/** 只标记直接完成该步的命令。调研的派发底单不代表执行了调研。 */
export function presetCliCommands(preset: StepPreset | null | undefined): readonly string[] {
  return (preset?.task && TASK_CLI.get(preset.id)?.commands) ?? NO_COMMANDS
}

export function presetCliDetails(preset: StepPreset, t: T) {
  const group = preset.task && TASK_CLI.get(preset.id)
  if (!group) return null
  return {
    title: t(group.commands.length ? 'step.cliCommands' : 'step.cliHelper'),
    entries: group.entries.map(([command, args, purpose]) => ({
      usage: args ? `${command} ${args}` : command,
      purpose: t(purpose),
    })),
  }
}

/** 默认示例只摆这条主线（新增的预设不进示例，免得示例跟着步骤库变）。 */
const STARTER_STEPS: readonly string[] = ['scan', 'implement', 'review', 'fix', 'report']

/** 一张示例流程的图数据（空态的「插入示例流程」按它建图）。 */
export interface StarterGraph {
  settings: WorkflowSettings
  nodes: WorkflowNode[]
  edges: {
    source: string
    target: string
    when?: string
    handoff?: Handoff | false
    update?: boolean
  }[]
}

/** 示例流程的 id：画布空态按它选一张。 */
export type StarterId = 'default' | 'tasks'

/** 空态「插入示例流程」菜单里的一项。 */
export interface StarterExample {
  id: StarterId
  labelKey: LocaleKey
  build(t: T): StarterGraph
}

/**
 * 右侧面板正在看步骤库里的哪一项（与画布上的选中互斥）。
 * `new` = 正在新建一个「我的步骤」，`seed` 是预填的内容（复制内置步骤时带过来）。
 */
export type LibraryFocus =
  | { kind: 'preset'; id: string }
  | { kind: 'template'; name: string }
  | { kind: 'new'; seed: NodeData; name: string }

/** 空白步骤的建议 id。 */
export const BLANK_ID = 'step'

/** 输入节点的建议 id。 */
export const INPUT_ID = 'ask'

/**
 * 输入的四种交互（呈现顺序）与文案。步骤库里只有一个「用户输入」，拖到画布上默认是一句话，
 * 在属性面板里切换交互方式。
 */
export const INPUT_KIND_OPTIONS: readonly { kind: InputKind; labelKey: LocaleKey }[] = [
  { kind: 'text', labelKey: 'input.kind.text' },
  { kind: 'textarea', labelKey: 'input.kind.textarea' },
  { kind: 'choice', labelKey: 'input.kind.choice' },
  { kind: 'multi', labelKey: 'input.kind.multi' },
]

/** 交互方式的显示名。 */
export function inputKindLabel(kind: InputKind): LocaleKey {
  return INPUT_KIND_OPTIONS.find((option) => option.kind === kind)?.labelKey ?? 'input.kind.text'
}

/** 新输入节点的 `data`：一句话，带一个起手的问题（空问题挡编译）。 */
export function inputData(t: T): InputData {
  return { question: t('input.seed.text') }
}

/** 预设在库、面板、就地添加和画布上的名称与外观保持一致。 */
export function presetSummary(preset: StepPreset, t: T) {
  const label = t(preset.labelKey)
  return {
    label: preset.task ? `${preset.task.number} ${label}` : label,
    description: t(preset.descKey),
    ...presetAppearance(preset.task?.appearance ?? preset.id),
  }
}

export function presetPathNote(preset: StepPreset, t: T): string {
  const paths = preset.task?.paths
  if (!paths || paths === 'none') return ''
  return paths === 'plan'
    ? [t('step.taskPaths'), t('step.onlineDocs')].join(' ')
    : t('step.taskPaths')
}

/** 内置步骤实例化成节点的 `data`。 */
export function presetData(
  preset: StepPreset,
  t: T,
): ReturnType<typeof presetSummary> & { prompt: string; output?: NodeData['output'] } {
  const prompt = t(preset.promptKey)
  const summary = presetSummary(preset, t)
  if (preset.task) {
    return {
      ...summary,
      prompt: [prompt, t(preset.task.artifactsKey), presetPathNote(preset, t)]
        .filter(Boolean)
        .join('\n'),
    }
  }
  return {
    ...summary,
    prompt,
    output:
      typeof preset.output === 'string' && preset.ruleKey !== undefined
        ? [{ path: preset.output, rule: t(preset.ruleKey) }]
        : preset.output,
  }
}

/**
 * 示例流程：侦察 → 实现 → 审查，通过去汇总，未通过去修复再回到审查。
 * 一次把能用的东西都摆出来，比任何说明文字都快：
 * - 顺序、条件分支（通过 / 未通过）、循环（修完回到审查），线上附交接说明；
 * - 用户输入：执行前问「这次要做什么」（多行文字、必填，交给侦察与实现）和「审查要多严格」（单选，交给审查）；
 * - 资源：每一步的产出挂在它右下方；审查报告由修复在原文件上打钩、汇总读它的最终版；
 *   「项目资料」一张卡放文件夹、文件、网址三项，侦察和实现都读它；
 *   「团队约定」是一段自定义提示词，一条线都不连 = 交给每一步；
 * - 设置：打开「记录运行状态」，执行后能在实例里看进度。
 */
export function starterGraph(t: T): StarterGraph {
  const x = (column: number): number => 80 + column * COL_STEP
  // 第 0 列放执行前要问的、几步都要看的；步骤从第 1 列排起。
  const at: Record<string, [number, number]> = {
    scan: [x(1), 120],
    implement: [x(2), 120],
    review: [x(3), 120],
    report: [x(4), 120],
    // 修复放在汇总下面、资源那一排再往下：未通过的线往下走，修完的回线回到审查。
    fix: [x(4), 520],
  }
  const nodes: WorkflowNode[] = [
    {
      id: 'ask-goal',
      type: INPUT_TYPE,
      position: { x: x(0) + 18, y: 140 },
      data: {
        question: t('starter.askGoal'),
        kind: 'textarea',
        placeholder: t('starter.askGoalPlaceholder'),
        hint: t('starter.askGoalHint'),
        required: true,
      },
    },
    {
      // 审查前头、步骤那一排上方：回答只交给审查。
      id: 'ask-strict',
      type: INPUT_TYPE,
      position: { x: x(2) + NODE_W / 2, y: -40 },
      data: {
        question: t('starter.askStrict'),
        kind: 'choice',
        options: [
          t('starter.strict.loose'),
          t('starter.strict.normal'),
          t('starter.strict.strict'),
        ],
        default: t('starter.strict.normal'),
        hint: t('starter.askStrictHint'),
      },
    },
    {
      id: 'res-context',
      type: RESOURCE_TYPE,
      position: { x: x(0), y: 260 },
      data: {
        label: t('starter.contextLabel'),
        description: t('starter.contextDesc'),
        items: [
          { kind: 'folder', value: 'src/', note: t('starter.contextSrc') },
          { kind: 'file', value: 'README.md', note: t('starter.contextReadme') },
          {
            kind: 'url',
            value: 'https://www.conventionalcommits.org/zh-hans/v1.0.0/',
            note: t('starter.contextUrl'),
          },
        ],
      },
    },
    {
      id: 'res-rules',
      type: RESOURCE_TYPE,
      position: { x: x(0), y: 440 },
      data: {
        label: t('starter.rulesLabel'),
        description: t('starter.rulesDesc'),
        items: [{ kind: 'text', value: t('starter.rulesText') }],
      },
    },
  ]
  const edges: StarterGraph['edges'] = []
  for (const preset of BASIC_PRESETS) {
    if (!STARTER_STEPS.includes(preset.id)) continue
    const [px, py] = at[preset.id] ?? [0, 0]
    const { output: _template, ...data } = presetData(preset, t)
    nodes.push({ id: preset.id, type: NODE_TYPE, position: { x: px, y: py }, data })
    if (typeof preset.output !== 'string') continue
    const resourceId = `res-${preset.output.replace(/\.[^.]+$/u, '')}`
    nodes.push({
      id: resourceId,
      type: RESOURCE_TYPE,
      position: { x: px + 40, y: py + 132 },
      data: {
        items: [
          preset.ruleKey === undefined
            ? { kind: 'file', value: preset.output }
            : { kind: 'file', value: preset.output, note: t(preset.ruleKey) },
        ],
      },
    })
    edges.push({ source: preset.id, target: resourceId })
  }
  edges.push(
    { source: 'scan', target: 'implement' },
    { source: 'implement', target: 'review' },
    { source: 'review', target: 'report', when: 'pass' },
    { source: 'review', target: 'fix', when: 'fail', handoff: { note: t('starter.fixNote') } },
    { source: 'fix', target: 'review', handoff: { note: t('starter.recheckNote') } },
    // 读：每一步读上一步的产出；审查报告被修复就地更新，汇总读它的最终版。
    { source: 'res-scan-notes', target: 'implement' },
    { source: 'res-changes', target: 'review' },
    { source: 'fix', target: 'res-review', update: true },
    { source: 'res-review', target: 'report' },
    { source: 'res-fix-notes', target: 'review' },
    // 项目资料：侦察和实现都读；两个问题的回答分别交给要用它的步骤。
    { source: 'res-context', target: 'scan' },
    { source: 'res-context', target: 'implement' },
    { source: 'ask-goal', target: 'scan' },
    { source: 'ask-goal', target: 'implement' },
    { source: 'ask-strict', target: 'review' },
  )
  return { settings: { runState: true }, nodes, edges }
}

/** 任务目录里的四份产物（相对路径占位，用户按自己的任务改）。 */
const TASKS_STARTER_RESOURCES = [
  { id: 'task-prd', labelKey: 'starter.tasks.prd', file: 'prd.md' },
  { id: 'task-design', labelKey: 'starter.tasks.design', file: 'design.md' },
  { id: 'task-implement', labelKey: 'starter.tasks.implement', file: 'implement.md' },
  { id: 'task-review', labelKey: 'starter.tasks.review', file: 'review.md' },
] as const

/** 左列到实现，右列从审查开始。每列 7 步，留足审查与修复两条反向分支的间距。 */
function taskStepPosition(index: number, legacy: boolean): Point {
  if (legacy) return { x: 80, y: 80 + index * 132 }
  const rows = 7
  return { x: index < rows ? 80 : 1000, y: 80 + (index % rows) * 152 }
}

/** 可编辑、可执行的完整任务流示例。跟随图另按实际执行证据生成。 */
export function tasksStarterGraph(t: T): StarterGraph {
  return buildTasksStarter(t, false)
}

/** 仅供识别未经编辑的旧示例，保留原文、坐标和连线顺序。 */
export function legacyTasksStarterGraph(t: T): StarterGraph {
  return buildTasksStarter(t, true)
}

function buildTasksStarter(t: T, legacy: boolean): StarterGraph {
  const nodes: WorkflowNode[] = []
  // 示例的原始措辞参与旧图精确识别，独立于单独拖入的任务预设。
  for (const [index, [id, kind, , prompt, description]] of TASK_STEPS.entries()) {
    nodes.push({
      id,
      type: NODE_TYPE,
      position: taskStepPosition(index, legacy),
      data: {
        label: `${id} ${t(`preset.${kind}.label`)}`,
        description: t(!legacy && description ? description : `preset.${kind}.desc`),
        ...presetAppearance(kind),
        prompt: t(!legacy && prompt ? prompt : `preset.${kind}.prompt`),
      },
    })
  }
  for (const [index, resource] of TASKS_STARTER_RESOURCES.entries()) {
    nodes.push({
      id: resource.id,
      type: RESOURCE_TYPE,
      // 展示区 200 加标题 38，卡片之间留 18。
      position: { x: legacy ? 520 : 488, y: 80 + index * 256 },
      data: {
        label: t(resource.labelKey),
        ...(legacy ? {} : { view: { ...defaultView('markdown', 0), height: 200, look: 'card' } }),
        items: [
          {
            kind: 'file',
            value: `tasks/<task>/${resource.file}`,
            note: t(legacy ? 'starter.tasks.resourceNote' : 'starter.tasks.documentNote'),
          },
        ],
      },
    })
  }
  // 普通产出会要求整份重写。任务文档和审查记录都需要先读再更新。
  const update = legacy ? {} : { update: true }
  const edges: StarterGraph['edges'] = [
    { source: '1.0', target: '1.1' },
    { source: '1.1', target: '1.2' },
    { source: '1.2', target: '1.3' },
    { source: '1.3', target: '1.4' },
    { source: '1.4', target: '1.5' },
    { source: '1.5', target: '2.1' },
    { source: '2.1', target: '2.2' },
    { source: '2.2', target: '2.3', when: 'fail' },
    ...(legacy
      ? [
          { source: '2.2', target: '3.2', when: 'pass' },
          { source: '2.3', target: '2.1' },
        ]
      : [
          { source: '2.2', target: '3.1', when: 'pass' },
          { source: '2.3', target: '2.2', when: 'pass' },
          { source: '2.3', target: '2.4', when: 'fail' },
          { source: '3.1', target: '3.2' },
        ]),
    { source: '3.2', target: '3.3' },
    { source: '3.3', target: '3.4' },
    { source: '1.1', target: 'task-prd', ...update },
    { source: '1.1', target: 'task-design', ...update },
    { source: '1.1', target: 'task-implement', ...update },
    { source: 'task-prd', target: '2.1' },
    { source: 'task-design', target: '2.1' },
    { source: 'task-implement', target: '2.1' },
    { source: '2.2', target: 'task-review', ...update },
    ...(legacy
      ? [{ source: 'task-review', target: '2.3' }]
      : [
          { source: '2.3', target: 'task-review', update: true },
          { source: 'task-review', target: '2.4' },
        ]),
  ]
  return { settings: { runState: true }, nodes, edges }
}

/** 空态「插入示例流程」里可选的示例（顺序即菜单顺序）。 */
export const STARTERS: readonly StarterExample[] = [
  { id: 'default', labelKey: 'starter.example.default', build: starterGraph },
  { id: 'tasks', labelKey: 'starter.example.tasks', build: tasksStarterGraph },
]

// ─────────────────────────────────────────────────────────────
// 拖放载荷
// ─────────────────────────────────────────────────────────────

/** 自定义 MIME，免得跟别处的拖放撞车。 */
export const DND_MIME = 'application/x-workflow-lite-step'

/** 从库里拿出来的东西：空白步骤、内置步骤，或磁盘上的节点模板。 */
export type StepSource =
  | { kind: 'blank' }
  /**
   * 一张资源卡（不是步骤，但同样从库里拖、从菜单里加）。从步骤的写点 / 「＋」加的是这一步的产出文件；
   * 别处加的是一张空的资源卡。
   */
  | { kind: 'resource' }
  /** 一个输入节点（执行前问用户的问题）。 */
  | { kind: 'input' }
  /** 一张触发卡片（什么时候自动执行这个工作流）。 */
  | { kind: 'trigger' }
  /** 记忆：从步骤的「＋」加是这一步的记忆，别处加是全局记忆（见 `shared/presets.ts`）。 */
  | { kind: 'memory' }
  | { kind: 'preset'; id: string }
  | { kind: 'template'; name: string }

export function encodeStepSource(source: StepSource): string {
  return JSON.stringify(source)
}

/**
 * 解码。`dataTransfer` 里可能是别的应用拖进来的任意内容，那不是错误而是"不归我们管"：
 * 任何不认识的输入一律返回 `null`，**永不抛异常**。
 *
 * 用 `Map` 查键而不是直接读属性：`JSON.parse('{"__proto__":{"kind":"blank"}}')` 得到的对象
 * 会顺着原型链读出一个它自己并没有的 `kind`；`Map.get` 只认自有键。
 */
export function decodeStepSource(raw: string | null | undefined): StepSource | null {
  if (typeof raw !== 'string' || raw === '') return null
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return null
  }
  if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) return null
  const fields = new Map(Object.entries(parsed))
  const text = (key: string): string | null => {
    const value = fields.get(key)
    return typeof value === 'string' && value !== '' ? value : null
  }
  switch (fields.get('kind')) {
    case 'blank':
      return { kind: 'blank' }
    case 'resource':
      return { kind: 'resource' }
    case 'input':
      return { kind: 'input' }
    case 'trigger':
      return { kind: 'trigger' }
    case 'memory':
      return { kind: 'memory' }
    case 'preset': {
      const id = text('id')
      return id === null ? null : { kind: 'preset', id }
    }
    case 'template': {
      const name = text('name')
      return name === null ? null : { kind: 'template', name }
    }
    default:
      return null
  }
}
