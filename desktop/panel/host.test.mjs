import assert from 'node:assert/strict'
import { spawn, execFileSync } from 'node:child_process'
import { once } from 'node:events'
import {
  readFileSync,
  writeFileSync,
  mkdirSync,
  realpathSync,
  mkdtempSync,
  symlinkSync,
  existsSync,
  rmSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { delimiter, join, resolve } from 'node:path'
import { createInterface } from 'node:readline'
import { fileURLToPath } from 'node:url'
import { setTimeout as wait } from 'node:timers/promises'

const { test } = process.env.VITEST ? await import('vitest') : await import('node:test')
const entry = fileURLToPath(new URL('./host.mjs', import.meta.url))
const realCli = process.env.WF_SPECRUNE
const setup = async (run, { real = false } = {}) => {
  const tmp = realpathSync(mkdtempSync(join(tmpdir(), 'panel-test-')))
  const dir = (name) => {
    const path = join(tmp, name)
    mkdirSync(path, { recursive: true })
    return path
  }
  const home = dir('home'),
    cwd = dir('state'),
    repo = dir('repo'),
    bin = dir('bin'),
    granted = dir('selected'),
    unsafe = dir('unrelated')
  const stub = (name, js) => {
    const script =
      process.platform === 'win32'
        ? join(dir('bin/node_modules/' + name + '/bin'), name + '.js')
        : join(bin, name)
    writeFileSync(script, '#!/usr/bin/env node\n' + js, { mode: 0o755 })
    if (process.platform !== 'win32') return script
    const cmd = join(bin, name + '.cmd')
    writeFileSync(cmd, '@exit /b 1')
    if (name === 'npx') writeFileSync(join(dir('bin/node_modules/npm/bin'), 'npx-cli.js'), js)
    return cmd
  }
  const executable = real
    ? resolve(realCli)
    : stub(
        'specrune',
        `
    const fs = require('node:fs')
    const [cmd,sub,ref]=process.argv.slice(2)
    if (cmd==='version')console.log('v0.18.0-24-g15a8645c')
    else if(cmd==='task'&&sub==='list')console.log(JSON.stringify({tasks:[{dir:'draft',path:process.cwd()+'/.specrune/tasks/draft'}]}))
    else if(cmd==='task'&&sub==='show')console.log(JSON.stringify({dir:ref,path:process.cwd()+'/.specrune/tasks/'+ref}))
    else if(cmd==='update'&&sub==='--dry-run')console.log('当前版本已是最新')
    else if(cmd==='update'){
      console.log('准备升级')
      setTimeout(()=>console.log('升级完成'),450)
    } else if(cmd==='skills')console.log('无需迁移')
    else { process.exitCode=1; console.error('unexpected CLI invocation') }
  `,
      )
  stub(
    'npx',
    `
    const fs=require('node:fs')
    fs.appendFileSync(process.env.HOME+'/installer',JSON.stringify({cwd:process.cwd(),argv:process.argv.slice(2),scripts:process.env.npm_config_ignore_scripts})+'\\n')
    console.log(JSON.stringify({installed:true,files:[]}))
  `,
  )
  writeFileSync(
    join(home, '.gitconfig'),
    `[user]
    name = tester
    email = tester@example.invalid
[init]
    defaultBranch = main
`,
  )
  const env = {
    PATH: bin + delimiter + process.env.PATH,
    HOME: home,
    USERPROFILE: home,
    DSH_HOME: cwd,
    SPECRUNE_BIN_APP: executable,
    GIT_CONFIG_NOSYSTEM: '1',
    LANG: 'en_US.UTF-8',
  }
  for (const key of ['SystemRoot', 'COMSPEC', 'PATHEXT', 'WINDIR'])
    if (process.env[key]) env[key] = process.env[key]
  const git = (where, ...args) =>
    execFileSync('git', args, { cwd: where, env, stdio: 'pipe' }).toString()
  const processHandle = spawn(process.execPath, [entry], { cwd, env, stdio: 'pipe' })
  const pending = new Map()
  let n = 0
  createInterface({ input: processHandle.stdout }).on('line', (line) => {
    const data = JSON.parse(line)
    const resolve = pending.get(data.id)
    assert(resolve, 'unexpected output: ' + line)
    resolve(data)
    pending.delete(data.id)
  })
  const send = (route, query = {}, extra = {}) =>
    new Promise((yes) => {
      const id = ++n
      const [method, key] = route.split(' ')
      pending.set(id, yes)
      const path = '/specrune/' + key + '?' + new URLSearchParams(query)
      processHandle.stdin.write(
        JSON.stringify({
          id,
          method,
          path,
          roots: [repo],
          active: repo,
          grants: [granted],
          ...extra,
        }) + '\n',
      )
    })
  try {
    await run({ tmp, cwd, home, repo, dir, send, granted, unsafe, git })
  } finally {
    processHandle.stdin.end()
    if (processHandle.exitCode === null) await once(processHandle, 'exit')
    rmSync(tmp, { recursive: true, force: true })
  }
}

test('request registry, active project, UI state and scoped reads are independent', () =>
  setup(async ({ repo, dir, send, granted, unsafe }) => {
    const spec = dir('repo/.specrune/spec')
    const task = dir('repo/.specrune/tasks/draft')
    writeFileSync(join(repo, '.specrune/workflow.md'), 'workflow')
    writeFileSync(join(repo, '.specrune/.version'), 'v1')
    writeFileSync(join(task, 'prd.md'), 'task content')
    writeFileSync(join(spec, 'index.md'), 'allowed')
    writeFileSync(
      join(dir('repo/.specrune/.runtime/sessions'), 'dsh_live.json'),
      JSON.stringify({ current_task: '.specrune/tasks/draft' }),
    )
    const [projects, empty, version, tasks, detail, doc, session] = await Promise.all([
      send('GET projects'),
      send('GET projects', {}, { roots: [] }),
      send('GET version'),
      send('GET tasks', { repo }),
      send('GET task', { repo, ref: 'draft' }),
      send('GET spec', { repo, path: '.specrune/spec/index.md' }),
      send('GET session-task', { repo, session: 'live' }),
    ])
    assert.equal(projects.result.active, repo)
    assert.deepEqual(
      projects.result.projects.map((p) => p.dir),
      [repo],
    )
    assert.equal(empty.result.projects.length, 0)
    assert.equal(version.result.project, 'v1')
    assert.equal(tasks.result.tasks[0].dir, 'draft')
    assert.equal(detail.result.docs.prd.content, 'task content')
    assert.equal(doc.result.content, 'allowed')
    assert.equal(session.result.entry.taskRef, 'draft')
    await send('POST ui-state', { key: 'projects', value: '[1,2]' })
    assert.deepEqual((await send('GET ui-state')).result.projects, [1, 2])
    assert.equal((await send('GET project/inspect', { dir: granted })).result.hasSpecrune, false)
    assert.deepEqual((await send('POST project/register', { dir: granted })).add, [granted])
    assert.deepEqual((await send('POST project/remove', { dir: repo })).remove, [repo])
    assert.ok((await send('POST project/register', { dir: unsafe })).result.error)
  }))

test('rejects traversal, unsafe options and non-folder opens before dispatch', () =>
  setup(async ({ repo, dir, send, unsafe }) => {
    const spec = dir('repo/.specrune/spec')
    writeFileSync(join(unsafe, 'secret.md'), 'private')
    symlinkSync(unsafe, join(spec, 'outside'), process.platform === 'win32' ? 'junction' : 'dir')
    for (const [key, query] of [
      ['GET task', { repo, ref: '--help' }],
      ['GET task', { repo, ref: '../draft' }],
      ['GET spec', { repo, path: '.specrune/spec/outside/secret.md' }],
      ['GET spec', { repo, path: '.specrune/spec/../../../secret.md' }],
      ['GET open', { repo, path: join(unsafe, 'secret.md') }],
      ['POST project/create', { parent: repo, name: '../bad' }],
      ['POST project/clone', { parent: repo, url: '-h' }],
      ['POST project/clone', { parent: repo, url: 'ext::custom' }],
      ['POST ui-state', { key: '__proto__', value: '{}' }],
      ['POST host', { host: 'codex', verb: 'bad', dir: repo }],
      ['POST worktrees/checkout', { repo, branch: '--help' }],
    ])
      assert.ok((await send(key, query)).result.error, key)
  }))

test('host management only runs on request, exact version and dry-run in an isolated directory', () =>
  setup(async ({ repo, dir, send, home }) => {
    const log = join(home, 'installer')
    dir('repo/.specrune')
    await send('GET projects')
    await send('GET version')
    assert.equal(existsSync(log), false)
    writeFileSync(join(repo, '.npmrc'), 'ignore-scripts=false\n')
    const dry = await send('POST host', { dir: repo, host: 'codex', verb: 'install', dry: 1 })
    assert.equal(dry.result.ok, true, JSON.stringify(dry.result))
    const record = JSON.parse(readFileSync(log, 'utf8'))
    assert.equal(record.scripts, 'true')
    assert.notEqual(record.cwd, repo)
    assert.deepEqual(record.argv, [
      '--yes',
      'specrune-codex@0.18.0',
      'install',
      '--scope',
      'project',
      '--dir',
      repo,
      '--dry-run',
    ])
    const status = await send('GET hosts', { dir: repo })
    assert.equal(status.result.hosts.filter((h) => h.installed).length, 4)
  }))

test('update status stays available after returning, with UTF-8 offsets', () =>
  setup(async ({ repo, dir, send }) => {
    writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), 'workflow')
    const {
      result: { runId },
    } = await send('POST project/update', { repo })
    assert.ok(runId)
    let offset = 0,
      log = '',
      done = false
    for (let i = 0; i < 30 && !done; i++) {
      await wait(75)
      const { result: r } = await send('GET project/update-status', { runId, offset })
      assert.equal(r.error, undefined)
      log += r.text
      offset = r.offset
      done = r.done
    }
    assert.equal(log, '准备升级\n升级完成\n')
    assert.ok(done)
    assert.equal(offset, Buffer.byteLength(log))
    assert.ok(
      (await send('GET project/update-status', { runId }, { roots: [], grants: [] })).result.error,
    )
  }))

test('create, clone, refs and worktrees stay within disposable Git fixtures', () =>
  setup(async ({ repo, granted, send, git }) => {
    const created = await send('POST project/create', { parent: granted, name: 'new-project' })
    assert.deepEqual(created.add, [join(granted, 'new-project')])
    const initialized = await send('POST project/gitinit', { dir: repo })
    assert.equal(initialized.result.exitCode, 0, JSON.stringify(initialized))
    const main = git(repo, 'branch', '--show-current').trim()
    const clone = await send('POST project/clone', { parent: granted, url: repo })
    assert.deepEqual(clone.add, [join(granted, 'repo')], JSON.stringify(clone))
    const refs = await send('GET refs', { repo })
    assert.ok(refs.result.refs.includes(main))
    const branch = 'feature/first-view'
    const tree = await send('POST worktrees', { repo, branch, base: main })
    assert.equal(tree.result.worktrees.length, 2)
    const path = tree.result.worktrees.find((t) => t.branch === branch).path
    const removed = await send('POST worktrees/delete', { repo, path })
    assert.equal(removed.result.worktrees.length, 1)
    const external = join(repo, '..', 'linked-tree')
    git(repo, 'worktree', 'add', '--quiet', '-b', 'feature/linked', external)
    const externalRow = await send('POST project/register', { dir: external })
    assert.deepEqual(externalRow.add, [external])
  }))

if (realCli)
  test('opt in to the installed SpecRune CLI with WF_SPECRUNE', () =>
    setup(
      async ({ repo, send }) => {
        await send('POST project/gitinit', { dir: repo })
        const init = await send('POST project/init', { dir: repo, developer: 'tester' })
        assert.ok(init.result.ok, JSON.stringify(init))
        const list = await send('GET tasks', { repo })
        assert.ok(list.result.tasks?.length)
        const detail = await send('GET task', { repo, ref: list.result.tasks[0].dir })
        assert.ok(detail.result.docs.prd)
        const check = await send('GET project/update-check', { repo })
        assert.ok(check.result.status)
      },
      { real: true },
    ))
