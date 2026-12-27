import assert from 'node:assert/strict'
import { mkdirSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

export const ref = '.specrune/tasks/host'

export function observation(cwd, host) {
  const dir = join(cwd, ref)
  mkdirSync(dir, { recursive: true })
  writeFileSync(join(dir, 'task.json'), JSON.stringify({ title: 'Build', status: 'in_progress' }))
  writeFileSync(
    join(cwd, '.specrune', 'workflow.md'),
    '#### 2.1 Work\n#### 2.2 Review\n#### 2.3 Fix\n',
  )
  const info = statSync(dir, { bigint: true })
  const generation = [info.dev, info.ino, info.birthtimeNs].join(':')
  return { id: 'view', host, cwd, task: 'host', external: { ref, generation, steps: [] } }
}

export function report(row, id, at) {
  row.external.steps.push({ id, at, via: 'main' })
  row.external.cursor = id
  row.external.cursorAt = at
}

export async function source(rpc) {
  const { name, sourceKey } = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
  assert.ok(sourceKey)
  return { name, sourceKey }
}
