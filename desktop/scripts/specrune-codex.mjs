// Like SpecRune's npm/stage.mjs, copy the installer core and stamp the release
// version. Never use the checkout's native/ directory or its npm lifecycle.
import { createHash } from 'node:crypto'
import {
  constants,
  copyFileSync,
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  realpathSync,
  renameSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { parseArgs } from 'node:util'

const desktop = resolve(fileURLToPath(new URL('../', import.meta.url)))
const panel = join(desktop, 'panel')
const vendor = join(panel, 'vendor/codex')
const lock = 'specrune-codex.lock.json'
const version = '0.14.0-goal.1'
const runtime = [
  'LICENSE',
  'README.md',
  'package.json',
  'bin/specrune-codex.mjs',
  'src/bundle.mjs',
  'src/goal-install.mjs',
  'src/install.mjs',
  'lib/installer-core.mjs',
  'lib/platforms.cjs',
  'agents/specrune-check.toml',
  'agents/specrune-implement.toml',
  'agents/specrune-research.toml',
  'assets/specrune.svg',
  'goal/specrune-goal/SKILL.md',
  'goal/specrune-goal/agents/openai.yaml',
  'hooks.json',
]
const files = [
  ...runtime,
  'build-goal.mjs',
  'goal-runtime/go.mod',
  'goal-runtime/guard.go',
  'goal-runtime/hook.go',
  'goal-runtime/identity_darwin.go',
  'goal-runtime/identity_linux.go',
  'goal-runtime/lifecycle.go',
  'goal-runtime/main.go',
  'goal-runtime/stage.go',
]
const json = (data) => JSON.stringify(data, null, 2) + '\n'
const digest = (bytes) => createHash('sha256').update(bytes).digest('hex')
const sourceName = (file) =>
  file === 'LICENSE' ? file : (file.startsWith('lib/') ? 'npm/cli/' : 'plugins/codex/') + file

// Neither the source manifest nor the lock is allowed to choose paths.
function checkedPath(root, file) {
  root = resolve(root)
  const rootStat = lstatSync(root, { throwIfNoEntry: false })
  if (rootStat && !rootStat.isDirectory()) throw Error('不安全的 Codex 包路径 ' + root)
  const path = join(root, file)
  for (let item = path; item !== root; item = dirname(item)) {
    const stat = lstatSync(item, { throwIfNoEntry: false })
    if (stat && !(item === path ? stat.isFile() : stat.isDirectory()))
      throw Error('不安全的 Codex 包路径 ' + item)
  }
  return path
}

function snapshot(source) {
  const entries = files.map((name) => {
    const path = source
      ? checkedPath(source, sourceName(name))
      : checkedPath(desktop, 'panel/vendor/codex/' + name)
    let bytes = readFileSync(path)
    if (!bytes.length) throw Error('文件为空 ' + path)
    if (name === 'package.json') {
      const pkg = JSON.parse(bytes)
      if (
        pkg.name !== 'specrune-codex' ||
        pkg.license !== 'MIT' ||
        (!source && pkg.version !== version)
      )
        throw Error('请核对 specrune-codex 的包名、版本和 MIT 许可证')
      if (source) bytes = Buffer.from(json({ ...pkg, version }))
    }
    return [name, bytes]
  })
  const sha256 = Object.fromEntries(entries.map(([name, bytes]) => [name, digest(bytes)]))
  return { entries, record: json({ version, sha256 }) }
}

function sync(source) {
  const { entries, record } = snapshot(source)
  const changes = entries.map(([file, bytes]) => ['vendor/codex/' + file, bytes])
  changes.push([lock, Buffer.from(record)])
  const pending = []
  for (const [file, bytes] of changes) {
    const path = checkedPath(desktop, 'panel/' + file)
    if (!existsSync(path) || !readFileSync(path).equals(bytes)) pending.push({ path, bytes })
  }
  if (!pending.length) return
  const stage = mkdtempSync(join(panel, '.codex-sync-'))
  try {
    for (const [i, { path, bytes }] of pending.entries()) {
      mkdirSync(dirname(path), { recursive: true })
      writeFileSync(join(stage, String(i)), bytes)
    }
    // Commit fingerprints last so --check detects an interrupted sync.
    for (const [i, { path }] of pending.entries()) renameSync(join(stage, String(i)), path)
  } finally {
    rmSync(stage, { recursive: true, force: true })
  }
}

function verify(source) {
  const local = snapshot()
  const recorded = JSON.parse(readFileSync(checkedPath(desktop, 'panel/' + lock)))
  if (local.record !== json(recorded)) throw Error('Codex 插件文件与 ' + lock + ' 不符')
  if (source && local.record !== snapshot(source).record)
    throw Error('与 SpecRune 源文件不同，请检查 ' + source)
  // Go builds every file matching the current target. Refuse unpinned files
  // before running the packager, even when all named files still match.
  for (const file of readdirSync(join(vendor, 'goal-runtime'))) {
    if (!files.includes('goal-runtime/' + file)) throw Error('未知 Goal 构建输入 ' + file)
  }
  return local.entries
}

const localGoalTarget = process.platform + '-' + process.arch

// Build only for the selected desktop. The executable is a generated asset,
// never brought in from the source repository or downloaded at install time.
export async function buildCodex(out = vendor, target = localGoalTarget) {
  verify()
  if (/^win32-(x64|arm64)$/.test(target)) return
  if (!/^(darwin|linux)-(x64|arm64)$/.test(target)) throw Error('不支持的 Goal 目标 ' + target)
  const path = checkedPath(out, 'native/' + target + '/specrune-goal')
  const { buildGoal } = await import(pathToFileURL(join(vendor, 'build-goal.mjs')))
  const stage = mkdtempSync(join(panel, '.codex-build-'))
  try {
    buildGoal(stage, version, [target])
    mkdirSync(dirname(path), { recursive: true })
    renameSync(join(stage, 'native', target, 'specrune-goal'), path)
  } finally {
    rmSync(stage, { recursive: true, force: true })
  }
}

// Copy only the release files, excluding Go sources and any other platform.
export function copyCodex(out) {
  for (const [file, bytes] of verify()) {
    if (!runtime.includes(file)) continue
    const path = checkedPath(out, file)
    mkdirSync(dirname(path), { recursive: true })
    writeFileSync(path, bytes, { flag: 'wx', mode: file.startsWith('bin/') ? 0o755 : 0o644 })
  }
  if (process.platform === 'win32') return
  const executable = 'native/' + localGoalTarget + '/specrune-goal'
  const dest = checkedPath(out, executable)
  mkdirSync(dirname(dest), { recursive: true })
  copyFileSync(checkedPath(vendor, executable), dest, constants.COPYFILE_EXCL)
}

async function main() {
  const { values, positionals } = parseArgs({
    allowPositionals: true,
    options: { check: { type: 'boolean' }, sync: { type: 'boolean' }, build: { type: 'boolean' } },
  })
  if (Object.keys(values).length > 1 || positionals.length > 1 || positionals[0] === '')
    throw Error('node scripts/specrune-codex.mjs [--check | --sync | --build] [SpecRune 项目目录]')
  const source = positionals[0]
    ? resolve(positionals[0])
    : values.sync && resolve(desktop, '../../SpecRune')
  if (values.sync) sync(source)
  verify(source)
  if (values.build) await buildCodex()
  console.log('specrune-codex ' + version + '，' + files.length + ' 个文件的 SHA-256 校验通过。')
}

if (
  process.argv[1] &&
  existsSync(process.argv[1]) &&
  realpathSync.native(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  main().catch((error) => {
    console.error(error.message)
    process.exitCode = 1
  })
}
