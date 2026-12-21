import { afterEach, expect, it, vi } from 'vitest'
import { invoke } from '../../shell'
import { projectTools } from './ProjectToolsModel'

vi.mock('../../shell', () => ({ invoke: vi.fn() }))
const call = vi.mocked(invoke)
const api = projectTools('/active', '/other dir')
afterEach(() => {
  vi.resetAllMocks()
  vi.useRealTimers()
})

it('scopes the selected worktrees to the authorized project, independent of the open workspace', async () => {
  call
    .mockResolvedValueOnce({ worktrees: [{ path: '/other dir', branch: 'main' }], bases: {} })
    .mockResolvedValueOnce({ refs: ['main', 'test/one'] })
    .mockResolvedValue({})
  const rows = await api.branches()
  expect(rows.refs).toEqual(['main', 'test/one'])
  expect(rows.worktrees[0].path).toBe('/other dir')
  await api.mutate('worktrees', { branch: 'test/run', base: 'main' })
  await api.mutate('worktrees/checkout', { branch: 'test/one' })
  await api.mutate('worktrees/base', { branch: 'test/run', base: '' })
  await api.mutate('worktrees/merge', { path: '/tree 2' })
  await api.mutate('worktrees/delete', { path: '/tree 2' })
  await api.register('/tree 1')
  const paths = [
    '/specrune/worktrees?repo=%2Fother+dir',
    '/specrune/refs?repo=%2Fother+dir',
    '/specrune/worktrees?repo=%2Fother+dir&branch=test%2Frun&base=main',
    '/specrune/worktrees/checkout?repo=%2Fother+dir&branch=test%2Fone',
    '/specrune/worktrees/base?repo=%2Fother+dir&branch=test%2Frun&base=',
    '/specrune/worktrees/merge?repo=%2Fother+dir&path=%2Ftree+2',
    '/specrune/worktrees/delete?repo=%2Fother+dir&path=%2Ftree+2',
    '/specrune/project/register?dir=%2Ftree+1',
  ]
  expect(call.mock.calls).toEqual(
    paths.map((path, index) => [
      'panel_request',
      { active: '/active', method: index < 2 ? 'GET' : 'POST', path },
    ]),
  )
})

it('previews before writing and follows the byte cursor through non-ASCII progress logs', async () => {
  vi.useFakeTimers()
  call
    .mockResolvedValueOnce({ status: 'downgrade', detail: '降级' })
    .mockResolvedValueOnce({ runId: 'a-1' })
    .mockResolvedValueOnce({ offset: 6, text: '开始', done: false, exitCode: null })
    .mockResolvedValueOnce({ offset: 12, text: '成功', done: true, exitCode: 0 })
  expect((await api.check()).status).toBe('downgrade')
  expect(call).toHaveBeenCalledTimes(1)
  let output = ''
  const job = api.update(new AbortController().signal, (part) => {
    output += part
  })
  await vi.runAllTimersAsync()
  await job
  expect(output).toBe('开始成功')
  expect(call).toHaveBeenLastCalledWith('panel_request', {
    active: '/active',
    method: 'GET',
    path: '/specrune/project/update-status?runId=a-1&offset=6',
  })
})

it('keeps upstream failures visible and does not poll after closing', async () => {
  call
    .mockResolvedValueOnce({ error: '冲突，已回退' })
    .mockResolvedValueOnce({ runId: 'a' })
    .mockResolvedValueOnce({ done: true, exitCode: 2 })
    .mockResolvedValueOnce({ runId: 'b' })
  await expect(api.mutate('worktrees/merge', { path: '/repo/tree' })).rejects.toThrow('冲突')
  await expect(api.update(new AbortController().signal, vi.fn())).rejects.toThrow('退出码 2')
  const controller = new AbortController()
  const job = api.update(controller.signal, vi.fn())
  controller.abort()
  await expect(job).rejects.toThrow()
  expect(call).toHaveBeenCalledTimes(4)
})
