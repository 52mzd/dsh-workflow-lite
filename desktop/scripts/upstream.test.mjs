import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { audit } from './upstream.mjs'

// A local remote pointing at the fixture itself. No network or changes to the real checkout.
let root
const git = (...args) => execFileSync('git', args, { cwd: root, encoding: 'utf8' }).trim()
function put(path, contents) {
  const file = join(root, path)
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, contents)
}
function commit(title) {
  git('add', '.')
  git('commit', '-qm', title)
}
async function report(...flags) {
  const lines = []
  await audit(root, flags, (line) => lines.push(line))
  return lines.join('\n')
}
beforeEach(() => {
  // Never inherit a calling Git hook's repository or index.
  for (const name of [
    'GIT_DIR',
    'GIT_COMMON_DIR',
    'GIT_INDEX_FILE',
    'GIT_WORK_TREE',
    'GIT_OBJECT_DIRECTORY',
  ])
    vi.stubEnv(name, undefined)
  root = mkdtempSync(join(tmpdir(), 'workflow-audit-'))
  git('init', '-q', '-b', 'main')
  git('config', 'user.name', 'Fixture')
  git('config', 'user.email', 'fixture@example.invalid')
  git('config', 'commit.gpgSign', 'false')
  git('config', 'core.hooksPath', join(root, 'no-hooks'))
  git('remote', 'add', 'upstream', '.')
  put('package.json', JSON.stringify({ version: '1', dependencies: { pathe: '1' } }))
  put('desktop/package.json', JSON.stringify({ dependencies: { pathe: '1' } }))
  put('desktop/src/workflow/GoStudio.tsx', "import './index'")
  put('desktop/src/workflow/ring/monitor.js', "import './view.html?raw'")
  put('desktop/src/workflow/ring/view.html', '<main></main>')
  put(
    'desktop/src/workflow/index.ts',
    "export * from '../../../src/shared/doc.ts'; import '../../../src/client/ui/look.css'",
  )
  put('src/client/ui/look.css', '/* old */')
  put(
    'src/shared/doc.ts',
    "export type {T} from './type'; export const load = () => import('pathe')",
  )
  put('src/shared/type.ts', 'export type T = string')
  commit('base')
  git('update-ref', 'refs/remotes/upstream/main', 'HEAD')
  put('src/shared/doc.ts', "export type {T} from './type'; export const n = 2")
  put('src/shared/type.ts', 'export type T = number')
  put('src/client/ui/look.css', '/* new */')
  put('src/shared/compile.ts', 'export const entry = true')
  put('package.json', JSON.stringify({ version: '2', dependencies: { pathe: '2' } }))
  commit('upstream')
  git('switch', '-qc', 'local', 'HEAD~1')
})

afterEach(() => {
  vi.unstubAllEnvs()
  rmSync(root, { recursive: true, force: true })
})

it('uses local refs until fetch and tracks transitive, stylesheet and dependency changes', async () => {
  put('desktop/wip', 'keep')
  expect(await report()).toContain('上游待合并 0')
  const head = git('rev-parse', 'HEAD')
  const output = await report('--fetch', '--check')
  expect(output).toContain('[直接] src/shared/doc.ts')
  expect(output).toContain('[直接] src/client/ui/look.css')
  expect(output).toContain('[间接] src/shared/type.ts')
  expect(output).toContain('[复核] src/shared/compile.ts')
  expect(output).toContain('[桌面共用] pathe 1 → 2')
  expect(git('rev-parse', 'HEAD')).toBe(head)
  expect(readFileSync(join(root, 'desktop/wip'), 'utf8')).toBe('keep')
})

it('reports conflicts without touching refs, index, worktree or object store', async () => {
  put('src/shared/type.ts', 'export type T = boolean')
  commit('local')
  await report('--fetch')
  const snapshot = () => [git('show-ref'), git('status', '--porcelain'), git('count-objects', '-v')]
  const before = snapshot()
  await expect(report('--check')).rejects.toThrow('src/shared/type.ts')
  expect(snapshot()).toEqual(before)
})

it('checks the monitor and rejects shortcuts outside the workflow adapter', async () => {
  put('desktop/src/workflow/ring/monitor.js', "import('./scene.js')")
  put('desktop/src/workflow/ring/scene.js', "import 'node:path'")
  await expect(report()).rejects.toThrow('node:path')
  put('desktop/src/workflow/ring/scene.js', "import './missing.html?raw'")
  await expect(report()).rejects.toThrow('missing.html')
  put('desktop/src/workflow/ring/scene.js', "import './view.html?raw'")
  put('src/shared/type.ts', "import('node:fs')")
  await expect(report()).rejects.toThrow('node:fs')
  put('desktop/src/workflow/GoStudio.tsx', "import '../shell'")
  put('desktop/src/shell.ts', "import '../../src/shared/doc.ts'")
  await expect(report()).rejects.toThrow('越界')
})

it('permits only erased upstream declarations, never a runtime DSH edge', async () => {
  const slots = '@deepseek-ai/dsh-client-ui-slots'
  const connection = '@deepseek-ai/dsh-client-connection'
  put('desktop/src/workflow/index.ts', "export {zh} from '../../../src/client/i18n'")
  put(
    'src/client/i18n.ts',
    `declare module '${slots}' {interface LocaleNamespaceMap {}}; import type { Result } from '${connection}'; export const zh = {}`,
  )
  await report()
  put('src/client/i18n.ts', `import { type Result, connect } from '${connection}'`)
  await expect(report()).rejects.toThrow(connection)
  put('src/client/i18n.ts', `const load = () => import('${slots}')`)
  await expect(report()).rejects.toThrow(slots)
})

it('allows the shared guide labels but keeps unrelated desktop modules out of plugin code', async () => {
  put('desktop/src/workflow/GoStudio.tsx', "import '../../shared/specRuneSteps'")
  put('desktop/shared/specRuneSteps.ts', "import '../../src/shared/doc.ts'")
  await report()
  put('desktop/shared/specRuneSteps.ts', "import '../../src/host/service.ts'")
  put('src/host/service.ts', 'export {}')
  await expect(report()).rejects.toThrow('越界')
})
