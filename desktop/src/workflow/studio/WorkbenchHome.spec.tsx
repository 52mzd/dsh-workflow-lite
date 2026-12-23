import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, expect, it, vi } from 'vitest'
import { landingPage, rememberLanding, WorkbenchHome } from './WorkbenchHome'
import type { TaskRow } from './model'

afterEach(() => vi.unstubAllGlobals())
it('starts at Home, restoring the editor only when it was the last primary surface', () => {
  const settings = new Map<string, string>()
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => settings.get(key),
    setItem: (key: string, value: string) => settings.set(key, value),
  })
  expect(landingPage()).toBe('home')
  rememberLanding('studio')
  rememberLanding('runs')
  expect(landingPage()).toBe('studio')
  rememberLanding('home')
  expect(landingPage()).toBe('home')
})
const props = {
  running: false,
  busy: false,
  waiting: '',
  act: vi.fn(),
  openRun: vi.fn(),
  recent: [],
  tasks: [],
  templates: [],
  runs: [],
}
it('offers a project picker when no project is authorized', () => {
  const markup = renderToStaticMarkup(<WorkbenchHome root="" {...props} />)
  expect(markup).toContain('>SpecRune</h1>')
  expect(markup).toContain('打开工作区')
  expect(markup).toContain('新建工作流')
  expect(markup).toContain('多端接力')
  expect(markup).not.toContain('切换项目')
})
it.each([
  ['/Users/name/Downloads/codes/repo/', 'repo'],
  ['C:\\Users\\name\\work\\desktop', 'desktop'],
  ['/home/name/projects/studio', 'studio'],
  ['/codes/Workflow Lite', 'Workflow Lite'],
])('uses the project folder as the heading for %s', (root, name) => {
  const html = renderToStaticMarkup(<WorkbenchHome root={root} {...props} />)
  expect(html).toContain('>' + name + '</h1>')
  expect(html).toContain('切换项目')
})
it('shows only the resting pose until the pointer enters the mascot', () => {
  const html = renderToStaticMarkup(<WorkbenchHome root="" {...props} />)
  expect(html).toContain('data-testid="workbench-mascot" aria-hidden="true"')
  const header = html.slice(html.indexOf('<header'), html.indexOf('</header>'))
  const poses = Array.from(header.matchAll(/data-visible="(\w+)"/g), ([, visible]) => visible)
  expect(poses).toEqual(['true', ...Array(7).fill('false')])
})
it('keeps the original three shortcut cards in order with their descriptions', () => {
  const html = renderToStaticMarkup(<WorkbenchHome root="/tmp/project" {...props} />)
  const shortcuts = html.slice(html.indexOf('<nav'), html.indexOf('</nav>'))
  expect([...shortcuts.matchAll(/data-kind="([^"]+)"/g)].map((m) => m[1])).toEqual([
    'studio',
    'relay',
    'tasks',
  ])
  expect(shortcuts).not.toContain('linearGradient')
  const cards = Array.from(shortcuts.matchAll(/<button\b[^>]*>(.*?)<\/button>/gs), ([, card]) =>
    card
      .replace(/<[^>]+>/g, ' ')
      .replace(/\s+/g, ' ')
      .trim(),
  )
  expect(cards).toEqual([
    '工作流画布 编辑步骤与连线',
    '多端接力 编排 DSH 与 Codex',
    'SpecRune 任务 跟随项目进度',
  ])
})
it('merges workflow and task activity by update time, omitting archived tasks', () => {
  const active: TaskRow = {
    title: '复核变更',
    id: 'a',
    archived: false,
    active: true,
    generation: '1',
    ref: 'tasks/a',
    updated: 42,
    status: 'in_progress',
  }
  const markup = renderToStaticMarkup(
    <WorkbenchHome
      {...props}
      root="/tmp/sample"
      tasks={[active, { ...active, id: 'b', archived: true, title: '历史归档' }]}
      templates={[{ name: '发布流程', nodeCount: 8, updatedAt: 30 }]}
      running
      waiting="等待审批"
    />,
  )
  expect(markup).toContain('等待审批')
  expect(markup).toContain('发布流程')
  expect(markup).toContain('复核变更')
  expect(markup.indexOf('复核变更')).toBeLessThan(markup.indexOf('发布流程'))
  expect(markup).not.toContain('历史归档')
})

const task: TaskRow = {
  id: 'plan',
  ref: 'tasks/plan',
  generation: 'current',
  title: '联调当前任务',
  status: 'in_progress',
  archived: false,
  updated: 200,
  active: true,
}
const managed = {
  id: 'abc',
  state: 'running',
  task: task.id,
  generation: task.generation,
  output: '',
  managed: true,
  phase: '审查',
  round: 2,
  index: 1,
  steps: [
    { host: 'dsh' as const, name: '首次实现', status: 'finished' },
    { host: 'codex' as const, name: '独立复核', status: 'running' },
  ],
}
it('shows the running host, phase and a direct graph link for the matching task instance', () => {
  const html = renderToStaticMarkup(
    <WorkbenchHome {...props} root="/tmp/project" running run={managed} tasks={[task]} />,
  )
  const panel = html.slice(html.indexOf('<aside'))
  expect(html).toContain('查看托管进度')
  expect(panel).toContain('托管中')
  expect(panel).toContain('联调当前任务')
  expect(panel).toContain('Codex · 第 2 轮 · 审查')
  expect(panel).toContain('查看流程图')
  expect(panel).not.toContain('首次实现')
})
it('keeps a recreated task separate from the running instance', () => {
  const html = renderToStaticMarkup(
    <WorkbenchHome
      {...props}
      root="/tmp/project"
      running
      run={{ ...managed, generation: 'old', pauseRequested: true }}
      tasks={[task]}
      active={task}
    />,
  )
  const panel = html.slice(html.indexOf('<aside'))
  expect(panel).toContain('本轮结束后暂停')
  expect(panel).toContain('独立复核')
  expect(panel).not.toContain('联调当前任务')
  expect(panel).not.toContain('查看流程图')
})
it('keeps the session picker and automatic follow visible alongside recent projects', () => {
  const html = renderToStaticMarkup(
    <WorkbenchHome
      {...props}
      root="/tmp/project"
      tasks={[task]}
      active={task}
      recent={['/tmp/project', '/tmp/spec']}
    />,
  )
  expect(html).toContain('会话托管')
  expect(html).toContain('自动跟随')
  expect(html).toContain('继续会话')
  expect(html).toContain('最近项目')
})
