/** Adapt the Rust controller's task/step facts to the upstream read-only graph source. */
import { join } from 'node:path'
import { DerivedRuns } from '../../src/host/runs/derived.ts'
import { createSpecruneSource } from '../../src/sources/specrune/index.ts'
import { clearSessionCache } from '../../src/sources/specrune/steps.ts'
import { ensureDerived } from '../../src/sources/specrune/task.ts'
import { createFollowPort, type FollowPort } from '../../src/sources/specrune/tasks.ts'
import { inside, type Session, type Workspaces } from './workspaces.ts'

// The Rust adapter records only explicit phase-step calls, not shell text or
// replies. Restore their event shape for the upstream parser without fabricating
// timestamps, task start events or subagent calls.
function snapshot(row: Session) {
  const steps = (row.steps ?? []).filter((step) => /^\d+\.\d+$/u.test(step))
  return {
    session: { cwd: row.cwd },
    events: steps.map((step, index) => ({
      seq: (row.updated ?? 0) + index,
      type: 'tool/call',
      data: {
        name: 'exec',
        arguments: JSON.stringify({ command: 'specrune context --mode phase --step ' + step }),
      },
    })),
  }
}

export function managedFollow(
  workspaces: Workspaces,
  dataDir: () => string,
  reserved: () => Promise<string[]>,
  sessions: { running: (id: string) => Promise<boolean> },
  warn: (message: string) => void,
) {
  const derived = new DerivedRuns()
  const registry = {
    list: () =>
      [...workspaces.roots]
        .filter((path) => inside(path, join(path, '.specrune', 'tasks')))
        .map((path) => ({ path })),
  }
  const ctx = { get: (key: string) => (key === 'workspaceRegistry' ? registry : undefined) }
  const scan = createFollowPort(ctx as unknown as Parameters<typeof createFollowPort>[0], {
    reserved,
  })
  // Rust always supplies the registry. Never use a viewer's fallback cwd
  // if the only available task directory linked outside its project.
  const follow: FollowPort = { index: (names) => scan.index(names) }
  const source = createSpecruneSource({ follow, derived, dataDir, sessions, warn })
  const stamps = new Map<string, string>()
  let previous = ''
  let checked = 0

  async function sync(force = false) {
    const rows = [...workspaces.sessions.values()]
      .filter((row) => row.task)
      .sort(
        (a, b) => Number(!!b.running) - Number(!!a.running) || (b.updated ?? 0) - (a.updated ?? 0),
      )
    const signature = JSON.stringify(
      rows.map((row) => [row.id, row.cwd, row.task, row.steps, row.running]),
    )
    if (!force && signature === previous && Date.now() - checked < 3000) return
    if (signature !== previous) clearSessionCache()
    previous = signature
    checked = Date.now()
    const owners = new Map<string, Session>()
    for (const row of rows) {
      if (!row.task || /[\\/]/u.test(row.task)) continue
      const path = join(row.cwd, '.specrune', 'tasks', row.task)
      if (!owners.has(path)) owners.set(path, row)
    }
    const index = owners.size ? await follow.index() : { tasks: [], byName: new Map() }
    const seen = new Set<string>()
    for (const task of index.tasks) {
      const owner = owners.get(task.fact.taskDir)
      if (!owner || task.archived || task.fact.phase === 'finish') continue
      seen.add(task.name)
      const stamp = JSON.stringify([
        owner.id,
        owner.steps,
        task.fact.status,
        task.updatedAt,
        task.steps,
      ])
      const old = derived.sessionOf(task.name)
      if (old === owner.id && stamps.get(task.name) === stamp && !force) continue
      if (old && old !== owner.id) derived.remove(task.name)
      // Scope the session lookup to this task alone. A session selected for
      // viewing one graph never supplies evidence for an unrelated task.
      await ensureDerived(
        {
          derived,
          dataDir,
          follow: { index: async () => index },
          sessionQuery: () => ({
            readSession: async (id) => (id === owner.id ? snapshot(owner) : undefined),
          }),
        },
        task.fact,
        owner.id,
        { owner: true },
      )
      stamps.set(task.name, stamp)
    }
    for (const item of derived.list(undefined, true)) {
      if (
        (item.cwd && !workspaces.roots.has(item.cwd)) ||
        (item.session && !seen.has(item.workflow))
      ) {
        derived.removeById(item.id)
        stamps.delete(item.workflow)
      }
    }
  }
  return { source, sync, owner: (name: string) => derived.sessionOf(name) }
}
