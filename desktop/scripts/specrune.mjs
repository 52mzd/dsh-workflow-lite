// Keep this command usable in a fresh checkout before npm ci. The file list is
// fixed here, never taken from a source checkout or the recorded fingerprints.
import { spawnSync } from 'node:child_process'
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
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

const desktop = fileURLToPath(new URL('../', import.meta.url))
const sibling = resolve(desktop, '../../SpecRune')
const panel = join(desktop, 'panel')
const readme = join(panel, 'README.md')
const files = [
  'LICENSE',
  'package.json',
  'state-dir.mjs',
  'panel/lib/client.js',
  'panel/lib/index.js',
]
const sourceName = (file) => (file === 'LICENSE' ? file : 'plugins/dsh/' + file)
const sha256 = (bytes) => createHash('sha256').update(bytes).digest('hex')
const usage = 'node scripts/specrune.mjs [--check | --sync] [SpecRune 项目目录]'

function snapshot(root, source) {
  const entries = files.map((name) => {
    const path = join(root, source ? sourceName(name) : name)
    if (!lstatSync(path, { throwIfNoEntry: false })?.isFile()) throw Error('缺少常规文件 ' + path)
    const bytes = readFileSync(path)
    if (!bytes.length) throw Error('文件为空 ' + path)
    return { name, bytes, digest: sha256(bytes) }
  })
  const pkg = JSON.parse(entries.find((e) => e.name === 'package.json').bytes.toString('utf8'))
  if (
    pkg.name !== 'specrune-dsh-host' ||
    typeof pkg.version !== 'string' ||
    !pkg.version ||
    pkg.license !== 'MIT'
  )
    throw Error('请核对 specrune-dsh-host 的包名、版本和 MIT 许可证')
  return { version: pkg.version, entries }
}

// Source archives and working copies with unpublished changes have no matching
// commit. In both cases the byte hashes still identify the exact snapshot.
function sourceCommit(root, entries) {
  if (!existsSync(join(root, '.git'))) return null
  const git = (...args) =>
    spawnSync('git', ['-C', root, ...args], {
      maxBuffer: 16 * 1024 * 1024,
      env: { ...process.env, GIT_NO_LAZY_FETCH: '1', GIT_OPTIONAL_LOCKS: '0' },
    })
  const head = git('rev-parse', '--verify', 'HEAD')
  if (head.status !== 0) return null
  const commit = head.stdout.toString().trim()
  for (const { name, bytes } of entries) {
    const blob = git('cat-file', 'blob', commit + ':' + sourceName(name))
    if (blob.status !== 0 || !blob.stdout.equals(bytes)) return null
  }
  return commit
}

const marker = /<!-- specrune-lock -->\s*```json\s*([\s\S]+?)\s*```\s*<!-- \/specrune-lock -->/

function sync(root, source, text) {
  const record = {
    version: source.version,
    commit: sourceCommit(root, source.entries),
    sha256: Object.fromEntries(source.entries.map(({ name, digest }) => [name, digest])),
  }
  const block = [
    '<!-- specrune-lock -->',
    '```json',
    JSON.stringify(record, null, 2),
    '```',
    '<!-- /specrune-lock -->',
  ].join('\n')
  const changes = source.entries.map(({ name, bytes }) => ({
    path: join(panel, 'vendor', name),
    bytes,
  }))
  changes.push({ path: readme, bytes: Buffer.from(text.replace(marker, () => block)) })

  // Resolve every input before writing. A missing upstream file must leave the
  // previous panel intact, and sync must never follow a redirected vendor path.
  for (const { path } of changes) {
    for (let item = path; item !== panel; item = dirname(item)) {
      const st = lstatSync(item, { throwIfNoEntry: false })
      if (st && !(item === path ? st.isFile() : st.isDirectory()))
        throw Error('不支持的目标路径 ' + item)
    }
  }
  const pending = changes.filter(
    ({ path, bytes }) => !existsSync(path) || !readFileSync(path).equals(bytes),
  )
  if (!pending.length) return
  const stage = mkdtempSync(join(panel, '.specrune-'))
  try {
    for (const [i, entry] of pending.entries()) {
      mkdirSync(dirname(entry.path), { recursive: true })
      writeFileSync(join(stage, String(i)), entry.bytes)
    }
    // Commit fingerprints last, so an interrupted sync is detected by --check.
    for (const [i, entry] of pending.entries()) renameSync(join(stage, String(i)), entry.path)
  } finally {
    rmSync(stage, { recursive: true, force: true })
  }
}

function main() {
  const { values, positionals } = parseArgs({
    allowPositionals: true,
    options: { check: { type: 'boolean' }, sync: { type: 'boolean' }, help: { type: 'boolean' } },
  })
  if (values.help) return console.log(usage)
  if (positionals.length > 1 || (values.sync && values.check) || positionals[0] === '')
    throw Error(usage)
  const root = positionals.length ? resolve(positionals[0]) : sibling
  const text = readFileSync(readme, 'utf8')
  if (!marker.test(text)) throw Error('panel/README.md 缺少 specrune-lock 记录')
  const source =
    values.sync || positionals.length || lstatSync(root, { throwIfNoEntry: false })?.isDirectory()
      ? snapshot(root, true)
      : null
  if (values.sync) sync(root, source, text)

  const lock = JSON.parse(readFileSync(readme, 'utf8').match(marker)[1])
  const local = snapshot(join(panel, 'vendor'), false)
  const errors = []
  if (lock.version !== local.version) errors.push('记录的版本与 vendor/package.json 不符')
  if (Object.keys(lock.sha256 ?? {}).length !== files.length) errors.push('记录的文件数量不符')
  for (const { name, digest } of local.entries) {
    if (digest !== lock.sha256?.[name]) errors.push('本地文件与记录不符 ' + name)
    if (source && digest !== source.entries.find((e) => e.name === name).digest)
      errors.push('与 SpecRune 源文件不同 ' + sourceName(name))
  }
  if (errors.length) throw Error(errors.join('\n'))
  console.log(
    'SpecRune 面板 ' +
      local.version +
      '，5 个文件的 SHA-256 校验通过' +
      (source ? '，与 ' + root + ' 一致。' : '。'),
  )
}

try {
  main()
} catch (error) {
  console.error(error.message)
  process.exitCode = 1
}
