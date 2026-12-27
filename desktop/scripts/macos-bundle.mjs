// Local delivery uses the same signed bundle for the Finder app and the ZIP.
// Leave either existing output alone until the whole build has been verified.
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

if (process.platform !== 'darwin') throw Error('请在 macOS 构建应用和 ZIP。')
export const cwd = fileURLToPath(new URL('../', import.meta.url))
export const { version } = JSON.parse(readFileSync(join(cwd, 'package.json'), 'utf8'))
export const { productName } = JSON.parse(
  readFileSync(join(cwd, 'src-tauri/tauri.conf.json'), 'utf8'),
)
export const arch = process.arch === 'x64' ? 'x86_64' : 'arm64'
export const run = (program, ...args) => execFileSync(program, args, { cwd, stdio: 'inherit' })

function property(dir, key) {
  return execFileSync('plutil', ['-extract', key, 'raw', join(dir, 'Contents/Info.plist')], {
    encoding: 'utf8',
  }).trim()
}
function identify(dir, id) {
  if (property(dir, 'CFBundleIdentifier') !== id) throw Error('应用标识不匹配，已停止更新 ' + dir)
}

// build may assemble the app directly in staging or return a bundler's output path.
export function packageMac({ name, id, binaries, subdirectory = '' }, build) {
  const releases = join(cwd, 'releases', subdirectory)
  const app = name + '.app'
  const archive = name.replaceAll(' ', '-') + '-macOS-' + process.arch + '.zip'
  const output = join(releases, app)
  if (existsSync(output)) identify(output, id)
  mkdirSync(releases, { recursive: true })
  const stage = mkdtempSync(join(releases, '.build-'))
  const previous = join(stage, 'previous.app')
  try {
    const copy = join(stage, app)
    const built = build(copy) ?? copy
    identify(built, id)
    if (property(built, 'CFBundleShortVersionString') !== version)
      throw Error('桌面版本与构建结果不一致，请检查版本和构建输出目录。')
    for (const binary of binaries) {
      run('lipo', '-verify_arch', arch, join(built, 'Contents/MacOS', binary))
    }
    // Seal an unsigned bundle locally without replacing an existing signing identity.
    if (!existsSync(join(built, 'Contents/_CodeSignature/CodeResources'))) {
      run('codesign', '--force', '--sign', '-', built)
    }
    run('codesign', '--verify', '--deep', '--strict', built)
    if (built !== copy) {
      run('ditto', built, copy)
      run('codesign', '--verify', '--deep', '--strict', copy)
    }
    run('ditto', '-c', '-k', '--keepParent', copy, join(stage, archive))
    run('unzip', '-tq', join(stage, archive))
    if (existsSync(output)) renameSync(output, previous)
    try {
      renameSync(copy, output)
      renameSync(join(stage, archive), join(releases, archive))
    } catch (error) {
      if (existsSync(output)) renameSync(output, copy)
      if (existsSync(previous)) renameSync(previous, output)
      throw error
    }
    console.log(name + ' v' + version + ' · ' + output + ' · ' + archive)
  } finally {
    // Never remove the previous application if a restore itself failed.
    if (!existsSync(previous) || !existsSync(join(stage, archive)))
      rmSync(stage, { recursive: true, force: true })
  }
}
