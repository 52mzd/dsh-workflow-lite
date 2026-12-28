import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, expect, it, vi } from 'vitest'
import type { HostStatus } from '../../panel/bridge'
import { activityText, appendActivity } from '../../panel/HostActivity'
import { invoke } from '../../shell'
import {
  bundledVersions,
  createHostChecks,
  hostRows,
  inspectHost,
  previewChange,
  type Change,
  type HostSnapshot,
} from './ProjectHostModel'
import { ChangeSummary, ProjectHosts } from './ProjectHosts'
import { ProjectHostList } from './ProjectHostList'

vi.mock('../../shell', () => ({ invoke: vi.fn(), isNative: () => true }))
const active = '/work/open'
const root = '/work/Atlas & Co'
const native = vi.mocked(invoke)
const localVersion = '0.14.0-goal.1'
const goal = { supported: true, installed: false, hook: false, runtime: null }
const hosts: HostStatus[] = [
  { host: 'codex', scope: 'project', dir: root, installed: true, manageable: true },
  { host: 'codex', scope: 'global', dir: '', installed: false, manageable: true },
  { host: 'pi', scope: 'global', dir: '', installed: false, manageable: true },
  { host: 'opencode', scope: 'global', dir: '', installed: true, manageable: true },
  { host: 'pi', scope: 'project', dir: root, installed: true, manageable: true },
  { host: 'opencode', scope: 'project', dir: root, installed: false, manageable: true },
]

beforeEach(() => native.mockReset())

it('keeps the full confirmation plan separate from the copyable preview diagnostic', async () => {
  const path = '/work/' + 'private-'.repeat(12) + 'PRIVATE_PROJECT_123456/.pi/agent/agents/'
  const out = Array.from({ length: 80 }, (_, i) => path + i + '.md').join('\n')
  const err = "EACCES https://user:one,part!$&'()*+;=private-tail@host.invalid/auth"
  native.mockResolvedValueOnce({ ok: true, out, err })
  const plan = await previewChange(active, { kind: 'host', host: 'pi', dir: '', installed: false })
  expect(plan.output).toContain(out)
  const [entry] = appendActivity(
    [],
    { target: 'Pi', source: 'local', action: '预览安装', result: '成功', detail: plan.detail },
    '',
  )
  expect(activityText(entry)).toContain('EACCES')
  expect(activityText(entry)).not.toMatch(/private|part|host\.invalid|\.md/i)
})

it('puts the installer exit code and error before a long plan without exposing credentials', async () => {
  native.mockResolvedValue({
    ok: false,
    exitCode: 8,
    out: 'a'.repeat(2400),
    err: 'EACCES\n--credential "my secret"',
  })
  const plan = previewChange(active, { kind: 'skills', host: 'pi' })
  await expect(plan).rejects.toThrow(/安装器退出码 8\nEACCES/)
  await expect(plan).rejects.not.toThrow(/my secret/)
})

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
  expect(global).toContain('aria-label="安装来源"')
  expect(global).toMatch(/aria-pressed="true"[^>]*><svg[^>]*[^]*?<\/svg>本地安装/)
  expect(global).toContain('在线安装')
  expect(scoped).not.toContain('aria-label="安装来源"')
  expect(global).not.toContain('<select')
  expect(global).not.toContain('前往项目')
  const order = ['codex', 'opencode', 'pi']
  for (const html of [scoped, global]) {
    expect(html).not.toContain('Claude Code')
    expect(html).not.toContain('仅检查 Codex')
    expect(html).toContain('重新检查')
    expect(html).toContain('内置安装器')
    expect(html).toContain('操作日志')
    expect(html).toContain('复制日志')
    expect(html).toMatch(/aria-label="安装 Codex" disabled=""/)
    expect(html).toContain('自动安装全局 Skills')
    expect(html).not.toContain('npx')
    expect(html).not.toContain('安装宿主时的 Skills')
    expect(html).not.toContain('仅当前项目')
    expect(html).not.toContain('只装宿主')
    expect([...html.matchAll(/data-host="(\w+)"/g)].map((match) => match[1])).toEqual(order)
  }
  const rows = global.match(/<li\b[^>]*>.*?<\/li>/g) ?? []
  expect(rows).toHaveLength(3)
  for (const [i, name] of ['Codex', 'OpenCode', 'Pi'].entries()) {
    expect(rows[i]).toContain('aria-label="更新 ' + name + ' 全局 Skills"')
    expect(rows[i]).toContain('aria-label="安装 ' + name + '"')
  }
  expect(rows[0]).not.toContain('检查失败')
  expect(native).not.toHaveBeenCalled()
})

function posted(active: string, path: string) {
  return ['panel_request', { active, path, method: 'POST' }]
}

it.each([root, ''])('inspects only the requested host in authorized scopes (%s)', async (dir) => {
  native.mockResolvedValue({ hosts })
  for (const host of ['codex', 'opencode', 'pi'] as const) {
    const result = await inspectHost(active, dir, host)
    const project = dir ? '&dir=%2Fwork%2FAtlas+%26+Co&pscope=1' : ''
    expect(native).toHaveBeenLastCalledWith('panel_request', {
      active,
      path: '/specrune/hosts?host=' + host + project,
      method: 'GET',
    })
    expect(result.every((row) => row.host === host)).toBe(true)
    const [other] = hostRows('global', dir, result).filter((row) => row.host !== host)
    await expect(previewChange(active, { ...other, kind: 'host' })).rejects.toThrow('请先检查')
  }
  expect(native).toHaveBeenCalledTimes(3)
})

it('delivers rows immediately, isolates a stalled check and ignores a superseded reply', async () => {
  vi.useFakeTimers()
  try {
    const snapshot: HostSnapshot = {}
    const record = vi.fn()
    const checks = createHostChecks(
      active,
      '',
      (host, rows) => {
        snapshot[host] = rows
      },
      record,
    )
    let finish!: (response: unknown) => void
    native
      .mockReturnValueOnce(
        new Promise((resolve) => {
          finish = resolve
        }),
      )
      .mockRejectedValueOnce(Error('不可用 TOKEN=hide-me'))
      .mockReturnValueOnce(new Promise(() => {}))
    checks.refresh()
    await vi.advanceTimersByTimeAsync(1)
    expect(snapshot.codex).toBeUndefined()
    expect(snapshot.opencode?.[0].error).toContain('不可用')
    expect(snapshot.opencode?.[0].error).not.toContain('hide-me')
    expect(record).toHaveBeenCalledTimes(1)
    native.mockResolvedValueOnce({ hosts: [{ ...hosts[1], installed: true }] })
    await checks.check('codex')
    finish({ hosts })
    await vi.advanceTimersByTimeAsync(20000)
    expect(snapshot.codex?.[0].installed).toBe(true)
    expect(snapshot.pi?.[0].error).toContain('超时')
    expect(record).toHaveBeenCalledTimes(3)
    expect(record).toHaveBeenLastCalledWith(
      expect.objectContaining({ result: '超时', target: 'Pi' }),
    )
    native.mockResolvedValueOnce({ hosts })
    await checks.check('pi')
    expect(snapshot.pi?.[0].error).toBeUndefined()
    expect(snapshot.pi?.[0].installed).toBe(false)
    native.mockResolvedValueOnce({ hosts })
    const old = checks.check('pi')
    checks.stop()
    await old
    expect(record).toHaveBeenCalledTimes(4)
  } finally {
    vi.useRealTimers()
  }
})

it('rejects a missing, mismatched, duplicated or unauthorized result for the requested scope', async () => {
  for (const records of [
    [],
    [{ ...hosts[0], dir: active }],
    [hosts[0], hosts[0]],
    [{ ...hosts[0], manageable: false }],
  ]) {
    const snapshot: HostSnapshot = {}
    const checks = createHostChecks(
      active,
      root,
      (host, rows) => {
        snapshot[host] = rows
      },
      vi.fn(),
    )
    native.mockResolvedValueOnce({ hosts: [...records, { ...hosts[1], installed: true }] })
    await checks.check('codex')
    const [invalid] = hostRows('project', root, snapshot.codex)
    const [global] = hostRows('global', root, snapshot.codex)
    expect(invalid.error).toContain('无法确认')
    expect(global.installed).toBe(true)
    expect(global.installBlocked).toContain('无法确认')
    await expect(previewChange(active, { ...invalid, kind: 'host' })).rejects.toThrow()
  }
})

it('displays actual installed versions separately from installer versions and offers recovery per row', () => {
  const snapshot: HostSnapshot = {
    codex: [
      {
        ...hosts[1],
        installed: true,
        installedVersion: '0.17.0',
        localVersion: '0.18.0',
        pluginVersion: localVersion,
        hookPlugin: 'ready',
      },
    ],
    opencode: [
      { ...hosts[3], installed: true, installedVersion: '0.16.0', localVersion: '0.18.0' },
    ],
    pi: [{ ...hosts[2], localVersion: '0.18.0', error: '检查超时' }],
  }
  expect(bundledVersions('global', snapshot)).toBe('0.18.0')
  const render = (snapshot: HostSnapshot) =>
    renderToStaticMarkup(
      <ProjectHostList
        scope="global"
        source="local"
        root=""
        snapshot={snapshot}
        busy={false}
        retry={vi.fn()}
        preview={vi.fn()}
        showGlobal={vi.fn()}
      />,
    )
  const page = render(snapshot)
  expect(page).toContain('宿主 0.17.0')
  expect(page).toContain('原生插件 ' + localVersion)
  expect(page).not.toContain('0.18.0')
  const partial = render({
    ...snapshot,
    opencode: [{ ...hosts[3], localVersion: '0.18.0', incomplete: true }],
  })
  expect(partial).toContain('宿主 版本未知')
  expect(partial).toContain('aria-label="修复 OpenCode"')
  expect(partial).toContain('aria-label="卸载 OpenCode"')
  expect(page).toContain('aria-label="更新 OpenCode"')
  expect(page).toContain('aria-label="重试检查 Pi"')
  expect(page).not.toContain('aria-label="安装 Pi"')
  const mixed = {
    codex: [{ ...hosts[0], localVersion }],
    pi: [{ ...hosts[4], localVersion: '0.18.0' }],
  }
  expect(bundledVersions('project', mixed)).toContain('Codex ' + localVersion)
  expect(bundledVersions('project', mixed)).toContain('Pi 0.18.0')
})

it.each(['opencode', 'pi'] as const)(
  'keeps the checked %s kit, installed files and live session separate',
  async (host) => {
    const kit = {
      host,
      localVersion: '0.18.1-local.18',
      onlineVersion: '0.18.0',
      receiptKit: true,
      manageable: true,
    }
    const global = {
      ...kit,
      scope: 'global',
      dir: '',
      installed: true,
      installedVersion: kit.localVersion,
      receiptInstalled: true,
    }
    const project = { ...kit, scope: 'project', dir: root, installed: false }
    const render = (rows: HostStatus[], scope: 'project' | 'global' = 'global') =>
      renderToStaticMarkup(
        <ProjectHostList
          scope={scope}
          source="online"
          root={root}
          snapshot={{ [host]: rows }}
          busy={false}
          retry={vi.fn()}
          preview={vi.fn()}
          showGlobal={vi.fn()}
        />,
      )
    const inherited = render([project, global], 'project')
    expect(inherited).toContain('内置回执组件已校验')
    expect(inherited).toContain('已装回执组件匹配 · 加载待核实')
    expect(inherited).not.toMatch(/跟随中|已加载|已信任/)
    const old = { ...global, installedVersion: kit.onlineVersion, receiptInstalled: false }
    const removal = (row: typeof global) =>
      renderToStaticMarkup(<ChangeSummary change={{ ...row, kind: 'host' }} />)
    expect(removal(global)).toContain('specrune-goal 技能随宿主卸载')
    expect(removal(global)).toContain('保留现有共享 Skills')
    expect(removal(old)).not.toContain('specrune-goal')
    const prior = {
      ...global,
      installedVersion: '0.18.1-local.16',
      receiptInstalled: false,
      previousReceiptInstalled: true,
    }
    expect(removal(prior)).toContain('specrune-goal 技能随宿主卸载')
    const edited = { ...prior, previousReceiptInstalled: false }
    expect(removal(edited)).toContain('specrune-goal 技能随宿主卸载')
    expect(render([edited])).toContain('上一版安装文件有变化')
    expect(render([edited])).not.toContain('已核实上一版安装文件')
    for (const html of [render([prior]), render([project, prior], 'project')]) {
      expect(html).toContain('已核实上一版安装文件')
      expect(html).toContain('任务绑定与回执共用内置 CLI')
      expect(html).toContain(kit.localVersion)
      expect(html).not.toMatch(/跟随中|已加载|已信任|已装回执组件匹配/)
    }
    expect(render([project, old], 'project')).toContain('已装旧版 · 仅静态查看')
    expect(render([{ ...global, receiptInstalled: false }])).toContain('已装回执组件未核实')
    const blocked = render([global])
    expect(blocked).toContain('在线版本与已装版本不一致')
    expect(blocked).toMatch(/aria-label="更新 (?:Pi|OpenCode)" disabled=""/)
    expect(blocked).toMatch(/aria-label="卸载 (?:Pi|OpenCode)">/)
    await expect(
      previewChange(active, { ...global, kind: 'host', update: true, source: 'online' }),
    ).rejects.toThrow('在线版本')
    await expect(
      previewChange(active, {
        ...global,
        onlineVersion: undefined,
        kind: 'host',
        update: true,
        source: 'online',
      }),
    ).rejects.toThrow('无法确认在线版本')
    expect(native).not.toHaveBeenCalled()
    native.mockResolvedValue({ ok: true })
    for (const source of ['local', 'online'] as const) {
      const version = source === 'local' ? kit.localVersion : kit.onlineVersion
      const plan = await previewChange(active, { ...old, kind: 'host', update: true, source })
      const html = renderToStaticMarkup(<ChangeSummary change={plan.change} />)
      expect(html).toContain('specrune-' + host + ' ' + version)
      expect(html.includes('无法自动跟随')).toBe(source === 'online')
      expect(html.includes('核实插件加载')).toBe(source === 'local')
      await plan.apply()
      const path = '/specrune/host?host=' + host + '&verb=install&skills=global&source=' + source
      const locked = path + '&version=' + version
      expect(native.mock.calls).toEqual([posted(active, locked + '&dry=1'), posted(active, locked)])
      native.mockClear()
    }
    const plan = await previewChange(active, { ...project, kind: 'host' })
    await plan.apply()
    expect(native.mock.calls[1][1]).toMatchObject({
      path: expect.stringContaining('&pscope=1&skills=global&version=' + kit.localVersion),
    })
  },
)

it('offers keyboard-accessible checks for trust, real loading and a post-bind heartbeat', () => {
  const html = renderToStaticMarkup(
    <ProjectHosts active={active} root={root} close={vi.fn()} changed={vi.fn()} />,
  )
  expect(html).toMatch(/<details[^>]*><summary>.*核对加载和自动跟随/)
  expect(html).toContain('未信任项目')
  expect(html).toContain('1.18.13')
  expect(html).toContain('SPECRUNE_BIN 和 PATH')
  expect(html).toContain('SPECRUNE_PLUGIN_DEBUG=1')
  expect(html).toContain('同一主会话继续一轮')
  expect(native).not.toHaveBeenCalled()
})

it.each(['opencode', 'pi'] as const)(
  'updates a checked %s host without forcing a write',
  async (host) => {
    native.mockResolvedValue({ ok: true })
    const plan = await previewChange(active, {
      kind: 'host',
      host,
      dir: '',
      installed: true,
      source: 'online',
      update: true,
      force: true,
    })
    await plan.apply()
    const path = '/specrune/host?host=' + host + '&verb=install&skills=global&source=online'
    expect(native.mock.calls).toEqual([posted(active, path + '&dry=1'), posted(active, path)])
  },
)

it('requires removing project Hooks before a global install or migration', async () => {
  native.mockResolvedValueOnce({ hosts }).mockResolvedValue({ ok: true })
  const rows = hostRows('global', root, await inspectHost(active, root, 'codex'))
  expect(rows.map((row) => row.host)).toEqual(['codex', 'opencode', 'pi'])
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
  ['update', '更新', true],
  ['ready', '更新', true],
] as const)(
  'previews the %s Codex plugin with global agents and skills',
  async (hookPlugin, label, installed) => {
    const [row] = hostRows('global', root, [
      { ...hosts[0], installed: false },
      {
        ...hosts[1],
        installed,
        hookPlugin,
        incomplete: hookPlugin !== 'ready',
        localVersion,
        goal,
      },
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
    expect(summary).toContain('应用内置 · specrune-codex ' + localVersion)
    expect(summary).toContain('$specrune:specrune-goal')
    expect(summary).toContain('PreToolUse · Bash')
    expect(summary).toContain('/hooks 中审阅并信任')
    expect(summary).toContain('首次安装或 Hook 命令变化时')
    expect(summary).toContain('~/.codex/agents/')
    expect(summary).toContain('~/.agents/skills')
    expect(summary.includes('~/.codex/hooks.json')).toBe(hookPlugin === 'legacy')
    expect(summary).not.toContain('Atlas')
    await plan.apply()
    const path = '/specrune/host?host=codex&verb=install&skills=global&source=local'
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
  const [codex] = hostRows('global', '', await inspectHost('', '', 'codex'))
  expect(native).toHaveBeenCalledWith('panel_request', {
    active: '',
    path: '/specrune/hosts?host=codex',
    method: 'GET',
  })
  const plan = await previewChange('', { ...codex, kind: 'host', force: true })
  const summary = renderToStaticMarkup(<ChangeSummary change={plan.change} />)
  expect(summary).toContain('保留现有共享 Skills')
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
  const snapshot = await inspectHost(active, root, 'codex')
  const [codex] = hostRows('project', root, snapshot)
  expect(codex).toMatchObject({ installed: true, otherInstalled: true })
  await expect(previewChange(active, { ...codex, kind: 'host', update: true })).rejects.toThrow(
    '重复触发',
  )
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

it('updates an existing project host with the bundled Codex installer and project Goal', async () => {
  const [row] = hostRows('project', root, [{ ...hosts[0], localVersion, goal }, hosts[1]])
  native.mockResolvedValue({ ok: true })
  const plan = await previewChange(active, { ...row, kind: 'host', update: true })
  const html = renderToStaticMarkup(<ChangeSummary change={plan.change} />)
  expect(html).toContain('更新 Codex 宿主')
  expect(html).toContain('应用内置 · specrune-codex ' + localVersion)
  expect(html).toContain('/work/Atlas &amp; Co/.codex/skills/specrune-goal/')
  expect(html).toContain('PreToolUse · Bash')
  expect(html).toContain('/hooks 中审阅并信任')
  expect(html).not.toContain('$specrune:specrune-goal')
  expect(html).toContain('~/.agents/skills')
  await plan.apply()
  const path =
    '/specrune/host?host=codex&verb=install&dir=%2Fwork%2FAtlas+%26+Co&pscope=1&skills=global'
  expect(native.mock.calls).toEqual([posted(active, path + '&dry=1'), posted(active, path)])
})

it('keeps project removal available when a global check fails, but blocks updating', async () => {
  const [row] = hostRows('project', root, [hosts[0], { ...hosts[1], error: '无法检查' }])
  await expect(previewChange(active, { ...row, kind: 'host', update: true })).rejects.toThrow(
    '无法确认全局 Hooks',
  )
  expect(native).not.toHaveBeenCalled()
  native.mockResolvedValue({ ok: true })
  await previewChange(active, { ...row, kind: 'host' })
  expect(native).toHaveBeenCalledTimes(1)
})

it.each([root, ''])('shows only the available Hooks on a platform without Goal (%s)', (dir) => {
  const change: Change = {
    kind: 'host',
    host: 'codex',
    installed: false,
    localVersion,
    dir,
    goal: { ...goal, supported: false },
  }
  const html = renderToStaticMarkup(<ChangeSummary change={change} />)
  expect(html).toContain('当前平台不支持 Goal')
  expect(html).toContain('SessionStart · UserPromptSubmit · SubagentStart')
  expect(html).not.toContain('PreToolUse')
  expect(html).not.toContain('specrune-goal')
})

it.each([root, ''])('distinguishes managed Goal from retained shared skills (%s)', (dir) => {
  const change: Change = {
    kind: 'host',
    host: 'codex',
    installed: true,
    dir,
    localVersion,
    goal: { supported: true, installed: true, hook: true, runtime: 'go' },
  }
  const html = renderToStaticMarkup(<ChangeSummary change={change} />)
  expect(html).toContain('仅移除受管的 Goal')
  expect(html).toContain('保留现有共享 Skills')
  expect(html).not.toContain('审阅并信任')
})

it.each(['codex', 'pi', 'opencode'] as const)(
  'installs global Skills with the %s host in either scope, using the previewed paths',
  async (host) => {
    native.mockResolvedValue({ ok: true, out: 'preview', err: 'warning' })
    for (const dir of [root, '']) {
      native.mockClear()
      const selection: Change = { kind: 'host', host, installed: false, dir }
      const project = dir ? '&dir=%2Fwork%2FAtlas+%26+Co&pscope=1' : ''
      const path =
        '/specrune/host?host=' +
        host +
        '&verb=install' +
        project +
        '&skills=global' +
        (dir ? '' : '&source=local')
      const plan = await previewChange(active, selection)
      expect(native.mock.calls).toEqual([posted(active, path + '&dry=1')])
      expect(plan.output).toBe('preview\nwarning')
      selection.dir = active
      selection.installed = true
      const summary = renderToStaticMarkup(<ChangeSummary change={plan.change} />)
      expect(summary).not.toContain(active)
      expect(summary).toContain('~/.agents/skills')
      expect(summary).not.toContain('~/.claude/skills')
      expect(summary).not.toContain('/work/Atlas &amp; Co/.agents/skills')
      expect(summary).not.toContain('/work/Atlas &amp; Co/.claude/skills')
      expect(summary.includes('/work/Atlas &amp; Co/.' + host)).toBe(!!dir)
      await Promise.all([plan.apply(), plan.apply()])
      expect(native.mock.calls).toEqual([posted(active, path + '&dry=1'), posted(active, path)])
    }
  },
)

it.each(['codex', 'pi', 'opencode'] as const)(
  'previews and updates only global %s Skills without a project or host inspection',
  async (host) => {
    native.mockResolvedValue({ ok: true })
    const plan = await previewChange('', { kind: 'skills', host })
    const summary = renderToStaticMarkup(<ChangeSummary change={plan.change} />)
    expect(summary).toContain('更新')
    expect(summary).toContain('不更改')
    expect(summary).toContain('~/.agents/skills')
    expect(summary).not.toContain('~/.claude/skills')
    await plan.apply()
    const path = '/specrune/skills?host=' + host + '&scope=global&verb=install'
    expect(native.mock.calls).toEqual([posted('', path + '&dry=1'), posted('', path)])
  },
)

it('offers OpenCode reinstall after uninstall leaves the project Skills directory in place', async () => {
  const platforms = { opencode: true }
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
  native
    .mockResolvedValueOnce({
      hosts: hosts.map((row) => (row.host === 'opencode' ? { ...row, installed: false } : row)),
    })
    .mockResolvedValue({ platforms, ok: true })
  const rows = hostRows('project', root, await inspectHost(active, root, 'opencode'))
  const opencode = rows.find((row) => row.host === 'opencode')!
  expect(opencode.installed).toBe(false)
  await previewChange(active, { ...opencode, kind: 'host' })
  expect(native).toHaveBeenCalledTimes(2)
  expect(native.mock.calls[1]).toEqual(
    posted(
      active,
      '/specrune/host?host=opencode&verb=install&dir=%2Fwork%2FAtlas+%26+Co&pscope=1&skills=global&dry=1',
    ),
  )
})

it('blocks unverified installs while allowing removal of a project copy alongside a global one', async () => {
  const snapshot = hosts.map((row) => {
    if (row.host === 'codex' && row.dir) return { ...row, dir: active }
    if (row.host === 'pi' && !row.dir) return { ...row, installed: true }
    if (row.host === 'opencode' && !row.dir) return { ...row, error: '全局检查失败' }
    return row
  })
  const rows = hostRows('project', root, snapshot)
  const missing = rows.find((row) => row.host === 'codex')!
  expect(missing.error).toContain('无法确认')
  expect(missing.installed).toBeUndefined()
  expect(rows.find((row) => row.host === 'opencode')).toMatchObject({ error: '全局检查失败' })
  expect(rows.find((row) => row.host === 'pi')).toMatchObject({ installed: true, dir: root })
})

it('preserves the selected project and active workspace across preview, forced preview and uninstall', async () => {
  native.mockResolvedValueOnce({ hosts })
  const snapshot = await inspectHost(active, root, 'pi')
  expect(native).toHaveBeenNthCalledWith(1, 'panel_request', {
    active,
    path: '/specrune/hosts?host=pi&dir=%2Fwork%2FAtlas+%26+Co&pscope=1',
    method: 'GET',
  })
  const rows = hostRows('project', root, snapshot)
  const pi = rows.find((r) => r.host === 'pi')!
  expect(pi.installed).toBe(true)
  expect(rows.find((r) => r.host === 'codex')?.installed).toBeUndefined()
  const blocked = hostRows('project', root, hosts).find((r) => r.host === 'opencode')!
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
  const snapshot = await inspectHost(active, '', 'pi')
  expect(native).toHaveBeenCalledTimes(1)
  const row = hostRows('global', '', snapshot).find((r) => r.host === 'pi')!
  native.mockResolvedValueOnce({ ok: false, error: '缺少安装器', err: '重新安装' })
  const change = { ...row, kind: 'host', force: true } as const
  await expect(previewChange(active, change)).rejects.toThrow('缺少安装器\n重新安装')
  expect(native).toHaveBeenLastCalledWith('panel_request', {
    active,
    path: '/specrune/host?host=pi&verb=install&skills=global&source=local&dry=1',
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
  await expect(plan.apply()).rejects.toThrow('安装失败\n已写入宿主')
})

it.each(['codex', 'pi', 'opencode'] as const)(
  'binds preview and confirmation to the selected %s source',
  async (host) => {
    native.mockResolvedValue({ ok: true })
    const choice: Change = {
      kind: 'host',
      host,
      dir: '',
      installed: false,
      source: 'online',
      localVersion: '0.18.0',
    }
    const plan = await previewChange(active, choice)
    choice.source = 'local'
    await plan.apply()
    const path = '/specrune/host?host=' + host + '&verb=install&skills=global&source=online'
    expect(native.mock.calls).toEqual([posted(active, path + '&dry=1'), posted(active, path)])
    expect(renderToStaticMarkup(<ChangeSummary change={plan.change} />)).toContain(
      '在线校验 · specrune-' + host + ' 0.18.0',
    )
    native.mockClear()
    await previewChange(active, { ...choice, source: 'online', installed: true })
    expect(native.mock.calls).toEqual([
      posted(active, '/specrune/host?host=' + host + '&verb=uninstall&skills=none&dry=1'),
    ])
  },
)
