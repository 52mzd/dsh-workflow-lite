// Use the same Vite config, dependency graph and workflow service as Tauri.
// Only the desktop window adapter differs. Never modify dist/ or vendor src/.
import { build } from 'vite'
import { cpSync, mkdirSync, renameSync, rmSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { installHosts, localTarget } from './go-hosts.mjs'
import { copyCodex } from './specrune-codex.mjs'
import './build-host.mjs'
import './workflow-tokens.mjs'

const root = fileURLToPath(new URL('../', import.meta.url))
const stage = join(root, '../native/.studio')
const ui = join(stage, 'ui')
mkdirSync(stage, { recursive: true })
const result = await build({
  root,
  configFile: join(root, 'vite.config.ts'),
  build: {
    outDir: ui,
    emptyOutDir: true,
    rollupOptions: { input: join(root, 'go.html') },
  },
})
// Check the emitted modules, not just source imports. A fallback or a
// tree-shaken adapter must never silently ship a different editor.
const linked = new Set(
  [result]
    .flat()
    .flatMap((bundle) => bundle.output)
    .filter((file) => file.type === 'chunk')
    .flatMap((chunk) => Object.keys(chunk.modules))
    .map((file) => relative(root, file).split(sep).join('/')),
)
for (const file of [
  '../src/client/ui/shell/WorkflowView.tsx',
  '../src/client/ui/canvas/Canvas.tsx',
  '../src/client/ui/run/RunView.tsx',
  'src/workflow/ring/RingHome.tsx',
  'src/workflow/ring/surface/index.tsx',
  'src/workflow/studio/Projects.tsx',
  'src/workflow/studio/ProjectHosts.tsx',
]) {
  if (!linked.has(file)) throw Error('缺少原版工作流模块 ' + file)
}
if (
  [...linked].some(
    (file) => file.includes('virtual:specrune-panel') || file === 'src/panel/index.tsx',
  )
)
  throw Error('Go 版应复用 SpecRune 数据接口，项目管理由工作台呈现。')
console.log(
  '原版工作流界面已打包，共加载 ' +
    [...linked].filter((file) => file.startsWith('../src/')).length +
    ' 个上游模块',
)
renameSync(join(ui, 'go.html'), join(ui, 'index.html'))
// The monitor has its own scheme root. It can load its renderer but
// can never navigate to the studio, panel or workflow service.
const monitor = join(stage, 'monitor')
await build({
  root,
  configFile: join(root, 'vite.config.ts'),
  build: {
    outDir: monitor,
    emptyOutDir: true,
    rollupOptions: { input: join(root, 'monitor.html') },
  },
})
renameSync(join(monitor, 'monitor.html'), join(monitor, 'index.html'))

// The native player covers both layouts. Keep its media outside the two
// WebView roots so neither the editor nor the monitor can serve it.
const holidays = join(stage, 'holidays')
const pending = join(stage, '.holidays-tmp')
rmSync(pending, { force: true, recursive: true })
try {
  // Both launch periods use the same film. Keep the retired cut out of the app.
  const greeting = join(pending, 'new-year')
  mkdirSync(greeting, { recursive: true })
  for (const name of ['film.mp4', 'poster.jpg'])
    cpSync(join(root, '../native/media/holidays/new-year', name), join(greeting, name))
  rmSync(join(stage, 'spring'), { force: true, recursive: true })
  rmSync(holidays, { force: true, recursive: true })
  renameSync(pending, holidays)
} finally {
  rmSync(pending, { force: true, recursive: true })
}

const runtime = join(stage, 'runtime')
rmSync(runtime, { force: true, recursive: true })
for (const name of ['workflow.mjs', 'package.json', 'LICENSE', 'THIRD_PARTY_NOTICES.md', 'skills'])
  cpSync(join(root, 'runtime', name), join(runtime, name), { recursive: true })

// The Cordis handler runs in a private stdio process. Only the desktop UI
// is reachable through the WebView's workflow:// origin.
const panel = join(stage, 'panel')
rmSync(panel, { force: true, recursive: true })
for (const name of [
  'host.mjs',
  'installer.mjs',
  'host-ownership.mjs',
  'codex-host.mjs',
  'codex-plugin.mjs',
  'subprocess.mjs',
  'vendor/LICENSE',
  'vendor/codex/GO_LICENSE',
  'vendor/package.json',
  'vendor/state-dir.mjs',
  'vendor/panel/lib/index.js',
])
  cpSync(join(root, 'panel', name), join(panel, name), { recursive: true })
copyCodex(join(panel, 'vendor/codex'))
await installHosts(localTarget, panel)

// The ring's renderer has separate noncommercial terms. Include them with
// the desktop files as well as in the locally readable About sheet.
cpSync(join(root, 'src/workflow/ring/LICENSE.txt'), join(runtime, 'SPECRUNE_RING_LICENSE.txt'))
