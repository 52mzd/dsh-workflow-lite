/**
 * SpecRune 任务投影。步骤集合由会话信号、历史投影与产物大小共同决定。
 * 仓库文件的访问由各宿主负责，这里只消费事实。
 */

import { NODE_TYPE, type WorkflowDocument } from '../../shared/types.ts'
import { nativeReviewSteps, type ReviewSteps, reviewSteps } from './reviewSteps.ts'
import type { TriggeredStep, WorkflowStep } from './stepDefinitions.ts'

/** `specrune-task` 服务交过来的任务事实（字段与约束见 `SPECRUNE-BRIDGE.md`）。 */
export interface TaskFact {
  /** 仓库内相对路径，原样（不做归一）。 */
  taskRef: string
  /** 任务目录绝对路径。 */
  taskDir: string
  /** 仓库根绝对路径。 */
  repoRoot: string
  title: string
  /** 原始状态（`planning` / `in_progress` / `completed` / 自定义）。 */
  status: string
  /** 绘制用的语义阶段。 */
  phase: 'plan' | 'execute' | 'finish'
  /** 指针指向的目录已不存在。 */
  stale: boolean
}

/**
 * SpecRune 步骤 → 步骤库预设（方案 A：映射与预设都在 workflow-lite 端）。
 * 预设只提供展示数据（中文名、icon、color、文案），节点 id 仍是步骤编号。
 */
export interface SpecruneStepPreset {
  /** 步骤库预设 id（`shared/appearance.ts` 的 `KIND_LOOK` 认得它）。 */
  preset: string
  /** 卡片上的中文名（与 `i18n/library.ts` 的中文一致）。 */
  label: string
  /** 一句话说明（给人看，不进计划）。 */
  description: string
}

/** 14 个 SpecRune 步骤的预设映射；未知步骤回退 `workflow.md` 的标题、不带头像与颜色。 */
export const SPECRUNE_STEP_PRESETS: Readonly<Record<string, SpecruneStepPreset>> = {
  '1.0': { preset: 'create-task', label: '创建任务', description: '建任务目录与 prd 骨架' },
  '1.1': { preset: 'explore', label: '需求探索', description: '把需求问清楚，写下验收标准' },
  '1.2': { preset: 'research', label: '调研', description: '查资料，定取舍' },
  '1.3': { preset: 'context', label: '配置上下文', description: '挑规范与技能，定注入内容' },
  '1.4': { preset: 'activate', label: '激活任务', description: '把会话绑到这个任务上' },
  '1.5': { preset: 'criteria', label: '完成标准', description: '写清验收条件' },
  '2.1': { preset: 'implement', label: '实现', description: '按计划动手改' },
  '2.2': { preset: 'review', label: '审查', description: '独立检查，给出通过与否' },
  '2.3': { preset: 'fix', label: '修复', description: '按审查结论逐条修' },
  '2.4': { preset: 'rollback', label: '回滚', description: '撤销这一步的改动' },
  '3.1': { preset: 'retrospective', label: '调试复盘', description: '把这次的问题归因' },
  '3.2': { preset: 'spec-update', label: '更新规范', description: '把学到的写回规范' },
  '3.3': { preset: 'commit', label: '提交', description: '提交这一轮的改动' },
  '3.4': { preset: 'report', label: '汇总', description: '写给人看的结论' },
}

/** 同一个编号在不同指南里含义不同。非默认工作流只复用已知角色的预设。 */
function standardId(id: string, roles: ReviewSteps): string | undefined {
  if (id === roles.work) return nativeReviewSteps.work
  if (id === roles.review) return nativeReviewSteps.review
  if (id === roles.fix) return nativeReviewSteps.fix
  if (id === roles.exit) return nativeReviewSteps.exit
  if (id === roles.rollback) return '2.4'
  if (roles.review === '2.4') return TDD_PRESETS[id]
  return roles.review === nativeReviewSteps.review ? id : undefined
}

export function stepPreset(
  id: string,
  roles: ReviewSteps = nativeReviewSteps,
): SpecruneStepPreset | undefined {
  const original = standardId(id, roles)
  return original ? SPECRUNE_STEP_PRESETS[original] : undefined
}

/** TDD 指南没有独立调研步骤，收尾的编号也比默认指南提前一项。 */
const TDD_PRESETS: Readonly<Record<string, string>> = {
  '1.0': '1.0',
  '1.1': '1.1',
  '1.2': '1.3',
  '1.3': '1.4',
  '3.2': '3.3',
  '3.3': '3.4',
}

/** 内核指南和旧版短标题。编号与角色都相同的自定义操作仍须保留项目原文。 */
const GUIDE_TITLES: Readonly<Record<string, RegExp>> = {
  'create-task': /^Create task$/i,
  explore: /^(?:Requirement exploration|Explore|需求)$/i,
  research: /^Research$/i,
  context: /^Configure context$/i,
  activate: /^Activate task$/i,
  criteria: /^(?:Completion|Done) criteria$/i,
  implement: /^(?:Implement|Green\s*[-–—]\s*implement to pass|实施)$/i,
  review: /^Review(?:\s*[-–—]\s*fresh check)?$/i,
  fix: /^Fix(?: findings and re-review)?$/i,
  rollback: /^Roll ?back$/i,
  retrospective: /^(?:Debug )?retrospective$/i,
  'spec-update': /^(?:Spec update|Update specs?)$/i,
  commit: /^Commit(?: changes| and open the PR)?$/i,
  report: /^(?:Summarise|Wrap-up reminder|Finish|Record and archive on the branch)$/i,
}

export function standardPreset(
  { id, title }: WorkflowStep,
  roles?: ReviewSteps,
): SpecruneStepPreset | undefined {
  const preset = stepPreset(id, roles)
  if (preset && (title === preset.label || GUIDE_TITLES[preset.preset]?.test(title))) return preset
  return undefined
}

/** 旧版短标题只用于核对已有会话信号，不能替换项目原文或凭文档推断进度。 */
const SIGNAL_TITLES: Readonly<Record<string, RegExp>> = {
  '1.0': /^(?:Create|创建)$/i,
  '1.1': /^(?:PRD|Plan)$/i,
  '1.2': /^研究$/,
  '1.3': /^Context$/i,
  '1.4': /^(?:Start|Activate|激活)$/i,
  '2.1': /^Work$/i,
  '2.2': /^(?:Check|评审|审核)$/i,
  '2.3': /^Repair$/i,
  '3.4': /^(?:Wrap up|归档)$/i,
}

/** 无显式编号的会话信号按标准角色查项目编号。没有相符标题时，编号相同也不能算执行过。 */
export function implicitStepIds(defs: readonly WorkflowStep[]): Map<string, string> {
  const roles = reviewSteps(defs)
  const ids = new Map<string, string>()
  for (const step of defs) {
    const id = standardId(step.id, roles)
    if (id && (standardPreset(step, roles) || SIGNAL_TITLES[id]?.test(step.title))) {
      ids.set(id, step.id)
    }
  }
  return ids
}

/**
 * 一步证据都没有时，只画该阶段的**第一步**：`plan` → 1.1（1.0 对已存在的任务必然做过）、
 * `execute` → 2.1、`finish` → 3.4。
 *
 * **只画有证据的步骤**：没有 `--step` / 命令 / 派发记录证明的步骤不画——否则会出现「本次任务
 * 没触发调研，图上却有调研节点」的假进度（用户反馈，req 7）。
 */
function firstStep(steps: readonly WorkflowStep[], phase: TaskFact['phase']): WorkflowStep[] {
  const find = (test: (step: WorkflowStep) => boolean): WorkflowStep[] => {
    const step = steps.find(test)
    return step === undefined ? [] : [step]
  }
  if (phase === 'finish') {
    const last = find((step) => step.id === '3.4')
    return last.length > 0 ? last : find((step) => step.id.startsWith('3.'))
  }
  if (phase === 'plan') return find((step) => step.id.startsWith('1.') && step.id !== '1.0')
  return find((step) => step.id.startsWith('2.'))
}

/**
 * 派生图里要画的一步：`workflow.md` 的步骤 + 来源 / 活跃标记。
 *
 * - `via`：这步由子代理会话跑过、或由派发记录补进来（**历史来源**）——卡片上**始终**带
 *   「[子代理] 」，让用户看见子代理做过什么；
 * - `active`：子代理**现在**正在做这一步——在来源标记后面追加「（执行中）」。
 *
 * 两者分开：来源是既成事实，常驻；活跃只是「现在」的提示，子代理结束后消失。
 */
export interface ShownStep extends WorkflowStep {
  via?: 'subagent'
  active?: true
  /** 仅凭文档、旧图结构或操作推断的步骤，不能据此推进实例。 */
  inferred?: true
  /** 触发这一步的会话事件时间（epoch 毫秒）：派生实例据此给甘特条真实区间。 */
  at?: number
}

/**
 * 把**当前步骤**标成子代理正在执行（子代理活跃时用）：`active: true`，卡片据此加
 * 「[子代理] 」前缀。不在图里的 id（`null` 或找不到）原样返回。
 *
 * 与 `shownSteps` 的来源标记互补：来源标记回答「这一步是子代理跑过的」，这里回答「子代理
 * 现在正在做这一步」——后者不依赖子代理跑 `--step`，子代理结束后由调用方不再传 active。
 */
export function markActiveStep(steps: readonly ShownStep[], id: string | null): ShownStep[] {
  if (id === null) return [...steps]
  return steps.map((step) =>
    step.id === id && !step.inferred ? { ...step, active: true as const } : step,
  )
}

/**
 * 派生图要显示的步骤：**只画有证据的步骤**（req 7）。
 *
 * - 触发集合非空（`--step` / 命令 / 派发记录）→ 只画它们，按 `workflow.md` 顺序，不补全；
 * - 触发集合空（或全落在步骤表外，例如 workflow.md 换了版本）→ 只画该阶段的第一步
 *   （见 {@link firstStep}）。
 *
 * 只画有证据的步骤：没有证据的步骤画出来就是假进度（「没触发调研却有调研节点」）。
 */
export function shownSteps(
  steps: readonly WorkflowStep[],
  triggered: readonly TriggeredStep[],
  phase: TaskFact['phase'],
): ShownStep[] {
  const fired = new Map(triggered.map((entry) => [entry.id, entry]))
  const pick = (ids: Iterable<string>): ShownStep[] => {
    const wanted = new Set(ids)
    return steps
      .filter((step) => wanted.has(step.id))
      .map((step) => {
        const entry = fired.get(step.id)
        return {
          ...step,
          ...(entry?.via === 'subagent' ? { via: 'subagent' as const } : {}),
          ...(entry?.inferred === true ? { inferred: true as const } : {}),
          ...(entry?.at === undefined ? {} : { at: entry.at }),
        }
      })
  }
  const shown = pick(fired.keys())
  if (shown.length > 0) return shown
  return pick(firstStep(steps, phase).map((step) => step.id))
}

/**
 * 任务目录中的文档只补展示，不能证明步骤执行。
 * 阈值 800 字节：`specrune task create` 的 prd 骨架远小于它（实测所有真实 prd ≥ 1KB）。
 */
export function artifactEvidence(
  size: (name: string) => number,
  roles: ReviewSteps = nativeReviewSteps,
  defs?: readonly WorkflowStep[],
  hasResearch?: () => boolean,
): TriggeredStep[] {
  // 有项目定义时只认已核实的语义，同一编号在 TDD 中可能对应其他步骤。
  const ids = new Map<string, string>()
  for (const step of defs ?? []) {
    const preset = standardPreset(step, roles)
    if (preset) ids.set(preset.preset, step.id)
  }
  const explore = defs ? ids.get('explore') : '1.1'
  const research = ids.get('research')
  const context = defs ? ids.get('context') : '1.3'
  const review = defs ? ids.get('review') : roles.review
  const out: TriggeredStep[] = []
  if (explore && ['prd.md', 'design.md', 'implement.md'].some((name) => size(name) > 800)) {
    out.push({ id: explore, via: 'main' })
  }
  if (research && hasResearch?.()) out.push({ id: research, via: 'main', inferred: true })
  if (context && ['implement.jsonl', 'check.jsonl'].some((name) => size(name) > 0)) {
    out.push({ id: context, via: 'main' })
  }
  if (review && size('review.md') > 0) out.push({ id: review, via: 'main' })
  return out
}

/**
 * 合并「投影里已有的步骤」与「本次重算出来的步骤」：**并集**，重算的字段优先。
 * 不能二选一——重算常只认出最近几步（如只认出 3.4），直接用会把投影里已有的 1.0/2.1 全丢掉，
 * 实例里就只剩一步（实测事故）。
 */
export function unionSteps(
  base: readonly { id: string; via?: unknown; inferred?: unknown; at?: unknown }[],
  fresh: readonly TriggeredStep[],
): TriggeredStep[] {
  const map = new Map<string, TriggeredStep>()
  for (const step of base) {
    map.set(step.id, {
      id: step.id,
      via: step.via === 'subagent' ? 'subagent' : 'main',
      ...(step.inferred === true ? { inferred: true as const } : {}),
      ...(typeof step.at === 'number' ? { at: step.at } : {}),
    })
  }
  for (const step of fresh) {
    const old = map.get(step.id)
    // 推断不能覆盖已核实的执行，真记录也不能继承推断的标记或时间。
    if (old && !old.inferred && step.inferred) continue
    if (!old || old.inferred) map.set(step.id, step)
    else map.set(step.id, { ...old, ...step, ...(old.via === 'subagent' && { via: old.via }) })
  }
  return [...map.values()]
}

/** 算派生图步骤集合的唯一入口：并集 → 按定义展示 → 产物证据兜底。 */
export interface ResolveStepsInput {
  /** 任务定义的步骤（workflow.md）。 */
  defs: readonly WorkflowStep[]
  phase: TaskFact['phase']
  /** 投影缓存；`null` 表示没有投影。 */
  projection: {
    version?: number
    signals?: number
    steps?: readonly ShownStep[]
    document?: WorkflowDocument
    currentStep?: string
    task?: Pick<TaskFact, 'phase'>
  } | null
  /** 宿主已逐份校验多路缓存，合并后不能再根据某一份的版本认领其他卡片。 */
  confirmed?: ReadonlySet<string>
  /** 本次重算出来的步骤（空 = 没重算）。 */
  fresh: readonly TriggeredStep[]
  artifacts: readonly TriggeredStep[]
}

/**
 * 派生图的步骤集合**只能**从这里算（看图加载 / 实例恢复 / 跟随缓存 / 派发计划都调它）。
 * 图、旧步骤和新记录均可能不完整。按当前定义补标题、排序，保留旧编号的相对顺序。
 * 旧记录可用同号调用补时间，新调用与文档不能凭空引入未定义的编号。
 */
export function resolveSteps(input: ResolveStepsInput): ShownStep[] {
  const { defs, phase, projection, fresh, artifacts } = input
  const saved = mergeSteps(projection?.document, projection?.steps ?? [])
  const confirmed = input.confirmed ?? recordedStepIds(projection)
  const defined = new Set(defs.map((step) => step.id))
  const previous = new Set(saved.filter((step) => !step.inferred).map((step) => step.id))
  const current = fresh.filter((step) => defined.has(step.id) || previous.has(step.id))
  // 早期版本会把单独的阶段预览一起存入 steps。没有来源、时间或游标时只保留展示。
  const only = saved.length === 1 ? saved[0] : undefined
  if (
    current.length &&
    only &&
    !only.at &&
    !only.via &&
    !only.inferred &&
    !confirmed.has(only.id) &&
    only.id === firstStep(defs, projection?.task?.phase ?? phase)[0]?.id
  ) {
    saved.pop()
  }
  // 旧标题卡只提供结构。后到的实际回执仍能接管同号卡片。
  for (const step of saved) {
    if (!confirmed.has(step.id)) step.inferred = true
  }
  const combined = unionSteps(saved, current)
  // 没有新增记录时，保留旧编号在原图中的位置；新记录到达后按定义排列，旧编号留在末尾。
  const keep = new Set(combined.map((step) => step.id))
  const order = keep.size ? defs.filter((step) => keep.has(step.id)) : [...defs]
  for (const [index, { id, title }] of saved.entries()) {
    if (defined.has(id)) continue
    if (current.length) order.push({ id, title })
    else order.splice(index, 0, { id, title })
  }
  const base = projection && combined.length === 0 ? [] : shownSteps(order, combined, phase)
  if (!combined.length && base[0] && artifacts.some((item) => item.id === base[0]?.id)) {
    base[0] = { ...base[0], inferred: true }
  }
  return withArtifactEvidence(defs, artifacts, base)
}

/**
 * 非托管旧投影曾把文档卡和预览卡一起写入 steps。只认有来源或有效事件时间的记录。
 * 有受管游标的步骤表及已知只保存执行记录的版本允许无时间回执。未知版本逐条核实。
 */
export function recordedStepIds(
  projection: ResolveStepsInput['projection'] | undefined,
): Set<string> {
  const steps = projection?.steps ?? []
  const cursor = projection?.currentStep
  const receipts =
    (projection?.version === 6 && projection.signals === 8) ||
    (typeof cursor === 'string' &&
      STEP_ID.test(cursor) &&
      steps.some((step) => step?.id === cursor && !step.inferred))
  const ids = new Set<string>()
  for (const step of steps) {
    if (typeof step?.id !== 'string' || !STEP_ID.test(step.id) || step.inferred) continue
    // 旧缓存会显式保存 main。现在的展示类型只保留 subagent。
    const via: unknown = step.via
    if (
      receipts ||
      via === 'main' ||
      via === 'subagent' ||
      (typeof step.at === 'number' && step.at > 0 && Number.isFinite(new Date(step.at).getTime()))
    ) {
      ids.add(step.id)
    }
  }
  return ids
}

/** 执行记录只能来自步骤表或本次调用。旧图、阶段预览和文档均可单独形成展示卡。 */
export function recordedSteps(
  shown: readonly ShownStep[],
  projection: ResolveStepsInput['projection'],
  fresh: readonly TriggeredStep[],
): ShownStep[] {
  const known = recordedStepIds(projection)
  for (const step of fresh) {
    if (!step.inferred) known.add(step.id)
  }
  return shown.filter((step) => !step.inferred && known.has(step.id))
}

/** 把产物证据补进步骤列表（缺的才补，标题用任务定义）。 */
export function withArtifactEvidence(
  defs: readonly WorkflowStep[],
  artifacts: readonly TriggeredStep[],
  steps: readonly ShownStep[],
): ShownStep[] {
  const have = new Set(steps.map((step) => step.id))
  const extra = artifacts.filter((entry) => !have.has(entry.id))
  // 没有要补的步骤就**原样返回**（尊重投影里已有的顺序）：重排只在「补了东西」时做，
  // 否则历史图的顺序会被这次解析改写。
  if (extra.length === 0) return [...steps]
  const keep = new Set([...have, ...extra.map((entry) => entry.id)])
  const byId = new Map(steps.map((step) => [step.id, step]))
  // **按任务定义的步骤顺序重排**：追加到末尾会把 1.1 排到最后、还和 2.2 连成相邻链（实测事故）。
  const ordered = defs
    .filter((step) => keep.has(step.id))
    .map((step) => byId.get(step.id) ?? { ...step, inferred: true as const })
  // 定义里没有的（测试哨兵、旧图遗留 id）保持原相对顺序，追加在末尾。
  const defined = new Set(defs.map((step) => step.id))
  const rest = steps.filter((step) => !defined.has(step.id))
  return [...ordered, ...rest]
}

/** 步骤编号的形状（`1.1`、`2.4`）：任务占位节点（`task`）不算步骤。 */
const STEP_ID = /^\d+\.\d+$/u

/**
 * 从图里提取步骤：只认**标准步骤编号**（任务占位节点 `task` 不算）。
 * 旧格式投影的 `steps` 被清空时，图里的步骤节点仍能用来重建结构。
 */
export function stepsFromDocument(document: WorkflowDocument): ShownStep[] {
  const steps: ShownStep[] = []
  for (const node of document.nodes) {
    // 最初的投影省略 type 或写作 step，不能把其他类型（包括控制卡）当成步骤。
    if (typeof node?.id !== 'string' || !STEP_ID.test(node.id)) continue
    const type: unknown = node.type
    if (type !== undefined && type !== NODE_TYPE && type !== 'step') continue
    const data = node.data as { label?: unknown } | undefined
    const label = typeof data?.label === 'string' ? data.label : ''
    const title =
      label === node.id || label.startsWith(`${node.id} `)
        ? label.slice(node.id.length).trim()
        : label
    steps.push({ id: node.id, title, inferred: true })
  }
  return steps
}

/**
 * 重建步骤表：**图与投影 `steps` 的并集**（图里有的都要画，投影 `steps` 里图没画到的也补上），
 * 每一步的 `via` / `inferred` / `at` / `title` 以投影 `steps` 为准（那是当下算出来的）。
 *
 * 为什么不用单侧：旧格式投影的 `steps` 可能被清空、或与图对不上；只用 `steps` 会丢图里的步骤，
 * 只用图会丢 `via`（子代理）/ `inferred`（推断）标记。
 */
export function mergeSteps(
  document: WorkflowDocument | undefined,
  steps: readonly ShownStep[],
): ShownStep[] {
  const byId = new Map<string, ShownStep>()
  if (document) {
    for (const step of stepsFromDocument(document)) byId.set(step.id, step)
  }
  for (const step of steps) {
    if (typeof step?.id !== 'string' || !STEP_ID.test(step.id)) continue
    const title = typeof step.title === 'string' ? step.title : (byId.get(step.id)?.title ?? '')
    byId.set(step.id, { ...step, title })
  }
  return [...byId.values()]
}
