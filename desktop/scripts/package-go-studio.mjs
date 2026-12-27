import { execFileSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parse } from 'yaml'
import { installHosts, localTarget as local } from './go-hosts.mjs'
import { installNode } from './go-node.mjs'
import { buildCodex } from './specrune-codex.mjs'
import './build-go-studio.mjs'

const cwd = fileURLToPath(new URL('../../native/', import.meta.url))
const targets = (process.argv[2] || local).split(',')
if (targets.some((t) => !/^(macos|windows|linux)_(arm64|x64)$/.test(t)))
  throw Error('请使用明确的桌面目标，如 macos_arm64')
const run = (cmd, ...args) => execFileSync(cmd, args, { cwd, stdio: 'inherit' })
const output = 'dist/studio'
const { name, version } = parse(readFileSync(join(cwd, 'nsgo.yaml'), 'utf8'))
run(
  'go',
  'run',
  'github.com/nsgo-dev/nsgo/cmd/nsgo@v0.7.0',
  'build',
  '-id',
  'app.workflowlite.studio',
  '-jobs',
  '1',
  '-installers=false',
  '-output',
  output,
  '-target',
  targets.join(','),
)
const shellModule = execFileSync('go', ['list', '-m', '-f', '{{.Dir}}', 'mvdan.cc/sh/v3'], {
  cwd,
  encoding: 'utf8',
}).trim()
// The OpenCode reader links SQLite into the desktop executable. Collect
// its module notices for the target, including platform-specific imports.
function copyStoreLicenses(target, resources) {
  const [platform, arch] = target.split('_')
  const deps = execFileSync(
    'go',
    ['list', '-deps', '-f', '{{with .Module}}{{.Path}}\t{{.Dir}}{{end}}', 'modernc.org/sqlite'],
    {
      cwd,
      encoding: 'utf8',
      env: {
        ...process.env,
        GOOS: platform === 'macos' ? 'darwin' : platform,
        GOARCH: arch === 'x64' ? 'amd64' : arch,
        CGO_ENABLED: '0',
      },
    },
  )
  for (const row of new Set(deps.trim().split(/\r?\n/))) {
    if (!row) continue
    const [module, dir] = row.split('\t')
    const files = readdirSync(dir).filter((name) => /^(LICENSE|NOTICE|COPYRIGHT)\b/i.test(name))
    if (!files.length) throw Error('缺少依赖许可证 ' + module)
    const dest = join(resources, 'runtime/licenses', module)
    mkdirSync(dest, { recursive: true })
    for (const name of files) cpSync(join(dir, name), join(dest, name))
  }
}
for (const target of targets) {
  const base = join(cwd, output, name + '-' + version + '-' + target)
  const mac = target.startsWith('macos')
  const app = join(base, name + '.app')
  const bin = mac ? join(app, 'Contents/MacOS') : base
  const resources = mac ? join(app, 'Contents/Resources/workflow') : join(base, 'resources')
  if (!existsSync(bin)) throw Error('未生成桌面程序 ' + bin)
  mkdirSync(resources, { recursive: true })
  // The development stage contains the build machine's Goal executable.
  // Never ship it to a different architecture (or to Windows).
  const stage = join(cwd, '.studio')
  cpSync(stage, resources, {
    recursive: true,
    filter: (path) =>
      path !== join(stage, 'panel/hostkit') &&
      (target === local || path !== join(stage, 'panel/vendor/codex/native')),
  })
  // Replace the whole kit, including when rebuilding locally without the
  // optional receipt archives. Merging directories can retain stale files.
  await installHosts(target, join(resources, 'panel'))
  if (target !== local) {
    const [os, arch] = target.split('_')
    const platform = { macos: 'darwin', linux: 'linux', windows: 'win32' }[os]
    await buildCodex(join(resources, 'panel/vendor/codex'), platform + '-' + arch)
  }
  cpSync(join(shellModule, 'LICENSE'), join(resources, 'runtime/MVDAN_SH_LICENSE'))
  copyStoreLicenses(target, resources)
  installNode(join(cwd, '.nsgo', 'node'), target, bin, resources)
  if (mac) {
    run('codesign', '--force', '--sign', '-', join(bin, 'wl-node'))
    run('codesign', '--force', '--sign', '-', app)
    run('codesign', '--verify', '--deep', '--strict', app)
  }
  console.log(target, mac ? app : base)
}
