// Convert client-specific facts once, at the edge. Keep step semantics,
// artifact rules, node coordinates and branch wiring in the original source.
import { basename } from 'pathe'
import { deriveDocument, resolveHistorySteps, shownSteps, artifactEvidence } from '../../../src/sources/specrune/graph.ts'
import { recordedStepIds, SPECRUNE_STEP_PRESETS } from '../../../src/sources/specrune/projection.ts'
import { reportedSteps } from '../../../src/sources/specrune/reportedSteps.ts'
import { reviewSteps } from '../../../src/sources/specrune/reviewSteps.ts'
import {
  parseWorkflowSteps, clearSessionCache, readCurrentStepAt, readTriggeredSteps,
} from '../../../src/sources/specrune/steps.ts'
import { mount } from './artifacts.mjs'

const defaults = Object.entries(SPECRUNE_STEP_PRESETS).map(([id, preset]) => ({ id, title: preset.label }))

function sessionsOf(calls) {
  const groups = new Map()
  for (const { session, via, tool, command, path, skill, at } of calls ?? []) {
    if (!groups.has(session)) groups.set(session, { main: [], child: [] })
    const events = groups.get(session)
    const bucket = via === 'subagent' ? events.child : events.main
    bucket.push({
      type: 'tool/call',
      time: at,
      data: { name: tool || 'exec', arguments: { command, file_path: path, name: skill } },
    })
  }
  return groups
}

async function observations(task, defs, calls) {
  const fresh = []
  let current
  for (const { main, child } of sessionsOf(calls).values()) {
    // Scope caches to this single call. Another project's similarly named
    // session must not reuse any log, including within one polling interval.
    clearSessionCache()
    // Use the plugin's lineage handling. Child file writes carry an event
    // time, unlike routine main-session edits, and may expire the cursor.
    const query = {
      readSession: async id => ({
        session: { cwd: task.repoRoot }, events: id === 'child' ? child : main,
      }),
      traceSession: child.length
        ? async () => ({ descendants: [{ session: { header: { id: 'child' } } }] })
        : undefined,
    }
    for (const step of await readTriggeredSteps(query, 'local', task.taskDir, { defs })) fresh.push(step)
    const cursor = await readCurrentStepAt(query, 'local', task.taskDir)
    if (cursor && defs.some(s => s.id === cursor.id) && (!current || cursor.at >= current.at)) {
      current = cursor
    }
  }
  return { fresh, current }
}

// Some DSH snapshots store the phase placeholder as their only shown step.
// Ask the plugin which card this definition would show without any facts.
function snapshotSteps(steps, defs, phase) {
  if (!steps?.length) return []
  const fallback = shownSteps(defs, [], phase)[0]?.id
  return steps.every(s => s.id === fallback && !s.at && !s.via && !s.inferred && !s.signal)
    ? []
    : steps
}

// Same rule as task.ts latestEvidence. It is private to the DSH host and
// importing that host would bring its storage and session services with it.
function latestEvidence(signals, byID) {
  let latest
  for (const signal of signals) {
    if (signal.inferred || signal.at === undefined || !byID.has(signal.id)) continue
    if (!latest || signal.at > latest.at) latest = signal
  }
  return latest
}

export async function project(raw) {
  const input = JSON.parse(raw)
  // Management must not authorize dispatch from display-only headings.
  if (input.DefinitionsOnly) return JSON.stringify({ steps: parseWorkflowSteps(input.Markdown, 'managed') })
  const parsed = parseWorkflowSteps(input.Markdown)
  const task = {
    taskDir: input.Dir, taskRef: input.Ref, repoRoot: input.Root, title: input.Title,
    phase: input.Phase, status: input.Status, stale: false,
  }
  mount(task.taskDir, input)
  try {
    const defs = parsed.length ? parsed : defaults
    const roles = reviewSteps(defs)
    const { fresh, current } = await observations(task, defs, input.Events)
    const previous = input.Previous ?? []
    const projection = previous.length ? { steps: previous } : null
    const snapshot = snapshotSteps(reportedSteps(input.Fresh ?? [], defs), defs, task.phase)
    const signals = [...snapshot, ...fresh]
    // Legacy DSH snapshots can mix plain labels with actual reports.
    // Keep the cards visible but only carry supported steps into history.
    const proven = recordedStepIds({ steps: snapshot })
    const supported = snapshot.filter(s => proven.has(s.id) || s.signal || s.inferred)
    const retained = [...previous, ...supported, ...fresh.filter(s => !s.inferred)]
    const known = new Set(retained.filter(s => !s.inferred).map(s => s.id))
    const { steps: recorded } = await resolveHistorySteps({
      defs, phase: task.phase, projection, fresh: signals, taskDir: task.taskDir,
    }, known)
    const historical = new Set(retained.map(s => s.id))
    const history = recorded.filter(s => historical.has(s.id))
    const artifacts = new Set(artifactEvidence(task, undefined, roles, defs).map(s => s.id))
    const evidence = recorded.filter(s => historical.has(s.id) || s.inferred || artifacts.has(s.id))
    const byID = new Map(recorded.map(step => [step.id, step]))
    const latest = latestEvidence(signals, byID)
    const stale = current && latest && latest.at > current.at && latest.id !== current.id
    const cursor = stale ? undefined : current
    const steps = input.Full ? defs.map(step => byID.get(step.id) ?? step) : recorded
    const document = deriveDocument({ task, steps, roles })
    return JSON.stringify({
      steps, recorded, evidence, history,
      cursor: cursor?.id, cursorAt: cursor?.at,
      latestID: latest?.id, latestAt: latest?.at,
      nodes: document.nodes.map(({id, position, data}) => ({
        id, ...position, label: data.label, description: data.description, prompt: data.prompt,
        file: data.items ? basename(data.items[0].value) : undefined,
      })),
      edges: document.edges.map(edge => ({
        from: edge.source, to: edge.target, when: edge.data?.when,
      })),
    })
  } finally {
    clearSessionCache()
    mount('')
  }
}
