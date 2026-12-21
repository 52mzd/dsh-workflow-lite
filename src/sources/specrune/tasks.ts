/**
 * dsh-workflow-lite — 扫描工作区里的 SpecRune 任务，生成「跟随任务」的派生图条目。
 *
 * 派生图没有图文件，列表来源是**任务目录本身**：`.specrune/tasks/` 与 `.specrune/tasks/archive/`。
 * 归档任务一样扫得到（「归档后还能看」天然成立），任务删了图自然消失（不存在孤儿）。
 *
 * 跨项目靠 `ctx.workspaceRegistry.list()` 枚举工作区；服务不在且没给 `fallbackCwd` 时**不列**
 * （不拿宿主进程的 cwd 冒充会话工作区，不崩）。
 *
 * @module @xiaoso/dsh-workflow-lite/sources/specrune/tasks
 */

import { randomUUID } from 'node:crypto'
import type { BigIntStats, Dirent } from 'node:fs'
import { statSync } from 'node:fs'
import { lstat, readdir, readFile, realpath, stat } from 'node:fs/promises'
import { join } from 'node:path'
import type { Context } from '@deepseek-ai/cordis'
import { mapLimited, READ_AHEAD } from '../../host/store/concurrency.ts'
import { fileStamp } from '../../host/store/paths.ts'
import type { WorkflowEntry } from '../../shared/types.ts'
import { projectionSlug, type TaskIdentity } from './cache.ts'
import { FOLLOW_SOURCE, SPECRUNE_SOURCE_LABEL, type TaskFact, workflowNameFor } from './graph.ts'
import type { ProjectFiles } from './projectFiles.ts'
import { readWorkflowSteps, type WorkflowStep } from './steps.ts'

/** 一个被跟随的任务：图名 + 任务事实 + 步骤表。 */
export interface FollowTask {
  /** 派生图的图名（标题清洗后，冲突加目录名后缀）。 */
  name: string
  fact: TaskFact
  /** `workflow.md` 的步骤（空 = 任务工作流没有步骤）。 */
  steps: WorkflowStep[]
  nodeCount: number
  /** `task.json` 的修改时间（列表「最近修改」用）。 */
  updatedAt: number
  archived: boolean
  /** 任务所在工作区（绝对路径）。 */
  workspace: string
  /** 多项目宿主用来区分同名、同路径重建的任务。 */
  identity?: TaskIdentity
  /** 仅限单任务只读查询的文件读取面，不进入扫描缓存。 */
  files?: ProjectFiles
}

export interface FollowIndex {
  tasks: FollowTask[]
  byName: Map<string, FollowTask>
}

/** 派生图的读取面：每次现场扫（派生数据不缓存，任务数上百时再按 mtime 优化）。 */
export interface FollowPort {
  /**
   * 扫一遍派生图；`reserved` 给定时用它当已占用的文件图名（省一次目录读）。
   * `cwd` 给定时作为 `workspaceRegistry` 缺失时的兜底工作区（调用方会话的 cwd）——
   * 否则 registry 为空时派生图列表会整页空掉。
   */
  index(reserved?: Iterable<string>, cwd?: string): Promise<FollowIndex>
}

/** 读取面的装配选项。 */
export interface FollowPortOptions {
  trackIdentity?: boolean
  /** `workspaceRegistry` 不在时用哪个目录（不给 = 不列，不拿宿主 cwd 冒充会话工作区）。 */
  fallbackCwd?: () => string | undefined
  /** 已有文件图的名字：派生图名要避开它们（否则同名条目互相遮蔽）。 */
  reserved?: () => Promise<Iterable<string>>
}

/** 造一个读取面。 */
export function createFollowPort(ctx: Context, options: FollowPortOptions = {}): FollowPort {
  return {
    index: async (reserved, cwd) => {
      const names =
        reserved ?? (options.reserved === undefined ? undefined : await options.reserved())
      return listFollowTasks(ctx, cwd ?? options.fallbackCwd?.(), {
        trackIdentity: options.trackIdentity,
        ...(names === undefined ? {} : { reserved: names }),
      })
    },
  }
}

/** `workspaceRegistry` 的最小面（服务不在时返回 `undefined`）。 */
interface WorkspaceRegistryLike {
  list(): readonly { path?: unknown }[]
}

const isDirectoryEntry = (entry: { isDirectory(): boolean }): boolean => entry.isDirectory()

type TaskDirectory = { dir: string; taskRef: string; archived: boolean }
type ScanEntry = TaskDirectory & {
  title: string
  status: string
  updatedAt: number
  stamp?: string
  directory?: Omit<TaskIdentity, 'reused'>
}

/** 目录随归档一起移动，标题、状态和 task.json 原子替换都不改变它。 */
function directoryGeneration(info: BigIntStats) {
  return info.ino || info.birthtimeNs ? `${info.dev}:${info.ino}:${info.birthtimeNs}` : undefined
}

/** 老实例按编号读文件时只核对自己的目录，不重扫整个项目。 */
export async function currentDirectory(task: FollowTask): Promise<boolean> {
  try {
    const path = task.fact.taskDir
    if (task.files && (await realpath(path)) !== path) return false
    const info = await (task.files ? lstat : stat)(path, { bigint: true })
    const generation = directoryGeneration(info)
    return (
      info.isDirectory() && (generation === undefined || generation === task.identity?.generation)
    )
  } catch {
    return false
  }
}

/** 刷新时按文件身份复用任务事实，外部原地更新和原子替换都能识别。 */
async function readTask(
  workspace: string,
  item: TaskDirectory,
  cached?: ScanEntry,
  files?: ProjectFiles,
): Promise<ScanEntry | null> {
  const taskDir = join(workspace, ...item.taskRef.split('/'))
  const file = join(taskDir, 'task.json')
  try {
    const info = await (files ? lstat : stat)(file)
    const stamp = fileStamp(info)
    if (cached?.stamp === stamp) return cached
    const read = files?.readText ?? readFile
    const data = JSON.parse(await read(file, 'utf8')) as Record<string, unknown>
    const title = typeof data.title === 'string' && data.title.trim() !== '' ? data.title : item.dir
    const status = typeof data.status === 'string' ? data.status : ''
    return { ...item, title, status, updatedAt: info.mtimeMs, stamp }
  } catch {
    // 任务目录在、task.json 坏了：仍然列出来（标题用目录名），修好之前也能看。
    try {
      const info = await (files ? lstat : stat)(taskDir)
      return { ...item, title: item.dir, status: '', updatedAt: info.mtimeMs }
    } catch {
      return null
    }
  }
}

const PHASES: Record<string, TaskFact['phase']> = {
  planning: 'plan',
  in_progress: 'execute',
  completed: 'finish',
}

/** 工作区里的任务目录：活跃的 `tasks/*` + 归档的 `tasks/archive/<YYYY-MM>/*`。 */
async function taskDirectories(workspace: string): Promise<TaskDirectory[]> {
  const tasksRoot = join(workspace, '.specrune', 'tasks')
  let entries: Dirent[]
  try {
    entries = await readdir(tasksRoot, { withFileTypes: true })
  } catch {
    return []
  }
  const pending: TaskDirectory[] = []
  for (const entry of entries) {
    if (!isDirectoryEntry(entry)) continue
    if (entry.name === 'archive') {
      const archiveRoot = join(tasksRoot, 'archive')
      let months: Dirent[]
      try {
        months = await readdir(archiveRoot, { withFileTypes: true })
      } catch {
        continue
      }
      for (const month of months) {
        if (!isDirectoryEntry(month)) continue
        let archivedEntries: Dirent[]
        try {
          archivedEntries = await readdir(join(archiveRoot, month.name), { withFileTypes: true })
        } catch {
          continue
        }
        for (const task of archivedEntries) {
          if (!isDirectoryEntry(task)) continue
          pending.push({
            dir: task.name,
            taskRef: `.specrune/tasks/archive/${month.name}/${task.name}`,
            archived: true,
          })
        }
      }
      continue
    }
    pending.push({ dir: entry.name, taskRef: `.specrune/tasks/${entry.name}`, archived: false })
  }
  return pending
}

function directoryIdentity(workspace: string, taskRef: string, info: BigIntStats) {
  // 没有可用的文件号和出生时间时，只在当前扫描缓存内复用身份。
  const generation = directoryGeneration(info) ?? randomUUID()
  const created = Number(info.birthtimeNs / 1_000_000n)
  const key = projectionSlug({ repoRoot: workspace, taskRef }, generation)
  return { generation, created, key }
}

async function scanWorkspace(
  workspace: string,
  trackIdentity: boolean,
  previous?: ReadonlyMap<string, ScanEntry>,
): Promise<ScanEntry[]> {
  const pending = await taskDirectories(workspace)
  // task.json 并发读：475 个串行读要几百毫秒，并发读只要几十毫秒（列表/打开图都会用到）。
  const found = await mapLimited(pending, READ_AHEAD, async (item) => {
    const task = await readTask(workspace, item, previous?.get(item.taskRef))
    if (!task || !trackIdentity || task.directory) return task
    try {
      const info = await stat(join(workspace, item.taskRef), { bigint: true })
      task.directory = directoryIdentity(workspace, item.taskRef, info)
      return task
    } catch {
      return null
    }
  })
  return found.filter((task) => task !== null)
}

function followTask(
  workspace: string,
  item: ScanEntry,
  steps: WorkflowStep[],
  reused: boolean,
  taken?: Iterable<string>,
): FollowTask {
  const fact: TaskFact = {
    taskRef: item.taskRef,
    taskDir: join(workspace, ...item.taskRef.split('/')),
    repoRoot: workspace,
    title: item.title,
    status: item.status,
    phase: PHASES[item.status] ?? 'plan',
    stale: false,
  }
  return {
    name: workflowNameFor(fact, taken),
    fact,
    steps,
    nodeCount: steps.length,
    updatedAt: item.updatedAt,
    archived: item.archived,
    workspace,
    ...(item.directory && { identity: { ...item.directory, reused } }),
  }
}

/** 单独查看已选目录，只读这项任务的内容。保留归档重名检查，不共用工作台的扫描缓存。 */
export async function readFollowTask(
  workspace: string,
  ref: string,
  generation: string,
  files: ProjectFiles,
): Promise<FollowTask | undefined> {
  const directories = await taskDirectories(workspace)
  const item = directories.find((entry) => entry.taskRef === ref)
  if (!item) return
  const info = await lstat(join(workspace, ref), { bigint: true })
  if (!info.isDirectory() || directoryGeneration(info) !== generation) return
  const entry = await readTask(workspace, item, undefined, files)
  if (!entry) return
  entry.directory = directoryIdentity(workspace, ref, info)
  const steps = await readWorkflowSteps(workspace, files)
  const reused = directories.some((other) => item !== other && item.dir === other.dir)
  return { ...followTask(workspace, entry, steps, reused), files }
}

/** 工作区列表：registry 在就用它；不在时用调用方给的 fallback，没有就不列。 */
function workspacePaths(ctx: Context, fallbackCwd: string | undefined): string[] {
  const registry = ctx.get('workspaceRegistry') as WorkspaceRegistryLike | undefined
  const paths: string[] = []
  if (registry !== undefined && typeof registry.list === 'function') {
    try {
      for (const workspace of registry.list()) {
        // DSH 不同版本的工作区字段名：`path`（2.0 之前）/ `root` / `dir`——都认。
        const candidate =
          (workspace as { path?: unknown; root?: unknown; dir?: unknown } | undefined)?.path ??
          (workspace as { root?: unknown } | undefined)?.root ??
          (workspace as { dir?: unknown } | undefined)?.dir
        if (typeof candidate === 'string' && candidate !== '') paths.push(candidate)
      }
    } catch {
      /* 服务坏了就退回当前工作区 */
    }
  }
  if (paths.length === 0 && fallbackCwd !== undefined && fallbackCwd !== '') {
    paths.push(fallbackCwd)
  }
  return [...new Set(paths)]
}

/**
 * 扫描全部工作区的任务，按标题分配图名（同标题加任务目录名后缀）。
 *
 * @param ctx - 插件上下文（读 `workspaceRegistry`）。
 * @param fallbackCwd - registry 不在时用哪个目录（通常是当前会话的工作区）。
 */
/** 扫描缓存：`graph/list` 每次扫 475 个 task.json + workflow.md，轮询时累积会把 host 打爆。 */
const scanCache = new Map<
  string,
  { at: number; mtime: number; found: ScanEntry[]; trackIdentity: boolean }
>()
/** 兜底 TTL：目录 mtime 没变时最多这么久重扫一次（新任务主要靠 mtime 失效立刻可见）。 */
const SCAN_CACHE_TTL_MS = 30_000

/** `.specrune/tasks` 目录的 mtime（新任务 / 归档都会改它）；读不到回 0（视为总变）。 */
function tasksRootMtime(workspace: string): number {
  try {
    return statSync(join(workspace, '.specrune', 'tasks')).mtimeMs
  } catch {
    return 0
  }
}

/** 显式刷新只核对指定项目。普通轮询仍走目录 mtime 和 30 秒缓存。 */
export async function refreshScanCache(workspace: string): Promise<boolean> {
  const cached = scanCache.get(workspace)
  if (cached === undefined) return false
  const previous = new Map(cached.found.map((item) => [item.taskRef, item]))
  const mtime = tasksRootMtime(workspace)
  const found = await scanWorkspace(
    workspace,
    cached.trackIdentity,
    cached.mtime === mtime ? previous : undefined,
  )
  const changed =
    found.length !== previous.size || found.some((item) => previous.get(item.taskRef) !== item)
  if (changed) scanCache.set(workspace, { ...cached, at: Date.now(), mtime, found })
  return changed
}

/** 清扫描缓存（测试用；生产靠目录 mtime + 30 秒兜底）。 */
export function clearScanCache(): void {
  scanCache.clear()
}

export async function listFollowTasks(
  ctx: Context,
  fallbackCwd?: string,
  options: { reserved?: Iterable<string>; trackIdentity?: boolean } = {},
): Promise<FollowIndex> {
  const tasks: FollowTask[] = []
  // 文件图的名字先占住：派生图名与文件图同名会让 `graph/load` 被文件图遮蔽。
  const taken = new Set([...(options.reserved ?? [])].map((name) => name.toLowerCase()))
  for (const workspace of workspacePaths(ctx, fallbackCwd)) {
    const steps = await readWorkflowSteps(workspace)
    const cached = scanCache.get(workspace)
    const mtime = tasksRootMtime(workspace)
    const trackIdentity = options.trackIdentity === true
    // 目录 mtime 变了（新任务 / 归档）立刻重扫，不靠 TTL 等 5 分钟（R1-4）。
    const fresh =
      cached !== undefined &&
      cached.trackIdentity === trackIdentity &&
      cached.mtime === mtime &&
      Date.now() - cached.at < SCAN_CACHE_TTL_MS
    const found = fresh ? cached.found : await scanWorkspace(workspace, trackIdentity)
    if (!fresh) scanCache.set(workspace, { at: Date.now(), mtime, found, trackIdentity })
    const counts = new Map<string, number>()
    if (trackIdentity) {
      for (const { dir } of found) counts.set(dir, (counts.get(dir) ?? 0) + 1)
    }
    // 活跃在前、归档在后；同一类按目录名。
    found.sort((a, b) => Number(a.archived) - Number(b.archived) || a.dir.localeCompare(b.dir))
    for (const item of found) {
      const task = followTask(workspace, item, steps, counts.get(item.dir) !== 1, taken)
      taken.add(task.name)
      tasks.push(task)
    }
  }
  return { tasks, byName: new Map(tasks.map((task) => [task.name, task])) }
}

/**
 * 派生图条目 → 列表线格式（`source` / `workspace` / `status` / `running` 是新增字段）。
 *
 * `nodeCount` 是**图里实际画出来的步骤数**（由调用方按派生实例或阶段回退算），
 * 不是 `workflow.md` 的步骤总数：派生图只画已触发的步骤（R1-2）。
 *
 * `running` 只给「有实例会话」的图：没有实例时留空，界面据此把暂停 / 继续都禁用。
 */
export function followEntry(
  task: FollowTask,
  nodeCount: number = task.nodeCount,
  running?: boolean,
): WorkflowEntry {
  return {
    name: task.name,
    nodeCount,
    updatedAt: task.updatedAt,
    runState: true,
    source: FOLLOW_SOURCE,
    sourceLabel: SPECRUNE_SOURCE_LABEL,
    readonly: true,
    workspace: task.workspace,
    sourceRef: task.fact.taskRef,
    ...(task.identity && { sourceKey: task.identity.key }),
    ...(task.identity && task.steps.length > 0 && { hasDefinition: true as const }),
    status: task.fact.status,
    ...(running === undefined ? {} : { running }),
  }
}
