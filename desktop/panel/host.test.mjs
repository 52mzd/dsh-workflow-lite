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
  const tmp = realpathSync.native(mkdtempSync(join(tmpdir(), 'panel-test-')))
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
      if(fs.existsSync('.wait-for-signal')){
        process.on('SIGTERM',()=>{fs.writeFileSync('.cancelled','');process.exit(1)})
        fs.writeFileSync('.running','')
        setTimeout(()=>process.exit(1),6000)
      } else setTimeout(()=>console.log('升级完成'),450)
    } else if(cmd==='skills' && sub==='install'){
      fs.appendFileSync(process.env.HOME+'/skills',JSON.stringify(process.argv.slice(2))+'\\n')
      const extras=process.env.HOME+'/extra-roots.json'
      const extraRoots=fs.existsSync(extras) ? JSON.parse(fs.readFileSync(extras)) : []
      console.log(JSON.stringify({adapter:process.argv[5],scope:'global',sharedRoot:process.env.HOME+'/.agents/skills',extraRoots,
        created:['a'],updated:[],skipped:['b'],kept:['c'],warnings:['保留原文件']}))
    } else if(cmd==='skills')console.log('无需迁移')
    else { process.exitCode=1; console.error('unexpected CLI invocation') }
  `,
      )
  stub(
    'npx',
    `
    const fs=require('node:fs')
    const plan=fs.existsSync('request.json') ? JSON.parse(fs.readFileSync('request.json','utf8')) : undefined
    fs.appendFileSync(process.env.HOME+'/installer',JSON.stringify({cwd:process.cwd(),argv:process.argv.slice(2),scripts:process.env.npm_config_ignore_scripts,plan})+'\\n')
    const failure=process.env.HOME+'/install-failure'
    if((plan?.args[0] || process.argv[4])==='install' && fs.existsSync(failure)){
      console.log('宿主配置已写入')
      console.error(fs.readFileSync(failure,'utf8'))
      process.exitCode=1
      return
    }
    const projectCheck=plan?.args[0]==='status' && plan.args.includes('project')
    console.log(JSON.stringify({scope:projectCheck?'project':'global',installed:!(projectCheck && plan.pkg.startsWith('specrune-claude@')),files:[]}))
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
  const exited = once(processHandle, 'close')
  let diagnostics = ''
  processHandle.stderr.on('data', (chunk) => {
    diagnostics += chunk
  })
  const pending = new Map()
  let n = 0
  const lines = createInterface({ input: processHandle.stdout })
  lines.on('line', (line) => {
    const data = JSON.parse(line)
    const reply = pending.get(data.id)
    assert(reply, 'unexpected output: ' + line)
    reply.resolve(data)
    pending.delete(data.id)
  })
  lines.once('close', () => {
    for (const reply of pending.values()) reply.reject(new Error(diagnostics || 'panel exited'))
  })
  const message = (route, query = {}, extra = {}) => {
    const [method, key] = route.split(' ')
    const path = '/specrune/' + key + '?' + new URLSearchParams(query)
    return (
      JSON.stringify({
        id: ++n,
        method,
        path,
        roots: [repo],
        active: repo,
        grants: [granted],
        ...extra,
      }) + '\n'
    )
  }
  const send = (...args) => {
    const line = message(...args)
    const reply = Promise.withResolvers()
    pending.set(n, reply)
    processHandle.stdin.write(line)
    return reply.promise
  }
  const disconnect = async (side, batch = []) => {
    if (side === 'signal') processHandle.kill('SIGTERM')
    else {
      if (side !== 'input') processHandle.stdout.destroy()
      if (batch.length) processHandle.stdin.write(batch.map((args) => message(...args)).join(''))
      if (side !== 'output') processHandle.stdin.end()
    }
    const timeout = setTimeout(() => processHandle.kill('SIGKILL'), 4000)
    try {
      const [code, signal] = await exited
      return { code, signal, diagnostics }
    } finally {
      clearTimeout(timeout)
    }
  }
  try {
    await run({ tmp, cwd, home, repo, dir, send, granted, unsafe, git, disconnect })
  } finally {
    if (processHandle.stdin.writable) processHandle.stdin.end()
    await exited
    rmSync(tmp, { recursive: true, force: true })
  }
}

for (const side of ['both', 'output']) {
  test(`panel finishes accepted writes and updates on disconnect (${side})`, () =>
    setup(async ({ repo, dir, cwd, send, disconnect }) => {
      writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), 'workflow')
      const { runId } = (await send('POST project/update', { repo })).result
      assert.ok(runId)
      const exit = await disconnect(side, [
        ['GET projects'],
        ['POST ui-state', { key: 'projects', value: '[1,2]' }],
        ['GET projects'],
      ])
      assert.equal(exit.code, 0, exit.diagnostics || exit.signal)
      const ui = JSON.parse(readFileSync(join(cwd, 'specrune/state/ui-state.json'), 'utf8'))
      assert.deepEqual(ui.projects, [1, 2])
      const log = join(repo, '.specrune', '.runtime', 'update-' + runId + '.log')
      assert.equal(readFileSync(log, 'utf8'), '准备升级\n升级完成\n')
    }))
}

test('panel finishes replying to an accepted request after input EOF', () =>
  setup(async ({ dir, repo, send, disconnect }) => {
    writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), 'workflow')
    await send('GET projects')
    const [reply, exit] = await Promise.all([send('GET tasks', { repo }), disconnect('input')])
    assert.equal(exit.code, 0, exit.diagnostics || exit.signal)
    assert.equal(reply.result.tasks[0].dir, 'draft')
  }))

test('SIGTERM still cancels the running panel child', { skip: process.platform === 'win32' }, () =>
  setup(async ({ dir, repo, send, disconnect }) => {
    writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), 'workflow')
    writeFileSync(join(repo, '.wait-for-signal'), '')
    assert.ok((await send('POST project/update', { repo })).result.runId)
    for (let i = 0; !existsSync(join(repo, '.running')); i++) {
      assert.ok(i < 100, 'update child did not start')
      await wait(20)
    }
    const exit = await disconnect('signal')
    assert.equal(exit.code, 0, exit.diagnostics || exit.signal)
    assert.ok(existsSync(join(repo, '.cancelled')))
  }),
)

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
      '--package=specrune-codex@0.18.0',
      '--',
      'node',
      'installer.mjs',
    ])
    assert.deepEqual(record.plan.args, [
      'install',
      '--scope',
      'project',
      '--dir',
      repo,
      '--dry-run',
    ])
    assert.equal(record.plan.skills, 'global')
    const status = await send('GET hosts', { dir: repo })
    assert.equal(status.result.hosts.filter((h) => h.installed).length, 4)
  }))

test('project status uses the pinned installer even if local Claude skills remain', () =>
  setup(async ({ repo, dir, send, home }) => {
    dir('repo/.specrune')
    dir('repo/.claude/skills/keep')
    const { result } = await send('GET hosts', { dir: repo, pscope: 1 })
    const project = result.hosts.filter((row) => row.dir === repo)
    assert.equal(project.length, 4)
    assert.equal(project.find((row) => row.host === 'claude').installed, false)
    assert.ok(project.every((row) => row.scope === 'project' && row.manageable && !row.error))
    assert.equal(result.hosts.filter((row) => !row.dir && row.installed).length, 3)
    const runs = readFileSync(join(home, 'installer'), 'utf8').trim().split('\n').map(JSON.parse)
    const check = runs.find((run) => run.plan?.pkg === 'specrune-claude@0.18.0')
    assert.deepEqual(check.plan.args, ['status', '--scope', 'project', '--dir', repo, '--json'])
    assert.equal(check.argv.includes(repo), false)
    assert.equal(existsSync(check.cwd), false)
    assert.ok((await send('GET hosts', { pscope: 1 })).result.error)
  }))

test('global Codex uses a pinned adapter without a project and does not change legacy lists', () =>
  setup(async ({ repo, dir, send, home }) => {
    dir('repo/.specrune')
    const noProject = { roots: [], active: '' }
    const global = { host: 'codex', dir: '', scope: 'global', manageable: true, installed: true }
    const status = await send('GET hosts', { codex: 1 }, noProject)
    assert.deepEqual(
      status.result.hosts.filter((h) => h.host === 'codex'),
      [global],
    )
    const combined = await send('GET hosts', { dir: repo, pscope: 1, codex: 1 })
    assert.equal(combined.result.hosts.length, 8)
    assert.deepEqual(
      combined.result.hosts.filter((h) => h.host === 'codex' && !h.dir),
      [global],
    )
    const request = { host: 'codex', verb: 'uninstall', skills: 'none', force: 1 }
    for (const dry of [true, false]) {
      const { result } = await send('POST host', { ...request, ...(dry && { dry: 1 }) }, noProject)
      assert.equal(result.ok, true, result.error)
      assert.deepEqual(result.status, dry ? undefined : global)
      const runs = readFileSync(join(home, 'installer'), 'utf8').trim().split('\n').map(JSON.parse)
      const { argv, plan, cwd } = runs.findLast((r) => r.plan?.args[0] === 'uninstall')
      assert.deepEqual(argv, [
        '--yes',
        '--package=specrune-codex@0.18.0',
        '--',
        'node',
        'installer.mjs',
      ])
      assert.deepEqual(plan.args, [
        'uninstall',
        '--scope',
        'global',
        '--force',
        ...(dry ? ['--dry-run'] : []),
      ])
      assert.equal(plan.skills, 'none')
      assert.equal(existsSync(cwd), false)
    }
  }))

test('a dotfiles project cannot remove the global Codex host as a project copy', () =>
  setup(async ({ home, dir, send }) => {
    dir('home/.specrune')
    dir('home/.codex')
    const env = { roots: [home], active: home }
    const uninstall = { host: 'codex', dir: home, verb: 'uninstall' }
    for (const opts of [{}, { pscope: 1, skills: 'none', force: 1 }]) {
      const { result } = await send('POST host', { ...uninstall, ...opts }, env)
      assert.equal(result.ok, false)
      assert.match(result.err, /请在全局页管理/)
    }
    assert.equal(existsSync(join(home, 'installer')), false)
  }))

test('uninstall preview and confirmation use identical force and scope options', () =>
  setup(async ({ repo, dir, send, home }) => {
    dir('repo/.specrune')
    const log = join(home, 'installer')
    for (const host of ['codex', 'claude']) {
      for (const force of [0, 1]) {
        writeFileSync(log, '')
        const input = { host, verb: 'uninstall', force, ...(host === 'codex' ? { dir: repo } : {}) }
        const preview = await send('POST host', { ...input, dry: 1 })
        assert.equal(preview.result.ok, true, JSON.stringify(preview.result))
        const execute = await send('POST host', input)
        assert.equal(execute.result.ok, true, JSON.stringify(execute.result))
        const runs = readFileSync(log, 'utf8').trim().split('\n').map(JSON.parse)
        const [dry, actual] = runs
          .map((r) => r.plan)
          .filter((plan) => plan?.args[0] === 'uninstall')
        assert.deepEqual(dry.args, [...actual.args, '--dry-run'])
        for (const [plan, reply] of [
          [dry, preview],
          [actual, execute],
        ]) {
          assert.equal(plan.skills, 'none')
          assert.equal(
            reply.result.steps[0].step,
            [plan.pkg, ...plan.args, 'Skills=none'].join(' '),
          )
        }
        assert.equal(actual.args.includes('--force'), !!force)
        assert.equal(actual.args.includes('--dry-run'), false)
        const checks = runs
          .map((r) => r.plan?.args ?? r.argv.slice(2))
          .filter((cmd) => cmd[0] === 'status')
        assert.ok(checks.length > 0 && checks.every((cmd) => !cmd.includes('--force')))
      }
    }
  }))

test('skills cannot change host scope, force installation or silently revert to legacy commands', () =>
  setup(async ({ repo, dir, send, home }) => {
    dir('repo/.specrune')
    const install = { host: 'codex', verb: 'install' }
    const scoped = { ...install, dir: repo, pscope: '1' }
    const only = { ...install, scope: 'global' }
    for (const [key, query] of [
      ['POST host', install],
      ['POST host', { ...install, skills: 'project' }],
      ['POST host', { ...install, skills: 'global', dir: repo }],
      ['POST host', { ...install, skills: 'global', pscope: 1 }],
      ['GET host', { ...install, skills: 'global' }],
      ['GET hosts', { codex: 0 }],
      ['POST host', { ...scoped, skill: 'none' }],
      ['POST host', { ...scoped, skills: 'all' }],
      ['POST host', { ...scoped, skills: 'project' }],
      ['POST host', { ...scoped, skills: 'none' }],
      ['POST host', { ...install, skills: 'none' }],
      ['POST host', { ...scoped, force: 1 }],
      ['POST host', { ...install, host: 'pi', dir: repo }],
      ['POST host', { ...scoped, skills: 'global', force: 1 }],
      ['POST host', { ...scoped, verb: 'uninstall', skills: 'global' }],
      ['POST host', { ...install, host: 'pi', skills: 'project' }],
      ['POST skills', { ...only, scope: 'project' }],
      ['POST skills', { ...only, host: 'dsh' }],
      ['POST skills', { ...only, dir: repo }],
      ['POST skills', { ...only, dry: 'true' }],
      ['POST skills', { ...only, verb: 'remove' }],
      ['GET skills', only],
    ])
      assert.ok((await send(key, query)).result.error, JSON.stringify(query))
    assert.equal(existsSync(join(home, 'installer')), false)
    assert.equal(existsSync(join(home, 'skills')), false)
  }))

test('global skills use only the selected CLI, including without a project', () =>
  setup(async ({ send, home }) => {
    for (const dry of [true, false]) {
      const query = { host: 'codex', scope: 'global', verb: 'install', ...(dry && { dry: 1 }) }
      const { result } = await send('POST skills', query, { active: '', roots: [] })
      assert.equal(result.ok, true, result.error)
      assert.match(result.out, /保留原文件/)
    }
    const argv = readFileSync(join(home, 'skills'), 'utf8').trim().split('\n').map(JSON.parse)
    const args = ['skills', 'install', '--adapter', 'codex', '--scope', 'global', '--json']
    assert.deepEqual(argv, [[...args, '--dry-run'], args])
    assert.equal(existsSync(join(home, 'installer')), false)
  }))

test('global Claude skills show extra roots during preview and install, rejecting malformed roots', () =>
  setup(async ({ send, home }) => {
    const query = { host: 'claude', scope: 'global', verb: 'install' }
    const extras = join(home, 'extra-roots.json')
    const root = home + '/.claude/skills'
    writeFileSync(extras, JSON.stringify([{ adapter: 'claude', root, mode: 'symlink' }]))
    for (const args of [{ ...query, dry: 1 }, query]) {
      const { result } = await send('POST skills', args)
      assert.equal(result.ok, true, result.error)
      assert.deepEqual(result.out.split('\n').slice(0, 2), [home + '/.agents/skills', root])
    }
    for (const invalid of [{ root }, [null], [{ root: 'relative' }]]) {
      writeFileSync(extras, JSON.stringify(invalid))
      const { result } = await send('POST skills', { ...query, dry: 1 })
      assert.match(result.error, /Skills 目标/)
    }
  }))

test('a failed global skills step preserves the host result and only suggests global recovery', () =>
  setup(async ({ dir, repo, send, home }) => {
    dir('repo/.specrune')
    const query = { host: 'codex', verb: 'install', dir: repo, pscope: 1 }
    const cause = '技能安装失败（退出码 1：无法创建目录）'
    const retry = 'specrune skills install --adapter codex --scope global --json'
    const legacy = '重跑：npx specrune-codex@0.18.0 install --scope project --dir ' + repo
    writeFileSync(
      join(home, 'install-failure'),
      cause + '；重跑: ' + retry + '\n安装未完成：技能未安装。' + legacy,
    )
    const { result } = await send('POST host', { ...query, skills: 'global' })
    assert.equal(result.ok, false)
    assert.equal(result.status.installed, true)
    assert.equal(result.steps[0].ok, false)
    assert.match(result.steps[0].step, /Skills=global/)
    for (const { out, err } of [result, result.steps[0]]) {
      assert.match(out, /宿主配置已写入/)
      assert.ok(err.includes(cause))
      assert.ok(err.includes(retry))
      assert.doesNotMatch(err, /npx specrune-codex/)
      assert.match(err, /宿主已安装.*「全局」.*「更新 Skills」/)
    }
    const original = await send('POST host', query)
    assert.doesNotMatch(original.result.err, /npx specrune-codex/)
    assert.ok(original.result.err.includes(retry))
  }))

test(
  'scoped plans keep paths out of npm shell arguments and bind policy and preview',
  { timeout: 20000 },
  () =>
    setup(async ({ dir, send, home }) => {
      const target = dir('repo/A & B')
      dir('repo/A & B/.specrune')
      const log = join(home, 'installer')
      for (const options of [{ skills: 'global' }, {}]) {
        const request = { host: 'codex', verb: 'install', dir: target, pscope: 1, ...options }
        for (const dry of [true, false]) {
          const { result } = await send('POST host', { ...request, ...(dry && { dry: 1 }) })
          assert.equal(result.ok, true, result.error)
          const runs = readFileSync(log, 'utf8').trim().split('\n').map(JSON.parse)
          const { argv, plan, cwd } = runs.findLast((r) => r.plan?.args[0] === 'install')
          assert.deepEqual(argv, [
            '--yes',
            '--package=specrune-codex@0.18.0',
            '--',
            'node',
            'installer.mjs',
          ])
          assert.equal(plan.skills, 'global')
          assert.deepEqual(plan.args, [
            'install',
            '--scope',
            'project',
            '--dir',
            target,
            ...(dry ? ['--dry-run'] : []),
          ])
          assert.equal(existsSync(cwd), false)
        }
      }
    }),
)

test('update status stays available after returning, with UTF-8 offsets', { timeout: 20_000 }, () =>
  setup(async ({ repo, dir, send }) => {
    writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), 'workflow')
    const {
      result: { runId },
    } = await send('POST project/update', { repo })
    assert.ok(runId)
    let offset = 0,
      log = '',
      done = false
    // Cold starts of both update and skills can be slow under parallel builds.
    // The process exit, not elapsed time or receipt of the first line, ends a run.
    const deadline = Date.now() + 15_000
    while (!done && Date.now() < deadline) {
      await wait(75)
      const { result: r } = await send('GET project/update-status', { runId, offset })
      assert.equal(r.error, undefined)
      assert.equal(r.offset, offset + Buffer.byteLength(r.text))
      log += r.text
      offset = r.offset
      done = r.done
      if (done) assert.equal(r.exitCode, 0)
    }
    assert.ok(done, '升级进程未能在时限内结束')
    assert.equal(log, '准备升级\n升级完成\n')
    assert.equal(offset, Buffer.byteLength(log))
    assert.ok(
      (await send('GET project/update-status', { runId }, { roots: [], grants: [] })).result.error,
    )
  }),
)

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
