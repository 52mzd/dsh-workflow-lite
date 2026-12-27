/**
 * dsh-workflow-lite — 「执行」：先存盘再建实例再发话、执行前的提问。
 *
 * 在哪执行由 `useWhere` 给：会话页 tab 默认在本工作区新建会话；侧边栏页面在选的工作区新建，没选过不让建。
 *
 * @module @xiaoso/dsh-workflow-lite/client/ui/shell/workflowView/useLaunch
 */

import { useCallback, useMemo, useRef, useState } from 'react'
import { isInput } from '../../../../shared/model.ts'
import { resolveSessionChoice } from '../../../../shared/sessionChoice.ts'
import { sessionTitle } from '../../../../shared/sessionTitle.ts'
import type { InputAnswer } from '../../../../shared/types.ts'
import { openChosenSession } from '../../../app/agents.ts'
import type { SessionBridge } from '../../../app/sessions.ts'
import type { Runs } from '../../../app/useRuns.ts'
import type { Workflow } from '../../../app/useWorkflow.ts'
import type { LocaleKey, T } from '../../../i18n.ts'
import { fallbackNote } from '../../../model/sessionChoice.ts'
import { errorMessage, type WorkflowLiteRpc } from '../../../rpc.ts'
import type { FollowControl } from '../followControls.ts'
import type { Where } from './useWhere.ts'

/** 「执行」不可用的原因（纯函数：顺序即优先级，测试直接调）。 */
export function launchBlockedReason(input: {
  bridge: boolean
  session: string | undefined
  /** 侧边栏页面里可以先选工作区，不需要绑着一个会话。 */
  choosable?: boolean
  followOnly: boolean
  conflict: boolean
  problems: readonly { level: string }[]
}): LocaleKey | null {
  if (!input.bridge) return 'launch.noBridge'
  // 派生图先于「没有会话」：没有当前会话时也要显示跟随提示（暂停/继续由 host 从实例记录解析会话）。
  if (input.followOnly) return 'launch.followOnly'
  if (input.session === undefined && !input.choosable) return 'launch.noSession'
  if (input.conflict) return 'launch.conflict'
  if (input.problems.some((p) => p.level === 'save' || p.level === 'compile')) {
    return 'launch.fixFirst'
  }
  return null
}

export interface LaunchInput {
  rpc: WorkflowLiteRpc
  /** 会话列表与发消息；宿主缺相应服务时没有。 */
  sessions: SessionBridge | undefined
  where: Where
  t: T
  wf: Workflow
  runs: Runs
  openRun(id: string): void
  /** 本会话上一次见到的当前实例（执行后先记下，免得把自己建的实例当成「新实例」提示）。 */
  seenCurrent: React.RefObject<string | undefined | null>
}

export function useLaunch(input: LaunchInput): {
  starting: boolean
  launchBlocked: LocaleKey | null
  canCreate: boolean
  /** 派生图上的暂停 / 继续（顶栏用）。 */
  follow: FollowControl
  startRun(target: string | null, answers?: Record<string, InputAnswer>): Promise<void>
  asking: { target: string | null } | null
  setAsking: React.Dispatch<React.SetStateAction<{ target: string | null } | null>>
  lastAnswers: React.RefObject<Map<string, Record<string, InputAnswer>>>
  launch(target: string | null): void
} {
  const { rpc, sessions, where, t, wf, runs, openRun, seenCurrent } = input
  const { state } = wf
  const { session: here, sessionRows } = where
  const { cwd: workspaceCwd, unchosen } = where.workspace
  const [starting, setStarting] = useState(false)
  /** 派生图只读（防线②）：就算绕过 UI，host 的 run/start 也会拒。 */
  const followEntry =
    state.name === null
      ? undefined
      : wf.catalog?.workflows.find((entry) => entry.name === state.name && entry.readonly === true)
  const followOnly = state.readOnly || followEntry !== undefined
  const launchBlocked = launchBlockedReason({
    bridge: sessions?.available() === true,
    session: here,
    choosable: where.workspace.choosable,
    followOnly,
    conflict: wf.conflict !== null,
    problems: state.problems,
  })
  const canCreate = sessions?.canCreate() === true
  /**
   * 执行：先把没存的改动存下去（实例拿磁盘上的那份做快照），要新建会话就先建好，建实例，
   * 再往目标会话发那句话，然后跳过去看它跑。发不出去就把刚建的实例删掉，不留一个没人认领的实例。
   * 新建的会话按画布上这张工作流的设置带上预设、装上模型，执行方式是 Agent 团队时打开团队模式（发进现成的会话不动它的）；
   * 用不上的回退默认、照常执行，发完提示一句。
   *
   * @param target - 会话 id；`null` = 在执行的工作区新建一个会话。
   * @param answers - 用户在「执行前填写」里的回答（图里有输入节点时）。
   */
  const startRun = useCallback(
    async (target: string | null, answers?: Record<string, InputAnswer>): Promise<void> => {
      const name = state.name
      const bridge = sessions
      if (name === null || bridge === undefined || followOnly) return
      setStarting(true)
      try {
        if (target === null && unchosen) throw new Error(t('launch.pickWorkspace'))
        if (!(await wf.flush())) throw new Error(t('launch.unsaved'))
        const opened =
          target === null
            ? await openChosenSession(
                rpc,
                here,
                resolveSessionChoice(undefined, state.doc?.settings),
                (preset) => bridge.create(here, workspaceCwd, preset),
                {
                  title: sessionTitle(name, t('launch.titleManual'), new Date()),
                  team: state.doc?.settings?.mode === 'team',
                },
              )
            : { session: target, fallbacks: [], agent: undefined, catalog: null }
        const { session } = opened
        const row = sessionRows.find((candidate) => candidate.id === session)
        const cwd = row?.cwd ?? (target === null ? workspaceCwd : undefined)
        const started = await rpc.call('run/start', {
          workflow: name,
          session,
          ...(cwd === undefined ? {} : { cwd }),
          ...(answers === undefined ? {} : { answers }),
          ...(opened.agent === undefined ? {} : { agent: opened.agent }),
        })
        try {
          await bridge.deliver(session, started.prompt)
        } catch (error) {
          await rpc.call('run/delete', { id: started.instance.id, withState: true }).catch(() => {})
          throw error
        }
        await runs.refresh()
        if (opened.fallbacks.length > 0) {
          wf.notify(fallbackNote(t, opened.catalog, opened.fallbacks))
        }
        if (session === here) {
          // 本会话：留在这个 tab 看刚开的实例，提一句对话在「对话」tab 里
          // （宿主只让视图把焦点交给声明收它的 tab，「对话」不收，插件切不过去）。
          seenCurrent.current = started.instance.id
          openRun(started.instance.id)
          wf.notify(t('launch.startedHere'))
        } else if (!bridge.open(session)) {
          wf.notify(t('launch.sent').replace('{title}', row?.title ?? session))
        }
      } catch (error) {
        wf.notify(`${t('launch.failed')}：${errorMessage(error)}`, 'error')
      } finally {
        setStarting(false)
      }
    },
    [
      state.name,
      state.doc?.settings,
      followOnly,
      sessions,
      rpc,
      here,
      unchosen,
      wf,
      t,
      sessionRows,
      workspaceCwd,
      runs,
      openRun,
      seenCurrent,
    ],
  )

  /**
   * 「执行」的入口：图里有输入节点就先弹「执行前填写」，填好再执行；没有就直接执行。
   * 上一次填的回答按工作流记着（只在这个视图里），再执行时预先填好。
   */
  const [asking, setAsking] = useState<{ target: string | null } | null>(null)
  const lastAnswers = useRef(new Map<string, Record<string, InputAnswer>>())
  const launch = useCallback(
    (target: string | null): void => {
      const doc = state.doc
      if (doc?.nodes.some(isInput)) {
        setAsking({ target })
        return
      }
      void startRun(target)
    },
    [state.doc, startRun],
  )
  /** 会话由 host 解析。来源身份必须来自打开的图，不能随同名列表项变化。 */
  const followAction = useCallback(
    async (action: 'pause' | 'resume'): Promise<void> => {
      const name = state.name
      if (name === null || state.view === 'definition') return
      try {
        // 没有当前会话也照样发：host 从派生实例记录里解析它属于哪个会话（R2-3）。
        const result = await rpc.call('follow/control', {
          action,
          workflow: name,
          ...(state.sourceKey && { sourceKey: state.sourceKey }),
          ...(here === undefined ? {} : { session: here }),
        })
        wf.notify(result.message)
        // 停 / 继续之后会话的 running 变了：重列一次，顶栏按钮跟着换（暂停 ⇄ 继续）。
        await wf.refreshCatalog()
      } catch (error) {
        wf.notify(`${t('launch.failed')}：${errorMessage(error)}`, 'error')
      }
    },
    [state.name, state.sourceKey, state.view, rpc, here, wf, t],
  )
  const follow = useMemo(
    () => ({
      onPause: (): void => void followAction('pause'),
      onResume: (): void => void followAction('resume'),
      // 有实例会话才有 running；任务完成时顶栏不显示暂停 / 继续（走只读提示）。
      running: followEntry?.running,
      completed: followEntry?.status === 'completed',
    }),
    [followAction, followEntry?.running, followEntry?.status],
  )
  return {
    starting,
    launchBlocked,
    follow,
    canCreate,
    startRun,
    asking,
    setAsking,
    lastAnswers,
    launch,
  }
}
