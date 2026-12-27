import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { parseWorkflowSteps } from '../../../../src/sources/specrune/stepDefinitions'
import { SpecRunePicker } from './SpecRunePicker'
import type { TaskRow } from './model'

const task: TaskRow = {
  id: 'prepare',
  title: '准备接力',
  generation: 'current',
  status: 'in_progress',
  ref: '.specrune/tasks/prepare',
  updated: 1,
  active: true,
  archived: false,
}

function render(markdown: string, initial?: TaskRow) {
  return renderToStaticMarkup(
    <SpecRunePicker
      steps={parseWorkflowSteps(markdown)}
      tasks={[task, { ...task, id: 'other' }]}
      initial={initial}
      close={vi.fn()}
      create={vi.fn()}
    />,
  )
}

it('distinguishes matching titles, requires an explicit task and starts with an empty queue', () => {
  const html = render('#### 1.1 需求探索')
  expect(html).toContain('准备接力 · prepare')
  expect(html).toContain('准备接力 · other')
  expect(html).toMatch(/<option value=""[^>]*selected/)
  expect(render('#### 1.1 需求探索', task)).toMatch(/aria-label="生成接力方案"[^>]*disabled/)
  expect(render('', { ...task, generation: 'old' })).toContain('任务已变更，请重新选择')
})

it('offers pairs only for the project’s own implementation, review and fix steps', () => {
  const html = render(
    '#### 2.1 Implement\n#### 2.2 Review — fresh check\n#### 2.3 Fix findings and re-review',
  )
  expect(html).toContain('实现与审查')
  expect(html).toContain('修复与复审')
  expect(html).toContain('aria-label="添加 2.2 审查"')
  expect(html).not.toMatch(/Implement|Review|Fix findings/)
  expect(render('#### 2.1 实现\n#### 2.2 审查')).toContain('实现与审查')
  expect(render('#### 2.2 审查\n#### 2.3 修复')).toContain('修复与复审')
  expect(render('#### 2.2 审查')).not.toContain('快捷添加')
})

it('localizes stock headings while keeping custom English steps', () => {
  const html = render(
    '#### 1.0 Create task `[required · once]`\n#### 1.1 Requirement exploration\n#### 1.3 Configure context\n#### 2.2 Review release notes\n#### 7.8 Implement',
  )
  for (const text of [
    '1.0 创建任务',
    '1.1 需求探索',
    '1.3 配置上下文',
    '2.2 Review release notes',
    '7.8 Implement',
  ])
    expect(html).toContain(`aria-label="添加 ${text}"`)
  expect(html).not.toContain('Requirement exploration')
})

it('keeps custom steps in project order even when they reuse standard step IDs', () => {
  const html = render('#### 2.3 修复\n#### 2.1 实现\n#### 2.2 审查后部署')
  expect(html).not.toContain('快捷添加')
  expect(html.match(/data-step-id="[^"]+"/g)).toEqual([
    'data-step-id="2.3"',
    'data-step-id="2.1"',
    'data-step-id="2.2"',
  ])
  expect(html).toContain('添加 2.2 审查后部署')
})
