import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import {
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createInterface } from 'node:readline'
import { fileURLToPath } from 'node:url'
import { build } from 'esbuild'
const { test } = process.env.VITEST ? await import('vitest') : await import('node:test')
const desktop = fileURLToPath(new URL('../', import.meta.url))

// Exercise the actual bundled JSONL program with no global packages, system
// profiles, remote model, inherited credentials or server port.
async function fixture(run) {
  const tmp = realpathSync(mkdtempSync(join(tmpdir(), 'workflow desktop ')))
  const dir = (name) => {
    const path = join(tmp, name)
    mkdirSync(path, { recursive: true })
    return path
  }
  const home = dir('home'),
    data = dir('data'),
    root = dir('我的项目'),
    other = dir('unrelated')
  const outfile = join(tmp, 'workflow.mjs')
  let processHost
  try {
    await build({
      absWorkingDir: desktop,
      entryPoints: ['workflow-host/main.ts'],
      outfile,
      platform: 'node',
      bundle: true,
      format: 'esm',
      alias: Object.fromEntries(
        ['yaml', 'fflate', 'pathe'].map((k) => [k, join(desktop, 'node_modules', k)]),
      ),
      banner: {
        js: 'import {createRequire as __cr} from "node:module";const require=__cr(import.meta.url);',
      },
    })
    cpSync(join(desktop, '../package.json'), join(tmp, 'package.json'))
    cpSync(join(desktop, '../skills'), join(tmp, 'skills'), { recursive: true })
    const events = []
    const context = { root, roots: [root], sessions: [] }
    async function restart() {
      if (processHost) await processHost.stop()
      const child = spawn(process.execPath, [outfile], {
        cwd: data,
        env: {
          HOME: home,
          USERPROFILE: home,
          WF_DATA_DIR: data,
          DSH_HOME: join(home, '.dsh'),
          CODEX_HOME: join(home, '.codex'),
          PATH: process.env.PATH,
          SystemRoot: process.env.SystemRoot,
        },
      })
      const lines = createInterface({ input: child.stdout })[Symbol.asyncIterator]()
      let id = 0,
        diagnostics = ''
      child.stderr.on('data', (chunk) => {
        diagnostics += chunk
      })
      const ended = once(child, 'close')
      processHost = {
        async request(fields) {
          child.stdin.write(JSON.stringify({ ...context, ...fields, id: ++id }) + '\n')
          while (true) {
            const { done, value } = await lines.next()
            assert(!done, diagnostics || 'host exited')
            const result = JSON.parse(value)
            if (result.event) {
              events.push(result)
              continue
            }
            assert.equal(result.id, id)
            if (result.error) throw new Error(result.error)
            return result.result
          }
        },
        async stop() {
          child.stdin.end()
          const [code] = await ended
          assert.equal(code, 0, diagnostics)
        },
      }
    }
    await restart()
    const request = (fields) => processHost.request(fields)
    const rpc = async (target, args = {}) => {
      const reply = await request({ method: 'rpc', target, args })
      if (!reply.ok) throw new Error(reply.error.message)
      return reply.value
    }
    const graph = async (name, nodes = [], settings = { runState: true }) => {
      await rpc('graph/create', { name })
      const previous = await rpc('graph/load', { name })
      const document = {
        nodes: [{ id: 'work', data: { prompt: '用铅笔写下今天的计划。' } }, ...nodes],
        edges: [],
        settings,
      }
      await rpc('graph/save', { name, baseHash: previous.hash, document })
    }
    await run({ dir, root, other, context, events, request, rpc, graph, restart })
  } finally {
    try {
      await processHost?.stop()
    } finally {
      rmSync(tmp, { recursive: true, force: true })
    }
  }
}

test('upstream graph, skills, versions, memory, ZIP and settings survive a host restart', () =>
  fixture(async ({ dir, root, rpc, graph, restart }) => {
    const skills = dir('我的项目/.agents/skills/local')
    writeFileSync(
      join(skills, 'SKILL.md'),
      '---\nname: local\ndescription: Project tool\n---\nHello',
    )
    const list = await rpc({ channel: '/api', endpoint: 'workflow-lite/host/skills' }, [
      { cwd: root },
    ])
    for (const name of [
      'local',
      'workflow-trigger',
      'workflow-board',
      'workflow-run-state',
      'workflow-authoring',
    ])
      assert(
        list.skills.some((skill) => skill.name === name),
        name,
      )
    assert.equal((await rpc('host/skill', { name: 'local', cwd: root })).content, 'Hello')
    await graph('alpha')
    const { version } = await rpc('graph/versionSave', { name: 'alpha', note: '第一版' })
    const pack = await rpc('pack/export', { name: 'alpha', versions: [version.n] })
    const archive = await rpc('pack/read', { token: pack.token, offset: 0 })
    assert.equal(Buffer.from(archive.data, 'base64').toString('utf8', 0, 2), 'PK')
    await rpc('memory/create', { type: 'workflow', id: 'guide', name: '手册' })
    const { revision } = await rpc('config/get')
    await rpc('config/set', { revision, set: { saveDebounceMs: 1234 } })
    await assert.rejects(rpc('config/set', { revision, set: { saveDebounceMs: 400 } }))
    await restart()
    assert.equal((await rpc('graph/list')).limits.saveDebounceMs, 1234)
    assert.equal((await rpc('graph/versions', { name: 'alpha' })).versions[0].note, '第一版')
    assert.match(JSON.stringify(await rpc('memory/list')), /guide/)
  }))

test('launch saves a real instance, compiles answers and reads back shared state', () =>
  fixture(async ({ root, rpc, graph, request }) => {
    await graph('daily', [
      { id: 'target', type: 'wfInput', data: { question: '目的地？', required: true } },
    ])
    const args = { session: 'desktop', workflow: 'daily', cwd: root }
    await assert.rejects(rpc('run/start', args))
    args.answers = { target: '昆明' }
    const { instance, prompt } = await rpc('run/start', args)
    assert.match(prompt, /昆明/)
    assert.match(prompt, /用铅笔/)
    assert.match(prompt, /state\.yaml/)
    assert(!prompt.includes('workflow_lite'))
    assert(!readFileSync(instance.statePath, 'utf8').includes('workflow_lite'))
    const id = instance.id
    const plan = await request({ method: 'launch', args: { instance: id } })
    assert.equal(plan.prompt, prompt)
    assert.equal(plan.root, root)
    await rpc('run/bind', { id, session: 'managed' })
    const edit = await rpc('run/load', { id })
    edit.document.nodes.find((node) => node.id === 'work').data.prompt = '画布刚编辑过的提示词'
    const saved = await rpc('run/save', {
      id,
      edits: [],
      graph: { base: edit.summary.planId, document: edit.document },
    })
    assert.equal(saved.notified, false)
    assert.match(
      readFileSync(join(root, '.workflow-lite', 'runs', id, 'tasks', 'workflow-plan.md'), 'utf8'),
      /画布刚编辑/,
    )
    const modelUpdate = readFileSync(instance.statePath, 'utf8').replace(
      'status: pending',
      'status: running',
    )
    writeFileSync(instance.statePath, modelUpdate)
    assert.equal((await rpc('run/load', { id })).state.status, 'running')
    await request({
      method: 'state',
      args: { instance: id, patch: { status: 'failed', note: 'offline' } },
    })
    const loaded = await rpc('run/load', { id })
    assert.equal(loaded.state.status, 'failed')
    assert.equal(loaded.state.note, 'offline')
    assert.equal(loaded.summary.session, 'managed')
    await rpc('run/delete', { id, withState: true })
    assert.equal((await rpc('run/list')).instances.length, 0)
    await graph('plain', [], {})
    const untracked = await request({
      method: 'launch',
      args: { session: 'new', workflow: 'plain' },
    })
    assert(!untracked.prompt.includes('state.yaml'))
    assert.deepEqual(
      await request({
        method: 'state',
        args: { instance: untracked.instance, patch: { status: 'cancelled' } },
      }),
      { tracked: false },
    )
  }))

test('trigger dispatches a scoped plan with an instance linked to SQLite fire history', () =>
  fixture(async ({ root, other, context, events, rpc, graph }) => {
    const card = (id, launch) => ({
      id,
      type: 'wfTrigger',
      data: { workspace: root, source: { kind: 'http' }, launch },
    })
    await graph('jobs', [
      card('new', { model: { provider: 'dsh', model: 'dsh' } }),
      card('fixed', { session: 'fixed', sessionId: 'existing' }),
    ])
    const cmd = {
      workflow: 'jobs',
      node: 'new',
      kind: 'check',
      command: 'echo ::trigger:: desktop-probe',
      workspace: root,
    }
    await assert.rejects(rpc('trigger/try', { ...cmd, workspace: other }))
    const probe = await rpc('trigger/try', cmd)
    assert.equal(probe.code, 0, probe.failure)
    assert.equal(probe.events, 1)
    const fire = (node) =>
      rpc('trigger/fire', { workflow: 'jobs', node, info: 'one line\nsecond line' })
    const fresh = await fire('new')
    assert.equal(fresh.outcome, 'sent', fresh.reason)
    assert.equal(events.length, 1)
    const event = events.shift()
    assert.equal(event.event, 'dispatch')
    assert.equal(event.host, 'dsh')
    assert.equal(event.root, root)
    assert.equal(event.resume, null)
    assert.match(event.prompt, /> second line/)
    assert.equal(event.instance, fresh.instance)
    const { fires } = await rpc('trigger/of-instance', { instance: fresh.instance })
    assert.equal(fires[0].id, fresh.id)
    assert.equal((await fire('fixed')).outcome, 'failed')
    assert.equal(events.length, 0)
    context.sessions = [{ id: 'existing', cwd: root, host: 'codex' }]
    assert.equal((await fire('fixed')).outcome, 'sent')
    assert.equal(events.shift().resume, 'existing')
  }))

test('SpecRune projects follow the registry and unauthorized launches never reach disk', () =>
  fixture(async ({ root, other, dir, rpc, graph, context }) => {
    const task = dir('我的项目/.specrune/tasks/demo')
    writeFileSync(join(task, 'task.json'), JSON.stringify({ title: 'Plan 42', status: 'planning' }))
    writeFileSync(join(task, 'workflow.md'), '## 1. 准备\n### 1.1 读需求\n')
    const followed = (await rpc('graph/list')).workflows.find((entry) => entry.readonly)
    assert(followed)
    await assert.rejects(rpc('run/start', { session: 'new', workflow: followed.name, cwd: root }))
    await graph('safe')
    await assert.rejects(rpc('run/start', { session: 'new', workflow: 'safe', cwd: other }))
    if (process.platform !== 'win32') {
      symlinkSync(other, join(root, '.workflow-lite'), 'dir')
      await assert.rejects(rpc('run/start', { session: 'new', workflow: 'safe', cwd: root }))
    }
    context.root = other
    context.roots = [other]
    assert(!(await rpc('graph/list')).workflows.some((entry) => entry.readonly))
    assert.equal((await rpc('run/list')).instances.length, 0)
    await assert.rejects(rpc({ channel: '/wrong', endpoint: 'workflow-lite/graph/list' }))
  }))

test('the newest managed task owns follow, isolated from other workspaces and stale rows', () =>
  fixture(async ({ root, dir, context, events, rpc }) => {
    const task = dir('我的项目/.specrune/tasks/demo')
    writeFileSync(
      join(task, 'task.json'),
      JSON.stringify({ title: 'Managed plan', status: 'in_progress' }),
    )
    writeFileSync(
      join(root, '.specrune/workflow.md'),
      '#### 1.1 Read\n#### 2.1 Implement\n#### 2.2 Review\n',
    )
    const session = {
      id: 'abc',
      cwd: root,
      host: 'codex',
      task: 'demo',
      updated: 1,
      running: true,
      steps: ['1.1', '2.1'],
    }
    context.sessions = [session]
    const workflow = (await rpc('graph/list')).workflows.find((entry) => entry.readonly).name
    const row = (await rpc('run/list')).instances.find((item) => item.workflow === workflow)
    assert.equal(row.session, 'abc')
    const { document } = await rpc('run/load', { id: row.id })
    assert.match(JSON.stringify(document), /Implement/)
    assert.match(JSON.stringify(document), /Read/)
    await rpc('follow/control', { action: 'pause', workflow })
    assert.equal(events.shift().event, 'stop')
    session.running = false
    const next = { ...session, updated: 2, steps: ['2.2'], host: 'dsh', id: 'def' }
    context.sessions = [session, next]
    await rpc('follow/control', { action: 'resume', workflow })
    const event = events.shift()
    assert.equal(event.event, 'resume')
    assert.equal(event.session, 'def')
    assert.equal(event.host, 'dsh')
    context.sessions = []
    await assert.rejects(rpc('follow/control', { action: 'resume', workflow, session: 'def' }))
    assert.equal(events.length, 0)
  }))
