import {
  artifactEvidence,
  resolveSteps,
  SPECRUNE_STEP_PRESETS,
  type TaskFact,
} from '../../../src/sources/specrune/projection.ts'
import {
  parseWorkflowSteps,
  stepFromText,
  type TriggeredStep,
} from '../../../src/sources/specrune/stepDefinitions.ts'
import type { Step } from './document'

interface TaskSnapshot {
  id: string
  title: string
  status: string
  archived: boolean
  raw: Record<string, unknown>
  files: string[]
  prd: string
  stale?: boolean
  phase?: string
  workflow?: string
  fileSizes?: Record<string, number>
}

const standardSteps = Object.entries(SPECRUNE_STEP_PRESETS).map(([id, preset]) => ({
  id,
  title: preset.label,
}))

function taskPhase(task: TaskSnapshot): TaskFact['phase'] {
  if (task.phase === 'plan' || task.phase === 'execute' || task.phase === 'finish')
    return task.phase
  if (task.status === 'completed') return 'finish'
  return task.status === 'in_progress' ? 'execute' : 'plan'
}

/**
 * Evidence is chronological, scoped to this task, and consists of explicit step IDs
 * or command invocations. Never treat chat contents or a phase fallback as proof.
 */
export function projectTask(task: TaskSnapshot, evidence: readonly string[] = []): Step[] {
  if (task.stale) return []
  const phase = taskPhase(task)
  const parsed = parseWorkflowSteps(task.workflow ?? '')
  const defs = parsed.length ? parsed : standardSteps
  const ids = new Set(defs.map(({ id }) => id))
  const fresh: TriggeredStep[] = []
  for (const item of evidence) {
    const id = ids.has(item) ? item : stepFromText(item)
    if (id && ids.has(id)) fresh.push({ id, via: 'main' })
  }
  const artifacts = artifactEvidence(
    (name) =>
      task.fileSizes?.[name] ?? (name === 'prd.md' ? new TextEncoder().encode(task.prd).length : 0),
  )
  const shown = resolveSteps({ defs, phase, projection: null, fresh, artifacts })
  const observed = new Set([...fresh, ...artifacts].map(({ id }) => id))
  const latest = fresh.at(-1)?.id
  const currentIndex = latest
    ? shown.findIndex(({ id }) => id === latest)
    : shown.findIndex(({ id }) => id.startsWith(phase === 'execute' ? '2.' : '1.') && id !== '1.0')
  return shown.map(({ id, title }, index) => {
    const preset = SPECRUNE_STEP_PRESETS[id]
    return {
      id,
      title: preset?.label ?? title,
      description: preset?.description ?? title,
      done: observed.has(id) && (phase === 'finish' || index < currentIndex),
    }
  })
}
