// No checkout, merge, stash or dependency installation. The default audit uses local refs only.
import { spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, realpathSync, rmSync } from 'node:fs'
import { isBuiltin } from 'node:module'
import { tmpdir } from 'node:os'
import { delimiter, dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const remote = 'refs/remotes/upstream/main'
const options = ['--fetch', '--check', '--verify']
const help = `node desktop/scripts/upstream.mjs [--fetch] [--check] [--verify]
默认只读本地 upstream/main，对照当前工作区的桌面依赖。
--fetch   仅获取 upstream 的 main
--check   试合并已提交的 HEAD 与 upstream/main，冲突时退出码为 1
--verify  在当前工作区构建、测试桌面端和已安装依赖的插件，不切分支`

function git(root, args, env = {}, allowed = [0]) {
  const result = spawnSync('git', args, {
    cwd: root,
    encoding: 'utf8',
    maxBuffer: 16 * 1024 * 1024,
    env: { ...process.env, GIT_OPTIONAL_LOCKS: '0', GIT_NO_LAZY_FETCH: '1', ...env },
  })
  if (result.error) throw result.error
  if (!allowed.includes(result.status))
    throw new Error(result.stderr.trim() || `git ${args[0]} 失败`)
  return result
}

// Runtime imports of either module would tie the desktop back to the plugin host.
// Only erased declarations covered by OriginalHost.d.ts are permitted.
const hostTypes = new Set([
  '@deepseek-ai/dsh-client-connection',
  '@deepseek-ai/dsh-client-ui-slots',
])
const browserCode =
  /^src\/(?:shared\/|sources\/specrune\/|client\/(?:ui\/|model\/|app\/|i18n\/|i18n\.ts$|rpc\.ts$))/

function specifiers(ts, path) {
  const tree = ts.createSourceFile(path, readFileSync(path, 'utf8'), ts.ScriptTarget.Latest)
  const edges = []
  function add(literal, typeOnly = false) {
    if (literal && ts.isStringLiteralLike(literal)) edges.push({ spec: literal.text, typeOnly })
  }
  function visit(node) {
    if (ts.isImportDeclaration(node)) add(node.moduleSpecifier, node.importClause?.isTypeOnly)
    if (ts.isExportDeclaration(node)) add(node.moduleSpecifier, node.isTypeOnly)
    if (ts.isModuleDeclaration(node)) add(node.name, true)
    if (ts.isImportTypeNode(node)) add(node.argument.literal, true)
    if (ts.isExternalModuleReference(node)) add(node.expression)
    if (
      ts.isCallExpression(node) &&
      (node.expression.kind === ts.SyntaxKind.ImportKeyword || node.expression.text === 'require')
    ) {
      if (!node.arguments.length || !ts.isStringLiteralLike(node.arguments[0]))
        throw new Error(`无法静态检查 ${path} 中的动态模块名`)
      add(node.arguments[0])
    }
    ts.forEachChild(node, visit)
  }
  visit(tree)
  return edges
}

// Only the workflow adapter can import plugin code. Follow indirect edges as well.
async function imports(root) {
  const { default: ts } = await import('typescript').catch(() => {
    throw new Error('未安装 TypeScript，请先在 desktop 执行 npm ci')
  })
  const manifest = JSON.parse(readFileSync(join(root, 'desktop/package.json'), 'utf8'))
  const declared = { ...manifest.devDependencies, ...manifest.dependencies }
  const direct = new Set()
  const shared = new Set()
  const packages = new Set()
  const queue = new Set(['desktop/src/main.tsx'])
  const goEntry = 'desktop/src/workflow/GoStudio.tsx'
  if (existsSync(join(root, goEntry))) queue.add(goEntry)
  const tsOptions = { moduleResolution: ts.ModuleResolutionKind.Bundler }
  for (const file of queue) {
    const path = join(root, file)
    const adapter = file.startsWith('desktop/src/workflow/')
    for (const { spec, typeOnly } of specifiers(ts, path)) {
      if (file === 'desktop/src/panel/index.tsx' && spec === 'virtual:specrune-panel') continue
      if (!spec.startsWith('.')) {
        if (typeOnly && hostTypes.has(spec)) continue
        const pkg = spec
          .split('/')
          .slice(0, spec.startsWith('@') ? 2 : 1)
          .join('/')
        if (isBuiltin(spec) || spec.startsWith('@deepseek-ai/') || !Object.hasOwn(declared, pkg))
          throw new Error(`${file} 引用了宿主模块或未声明的依赖 ${spec}`)
        if (adapter || shared.has(file)) packages.add(pkg)
        continue
      }
      const asset = /\.(css|svg|png|webp)$/i.test(spec)
      const resolved = asset
        ? resolve(dirname(path), spec)
        : ts.resolveModuleName(spec, path, tsOptions, ts.sys).resolvedModule?.resolvedFileName
      if (!resolved || !existsSync(resolved)) throw new Error(`${file} 找不到 ${spec}`)
      const target = relative(root, resolved).split(sep).join('/')
      if (!target.startsWith('desktop/')) {
        if (!(adapter || shared.has(file)) || !browserCode.test(target))
          throw new Error(`桌面依赖越界 ${file} → ${target}`)
        if (adapter) direct.add(target)
        shared.add(target)
      } else if (shared.has(file)) {
        throw new Error(`共享模块反向依赖桌面 ${file} → ${target}`)
      }
      if (!asset) queue.add(target)
    }
  }
  return { direct, shared, packages }
}

// merge-tree --write-tree normally leaves objects behind. Use a temporary object
// database and read the repository's objects via alternates, including in worktrees.
function checkMerge(root, head, tip) {
  const objects = git(root, [
    'rev-parse',
    '--path-format=absolute',
    '--git-path',
    'objects',
  ]).stdout.trim()
  const temp = mkdtempSync(join(tmpdir(), 'workflow-merge-'))
  try {
    const { status, stdout } = git(
      root,
      ['merge-tree', '--write-tree', '--name-only', '--no-messages', '-z', head, tip],
      {
        GIT_OBJECT_DIRECTORY: temp,
        GIT_ALTERNATE_OBJECT_DIRECTORIES: [objects, process.env.GIT_ALTERNATE_OBJECT_DIRECTORIES]
          .filter(Boolean)
          .join(delimiter),
      },
      [0, 1],
    )
    if (status !== 0)
      throw new Error(`试合并发现冲突\n${stdout.split('\0').slice(1).filter(Boolean).join('\n')}`)
  } finally {
    rmSync(temp, { recursive: true, force: true })
  }
}

function verify(root, log) {
  function run(dir, command, ...args) {
    log(`[校验] ${dir}  ${command} ${args.join(' ')}`)
    // Plugin fixtures compare locale-sensitive ordering and canonical temporary paths.
    const env = { ...process.env }
    if (command === 'pnpm' && args.includes('test')) {
      env.TMPDIR = realpathSync(tmpdir())
      env.LC_ALL = env.LANG = 'zh_CN.UTF-8'
    }
    // Windows npm/pnpm launchers are .cmd files. All arguments here are constants.
    const result = spawnSync(command, args, {
      cwd: join(root, dir),
      stdio: 'inherit',
      shell: process.platform === 'win32' && command !== 'cargo',
      env,
    })
    if (result.error) throw result.error
    if (result.status !== 0) throw new Error(`${command} ${args.join(' ')} 未通过`)
  }
  run('desktop', 'npm', 'run', 'specrune')
  run('desktop', 'npm', 'run', 'build')
  run('desktop', 'npm', 'test')
  run('desktop/src-tauri', 'cargo', 'test', '--locked')
  if (!existsSync(join(root, 'node_modules/typescript/package.json'))) {
    log(
      '跳过插件校验和主机类型检查。请在根目录执行 pnpm install --frozen-lockfile 后重跑 --verify。',
    )
    return
  }
  // Plugin types reference Cordis. Only the full checkout has those declarations.
  run('desktop', 'npm', 'run', 'typecheck:host')
  for (const task of ['build:types', 'build', 'typecheck', 'lint', 'test'])
    run('.', 'pnpm', 'run', task)
}

// The plugin still owns these source locations upstream. Changes can require
// porting into extracted pure modules even when the adapter never imports the files.
const review = new Set([
  'src/shared/compile.ts',
  'src/sources/specrune/graph.ts',
  'src/sources/specrune/steps.ts',
  'src/sources/specrune/signals.ts',
  'tsconfig.json',
  'package.json',
  'pnpm-lock.yaml',
  'pnpm-workspace.yaml',
])

export async function audit(root, flags, log = console.log) {
  if (flags.includes('--help')) return log(help)
  for (const flag of flags)
    if (!options.includes(flag)) throw new Error(`未知选项 ${flag}\n${help}`)
  const read = (...args) => git(root, args).stdout.trimEnd()
  if (!read('remote').split(/\r?\n/).includes('upstream'))
    throw new Error('未配置 Git 远程仓库 upstream')
  if (flags.includes('--fetch'))
    read(
      'fetch',
      '--no-tags',
      '--no-recurse-submodules',
      '--no-write-fetch-head',
      'upstream',
      `refs/heads/main:${remote}`,
    )
  if (!read('for-each-ref', '--format=%(objectname)', remote))
    throw new Error('本地没有 upstream/main，请加 --fetch')
  const head = read('rev-parse', 'HEAD')
  const tip = read('rev-parse', remote)
  const bases = git(root, ['merge-base', '--all', head, tip], {}, [0, 1])
    .stdout.trim()
    .split(/\r?\n/)
  if (!bases[0] || bases.length !== 1)
    throw new Error('无法确定唯一共同祖先，请检查 upstream 和本地历史是否完整')
  const [base] = bases
  const [ahead, behind] = read('rev-list', '--left-right', '--count', `${head}...${tip}`).split(
    /\s+/,
  )
  const pkg = (ref) => JSON.parse(read('show', `${ref}:package.json`))
  const previous = pkg(base)
  const latest = pkg(tip)
  log(
    `共同祖先 ${base.slice(0, 10)} (v${previous.version}) → upstream/main ${tip.slice(0, 10)} (v${latest.version})`,
  )
  log(`HEAD ${head.slice(0, 10)} · 本地独有 ${ahead} 个提交 · 上游待合并 ${behind} 个提交`)
  if (behind !== '0') log(read('log', '-6', '--format=  %h %s', `${head}..${tip}`))
  if (read('status', '--porcelain', '--', 'desktop', 'src', 'tsconfig.json', 'package.json'))
    log('工作区有未提交改动。依赖扫描使用当前文件，试合并只看已提交的 HEAD。')
  const { direct, shared, packages } = await imports(root)
  const files = read('diff', '--name-only', '--no-renames', '-z', base, tip, '--')
    .split('\0')
    .filter(Boolean)
  log(
    `桌面引用 ${direct.size} 个直接模块、${shared.size - direct.size} 个间接模块，工作流依赖 ${[...packages].sort().join('、') || '无'}`,
  )
  log(`上游改动 ${files.length} 个文件`)
  for (const file of files) {
    if (direct.has(file)) log(`  [直接] ${file}`)
    else if (shared.has(file)) log(`  [间接] ${file}`)
    else if (file.startsWith('src/host/') || file.startsWith('skills/workflow-trigger/'))
      log(`  [主机] ${file}`)
    else if (review.has(file) || file.startsWith('desktop/')) log(`  [复核] ${file}`)
  }
  const version = (pkg, name) => pkg.dependencies?.[name] ?? pkg.devDependencies?.[name]
  const names = new Set([
    ...Object.keys(previous.dependencies ?? {}),
    ...Object.keys(latest.dependencies ?? {}),
    ...packages,
  ])
  for (const name of names) {
    const from = version(previous, name),
      to = version(latest, name)
    if (from !== to)
      log(
        `  [${packages.has(name) ? '桌面共用' : '上游依赖'}] ${name} ${from ?? '无'} → ${to ?? '无'}`,
      )
  }
  if (flags.includes('--check')) {
    checkMerge(root, head, tip)
    log('试合并通过，未修改分支和工作区。')
  }
  if (flags.includes('--verify')) verify(root, log)
}

if (resolve(process.argv[1] ?? '') === fileURLToPath(import.meta.url)) {
  try {
    await audit(fileURLToPath(new URL('../../', import.meta.url)), process.argv.slice(2))
  } catch (error) {
    console.error(error.message)
    process.exitCode = 1
  }
}
