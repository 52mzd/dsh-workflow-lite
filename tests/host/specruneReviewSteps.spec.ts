import { basename } from 'node:path'
import { describe, expect, it } from 'vitest'
import { isStep } from '../../src/shared/model.ts'
import { validateDocument } from '../../src/shared/validate.ts'
import {
  artifactEvidence,
  assertGraphShape,
  deriveDocument,
  resolveSteps,
  type TaskFact,
} from '../../src/sources/specrune/graph.ts'
import { nativeReviewSteps, reviewSteps } from '../../src/sources/specrune/reviewSteps.ts'
import { parseWorkflowSteps } from '../../src/sources/specrune/stepDefinitions.ts'

const task: TaskFact = {
  repoRoot: '/project',
  taskDir: '/project/.specrune/tasks/example',
  taskRef: '.specrune/tasks/example',
  title: 'TDD',
  phase: 'execute',
  status: 'in_progress',
  stale: false,
}
const files = {
  readText: async () => '',
  size: (path: string) => (basename(path) === 'review.md' ? 128 : undefined),
}
const defs = parseWorkflowSteps(`
#### 2.1 Red — write the failing test [required · repeatable]
#### 2.2 Green — implement to pass [required · repeatable]
#### 2.3 Refactor within green [on demand]
#### 2.4 Review — fresh check [required · repeatable]
#### 2.5 Fix findings and re-review [required · repeatable]
#### 3.1 Spec update [required · once]
#### 3.2 Commit and open the PR [required · once]
`)
const roles = reviewSteps(defs)
const input = { task, steps: defs, files, roles }

describe('TDD 工作流的评审分支', () => {
  it('实现和重构按序连接，审查通过后更新规范，修复后直接复审', () => {
    const doc = deriveDocument(input)
    expect(assertGraphShape(doc, defs)).toEqual([])
    expect(validateDocument(doc, { workflowName: 'TDD', maxNodes: 100 })).toMatchObject({
      save: [],
      compile: [],
    })
    expect(doc.edges.map((edge) => edge.id).sort()).toEqual([
      '2.1->2.2',
      '2.2->2.3',
      '2.3->2.4',
      '2.4->2.5#fail',
      '2.4->3.1#pass',
      '2.4->task-review',
      '2.5->2.4#pass',
      '3.1->3.2',
      'task-review->2.5',
    ])
  })

  it('只把审查报告归到实际评审步骤，保留投影中的修复', () => {
    const steps = resolveSteps({
      ...task,
      files,
      defs,
      fresh: [],
      projection: { steps: [defs[4]] },
    })
    expect(steps.map((s) => s.id)).toEqual(['2.4', '2.5'])
    expect(artifactEvidence(task, files, roles)).toEqual([{ id: '2.4', via: 'main' }])
  })

  it('实现与评审使用相应的卡片，评审没有回滚标记', () => {
    const steps = defs.map((s) => ({ ...s, inferred: true as const }))
    const nodes = deriveDocument({ ...input, steps }).nodes.filter(isStep)
    expect(nodes.find((n) => n.id === '2.2')?.data.label).toBe('2.2 实现')
    expect(nodes.find((n) => n.id === '2.4')?.data.label).toBe('2.4 审查')
    expect(nodes.find((n) => n.id === '2.4')?.data.description).not.toContain('回滚')
    expect(nodes.find((n) => n.id === '2.5')?.data.label).toBe('2.5 修复')
    expect(nodes.find((n) => n.id === '2.3')?.data.label).toBe('2.3 Refactor within green')
  })

  it('等待修复时只去掉回边，不能将修复直接连到收尾步骤', () => {
    const pending = deriveDocument({ ...input, fixReturn: null })
    expect(pending.edges).toEqual(
      deriveDocument(input).edges.filter((edge) => edge.id !== '2.5->2.4#pass'),
    )
  })

  it('只剩局部步骤时沿用指南角色和实际出口', () => {
    const steps = defs.filter((s) => ['2.2', '2.4', '2.5', '3.2'].includes(s.id))
    const doc = deriveDocument({ ...input, steps, reviewExit: '3.2', fixReturn: '2.2' })
    expect(doc.edges.map((e) => e.id)).toEqual([
      '2.2->2.4',
      '2.4->2.5#fail',
      '2.4->3.2#pass',
      '2.5->2.2#pass',
      '2.4->task-review',
      'task-review->2.5',
    ])
  })

  it('更新规范未出现时，收尾仍接评审通过分支，不能虚构修复失败', () => {
    const steps = defs.filter((s) => ['2.4', '2.5', '3.2'].includes(s.id))
    const doc = deriveDocument({ ...input, steps })
    expect(doc.edges.filter((e) => e.target === '3.2').map((e) => e.id)).toEqual(['2.4->3.2#pass'])
  })

  it('仅在完整指南明确评审时切换，忽略执行阶段外的同名标题', () => {
    const tdd = { work: '2.2', review: '2.4', fix: '2.5', exit: '3.1' }
    expect(roles).toEqual(tdd)
    for (const title of [
      'Review',
      'rEvIeW-fresh check',
      'Review – fresh check',
      '**Check**',
      '审查',
      '评审：复审',
      '审核',
    ]) {
      const guide = parseWorkflowSteps(
        `#### 1.2 Review\n#### 2.2 Implement\n#### 2.4 ${title} [required]\n#### 2.5 Fix`,
      )
      expect(reviewSteps(guide), title).toEqual(tdd)
    }
    expect(reviewSteps([])).toEqual(nativeReviewSteps)
    for (const title of ['Rollback', 'Check status', 'Review plan', '修复后评审', 'Reviewing']) {
      expect(reviewSteps([{ id: '2.4', title }]), title).toEqual(nativeReviewSteps)
    }
    const standard = parseWorkflowSteps('#### 2.2 Review\n#### 2.4 Check')
    expect(reviewSteps(standard)).toEqual(nativeReviewSteps)
    const custom = parseWorkflowSteps('#### 2.1 Check status\n#### 2.6 _审核_\n#### 2.7 Review')
    expect(reviewSteps(custom).review).toBe('2.6')
    expect(artifactEvidence(task, files)).toEqual([{ id: '2.2', via: 'main' }])
    expect(deriveDocument({ ...input, roles: undefined })).toEqual(
      deriveDocument({ ...input, roles: nativeReviewSteps }),
    )
  })
})
