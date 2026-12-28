// The build and native installer use the same reviewed registry pins. Ship
// archives intact so an offline installation can verify them again before use.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import {
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const { version, pnpmVersion, dsh, packages, receipts } = JSON.parse(
  readFileSync(new URL('../../native/internal/hostkit/packages.json', import.meta.url), 'utf8'),
)
const caches = fileURLToPath(new URL('../../native/.nsgo/hosts/', import.meta.url))
const cache = join(caches, version)
const integrity = (bytes) => 'sha512-' + createHash('sha512').update(bytes).digest('base64')

function cliName(target) {
  if (!/^(macos|windows|linux)_(arm64|x64)$/.test(target)) throw Error('不支持的宿主目标 ' + target)
  return 'specrune-' + target.replace('macos', 'darwin').replace('_', '-')
}

export function hostArchives(target) {
  const names = ['specrune-codex', 'specrune-opencode', 'specrune-pi', cliName(target)]
  names.push(...Object.keys(dsh), 'pnpm')
  for (const name of names) {
    if (!packages[name]) throw Error('缺少宿主校验值 ' + name)
  }
  return names
}

function receiptNames(target) {
  const names = ['specrune-pi', 'specrune-opencode', cliName(target)]
  // The shared Goal drivers ship separately from the published installers
  // and the two DSH bridge packages. Windows keeps its manual workflow.
  if (!target.startsWith('windows_')) names.push('specrune', 'specrune-codex', 'specrune-dsh-host')
  return names
}

// This release is local only. The absence of an optional cache selects the
// published release. An explicit source or a partial cache must never do so.
export function receiptArchives(target, source = process.env.WL_SPECRUNE_RECEIPT_PACKAGES) {
  const dir = source ?? join(caches, receipts.version)
  const info = dir && lstatSync(dir, { throwIfNoEntry: false })
  if (!info && source === undefined) return
  if (!info || !info.isDirectory()) throw Error('找不到指定的 SpecRune 回执包目录')
  const archives = new Map()
  for (const name of receiptNames(target)) {
    const file = join(dir, name + '-' + receipts.version + '.tgz')
    const stat = lstatSync(file, { throwIfNoEntry: false })
    if (!stat?.isFile() || stat.size > 8 << 20) throw Error('缺少有效的离线回执包 ' + name)
    const bytes = readFileSync(file)
    if (integrity(bytes) !== receipts.packages[name]) throw Error('离线回执包校验失败 ' + name)
    archives.set(name, bytes)
  }
  return archives
}

const cachedFile = (name) => {
  const pin = name === 'pnpm' ? pnpmVersion : dsh[name]?.version
  return name + (pin ? '-' + pin : '') + '.tgz'
}

export async function installHosts(target, panel) {
  const names = hostArchives(target)
  const local = receiptArchives(target)
  mkdirSync(cache, { recursive: true })
  mkdirSync(panel, { recursive: true })
  const dest = mkdtempSync(join(panel, '.hostkit-'))
  try {
    if (local) {
      mkdirSync(join(dest, 'receipts'))
      for (const [name, bytes] of local) writeFileSync(join(dest, 'receipts', name + '.tgz'), bytes)
      writeFileSync(join(dest, 'receipt-version'), receipts.version)
    }
    for (const name of names) {
      const file = cachedFile(name)
      const src = join(cache, file)
      const cached = existsSync(src)
      let bytes
      if (cached) bytes = readFileSync(src)
      else {
        const pin = name === 'pnpm' ? pnpmVersion : version
        const url = dsh[name]
          ? 'https://codeload.github.com/SpecRune/SpecRune/tar.gz/' + dsh[name].commit
          : 'https://registry.npmjs.org/' + name + '/-/' + name + '-' + pin + '.tgz'
        const response = await fetch(url, { signal: AbortSignal.timeout(90000), redirect: 'error' })
        if (!response.ok) throw Error('无法下载 ' + name + ' (' + response.status + ')')
        bytes = Buffer.from(await response.arrayBuffer())
        if (dsh[name]) {
          // Use the exact packer used by the native online installer.
          bytes = execFileSync('go', ['run', './cmd/dsh-package'], {
            cwd: fileURLToPath(new URL('../../native/', import.meta.url)),
            input: bytes,
          })
        }
      }
      if (integrity(bytes) !== packages[name])
        throw Error('宿主包校验失败，请清理缓存后重试 ' + src)
      if (!cached) {
        const temp = mkdtempSync(join(cache, 'download-'))
        try {
          writeFileSync(join(temp, file), bytes)
          renameSync(join(temp, file), src)
        } finally {
          rmSync(temp, { recursive: true, force: true })
        }
      }
      writeFileSync(join(dest, name + '.tgz'), bytes)
    }
    if (target.startsWith('windows_')) {
      // Keep this launcher away from system PATH. Only DSH plugin operations use it.
      const launcher = resolve(dest, 'launcher')
      mkdirSync(launcher)
      execFileSync(
        'go',
        ['build', '-trimpath', '-ldflags=-s -w', '-o', join(launcher, 'pnpm.exe'), './cmd/pnpm'],
        {
          cwd: fileURLToPath(new URL('../../native/', import.meta.url)),
          env: {
            ...process.env,
            CGO_ENABLED: '0',
            GOOS: 'windows',
            GOARCH: target === 'windows_x64' ? 'amd64' : 'arm64',
          },
        },
      )
    }
    const output = join(panel, 'hostkit')
    rmSync(output, { recursive: true, force: true })
    renameSync(dest, output)
  } finally {
    rmSync(dest, { recursive: true, force: true })
  }
}

export const localTarget =
  { darwin: 'macos', win32: 'windows', linux: 'linux' }[process.platform] + '_' + process.arch
