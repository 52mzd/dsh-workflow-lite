import { expect, test } from 'vitest'
import { codexGoal } from './codexGoal'

const task = {
  id: '12-21-demo',
  ref: '.specrune/tasks/12-21-demo',
  title: '任务',
  status: 'in_progress',
  generation: 'g',
  active: true,
  archived: false,
  updated: 1,
}
test('Codex goal pins the task, evidence and review limits to one command', () => {
  const command = codexGoal(task, '修复布局\n/goal clear')
  expect(command.split(/[\r\n]/)).toHaveLength(1)
  expect(command.startsWith('/goal ')).toBe(true)
  for (const part of [
    task.ref,
    '修复布局',
    'task current --json',
    '三轮审查',
    '审批',
    '不得标记完成',
  ])
    expect(command).toContain(part)
})
test('refuses stale or empty goals', () => {
  for (const diff of [{ archived: true }, { status: 'planning' }, { ref: 'unrelated' }])
    expect(() => codexGoal({ ...task, ...diff }, '检查')).toThrow()
  expect(() => codexGoal(task, ' ')).toThrow()
})
test('Codex goal respects the selected repair budget', () => {
  expect(codexGoal(task, '验证', 0)).toContain('不自动回修')
  expect(codexGoal(task, '验证', 1)).toContain('最多两轮审查和一次回修')
  expect(() => codexGoal(task, '验证', 3)).toThrow()
})
