/**
 * dsh-workflow-lite — `plan/build`：把工作流编译成计划文本。
 *
 * 文件图照旧从仓储读盘；派生图没有图文件，改用**实例 / 投影里的 document** 编译
 * （`compileDocument` 只吃读进来的图，不碰磁盘）。
 *
 * @module @xiaoso/dsh-workflow-lite/host/rpc/plan
 */

import type { WorkflowDocument } from '../../shared/types.ts'
import type { WorkflowLiteEndpoint } from '../../shared/wire.ts'
import { type CompileOptions, compileDocument, compileWorkflow } from '../plan.ts'
import {
  asRecord,
  failFrom,
  ok,
  optionalString,
  type RpcDeps,
  type RpcResult,
  requireString,
} from './shared.ts'

/**
 * 只读来源那张图当前该编译的 document：图归来源算（实例 → 投影 → 现场），核心只取结果。
 * 不是只读来源的图就回 `undefined`（由调用方走文件图的原路径）。
 */
async function readonlyDocument(
  deps: RpcDeps,
  name: string,
): Promise<WorkflowDocument | undefined> {
  if (!(await deps.graphs.isReadonly(name))) return undefined
  return (await deps.graphs.graphOf(name))?.document
}

export async function dispatchPlan(
  deps: RpcDeps,
  endpoint: Extract<WorkflowLiteEndpoint, `plan/${string}`>,
  payload: unknown,
): Promise<RpcResult<unknown>> {
  switch (endpoint) {
    case 'plan/build': {
      const input = asRecord(payload)
      const name = requireString(input, 'name')
      const goal = optionalString(input, 'goal')
      const cwd = optionalString(input, 'cwd')
      const options: CompileOptions = {
        ...(input.full === true ? { full: true } : {}),
        ...(goal === undefined ? {} : { goal }),
      }
      // 只读来源的图没有图文件可读：图由来源算，核心只负责编译。
      const document = await readonlyDocument(deps, name)
      if (document !== undefined) {
        // 只读来源的图没有保存级问题（图是现场算出来的），`problems` 给空表。
        const compiled = await compileDocument(deps.dataDir(), name, document, [], options, cwd)
        if (!compiled.ok) return failFrom(compiled.error)
        return ok(compiled.result)
      }
      const outcome = await compileWorkflow(deps.repository, deps.dataDir(), name, options, cwd)
      if (!outcome.ok) return failFrom(outcome.error)
      return ok(outcome.result)
    }

    default: {
      const exhaustive: never = endpoint
      throw new Error(`unknown endpoint ${String(exhaustive)}`)
    }
  }
}
