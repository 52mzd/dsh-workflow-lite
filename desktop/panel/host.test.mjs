import assert from 'node:assert/strict'
import { spawn, execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { once } from 'node:events'
import {
  copyFileSync,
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
import { hostDiagnostic, hostGoalStatus } from './subprocess.mjs'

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
    writeFileSync(cmd, '@node "%~dp0node_modules\\' + name + '\\bin\\' + name + '.js" %*')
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
    if (!plan && fs.existsSync(process.env.HOME+'/no-global')) {
      console.log(JSON.stringify({scope:'global',installed:false,files:[]}))
      return
    }
    const projectCheck=plan?.args[0]==='status' && plan.args.includes('project')
    console.log(JSON.stringify({scope:projectCheck?'project':'global',installed:!(projectCheck && plan.pkg.startsWith('specrune-opencode@')),files:[]}))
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
    TMPDIR: tmp,
    TMP: tmp,
    TEMP: tmp,
    SPECRUNE_BIN_APP: executable,
    GIT_CONFIG_NOSYSTEM: '1',
    LANG: 'en_US.UTF-8',
  }
  for (const key of ['SystemRoot', 'COMSPEC', 'PATHEXT', 'WINDIR'])
    if (process.env[key]) env[key] = process.env[key]
  if (real) env.SPECRUNE_NO_UPDATE = '1'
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
    await run({ env, cwd, home, repo, dir, send, granted, unsafe, git, disconnect, executable })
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

test('installer diagnostics are bounded and do not reveal registry credentials or local paths', () => {
  const message = hostDiagnostic(
    [
      '\x1b[31mEACCES\x1b[0m /Users/Private Name/.npmrc',
      'C:\\Users\\Private Name\\.codex\\config.toml',
      'https://name:secret@example.invalid?key=secret',
      "https://user:private,other!$&'()*+;=more@example.invalid/auth EIO",
      'ssh://user:private,part@host.invalid',
      '--password "private,quoted value"',
      '--password "first\\\"private,quoted value" EPIPE',
      'Authorization: Bearer secret',
      'api_key = secret',
      '--token secret',
      '--credential "my secret value"',
      '请在 /hooks 中查看',
      '/hooks/private/secret',
      'npm_0123456789abcdef',
      'x'.repeat(4000),
    ].join('\n'),
  )
  assert.match(message, /EACCES/)
  assert.match(message, /EIO/)
  assert.match(message, /EPIPE/)
  assert.match(message, /\/hooks 中查看/)
  assert.doesNotMatch(message, /private|secret|other|more|part|\.invalid|0123456789abcdef|\x1b/i)
  assert.ok(message.length <= 1600)
})

// Exercise both real installers when their offline archives are available.
// The CLI stub handles only shared Skills. A previous CLI is never needed
// once the old adapter has written its own manifest and files.
const previousKit = {
  version: '0.18.1-local.16',
  packages: {
    'specrune-pi':
      'sha512-pEIWQH5PHjmhiGb6st5FSDROFfE+S4xVKa+huCuH6b037/mDI2yREJhpVUvzPrPzCJH5xXeUBoOfqfpkgQ+iUQ==',
    'specrune-opencode':
      'sha512-x+iAGMOmPKfFyy72EQrAqKJ00LXpLPbICMlDqcVsPimRH1QKAMOsutdLvfLusDM3GISDBOvjsGA/AJtzJ7uPVw==',
  },
}
const { receipts } = JSON.parse(
  readFileSync(new URL('../../native/internal/hostkit/packages.json', import.meta.url), 'utf8'),
)
const archives = fileURLToPath(new URL('../../native/.nsgo/hosts/', import.meta.url))
for (const host of ['pi', 'opencode']) {
  for (const scope of ['global', 'project']) {
    const name = 'specrune-' + host
    const archive = ({ version }) => join(archives, version, name + '-' + version + '.tgz')
    const skip = !existsSync(archive(previousKit)) || !existsSync(archive(receipts))
    test(
      `${host} ${scope} validates local.16 before upgrade or removal`,
      { skip, timeout: 20000 },
      () =>
        setup(async ({ repo, dir, home, send, executable }) => {
          const published = { version: '0.18.0', cli: join(home, 'published-cli') }
          function tools(lock, cli) {
            const input = readFileSync(archive(lock))
            const digest = 'sha512-' + createHash('sha512').update(input).digest('base64')
            assert.equal(digest, lock.packages[name])
            const cwd = dir(lock.version)
            execFileSync('tar', ['-xzf', '-'], { input, cwd })
            const packages = { [host]: join(cwd, 'package') }
            return { source: 'local', version: lock.version, cli, published, packages }
          }
          const previous = tools(
            previousKit,
            join(home, process.platform === 'win32' ? 'private-cli.cmd' : 'private-cli'),
          )
          copyFileSync(executable, previous.cli)
          const current = tools(receipts, executable)
          current.previousReceipt = { version: previous.version, cli: previous.cli }
          const project = scope === 'project'
          const query = project ? { host, dir: repo, pscope: 1 } : { host }
          writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), 'workflow')
          const root = project
            ? join(repo, '.' + host)
            : join(home, host === 'pi' ? '.pi/agent' : '.config/opencode')
          const path = project
            ? join(repo, '.specrune/.state/plugins', host + '.json')
            : join(root, 'specrune-install.json')
          const goal = join(root, 'skills/specrune-goal/SKILL.md')
          const status = async () =>
            (await send('GET hosts', query, { kit: current })).result.hosts[0]
          const change = async (kit, verb, options = {}, ok = true) => {
            const args = {
              ...query,
              verb,
              skills: verb === 'install' ? 'global' : 'none',
              ...options,
            }
            const { result } = await send('POST host', args, { kit })
            assert.doesNotMatch(JSON.stringify(result), /private-cli/)
            assert.equal(result.ok, ok, result.err || result.error)
            return result.status
          }
          await change(previous, 'install')
          const row = await status()
          assert.equal(row.installedVersion, previous.version, row.error)
          assert.equal(row.receiptInstalled, false)
          assert.equal(row.previousReceiptInstalled, true)
          await change({ ...current, previousReceipt: undefined }, 'install', { dry: 1 }, false)
          await change(current, 'uninstall', { dry: 1 })
          const removed = await change(current, 'uninstall')
          assert.equal(removed.previousReceiptInstalled, undefined)
          assert.ok(!existsSync(path) && !existsSync(goal))
          await change(previous, 'install')
          rmSync(previous.cli)
          const original = readFileSync(path, 'utf8')
          const contents = readFileSync(goal, 'utf8')
          const state = JSON.parse(original)
          const entry = join(root, state.files[0].path)
          const source = readFileSync(entry, 'utf8')
          assert.equal(source.includes(JSON.stringify(previous.cli)), !project)
          await change(current, 'install', { dry: 1 })
          assert.equal(readFileSync(path, 'utf8'), original)
          writeFileSync(goal, 'user changes')
          assert.equal((await status()).previousReceiptInstalled, false)
          await change(current, 'install', {}, false)
          assert.equal(readFileSync(goal, 'utf8'), 'user changes')
          const edited = structuredClone(state)
          edited.files.find((file) => file.path.endsWith('/SKILL.md')).sha256 = createHash('sha256')
            .update('user changes')
            .digest('hex')
          for (const invalid of [
            edited,
            { ...state, cliPath: current.cli },
            { ...state, version: '0.18.1-local.17' },
          ]) {
            writeFileSync(path, JSON.stringify(invalid))
            assert.ok((await status()).error)
            await change(current, 'install', { dry: 1 }, false)
            await change(current, 'uninstall', { force: 1 }, false)
            assert.equal(readFileSync(entry, 'utf8'), source)
            assert.equal(readFileSync(goal, 'utf8'), 'user changes')
          }
          writeFileSync(path, original)
          writeFileSync(goal, contents)
          const upgraded = await change(current, 'install')
          assert.equal(upgraded.installedVersion, current.version)
          assert.equal(upgraded.receiptInstalled, true)
          assert.equal(upgraded.previousReceiptInstalled, undefined)
          assert.equal(JSON.parse(readFileSync(path)).cliPath, current.cli)
          assert.equal(readFileSync(entry, 'utf8').includes(JSON.stringify(current.cli)), !project)
          assert.notEqual(readFileSync(goal, 'utf8'), contents)
          await change(current, 'uninstall')
        }),
    )
  }
}

test(
  'one local adapter can time out and retry without delaying another host',
  { timeout: 15000 },
  () =>
    setup(async ({ repo, dir, home, send, unsafe }) => {
      dir('repo/.specrune')
      const kit = { source: 'local', cli: process.execPath, version: '0.18.0', packages: {} }
      for (const name of ['pi', 'opencode']) {
        const root = dir(name)
        kit.packages[name] = root
        const meta = { name: 'specrune-' + name, version: kit.version }
        writeFileSync(join(root, 'package.json'), JSON.stringify(meta))
        writeFileSync(
          join(dir(name + '/src'), 'install.mjs'),
          'export const adapter=' +
            JSON.stringify({ name, packageName: meta.name, version: meta.version }),
        )
        writeFileSync(
          join(dir(name + '/lib'), 'installer-core.mjs'),
          [
            "import {existsSync} from 'node:fs'",
            'export const INSTALLER_CORE_VERSION=1',
            'export const createInstaller=adapter=>({main: async args=>{',
            " if (args[0]==='status') console.error('ordinary adapter warning')",
            " if (adapter.name==='pi' && !existsSync(process.env.HOME+'/retry')) await new Promise(r=>setTimeout(r,30000))",
            " console.log(JSON.stringify({installed:true,scope:args[2],version:'0.17.2'}))",
            ' return 0 }})',
          ].join('\n'),
        )
      }
      for (const fields of [
        { host: 'other' },
        { host: 'pi', codex: 1 },
        { host: 'opencode', dir: repo },
        { host: 'pi', extra: '1' },
      ])
        assert.ok((await send('GET hosts', fields, { kit })).result.error)
      assert.ok((await send('GET hosts', { host: 'pi' })).result.error)
      assert.ok(
        (await send('GET hosts', { host: 'pi' }, { kit: { ...kit, source: 'online' } })).result
          .error,
      )
      const link = process.platform === 'win32' ? 'junction' : 'dir'
      symlinkSync(unsafe, join(repo, '.pi'), link)
      let finished = false
      const slow = send('GET hosts', { host: 'pi' }, { kit }).then((reply) => {
        finished = true
        return reply
      })
      const fast = await send('GET hosts', { host: 'opencode', dir: repo, pscope: 1 }, { kit })
      assert.equal(finished, false)
      assert.deepEqual(
        fast.result.hosts.map((h) => [h.host, h.scope, h.localVersion, h.installedVersion]),
        [
          ['opencode', 'project', '0.18.0', '0.17.2'],
          ['opencode', 'global', '0.18.0', '0.17.2'],
        ],
      )
      const selected = { host: 'opencode', dir: repo, pscope: 1 }
      const install = { ...selected, verb: 'install', skills: 'global' }
      const preview = await send('POST host', { ...install, dry: 1 }, { kit })
      assert.equal(preview.result.ok, true, preview.result.error)
      const apply = await send('POST host', install, { kit })
      assert.equal(apply.result.ok, true, apply.result.error)
      assert.equal(apply.result.status.installed, true)
      for (const host of ['pi', 'opencode']) {
        if (host === 'opencode') symlinkSync(unsafe, join(repo, '.agents'), link)
        const read = await send('GET hosts', { ...selected, host }, { kit })
        assert.match(read.result.error, /目录未授权/)
        for (const options of [{ dry: 1 }, {}]) {
          const blocked = await send('POST host', { ...install, host, ...options }, { kit })
          assert.match(blocked.result.error, /目录未授权/)
        }
      }
      const row = (await slow).result.hosts[0]
      assert.match(row.error, /超时/)
      assert.equal(row.localVersion, '0.18.0')
      assert.equal(row.installedVersion, undefined)
      writeFileSync(join(home, 'retry'), '')
      const retried = await send('GET hosts', { host: 'pi' }, { kit })
      assert.equal(retried.result.hosts.length, 1)
      assert.equal(retried.result.hosts[0].installedVersion, '0.17.2')
    }),
)

test('host management only runs on request, exact version and dry-run in an isolated directory', () =>
  setup(async ({ repo, dir, send, home }) => {
    const log = join(home, 'installer')
    dir('repo/.specrune')
    await send('GET projects')
    await send('GET version')
    assert.equal(existsSync(log), false)
    writeFileSync(join(repo, '.npmrc'), 'ignore-scripts=false\n')
    const dry = await send('POST host', { host: 'pi', verb: 'install', dry: 1 })
    assert.equal(dry.result.ok, true, JSON.stringify(dry.result))
    const record = JSON.parse(readFileSync(log, 'utf8'))
    assert.equal(record.scripts, 'true')
    assert.notEqual(record.cwd, repo)
    assert.deepEqual(record.argv, [
      '--yes',
      '--package=specrune-pi@0.18.0',
      '--',
      'node',
      'installer.mjs',
    ])
    assert.deepEqual(record.plan.args, ['install', '--scope', 'global', '--dry-run'])
    assert.equal(record.plan.skills, 'global')
    const status = await send('GET hosts', { dir: repo })
    assert.equal(status.result.hosts.filter((h) => h.installed).length, 2)
  }))

test('retired host is absent in legacy lists and rejected before touching existing files', () =>
  setup(async ({ home, repo, dir, send }) => {
    dir('repo/.specrune')
    const paths = ['home', 'repo'].map((name) => join(dir(name + '/.claude'), 'settings.json'))
    for (const file of paths) writeFileSync(file, 'keep')
    const host = 'claude'
    for (const [route, query] of [
      ['GET hosts', { host }],
      ['POST project/init', { dir: repo, developer: 'tester', platforms: 'pi,claude' }],
      ['POST skills', { host, verb: 'install', scope: 'global' }],
      ['POST host', { host, verb: 'install' }],
      ['POST host', { host, verb: 'uninstall', dir: repo, pscope: 1 }],
    ])
      assert.ok((await send(route, query)).result.error, route)
    for (const log of ['installer', 'skills']) assert.equal(existsSync(join(home, log)), false)
    const inspected = await send('GET project/inspect', { dir: repo })
    assert.equal(Object.hasOwn(inspected.result.platforms, host), false)
    const list = await send('GET projects')
    const project = list.result.projects.find((item) => item.dir === repo)
    assert.equal(Object.hasOwn(project.platforms, host), false)
    const { result } = await send('GET hosts', { dir: repo, pscope: 1, codex: 1 })
    assert.deepEqual(
      new Set(result.hosts.map((row) => row.host)),
      new Set(['pi', 'opencode', 'codex']),
    )
    assert.doesNotMatch(readFileSync(join(home, 'installer'), 'utf8'), /specrune-claude/)
    for (const file of paths) assert.equal(readFileSync(file, 'utf8'), 'keep')
  }))

test('project status uses the pinned installer even if a local OpenCode directory remains', () =>
  setup(async ({ repo, dir, send, home }) => {
    dir('repo/.specrune')
    dir('repo/.opencode/skills/keep')
    const { result } = await send('GET hosts', { dir: repo, pscope: 1 })
    const project = result.hosts.filter((row) => row.dir === repo)
    assert.equal(project.length, 3)
    assert.equal(project.find((row) => row.host === 'opencode').installed, false)
    assert.ok(project.every((row) => row.scope === 'project' && row.manageable && !row.error))
    assert.equal(result.hosts.filter((row) => !row.dir && row.installed).length, 2)
    const runs = readFileSync(join(home, 'installer'), 'utf8').trim().split('\n').map(JSON.parse)
    const check = runs.find((run) => run.plan?.pkg === 'specrune-opencode@0.18.0')
    assert.deepEqual(check.plan.args, ['status', '--scope', 'project', '--dir', repo, '--json'])
    assert.equal(check.argv.includes(repo), false)
    assert.equal(existsSync(check.cwd), false)
    assert.ok((await send('GET hosts', { pscope: 1 })).result.error)
  }))

test('Codex uses the bundled adapter in both scopes and keeps legacy lists project-only', () =>
  setup(async ({ repo, dir, send, home }) => {
    dir('repo/.specrune')
    const noProject = { roots: [], active: '' }
    const global = {
      host: 'codex',
      dir: '',
      scope: 'global',
      manageable: true,
      installed: false,
      localVersion: '0.14.0-goal.1',
      hookPlugin: 'missing',
      goal: {
        supported:
          ['darwin', 'linux'].includes(process.platform) && ['arm64', 'x64'].includes(process.arch),
        installed: false,
        hook: false,
      },
    }
    const status = await send('GET hosts', { codex: 1 }, noProject)
    assert.deepEqual(
      status.result.hosts.filter((h) => h.host === 'codex'),
      [global],
    )
    const combined = await send('GET hosts', { dir: repo, pscope: 1, codex: 1 })
    assert.equal(combined.result.hosts.length, 6)
    assert.deepEqual(
      combined.result.hosts.filter((h) => h.host === 'codex' && !h.dir),
      [global],
    )
    const project = combined.result.hosts.find((h) => h.host === 'codex' && h.dir)
    assert.equal(project.localVersion, global.localVersion)
    assert.equal(project.goal.supported, global.goal.supported)
    const legacy = await send('GET hosts', { dir: repo })
    assert.deepEqual(
      legacy.result.hosts.filter((h) => h.host === 'codex'),
      [project],
    )
    assert.doesNotMatch(readFileSync(join(home, 'installer'), 'utf8'), /specrune-codex/)
    assert.equal(existsSync(join(home, '.codex')), false)
    assert.equal(existsSync(join(repo, '.codex')), false)
  }))

test(
  'Codex previews and installs a project from the app with no npm calls',
  { timeout: 15000 },
  () =>
    setup(async ({ repo, dir, send, home }) => {
      writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), '流程')
      const local = await send('GET hosts', { dir: repo, pscope: 1, codex: 'local' })
      assert.deepEqual(
        local.result.hosts.map(({ host, scope }) => [host, scope]),
        [
          ['codex', 'project'],
          ['codex', 'global'],
        ],
      )
      writeFileSync(join(repo, '.npmrc'), 'ignore-scripts=false\n')
      const request = { host: 'codex', dir: repo, verb: 'install' }
      const preview = (await send('POST host', { ...request, dry: 1 })).result
      assert.equal(preview.ok, true, JSON.stringify(preview))
      assert.match(preview.steps[0].step, /^specrune-codex@0.14.0-goal.1 install --scope project /)
      assert.equal(existsSync(join(repo, '.codex')), false)
      const installed = (await send('POST host', { ...request, pscope: 1, skills: 'global' }))
        .result
      assert.equal(installed.ok, true, JSON.stringify(installed))
      assert.equal(installed.status.installed, true)
      const goal = installed.status.goal
      assert.equal(goal.installed, goal.supported)
      assert.equal(goal.hook, goal.supported)
      const hooks = JSON.parse(readFileSync(join(repo, '.codex/hooks.json'))).hooks
      assert.equal(Object.keys(hooks).length, goal.supported ? 4 : 3)
      for (const dry of [true, false]) {
        const result = (
          await send('POST host', {
            ...request,
            verb: 'uninstall',
            force: 1,
            ...(dry && { dry: 1 }),
          })
        ).result
        assert.equal(result.ok, true, JSON.stringify(result))
        assert.ok(
          result.steps[0].step.endsWith(
            dry ? '--force --dry-run Skills=none' : '--force Skills=none',
          ),
        )
        assert.equal(existsSync(join(repo, '.codex/hooks.json')), dry)
      }
      assert.equal(existsSync(join(home, 'installer')), false)
    }),
)

test('a long project preview keeps the beginning and end of its file plan', () =>
  setup(async ({ dir, send }) => {
    const repo = dir('repo/' + ('private-' + 'a'.repeat(150) + '/').repeat(4))
    mkdirSync(join(repo, '.specrune'))
    writeFileSync(join(repo, '.specrune/workflow.md'), '流程')
    const request = { host: 'codex', dir: repo, verb: 'install', dry: 1 }
    const { result } = await send('POST host', request)
    assert.equal(result.ok, true, result.err)
    assert.match(result.out, /^\[dry-run\] specrune CLI:/)
    assert.ok(result.out.includes(join(repo, '.specrune/.state/plugins/codex.json')))
    assert.ok(result.out.length > 4000)
  }))

test('a corrupt installed manifest is a retryable error without leaking its contents', () =>
  setup(async ({ dir, repo, send }) => {
    writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), '流程')
    const status = async () => {
      const { result } = await send('GET hosts', { dir: repo, pscope: 1, codex: 'local' })
      const [project, global] = result.hosts
      assert.equal(global.error, undefined)
      return project
    }
    const empty = await status()
    assert.equal(empty.installed, false)
    assert.equal(empty.error, undefined)
    const { result } = await send('POST host', { host: 'codex', dir: repo, verb: 'install' })
    assert.equal(result.ok, true, result.err)
    const manifest = join(repo, '.specrune/.state/plugins/codex.json')
    const original = readFileSync(manifest, 'utf8')
    for (const broken of ['{"files":null}', 'PRIVATE_CONFIG is not JSON']) {
      writeFileSync(manifest, broken)
      const project = await status()
      assert.match(project.error, /安装清单/)
      assert.doesNotMatch(JSON.stringify(project), /PRIVATE/)
      assert.equal(project.installedVersion, undefined)
      assert.equal(readFileSync(manifest, 'utf8'), broken)
    }
    writeFileSync(manifest, original)
    const restored = await status()
    assert.equal(restored.installed, true)
    assert.equal(restored.installedVersion, JSON.parse(original).version)
    assert.equal(restored.error, undefined)
  }))

test('unverifiable versions on an installed project are omitted', () =>
  setup(async ({ dir, repo, send }) => {
    writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), '流程')
    const { result } = await send('POST host', { host: 'codex', dir: repo, verb: 'install' })
    assert.equal(result.ok, true, result.err)
    const manifest = join(repo, '.specrune/.state/plugins/codex.json')
    const state = JSON.parse(readFileSync(manifest, 'utf8'))
    for (const version of ['1.2.3-..', '1.2.3-01', '01.2.3', '1.2.3+build..1', undefined]) {
      writeFileSync(manifest, JSON.stringify({ ...state, version }))
      const reply = await send('GET hosts', { dir: repo, pscope: 1, codex: 'local' })
      const [project] = reply.result.hosts
      assert.equal(project.error, undefined)
      assert.equal(project.installed, true)
      assert.equal(project.installedVersion, undefined)
    }
  }))

const brokenJSON =
  '{"hooks":{"PreToolUse":[{"hooks":[{"env":{"OPENAI_API_KEY":  PRIVATE_CREDENTIAL_123}}]}]}}'

for (const source of ['hooks.json', 'skills/specrune-goal/.install.json']) {
  test('project Codex checks and changes keep malformed ' + source + ' out of replies', () =>
    setup(async ({ dir, repo, send }) => {
      writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), '流程')
      const skill = dir('repo/.codex/skills/specrune-goal')
      writeFileSync(join(skill, '.install.json'), '{"version":2,"files":{},"original":{}}')
      const file = join(repo, '.codex', source)
      writeFileSync(file, brokenJSON)
      const request = { host: 'codex', dir: repo, pscope: 1 }
      const reply = await send('GET hosts', { dir: repo, pscope: 1, codex: 'local' })
      assert.doesNotMatch(JSON.stringify(reply), /PRIVATE|API_KEY/)
      const [project, global] = reply.result.hosts
      assert.match(project.error || project.goal?.error, /hooks\.json|\.install\.json/)
      assert.equal(global.error, undefined)
      for (const verb of ['install', 'uninstall']) {
        for (const opts of [{ dry: 1 }, {}]) {
          const { result } = await send('POST host', { ...request, verb, ...opts })
          assert.doesNotMatch(JSON.stringify(result), /PRIVATE|API_KEY/)
          assert.equal(result.ok, false)
          assert.match(result.err, /hooks\.json|\.install\.json/)
          assert.equal(readFileSync(file, 'utf8'), brokenJSON)
        }
      }
      assert.equal(existsSync(join(repo, '.codex/agents')), false)
    }),
  )
}

test('a Codex preview cannot expose an invalid hooks file even without a Goal manifest', () =>
  setup(async ({ dir, repo, send }) => {
    writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), '流程')
    writeFileSync(join(dir('repo/.codex'), 'hooks.json'), brokenJSON)
    const { result } = await send('POST host', {
      host: 'codex',
      dir: repo,
      verb: 'install',
      dry: 1,
    })
    assert.doesNotMatch(JSON.stringify(result), /PRIVATE|API_KEY/)
    assert.match(result.err, /hooks\.json/)
    assert.equal(result.ok, false)
  }))

test('a parser failure in a Goal runtime record is distinct from an active Goal', () =>
  setup(async ({ dir, repo, send }) => {
    writeFileSync(join(dir('repo/.specrune'), 'workflow.md'), '流程')
    const record = join(dir('repo/.specrune/.runtime/codex-goal'), 'session.json')
    const preview = async () =>
      (await send('POST host', { host: 'codex', dir: repo, verb: 'install', dry: 1 })).result
    writeFileSync(record, brokenJSON)
    const rejected = await preview()
    assert.doesNotMatch(JSON.stringify(rejected), /PRIVATE|API_KEY/)
    assert.match(rejected.err, /Goal.*运行记录/)
    writeFileSync(record, '{"phase":"running"}')
    assert.match((await preview()).err, /活动.*Goal/)
  }))

test('installer parser diagnostics never quote private JSON fragments', () => {
  for (const message of [
    '保存 settings.json 失败：Unexpected token \'P\', ...":  PRIVATE_CR"... is not valid JSON',
    'hooks.json: 不是合法 JSON: Unexpected token P in JSON at position 17',
    '技能安装返回的 JSON 解析失败（Unexpected token \'P\', ..."x":\n PRIVATE_CR..."）',
    'SyntaxError: JSON.parse: unexpected character PRIVATE_CR at line 1 column 4',
  ]) {
    const reason = hostDiagnostic(message)
    assert.doesNotMatch(reason, /PRIVATE|Unexpected token/)
    assert.match(reason, /JSON/)
  }
  assert.match(hostDiagnostic('EACCES settings.json 无法读取'), /EACCES/)
})

test('Goal status only exposes known fields and still diagnoses non-JSON failures', () => {
  const goal = { supported: true, installed: false, hook: true }
  const secret = 'PRIVATE_CONFIG'
  assert.deepEqual(
    hostGoalStatus({ ...goal, extra: secret, runtime: secret, error: 'EACCES /home/' + secret }),
    {
      ...goal,
      error: 'EACCES [本地路径]',
    },
  )
  const invalid = hostGoalStatus({
    ...goal,
    error: 'Unexpected token P, "PRIVATE_CONFIG" is not valid JSON',
  })
  assert.doesNotMatch(invalid.error, /PRIVATE/)
  assert.match(invalid.error, /JSON/)
  assert.equal(hostGoalStatus({ ...goal, runtime: 'python' }).runtime, 'python')
})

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
    for (const host of ['pi', 'opencode']) {
      for (const force of [0, 1]) {
        writeFileSync(log, '')
        const input = {
          host,
          verb: 'uninstall',
          force,
          ...(host === 'pi' ? { dir: repo, pscope: 1 } : {}),
        }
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

test('global skills show extra roots during preview and install, rejecting malformed roots', () =>
  setup(async ({ send, home }) => {
    const query = { host: 'pi', scope: 'global', verb: 'install' }
    const extras = join(home, 'extra-roots.json')
    const root = home + '/.pi/agent/skills'
    writeFileSync(extras, JSON.stringify([{ adapter: 'pi', root, mode: 'symlink' }]))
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
    writeFileSync(join(home, 'no-global'), '')
    const query = { host: 'pi', verb: 'install', dir: repo, pscope: 1 }
    const cause = '技能安装失败（退出码 1：无法创建目录）'
    const retry = 'specrune skills install --adapter pi --scope global --json'
    const legacy = '重跑：npx specrune-pi@0.18.0 install --scope project --dir ' + repo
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
      assert.doesNotMatch(err, /npx specrune-pi/)
      assert.match(err, /宿主已安装.*「全局」.*「更新 Skills」/)
    }
    const original = await send('POST host', query)
    assert.doesNotMatch(original.result.err, /npx specrune-pi/)
    assert.ok(original.result.err.includes(retry))
  }))

test(
  'scoped plans keep paths out of npm shell arguments and bind policy and preview',
  { timeout: 20000 },
  () =>
    setup(async ({ dir, send, home }) => {
      writeFileSync(join(home, 'no-global'), '')
      const target = dir('repo/A & B')
      dir('repo/A & B/.specrune')
      const log = join(home, 'installer')
      for (const options of [{ skills: 'global' }, {}]) {
        const request = { host: 'pi', verb: 'install', dir: target, pscope: 1, ...options }
        for (const dry of [true, false]) {
          const { result } = await send('POST host', { ...request, ...(dry && { dry: 1 }) })
          assert.equal(result.ok, true, result.error)
          const runs = readFileSync(log, 'utf8').trim().split('\n').map(JSON.parse)
          const { argv, plan, cwd } = runs.findLast((r) => r.plan?.args[0] === 'install')
          assert.deepEqual(argv, [
            '--yes',
            '--package=specrune-pi@0.18.0',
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
      async ({ repo, send, executable, env }) => {
        await send('POST project/gitinit', { dir: repo })
        const init = await send('POST project/init', { dir: repo, developer: 'tester' })
        assert.ok(init.result.ok, JSON.stringify(init))
        // A fresh project may have no bootstrap task.
        const title = 'Panel verification'
        const description = 'Read the initialized panel task.'
        execFileSync(
          executable,
          [
            'task',
            'create',
            title,
            '--slug',
            'panel-verification',
            '--description',
            description,
            '--no-start',
          ],
          { cwd: repo, env, stdio: 'pipe' },
        )
        const list = await send('GET tasks', { repo })
        const task = list.result.tasks.find((row) => row.title === title)
        assert.ok(task)
        const detail = await send('GET task', { repo, ref: task.dir })
        assert.equal(detail.result.dir, task.dir)
        assert.ok(detail.result.docs.prd.content.includes(description))
        const check = await send('GET project/update-check', { repo })
        assert.equal(check.result.status, 'latest')
      },
      { real: true },
    ))
