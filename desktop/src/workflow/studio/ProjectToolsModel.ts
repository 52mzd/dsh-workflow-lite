import { request, type ResponseData } from '../../panel/bridge'

export interface Tree {
  path: string
  branch: string
  main: boolean
  dirty: boolean
  detached: boolean
  ahead?: number
  behind?: number
  lastCommit?: string
}

interface Inventory {
  worktrees: Tree[]
  bases: Record<string, string>
}

export interface Branches extends Inventory {
  refs: string[]
}

export interface Preview {
  status: 'upgradable' | 'downgrade' | 'latest' | 'unknown'
  summary?: string
  detail?: string
  stampPinned?: boolean
}

type Result = { warning?: string; merged?: boolean; mergedInto?: string }
type Progress = { text: string; done: boolean; exitCode: number | null; offset: number }
type Query = Record<string, string>
type Mutation =
  | ['worktrees', { branch: string; base?: string }]
  | ['worktrees/checkout', { branch: string }]
  | ['worktrees/base', { branch: string; base: string }]
  | ['worktrees/delete' | 'worktrees/merge', { path: string }]

export function projectTools(active: string, root: string) {
  const repo = { repo: root }
  async function call<T>(route: string, params: Query, method = 'GET') {
    const path = '/specrune/' + route + '?' + new URLSearchParams(params)
    const result = (await request(active, path, method)) as T &
      ResponseData & { stderr?: string; detail?: string }
    if (result.error || result.ok === false)
      throw new Error(
        [result.error || '操作失败', result.stderr || result.detail].filter(Boolean).join('\n'),
      )
    return result
  }
  return {
    async branches(): Promise<Branches> {
      const [inventory, { refs }] = await Promise.all([
        call<Inventory>('worktrees', repo),
        call<{ refs: string[] }>('refs', repo),
      ])
      return { ...inventory, refs }
    },
    mutate(...[route, args]: Mutation) {
      return call<Result>(route, { ...repo, ...args }, 'POST')
    },
    register(dir: string) {
      return call('project/register', { dir }, 'POST')
    },
    check() {
      return call<Preview>('project/update-check', repo)
    },
    async update(signal: AbortSignal, append: (text: string) => void) {
      const { runId } = await call<{ runId: string }>('project/update', repo, 'POST')
      if (!runId) throw Error('未收到模板更新记录。')
      // offset is a byte position supplied by the panel, not a JS string length.
      let offset = '0'
      for (;;) {
        signal.throwIfAborted()
        const state = await call<Progress>('project/update-status', { runId, offset })
        signal.throwIfAborted()
        if (state.text) append(state.text)
        if (state.done) {
          if (state.exitCode !== 0) throw Error('模板更新失败，退出码 ' + state.exitCode)
          return
        }
        offset = String(state.offset)
        await new Promise((resolve) => setTimeout(resolve, 650))
      }
    },
  }
}
