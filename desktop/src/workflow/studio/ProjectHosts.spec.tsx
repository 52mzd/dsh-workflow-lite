import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, expect, it, vi } from 'vitest'
import type { HostStatus } from '../../panel/bridge'
import { invoke } from '../../shell'
import { hostRows, inspectHosts, previewChange, type Change } from './ProjectHostModel'
import { ChangeSummary, ProjectHosts } from './ProjectHosts'

vi.mock('../../shell', () => ({ invoke: vi.fn(), isNative: () => true }))
const active = '/work/open'
const root = '/work/Atlas & Co'
const native = vi.mocked(invoke)
const hosts: HostStatus[] = [
  { host: 'codex', scope: 'project', dir: root, installed: true, manageable: true },
  { host: 'codex', scope: 'global', dir: '', installed: false, manageable: true },
  { host: 'pi', scope: 'global', dir: '', installed: false, manageable: true },
  { host: 'opencode', scope: 'global', dir: '', installed: true, manageable: true },
  { host: 'claude', scope: 'global', dir: '', installed: false, manageable: true },
  { host: 'pi', scope: 'project', dir: root, installed: true, manageable: true },
  { host: 'opencode', scope: 'project', dir: root, installed: false, manageable: true },
  { host: 'claude', scope: 'project', dir: root, installed: false, manageable: true },
]

beforeEach(() => native.mockReset())

it('uses one platform list in both scopes and keeps global Skills available without a project', () => {
  const props = { root, active, close: vi.fn(), changed: vi.fn() }
  const scoped = renderToStaticMarkup(<ProjectHosts {...props} />)
  expect(scoped).toContain('aria-label="宿主安装"')
  expect(scoped).toContain('Atlas &amp; Co')
  expect(scoped).toContain('Codex')
  expect(scoped).toContain('DSH 配置')
  expect(scoped).not.toContain('更新 Skills')
  const global = renderToStaticMarkup(<ProjectHosts {...props} root="" />)
  expect(global).toContain('aria-label="安装 Codex"')
  expect(global).toContain('更新 Skills')
  expect(global).not.toContain('<select')
  expect(global).not.toContain('前往项目')
  const order = ['codex', 'claude', 'opencode', 'pi']
  for (const html of [scoped, global]) {
    expect(html).toContain('自动安装全局 Skills')
    expect(html).not.toContain('安装宿主时的 Skills')
    expect(html).not.toContain('仅当前项目')
    expect(html).not.toContain('只装宿主')
    expect([...html.matchAll(/data-host="(\w+)"/g)].map((match) => match[1])).toEqual(order)
  }
  const rows = global.match(/<li\b[^>]*>.*?<\/li>/g) ?? []
  expect(rows).toHaveLength(4)
  for (const [i, name] of ['Codex', 'Claude Code', 'OpenCode', 'Pi'].entries()) {
    expect(rows[i]).toContain('aria-label="更新 ' + name + ' 全局 Skills"')
    expect(rows[i]).toContain('aria-label="安装 ' + name + '"')
  }
  expect(rows[0]).not.toContain('检查失败')
  expect(native).not.toHaveBeenCalled()
})

function posted(active: string, path: string) {
  return ['panel_request', { active, path, method: 'POST' }]
}

it('requires removing project Hooks before a global install or migration', async () => {
  native.mockResolvedValueOnce({ hosts }).mockResolvedValue({ ok: true })
  const rows = hostRows('global', root, await inspectHosts(active, root))
  expect(rows.map((row) => row.host)).toEqual(['codex', 'claude', 'opencode', 'pi'])
  expect(rows[0]).toMatchObject({
    host: 'codex',
    dir: '',
    installed: false,
    otherInstalled: true,
  })
  await expect(previewChange(active, { ...rows[0], kind: 'host' })).rejects.toThrow('重复触发')
  const legacy = { ...rows[0], installed: true, hookPlugin: 'legacy' as const }
  await expect(previewChange(active, { ...legacy, kind: 'host', update: true })).rejects.toThrow(
    '重复触发',
  )
  const [unknown] = hostRows(
    'global',
    root,
    hosts.filter((s) => !s.dir),
  )
  await expect(previewChange(active, { ...unknown, kind: 'host' })).rejects.toThrow('无法确认')
  expect(native).toHaveBeenCalledTimes(1)
  const cleanup = await previewChange(active, { ...legacy, kind: 'host' })
  expect(renderToStaticMarkup(<ChangeSummary change={cleanup.change} />)).toContain(
    '~/.codex/hooks.json',
  )
  expect(native.mock.calls.at(-1)).toEqual(
    posted(active, '/specrune/host?host=codex&verb=uninstall&skills=none&dry=1'),
  )
})

it.each([
  ['missing', '安装', false],
  ['legacy', '迁移', true],
  ['repair', '修复', true],
  ['ready', '更新', true],
] as const)(
  'previews the %s Codex plugin with global agents and skills',
  async (hookPlugin, label, installed) => {
    const [row] = hostRows('global', root, [
      { ...hosts[0], installed: false },
      { ...hosts[1], installed, hookPlugin, incomplete: hookPlugin !== 'ready' },
    ])
    native.mockResolvedValue({ ok: true })
    const plan = await previewChange(active, {
      ...row,
      kind: 'host',
      update: installed,
      force: true,
    })
    expect(plan.change).toMatchObject({ force: false })
    const summary = renderToStaticMarkup(<ChangeSummary change={plan.change} />)
    expect(summary).toContain(label + ' Codex 原生插件')
    expect(summary).toContain('SessionStart · UserPromptSubmit · SubagentStart')
    expect(summary).toContain('重复触发')
    expect(summary).toContain('信任插件的三个 Hooks')
    expect(summary).toContain('~/.codex/agents/')
    expect(summary).toContain('~/.agents/skills')
    expect(summary.includes('~/.codex/hooks.json')).toBe(hookPlugin === 'legacy')
    expect(summary).not.toContain('Atlas')
    await plan.apply()
    const path = '/specrune/host?host=codex&verb=install&skills=global'
    expect(native.mock.calls).toEqual([posted(active, path + '&dry=1'), posted(active, path)])
  },
)

it.each(['ready', 'repair'] as const)(
  'blocks a project copy while the %s plugin still exists without the global manifest',
  async (hookPlugin) => {
    const [local] = hostRows('project', root, [
      { ...hosts[0], installed: false },
      { ...hosts[1], hookPlugin },
    ])
    expect(local).toMatchObject({ otherInstalled: true, incomplete: true, hookPlugin })
    expect(local.installed).toBeUndefined()
    await expect(previewChange(active, { ...local, kind: 'host' })).rejects.toThrow()
    expect(native).not.toHaveBeenCalled()
  },
)

it('manages global Codex without a project and only forces deletion on request', async () => {
  native
    .mockResolvedValueOnce({
      hosts: [{ host: 'codex', scope: 'global', dir: '', installed: true, manageable: true }],
    })
    .mockResolvedValue({ ok: true })
  const [codex] = hostRows('global', '', await inspectHosts('', ''))
  expect(native).toHaveBeenCalledWith('panel_request', {
    active: '',
    path: '/specrune/hosts?codex=1',
    method: 'GET',
  })
  const plan = await previewChange('', { ...codex, kind: 'host', force: true })
  const summary = renderToStaticMarkup(<ChangeSummary change={plan.change} />)
  expect(summary).toContain('保留现有 Skills')
  expect(summary).not.toContain('重复触发')
  await plan.apply()
  const path = '/specrune/host?host=codex&verb=uninstall&skills=none&force=1'
  expect(native.mock.calls.slice(1)).toEqual([posted('', path + '&dry=1'), posted('', path)])
})

it('keeps cleanup available for an incomplete global host and blocks a project duplicate', () => {
  const snapshot = hosts.map((row) =>
    row.host !== 'codex' ? row : { ...row, installed: !row.dir, incomplete: !row.dir },
  )
  expect(hostRows('global', root, snapshot)[0]).toMatchObject({ installed: true, incomplete: true })
  const local = hostRows('project', root, snapshot)[0]
  expect(local).toMatchObject({ otherInstalled: true, incomplete: true })
  expect(local.installed).toBeUndefined()
})

it('allows removing duplicate project Codex Hooks, then prevents reinstallation over global Hooks', async () => {
  native
    .mockResolvedValueOnce({
      hosts: hosts.map((row) => (row.host === 'codex' ? { ...row, installed: true } : row)),
    })
    .mockResolvedValue({ ok: true })
  const snapshot = await inspectHosts(active, root)
  const [codex] = hostRows('project', root, snapshot)
  expect(codex).toMatchObject({ installed: true, otherInstalled: true })
  const plan = await previewChange(active, { ...codex, kind: 'host' })
  await plan.apply()
  const path =
    '/specrune/host?host=codex&verb=uninstall&dir=%2Fwork%2FAtlas+%26+Co&pscope=1&skills=none'
  expect(native.mock.calls.slice(1)).toEqual([
    posted(active, path + '&dry=1'),
    posted(active, path),
  ])
  const local = snapshot.find((row) => row.host === 'codex' && row.dir)!
  local.installed = false
  const [blocked] = hostRows('project', root, snapshot)
  expect(blocked.otherInstalled).toBe(true)
  expect(blocked.installed).toBeUndefined()
  await expect(previewChange(active, { ...blocked, kind: 'host' })).rejects.toThrow()
  const [unknown] = hostRows('project', root, [local])
  expect(unknown.error).toContain('无法确认全局')
  expect(unknown.installed).toBeUndefined()
  expect(native).toHaveBeenCalledTimes(3)
})

it.each(['codex', 'pi', 'claude', 'opencode'] as const)(
  'installs global Skills with the %s host in either scope, using the previewed paths',
  async (host) => {
    native.mockResolvedValue({ ok: true, out: 'preview', err: 'warning' })
    for (const dir of [root, '']) {
      native.mockClear()
      const selection: Change = { kind: 'host', host, installed: false, dir }
      const project = dir ? '&dir=%2Fwork%2FAtlas+%26+Co&pscope=1' : ''
      const path = '/specrune/host?host=' + host + '&verb=install' + project + '&skills=global'
      const plan = await previewChange(active, selection)
      expect(native.mock.calls).toEqual([posted(active, path + '&dry=1')])
      expect(plan.output).toBe('preview\nwarning')
      selection.dir = active
      selection.installed = true
      const summary = renderToStaticMarkup(<ChangeSummary change={plan.change} />)
      expect(summary).not.toContain(active)
      expect(summary).toContain('~/.agents/skills')
      expect(summary.includes('~/.claude/skills')).toBe(host === 'claude')
      expect(summary).not.toContain('/work/Atlas &amp; Co/.agents/skills')
      expect(summary).not.toContain('/work/Atlas &amp; Co/.claude/skills')
      expect(summary.includes('/work/Atlas &amp; Co/.' + host)).toBe(!!dir)
      await Promise.all([plan.apply(), plan.apply()])
      expect(native.mock.calls).toEqual([posted(active, path + '&dry=1'), posted(active, path)])
    }
  },
)

it.each(['codex', 'pi', 'claude', 'opencode'] as const)(
  'previews and updates only global %s Skills without a project or host inspection',
  async (host) => {
    native.mockResolvedValue({ ok: true })
    const plan = await previewChange('', { kind: 'skills', host })
    const summary = renderToStaticMarkup(<ChangeSummary change={plan.change} />)
    expect(summary).toContain('更新')
    expect(summary).toContain('不更改')
    expect(summary).toContain('~/.agents/skills')
    expect(summary.includes('~/.claude/skills')).toBe(host === 'claude')
    await plan.apply()
    const path = '/specrune/skills?host=' + host + '&scope=global&verb=install'
    expect(native.mock.calls).toEqual([posted('', path + '&dry=1'), posted('', path)])
  },
)

it('offers Claude reinstall after uninstall leaves the project Skills directory in place', async () => {
  const platforms = { claude: true }
  const page = renderToStaticMarkup(
    <ProjectHosts
      root={root}
      active={active}
      platforms={platforms}
      close={vi.fn()}
      changed={vi.fn()}
    />,
  )
  expect(page).toContain('检测到目录')
  native.mockResolvedValueOnce({ hosts }).mockResolvedValue({ platforms, ok: true })
  const rows = hostRows('project', root, await inspectHosts(active, root))
  const claude = rows.find((row) => row.host === 'claude')!
  expect(claude.installed).toBe(false)
  await previewChange(active, { ...claude, kind: 'host' })
  expect(native).toHaveBeenCalledTimes(2)
  expect(native.mock.calls[1]).toEqual(
    posted(
      active,
      '/specrune/host?host=claude&verb=install&dir=%2Fwork%2FAtlas+%26+Co&pscope=1&skills=global&dry=1',
    ),
  )
})

it('blocks unverified installs while allowing removal of a project copy alongside a global one', async () => {
  native.mockResolvedValueOnce({
    hosts: hosts.map((row) => {
      if (row.host === 'claude' && row.dir) return { ...row, dir: active }
      if (row.host === 'pi' && !row.dir) return { ...row, installed: true }
      if (row.host === 'opencode' && !row.dir) return { ...row, error: '全局检查失败' }
      return row
    }),
  })
  const rows = hostRows('project', root, await inspectHosts(active, root))
  const missing = rows.find((row) => row.host === 'claude')!
  expect(missing.error).toContain('无法确认')
  expect(missing.installed).toBeUndefined()
  expect(rows.find((row) => row.host === 'opencode')).toMatchObject({ error: '全局检查失败' })
  expect(rows.find((row) => row.host === 'pi')).toMatchObject({ installed: true, dir: root })
})

it('preserves the selected project and active workspace across preview, forced preview and uninstall', async () => {
  native.mockResolvedValueOnce({ hosts })
  const snapshot = await inspectHosts(active, root)
  expect(native).toHaveBeenNthCalledWith(1, 'panel_request', {
    active,
    path: '/specrune/hosts?dir=%2Fwork%2FAtlas+%26+Co&pscope=1&codex=1',
    method: 'GET',
  })
  const rows = hostRows('project', root, snapshot)
  const pi = rows.find((r) => r.host === 'pi')!
  expect(pi.installed).toBe(true)
  expect(rows.find((r) => r.host === 'codex')).toMatchObject({ installed: true, dir: root })
  const blocked = rows.find((r) => r.host === 'opencode')!
  expect(blocked.otherInstalled).toBe(true)
  await expect(previewChange(active, { ...blocked, kind: 'host' })).rejects.toThrow()
  expect(native).toHaveBeenCalledTimes(1)
  native.mockClear()
  native.mockResolvedValue({ ok: true, out: 'preview' })
  const plan = await previewChange(active, { ...pi, kind: 'host' })
  expect(plan.change).toMatchObject({ force: false })
  expect(renderToStaticMarkup(<ChangeSummary change={plan.change} />)).toContain('保留现有 Skills')
  const forced = await previewChange(active, {
    ...pi,
    kind: 'host',
    force: true,
  })
  await forced.apply()
  const path =
    '/specrune/host?host=pi&verb=uninstall&dir=%2Fwork%2FAtlas+%26+Co&pscope=1&skills=none'
  expect(native.mock.calls).toEqual([
    posted(active, path + '&dry=1'),
    posted(active, path + '&force=1&dry=1'),
    posted(active, path + '&force=1'),
  ])
})

it('never sends an install without a checked status or projects a directory onto global actions', async () => {
  native.mockResolvedValueOnce({ hosts })
  const snapshot = await inspectHosts(active, '')
  expect(native).toHaveBeenCalledTimes(1)
  const row = hostRows('global', '', snapshot).find((r) => r.host === 'pi')!
  native.mockResolvedValueOnce({ ok: false, error: '缺少安装器', err: '重新安装' })
  const change = { ...row, kind: 'host', force: true } as const
  await expect(previewChange(active, change)).rejects.toThrow('缺少安装器\n重新安装')
  expect(native).toHaveBeenLastCalledWith('panel_request', {
    active,
    path: '/specrune/host?host=pi&verb=install&skills=global&dry=1',
    method: 'POST',
  })
  await expect(
    previewChange(active, { ...change, dir: root, installed: undefined }),
  ).rejects.toThrow()
  expect(native).toHaveBeenCalledTimes(2)
})

it('stops on a failed preview and includes partial output when a write fails', async () => {
  native
    .mockResolvedValueOnce({ ok: false, error: '缺少 CLI' })
    .mockResolvedValueOnce({ ok: true })
    .mockResolvedValueOnce({ ok: false, err: '安装失败', out: '已写入宿主' })
  await expect(previewChange(active, { kind: 'skills', host: 'codex' })).rejects.toThrow('缺少 CLI')
  expect(native.mock.calls).toEqual([
    posted(active, '/specrune/skills?host=codex&scope=global&verb=install&dry=1'),
  ])
  const plan = await previewChange(active, {
    kind: 'host',
    host: 'codex',
    installed: false,
    dir: root,
  })
  await expect(plan.apply()).rejects.toThrow('已写入宿主\n安装失败')
})
