/**
 * dsh-workflow-lite — SpecRune 适配器：把「跟随一个 SpecRune 任务」实现成 {@link GraphSource}。
 *
 * 核心只经注册表看它，不知道 `specrune` 这个词：图名、步骤、连边、只读性、实例全在这里算。
 *
 * 三条职责：
 * - **{@link GraphSource.list}**：扫工作区里的任务目录，给出派生图入口（步数按**实际画出来的图**给）。
 * - **{@link GraphSource.graphOf}**：按图名现场算图（先实例、再投影、最后按打开会话算），
 *   并把 `assertGraphShape` 的结构提示挂在 `warnings` 上。
 * - **实例那一组**：转发内存里的 `DerivedRuns`，让 `run/*` 与暂停 / 继续对派生实例照常工作。
 *
 * 契约的权威在 SpecRune 仓库的 `.specrune/spec/plugins/workflow-lite-bridge.md`；
 * 改「读任务事实 / 生成派生图 / 恢复投影」之前先读它。
 *
 * @module @xiaoso/dsh-workflow-lite/sources/specrune
 */

import type { DerivedRuns } from '../../host/runs/derived.ts'
import { readDerivedSettings } from '../../host/store/derivedSettings.ts'
import {
  GRAPH_SOURCE_API,
  type GraphQuery,
  type GraphSource,
  type ReadonlyGraph,
} from '../../shared/graphSource.ts'
import { isStep } from '../../shared/model.ts'
import type { InstanceSummary } from '../../shared/runState.ts'
import type { WorkflowEntry } from '../../shared/types.ts'
import { listProjectionSlugs, readProjection } from './cache.ts'
import {
  assertGraphShape,
  deriveDocument,
  FOLLOW_SOURCE,
  resolveSteps,
  SPECRUNE_SOURCE_LABEL,
  withDerivedSettings,
} from './graph.ts'
import { restoreDerivedInstances } from './restore.ts'
import { readCurrentStep, readTriggeredSteps, type SessionQueryLike } from './steps.ts'
import { ensureDerived, followPatch } from './task.ts'
import { type FollowPort, type FollowTask, followEntry } from './tasks.ts'

export { SPECRUNE_SOURCE_LABEL } from './graph.ts'

/** 适配器要的依赖面（由 `index.ts` 装配时给）。 */
export interface SpecruneSourceDeps {
  follow: FollowPort
  derived: DerivedRuns
  dataDir: () => string
  sessionQuery?: () => SessionQueryLike | undefined
  /** 只读恢复已脱离受管会话的历史投影。 */
  restoreAsHistory?: boolean
  /** 会话服务：`running` 给列表的暂停 / 继续按钮判状态。 */
  sessions?: { running(session: string): Promise<boolean> }
  warn?: (message: string) => void
}

/**
 * 造 SpecRune 来源。
 *
 * `reserved` 用于「派生图名避开文件图名」：同名会让 `graph/load` 被文件图遮蔽。由装配时注入
 * （核心的仓储是它唯一知道的），来源自己不去问核心要图列表。
 */
export function createSpecruneSource(
  deps: SpecruneSourceDeps,
  reserved?: () => Promise<Iterable<string>>,
): GraphSource {
  /** 会话的 agent 在不在跑；没有实例会话、读不到状态都算「不知道」。 */
  const sessionRunning = async (workflow: string): Promise<boolean | undefined> => {
    const session = deps.derived.sessionOf(workflow)
    if (session === undefined || deps.sessions === undefined) return undefined
    try {
      return await deps.sessions.running(session)
    } catch {
      return undefined
    }
  }
  // 独立宿主在每次控制前核对目录。提示词和完成状态也必须来自同一份新索引。
  const controlTask = async (name: string) => {
    const cached = specruneTasks.get(deps)?.get(name)
    return cached && !cached.identity ? cached : (await deps.follow.index()).byName.get(name)
  }

  return {
    id: FOLLOW_SOURCE,
    apiVersion: GRAPH_SOURCE_API,

    async list(query?: GraphQuery): Promise<WorkflowEntry[]> {
      const names = reserved === undefined ? undefined : await reserved()
      const follow = await deps.follow.index(names, query?.cwd)
      specruneTasks.set(deps, follow.byName)
      if (follow.tasks.length === 0) return []
      const slugs = await listProjectionSlugs(deps.dataDir())
      const entries = await Promise.all(
        follow.tasks.map(async (task) => {
          const document = deps.derived.documentOf(task.name)
          // 无实例时读投影的图（与打开图一致，不逐任务读会话）；没投影才 phase 回退。
          const projection =
            document === undefined
              ? await readProjection(deps.dataDir(), task.fact, slugs, task.identity)
              : null
          const nodeCount =
            document?.nodes.filter(isStep).length ??
            projection?.document.nodes.filter(isStep).length ??
            resolveSteps({
              defs: task.steps,
              phase: task.fact.phase,
              projection: null,
              fresh: [],
              taskDir: task.fact.taskDir,
            }).length
          return followEntry(task, nodeCount, await sessionRunning(task.name))
        }),
      )
      return entries
    },

    readonlyOf(name: string): boolean | undefined {
      // 派生图名由扫到的任务决定：扫一次（有 30 秒缓存）就能判，不读会话、不算图。
      // 认不出这个名字就回 `undefined`，交给别的来源。
      const cached = specruneNamesCache.get(deps)
      if (cached !== undefined && Date.now() - cached.at < NAMES_CACHE_MS) {
        return cached.names.has(name) ? true : undefined
      }
      // 缓存没命中：**不阻塞**判只读（它是同步接口）。回 `undefined` 让注册表退回 graphOf，
      // 代价是一次现场扫描；扫描结果会被 list() 或下一次调用填进缓存。
      return undefined
    },

    async graphOf(name: string, query?: GraphQuery): Promise<ReadonlyGraph | undefined> {
      const names = reserved === undefined ? undefined : await reserved()
      const follow = await deps.follow.index(names, query?.cwd)
      const task = follow.byName.get(name)
      if (task === undefined) return undefined
      specruneNamesCache.set(deps, {
        at: Date.now(),
        names: new Set(follow.tasks.map((entry) => entry.name)),
      })
      specruneTasks.set(deps, follow.byName)
      const settings = await readDerivedSettings(deps.dataDir(), name)
      const document = await documentOf(deps, task, query?.session, settings)
      const warnings = assertGraphShape(document, task.steps).map((message) => ({
        level: 'hint' as const,
        code: 'derived_shape' as const,
        message,
      }))
      return {
        key: name,
        title: name,
        document,
        readonly: true,
        sourceId: FOLLOW_SOURCE,
        sourceLabel: SPECRUNE_SOURCE_LABEL,
        ...(warnings.length === 0 ? {} : { warnings }),
      }
    },

    async instances(session: string | undefined, all: boolean): Promise<InstanceSummary[]> {
      // 先按投影把历史实例建回来（30 秒最多一次）：派生实例只在内存里，重启后是空的。
      await restoreDerivedInstances(deps, session)
      return deps.derived.list(session, all)
    },

    instance(id: string) {
      return deps.derived.view(id)
    },

    instanceSourceOf(id: string) {
      return deps.derived.sourceOf(id)
    },

    instanceSessionOf(id: string) {
      const workflow = deps.derived.view(id)?.summary.workflow
      return workflow === undefined ? undefined : deps.derived.sessionOf(workflow)
    },

    instanceRestoredOf(id: string) {
      const workflow = deps.derived.view(id)?.summary.workflow
      return workflow === undefined ? false : deps.derived.restoredOf(workflow)
    },

    instanceIdOf(name: string) {
      const source = deps.derived.sourceOfWorkflow(name)
      return source?.id
    },

    removeInstance(id: string) {
      return deps.derived.has(id) ? deps.derived.removeById(id) : false
    },

    instanceClosedOf(id: string): boolean {
      const workflow = deps.derived.view(id)?.summary.workflow
      const found = workflow === undefined ? undefined : specruneTasks.get(deps)?.get(workflow)
      if (found === undefined) return false
      // 任务已完成 / 已归档：派生图只是回顾，暂停与继续都没有意义。
      return found.fact.status === 'completed' || found.fact.phase === 'finish'
    },

    async workflowClosedOf(name: string): Promise<boolean> {
      const found = await controlTask(name)
      if (found === undefined) return false
      return found.fact.status === 'completed' || found.fact.phase === 'finish'
    },

    async hintOf(name: string, session: string): Promise<string | undefined> {
      const found = await controlTask(name)
      if (found === undefined) return undefined
      const step = await readCurrentStep(deps.sessionQuery?.(), session, found.fact.taskDir)
      if (step === null) return `继续。当前任务 ${found.fact.taskRef}。`
      const title = found.steps.find((entry) => entry.id === step)?.title ?? ''
      return `继续。当前任务 ${found.fact.taskRef}，进行到步骤 ${step}（${title}）。`
    },

    async ensureInstance(name: string, session: string | undefined) {
      const names = reserved === undefined ? undefined : await reserved()
      const follow = await deps.follow.index(names)
      const task = follow.byName.get(name)
      if (task === undefined) return undefined
      // 与跟随任务走同一个入口（P1-2）：viewer 现场建实例，不写 owner 会话（P1-3）。
      const ensured = await ensureDerived(deps, task.fact, session, { owner: false })
      const steps =
        ensured?.steps ??
        resolveSteps({
          defs: task.steps,
          phase: task.fact.phase,
          projection: null,
          fresh: [],
          taskDir: task.fact.taskDir,
        })
      const document = ensured?.document ?? deriveDocument({ task: task.fact, steps })
      const instance = deps.derived.ensure({
        workflow: task.name,
        sourceKey: task.identity?.key,
        document,
        ...(session === undefined ? {} : { session }),
        cwd: task.fact.repoRoot,
      })
      // 没有会话（`ensureDerived` 只画 phase 第一步）：按 phase 落一次初始进度。
      if (ensured === null) {
        const patch = followPatch({ ...task, steps }, task.fact, null, true)
        if (patch !== null) deps.derived.apply(task.name, patch)
      }
      return instance.id
    },
  }
}

/** 派生图名的短缓存（判只读是热路径，扫目录要上百次 `stat`）。 */
const NAMES_CACHE_MS = 30_000
const specruneNamesCache = new WeakMap<SpecruneSourceDeps, { at: number; names: Set<string> }>()

/** 最近一次扫到的任务（图名 → 任务）：判「已完成」、拼「继续」文案时用，省一次扫描。 */
const specruneTasks = new WeakMap<SpecruneSourceDeps, Map<string, FollowTask>>()

/**
 * 一张派生图该编译的 document：实例（内存、最新）→ 投影（秒开）→ 按打开会话现场算。
 *
 * 设置每次按 `derived-settings/` 的现值再盖一次：实例 / 投影里的可能是在改设置之前生成的。
 */
async function documentOf(
  deps: SpecruneSourceDeps,
  task: FollowTask,
  session: string | undefined,
  settings: Awaited<ReturnType<typeof readDerivedSettings>>,
): Promise<ReadonlyGraph['document']> {
  const instanceDoc = deps.derived.documentOf(task.name)
  if (instanceDoc !== undefined) return withDerivedSettings(instanceDoc, settings)
  const projection = await readProjection(deps.dataDir(), task.fact, undefined, task.identity)
  // 投影里的图可能是任务归档**之前**生成的（资源路径还是活跃目录）：按当前 `taskDir` 重建结构。
  const stepDefs = task.steps
  if (projection !== null) {
    // stale 投影的 `steps` 可能是「用打开图的会话现场生成」的（缺步骤）：先用**投影记录的 owner 会话**
    // 重算一次（`requireScoped` 认得出本任务才返回）；拿不到才退回投影的 `steps`（R1-1）。
    const source = projection.session ?? session
    const fresh =
      projection.stale === true && source !== undefined
        ? await readTriggeredSteps(deps.sessionQuery?.(), source, task.fact.taskDir, {
            skipChildren: true,
            requireScoped: true,
          })
        : []
    const document = deriveDocument({
      task: task.fact,
      steps: resolveSteps({
        defs: stepDefs,
        phase: task.fact.phase,
        projection,
        fresh,
        taskDir: task.fact.taskDir,
      }),
    })
    return withDerivedSettings(document, settings)
  }
  // 从没被跟随过的任务：读**打开会话**的触发集合现场算。
  const triggered =
    session === undefined
      ? []
      : await readTriggeredSteps(deps.sessionQuery?.(), session, task.fact.taskDir, {
          skipChildren: true,
        })
  const document = deriveDocument({
    task: task.fact,
    steps: resolveSteps({
      defs: stepDefs,
      phase: task.fact.phase,
      projection: null,
      fresh: triggered,
      taskDir: task.fact.taskDir,
    }),
    ...(settings === undefined ? {} : { settings }),
  })
  return withDerivedSettings(document, settings)
}
