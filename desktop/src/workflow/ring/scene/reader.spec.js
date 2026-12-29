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
  expect(stepGuidance(step).commands).toBeUndefined()
  expect(stepGuidance(step).calls).toBeUndefined()
  expect(stepGuidance({ ...step, taskPreset: 'unknown' }).calls).toBeUndefined()
  expect(stepGuidance({ ...step, taskPreset: 'unknown' }).section).toEqual([
    '步骤提示词',
    step.prompt,
  ])
})

it('keeps command references separate from inferred progress, artifacts and helper commands', () => {
  const archive = stepGuidance({ taskPreset: 'report', prompt: 'internal' }, true)
  expect(archive.calls).toMatchObject([{ kind: 'skill', name: 'specrune-finish-work' }])
  expect(archive.commands[0]).toBe('SpecRune 指令')
  for (const command of ['task finish', 'session record --title', 'task archive <task>']) {
    expect(archive.commands[1]).toContain(`specrune ${command}`)
    expect(archive.section[1]).not.toContain(command)
  }
  expect(archive.commands[1]).not.toContain('internal')
  const research = stepGuidance({ taskPreset: 'research' })
  expect(research.calls).toMatchObject([
    { kind: 'agent', name: 'specrune_research', purpose: expect.stringMatching(/按需.*主会话/) },
  ])
  expect(research.section[1]).toContain('research/<slug>.md')
  expect(research.section[1]).not.toContain('specrune_research')
  expect(research.commands[0]).toBe('SpecRune 辅助指令')
  expect(research.commands[1]).toContain('specrune dispatch <slug>')
  expect(research.commands[1]).toContain('仅记录调研派发信息')
  expect(stepGuidance({ taskPreset: 'review' }).commands).toBeNull()
})

it('lists both roles in the same order for live and inferred steps', () => {
  for (const [taskPreset, names] of [
    ['implement', ['specrune-before-dev', 'specrune_implement']],
    ['review', ['specrune-review', 'specrune_check']],
    ['fix', ['specrune_implement', 'specrune-before-dev']],
  ]) {
    const { calls } = stepGuidance({ taskPreset })
    expect(calls.map(({ name }) => name)).toEqual(names)
    expect(calls.find(({ kind }) => kind === 'agent').purpose).toContain('主会话')
    expect(stepGuidance({ taskPreset }, true).calls).toEqual(calls)
  }
})
