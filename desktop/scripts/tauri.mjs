// Bundle the current platform's official Node distribution as a private Tauri
// sidecar. A source checkout can build/test the Rust crate without this binary.
import { spawnSync, execFileSync } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, realpathSync } from 'node:fs'
import { resolve, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
const dir = fileURLToPath(new URL('../', import.meta.url))
const args = process.argv.slice(2)
if (args[0] === 'build') {
  const exe = realpathSync(process.execPath),
    bin = dirname(exe)
  const host = execFileSync('rustc', ['-vV'], { encoding: 'utf8' })
    .match(/^host: (.+)$/m)?.[1]
    ?.trim()
  if (!host || Number(process.versions.node.split('.')[0]) < 24)
    throw Error('请使用 Node 24+ 和当前平台的 Rust stable 构建。')
  const license = [
    resolve(bin, 'LICENSE'),
    resolve(bin, '../LICENSE'),
    resolve(bin, '../LICENSE.txt'),
    resolve(bin, 'LICENSE.txt'),
  ].find(existsSync)
  if (!license) throw Error('请使用附带 LICENSE 的官方 Node.js 发行包构建桌面应用。')
  const output = resolve(dir, 'src-tauri/binaries')
  mkdirSync(output, { recursive: true })
  mkdirSync(resolve(dir, 'runtime'), { recursive: true })
  copyFileSync(license, resolve(dir, 'runtime/NODE_LICENSE'))
  copyFileSync(
    exe,
    resolve(output, 'wl-node-' + host + (process.platform === 'win32' ? '.exe' : '')),
  )
  args.splice(1, 0, '--config', JSON.stringify({ bundle: { externalBin: ['binaries/wl-node'] } }))
}
const child = spawnSync(
  process.execPath,
  [resolve(dir, 'node_modules/@tauri-apps/cli/tauri.js'), ...args],
  { cwd: dir, stdio: 'inherit' },
)
if (child.error) throw child.error
process.exitCode = child.status ?? 1
