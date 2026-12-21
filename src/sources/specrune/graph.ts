/**
 * dsh-workflow-lite — 从 SpecRune 任务现场生成一张派生图（**图内容不落盘**）。
 *
 * 图里的每一项都能从任务数据算回来：步骤来自 `workflow.md` 与会话里已触发的 `--step`，
 * 资源来自任务目录里的产物文件，位置按顺序算。所以派生图没有图文件，也不该有
 * （req:plugins/dsh-plugin-conventions#derived-not-persisted 是 SpecRune 侧的同一判据）。
 * 例外是**用户摆的节点位置与视口**（算不回来）：单独存在 `layouts/<图名>.json`，
 * 见 `host/store/layouts.ts`。
 *
 * **图只画有证据的步骤（`--step` / 命令 / 派发记录），状态是动态的**：步骤集合随对话推进而增长，但当前步骤
 * 不进图结构（进了图内容就随每一步变，实例的 planId 跟着变，等于每次推进都重建实例）。当前
 * 步骤由实例状态表达，见 `./task.ts`。
 *
 * @module @xiaoso/dsh-workflow-lite/sources/specrune/graph
 */

import { existsSync, statSync } from 'node:fs'
import { basename, isAbsolute, join, relative, sep } from 'node:path'
import { presetAppearance } from '../../shared/appearance.ts'
import { defaultView } from '../../shared/display.ts'
import { MAX_NAME_CODEPOINTS } from '../../shared/limits.ts'
import { isStep, makeEdgeId } from '../../shared/model.ts'
import { checkName } from '../../shared/naming.ts'
import { WORKSPACE_ROOT } from '../../shared/outputPaths.ts'
import {
  NODE_TYPE,
  RESOURCE_TYPE,
  type ResourceItem,
  type StepNode,
  type WorkflowDocument,
  type WorkflowEdge,
  type WorkflowNode,
  type WorkflowSettings,
} from '../../shared/types.ts'
import type { ProjectFiles } from './projectFiles.ts'
import {
  artifactEvidence as evidenceFromSizes,
  withArtifactEvidence as mergeArtifacts,
  resolveSteps as resolveFromFacts,
  type ShownStep,
  SPECRUNE_STEP_PRESETS,
  type ResolveStepsInput as StepFacts,
  type TaskFact,
} from './projection.ts'
import type { TriggeredStep, WorkflowStep } from './stepDefinitions.ts'

export {
  markActiveStep,
  mergeSteps,
  type ShownStep,
  SPECRUNE_STEP_PRESETS,
  type SpecruneStepPreset,
  shownSteps,
  stepsFromDocument,
  type TaskFact,
  unionSteps,
} from './projection.ts'

/** 派生图的来源身份（`GraphSource.id`，也是线格式里的 `source` 字段）。 */
export const FOLLOW_SOURCE = 'specrune' as const

/** 派生图来源的展示名（界面上「跟随 SpecRune 任务」那种文案用它）。 */
export const SPECRUNE_SOURCE_LABEL = 'SpecRune 任务'

/** 任务目录里会被做成资源节点的产物（按这个顺序）与它们的中文名。 */
const ARTIFACTS = [
  { file: 'prd.md', label: '任务 PRD' },
  { file: 'design.md', label: '设计文档' },
  { file: 'implement.md', label: '实施计划' },
  { file: 'review.md', label: '审查报告' },
] as const

/** 步骤那一列的起点与纵向间距（与旧图一致）。 */
const STEP_X = 80
const STEP_Y = 80
const STEP_GAP = 132
/** 资源那一列的起点与纵向间距。 */
const RESOURCE_X = 520
const RESOURCE_Y = 80
const RESOURCE_GAP = 256

/** 产物文件的节点 id（`task-prd` 这种）。 */
function artifactId(file: string): string {
  return `task-${file.replace(/\.md$/u, '')}`
}

/** 插件读取任务目录，产物判定与桌面端共用。 */
export function artifactEvidence(task: { taskDir: string }, files?: ProjectFiles): TriggeredStep[] {
  return evidenceFromSizes((name) => {
    try {
      const path = join(task.taskDir, name)
      return files ? (files.size(path) ?? 0) : statSync(path).size
    } catch {
      return 0
    }
  })
}

export interface ResolveStepsInput extends Omit<StepFacts, 'artifacts'> {
  taskDir: string
  files?: ProjectFiles
}

export function resolveSteps(input: ResolveStepsInput): ShownStep[] {
  return resolveFromFacts({ ...input, artifacts: artifactEvidence(input, input.files) })
}

/**
 * 图完整性自检：派生图必须满足的结构性质。返回违例说明（空 = 正常）。
 *
 * 这两条对应 2026-12-07 两次真实事故：
 * 1. **顺序单调**——补步骤追加末尾会让 1.1 排到 2.2 后面、连错相邻链；
 * 2. **非单步图无孤立节点**——「重算覆盖投影」曾让实例只剩一步。
 */
export function assertGraphShape(
  document: WorkflowDocument,
  defs: readonly WorkflowStep[],
): string[] {
  const problems: string[] = []
  const order = new Map(defs.map((step, index) => [step.id, index]))
  const steps = document.nodes.filter(isStep).map((node) => node.id)
  const ranked = steps.filter((id) => order.has(id))
  for (let index = 1; index < ranked.length; index += 1) {
    const prev = order.get(ranked[index - 1] as string) as number
    const cur = order.get(ranked[index] as string) as number
    if (cur < prev) {
      problems.push(`步骤顺序不单调：${ranked[index - 1]} 之后是 ${ranked[index]}`)
      break
    }
  }
  if (steps.length > 1) {
    const linked = new Set<string>()
    for (const edge of document.edges) {
      if (steps.includes(edge.source)) linked.add(edge.source)
      if (steps.includes(edge.target)) linked.add(edge.target)
    }
    const stray = steps.filter((id) => !linked.has(id))
    if (stray.length > 0) problems.push(`孤立步骤：${stray.join(', ')}`)
  }
  return problems
}

/** 把产物证据补进步骤列表（缺的才补，标题用任务定义）。 */
export function withArtifactEvidence(
  defs: readonly WorkflowStep[],
  task: { taskDir: string },
  steps: readonly WorkflowStep[],
): WorkflowStep[] {
  return mergeArtifacts(defs, artifactEvidence(task), steps)
}

/** 出边完全由条件决定（审查 / 修复）：不参与「相邻步骤连成链」。 */
const BRANCH_STEPS = new Set(['2.2', '2.3'])

/** null 表示修复正在进行、尚未观察到下一步，省略参数时仍使用默认回环。 */
type FixReturn = '2.1' | '2.2' | null

/**
 * 完整定义与无时序证据的图保持默认回环。真实会话可能在修复后直接复审。
 * 仅替换这一条 pass 边，避免把两条互斥的回路同时画在图上。
 */
function stepBranches(
  fixReturn: FixReturn = '2.1',
  reviewExit: '3.2' | '3.4' = '3.2',
): Readonly<Record<string, string>> {
  return {
    '2.2->2.3': 'fail',
    [`2.2->${reviewExit}`]: 'pass',
    ...(fixReturn === null ? {} : { [`2.3->${fixReturn}`]: 'pass' }),
    '2.3->2.4': 'fail',
  }
}

/** 资源读写边（步骤 → 资源 = 写，资源 → 步骤 = 读）；两端都在才画。 */
const RESOURCE_EDGES: readonly { step: string; file: string; read?: true }[] = [
  { step: '1.1', file: 'prd.md' },
  { step: '1.1', file: 'design.md' },
  { step: '1.1', file: 'implement.md' },
  { step: '2.1', file: 'prd.md', read: true },
  { step: '2.1', file: 'design.md', read: true },
  { step: '2.1', file: 'implement.md', read: true },
  { step: '2.2', file: 'review.md' },
  { step: '2.3', file: 'review.md', read: true },
]

/**
 * 标题 → 图名：空格与 Windows 非法字符换成 `-`，合并连续 `-`、去掉首尾 `-`/`.`，
 * 截断到 64 码点；清洗后不合法（全符号、Windows 保留名等）回空串，由调用方回落目录名。
 */
export function cleanWorkflowName(title: string): string {
  const replaced = title
    .normalize('NFC')
    .replace(/[<>:"/\\|?*：\s]+/gu, '-')
    .replace(/-+/gu, '-')
    .replace(/^[-.]+|[-.]+$/gu, '')
  const limited = [...replaced]
    .slice(0, MAX_NAME_CODEPOINTS)
    .join('')
    .replace(/[-.]+$/gu, '')
  return checkName(limited) === null ? limited : ''
}

/**
 * 给一个任务分配图名：标题清洗后优先；同名冲突加任务目录名后缀，再冲突加序号。
 *
 * 判断「同一张图」用 `title`（`task rename` 会改目录名但 `title` 不变），
 * 所以调用方应先把已占用的名字传进来。
 */
export function workflowNameFor(
  task: Pick<TaskFact, 'title' | 'taskDir'>,
  taken: Iterable<string> = [],
): string {
  const used = new Set([...taken].map((name) => name.toLowerCase()))
  const dirName = basename(task.taskDir)
  const base = cleanWorkflowName(task.title) || cleanWorkflowName(dirName) || 'specrune-task'
  if (!used.has(base.toLowerCase())) return base
  const suffix = cleanWorkflowName(dirName) || 'task'
  let candidate = cleanWorkflowName(`${base}-${suffix}`) || `${base}-task`
  let index = 2
  while (used.has(candidate.toLowerCase())) {
    candidate = cleanWorkflowName(`${base}-${suffix}-${index}`) || `${base}-task-${index}`
    index += 1
  }
  return candidate
}

/** 一个步骤的提示词：任务坐标 + 步骤标题 + 该看什么。 */
function stepPrompt(task: TaskFact, step: WorkflowStep): string {
  return [
    `你在跟随 SpecRune 任务 \`${task.taskRef}\`，现在是第 ${step.id} 步：${step.title}。`,
    '',
    '先读任务目录下的 prd.md / design.md / implement.md（存在哪个读哪个），按 implement.md 的清单推进这一步；',
    '完成后把对应的 checkbox 勾上，并继续下一步。任务目录见资源卡（只读）。',
  ].join('\n')
}

/**
 * 步骤节点：编号 + 预设中文名 / icon / color，未知步骤退回编号 + `workflow.md` 的标题。
 * 编号是 SpecRune 的步骤坐标（`1.1`、`2.1`），卡片上一眼能对上 `--step`。
 *
 * 子代理做过的步骤**始终**带「[子代理] 」前缀（历史来源要看得见）；子代理正在做的当前步骤
 * 再追加「（执行中）」。来源是既成事实，不随活跃窗口闪回。
 * 推断步骤（1.5 / 2.4）追加「（推断）」/「（可能回滚）」——用户知道这不是显式进度。
 */
function stepNode(task: TaskFact, step: ShownStep, index: number): StepNode {
  const preset = SPECRUNE_STEP_PRESETS[step.id]
  const look = preset === undefined ? undefined : presetAppearance(preset.preset)
  const base = preset?.description ?? `SpecRune 任务 ${task.taskRef} 的第 ${step.id} 步`
  const subagent = step.via === 'subagent' || step.active === true
  const inferred = step.inferred === true ? (step.id === '2.4' ? '（可能回滚）' : '（推断）') : ''
  const description =
    step.via === 'subagent' || step.active === true
      ? `[子代理] ${base}${step.active === true ? '（执行中）' : ''}${inferred}`
      : `${base}${inferred}`
  return {
    id: step.id,
    type: NODE_TYPE,
    position: { x: STEP_X, y: STEP_Y + index * STEP_GAP },
    data: {
      label: preset === undefined ? `${step.id} ${step.title}` : `${step.id} ${preset.label}`,
      description,
      ...(subagent ? { via: 'subagent' as const } : {}),
      ...(look === undefined ? {} : { icon: look.icon, color: look.color }),
      prompt: stepPrompt(task, step),
    },
  }
}

/**
 * 资源里写的路径：**仓库根相对**（`run/file` 按实例 cwd = `repoRoot` 解析，
 * `join(cwd, value)` 正好落回任务目录）。任务目录不在仓库根下（异常场景）时回退绝对路径：
 * 预览会失败，但不影响图结构。
 */
function artifactValue(task: TaskFact, file: string): string {
  const full = join(task.taskDir, file)
  const rel = relative(task.repoRoot, full)
  const outside = rel === '' || rel === '..' || rel.startsWith(`..${sep}`) || isAbsolute(rel)
  return outside ? full : rel
}

/** 任务目录里存在的产物文件 → 资源节点（中文名，按存在顺序排一列，相邻间隔 256）。 */
function artifactNodes(
  task: TaskFact,
  files?: ProjectFiles,
): { nodes: WorkflowNode[]; ids: Map<string, string> } {
  const nodes: WorkflowNode[] = []
  const ids = new Map<string, string>()
  let index = 0
  for (const artifact of ARTIFACTS) {
    const path = join(task.taskDir, artifact.file)
    if (files ? files.size(path) === undefined : !existsSync(path)) continue
    const id = artifactId(artifact.file)
    const items: ResourceItem[] = [
      {
        kind: 'file',
        value: artifactValue(task, artifact.file),
        note: `SpecRune 任务 ${task.taskRef} 的 ${artifact.file}，只读。`,
      },
    ]
    nodes.push({
      id,
      type: RESOURCE_TYPE,
      position: { x: RESOURCE_X, y: RESOURCE_Y + index * RESOURCE_GAP },
      data: {
        label: artifact.label,
        description: `跟随任务产物：${artifact.file}`,
        items,
        // 任务已完成：产物是终态成品，没有下游读者是正常的（校验不再报 `resource_unread`）。
        ...(task.phase === 'finish' ? { final: true as const } : {}),
        // 默认开着画布展示（模板视图也认）：卡片上直接看到 md，点开走 `run/file` 的派生分支。
        // 任务产物都是 Markdown，展示项固定是第 0 项。展示区高 200：整张卡 38 + 200 = 238，
        // 资源列间距 256 放得下（默认 m 的 232 会让相邻两张叠 14px）。
        view: { ...defaultView('markdown', 0), height: 200 },
      },
    })
    ids.set(artifact.file, id)
    index += 1
  }
  return { nodes, ids }
}

/**
 * 派生图的默认设置：产出根目录 = 仓库根（`.`）。
 *
 * 资源路径是**仓库根相对**的（`.specrune/tasks/<task>/…`）。`run/file` 对「被步骤写的资源」会先拼
 * 产出根目录（`itemLocation` → `resolveItemPath`），这里若写 taskRef，相对路径会被拼成
 * `.specrune/tasks/<task>/.specrune/tasks/<task>/…`。派生图不可执行，这个字段只影响资源路径解析。
 */
function derivedSettingsOf(user: WorkflowSettings | undefined): WorkflowSettings {
  const merged: WorkflowSettings = { outputRoot: WORKSPACE_ROOT, ...user }
  // 用户传了显式的 `outputRoot: undefined`（可选键的常见写法）：不能把默认值冲掉。
  if (merged.outputRoot === undefined) merged.outputRoot = WORKSPACE_ROOT
  return merged
}

/**
 * 把用户存的设置合并到一份派生图文档上（用户的赢）。
 *
 * 实例 / 投影里的图可能是在用户改设置**之前**生成的：它们自带旧的 `settings`，读出来要按
 * `derived-settings/` 里的现值再盖一次，否则改了设置重开图还是旧值。
 */
export function withDerivedSettings(
  document: WorkflowDocument,
  settings: WorkflowSettings | undefined,
): WorkflowDocument {
  return { ...document, settings: derivedSettingsOf(settings) }
}

/**
 * 生成派生图：要画的步骤排一列（`x=80`、间隔 132），任务产物排一列（`x=520`、间隔 256），
 * 步骤链与资源读写边只在两端都存在时生成。
 *
 * @param input.task - 任务事实。
 * @param input.steps - 有证据的步骤；空 = 只放一个「任务」节点，仍可打开看。
 * @param input.settings - 用户存的设置（`derived-settings/`）：合并到派生默认值之上，用户的赢。
 */
/**
 * 前置步骤不在时的**替代入边**：`2.4 回滚` 的正常入边是 `2.3 --fail-->`（修复失败才回滚）。
 * `2.3` 没触发（审查一次通过）时，它前面的 `2.2 --fail-->` 正好空着——把 2.4 接在那里，
 * 既是条件边（不和 pass 边混用），也不会孤立。
 *
 * 为什么**不**直接不画 2.4：它有真实证据（检测到 `git stash`），删掉就是「图里缺步骤」，
 * 而这正是用户反复报的问题。宁可让它挂在 2.2 的 fail 分支上。
 */
const STEP_SUBSTITUTE: Readonly<Record<string, { from: string; when: string }>> = {
  '2.4': { from: '2.2', when: 'fail' },
}

export function deriveDocument(input: {
  task: TaskFact
  files?: ProjectFiles
  steps: readonly ShownStep[]
  settings?: WorkflowSettings
  fixReturn?: FixReturn
  reviewExit?: '3.4'
}): WorkflowDocument {
  const task = input.task
  const steps = input.steps
  const nodes: WorkflowNode[] = []
  const edges: WorkflowEdge[] = []
  const stepIds = new Set(steps.map((step) => step.id))

  const addEdge = (source: string, target: string, when?: string): void => {
    const id = makeEdgeId(source, target, when)
    if (edges.some((edge) => edge.id === id)) return
    edges.push({
      id,
      source,
      target,
      sourceHandle: null,
      targetHandle: null,
      ...(when === undefined ? {} : { data: { when } }),
    })
  }

  if (steps.length === 0) {
    nodes.push({
      id: 'task',
      type: NODE_TYPE,
      position: { x: STEP_X, y: STEP_Y },
      data: {
        label: task.title,
        description: `SpecRune 任务 ${task.taskRef}`,
        prompt: [
          `你在跟随 SpecRune 任务 \`${task.taskRef}\`。`,
          '先读任务目录下的 prd.md / design.md / implement.md，按 implement.md 的清单推进。',
        ].join('\n'),
      },
    } satisfies StepNode)
  } else {
    steps.forEach((step, index) => {
      nodes.push(stepNode(task, step, index))
    })
    // 相邻步骤连成链；分支步骤（审查 / 修复）不参与——它们的出边完全由条件决定。
    // **但条件目标一个都不在图里时必须回落到相邻链**，否则它没有出边、后面的步骤全断链
    // （实测：2.2 有 pass→3.2 而 3.2 没触发时，3.4 变成孤立节点）。
    // A confirmed hand-back can skip spec/commit. In that case wrap-up
    // follows the recheck, never the adjacent repair's failure branch.
    const direct = input.reviewExit && stepIds.has('2.2') && stepIds.has(input.reviewExit)
    const branches = stepBranches(input.fixReturn, direct ? input.reviewExit : undefined)
    const branchLive = new Set<string>()
    for (const key of Object.keys(branches)) {
      const [from, to] = key.split('->') as [string, string]
      if (stepIds.has(from) && stepIds.has(to)) branchLive.add(from)
    }
    for (let index = 1; index < steps.length; index += 1) {
      const source = steps[index - 1] as WorkflowStep
      const target = steps[index] as WorkflowStep
      if (direct && target.id === input.reviewExit) continue
      if (BRANCH_STEPS.has(source.id) && branchLive.has(source.id)) continue
      addEdge(source.id, target.id, branches[`${source.id}->${target.id}`])
    }
    // 条件分支：两端都在才画（相邻链跳过了分支步骤，这里补上带条件的边）。
    for (const [key, when] of Object.entries(branches)) {
      const [source, target] = key.split('->') as [string, string]
      if (stepIds.has(source) && stepIds.has(target)) addEdge(source, target, when)
    }
    // 前置步骤不在时的替代入边：`2.4` 的正常入边是 `2.3 --fail-->`；2.3 没触发时接到
    // `2.2 --fail-->` 上（同样带条件，不混用）。
    for (const [id, rule] of Object.entries(STEP_SUBSTITUTE)) {
      if (!stepIds.has(id) || !stepIds.has(rule.from)) continue
      // 已经有入边（相邻链连上了）就不要再加：否则同一条 2.2→2.4 会出现「无条件 + fail」两条，
      // 变成 mixed_conditional_edges 和重复 predecessor（实测回归）。
      if (edges.some((edge) => edge.target === id)) continue
      const prereq = Object.keys(branches).find((key) => key.endsWith(`->${id}`))
      const prereqIn = prereq !== undefined && stepIds.has(prereq.split('->')[0] as string)
      if (prereqIn) continue
      addEdge(rule.from, id, rule.when)
    }
    // 补链：分支步骤跳过了相邻链后，它后面的步骤可能没有入边（实测 2.2→2.3 走了 fail、
    // 2.3→2.1 走了回环，3.3 就成孤立节点）。给没有入边的非首步骤连到前一个步骤。
    const hasIncoming = new Set<string>()
    for (const edge of edges) {
      if (stepIds.has(edge.source) && stepIds.has(edge.target)) hasIncoming.add(edge.target)
    }
    for (let index = 1; index < steps.length; index += 1) {
      const target = steps[index] as WorkflowStep
      if (hasIncoming.has(target.id)) continue
      const source = steps[index - 1] as WorkflowStep
      // 分支步骤补的边也要带条件：它已经有 pass/fail 边，再挂一条无条件边就是 mixed
      //（实测 2.3 有 pass→2.1 回环，补链又给 2.3→3.3 无条件边 → 混用告警）。
      let when: string | undefined
      if (BRANCH_STEPS.has(source.id)) {
        const taken = new Set(
          edges
            .filter((edge) => edge.source === source.id)
            .map((edge) => edge.data?.when)
            .filter((value): value is string => typeof value === 'string'),
        )
        when = taken.has('pass') ? 'fail' : 'pass'
      }
      addEdge(source.id, target.id, when)
    }
  }

  const artifacts = artifactNodes(task, input.files)
  nodes.push(...artifacts.nodes)
  // 资源读写边只连已触发的步骤与存在的产物。
  for (const rule of RESOURCE_EDGES) {
    const resource = artifacts.ids.get(rule.file)
    if (resource === undefined || !stepIds.has(rule.step)) continue
    if (rule.read === true) addEdge(resource, rule.step)
    else addEdge(rule.step, resource)
  }

  return {
    nodes,
    edges,
    viewport: { x: 0, y: 0, zoom: 1 },
    settings: derivedSettingsOf(input.settings),
  }
}
