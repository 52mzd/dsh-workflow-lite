/**
 * SpecRune 任务投影。步骤集合由会话信号、历史投影与产物大小共同决定。
 * 仓库文件的访问由各宿主负责，这里只消费事实。
 */

import { isStep } from '../../shared/model.ts'
import type { WorkflowDocument } from '../../shared/types.ts'
import { nativeReviewSteps, type ReviewSteps } from './reviewSteps.ts'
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
export function stepPreset(
  id: string,
  roles: ReviewSteps = nativeReviewSteps,
): SpecruneStepPreset | undefined {
  if (id === roles.work) return SPECRUNE_STEP_PRESETS[nativeReviewSteps.work]
  if (id === roles.review) return SPECRUNE_STEP_PRESETS[nativeReviewSteps.review]
  if (id === roles.fix) return SPECRUNE_STEP_PRESETS[nativeReviewSteps.fix]
  if (id === roles.exit) return SPECRUNE_STEP_PRESETS[nativeReviewSteps.exit]
  if (id === roles.rollback) return SPECRUNE_STEP_PRESETS['2.4']
  return roles.review === nativeReviewSteps.review ? SPECRUNE_STEP_PRESETS[id] : undefined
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
  /** 推断步骤（1.5 / 2.4）：卡片上标「（推断）」/「（可能回滚）」。 */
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
  return steps.map((step) => (step.id === id ? { ...step, active: true as const } : step))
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
 * 产物证据：任务目录里已有**实质内容**的任务文档 → 对应步骤一定做过。
 * 会话信号可能缺失（老投影没记 owner、会话记录被清、写入方式没被识别）——这是兜底。
 * 阈值 800 字节：`specrune task create` 的 prd 骨架远小于它（实测所有真实 prd ≥ 1KB）。
 */
export function artifactEvidence(
  size: (name: string) => number,
  roles: ReviewSteps = nativeReviewSteps,
): TriggeredStep[] {
  const out: TriggeredStep[] = []
  if (['prd.md', 'design.md', 'implement.md'].some((name) => size(name) > 800)) {
    out.push({ id: '1.1', via: 'main' })
  }
  if (['implement.jsonl', 'check.jsonl'].some((name) => size(name) > 0)) {
    out.push({ id: '1.3', via: 'main' })
  }
  if (size('review.md') > 0) out.push({ id: roles.review, via: 'main' })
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
  for (const step of fresh) map.set(step.id, { ...map.get(step.id), ...step })
  return [...map.values()]
}

/** 算派生图步骤集合的唯一入口：并集 → 按定义展示 → 产物证据兜底。 */
export interface ResolveStepsInput {
  /** 任务定义的步骤（workflow.md）。 */
  defs: readonly WorkflowStep[]
  phase: TaskFact['phase']
  /** 投影缓存；`null` 表示没有投影。 */
  projection: { steps?: readonly ShownStep[]; document?: WorkflowDocument } | null
  /** 本次重算出来的步骤（空 = 没重算）。 */
  fresh: readonly TriggeredStep[]
  artifacts: readonly TriggeredStep[]
}

/**
 * 派生图的步骤集合**只能**从这里算（看图加载 / 实例恢复 / 跟随缓存 / 派发计划都调它）。
 * 四条规则（缺一条就会复现 2026-12-07 那批 bug）：
 * 1. **并集**：重算只认出几步时，不能丢掉投影已有的步骤；
 * 2. **按定义展示**：`shownSteps` 用任务定义补 title / 顺序；
 * 3. **产物证据兜底**：任务文档已有实质内容就算这一步做过（老投影没有 owner 会话时也能补）；
 * 4. **顺序由定义决定**：`withArtifactEvidence` 按 `defs` 重排，追加末尾会连错相邻链。
 */
export function resolveSteps(input: ResolveStepsInput): ShownStep[] {
  const { defs, phase, projection, fresh, artifacts } = input
  let base: WorkflowStep[]
  if (projection !== null && fresh.length === 0) {
    // 没重算：投影的 `document` + `steps` 就是完整结构（保留定义外的历史 id，别过滤掉）。
    base = mergeSteps(projection.document ?? EMPTY_DOCUMENT, projection.steps ?? [])
  } else {
    const union = projection === null ? fresh : unionSteps(projection.steps ?? [], fresh)
    base = shownSteps(defs, union, phase)
  }
  // 补进来的步骤没有 `at`（不影响时间推断：拿不到时间时调用方有 `savedAt` 兜底）。
  return withArtifactEvidence(defs, artifacts, base) as ShownStep[]
}

const EMPTY_DOCUMENT: WorkflowDocument = {
  nodes: [],
  edges: [],
  viewport: { x: 0, y: 0, zoom: 1 },
}

/** 把产物证据补进步骤列表（缺的才补，标题用任务定义）。 */
export function withArtifactEvidence(
  defs: readonly WorkflowStep[],
  artifacts: readonly TriggeredStep[],
  steps: readonly WorkflowStep[],
): WorkflowStep[] {
  const have = new Set(steps.map((step) => step.id))
  const extra = artifacts.filter((entry) => !have.has(entry.id))
  // 没有要补的步骤就**原样返回**（尊重投影里已有的顺序）：重排只在「补了东西」时做，
  // 否则历史图的顺序会被这次解析改写。
  if (extra.length === 0) return [...steps]
  const keep = new Set([...have, ...extra.map((entry) => entry.id)])
  const byId = new Map(steps.map((step) => [step.id, step]))
  // **按任务定义的步骤顺序重排**：追加到末尾会把 1.1 排到最后、还和 2.2 连成相邻链（实测事故）。
  const ordered = defs.filter((step) => keep.has(step.id)).map((step) => byId.get(step.id) ?? step)
  // 定义里没有的（测试哨兵、旧图遗留 id）保持原相对顺序，追加在末尾。
  const defined = new Set(defs.map((step) => step.id))
  const rest = steps.filter((step) => !defined.has(step.id))
  return [...ordered, ...rest]
}

/**
 * 从图里提取步骤（不带 `at`）：旧格式投影的 `steps` 被清空时，图里的步骤节点仍能用来重建结构——
 * 让资源路径按**当前** `taskDir` 重新算（任务归档后投影里记的还是旧目录）。
 */
/** 步骤编号的形状（`1.1`、`2.4`）：任务占位节点（`task`）不算步骤。 */
const STEP_ID = /^\d+\.\d+$/u

/**
 * 从图里提取步骤：只认**标准步骤编号**（任务占位节点 `task` 不算）。
 * 旧格式投影的 `steps` 被清空时，图里的步骤节点仍能用来重建结构。
 */
export function stepsFromDocument(document: WorkflowDocument): ShownStep[] {
  return document.nodes
    .filter((node) => isStep(node) && STEP_ID.test(node.id))
    .map((node) => {
      const data = node.data as { label?: unknown }
      const title = typeof data.label === 'string' ? data.label : node.id
      return { id: node.id, title }
    })
}

/**
 * 重建步骤表：**图与投影 `steps` 的并集**（图里有的都要画，投影 `steps` 里图没画到的也补上），
 * 每一步的 `via` / `inferred` / `at` / `title` 以投影 `steps` 为准（那是当下算出来的）。
 *
 * 为什么不用单侧：旧格式投影的 `steps` 可能被清空、或与图对不上；只用 `steps` 会丢图里的步骤，
 * 只用图会丢 `via`（子代理）/ `inferred`（推断）标记。
 */
export function mergeSteps(document: WorkflowDocument, steps: readonly ShownStep[]): ShownStep[] {
  const docSteps = stepsFromDocument(document)
  const byId = new Map(steps.map((step) => [step.id, step]))
  const merged: ShownStep[] = []
  const seen = new Set<string>()
  for (const step of docSteps) {
    const known = byId.get(step.id)
    merged.push(known === undefined ? step : { ...step, ...known })
    seen.add(step.id)
  }
  // 图里没画到的步骤（投影 `steps` 里有）：图会由 `deriveDocument` 按步骤表重新生成，补在后面。
  for (const step of steps) {
    if (seen.has(step.id) || !STEP_ID.test(step.id)) continue
    merged.push(step)
  }
  return merged
}
