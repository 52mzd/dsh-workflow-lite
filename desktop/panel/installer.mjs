// Runs inside a disposable directory. Adapter and core must come from the
// same package, pinned by the desktop host or the legacy panel.
import { readFileSync } from 'node:fs'
import { basename, delimiter, dirname, join, resolve } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

function packageRoot(name) {
  if (name === 'specrune-codex') return fileURLToPath(new URL('./vendor/codex/', import.meta.url))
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
  return join(dirname(bin), name)
}

async function loadInstaller(pkg, verifiedRoot) {
  const [name, version] = pkg.split('@')
  if (!['specrune-codex', 'specrune-opencode', 'specrune-pi'].includes(name))
    throw Error('不支持此宿主')
  const root = verifiedRoot ?? packageRoot(name)
  const meta = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'))
  if (meta.name !== name || meta.version !== version) throw Error('安装器版本与预览请求不匹配')
  const plugin = await import(pathToFileURL(join(root, 'src', 'install.mjs')).href)
  const { adapter } = plugin
  const core = await import(pathToFileURL(join(root, 'lib', 'installer-core.mjs')).href)
  if (
    core.INSTALLER_CORE_VERSION !== 1 ||
    !adapter ||
    adapter.packageName !== name ||
    adapter.name !== name.slice('specrune-'.length) ||
    adapter.version !== version ||
    typeof core.createInstaller !== 'function'
  )
    throw Error('当前安装器不支持全局共享 Skills，请更新 SpecRune')
  return { adapter, core, plugin }
}

// Keep the upstream installer's path validation, template merges, manifests
// and removal rules. The only Skills write is a global install. Removing
// one host must never remove skills used by other hosts or projects.
function withGlobalSkills(adapter, core, verb, published) {
  let usedPolicy = false
  const retained = { scope: '保留原有 Skills', sharedRoot: '' }
  return {
    ...adapter,
    // The Codex adapter otherwise recursively deletes <host>/specrune/.
    // Let the core remove only files it can verify against the manifest.
    ...(adapter.name === 'codex' && { uninstallExtra: undefined }),
    loadState(path) {
      const loaded = (adapter.loadState ?? core.loadState)(path)
      // The core treats broken manifests as warnings and may include raw
      // JSON in them. Never report that as an empty, writable installation.
      if (loaded.error)
        throw Error('宿主安装清单格式无效，请核对 ' + basename(path) + ' 后重新检测。')
      if (verb === 'status') return loaded
      // Old installers could list skills as host files. Their stale-file
      // cleanup would otherwise remove those even with a read-only skills step.
      // The receipt adapters also ship one private, hash-checked Goal
      // template. It is not part of the shared Skills installation.
      if (
        loaded.state?.files.some(
          (f) =>
            /^skills[/\\]/.test(f?.path) &&
            !(published && f.path === 'skills/specrune-goal/SKILL.md'),
        )
      )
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
      const skipped = result.stats.skipped
      if (skipped.length) {
        const files = skipped.slice(0, 3).join('、')
        throw Error(
          `有 ${skipped.length} 个同名文件被修改或未登记（${files}）。请先备份并移开冲突文件，再重新预览。`,
        )
      }
      if (result.merge?.action === 'skipped')
        throw Error('宿主配置暂时无法合并，已保留原文件。请核对配置格式后重新预览。')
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
  const loaded = await loadInstaller(pkg, request.root)
  const { core } = loaded
  const codex = loaded.adapter.name === 'codex' ? await import('./codex-host.mjs') : null
  const home =
    codex && (scope === 'global' || verb === 'install')
      ? codex.inspectCodexHome(loaded, request, verb)
      : null
  const adapter = codex ? codex.codexAdapter(loaded, request, home) : loaded.adapter
  let scoped = withGlobalSkills(adapter, core, verb, request.published)
  // Global Codex uses its own plugin and manifest checks in inspectCodexHome.
  if (request.root && !(codex && scope === 'global')) {
    const { guardHostOwnership } = await import('./host-ownership.mjs')
    scoped = guardHostOwnership(scoped, loaded, verb, request)
  }
  // Previews and applications use separate processes. Check again before
  // any write, even if a file changed while the confirmation was open.
  if (verb === 'install' && !args.includes('--dry-run')) {
    const preview = core.createInstaller(scoped, {
      locateBinary: () => cli,
      stdout: { write() {} },
    })
    const code = await preview.main([...args, '--dry-run'])
    if (code) return code
  }
  // This request only displays the host manifest. The adapter's normal
  // fallback uses the recorded skill state without launching another CLI.
  const installer = core.createInstaller(scoped, {
    locateBinary: () => cli,
    ...(verb === 'status' && { spawnSkills: () => ({ status: 1 }) }),
  })
  const execute = () => installer.main(args)
  if (home && scope === 'global' && verb !== 'status')
    return codex.codexChange(loaded, home, request, execute)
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
