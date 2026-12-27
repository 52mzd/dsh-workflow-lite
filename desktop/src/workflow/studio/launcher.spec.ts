import { expect, it } from 'vitest'
import { launcherTarget, launcherTask } from './launcher'
import type { TaskRow } from './model'

const path = '/开发/Project A'
const target = { path, ref: '.specrune/tasks/demo', generation: 'before' }
const task: TaskRow = {
  id: 'demo',
  title: '同名',
  ref: target.ref,
  generation: target.generation,
  updated: 12,
  active: false,
  archived: false,
  status: 'in_progress',
}

it('keeps the requested task in the chosen workspace even if another task is now active', () => {
  const active = { ...task, active: true, ref: '.specrune/tasks/other', generation: 'other' }
  const request = launcherTarget(JSON.stringify(target))
  expect(request).toEqual(target)
  expect(launcherTask(request!, { root: path, tasks: [active, task] })).toBe(task)
  expect(() => launcherTask(request!, { root: '/another', tasks: [task] })).toThrow('工作区已切换')
})

it('does not follow a directory replacement or a moved task under a stale link', () => {
  const replacement = { ...task, generation: 'after' }
  const moved = { ...task, archived: true, ref: '.specrune/tasks/archive/demo' }
  const state = { root: path, tasks: [replacement, moved] }
  expect(launcherTask(target, state)).toBeUndefined()
  expect(launcherTask({ ...target, ref: moved.ref }, state)).toBe(moved)
})

it('opens a project without picking a task on the caller’s behalf', () => {
  for (const value of [{ path }, { path, ref: '', generation: '' }]) {
    const request = launcherTarget(JSON.stringify(value))
    expect(request).toEqual({ path, ref: '', generation: '' })
    expect(
      launcherTask(request!, { root: path, tasks: [{ ...task, active: true }] }),
    ).toBeUndefined()
  }
})

it('rejects malformed navigation requests and incomplete task identities', () => {
  expect(launcherTarget('not json')).toBeUndefined()
  for (const value of [
    null,
    [],
    {},
    { path: '' },
    { path: 123 },
    { path, ref: 1 },
    { path, ref: task.ref },
    { ...target, generation: false },
  ]) {
    expect(launcherTarget(JSON.stringify(value))).toBeUndefined()
  }
})
