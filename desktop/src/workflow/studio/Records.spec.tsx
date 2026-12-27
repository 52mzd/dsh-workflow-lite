import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { recordClients, RecordReader, Records } from './Records'
import { canvasSessions } from './execution'
import { ClientGroup, Clients } from './Clients'

vi.mock('../../shell', () => ({ invoke: vi.fn() }))
const actions = { openInstance: vi.fn(), notify: vi.fn() }
const entry = {
  id: 'history-1',
  name: '审查',
  host: 'codex' as const,
  status: 'running',
  instance: 'plan-id',
  started: 1704002500000,
  updated: 1704002540000,
}
const run = { id: entry.id, state: 'running', output: '<script>客户端输出</script>' }

it('exposes the stop control only for the active record and displays plain output', () => {
  const render = (current: typeof run) =>
    renderToStaticMarkup(<RecordReader root="/project" run={current} entry={entry} {...actions} />)
  const live = render(run)
  expect(live).toContain('停止执行')
  expect(live).toContain('查看实例')
  expect(live).toContain('&lt;script&gt;')
  const previous = render({ ...run, id: 'history-2' })
  expect(previous).not.toContain('停止执行')
  expect(previous).not.toContain('&lt;script&gt;')
  expect(previous).toContain('查看实例')
  const stopped = render({ ...run, state: 'stopped' })
  expect(stopped).not.toContain('停止执行')
  expect(stopped).toContain('已停止')
})

it('shows historical failures without offering an instance when the workflow had none', () => {
  const failed = { ...entry, instance: undefined, status: 'failed', error: '本机程序不可用' }
  const html = renderToStaticMarkup(<RecordReader root="/project" entry={failed} {...actions} />)
  expect(html).toContain('执行失败')
  expect(html).toContain(failed.error)
  expect(html).not.toContain('停止执行')
  expect(html).not.toContain('查看实例')
  const unset = renderToStaticMarkup(<Records root="" {...actions} />)
  expect(unset).toContain('请先打开工作区')
})

const relay = {
  ...run,
  index: 1,
  steps: [
    {
      host: 'dsh' as const,
      name: '需求分析',
      status: 'finished',
      session: 'one',
      output: 'first reply',
    },
    {
      host: 'codex' as const,
      name: '实现',
      status: 'running',
      session: 'two',
      output: 'next reply',
    },
    { host: 'dsh' as const, name: '验收', status: 'pending' },
  ],
}

it('follows the current approval step when opening a run without a session link', () => {
  const html = renderToStaticMarkup(
    <RecordReader
      root="/project"
      entry={entry}
      run={{
        ...relay,
        state: 'waiting',
        question: { id: 'q', kind: 'approval', message: '写入文件' },
      }}
      requested={{ report: entry.id }}
      {...actions}
    />,
  )
  expect(html).toContain('第 2 / 3 步')
  expect(html).toContain('next reply')
  expect(html).not.toContain('first reply')
  expect(html).toContain('Codex 请求审批')
  expect(html).not.toContain('返回请求所在步骤')
})

it('opens the requested step with its transcript instead of the last step', () => {
  const html = renderToStaticMarkup(
    <RecordReader
      root="/project"
      entry={entry}
      run={{ ...relay, state: 'finished' }}
      requested={{ report: entry.id, stage: 0 }}
      resume={vi.fn()}
      {...actions}
    />,
  )
  expect(html).toContain('第 1 / 3 步')
  expect(html).toContain('first reply')
  expect(html).not.toContain('next reply')
  expect(html).toContain('自动换行')
  expect(html).toContain('继续会话')
  expect(html).toContain('复制会话 ID')
  expect(html).toContain('>one</code>')
  expect(html).not.toContain('>two</code>')
  expect(html).toMatch(/<button[^>]*disabled=""[^>]*title="验收"/)
})

it('describes completed relays by all clients and preserves old single-client reports', () => {
  expect(recordClients({ ...entry, hosts: ['dsh', 'codex'] })).toBe('DSH · Codex')
  expect(recordClients({ ...entry, hosts: ['opencode', 'dsh', 'pi', 'codex'] })).toBe(
    'OpenCode · DSH · Pi · Codex',
  )
  expect(recordClients(entry)).toBe('Codex')
})

it('keeps unrecognized historical output visible without offering a new turn', () => {
  const html = renderToStaticMarkup(
    <RecordReader
      root="/project"
      entry={entry}
      run={{
        ...relay,
        state: 'finished',
        index: 0,
        steps: [{ ...relay.steps[0], host: 'unsupported' as never }],
      }}
      resume={vi.fn()}
      {...actions}
    />,
  )
  expect(html).toContain('未知客户端')
  expect(html).toContain('first reply')
  expect(html).not.toContain('继续会话')
})

it('identifies the Pi approval even while reading an earlier OpenCode stage', () => {
  const html = renderToStaticMarkup(
    <RecordReader
      root="/project"
      entry={entry}
      run={{
        ...relay,
        state: 'waiting',
        steps: [
          { ...relay.steps[0], host: 'opencode' },
          { ...relay.steps[1], host: 'pi' },
        ],
        question: { id: 'q', kind: 'approval', message: '写入文件' },
      }}
      requested={{ report: entry.id, stage: 0 }}
      {...actions}
    />,
  )
  expect(html).toContain('data-host="opencode"')
  expect(html).toContain('first reply')
  expect(html).toContain('Pi 请求审批')
  expect(html).toContain('返回请求所在步骤')
  expect(html).not.toContain('Codex 请求审批')
})

it('keeps output visible when a step is no longer resumable or was replaced in the index', () => {
  const workspace = '/project'
  const task = {
    id: 'task-id',
    generation: 'before',
    title: '版本校验',
    updated: 0,
    archived: false,
    status: 'in_progress',
    active: true,
    ref: '.specrune/tasks/task-id',
  }
  const finished = { ...relay, state: 'finished', task: task.id, generation: task.generation }
  const summary = { ...entry, ...finished, workspace, status: 'finished' as const }
  const runs = canvasSessions(workspace, [summary], [task])
  const render = (props: Partial<Parameters<typeof RecordReader>[0]>) =>
    renderToStaticMarkup(
      <RecordReader
        root={workspace}
        entry={entry}
        run={finished}
        runs={runs}
        tasks={[task]}
        requested={{ report: entry.id, stage: 0 }}
        resume={vi.fn()}
        {...actions}
        {...props}
      />,
    )
  const available = render({})
  expect(render({ run: { ...finished, state: 'running' }, openTask: vi.fn() })).toContain(
    '查看任务流',
  )
  expect(render({ tasks: [{ ...task, generation: 'other' }], openTask: vi.fn() })).not.toContain(
    '查看任务流',
  )
  expect(available).toContain('版本校验 · task-id')
  expect(available).toContain('继续会话')
  for (const html of [
    render({ runs: [] }),
    render({ loading: true }),
    render({ tasks: [{ ...task, archived: true }] }),
    render({ tasks: [{ ...task, generation: 'replacement', title: '新任务' }] }),
    render({
      runs: canvasSessions(
        workspace,
        [{ ...summary, steps: [{ ...relay.steps[0], session: undefined }, relay.steps[1]] }],
        [task],
      ),
    }),
  ]) {
    expect(html).not.toContain('继续会话')
    expect(html).not.toContain('新任务')
    expect(html).toContain('first reply')
  }
  const stale = render({
    run: {
      ...finished,
      steps: [{ ...relay.steps[0], unavailable: '原任务绑定已失效' }, relay.steps[1]],
    },
  })
  expect(stale).toContain('原任务绑定已失效')
  expect(stale).not.toContain('继续会话')
})

it('keeps approval tied to its source even when reading a previous step', () => {
  const html = renderToStaticMarkup(
    <RecordReader
      root="/project"
      entry={entry}
      run={{
        ...relay,
        state: 'waiting',
        question: { id: 'q', kind: 'approval', message: '写入文件' },
      }}
      requested={{ report: entry.id, stage: 0 }}
      resume={vi.fn()}
      {...actions}
    />,
  )
  expect(html).toContain('等待审批')
  expect(html).toContain('返回请求所在步骤')
  expect(html).toContain('第 2 步 · 实现')
  expect(html).toContain('Codex 请求审批')
  expect(html).not.toContain('继续会话')
  expect(html).toContain('first reply')
  expect(html.indexOf('first reply')).toBeLessThan(html.indexOf('允许一次'))
})

it('supports DSH provider and model overrides and restores detection only for custom paths', () => {
  const client = {
    host: 'codex' as const,
    available: true,
    custom: true,
    model: 'example/model',
    path: '/bin/codex',
  }
  const codex = renderToStaticMarkup(
    <ClientGroup client={client} disabled={false} update={vi.fn()} />,
  )
  expect(codex).toContain('恢复自动检测 Codex')
  expect(codex).toContain('value="example/model"')
  const dsh = renderToStaticMarkup(
    <ClientGroup
      client={{
        ...client,
        host: 'dsh',
        provider: 'example-provider',
        custom: false,
        path: '/bin/dsh',
      }}
      disabled={false}
      update={vi.fn()}
    />,
  )
  expect(dsh).toContain('aria-label="DSH 提供方"')
  expect(dsh).toContain('value="example-provider"')
  expect(dsh).toContain('aria-label="DSH 模型"')
  expect(dsh).toContain('value="example/model"')
  expect(dsh).toContain('恢复默认')
  expect(dsh).not.toContain('恢复自动检测')
  expect(codex).not.toContain('提供方')
})

it('disables changes during execution and keeps unavailable paths visible', () => {
  const client = {
    host: 'codex' as const,
    available: false,
    custom: true,
    model: '',
    path: '/missing/codex',
    error: '程序不存在',
  }
  const group = renderToStaticMarkup(<ClientGroup client={client} disabled update={vi.fn()} />)
  expect(group).toContain(client.path)
  expect(group).toContain(client.error)
  for (const tag of group.match(/<(?:button|input)\b[^>]*>/g) ?? [])
    expect(tag).toContain('disabled')
  const settings = renderToStaticMarkup(
    <Clients host="dsh" running changeHost={vi.fn()} notify={vi.fn()} />,
  )
  expect(settings).toContain('本次执行结束后可更改设置。')
  expect(settings).toMatch(/aria-pressed="true">DSH/)
})
