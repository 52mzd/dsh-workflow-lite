/**
 * dsh-workflow-lite — 「工作流中心 · 存储」：数据目录的统计与清理。
 *
 * 统计数据目录里的几样东西：工作流、我的步骤、记忆库（连同记忆的版本）、实例记录（`runs/` 下的图快照与回答）、
 * 旧版本遗留的任务描述（`.dispatch/`：早先编译时写在这里，现在任务描述放在各实例目录的 `tasks/` 里，
 * 不再有人写它、也不再有人读它）。
 *
 * 三样能清的东西：旧版遗留文件（随时可删）、已结束的实例记录（完成 / 已取消；只删索引条目与快照，
 * 工作区里的状态文件不动）、各实例存下的产出旧版（`runs/<实例>/history/`，现在的文件不动）。
 *
 * @module @xiaoso/dsh-workflow-lite/host/runs/storage
 */

import type { Dirent } from 'node:fs'
import { readdir, stat } from 'node:fs/promises'
import { join } from 'node:path'
import { MEMORY_VERSIONS_DIR, VERSIONS_DIR } from '../../shared/limits.ts'
import type { StorageStats } from '../../shared/wire/run.ts'
import { removeTree } from '../store/atomic.ts'
import { dispatchRoot, memoriesDir, templatesDir, workflowsDir } from '../store/paths.ts'
import { HISTORY_DIR } from './history.ts'
import type { RunService } from './service.ts'
import { RUNS_DIR, runDir } from './store.ts'

export type StorageAction = 'stats' | 'clearDispatch' | 'clearFinished' | 'clearHistory'

async function treeSize(dir: string): Promise<{ files: number; bytes: number }> {
  let entries: Dirent[]
  try {
    entries = await readdir(dir, { withFileTypes: true })
  } catch {
    return { files: 0, bytes: 0 }
  }
  let files = 0
  let bytes = 0
  for (const entry of entries) {
    const full = join(dir, entry.name)
    if (entry.isDirectory()) {
      const inner = await treeSize(full)
      files += inner.files
      bytes += inner.bytes
    } else if (entry.isFile()) {
      files += 1
      bytes += await stat(full).then(
        (info) => info.size,
        () => 0,
      )
    }
  }
  return { files, bytes }
}

/** 记忆库里有几条（数元数据文件）。 */
async function memoryCount(dir: string): Promise<number> {
  const names = await readdir(dir).catch(() => [] as string[])
  return names.filter((name) => name.endsWith('.json')).length
}

export async function storageAction(
  runs: RunService,
  dataDir: string,
  action: StorageAction,
  workspace?: string,
): Promise<StorageStats> {
  // 插件会清理整个库（含旧版无索引目录），限定工作区的窗口只处理索引中属于本项目的实例。
  const list = async () =>
    (await runs.list(undefined, true)).filter(
      (item) => workspace === undefined || item.cwd === workspace,
    )
  let all = await list()
  let cleared: number | undefined
  if (action === 'clearDispatch') {
    cleared = (await treeSize(dispatchRoot(dataDir))).files
    await removeTree(dispatchRoot(dataDir))
  }
  if (action === 'clearFinished') {
    const finished = all.filter((item) => item.status === 'done' || item.status === 'cancelled')
    for (const item of finished) await runs.remove(item.id, false)
    cleared = finished.length
    all = await list()
  }
  const ids =
    workspace === undefined
      ? await readdir(join(dataDir, RUNS_DIR)).catch(() => [] as string[])
      : all.map((item) => item.id)
  const dirs = ids.map((id) => runDir(dataDir, id))
  const histories = dirs.map((dir) => join(dir, HISTORY_DIR))
  if (action === 'clearHistory') {
    cleared = 0
    for (const dir of histories) {
      cleared += (await treeSize(dir)).files
      await removeTree(dir)
    }
  }
  const [
    workflows,
    templates,
    versions,
    memoryTree,
    memoryVersions,
    memories,
    snapshots,
    dispatch,
  ] = await Promise.all([
    treeSize(workflowsDir(dataDir)),
    treeSize(templatesDir(dataDir)),
    treeSize(join(dataDir, VERSIONS_DIR)),
    treeSize(memoriesDir(dataDir)),
    treeSize(join(dataDir, MEMORY_VERSIONS_DIR)),
    memoryCount(memoriesDir(dataDir)),
    workspace === undefined
      ? treeSize(join(dataDir, RUNS_DIR)).then((tree) => tree.bytes)
      : treeBytes(dirs),
    treeSize(dispatchRoot(dataDir)),
  ])
  return {
    dataDir,
    workflows: workflows.files,
    workflowBytes: workflows.bytes,
    templates: templates.files,
    templateBytes: templates.bytes,
    versions: versions.files,
    versionBytes: versions.bytes,
    memories,
    memoryBytes: memoryTree.bytes + memoryVersions.bytes,
    instances: all.length,
    finished: all.filter((item) => item.status === 'done' || item.status === 'cancelled').length,
    instanceBytes: snapshots,
    historyBytes: await treeBytes(histories),
    dispatchFiles: dispatch.files,
    dispatchBytes: dispatch.bytes,
    ...(cleared === undefined ? {} : { cleared }),
  }
}

async function treeBytes(dirs: string[]): Promise<number> {
  const sizes = await Promise.all(dirs.map(treeSize))
  return sizes.reduce((sum, tree) => sum + tree.bytes, 0)
}
