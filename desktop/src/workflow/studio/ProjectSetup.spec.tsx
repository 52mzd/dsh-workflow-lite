import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi, beforeEach } from 'vitest'
import { invoke } from '../../shell'
import { ProjectSetup } from './ProjectSetup'
import { createProject, inspectProject, projectRequest } from './ProjectSetupModel'

vi.mock('../../shell', () => ({ invoke: vi.fn() }))
const call = vi.mocked(invoke)
const active = '/home/active'
const dir = '/home/A & B'
beforeEach(() => {
  call.mockReset()
})

it('offers all sources without implicit writes or folder access', () => {
  const props = { active, close: vi.fn(), done: vi.fn() }
  const html = renderToStaticMarkup(<ProjectSetup {...props} />)
  for (const label of ['添加项目', '本地项目', '新建项目', '克隆仓库', '选择文件夹'])
    expect(html).toContain(label)
  const existing = renderToStaticMarkup(<ProjectSetup {...props} path={dir} />)
  expect(existing).toContain('A &amp; B')
  expect(existing).not.toContain('克隆仓库')
  expect(call).not.toHaveBeenCalled()
})

it('inspects and registers the chosen project without installing hosts', async () => {
  const info = {
    dir,
    isGit: true,
    hasSpecrune: true,
    hasTrellis: false,
    platforms: { codex: true },
  }
  call.mockResolvedValueOnce(info).mockResolvedValueOnce({ ok: true, dir })
  await expect(inspectProject(active, dir)).resolves.toEqual(info)
  await projectRequest(active, 'register', { dir })
  expect(call.mock.calls).toEqual([
    [
      'panel_request',
      { active, method: 'GET', path: '/specrune/project/inspect?dir=%2Fhome%2FA+%26+B' },
    ],
    [
      'panel_request',
      { active, method: 'POST', path: '/specrune/project/register?dir=%2Fhome%2FA+%26+B' },
    ],
  ])
})

it('only uses the actual Git destination, with optional origin on create', async () => {
  const url = 'git@example.org:demo/repo.git'
  call
    .mockResolvedValueOnce({ ok: true, dir })
    .mockResolvedValueOnce({ ok: true, dir })
    .mockResolvedValueOnce({ ok: true })
  await expect(createProject(active, 'clone', '/home', '', url)).resolves.toEqual(dir)
  await expect(createProject(active, 'create', '/home', ' A & B ', url)).resolves.toEqual(dir)
  await expect(createProject(active, 'create', '/home', 'demo', '')).rejects.toThrow('项目位置')
  expect(call.mock.calls.map(([, arg]) => arg && 'path' in arg && arg.path)).toEqual([
    '/specrune/project/clone?parent=%2Fhome&url=git%40example.org%3Ademo%2Frepo.git',
    '/specrune/project/create?parent=%2Fhome&name=A+%26+B&origin=git%40example.org%3Ademo%2Frepo.git',
    '/specrune/project/create?parent=%2Fhome&name=demo',
  ])
})
it('catches partial Git and Trellis failures and preserves skipped CLI initialization', async () => {
  call
    .mockResolvedValueOnce({ exitCode: 1, err: 'missing identity' })
    .mockResolvedValueOnce({ exitCode: 0, out: 'plan' })
    .mockResolvedValueOnce({ exitCode: 2, err: 'invalid project' })
    .mockResolvedValueOnce({ ok: true, exitCode: 1, skipped: ['workflow.md'] })
  await expect(projectRequest(active, 'gitinit', { dir })).rejects.toThrow('missing identity')
  await expect(projectRequest(active, 'import', { dir, step: 'preview' })).resolves.toMatchObject({
    out: 'plan',
  })
  await expect(projectRequest(active, 'import', { dir, step: 'commit' })).rejects.toThrow(
    'invalid project',
  )
  await expect(projectRequest(active, 'init', { dir, developer: 'tester' })).resolves.toMatchObject(
    { ok: true },
  )
  expect(call).toHaveBeenCalledTimes(4)
})
