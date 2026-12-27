import assert from 'node:assert/strict'
import { readFileSync, symlinkSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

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
    const preview = await rpc('plan/build', { name: 'daily', cwd: root })
    assert.match(preview.plan, /用铅笔/)
    assert.match(preview.plan, /\.workflow-lite\/runs\/\{instance\}\/state\.yaml/)
    assert(!preview.plan.includes('workflow_lite'))
    const archive = await rpc('plan/build', { name: 'daily', cwd: root, full: true })
    assert.match(archive.plan, /用铅笔/)
    assert(!archive.plan.includes('workflow_lite'))
    assert(!archive.plan.includes('已建立的实例'))
    assert.equal((await rpc('run/list')).instances.length, 0)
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
    await assert.rejects(rpc('run/bind', { id, session: 'rejected', expectedSession: 'stale' }))
    await rpc('run/bind', { id, session: 'managed', expectedSession: 'desktop' })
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

test('client replies update the instance without inventing step progress or losing explicit state', () =>
  fixture(async ({ root, other, context, rpc, graph, request }) => {
    await graph('flow')
    const { instance } = await rpc('run/start', { session: 'one', workflow: 'flow', cwd: root })
    const id = instance.id
    const event = (event, extra = {}) =>
      request({ method: 'lifecycle', args: { instance: id, event, session: 'one', ...extra } })
    await assert.rejects(event('started', { session: 'another' }), /会话/)
    context.roots.push(other)
    await assert.rejects(
      request({ method: 'lifecycle', root: other, args: { instance: id, event: 'started' } }),
      /工作区/,
    )
    assert.equal((await event('started')).status, 'running')
    assert.equal((await event('started')).status, 'running')
    assert.equal((await event('returned')).status, 'waiting')
    const { state } = await rpc('run/load', { id })
    assert.equal(state.status, 'waiting')
    assert.equal(state.nodes.work.status, 'pending')
    assert.equal(state.log.filter((line) => line.event === 'start').length, 1)
    assert.match(JSON.stringify(state.log), /客户端已返回/)
    for (const status of ['cancelled', 'failed']) {
      assert.equal((await event(status)).status, status)
      assert.equal((await event('returned')).status, status)
      assert.equal((await event('started')).status, status)
      await assert.rejects(event('resumed', { session: 'another' }), /会话/)
      assert.equal((await event('resumed')).status, 'running')
    }
    await event('started')
    await request({
      method: 'state',
      args: { instance: id, patch: { status: 'done', note: '结果已经核实' } },
    })
    const finished = readFileSync(instance.statePath, 'utf8')
    for (const e of ['returned', 'cancelled', 'failed', 'resumed'])
      assert.equal((await event(e)).status, 'done')
    assert.equal(readFileSync(instance.statePath, 'utf8'), finished)
    writeFileSync(instance.statePath, 'invalid: [')
    await assert.rejects(event('returned'), /状态/)
    assert.equal(readFileSync(instance.statePath, 'utf8'), 'invalid: [')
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
      card('default', {}),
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
    const standard = await fire('default')
    assert.equal(standard.outcome, 'sent')
    const selected = events.shift()
    assert.equal(selected.instance, standard.instance)
    assert.equal(selected.host, undefined)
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
    assert.equal(followed.sourceRef, '.specrune/tasks/demo')
    context.roots.push(other)
    context.root = other
    assert(!(await rpc('graph/list')).workflows.some((entry) => entry.readonly))
    context.root = root
    context.roots = [root]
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
      controlledTask: 'demo',
      updated: 1,
      running: true,
      steps: ['1.1', '2.1'],
    }
    context.sessions = [session]
    const workflow = (await rpc('graph/list')).workflows.find((entry) => entry.readonly).name
    const { sourceKey } = await rpc('graph/load', { name: workflow })
    const row = (await rpc('run/list')).instances.find((item) => item.workflow === workflow)
    assert.equal(row.session, 'abc')
    const { document } = await rpc('run/load', { id: row.id })
    const step = (id) => document.nodes.find((n) => n.id === id).data
    assert.equal(step('2.1').label, '2.1 实现')
    assert.equal(step('2.1').description, '按计划动手改')
    assert.match(step('2.1').prompt, /Implement/)
    assert.equal(step('1.1').label, '1.1 Read')
    await rpc('follow/control', { action: 'pause', workflow, sourceKey })
    assert.equal(events.shift().event, 'stop')
    session.running = false
    const next = { ...session, updated: 2, steps: ['2.2'], host: 'dsh', id: 'def' }
    context.sessions = [session, next]
    await rpc('follow/control', { action: 'resume', workflow, sourceKey })
    const event = events.shift()
    assert.equal(event.event, 'resume')
    assert.equal(event.session, 'def')
    assert.equal(event.host, 'dsh')
    context.sessions = []
    await assert.rejects(
      rpc('follow/control', { action: 'resume', workflow, sourceKey, session: 'def' }),
    )
    assert.equal(events.length, 0)
  }))
