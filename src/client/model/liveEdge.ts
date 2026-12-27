/**
 * dsh-workflow-lite — 编辑和展示画布共用的已走连线高亮规则。
 *
 * @module @xiaoso/dsh-workflow-lite/client/model/liveEdge
 */

import type { GraphNodeProgress } from '../../shared/wire/graph.ts'

/** 进度来源能区分本次来线时，只点亮这条线。缺省时沿用当前视图对已走入边的规则。 */
export function isLiveEdge(
  id: string,
  target: GraphNodeProgress | undefined,
  allowImplicit = true,
): boolean {
  return (
    target?.status === 'running' &&
    (target.incoming === undefined ? allowImplicit : target.incoming === id)
  )
}
