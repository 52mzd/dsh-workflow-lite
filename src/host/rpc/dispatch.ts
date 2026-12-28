/** Shared endpoint dispatcher for the DSH and desktop transports. */
import type { WorkflowLiteEndpoint } from '../../shared/wire.ts'
import { dispatchConfig } from './config.ts'
import { dispatchFollow } from './follow.ts'
import { dispatchGraph } from './graph.ts'
import { dispatchHost } from './hostAccess.ts'
import { dispatchMemory } from './memory.ts'
import { dispatchPack } from './pack.ts'
import { dispatchPlan } from './plan.ts'
import { dispatchRemote } from './remote.ts'
import { dispatchRun } from './run.ts'
import type { RpcDeps, RpcResult } from './shared.ts'
import { dispatchTrigger } from './trigger.ts'

// ─────────────────────────────────────────────────────────────
// 分派
// ─────────────────────────────────────────────────────────────

/** endpoint 是否属于 `<group>/*` 这一组（同时把类型收窄到这一组）。 */
function inGroup<Group extends string>(
  endpoint: WorkflowLiteEndpoint,
  group: Group,
): endpoint is Extract<WorkflowLiteEndpoint, `${Group}/${string}`> {
  return endpoint.startsWith(`${group}/`)
}

export async function dispatch(
  deps: RpcDeps,
  endpoint: WorkflowLiteEndpoint,
  payload: unknown,
): Promise<RpcResult<unknown>> {
  if (inGroup(endpoint, 'graph')) return dispatchGraph(deps, endpoint, payload)
  if (inGroup(endpoint, 'follow')) return dispatchFollow(deps, endpoint, payload)
  if (inGroup(endpoint, 'plan')) return dispatchPlan(deps, endpoint, payload)
  if (inGroup(endpoint, 'run')) return dispatchRun(deps, endpoint, payload)
  if (inGroup(endpoint, 'trigger')) return dispatchTrigger(deps, endpoint, payload)
  if (inGroup(endpoint, 'memory')) return dispatchMemory(deps, endpoint, payload)
  if (inGroup(endpoint, 'host')) return dispatchHost(deps, endpoint, payload)
  if (inGroup(endpoint, 'config')) return dispatchConfig(deps, endpoint, payload)
  if (inGroup(endpoint, 'pack')) return dispatchPack(deps, endpoint, payload)
  if (inGroup(endpoint, 'remote')) return dispatchRemote(deps, endpoint, payload)
  const exhaustive: never = endpoint
  throw new Error(`unknown endpoint ${String(exhaustive)}`)
}
