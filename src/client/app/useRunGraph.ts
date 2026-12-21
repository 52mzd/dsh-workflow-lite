/**
 * dsh-workflow-lite — 实例视图里改图：一份只在本地的编辑器（和模板编辑同一个状态机），不自动存。
 *
 * 图的改动和状态的改动攒在同一条草稿栏里（「已改 x 处」），用户点「保存并通知模型」才一起交给 host。
 * 改到一半切走再回来接着改：改过的图按实例存在浏览器里，基线（planId）对不上就作废。
 *
 * 检查和模板用同一套规则（`shared/validate.ts` 的四级）：顶栏的检查结果列全部，画布按它标卡片；
 * 挡保存的只有保存级、编译级，而且只在改过图时才挡（没改过就是建实例时那张，不该拦着改状态）。
 *
 * @module @xiaoso/dsh-workflow-lite/client/app/useRunGraph
 */

import {
  useCallback,
  useDeferredValue,
  useEffect,
  useLayoutEffect,
  useMemo,
  useReducer,
  useRef,
  useState,
} from 'react'
import { type GraphChange, graphChanges } from '../../shared/graphDiff.ts'
import type { ValidationProblem, WorkflowDocument } from '../../shared/types.ts'
import { validateDocument } from '../../shared/validate.ts'
import { type Edit, initialState, reduce, type Selection } from '../model/editor.ts'
import { revertChange } from '../model/runGraph.ts'
import type { SideHistory } from '../model/runHistory.ts'
import type { RunDraft } from './runWrites.ts'

export interface RunGraph {
  /** 改到现在的图；基线还没到时是 `null`。 */
  doc: WorkflowDocument | null
  /** 改之前那版。 */
  base: WorkflowDocument | null
  /** 改之前那版的 planId（保存时交给 host 核对）。 */
  basePlan: string | null
  selection: Selection
  /** 比基线改了什么（一处一项，按 `shared/graphDiff.ts` 数）。 */
  changes: GraphChange[]
  /** 改完的图保存不了的问题（保存级、编译级；没改过图时为空）：保存按钮按住。 */
  problems: ValidationProblem[]
  /** 这张图的全部检查结果（四级，和模板同一套规则）：顶栏的检查结果、画布上的标记。 */
  report: ValidationProblem[]
  /**
   * 按改到现在的图当场再查一遍挡保存的问题。`problems` / `report` 打字时晚一拍跟上（见下），
   * 保存这一下要以眼前的图为准。
   */
  problemsNow(): ValidationProblem[]
  /** 图的撤销栈。 */
  history: SideHistory
  edit(edit: Edit): void
  select(selection: Selection): void
  seal(): void
  undo(): void
  redo(): void
  /** 丢掉重做栈（状态那边有了新的一步）。 */
  dropRedo(): void
  /** 单独撤回清单里的一处。 */
  revert(change: GraphChange): void
  /** 放弃图的全部改动。 */
  discard(): void
}

/** 实例的图校验不看节点数上限（建实例时已经过了一遍，上限由 host 再把关）。 */
const NO_LIMIT = Number.MAX_SAFE_INTEGER

export function useRunGraph(
  id: string,
  /** host 给的快照（已补好位置）与它的 planId；还没读回来是 `null`。 */
  source: { planId: string; doc: WorkflowDocument } | null,
  workflow: string | undefined,
  local: RunDraft,
): RunGraph {
  const [state, dispatch] = useReducer(reduce, initialState)
  const [base, setBase] = useState<{ id: string; planId: string; doc: WorkflowDocument } | null>(
    null,
  )
  const loaded = useRef<string | null>(null)
  const selectionRef = useRef(state.selection)
  selectionRef.current = state.selection

  /** 换一份基线：历史从头开始，选中的东西还在就留着。 */
  const reset = useCallback((doc: WorkflowDocument, planId: string): void => {
    dispatch({ type: 'loaded', name: planId, doc, baseHash: planId, problems: [] })
    dispatch({ type: 'select', selection: selectionRef.current })
  }, [])

  const current = base?.id === id ? base : null
  const doc = current === null ? null : state.doc
  const changes = useMemo(
    () => (current === null || doc === null ? [] : graphChanges(current.doc, doc)),
    [current, doc],
  )

  useEffect(() => {
    if (source === null) return
    const key = `${id}:${source.planId}`
    if (loaded.current === key) return
    const sameInstance = loaded.current?.startsWith(`${id}:`) === true
    // 轮询可能先于保存回执到达。外部版本也不能盖掉还在处理的冲突草稿。
    if (sameInstance && changes.length > 0) return
    const stored = local.document
    const restore = stored && (stored.base === source.planId || local.failed || local.saving)
    const planId = restore ? stored.base : source.planId
    loaded.current = `${id}:${planId}`
    setBase({ id, planId, doc: source.doc })
    if (!sameInstance) selectionRef.current = null
    reset(source.doc, planId)
    if (restore) dispatch({ type: 'replaceDoc', doc: stored.doc })
  }, [id, source, reset, local, changes.length])

  // 只登记当前版本。序列化在停手、切走或关闭时进行，撤回全部改动会取消旧定时写入。
  useLayoutEffect(() => {
    if (current === null || doc === null) return
    local.stageGraph(changes.length === 0 ? null : { base: current.planId, doc })
  }, [current, doc, changes.length, local])
  useLayoutEffect(() => {
    local.onGraphCommit = (saved, planId) => {
      setBase({ id, planId, doc: saved })
      reset(saved, planId)
      if (local.document) dispatch({ type: 'replaceDoc', doc: local.document.doc })
    }
    return () => {
      local.onGraphCommit = undefined
    }
  }, [id, local, reset])
  // 检查结果按「晚一拍」的那份图算：打字时按键那一帧不等它，空闲时跟上（挡保存的另见 problemsNow）。
  const settled = useDeferredValue(doc)
  const checked = useMemo(
    () =>
      settled === null
        ? null
        : validateDocument(settled, { workflowName: workflow ?? 'workflow', maxNodes: NO_LIMIT }),
    [settled, workflow],
  )
  const report = useMemo(
    () =>
      checked === null
        ? []
        : [...checked.save, ...checked.compile, ...checked.warning, ...checked.hint],
    [checked],
  )
  const problems = useMemo(
    () => (checked === null || changes.length === 0 ? [] : [...checked.save, ...checked.compile]),
    [checked, changes.length],
  )
  const problemsNow = useCallback((): ValidationProblem[] => {
    if (doc === null || changes.length === 0) return []
    const now = validateDocument(doc, { workflowName: workflow ?? 'workflow', maxNodes: NO_LIMIT })
    return [...now.save, ...now.compile]
  }, [doc, changes.length, workflow])
  const history = useMemo<SideHistory>(
    () => ({ past: state.past.length, future: state.future.length, seq: state.historySeq }),
    [state.past.length, state.future.length, state.historySeq],
  )

  const edit = useCallback((next: Edit): void => dispatch(next), [])
  const select = useCallback(
    (selection: Selection): void => dispatch({ type: 'select', selection }),
    [],
  )
  const seal = useCallback((): void => dispatch({ type: 'seal' }), [])
  const undo = useCallback((): void => dispatch({ type: 'undo' }), [])
  const redo = useCallback((): void => dispatch({ type: 'redo' }), [])
  const dropRedo = useCallback((): void => dispatch({ type: 'dropFuture' }), [])
  const revert = useCallback(
    (change: GraphChange): void => {
      if (current === null || doc === null) return
      dispatch({ type: 'replaceDoc', doc: revertChange(current.doc, doc, change) })
    },
    [current, doc],
  )
  const discard = useCallback((): void => {
    if (current !== null) reset(current.doc, current.planId)
  }, [current, reset])
  return {
    doc,
    base: current?.doc ?? null,
    basePlan: current?.planId ?? null,
    selection: current === null ? null : state.selection,
    changes,
    problems,
    report,
    problemsNow,
    history,
    edit,
    select,
    seal,
    undo,
    redo,
    dropRedo,
    revert,
    discard,
  }
}
