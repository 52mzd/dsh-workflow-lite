import { expect, it } from 'vitest'
import { stepGuidance } from './reader.js'

it('shows the verified step’s file notes, separately from linked documents and internal instructions', () => {
  const [title, text] = stepGuidance({ taskPreset: 'create-task', prompt: 'internal' }).section
  expect(title).toBe('SpecRune 任务产物')
  for (const name of ['task.json', 'prd.md', 'implement.jsonl', 'check.jsonl', '.specrune/tasks/'])
    expect(text).toContain(name)
  expect(text).not.toContain('internal')
  expect(stepGuidance({ taskPreset: 'report' }).section[1]).toContain('archive')
  expect(stepGuidance({ taskPreset: 'rollback' }).section[1]).toContain('无固定文件')
  const inferred = stepGuidance({ taskPreset: 'research', description: '文档推断' }, true)
  expect(inferred.description).toContain('核实')
  expect(inferred.description).not.toContain('文档推断')
})

it('keeps custom instructions even when the guide reuses an existing step number', () => {
  const step = { label: '1.2 发布', prompt: '项目说明' }
  expect(stepGuidance(step).section).toEqual(['步骤提示词', step.prompt])
  expect(stepGuidance({ ...step, taskPreset: 'unknown' }).section).toEqual([
    '步骤提示词',
    step.prompt,
  ])
})
