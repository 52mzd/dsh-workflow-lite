import { invoke } from '../shell'
export type HostStatus = {
  host: 'codex' | 'pi' | 'opencode' | 'claude'
  scope: string
  manageable: boolean
  dir: string
  installed: boolean
  incomplete?: boolean
  hookPlugin?: 'legacy' | 'ready' | 'repair' | 'missing'
  error?: string
}
export type ResponseData = {
  ok?: boolean
  error?: string
  err?: string
  out?: string
  hosts?: HostStatus[]
}
export async function request(active: string, path: string, method = 'GET') {
  return invoke<ResponseData>('panel_request', { active, path, method })
}

// Only the vendor page uses the Response-shaped interface. The Rust transport
// and all local surfaces consume plain JSON, including structured CLI failures.
export function panelFetch(active: string, changed: () => Promise<void>) {
  return async (path: string, init?: RequestInit) => {
    const method = init?.method || 'GET'
    let body: unknown
    try {
      if (path === '/_dsh/desktop/pick-directory') {
        body = { path: await invoke<string | null>('panel_folder') }
      } else {
        const result = await request(active, path, method)
        body = result
        if (
          method === 'POST' &&
          !result.error &&
          /^\/specrune\/project\/(create|clone|register|remove|init|import)\?/.test(path)
        )
          await changed()
      }
    } catch (e) {
      body = { error: String(e) }
    }
    return { ok: true, json: async () => body }
  }
}
