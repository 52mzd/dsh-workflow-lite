import type { GoalStatus, GoalView } from './GoalQuery'

export type GoalOperation = 'open' | 'copy' | 'cancel'
export type GoalScope = { running: boolean; taskStatus: string }
export type ResumeDraft = { verify?: string; assertion?: string; rounds?: string }
type Resume = { verify?: string; assertion?: string; rounds?: number }

// An empty list is an instruction to reuse the saved profile. No list at all
// means the driver cannot tell us which parts of the original plan it needs.
function resumeBlock(status: GoalStatus) {
  const { recovery, requiredFlags: flags, rounds } = status
  if (status.incompatible || !recovery || recovery === 'inspect') return '请先人工核对原运行。'
  if (!flags || !rounds) return '旧记录缺少恢复参数或复审上限，请在原终端核对。'
  if (
    flags.some((flag) => !['--verify', '--assertion', '--rounds'].includes(flag)) ||
    new Set(flags).size !== flags.length ||
    flags.includes('--rounds') !== (recovery === 'extend-rounds') ||
    (recovery === 'extend-rounds' && rounds >= 50) ||
    (recovery === 'add-assertion' && !flags.includes('--assertion')) ||
    !!status.pending !== (recovery === 'reconcile')
  )
    return '无法核实恢复参数，请在原终端核对。'
}

function resumeInput(status: GoalStatus, draft: ResumeDraft): Resume | undefined {
  const input: Resume = {}
  const flags = status.requiredFlags
  if (!flags || !status.rounds) return
  if (flags.includes('--verify')) {
    if (!draft.verify?.trim()) return
    try {
      const args = JSON.parse(draft.verify)
      if (
        !Array.isArray(args) ||
        !args.length ||
        args.some((v) => typeof v !== 'string' || !v || v.includes('\0'))
      )
        return
    } catch {
      return
    }
    input.verify = draft.verify.trim()
  }
  if (flags.includes('--assertion')) {
    if (!draft.assertion?.trim() || /[\x00-\x1f\x7f\u2028\u2029]/.test(draft.assertion)) return
    input.assertion = draft.assertion
  }
  if (flags.includes('--rounds')) {
    if (!draft.rounds || !/^[1-9]\d?$/.test(draft.rounds)) return
    const rounds = Number(draft.rounds)
    if (rounds <= status.rounds || rounds > 50) return
    input.rounds = rounds
  }
  return input
}

// Both rendering and dispatch use the same snapshot. Native code verifies
// ownership and authorization again before preparing any handoff.
export function goalActions(view: GoalView, scope: GoalScope) {
  const { facts, session, status, preview, handoff } = view
  // An archive in flight can still belong to a previous binding at this path.
  const controllable = status?.reason === 'active' && status.pending !== 'archive'
  const closing =
    scope.taskStatus === 'completed' && (status?.next === 'archive' || status?.pending === 'finish')
  const block =
    (preview ?? status)?.actionBlock ||
    status?.stopBlock ||
    (scope.running && '工作台正在执行其他作业，结束后请重新核对。') ||
    (!closing && (facts?.block || (scope.taskStatus !== 'in_progress' && '当前任务无法执行。'))) ||
    (!facts?.valid && '请先修复任务材料中的问题。') ||
    (!!facts?.parent?.warnings.length && '请先核对父任务的依赖提醒。') ||
    (status && controllable && resumeBlock(status))
  const current = !!session && !!facts && !facts.unavailable && !view.sending && !view.pending
  const terminal = !block && (status ? controllable : !!preview)
  const resume = status && terminal ? resumeInput(status, view.draft ?? {}) : undefined
  const ready = current && terminal && (!status || !!resume)
  return {
    block,
    terminal,
    resume,
    open: ready && !handoff,
    copy: ready && handoff?.op !== 'copy',
    cancel:
      current &&
      controllable &&
      !status.stopBlock &&
      !scope.running &&
      (!handoff || handoff.canCopy === true),
  }
}
