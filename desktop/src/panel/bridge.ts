import { clientNames } from '../clientHosts'
import { invoke } from '../shell'

// DSH manages its own profiles separately from the standalone adapters.
const { codex, opencode, pi } = clientNames
export const hostTitles = { codex, opencode, pi }

export type HostStatus = {
  host: keyof typeof hostTitles
  scope: string
  manageable: boolean
  dir: string
  installed: boolean
  incomplete?: boolean
  hookPlugin?: 'legacy' | 'ready' | 'update' | 'repair' | 'missing'
  localVersion?: string
  onlineVersion?: string
  receiptKit?: boolean
  receiptInstalled?: boolean
  previousReceiptInstalled?: boolean
  installedVersion?: string
  pluginVersion?: string
  goal?: {
    supported: boolean
    installed: boolean
    hook: boolean
    runtime?: string | null
    error?: string
  }
  error?: string
}
export type ResponseData = {
  ok?: boolean
  exitCode?: number
  error?: string
  err?: string
  out?: string
  hosts?: HostStatus[]
}
export async function request(active: string, path: string, method = 'GET') {
  return invoke<ResponseData>('panel_request', { active, path, method })
}
