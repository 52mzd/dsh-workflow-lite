import { isRelayHost, isWorkflowHost, type RelayHost, type Run } from './model'

export interface StageRef<R extends Run<RelayHost> = Run> {
  run: R
  index: number
}

export interface ClientSession<R extends Run<RelayHost> = Run> extends StageRef<R> {
  session: string
  host: R['plan']['stages'][number]['host']
  title: string
  status: Run['status']
}

// A handoff creates a session per stage. Continuing a session creates a new
// report, so select the latest occurrence without dropping its sibling stages.
// The shared canvas protocol addresses sessions by ID alone. The desktop
// session browser can distinguish two clients with the same ID.
export function clientSessions<R extends Run<RelayHost>>(
  runs: readonly R[],
  scope: 'session' | 'client' = 'session',
): ClientSession<R>[] {
  const seen = new Set<string>()
  const rows: ClientSession<R>[] = []
  for (const run of [...runs].sort((a, b) => b.updated - a.updated)) {
    const { stages, name } = run.plan
    for (let index = Math.min(run.index, run.outputs.length - 1); index >= 0; --index) {
      const session = run.outputs[index]?.session
      const step = stages[index]
      if (!session || !isRelayHost(step?.host)) continue
      // Filter before ID deduplication so a relay-only session can never
      // displace an addressable workflow session with the same identifier.
      if (scope === 'session' && !isWorkflowHost(step.host)) continue
      const key = scope === 'client' ? step.host + ':' + session : session
      if (seen.has(key)) continue
      seen.add(key)
      rows.push({
        run,
        index,
        session,
        host: step.host,
        title: stages.length > 1 ? name + ' · ' + (index + 1) + '. ' + step.title : name,
        status: index === run.index ? run.status : 'finished',
      })
    }
  }
  return rows
}
