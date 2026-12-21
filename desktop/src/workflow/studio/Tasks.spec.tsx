import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { currentLink, location, type TaskRow } from './model'
import { Projects } from './Projects'
import { Tasks } from './Tasks'

const task: TaskRow = {
  id: 'review',
  ref: '.specrune/tasks/review',
  generation: 'first',
  title: '核对交付物',
  status: 'in_progress',
  updated: 1,
  active: true,
  host: 'codex',
  archived: false,
}
const archive = {
  ...task,
  archived: true,
  id: 'archive/2026-12/review',
  ref: '.specrune/tasks/archive/2026-12/review',
  generation: 'older',
  active: false,
}
const render = (tasks: TaskRow[], initialId?: string) =>
  renderToStaticMarkup(
    <Tasks
      tasks={tasks}
      initialId={initialId}
      root="/repo"
      busy={false}
      link={vi.fn()}
      linked={undefined}
      follow={vi.fn()}
      choose={vi.fn()}
      relay={vi.fn()}
    />,
  )

it('leaves completed, archived and replaced task folders unlinked', () => {
  expect(currentLink([task], { ...task })).toBe(task)
  expect(currentLink([{ ...task, generation: 'new' }], task)).toBeUndefined()
  expect(currentLink([{ ...task, status: 'completed' }], task)).toBeUndefined()
  expect(currentLink([archive], archive)).toBeUndefined()
})
it('starts in the archive for projects without any current tasks', () => {
  const html = render([archive])
  expect(html).toContain('核对交付物')
  expect(html).toContain('查看任务流')
  expect(html).toContain('任务文档')
  expect(html).not.toContain('归档任务')
  expect(html).not.toContain('关联到画布')
  expect(html).not.toContain('多端接力')
  expect(html).not.toContain('自动跟随')
})
it('takes the panel task ref over the current session, including archive months', () => {
  const other = { ...task, id: 'second', generation: 'next', title: '修订', active: false }
  const tasks = [task, other, archive]
  const current = render(tasks, other.id)
  expect(current).toContain('<h2>修订</h2>')
  expect(current).toContain('任务文档')
  expect(current).toContain('归档任务')
  const archived = render(tasks, archive.id)
  expect(archived).toContain('<code>' + archive.ref + '</code>')
  expect(archived).not.toContain('归档任务')
  expect(archived).not.toContain('查看任务流 · 修订')
})
it('keeps documents and archive accessible when a task is complete', () => {
  const html = render([{ ...task, active: false, status: 'completed' }])
  expect(html).toContain('任务文档')
  expect(html).toContain('归档任务')
  expect(html).not.toContain('关联到画布')
})
it('offers automatic following and linking only for eligible tasks', () => {
  const html = render([task, archive])
  expect(html).toContain('Codex')
  expect(html).toContain('关联到画布')
  expect(html).toContain('自动跟随')
  expect(html).not.toContain('2026-12/review')
})
it('previews the active task even if an earlier row has no session', () => {
  const first = { ...task, id: 'other', generation: 'second', title: '编写文档', active: false }
  const html = render([first, task])
  expect(html).toContain('<h2>核对交付物</h2>')
  expect(html).toContain('查看任务流 · 编写文档')
  expect(html).toContain('查看任务流 · 核对交付物')
  expect(html.match(/多端接力/g)).toHaveLength(1)
  expect(html).toContain('data-testid="follow-auto"')
})
it('uses full project paths for distinct names in both display modes', () => {
  const root = '/local/one/desktop'
  const other = '/local/two/desktop'
  try {
    for (const view of ['grid', 'list']) {
      vi.stubGlobal('localStorage', { getItem: () => view })
      const html = renderToStaticMarkup(
        <Projects root={root} recent={[other, root]} busy={false} open={vi.fn()} />,
      )
      expect(html).toContain('data-grid="' + (view === 'grid') + '"')
      expect(html).toContain('title="' + root + '"')
      expect(html).toContain('title="' + other + '"')
      expect(html.match(/aria-current="true"/g)).toHaveLength(1)
    }
  } finally {
    vi.unstubAllGlobals()
  }
})
it('keeps full workflow and automatic progress distinct in the native toolbar', () => {
  const source = {
    name: '核对交付物',
    key: 'foo',
    ref: task.ref,
    mode: 'auto' as const,
    hasDefinition: true,
  }
  const view = { workflow: null, instance: 'run-id', readOnly: true }
  const info = location('studio', view, source, undefined, 'Project')
  expect(info).toMatchObject({
    title: task.title,
    selected: 'auto',
    subtitle: '自动跟随',
    back: true,
  })
  expect(
    location('studio', { ...view, view: 'definition' }, source, undefined, 'Project'),
  ).toMatchObject({ full: true, selected: '', subtitle: '完整流程' })
})
