// Runs inside the panel's disposable npx directory. Load both the adapter
// and installer core from the *same* exact package selected by the panel.
import { readFileSync } from 'node:fs'
import { basename, delimiter, dirname, join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { codexAdapter, codexChange, inspectCodexHome } from './codex-host.mjs'

async function loadInstaller(pkg) {
  const [name, version] = pkg.split('@')
  const cache = process.env.npm_config_cache
  const bin = process.env.PATH.split(delimiter).find((dir) => {
    const modules = dirname(dir)
    const entry = dirname(modules)
    return (
      cache &&
      basename(dir) === '.bin' &&
      basename(modules) === 'node_modules' &&
      /^[a-f0-9]+$/i.test(basename(entry)) &&
      dirname(entry) === resolve(cache, '_npx')
    )
  })
  if (!bin) throw Error('未找到 npx 本次获取的安装器目录')
  const root = join(dirname(bin), name)
  const meta = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'))
  if (meta.name !== name || meta.version !== version) throw Error('安装器版本与预览请求不匹配')
  const plugin = await import(pathToFileURL(join(root, 'src', 'install.mjs')).href)
  const { adapter } = plugin
  const core = await import(pathToFileURL(join(root, 'lib', 'installer-core.mjs')).href)
  if (
    core.INSTALLER_CORE_VERSION !== 1 ||
    !adapter ||
    adapter.packageName !== name ||
    (name === 'specrune-codex' && adapter.name !== 'codex') ||
    adapter.version !== version ||
    typeof core.createInstaller !== 'function'
  )
    throw Error('当前安装器不支持全局共享 Skills，请更新 SpecRune')
  return { adapter, core, plugin }
}

// Keep the upstream installer's path validation, template merges, manifests
// and removal rules. The only Skills write is a global install. Removing
// one host must never remove skills used by other hosts or projects.
function withGlobalSkills(adapter, core, verb) {
  let usedPolicy = false
  const retained = { scope: '保留原有 Skills', sharedRoot: '' }
  return {
    ...adapter,
    loadState(path) {
      const loaded = (adapter.loadState ?? core.loadState)(path)
      // Old Claude installers listed skills as host files. Their stale-file
      // cleanup would otherwise remove those even with a read-only skills step.
      if (loaded.state?.files.some((f) => /^skills[/\\]/.test(f.path)))
        throw Error('旧版宿主清单仍管理技能文件，请先核对旧版 Skills 后重试')
      return loaded
    },
    skillsArgs(sub, _targets, opts) {
      usedPolicy = true
      const write = sub === 'install' && verb === 'install'
      const args = [
        'skills',
        write ? 'install' : 'status',
        '--adapter',
        adapter.name,
        '--scope',
        'global',
      ]
      if (write && opts.dryRun) args.push('--dry-run')
      return [...args, '--json']
    },
    installPlanLines(result, ctx) {
      // The upstream CLI only fails on skills errors during a real install.
      // A desktop preview must fail too, so it cannot arm a partial operation.
      if (!result.skill.ok) throw Error(result.skill.warnings.join('\n') || '无法预览 Skills')
      if (!usedPolicy || result.skill.record?.scope !== 'global')
        throw Error('安装器未按全局范围预览 Skills，请核对 SpecRune 版本')
      return adapter.installPlanLines?.(result, ctx)
    },
    uninstallSummary(result, ctx) {
      if (!usedPolicy) throw Error('安装器不支持保留 Skills，请核对 SpecRune 版本')
      result.skill.record = retained
      return adapter.uninstallSummary?.(result, ctx)
    },
  }
}

async function run() {
  const request = JSON.parse(readFileSync('request.json', 'utf8'))
  const { pkg, args, skills, cli } = request
  const [verb, , scope] = args
  if (verb !== 'status' && skills !== (verb === 'install' ? 'global' : 'none'))
    throw Error('安装计划与全局 Skills 策略不一致')
  const loaded = await loadInstaller(pkg)
  const { core } = loaded
  const isCodex = loaded.adapter.name === 'codex'
  const home =
    isCodex && (scope === 'global' || verb === 'install')
      ? inspectCodexHome(loaded, request, verb)
      : null
  const adapter = isCodex ? codexAdapter(loaded, request, home) : loaded.adapter
  const scoped = verb === 'status' ? adapter : withGlobalSkills(adapter, core, verb)
  const installer = core.createInstaller(scoped, { locateBinary: () => cli })
  const execute = () => installer.main(args)
  if (home && scope === 'global' && verb !== 'status')
    return codexChange(loaded, home, request, execute)
  return execute()
}

run()
  .then((code) => {
    process.exitCode = code
  })
  .catch((error) => {
    console.error(error.message)
    process.exitCode = 1
  })
