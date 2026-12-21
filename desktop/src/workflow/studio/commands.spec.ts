import { describe, expect, it } from 'vitest'
import { pageNames, type Page } from './model'
import { studioTools } from './commands'

describe('经典和星环工具栏共享命令', () => {
  const base = {
    root: '/example',
    page: 'projects' as Page,
    running: false,
    waiting: '',
    title: '',
    subtitle: '',
    auto: false,
    full: false,
    definition: false,
    linked: false,
    selected: '',
    back: false,
  }
  const actions = (patch: Partial<typeof base>) =>
    studioTools({ ...base, ...patch }).map((t) => t.action)
  it('同一份项目和画布操作，可回到编辑或进度', () => {
    expect(actions({})).toEqual(['choose', 'add-project'])
    expect(actions({ page: 'studio' })).toEqual(['tasks', 'host', 'new'])
    expect(actions({ page: 'studio', linked: true })).toEqual(['unlink', 'host', 'new'])
    expect(actions({ page: 'studio', back: true, definition: true })).toEqual([
      'edit',
      'definition',
    ])
    expect(actions({ page: 'studio', back: true, definition: true, full: true })).toEqual([
      'edit',
      'progress',
    ])
    expect(actions({ page: 'settings' })).toEqual(['hosting'])
    expect(actions({ page: 'tasks', root: '' })).toEqual([])
    expect(actions({ page: 'tasks' })).toEqual(['guide'])
  })
  it('所有入口在等待审批时提供运行记录，记录页自身除外', () => {
    for (const page of Object.keys(pageNames) as Page[]) {
      const tools = studioTools({ ...base, page, waiting: '待审批', running: true })
      if (page === 'runs') expect(tools).toEqual([])
      else expect(tools[0]).toEqual({ action: 'runs', label: '待审批', tone: 'primary' })
    }
  })
})
