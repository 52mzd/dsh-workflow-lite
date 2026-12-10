/**
 * dsh-workflow-lite — 从投影把派生实例**建回来**（`run/list` 用）。
 *
 * 派生实例只在内存里：重启后 `DerivedRuns` 是空的，不恢复的话「运行实例」页要等某个任务被
 * `ensure` 才出现一行。这里按投影的 `steps` 推状态、按**当前** `taskDir` 重建图——
 * 不写投影、不认领会话。
 *
 * 三条约束（都是踩过的坑，改之前先读）：
 * - **不认领**：`owner: true` 的 `claimSession` 会让「暂停」停掉打开列表的用户会话（R2）。
 * - **会话来源优先投影记录的 owner**：打开列表的人可能在另一个会话，用它重算会得空（R1）。
 * - **按当前 `taskDir` 重建结构**：任务归档后投影里记的还是旧路径，资源卡读不到文件。
 *
 * @module @xiaoso/dsh-workflow-lite/sources/specrune/restore
 */

import type { DerivedRuns } from '../../host/runs/derived.ts'
import { listProjectionSlugs, projectionSlug, readProjection } from './cache.ts'
import { deriveDocument, resolveSteps } from './graph.ts'
import { readTriggeredSteps, type SessionQueryLike } from './steps.ts'
import { followPatch } from './task.ts'
import type { FollowIndex } from './tasks.ts'

/** 恢复节流：`run/list` 会被界面频繁调用，别每次都扫几百个任务（宿主 CPU 会飙）。 */
const RESTORE_INTERVAL_MS = 30_000
let restoredAt = 0

/** 测试用：清掉节流时间戳（否则同一进程里的第二个用例不会恢复）。 */
export function resetRestoreThrottle(): void {
  restoredAt = 0
}

/** 恢复要的依赖面。 */
export interface RestoreDeps {
  follow: { index(): Promise<FollowIndex> }
  derived: DerivedRuns
  dataDir: () => string
  sessionQuery?: () => SessionQueryLike | undefined
}

/**
 * 按投影把派生实例建回来。
 *
 * 同一个数据目录里 30 秒最多扫一次：界面刷新列表时不该每次都全量扫任务目录。
 */
export async function restoreDerivedInstances(
  deps: RestoreDeps,
  session: string | undefined,
): Promise<void> {
  if (session === undefined) return
  const now = Date.now()
  if (now - restoredAt < RESTORE_INTERVAL_MS) return
  restoredAt = now
  const slugs = await listProjectionSlugs(deps.dataDir())
  if (slugs.size === 0) return
  let index: FollowIndex
  try {
    index = await deps.follow.index()
  } catch {
    return
  }
  for (const task of index.tasks) {
    if (deps.derived.documentOf(task.name) !== undefined) continue
    const ref = task.fact.taskRef
    const legacy = ref.split('/').at(-1) ?? ref
    if (!slugs.has(projectionSlug(ref)) && !slugs.has(legacy)) continue
    try {
      const projection = await readProjection(deps.dataDir(), ref)
      if (projection === null) continue
      // 投影文件名不含工作区身份：同名任务（如各工作区的 `00-bootstrap-guidelines`）会共用一份。
      // 用投影里记的 `repoRoot` 校验，别把别的工作区的图恢复成这个任务的实例（R5）。
      if (projection.task.repoRoot !== task.fact.repoRoot) continue
      // 会话来源：**优先投影记录的 owner 会话**。打开列表的人可能在另一个会话里，
      // 那个会话没有这个任务的历史，用它重算会得空、退回旧 steps（1.1 永远补不回）。
      const source = projection.session ?? session
      const triggered =
        projection.stale === true && source !== undefined
          ? await readTriggeredSteps(deps.sessionQuery?.(), source, task.fact.taskDir, {
              // 只看主会话（不为几十个子代理会话再读一遍）；且**只信本任务的记录**。
              skipChildren: true,
              requireScoped: true,
            })
          : []
      // 步骤集合统一走 `resolveSteps`（并集 + 按定义展示 + 产物证据兜底 + 按定义排序）。
      const resolved = resolveSteps({
        defs: task.steps,
        phase: task.fact.phase,
        projection,
        fresh: triggered,
        taskDir: task.fact.taskDir,
      })
      const document = deriveDocument({ task: task.fact, steps: resolved })
      deps.derived.ensure({
        workflow: task.name,
        document,
        // 归属用**投影记录的 owner 会话**：`follow/control` 的暂停按 `sessionOf` 停会话，
        // 设成「打开列表的会话」会让暂停停错人（R2）。旧投影没有 `session` 就**不设**——
        // 无主实例在列表里不过滤，`restored` 让暂停 / 继续直接拒绝（别去停打开列表的会话）。
        ...(projection.session === undefined ? {} : { session: projection.session }),
        cwd: task.fact.repoRoot,
        // 只有「没有 owner 会话」的旧投影才标 restored（暂停 / 继续无意义）；
        // 新投影记了 owner，暂停该停它——标成 restored 会把暂停目标丢掉（R12）。
        ...(projection.session === undefined ? { restored: true as const } : {}),
      })
      // 有步骤就按它推状态。恢复传 `inferred: false`：按任务 `phase` 推（进行中的任务有
      // `running`，`finish` 走 followPatch 第一分支全 `done`），不把全部步骤标 done。
      let steps = resolved
      // 拿不到事件时间（会话里认不出这个任务，比如别的会话跑的）：用**投影自己记的写入时刻**兜底，
      // 别回退 `now`——否则实例的「建立/更新」显示成「打开 app 的时刻」，像刚跑过一样。
      if (steps.every((step) => step.at === undefined)) {
        const saved = Date.parse(projection.savedAt)
        const fallback = Number.isNaN(saved) ? projection.cursor.time : saved
        if (Number.isFinite(fallback) && fallback > 0) {
          steps = steps.map((step) => ({ ...step, at: fallback }))
        }
      }
      if (steps.length > 0) {
        const patch = followPatch({ steps }, task.fact, null, false)
        if (patch !== null) deps.derived.apply(task.name, patch)
      }
    } catch {
      // 任务已删 / 投影读不出：跳过它，别让整个列表失败。
    }
  }
}
