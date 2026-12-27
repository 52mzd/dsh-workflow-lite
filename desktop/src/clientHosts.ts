// The original canvas and automated management can address only these hosts.
// Offering a client for relays and explicit continuations grants neither ability.
export const workflowHosts = ['codex', 'dsh'] as const
export const relayHosts = [...workflowHosts, 'opencode', 'pi'] as const
export type Host = (typeof workflowHosts)[number]
export type RelayHost = (typeof relayHosts)[number]
export const isWorkflowHost = (id: unknown): id is Host => workflowHosts.some((host) => host === id)
export const isRelayHost = (id: unknown): id is RelayHost => relayHosts.some((host) => host === id)
export const isReceiptHost = (id: unknown): id is 'opencode' | 'pi' =>
  id === 'opencode' || id === 'pi'

export const clientNames: Record<RelayHost, string> = {
  codex: 'Codex',
  dsh: 'DSH',
  opencode: 'OpenCode',
  pi: 'Pi',
}
export const clientName = (host?: string) => (isRelayHost(host) ? clientNames[host] : '')
