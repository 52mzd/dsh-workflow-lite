import type { TaskRow, Workbench } from './model'

export type LauncherTarget = { path: string; ref: string; generation: string }

// Only a project with no task may omit the task identity. Project paths
// remain opaque here. The native open_project call checks authorization.
export function launcherTarget(value: string): LauncherTarget | undefined {
  let data: unknown
  try {
    data = JSON.parse(value)
  } catch {
    return
  }
  if (!data || typeof data !== 'object') return
  const { path, ref = '', generation = '' } = data as Record<string, unknown>
  if (typeof path !== 'string' || !path.trim()) return
  if (typeof ref !== 'string' || typeof generation !== 'string' || (ref && !generation)) return
  return { path, ref, generation }
}

// The main window can have been hidden through multiple task changes.
// A new directory reusing the same ref must never inherit the old link.
export function launcherTask(
  target: LauncherTarget,
  snapshot: Pick<Workbench, 'root' | 'tasks'>,
): TaskRow | undefined {
  if (target.path !== snapshot.root) throw Error('工作区已切换，请从启动器重新打开。')
  if (!target.ref) return
  return snapshot.tasks.find(
    (task) => task.ref === target.ref && task.generation === target.generation,
  )
}
