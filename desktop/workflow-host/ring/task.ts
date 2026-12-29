import { constants, lstatSync, realpathSync } from 'node:fs'
import { lstat, open, realpath } from 'node:fs/promises'
import { homedir } from 'node:os'
import { join } from 'node:path'
import { workflowNameFor } from '../../../src/sources/specrune/graph.ts'
import { hasResearchReport, type ProjectFiles } from '../../../src/sources/specrune/projectFiles.ts'
import { readFollowTask } from '../../../src/sources/specrune/tasks.ts'
import { artifactSlots } from '../../shared/taskArtifact.ts'

// Only the guide, metadata and three inputs of the upstream completion-criteria
// check can be opened. Resource cards themselves only consume file sizes.
function projectFiles(root: string, dir: string): ProjectFiles {
  const readable = new Map([
    [join(root, '.specrune', 'workflow.md'), 2 << 20],
    [join(dir, 'task.json'), 1 << 20],
    [join(dir, 'prd.md'), 2 << 20],
    [join(dir, 'implement.jsonl'), 1 << 20],
    [join(dir, 'check.jsonl'), 1 << 20],
  ])
  const allowed = new Set([
    ...readable.keys(),
    ...Array.from(artifactSlots, (stem) => join(dir, stem + '.md')),
  ])
  return {
    // Only report existence is needed. Never admit research files to readText.
    hasResearch: (taskDir) => taskDir === dir && hasResearchReport(dir),
    size(path) {
      if (!allowed.has(path)) return
      try {
        const info = lstatSync(path)
        if (info.isFile() && info.nlink === 1 && realpathSync(path) === path) return info.size
      } catch {
        // The task may have moved, or the file may simply not exist yet.
      }
    },
    async readText(path, encoding) {
      const limit = readable.get(path)
      if (!limit) throw new Error('不可用的工作流来源')
      const before = await lstat(path, { bigint: true })
      if (
        !before.isFile() ||
        before.nlink !== 1n ||
        before.size > limit ||
        (await realpath(path)) !== path
      )
        throw new Error('不可用的工作流来源')
      const file = await open(
        path,
        constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK,
      )
      try {
        const info = await file.stat({ bigint: true })
        if (
          info.dev !== before.dev ||
          info.ino !== before.ino ||
          info.size !== before.size ||
          info.nlink !== 1n
        )
          throw new Error('工作流来源已变化')
        const data = Buffer.alloc(Number(info.size))
        for (let at = 0; at < data.length;) {
          const { bytesRead } = await file.read(data, at, data.length - at, at)
          if (!bytesRead) throw new Error('工作流来源已变化')
          at += bytesRead
        }
        return data.toString(encoding)
      } finally {
        await file.close()
      }
    },
  }
}

export async function ringTask(root: string, ref: string, generation: string) {
  if (!/^\.specrune\/tasks\/(?:archive\/\d{4}-\d{2}\/)?[^/\\\0\r\n]+$/u.test(ref))
    throw new Error('任务来源已失效')
  const dir = join(root, ref)
  if ((await realpath(dir)) !== dir) throw new Error('任务来源已失效')
  const task = await readFollowTask(root, ref, generation, projectFiles(root, dir))
  if (!task) throw new Error('任务来源已失效')

  // The raw guide and task metadata never cross the pipe. Sanitize titles
  // before they are copied to names, prompts and both sets of cards.
  const label = (value: string) =>
    value
      .replaceAll(root, '.')
      .replaceAll(homedir(), '~')
      .replace(/(?:\/Users\/|\/home\/|[A-Za-z]:[\\/]Users[\\/])[^\s/\\]+/giu, '~')
      .replace(/\b(?:bearer\s+|(?:api[_-]?key|password|token|secret)\s*[:=]\s*)\S+/giu, '…')
  const fact = { ...task.fact, title: label(task.fact.title) }
  return {
    ...task,
    fact,
    name: workflowNameFor(fact),
    steps: task.steps.map((step) => ({ ...step, title: label(step.title) })),
  }
}
