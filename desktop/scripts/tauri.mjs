// Bundle the current platform's official Node distribution as a private Tauri
// sidecar. A source checkout can build/test the Rust crate without this binary.
import { spawnSync, execFileSync } from 'node:child_process'
import { copyFileSync, mkdirSync } from 'node:fs'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { nodeRuntime } from './node-runtime.mjs'
const dir = fileURLToPath(new URL('../', import.meta.url))
const args = process.argv.slice(2)
if (args[0] === 'build') {
  const { exe, license } = nodeRuntime()
  const host = execFileSync('rustc', ['-vV'], { encoding: 'utf8' })
    .match(/^host: (.+)$/m)?.[1]
    ?.trim()
  if (!host || Number(process.versions.node.split('.')[0]) < 24)
    throw Error('请使用 Node 24+ 和当前平台的 Rust stable 构建。')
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
