import { describe, expect, it, vi } from 'vitest'
import { parseWorkflowSteps } from '../../../../src/sources/specrune/stepDefinitions'
import { starter } from '../../model'
import { addFlow, initialLibrary, restoreLibrary, updateStage } from './relayPlans'
import { flowFromSteps, preparePlan, usesGuide } from './specRuneRelay'

const task = {
  id: 'receipt',
  title: '收据验收',
  generation: 'generation',
  ref: '.specrune/tasks/receipt',
  archived: false,
  active: true,
  status: 'in_progress',
  updated: 1,
}
const steps = parseWorkflowSteps(
  '#### 5.1 需求探索 [optional]\n#### 6.1 实现\n#### 6.2 审查\n#### 6.3 Fix findings and re-review\n',
)
const guide = async () => ({ steps, revision: 'test-revision', markdown: 'project guide' })

describe('project relay', () => {
  it('localizes generated labels and validates against the original project headings', async () => {
    const markdown =
      '#### 2.1 Implement\n#### 2.2 Review — fresh check\n#### 2.3 Fix API compatibility'
    const selected = parseWorkflowSteps(markdown)
    const flow = flowFromSteps(selected)
    expect(flow.name).toBe('SpecRune · 实现')
    expect(flow.nodes.map((node) => node.title)).toEqual([
      '2.1 实现',
      '2.2 审查',
      '2.3 Fix API compatibility',
    ])
    expect(flow.nodes.map((node) => node.phase)).toEqual(parseWorkflowSteps(markdown))
    const read = async () => ({ markdown, steps: parseWorkflowSteps(markdown), revision: 'a' })
    const { plan } = await preparePlan(flow, task, '', read, 'preview')
    expect(plan.stages[1].prompt).toContain('specrune context --mode phase --step 2.2')
    const changed = async () => ({
      ...(await read()),
      steps: parseWorkflowSteps(markdown.replace('Implement', '实现')),
    })
    await expect(preparePlan(flow, task, '', changed, 'preview')).rejects.toThrow(
      '「2.1 实现」已变更',
    )
  })

  it('blocks launch when only a step body changed since selection or preview', async () => {
    const snapshot = (body: string, revision: string) => {
      const markdown = '#### 2.2 Review\n' + body
      return { markdown, revision, steps: parseWorkflowSteps(markdown) }
    }
    const before = snapshot('Check changed files only.', 'original')
    const after = snapshot('Check all files.', 'revision-2')
    const flow = flowFromSteps(before.steps)
    expect(before.steps).toEqual(after.steps)
    const launch = (expectedRevision?: string) =>
      preparePlan(flow, task, '', async () => after, { expectedRevision })
    await expect(launch(before.revision)).rejects.toThrow('工作流已变更')
    await expect(launch()).rejects.toThrow('先预览')
    const preview = await preparePlan(flow, task, '', async () => after, 'preview')
    expect(preview.guide?.markdown).toBe(after.markdown)
    const { plan } = await launch(preview.guide?.revision)
    expect(plan.guideRevision).toBe(after.revision)
    expect(JSON.stringify(plan)).not.toContain('Check all files.')
  })
  it('retains project step identities across edits and repeats, without storing the target or goal', async () => {
    const initial = flowFromSteps([...steps, steps[2]])
    expect(initial.nodes.map((n) => n.role)).toEqual([
      'research',
      'implement',
      'check',
      'implement',
      'check',
    ])
    const flow = updateStage(initial, initial.nodes[2].id, {
      host: 'codex',
      title: '首次审查',
      prompt: '只读审查',
    })
    const raw = JSON.stringify(addFlow(initialLibrary(), flow))
    const restored = restoreLibrary(raw).flows[1]
    const { plan } = await preparePlan(restored, task, '检查空值', guide, 'preview')
    expect(plan.guideRevision).toBe('test-revision')
    expect(plan.stages[2]).toMatchObject({ host: 'codex', role: 'check', title: '首次审查' })
    expect(plan.stages[2].prompt).toContain('只读审查')
    expect(plan.stages[4].host).toBe('dsh')
    expect(
      plan.stages.map((s) => s.prompt.match(/^specrune context --mode phase --step (.*)$/m)?.[1]),
    ).toEqual(['5.1', '6.1', '6.2', '6.3', '6.2'])
    expect(plan.stages.every((s) => s.prompt.includes('检查空值'))).toBe(true)
    expect(raw).not.toMatch(/检查空值|收据验收|receipt|test-revision/)
    expect(() => restoreLibrary(raw.replace('5.1"', '5.1 invalid"'))).toThrow()
  })
  it('requires a task and checks the selected steps and final byte size on each launch', async () => {
    const flow = flowFromSteps(steps)
    await expect(preparePlan(flow, undefined, '', guide, 'preview')).rejects.toThrow('任务')
    await expect(
      preparePlan(
        flow,
        task,
        '',
        async () => ({
          steps: [{ id: '5.1', title: '已更名' }],
          revision: 'new',
          markdown: '#### 5.1 已更名',
        }),
        'preview',
      ),
    ).rejects.toThrow('已变更')
    await expect(preparePlan(flow, task, 'a'.repeat(128 * 1024), guide, 'preview')).rejects.toThrow(
      '512 KiB',
    )
    await expect(
      preparePlan(
        updateStage(flow, flow.nodes[0].id, { prompt: ' ' }),
        task,
        'check',
        guide,
        'preview',
      ),
    ).rejects.toThrow('第 1 步')
  })
  it('keeps independent plans independent even if a task is linked', async () => {
    const read = vi.fn()
    const flow = starter()
    expect(usesGuide(flow)).toBe(false)
    const { plan } = await preparePlan(flow, task, '', read, { expectedRevision: undefined })
    expect(plan.stages[0].prompt).toBe(flow.nodes[0].prompt)
    expect(read).not.toHaveBeenCalled()
  })
})
