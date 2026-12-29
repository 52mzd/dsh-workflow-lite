/**
 * dsh-workflow-lite — 消费 SpecRune 的 `specrune-task` 服务：任务出现时建**一次**派生实例，
 * 之后每次收到通知都重新读会话里已触发的步骤：图只画有证据的步骤、状态跟着
 * 推进（图结构只随这些步骤变，当前步骤由状态表达）。
 *
 * 依赖方向：SpecRune provide、这里 inject（可选依赖）。对方不在时这段不执行，插件照常工作。
 * 派生实例只在内存里（见 `host/runs/derived.ts`）：不写图副本、不写状态文件、不占
 * `index.current[session]`。
 *
 * 图结构来自会话事件里的 `--step`（以本任务的 `task create` 为边界；没有 create 时退回
 * `task start`；子代理会话里的 `--step` 也算，见 `readTriggeredSteps`）；一步都没触发时按任务
 * 事实的 `phase` 只画该阶段第一步（plan→1.1、execute→2.1、finish→3.4）。状态高亮另读主会话最后
 * 一次 `--step`（`readCurrentStep`），两者互不替代：重复触发同一步、回环时「最后一次」与
 * 「首次触发顺序的最后一项」不是同一个步骤（R2-1）。
 *
 * @module @xiaoso/dsh-workflow-lite/sources/specrune/task
 */

import { realpathSync } from 'node:fs'
import type { Context } from '@deepseek-ai/cordis'
import type { DerivedRuns } from '../../host/runs/derived.ts'
import type { NodePatch, StatePatch } from '../../host/runs/runProgress.ts'
import { readDerivedSettings } from '../../host/store/derivedSettings.ts'
import type { WorkflowDocument } from '../../shared/types.ts'
import { readProjection, saveProjection } from './cache.ts'
import {
  deriveDocument,
  markActiveStep,
  resolveHistorySteps,
  type ShownStep,
  type TaskFact,
  withDerivedSettings,
} from './graph.ts'
import { mergeSteps, recordedSteps } from './projection.ts'
import { reviewSteps } from './reviewSteps.ts'
import {
  readCurrentStepAt,
  readSessionCursor,
  readTriggeredSteps,
  type SessionQueryLike,
  subagentActive,
  type TriggeredStep,
  type WorkflowStep,
} from './steps.ts'
import type { FollowPort, FollowTask } from './tasks.ts'

/** ensure 路径的会话缓存上限（毫秒）：assemble 每轮一次，3 秒覆盖同轮多次调用、跨轮必重读。 */
export const ENSURE_CACHE_MS = 3_000

/** `specrune-task` 服务的最小面（同进程服务，不是 import 对方的代码）。 */
export interface SpecruneTaskServiceLike {
  currentTask(sessionId: string): Promise<TaskFact | null>
  /**
   * 订阅任务切换。`sessionId` 传 `'*'` = 订阅所有会话（画布不知道有哪些会话）。
   * 回调第二个参数是会话 id（通配订阅时用它建实例）。
   */
  onTaskChange(
    sessionId: string,
    cb: (task: TaskFact | null, sessionId: string) => void,
  ): () => void
}

export interface FollowDeps {
  /** 派生实例（进程内，不落盘）。 */
  derived: DerivedRuns
  follow: FollowPort
  /** 会话查询（可选）：能读到 `--step` 就精确到步骤。 */
  sessionQuery?: () => SessionQueryLike | undefined
  /** 数据目录：给了才写投影缓存（`graph/load` 靠它秒开，J）。 */
  dataDir?: () => string
  warn: (message: string) => void
}

/** 两个任务目录是不是同一个（`workspaceRegistry` 的 realpath 与 assemble 的 cwd 可能差符号链接）。 */
function sameDir(left: string, right: string): boolean {
  if (left === right) return true
  try {
    return realpathSync(left) === realpathSync(right)
  } catch {
    return false
  }
}

/** `phase` → 该阶段第一个步骤的编号前缀（找不到就退回第一个步骤）。 */
const PHASE_PREFIX: Record<'plan' | 'execute', string> = { plan: '1.', execute: '2.' }

/** 按 `phase` 挑一个代表步骤：`finish` 不挑（整张图结束）。 */
function phaseStep(ids: readonly string[], phase: TaskFact['phase']): string | null {
  if (phase === 'finish') return null
  const candidates = ids.filter((id) => id.startsWith(PHASE_PREFIX[phase]))
  // `1.0 Create task` 对任何已存在的任务都已完成，plan 阶段从 1.1 起。
  if (phase === 'plan') {
    const afterCreate = candidates.find((id) => id !== '1.0')
    if (afterCreate !== undefined) return afterCreate
  }
  return candidates[0] ?? ids[0] ?? null
}

/** 触发集合里事件时间最新的步骤（P0-3）：只有它有 at、且在图里。 */
function latestEvidence(
  triggered: readonly TriggeredStep[],
  ids: readonly string[],
): { id: string; at: number } | null {
  let best: { id: string; at: number } | null = null
  for (const entry of triggered) {
    if (entry.inferred || entry.at === undefined || !ids.includes(entry.id)) continue
    if (best === null || entry.at > best.at) best = { id: entry.id, at: entry.at }
  }
  return best
}

/** 触发集合里最近一次派发记录的目标步骤（事件顺序里最后一个子代理补充信号）。 */
function lastDelegatedStep(triggered: readonly TriggeredStep[]): string | null {
  for (let index = triggered.length - 1; index >= 0; index -= 1) {
    const entry = triggered[index]
    if (entry !== undefined && entry.signal === true && entry.via === 'subagent') return entry.id
  }
  return null
}

/**
 * 按当前步骤 / 阶段算出一次状态改动。`null` = 不标（只画）。
 *
 * 有 `step` 时精确到步骤：之前的步骤标 `done`、当前标 `running`；没有就按 `phase`
 * 落到该阶段第一个步骤；任务完成时整张图标 `done`。
 */
export function followPatch(
  follow: {
    steps: readonly (WorkflowStep & { at?: number; inferred?: true })[]
    /** 只传入实际执行的步骤，回环时当前步骤之后的卡也可能已经执行过。 */
    recorded?: boolean
  },
  task: Pick<TaskFact, 'phase'>,
  step: string | null,
  inferred = false,
): StatePatch | null {
  const steps = follow.steps.filter((entry) => !entry.inferred)
  const ids = steps.map((entry) => entry.id)
  if (ids.length === 0) return task.phase === 'finish' ? { status: 'done' } : null
  // 每步的事件时间：`at` 是本步触发时刻、`from` 是上一步的（首步没有上一步，因此没有宽度）。
  // 派生实例据此给甘特条真实区间；没有时间戳的步骤不写这两个字段（`apply` 回退 `now`）。
  // 本步没有事件时间（主会话文件信号）时，用**后面最近**有时间的步骤兜底
  // （没有就往前找）：直接回退 `now` 会把横轴右端拉到「打开实例的时刻」，耗时变成墙钟时间（R1-1）。
  const nearestAt = (start: number, step: 1 | -1): number | undefined => {
    for (let index = start; index >= 0 && index < steps.length; index += step) {
      const at = steps[index]?.at
      if (at !== undefined) return at
    }
    return undefined
  }
  // 各步的时间：**按步骤顺序预计算**（一步的位置不能倒回到前一步之前，也不能晚于它后面最近的
  // 事件时间）。历史任务的 `at` 有三处来源（投影自带的、当前会话事件的、其余步骤的时刻），
  // 会互相矛盾：会话边界之后别的任务的 `--step` 串进来、回环重做的步骤时间晚于后序步骤。
  // 判据：`own` 必须落在 `[cursor, nextOwn]` 里才是有效时间；否则这一步**没有时间**（零宽，
  // 位置停在前一步的时刻）——宁可没宽度，也不要画出横跨整个任务或倒序的假条。
  const times: Pick<NodePatch, 'at' | 'from'>[] = []
  let cursor: number | undefined
  for (let index = 0; index < steps.length; index += 1) {
    const own = steps[index]?.at
    const nextOwn = nearestAt(index + 1, 1)
    const ok =
      own !== undefined &&
      (cursor === undefined || own >= cursor) &&
      (nextOwn === undefined || own <= nextOwn)
    // 无效时退到前一步的有效时间；**第一步**还没有 cursor，退到后面最近的（仍零宽，不编区间）。
    const at = ok ? own : (cursor ?? nextOwn)
    if (at === undefined) {
      times.push({})
      continue
    }
    times.push({ at, from: cursor ?? at })
    cursor = at
  }
  const timesOf = (index: number): Pick<NodePatch, 'at' | 'from'> => times[index] ?? {}
  const nodes: Record<string, NodePatch> = {}
  // 任务已结束或仅有推断证据时全部完成。受管任务按最后一次明确报告高亮，
  // 先结束上一轮再开始下一轮，避免复审时修复步骤仍在运行或流水顺序颠倒。
  if (task.phase === 'finish' || inferred || follow.recorded) {
    const active = task.phase === 'finish' || inferred ? null : step
    ids.forEach((id, index) => {
      if (id !== active) nodes[id] = { status: 'done', ...timesOf(index) }
    })
    if (active !== null && ids.includes(active)) {
      nodes[active] = { status: 'running', ...timesOf(ids.indexOf(active)) }
    }
    return { status: task.phase === 'finish' ? 'done' : 'running', nodes }
  }
  const current = step !== null && ids.includes(step) ? step : phaseStep(ids, task.phase)
  if (current === null) return null
  const currentIndex = ids.indexOf(current)
  ids.forEach((id, index) => {
    const times = timesOf(index)
    if (index < currentIndex) nodes[id] = { status: 'done', ...times }
    else if (index === currentIndex) nodes[id] = { status: 'running', ...times }
  })
  return { status: 'running', nodes }
}

/** 派生实例的依赖面（`registerSpecruneFollow` 与 RPC 现场生成共用）。 */
export interface DerivedDeps {
  follow: FollowPort
  derived: DerivedRuns
  sessionQuery?: () => SessionQueryLike | undefined
  /** 数据目录：给了才写投影缓存（`graph/load` 靠它秒开，J）。 */
  dataDir?: () => string
}

/** 一次派生实例的生成结果。 */
export interface DerivedResult {
  /** 图名（与 `graph/list` 一致）。 */
  name: string
  document: WorkflowDocument
  follow: FollowTask
  steps: ShownStep[]
}

/**
 * 派生实例的**唯一入口**（P1-2）：读触发集合 → 画图 → 建实例 → 推进状态。
 *
 * `specruneTask`（owner：写实例的会话）、`graph/load` / `run/latest`（viewer：只读会话算触发集合，
 * 不抢 owner 会话，P1-3）都走它——否则「工作流页 1 步、打开图 4 步」这类多路径不一致会一直出现。
 *
 * @param options.owner - 这个会话是不是实例的 owner（暂停 / 继续落在它上面）。viewer 不写。
 * @param options.history - 多会话合成的任务事件流的读取键。单个 owner 的游标不能代表整份历史。
 * @returns 图名与图；任务不在扫描结果里回 `null`。
 */
export async function ensureDerived(
  deps: DerivedDeps,
  task: TaskFact,
  session: string | undefined,
  options: { owner?: boolean; write?: boolean; history?: string } = {},
): Promise<DerivedResult | null> {
  if (task.stale) return null
  const index = await deps.follow.index()
  const found = index.tasks.find((entry) => sameDir(entry.fact.taskDir, task.taskDir))
  if (found === undefined) return null
  const follow: FollowTask = { ...found, fact: task }
  const roles = reviewSteps(follow.steps)
  // 派生图没有图文件，但**用户改过的设置**存在 `derived-settings/<图名>.json`：每次生成都合并在
  // 派生默认值之上（用户的赢）。没配数据目录时没有落点，就只用默认值。
  const settings =
    deps.dataDir === undefined ? undefined : await readDerivedSettings(deps.dataDir(), follow.name)
  const query = deps.sessionQuery?.()
  // 投影 + 游标（R1-2）：会话没有新事件时直接复用上次算好的 steps/document，不重跑
  // `readTriggeredSteps`（5500 事件的解析是最贵的一步）。
  const projection =
    deps.dataDir === undefined
      ? null
      : await readProjection(deps.dataDir(), task, undefined, follow.identity)
  let cachedSteps: ShownStep[] | null = null
  let cachedDocument: WorkflowDocument | null = null
  // 旧投影保留展示结构。重算时间和来源必须用**写这份投影的那个会话**
  // （`projection.session`），不能用「打开图的那个会话」：跨会话打开归档任务会把别的任务的
  // 步骤串进来（R1-1）。
  const outdated = projection?.stale === true
  const source = options.history ?? (outdated ? (projection.session ?? session) : session)
  if (projection !== null && !outdated && options.history === undefined) {
    const cursor = await readSessionCursor(query, source, task.taskDir, ENSURE_CACHE_MS)
    if (
      cursor !== null &&
      cursor.seq === projection.cursor.seq &&
      cursor.time === projection.cursor.time
    ) {
      // 投影里的图可能是任务归档**之前**生成的（资源路径还是活跃目录）：按当前 `taskDir` 重建结构。
      // 步骤集合统一走 `resolveSteps`（缓存分支没有重算 → 用投影 + 产物证据）；
      // `steps` 与 `document` 必须来自同一次解析，否则「步骤」和「图」对不上。
      const { steps: resolved } = await resolveHistorySteps({
        defs: follow.steps,
        phase: task.phase,
        projection,
        fresh: [],
        taskDir: task.taskDir,
        files: follow.files,
      })
      cachedSteps = resolved
      cachedDocument = deriveDocument({ task, steps: resolved, files: follow.files, roles })
    }
  }
  if (cachedSteps !== null && cachedDocument !== null) {
    const steps = cachedSteps
    // 投影里的图是**改设置之前**算的：设置要按现值再盖一次，否则重开图还是旧值。
    const document = withDerivedSettings(cachedDocument, settings)
    const currentDocument = deps.derived.documentOf(follow.name)
    if (
      follow.identity !== undefined ||
      currentDocument === undefined ||
      JSON.stringify(currentDocument) !== JSON.stringify(document)
    ) {
      deps.derived.ensure({
        workflow: follow.name,
        sourceKey: follow.identity?.key,
        document,
        ...(options.owner === true && session !== undefined ? { session } : {}),
        cwd: task.repoRoot,
      })
    }
    if (options.owner === true && session !== undefined) {
      deps.derived.claimSession(follow.name, session)
    }
    // 状态仍按缓存的会话日志推（`readCurrentStepAt` 走 readSessionLog 的缓存）。
    const step = await readCurrentStepAt(query, session, task.taskDir, ENSURE_CACHE_MS)
    const recorded = recordedSteps(steps, projection, [])
    const ids = recorded.map((entry) => entry.id)
    const ownStep = step !== null && ids.includes(step.id) ? step : null
    const current = ownStep?.id ?? phaseStep(ids, task.phase)
    const patch = followPatch({ steps: recorded }, task, current, ownStep === null)
    if (recorded.length > 0 && patch !== null) deps.derived.apply(follow.name, patch)
    return { name: follow.name, document, follow, steps }
  }
  // 重算也用 `source`：旧投影要拿它记录的 owner 会话重算，不是「打开图的那个会话」（R1-1）。
  const triggered = await readTriggeredSteps(query, source, task.taskDir, {
    maxAgeMs: ENSURE_CACHE_MS,
    defs: follow.steps,
  })
  const { steps: base } = await resolveHistorySteps({
    defs: follow.steps,
    phase: task.phase,
    projection,
    fresh: triggered,
    taskDir: task.taskDir,
    files: follow.files,
  })
  // 受管会话只报告显式步骤。图和文档都不能进入执行状态或下次的步骤表。
  const managed = options.history !== undefined
  const recorded = recordedSteps(
    base,
    projection,
    managed ? triggered.filter((event) => !event.signal) : triggered,
  )
  const [step, active] = await Promise.all([
    readCurrentStepAt(query, source, task.taskDir, ENSURE_CACHE_MS),
    subagentActive(query, source, undefined, task.taskDir, ENSURE_CACHE_MS),
  ])
  const ids = recorded.map((entry) => entry.id)
  const ownStep = step !== null && ids.includes(step.id) ? step : null
  const delegated = active ? lastDelegatedStep(triggered) : null
  const latest = latestEvidence(triggered, ids)
  const stale =
    ownStep !== null && latest !== null && latest.at > ownStep.at && latest.id !== ownStep.id
  const current =
    ownStep?.id ??
    (delegated !== null && ids.includes(delegated) ? delegated : phaseStep(ids, task.phase))
  const inferred = (ownStep === null && delegated === null) || stale
  const steps = active && ownStep === null ? markActiveStep(base, current) : base
  const document = deriveDocument({ task, steps, settings, files: follow.files, roles })
  const currentDocument = deps.derived.documentOf(follow.name)
  if (
    follow.identity !== undefined ||
    currentDocument === undefined ||
    JSON.stringify(currentDocument) !== JSON.stringify(document)
  ) {
    deps.derived.ensure({
      workflow: follow.name,
      sourceKey: follow.identity?.key,
      document,
      replaceSession: options.history !== undefined,
      ...(options.owner === true && session !== undefined ? { session } : {}),
      cwd: task.repoRoot,
    })
  }
  // owner 会话独立于 document 比较：viewer 先建实例、owner 后到时图可能没变，也要认领（R1-1）。
  if (options.owner === true && session !== undefined) {
    deps.derived.claimSession(follow.name, session)
  }
  const patch = managed
    ? followPatch({ steps: recorded, recorded: true }, task, ownStep?.id ?? null)
    : followPatch({ steps: recorded }, task, current, inferred)
  if (recorded.length > 0 && patch !== null) deps.derived.apply(follow.name, patch)
  // 投影缓存保留历史结构、执行记录和主会话游标，打开历史图时无需重新读会话。
  // **只 owner 写**：viewer（`run/latest`/`graph/load`）用别的会话重算会覆盖 owner 的历史投影（R1-1）。
  if ((options.write ?? options.owner) === true && deps.dataDir !== undefined) {
    const cursor = await readSessionCursor(
      query,
      options.history ?? session,
      task.taskDir,
      ENSURE_CACHE_MS,
    )
    // 当前文档提示会随文件增删。只固化实际记录和本来就有的历史结构。
    const keep = new Set(ids)
    if (projection) {
      for (const step of mergeSteps(projection.document, projection.steps)) keep.add(step.id)
    }
    const retained = steps.filter((step) => keep.has(step.id))
    if (cursor !== null && retained.length > 0) {
      // 合成历史的读取键没有控制权，投影只能记真实的 owner。
      const owner = options.history === undefined ? source : session
      await saveProjection(deps.dataDir(), {
        task,
        generation: follow.identity?.generation,
        cursor,
        steps: recorded,
        ...(managed && ownStep ? { currentStep: ownStep.id } : {}),
        document:
          retained.length === steps.length
            ? document
            : deriveDocument({ task, steps: retained, settings, files: follow.files, roles }),
        ...(owner === undefined ? {} : { session: owner }),
        savedAt: new Date().toISOString(),
      })
    }
  }
  return { name: follow.name, document, follow, steps }
}

/**
 * 接线：`ctx.inject(['specrune-task'])` 订阅所有会话的任务变化。
 *
 * 每次通知都重新读已触发的步骤（SpecRune 每轮 assemble 都会推一次最新事实）：
 * `readSession` 是低频调用（每轮每个相关会话一次），换来的是同 phase 内步骤推进也能跟上。
 * 同一个图只 ensure 一次实例（内存里复用），图结构变了才换 document，状态只在 patch 变化时写。
 */
export function registerSpecruneFollow(ctx: Context, deps: FollowDeps): void {
  /** 会话 → 它当前跟随的图名（任务消失时用来清理内存实例）。 */
  const followedBySession = new Map<string, string>()

  /** 会话离开任务：删掉它跟的那张图的派生实例（内存里，`run/list` 不再列）。 */
  const forget = (sessionId: string): void => {
    const name = followedBySession.get(sessionId)
    if (name === undefined) return
    followedBySession.delete(sessionId)
    deps.derived.remove(name)
  }

  /** 同一任务的 ensure 串行（P1-4）：旧 document 不会盖掉新 document。 */
  const queues = new Map<string, Promise<void>>()
  const runSerial = (key: string, work: () => Promise<void>): void => {
    const previous = queues.get(key) ?? Promise.resolve()
    const next = previous.then(work, work).finally(() => {
      if (queues.get(key) === next) queues.delete(key)
    })
    queues.set(key, next)
  }

  const ensure = async (task: TaskFact, sessionId: string): Promise<void> => {
    const result = await ensureDerived(
      {
        follow: deps.follow,
        derived: deps.derived,
        ...(deps.sessionQuery === undefined ? {} : { sessionQuery: deps.sessionQuery }),
        ...(deps.dataDir === undefined ? {} : { dataDir: deps.dataDir }),
      },
      task,
      sessionId,
      { owner: true },
    )
    if (result === null) return
    // 任务切换 / 改名：这个会话之前跟的旧图（内存实例）清掉，别留在运行实例列表里（P1-5）。
    const previous = followedBySession.get(sessionId)
    if (previous !== undefined && previous !== result.name) deps.derived.remove(previous)
    followedBySession.set(sessionId, result.name)
  }

  // `specrune-task` 不在 DSH 的服务类型表里（它是 SpecRune 自己的服务名），
  // 走可选的 ctx.inject；对方不在时这段不执行。
  const inject = ctx.inject.bind(ctx) as unknown as (
    names: string[],
    cb: (inner: Context) => void,
  ) => void
  inject(['specrune-task'], (inner) => {
    const service = inner.get('specrune-task') as SpecruneTaskServiceLike | undefined
    if (service === undefined) return
    inner.effect(() => {
      const off = service.onTaskChange('*', (task, sessionId) => {
        if (task === null) {
          forget(sessionId)
          return
        }
        runSerial(task.taskDir, () =>
          ensure(task, sessionId).catch((error: unknown) => {
            deps.warn(`跟随任务失败：${error instanceof Error ? error.message : String(error)}`)
          }),
        )
      })
      return off
    }, 'workflow-lite: specrune-task follow')
  })
}
