import { execFileSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parse } from 'yaml'
import { installNode } from './go-node.mjs'
import './build-go-studio.mjs'

const cwd = fileURLToPath(new URL('../../native/', import.meta.url))
const local =
  { darwin: 'macos', win32: 'windows', linux: 'linux' }[process.platform] + '_' + process.arch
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
for (const target of targets) {
  const base = join(cwd, output, name + '-' + version + '-' + target)
  const mac = target.startsWith('macos')
  const app = join(base, name + '.app')
  const bin = mac ? join(app, 'Contents/MacOS') : base
  const resources = mac ? join(app, 'Contents/Resources/workflow') : join(base, 'resources')
  if (!existsSync(bin)) throw Error('未生成桌面程序 ' + bin)
  mkdirSync(resources, { recursive: true })
  cpSync(join(cwd, '.studio'), resources, { recursive: true })
  cpSync(join(shellModule, 'LICENSE'), join(resources, 'runtime/MVDAN_SH_LICENSE'))
  installNode(join(cwd, '.nsgo', 'node'), target, bin, resources)
  if (mac) {
    run('codesign', '--force', '--sign', '-', join(bin, 'wl-node'))
    run('codesign', '--force', '--sign', '-', app)
    run('codesign', '--verify', '--deep', '--strict', app)
  }
  console.log(target, mac ? app : base)
}
