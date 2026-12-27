/**
 * dsh-workflow-lite — SpecRune 适配器的**投影缓存**（事件溯源 projection + tracking record）。
 *
 * `specruneTask.ensure` 每轮 assemble 已经把「读会话 → 画图」算完了（5500 事件、几秒）；把结果和
 * 游标（主会话最后事件的 seq/time）存成 `dataDir/projections/<slug>.json`，`graph/load` 打开历史
 * 派生图时直接读它——**不调 `readSession`**，秒开（J）。
 *
 * 投影是**只读缓存**：可删、自动重建；坏了按「没有投影」回退（phase 第一步）。
 *
 * @module @xiaoso/dsh-workflow-lite/sources/specrune/cache
 */

import { createHash } from 'node:crypto'
import { existsSync, realpathSync } from 'node:fs'
import { mkdir, readdir } from 'node:fs/promises'
import { basename, dirname, isAbsolute, join, relative, resolve } from 'node:path'
import { readFileText, writeFileAtomic } from '../../host/store/atomic.ts'
import type { WorkflowDocument } from '../../shared/types.ts'
import type { ShownStep, TaskFact } from './graph.ts'

/** 游标：生产方（ensure）处理到的主会话事件位置。 */
export interface ProjectionCursor {
  /** 主会话最后事件的 `seq`（旧适配器没有 seq 时用事件条数）。 */
  seq: number
  /** 主会话最后事件的 `time`（epoch 毫秒）。 */
  time: number
}

/**
 * 投影**文件格式**版本：只在字段/结构变化时 +1。
 * - **2** 起 `steps` 带 `at`（事件时间，甘特条据此给真实区间）。
 *
 * 「哪一步做过」的判定逻辑变化**不**升这个号，升 {@link SIGNALS_REV}。
 * 版本不符（含旧文件没有 `version` 字段）仍返回投影、标 `stale`——旧投影的 `steps` 缺 `at`，
 * 时间要重算，但 `steps` 本身是完整的（恢复实例要靠它推状态）。
 */
export const PROJECTION_VERSION = 6

/**
 * **步骤识别逻辑**的版本（与格式版本独立）：改了「哪一步做过」的判定（文件信号、命令信号、
 * 重定向解析、子代理派发…）就 +1。投影记下这个号，读回时不一致即作废重算——
 * 否则旧缓存永远被信任，改了识别逻辑等于没改（2026-12-07 的教训）。
 *
 * 历史：
 * - 1 起：归档任务的文件类信号按目录名兜底 + bash 重定向按 `cd` 前缀解析。
 * - 2 起：受管任务可由多个客户端和多轮会话提供步骤证据。
 * - 3 起：受管会话只给能确认归属的那一代任务提供证据。
 * - 4 起：受管任务的步骤记录只含执行证据，文档补出的展示卡不算执行。
 * - 5 起：Codex 桌面端按子代理派发回执核验步骤，失败的派发不计入执行记录。
 * - 6 起：按项目工作流的评审标题关联 review.md，TDD 任务不再误推为实现步骤。
 */
export const SIGNALS_REV = 6

/** 本地宿主额外核对的目录身份，不改变上游 TaskFact 契约。 */
export interface TaskIdentity {
  key: string
  generation: string
  created: number
  reused: boolean
}

/** 一份派生图投影：版本 + 任务事实 + 游标 + 触发步骤 + 画好的图。 */
export interface DerivedProjection {
  /** 格式版本：写盘时由 `saveProjection` 补 {@link PROJECTION_VERSION}；读回的旧投影可能是旧值。 */
  version: number
  task: TaskFact
  /** 本地任务移入归档后仍可认出原目录，重用原路径的任务另存一份。 */
  generation?: string
  cursor: ProjectionCursor
  steps: ShownStep[]
  /** 受管任务最后明确报告的步骤。steps 按定义排列，不能从中推断回环后的当前步骤。 */
  currentStep?: string
  document: WorkflowDocument
  /**
   * 写这份投影的**跟随会话**（owner）：版本不符要重算时用它，不能拿「打开图的那个会话」
   * 顶替——跨会话打开归档任务会把别的任务的步骤串进来（R1-1）。
   */
  session?: string
  /** 写这份投影时的步骤识别逻辑版本（{@link SIGNALS_REV}）；不一致 → 作废重算。 */
  signals?: number
  /** 写入时刻（ISO 8601）。 */
  savedAt: string
  /**
   * 旧格式投影（`version !== PROJECTION_VERSION`，含没有 `version` 字段）：`steps` 缺 `at`，
   * 时间要重算；`steps` 本身仍可用（步骤集合是完整的，恢复实例靠它推状态）。
   */
  stale?: true
}

type ProjectionTask = Pick<TaskFact, 'repoRoot' | 'taskRef'>

/** 只归一缓存键；服务返回的原始 taskRef 仍随任务原样保存。 */
function reference({ repoRoot, taskRef }: ProjectionTask): string {
  const raw = isAbsolute(taskRef) ? relative(repoRoot, taskRef) : taskRef
  const ref = raw.replaceAll('\\', '/')
  if (!ref.includes('/')) return `.specrune/tasks/${ref}`
  return ref.startsWith('tasks/') ? `.specrune/${ref}` : ref
}

function projectRoot(path: string): string {
  try {
    return realpathSync.native(path)
  } catch {
    return resolve(path)
  }
}

/** 新投影按规范化根目录和完整任务引用定位。字符串参数仅用于读取旧文件名。 */
export function projectionSlug(task: ProjectionTask | string, generation?: string): string {
  if (typeof task !== 'string') {
    const parts = [projectRoot(task.repoRoot), reference(task)]
    if (generation !== undefined) parts.push(generation)
    const key = JSON.stringify(parts)
    return createHash('sha256').update(key).digest('hex')
  }
  const match = /(?:^|\/)\.specrune\/tasks\/(.+)$/u.exec(task)
  const rel = match === null ? task : (match[1] as string)
  const slug = rel.replace(/[\\/]+/gu, '-').replace(/^-+|-+$/gu, '')
  return slug === '' ? 'task' : slug
}

/**
 * 有投影的任务 slug 集合（`run/list` 重启后按它把实例建回来）。
 * 读不出目录（第一次运行）回空集合。
 */
export async function listProjectionSlugs(dataDir: string): Promise<Set<string>> {
  try {
    const names = await readdir(join(dataDir, 'projections'))
    return new Set(
      names.filter((name) => name.endsWith('.json')).map((name) => name.slice(0, -'.json'.length)),
    )
  } catch {
    return new Set()
  }
}

/** 投影文件路径。字符串引用保留给旧格式文件。 */
export function projectionPath(dataDir: string, task: ProjectionTask | string): string {
  return join(dataDir, 'projections', `${projectionSlug(task)}.json`)
}

/**
 * 读一份投影；没有 / 读不出 / 形状不对都回 `null`（调用方按「没有投影」回退）。
 * 版本不符回带 `stale` 标记的投影：图与 `steps` 都仍可用，只是时间要重算。
 * 只校验最小的形状（版本 + document + cursor），字段细节由画布自己容错。
 */
async function readProjectionAt(dataDir: string, slug: string): Promise<DerivedProjection | null> {
  try {
    const text = await readFileText(join(dataDir, 'projections', `${slug}.json`))
    if (text === null) return null
    const parsed = JSON.parse(text) as Partial<DerivedProjection> | null
    if (typeof parsed !== 'object' || parsed === null) return null
    if (
      typeof parsed.task?.repoRoot !== 'string' ||
      !isAbsolute(parsed.task.repoRoot) ||
      typeof parsed.task.taskRef !== 'string' ||
      parsed.task.taskRef === ''
    )
      return null
    if (typeof parsed.document !== 'object' || parsed.document === null) return null
    if (!Array.isArray(parsed.document.nodes) || !Array.isArray(parsed.document.edges)) return null
    if (typeof parsed.cursor !== 'object' || parsed.cursor === null) return null
    if (typeof parsed.cursor.seq !== 'number' || typeof parsed.cursor.time !== 'number') return null
    if (!Array.isArray(parsed.steps)) return null
    // 版本不符（含旧文件没有 `version`）：**document 与 `steps` 仍可用**（图与步骤集合是完整的，
    // 恢复实例靠 `steps` 推状态），只是 `steps` 缺 `at`、给不了甘特条真实区间——标 `stale` 让
    // 调用方重算时间（R1-1：不能整份作废，否则跨会话打开归档任务会退回 phase 单步）。
    if (parsed.version !== PROJECTION_VERSION || parsed.signals !== SIGNALS_REV) {
      return { ...(parsed as DerivedProjection), stale: true }
    }
    return parsed as DerivedProjection
  } catch {
    return null
  }
}

/**
 * 有目录身份时只接续同一代任务。旧文件没有身份时，归档前的投影只能给无歧义的目录。
 * 批量列举/恢复传入目录快照，避免为每个任务试读多个不存在的文件。
 */
export async function readProjection(
  dataDir: string,
  task: ProjectionTask,
  slugs?: ReadonlySet<string>,
  identity?: TaskIdentity,
): Promise<DerivedProjection | null> {
  if (slugs?.size === 0) return null
  const ref = reference(task)
  const key = projectionSlug(task)
  const archive = /^\.specrune\/tasks\/archive\/[^/]+\/([^/]+)$/u.exec(ref)
  const candidates = new Set<string>()
  if (identity) candidates.add(identity.key)
  const active = archive && `.specrune/tasks/${archive[1]}`
  const activeKey = active && projectionSlug({ ...task, taskRef: active })
  if (active && identity)
    candidates.add(projectionSlug({ ...task, taskRef: active }, identity.generation))
  candidates.add(key)
  candidates.add(projectionSlug(ref))
  candidates.add(projectionSlug(task.taskRef))
  if (activeKey) candidates.add(activeKey)
  candidates.add(basename(ref))
  let beforeArchive: DerivedProjection | null = null
  for (const slug of candidates) {
    if (slugs && !slugs.has(slug)) continue
    const found = await readProjectionAt(dataDir, slug)
    if (found === null) continue
    const stored = projectionSlug(found.task)
    if (found.generation !== undefined) {
      if (found.generation !== identity?.generation) continue
      if (stored === key || stored === activeKey) return found
      continue
    }
    // 旧投影没有目录身份。同名归档和活跃任务并存时，只有明确的归档路径无歧义。
    if (identity?.reused && (!archive || stored !== key)) continue
    if (identity?.created && !(Date.parse(found.savedAt) >= identity.created)) continue
    if (stored === key) return found
    if (stored === activeKey) beforeArchive ??= found
  }
  if (!beforeArchive || !active || existsSync(join(task.repoRoot, active))) return null
  return beforeArchive
}

/**
 * 写一份投影（原子写：先写临时文件再 rename，读方不会读到半份）。
 * 版本号由这里补，调用方不用传。
 */
export async function saveProjection(
  dataDir: string,
  projection: Omit<DerivedProjection, 'version'>,
): Promise<void> {
  const slug = projectionSlug(projection.task, projection.generation)
  const target = join(dataDir, 'projections', `${slug}.json`)
  await mkdir(dirname(target), { recursive: true })
  await writeFileAtomic(
    target,
    JSON.stringify({ ...projection, version: PROJECTION_VERSION, signals: SIGNALS_REV }, null, 2),
  )
}
