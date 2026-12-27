/** Desktop's own settings row. Never reads or changes a DSH profile. */
import { isAbsolute, join } from 'node:path'
import { type SettingsPort, writePluginConfig } from '../../src/host/pluginConfig.ts'
import { ensureDir, readFileText, writeFileAtomic } from '../../src/host/store/atomic.ts'
import { CONFIG_ROW_ID } from '../../src/shared/identity.ts'
import { OUTPUT_LINES, type PluginConfigValues } from '../../src/shared/wire/config.ts'

export async function settings(home: string) {
  if (!isAbsolute(home)) throw new Error('WF_DATA_DIR must be absolute')
  await ensureDir(home)
  const file = join(home, 'desktop-settings.json')
  const base: PluginConfigValues = {
    dataDir: home,
    maxNodes: 400,
    saveDebounceMs: 400,
    maxResultBytes: 262144,
    installSkill: true,
    triggerPort: 3791,
    triggerHost: '127.0.0.1',
    triggerShell: '',
    triggerOutputLines: OUTPUT_LINES.fallback,
    downloadMirror: '',
    sidebarEntry: true,
  }
  let revision = 0
  let user: Record<string, unknown> = {}
  let loading = true
  const live = () => ({ ...base, ...user })
  const port: SettingsPort = {
    writable: true,
    describe: () => [{ ns: CONFIG_ROW_ID, revision, value: live(), base, user }],
    async mutate(ns, ops, expected) {
      if (ns !== CONFIG_ROW_ID) throw new Error('Unknown settings namespace')
      if (expected !== revision)
        throw Object.assign(new Error('Conflict'), { code: 'SETTINGS_CONFLICT' })
      const next = { ...user }
      for (const op of ops) {
        const key = op.path[0]
        if (op.op === 'unset') delete next[key]
        else next[key] = op.value
      }
      if (!isAbsolute(String(next.dataDir ?? home))) throw new Error('数据目录需要绝对路径')
      if (!loading) {
        await writeFileAtomic(file, JSON.stringify({ revision: revision + 1, user: next }, null, 2))
        revision++
      }
      user = next
    },
  }
  const stored = await readFileText(file)
  if (stored !== null) {
    const row = JSON.parse(stored)
    if (!Number.isSafeInteger(row?.revision) || !row.user)
      throw new Error('Invalid desktop-settings.json')
    const check = await writePluginConfig(port, live, { revision: 0, set: row.user })
    if (!check.ok) throw new Error(check.error.message)
    revision = row.revision
  }
  loading = false
  return { live, port: () => port }
}
