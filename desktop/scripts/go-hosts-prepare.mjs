// Rebuild the offline-only release from a local, pinned SpecRune commit.
// Do not use the checkout's working tree, npm registry or installed plugins.
import { execFileSync } from 'node:child_process'
import { lstatSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { receiptArchives } from './go-hosts.mjs'

const { receipts } = JSON.parse(
  readFileSync(new URL('../../native/internal/hostkit/packages.json', import.meta.url), 'utf8'),
)
const [repo, destination] = process.argv.slice(2)
if (!repo) throw Error('用法 node scripts/go-hosts-prepare.mjs <SpecRune 本地仓库> [新输出目录]')
const tag = 'v' + receipts.version
const output = destination
  ? resolve(destination)
  : fileURLToPath(new URL('../../native/.nsgo/hosts/' + receipts.version, import.meta.url))
if (lstatSync(output, { throwIfNoEntry: false })) throw Error('请指定不存在的新目录，保留已有缓存')
mkdirSync(dirname(output), { recursive: true })
const temp = mkdtempSync(join(dirname(output), '.prepare-'))
const source = join(temp, 'source')
const artifactsDir = join(temp, 'bin')
const outDir = join(temp, 'npm')
const archives = join(temp, 'archives')
const env = {
  ...process.env,
  GIT_DIR: undefined,
  GIT_WORK_TREE: undefined,
  GIT_INDEX_FILE: undefined,
  GIT_COMMON_DIR: undefined,
  GIT_NO_LAZY_FETCH: '1',
  GIT_ALLOW_PROTOCOL: 'file',
  GOPROXY: 'off',
  GOWORK: 'off',
  GOTOOLCHAIN: 'go1.27.3',
  CGO_ENABLED: '0',
  GOMAXPROCS: '1',
}
try {
  for (const dir of [artifactsDir, archives]) mkdirSync(dir)
  // The delivered CLIs include Go's VCS stamp from just before the pinned
  // changes were committed. Recreate that state only in a disposable clone.
  execFileSync(
    'git',
    [
      'clone',
      '--local',
      '--shared',
      '--no-tags',
      '--no-checkout',
      '--quiet',
      '--',
      resolve(repo),
      source,
    ],
    { env },
  )
  const git = (...args) => execFileSync('git', args, { cwd: source, env })
  git('update-ref', '--no-deref', 'HEAD', receipts.commit + '^')
  git(
    'restore',
    '--source=' + receipts.commit,
    '--staged',
    '--worktree',
    '--',
    'core',
    'LICENSE',
    'npm',
    'plugins',
  )
  const targets = []
  for (const name of Object.keys(receipts.packages)) {
    const match = /^specrune-(linux|darwin|windows)-(x64|arm64)$/.exec(name)
    if (!match) continue
    const [, os, arch] = match
    const goarch = arch === 'x64' ? 'amd64' : arch
    const suffix = os + '_' + goarch + (os === 'windows' ? '.exe' : '')
    execFileSync(
      'go',
      [
        'build',
        '-p=1',
        '-mod=readonly',
        '-buildvcs=true',
        '-trimpath',
        '-ldflags',
        '-w -s -X main.version=' + tag,
        '-o',
        join(artifactsDir, 'specrune_' + tag + '_' + suffix),
        './cmd/specrune',
      ],
      { cwd: join(source, 'core'), env: { ...env, GOOS: os, GOARCH: goarch }, stdio: 'inherit' },
    )
    targets.push((os === 'darwin' ? 'macos' : os) + '_' + arch)
  }
  // Upstream stage builds the Codex Goal executables with a separate Go module.
  execFileSync(
    process.execPath,
    ['npm/stage.mjs', '--tag', tag, '--artifacts', artifactsDir, '--out', outDir],
    { cwd: source, env: { ...env, GOTOOLCHAIN: 'go1.27.1' } },
  )
  for (const name of Object.keys(receipts.packages)) {
    execFileSync(
      'npm',
      ['pack', '--offline', '--ignore-scripts', '--pack-destination=' + archives],
      {
        cwd: join(outDir, name),
        env: {
          ...env,
          HOME: temp,
          npm_config_cache: join(temp, 'cache'),
          npm_config_update_notifier: 'false',
        },
      },
    )
  }
  for (const target of targets) receiptArchives(target, archives)
  renameSync(archives, output)
  console.log('已校验离线回执包', receipts.version, output)
} finally {
  rmSync(temp, { recursive: true, force: true })
}
