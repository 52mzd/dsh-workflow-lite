import { invoke } from '@tauri-apps/api/core'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { rpcTarget } from '../../../src/shared/wire'
import type { Run } from '../model'
import { studioHost, type StudioProps } from './StudioHost'

vi.mock('@tauri-apps/api/core', () => ({ invoke: vi.fn() }))
const send = vi.mocked(invoke)
const root = '/work/项目'

function setup(runs: StudioProps['runs'] = []) {
  const props: StudioProps = {
    root,
    active: true,
    host: 'dsh',
    runs,
    launch: vi.fn(async () => {}),
    notify: vi.fn(),
    openRun: vi.fn(),
  }
  return { ...studioHost(props), props }
}

function run(id: string, updated: number, cwd = root): Run {
  return {
    id,
    updated,
    started: 0,
    status: 'finished',
    error: null,
    index: 1,
    question: null,
    plan: {
      name: '复查',
      root: cwd,
      task: 'design',
      auto: false,
      stages: [
        { host: 'dsh', title: '设计', prompt: '', role: 'research' },
        { host: 'codex', title: '验证', prompt: '', role: 'check' },
      ],
    },
    outputs: ['first-stage', 'thread'].map((session) => ({
      session,
      text: '',
      activities: [],
      ended: true,
    })),
  }
}

const ok = (value: object) => ({ ok: true, value })
const started = ok({ instance: { id: 'instance-1' }, prompt: '执行计划' })

afterEach(() => {
  vi.resetAllMocks()
  vi.unstubAllGlobals()
})

describe('Desktop host for the original editor', () => {
  it('keeps the observed graph read-only until a managed task is selected', async () => {
    const { rpc, props, update } = setup()
    update({ ...props, followSource: null })
    for (const action of ['pause', 'resume'] as const)
      await expect(rpc.call('follow/control', { action, workflow: '外部任务' })).rejects.toThrow(
        '仅供查看',
      )
    update({ ...props, followSource: 'current' })
    await expect(
      rpc.call('follow/control', { action: 'pause', workflow: '外部任务', sourceKey: 'previous' }),
    ).rejects.toThrow('仅供查看')
    expect(send).not.toHaveBeenCalled()
    send.mockResolvedValueOnce(ok({ action: 'pause', message: '已暂停' }))
    await rpc.call('follow/control', {
      action: 'pause',
      workflow: '受管任务',
      sourceKey: 'current',
    })
    expect(send).toHaveBeenCalledOnce()
  })

  it('never forwards a relay-only session or silently redirects its saved client choice', async () => {
    const mixed: StudioProps['runs'][number] = run('mixed', 2)
    mixed.plan.stages[0].host = 'pi'
    mixed.plan.stages[1].host = 'opencode'
    const old = run('original', 1)
    old.outputs[0].session = null
    const { sessions, rpc, props, update } = setup([mixed, old])
    expect(sessions.rows().map((row) => row.id)).toEqual(['thread'])
    expect(sessions.open('thread')).toBe(true)
    expect(props.openRun).toHaveBeenCalledWith('original', 1)
    expect(sessions.open('first-stage')).toBe(false)
    await expect(
      rpc.call('run/start', { session: 'first-stage', workflow: '验证', cwd: root }),
    ).rejects.toThrow('会话已失效')
    for (const host of ['opencode', 'pi']) {
      const session = await sessions.create(undefined, root)
      await expect(
        rpc.call('host/prepareSession', { session, model: { provider: host, model: host } }),
      ).rejects.toThrow('多端接力')
      await expect(sessions.deliver(session, '不应提交')).rejects.toThrow()
      update({ ...props, host: host as never })
      await expect(sessions.create(undefined, root)).rejects.toThrow('多端接力')
      update(props)
    }
    expect(send).not.toHaveBeenCalled()
    expect(props.launch).not.toHaveBeenCalled()
  })
  it('uses the same task for artifact previews, plans, the instance and its client', async () => {
    const { sessions, rpc, props, update } = setup()
    const linked = { ...props, linkedTask: 'alpha' }
    update(linked)
    send
      .mockResolvedValueOnce(ok({ latest: [] }))
      .mockResolvedValueOnce(ok({}))
      .mockResolvedValueOnce(started)
    await rpc.call('run/latest', { workflow: '设计', targets: [] })
    await rpc.call('plan/build', { name: '设计' })
    const session = await sessions.create(undefined, root)
    const result = await rpc.call('run/start', { workflow: '设计', session, cwd: root })
    for (const [, envelope] of send.mock.calls) {
      expect(envelope).toMatchObject({ request: { args: { linkedTask: 'alpha' } } })
    }
    update({ ...props, linkedTask: 'beta' })
    await expect(sessions.deliver(session, result.prompt)).rejects.toThrow(/关联任务/)
    expect(props.launch).not.toHaveBeenCalled()
  })

  it('rejects an incompatible task before creating an instance on a resumed thread', async () => {
    const { rpc, props, update } = setup([run('first', 1)])
    update({ ...props, linkedTask: 'other-task' })
    send.mockResolvedValueOnce(started)
    await expect(
      rpc.call('run/start', { workflow: '设计', session: 'thread', cwd: root }),
    ).rejects.toThrow(/关联任务/)
    expect(send).not.toHaveBeenCalled()
  })

  it('hands off binary and UTF-8 downloads without starting a browser navigation', async () => {
    const { download, props } = setup()
    send
      .mockResolvedValueOnce('我的图.zip')
      .mockResolvedValueOnce(null)
      .mockRejectedValueOnce('磁盘已满')
    expect(await download(new Blob([Uint8Array.of(0, 255, 1)]), '图.zip')).toBe('我的图.zip')
    expect(send).toHaveBeenCalledWith('workflow_save', { name: '图.zip', data: 'AP8B' })
    expect(props.notify).not.toHaveBeenCalled()
    expect(await download(new Blob(['内容']), '图.plan.md')).toBeNull()
    expect(send).toHaveBeenLastCalledWith('workflow_save', { name: '图.plan.md', data: '5YaF5a65' })
    expect(props.notify).not.toHaveBeenCalled()
    await expect(download(new Blob(['内容']), '图.plan.md')).rejects.toThrow('保存失败，磁盘已满')
  })

  it('routes the original RPC envelope, prepares a new session and hands off the returned prompt once', async () => {
    const { sessions, rpc, props } = setup()
    const session = await sessions.create(undefined, root)
    send.mockResolvedValueOnce(ok({ fallbacks: [] })).mockResolvedValueOnce(started)
    await rpc.call('host/prepareSession', { session, model: { provider: 'codex', model: 'codex' } })
    const args = { session, cwd: root, workflow: '验证' }
    const result = await rpc.call('run/start', args)
    expect(send).toHaveBeenLastCalledWith('workflow_request', {
      root,
      request: { method: 'rpc', target: rpcTarget('run/start'), args },
    })
    expect(props.launch).not.toHaveBeenCalled()
    await sessions.deliver(session, result.prompt)
    expect(props.launch).toHaveBeenCalledWith({
      root,
      session,
      host: 'codex',
      workflow: '验证',
      instance: 'instance-1',
      prompt: '执行计划',
      resume: null,
    })
    expect(sessions.open(session)).toBe(true)
    expect(props.openRun).not.toHaveBeenCalled()
    await expect(sessions.deliver(session, result.prompt)).rejects.toThrow()
  })

  it('only offers resumable sessions in this workspace and preserves the local run and task', async () => {
    const { sessions, rpc, props, update } = setup([run('one', 1), run('other', 3, '/other')])
    const changed = vi.fn()
    const unsubscribe = sessions.subscribe(changed)
    expect(sessions.rows().map((row) => row.id)).toEqual(['thread', 'first-stage'])
    update({ ...props, runs: [run('one', 1), run('two', 2)] })
    update({ ...props, runs: [run('two', 2)] })
    expect(changed).toHaveBeenCalledTimes(1)
    expect(sessions.open('thread')).toBe(true)
    expect(props.openRun).toHaveBeenCalledWith('two', 1)
    send.mockResolvedValueOnce(started)
    const result = await rpc.call('run/start', { session: 'thread', workflow: '验证', cwd: root })
    await sessions.deliver('thread', result.prompt)
    expect(props.launch).toHaveBeenCalledWith(
      expect.objectContaining({
        session: 'thread',
        host: 'codex',
        task: 'design',
        resume: 'two',
        resumeStage: 1,
      }),
    )
    send.mockResolvedValueOnce(started)
    await rpc.call('run/start', { session: 'first-stage', workflow: '验证', cwd: root })
    await sessions.deliver('first-stage', result.prompt)
    expect(props.launch).toHaveBeenLastCalledWith(
      expect.objectContaining({
        session: 'first-stage',
        host: 'dsh',
        resume: 'two',
        resumeStage: 0,
      }),
    )
    unsubscribe()
    update({ ...props, runs: [] })
    expect(changed).toHaveBeenCalledTimes(1)
  })

  it('preserves upstream conflict details and propagates launch failures for rollback', async () => {
    const { sessions, rpc, props } = setup()
    const session = await sessions.create(undefined, root)
    send.mockResolvedValueOnce({
      ok: false,
      error: { code: 'conflict', message: '已更改', details: { ids: ['x'] } },
    })
    await expect(rpc.call('graph/load', { name: '图' })).rejects.toMatchObject({
      code: 'conflict',
      details: new Map([['ids', ['x']]]),
    })
    vi.mocked(props.launch).mockRejectedValueOnce(Error('启动失败'))
    send.mockResolvedValueOnce(started)
    const { prompt } = await rpc.call('run/start', { session, workflow: '图' })
    await expect(sessions.deliver(session, prompt)).rejects.toThrow('启动失败')
  })

  it('supports fixing a graph without creating an instance and rejects invalid workspace changes', async () => {
    const { sessions, props } = setup()
    await expect(sessions.create(undefined, '/other')).rejects.toThrow()
    const session = await sessions.create(undefined, root)
    await sessions.deliver(session, '修复')
    expect(props.launch).toHaveBeenCalledWith({
      host: 'dsh',
      root,
      session,
      prompt: '修复',
      resume: null,
    })
    expect(send).not.toHaveBeenCalled()
  })

  it('leaves plugin workspace preferences untouched and scopes desktop file actions to open and reveal', async () => {
    const stored = new Map()
    vi.stubGlobal('window', {
      localStorage: {
        getItem: (key: string) => stored.get(key),
        setItem: (key: string, value: string) => stored.set(key, value),
      },
    })
    const { rpc, props, desktop } = setup()
    send
      .mockResolvedValueOnce(ok({ name: '图' }))
      .mockResolvedValueOnce(true)
      .mockRejectedValueOnce('已移除文件')
    await rpc.call('graph/load', { name: '图' })
    expect(stored.has('workflow-lite.runWorkspace')).toBe(false)
    expect(await desktop.open('a', {})).toBe(true)
    expect(send).toHaveBeenLastCalledWith('workflow_file', { path: 'a', action: 'open' })
    expect(await desktop.open('b', { reveal: true })).toBe(false)
    expect(send).toHaveBeenLastCalledWith('workflow_file', { path: 'b', action: 'reveal' })
    expect(props.notify).toHaveBeenCalledWith('已移除文件')
  })
})
