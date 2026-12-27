import { presetAppearance } from '../../../../../src/shared/appearance'
import { makeEdgeId } from '../../../../../src/shared/model'
import type { NodeStatus } from '../../../../../src/shared/runState'
import type { StepNode, WorkflowEdge } from '../../../../../src/shared/types'
import { SPECRUNE_STEP_PRESETS } from '../../../../../src/sources/specrune/projection'
import type { Snapshot } from './projection'

export interface MonitorDiagram {
  rev: number
  current: number
  incoming: number
  paused: boolean
  nodes: { id: string; title: string; status: NodeStatus; round: number }[]
  edges: { from: number; to: number; when?: string; orderOnly?: boolean; taken: boolean }[]
}

// Adapt the confirmed graph for the original WorkflowView. Only presentation
// changes here: maintain phase boundaries, with 1–3 cards per row. In
// particular, never infer an edge or a running step from the order of cards.
export function monitorProjection(frame: MonitorDiagram, width: number): Snapshot {
  const cols = width < 560 ? 1 : width < 900 ? 2 : 3
  let col = 0,
    row = -1,
    phase = ''
  const progress: Snapshot['progress'] = { nodes: {}, taken: [] }
  const nodes: StepNode[] = frame.nodes.map(({ id, title, status, round }) => {
    const next = id.split('.')[0]
    if (next !== phase || col === cols) {
      row++
      col = 0
      phase = next
    }
    const preset = SPECRUNE_STEP_PRESETS[id]
    const appearance =
      preset && preset.label === title
        ? {
            description: preset.description,
            ...presetAppearance(preset.preset),
          }
        : {}
    progress.nodes[id] = { status, round, incoming: null }
    return {
      id,
      type: 'wfNode',
      position: { x: 80 + col++ * 350, y: 80 + row * 154 },
      data: { label: [id, title].filter(Boolean).join(' '), ...appearance },
    }
  })
  const edges: WorkflowEdge[] = frame.edges.map(({ from, to, when, orderOnly, taken }, index) => {
    const source = nodes[from].id,
      target = nodes[to].id
    const id = makeEdgeId(source, target, when)
    if (taken) progress.taken.push(id)
    if (!frame.paused && index === frame.incoming && to === frame.current && taken && !orderOnly)
      progress.nodes[target].incoming = id
    return {
      id,
      source,
      target,
      sourceHandle: null,
      targetHandle: null,
      data: { ...(when && { when }), ...(orderOnly && { handoff: false }) },
    }
  })
  return {
    name: 'SpecRune',
    document: { nodes, edges, viewport: { x: 0, y: 0, zoom: 1 } },
    progress,
  }
}
