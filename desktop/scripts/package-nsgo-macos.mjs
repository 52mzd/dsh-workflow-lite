import { execFileSync } from 'node:child_process'
import { copyFileSync, cpSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { arch, cwd, packageMac, productName as name, run, version } from './macos-bundle.mjs'
import { nodeRuntime } from './node-runtime.mjs'

const id = 'app.workflowlite.nsgo'
const main = 'workflow-lite-nsgo'
const binaries = [main, 'wl-host', 'wl-node']
const target = join(cwd, 'src-tauri/target/nsgo')
const go = {
  cwd: join(cwd, 'nsgo'),
  env: {
    ...process.env,
    CGO_ENABLED: '0',
    GOOS: 'darwin',
    GOARCH: process.arch === 'x64' ? 'amd64' : 'arm64',
  },
  encoding: 'utf8',
}
const flags = ['-tags=nsgo_release', '-mod=readonly']

function portableNode() {
  const runtime = nodeRuntime(process.env.WL_NODE_BIN, process.env.WL_NODE_LICENSE)
  const version = execFileSync(runtime.exe, ['--version'], { encoding: 'utf8' })
  if (!(Number(version.match(/^v(\d+)\./)?.[1]) >= 24))
    throw Error('请使用 Node.js 24 或以上版本。')
  // A Homebrew executable alone won't work after moving the app to another Mac.
  const libraries = execFileSync('otool', ['-L', runtime.exe], { encoding: 'utf8' })
  if (/^[ \t]+(?!\/usr\/lib\/|\/System\/Library\/)\S/m.test(libraries))
    throw Error(
      'Node.js 依赖本机动态库。请通过 WL_NODE_BIN 和 WL_NODE_LICENSE 指定官方发行包中的程序和许可证。',
    )
  return runtime
}

function buildShell(output) {
  // Match nsgo build's release settings. core.App also selects packaged resources.
  const identity = {
    appID: id,
    appName: name,
    appVersion: version,
    appBuild: version,
    appRelease: 1,
  }
  const linker = Object.entries(identity).map(
    ([key, value]) => "-X 'github.com/nsgo-dev/nsgo/core." + key + '=' + value + "'",
  )
  execFileSync(
    'go',
    [
      'build',
      ...flags,
      '-trimpath',
      '-buildvcs=false',
      '-ldflags',
      ['-s', '-w', ...linker].join(' '),
      '-o',
      output,
      '.',
    ],
    { ...go, stdio: 'inherit' },
  )
}

// Include notices for the packages compiled for this target and their modules.
// Some NSGo subpackages (e.g. shader and brotli) have their own licenses.
function goNotices(resources) {
  const root = execFileSync('go', ['env', 'GOROOT'], go).trim()
  const dirs = new Map([[root, 'Go runtime and standard library']])
  const format =
    '{{if and .Module (not .Module.Main)}}{{.Module.Path}}@{{.Module.Version}}\t{{.Module.Dir}}\t{{.Dir}}{{end}}'
  const rows = execFileSync('go', ['list', ...flags, '-deps', '-f', format, '.'], go)
  for (const row of rows.trim().split('\n')) {
    const [mod, base, pkg] = row.split('\t')
    dirs.set(base, mod)
    if (base !== pkg) dirs.set(pkg, mod + '/' + relative(base, pkg))
  }
  const texts = []
  for (const [dir, label] of dirs) {
    for (const file of ['LICENSE', 'NOTICE']) {
      const path = join(dir, file)
      if (existsSync(path)) texts.push(label + ' · ' + file + '\n\n' + readFileSync(path, 'utf8'))
    }
  }
  writeFileSync(join(resources, 'GO_NOTICES.txt'), texts.join('\n\n'))
}

// Node may require a newer system than the shell or the Rust helper.
function minimumOS(bin) {
  const versions = binaries.map((file) => {
    const info = execFileSync('vtool', ['-arch', arch, '-show-build', join(bin, file)], {
      encoding: 'utf8',
    })
    const min = info.match(/^\s+(?:minos|version)\s+([\d.]+)/m)?.[1]
    if (!min) throw Error('无法确定最低系统版本 ' + file)
    return min
  })
  return versions.sort((a, b) => a.localeCompare(b, 'en', { numeric: true })).at(-1)
}

packageMac({ name, id, binaries, subdirectory: 'nsgo' }, (app) => {
  const { exe, license } = portableNode()
  run('npm', 'run', 'build')
  run(
    'cargo',
    'build',
    '--release',
    '--locked',
    '--no-default-features',
    '--manifest-path',
    'src-tauri/Cargo.toml',
    '--target-dir',
    target,
  )
  const contents = join(app, 'Contents')
  const bin = join(contents, 'MacOS')
  const resources = join(contents, 'Resources')
  mkdirSync(bin, { recursive: true })
  mkdirSync(resources, { recursive: true })
  buildShell(join(bin, main))
  copyFileSync(join(target, 'release/workflow-lite'), join(bin, 'wl-host'))
  run('codesign', '--force', '--sign', '-', join(bin, 'wl-host'))
  copyFileSync(exe, join(bin, 'wl-node'))
  for (const file of [
    'dist',
    'src-tauri/icons/128x128.png',
    'runtime',
    'panel/host.mjs',
    'panel/installer.mjs',
    'panel/codex-host.mjs',
    'panel/codex-plugin.mjs',
    'panel/subprocess.mjs',
    'panel/vendor',
  ]) {
    cpSync(join(cwd, file), join(resources, file), { recursive: true })
  }
  copyFileSync(license, join(resources, 'runtime/NODE_LICENSE'))
  copyFileSync(join(cwd, 'src-tauri/icons/icon.icns'), join(resources, 'icon.icns'))
  goNotices(resources)
  const plist = {
    CFBundleIdentifier: id,
    CFBundleName: name,
    CFBundleDisplayName: name,
    CFBundleExecutable: main,
    CFBundleIconFile: 'icon.icns',
    CFBundlePackageType: 'APPL',
    CFBundleShortVersionString: version,
    CFBundleVersion: version,
    LSApplicationCategoryType: 'public.app-category.developer-tools',
    LSMinimumSystemVersion: minimumOS(bin),
    NSHighResolutionCapable: true,
  }
  execFileSync('plutil', ['-convert', 'xml1', '-o', join(contents, 'Info.plist'), '-'], {
    input: JSON.stringify(plist),
  })
})
