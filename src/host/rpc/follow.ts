/**
 * dsh-workflow-lite — `follow/*`：只读来源的图的暂停 / 继续。
 *
 * 只读图不能执行（四道防线），但用户可以停掉正在跑的那一轮、再发一句「继续」。
 * 两个动作都落在这张图所属的**实例**上：暂停 = `agent.cancel({ kind: 'user' })`，
 * 继续 = 发一条用户消息（正文由来源补上自己的进度，核心不解析任务）。
 *
 * 核心只做通用流程：归属会话、已完成判定、停 / 发。具体「进行到第几步」由来源说。
 *
 * @module @xiaoso/dsh-workflow-lite/host/rpc/follow
 */

import type { WorkflowLiteEndpoint } from '../../shared/wire.ts'
import {
  asRecord,
  fail,
  ok,
  optionalString,
  type RpcDeps,
  type RpcResult,
  requireString,
} from './shared.ts'

const reasonOf = (error: unknown): string =>
  error instanceof Error ? error.message : String(error)

export async function dispatchFollow(
  deps: RpcDeps,
  endpoint: Extract<WorkflowLiteEndpoint, `follow/${string}`>,
  payload: unknown,
): Promise<RpcResult<unknown>> {
  switch (endpoint) {
    case 'follow/control': {
      const input = asRecord(payload)
      const action = requireString(input, 'action')
      if (action !== 'pause' && action !== 'resume') {
        return fail('invalid_args', 'action 要是 pause 或 resume')
      }
      const workflow = requireString(input, 'workflow')
      const requested = optionalString(input, 'session')
      // 只读来源的图才归这个端点管；文件图回 not_found（与以前一致）。
      if (!(await deps.graphs.isReadonly(workflow))) {
        return fail('not_found', `图 ${workflow} 不是只读来源的图`)
      }
      // 来源那一侧的工作已完成 / 已归档：只是回顾，暂停 / 继续都没有意义
      //（继续会把完成的工作再跑一轮）。**按图名判**：没有实例的图也要挡住。
      if (await deps.graphs.workflowClosedOf(workflow)) {
        return fail('blocked', '这项工作已完成/已归档，无需继续')
      }
      const id = deps.graphs.instanceIdOf(workflow)
      // 从历史恢复的实例没有正在跟随的会话：暂停 / 继续会停到「打开列表的那个会话」上（事故）。
      if (id !== undefined && deps.graphs.instanceRestoredOf(id)) {
        return fail('blocked', '这是从历史恢复的实例，没有正在跟随的会话')
      }
      // 实例记得自己属于哪个会话：用户在别的会话里打开工作流中心，也停 / 继续对的那个。
      // 没有实例（还没被打开过）或实例没记会话时，用请求里带的会话兜底。
      const session =
        (id === undefined ? undefined : deps.graphs.instanceSessionOf(id)) ?? requested
      if (session === undefined) {
        return fail('blocked', '这个实例还没有跟随的会话；先在对话里继续')
      }
      if (action === 'pause') {
        try {
          await deps.sessions.stop(session)
        } catch (error) {
          return fail('blocked', `暂停失败：${reasonOf(error)}`)
        }
        return ok({ action, message: '已暂停' })
      }
      const hint = await deps.graphs.hintOf(workflow, session)
      // 以 user 来源发进会话；正文末尾注明来源（DSH 的 MessageSource 是封闭的已知 kind，
      // 不新增自定义来源——模型看到的是正文，不是 source 元数据）。
      const text = hint === undefined ? '继续。（来自工作流画布）' : `${hint}（来自工作流画布）`
      try {
        await deps.sessions.send(session, text)
      } catch (error) {
        return fail('blocked', `继续失败：${reasonOf(error)}`)
      }
      return ok({ action, message: text })
    }

    default: {
      const exhaustive: never = endpoint
      throw new Error(`unknown endpoint ${String(exhaustive)}`)
    }
  }
}
