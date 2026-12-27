import { measurePath, sampleOrientedPath } from '../../src/client/model/pathSample.ts'
import { buildRoutes, type RouteBase } from '../../src/client/ui/canvas/flow/buildRoutes.ts'
import { detour } from '../../src/client/ui/canvas/lines/route.ts'
import { idKey } from '../../src/shared/model.ts'
import type { WorkflowDocument, WorkflowEdge } from '../../src/shared/types.ts'

const card = { width: 310, height: 86 }

function displayWire({ source: from, target: to, data }: WorkflowEdge) {
  const when = data?.when
  return {
    from,
    to,
    ...(when === 'pass' || when === 'fail' ? { when } : {}),
    ...(data?.handoff === false && { orderOnly: true }),
  }
}

// The original canvas routes its own edges. Keep their display metadata
// even when the native preview cannot afford a fully sampled drawing.
export function launcherDiagram(document: WorkflowDocument, taken: ReadonlySet<string>) {
  return sampledDiagram(document, taken) ?? { wires: document.edges.map(displayWire) }
}

// Only the launcher's visible steps and links participate in routing. Translate
// before routing so the native view can draw every layer in the same viewBox.
function sampledDiagram(document: WorkflowDocument, taken: ReadonlySet<string>) {
  const { nodes, edges } = document
  if (!nodes.length || nodes.length > 64 || edges.length > 128) return
  try {
    const left = Math.min(...nodes.map((n) => n.position.x))
    const top = Math.min(...nodes.map((n) => n.position.y))
    const doc = {
      ...document,
      nodes: nodes.map((node) => ({
        ...node,
        position: { x: 50 + node.position.x - left, y: 12 + (node.position.y - top) * 1.25 },
      })),
    }
    const sizes = new Map(nodes.map(({ id }) => [id, card]))
    const routeBase: { current: RouteBase | null } = { current: null }
    const routes = buildRoutes({ doc, sizes, dragging: {}, sized: 0, routeBase })
    if (!routeBase.current) return
    const { rects } = routeBase.current
    const boxes = nodes.map(({ id }) => {
      const { x, y, w, h } = rects.get(idKey(id))!
      return { id, x, y, w, h }
    })
    const width = Math.max(...boxes.map((b) => b.x + b.w)) + 78
    const height = Math.max(
      ...boxes.map((b) => b.y + b.h + 12),
      ...[...routes.lanes.values()].map((lane) => lane + 18),
    )
    if (!Number.isFinite(width) || !Number.isFinite(height)) return
    const wires = []
    for (const edge of edges) {
      const { id } = edge
      const wire = displayWire(edge)
      const a = rects.get(idKey(wire.from))
      const b = rects.get(idKey(wire.to))
      const lane = routes.lanes.get(id)
      if (!a || !b || lane === undefined) return
      const [path, cx, labelY] = detour(
        a.x + a.w,
        a.y + a.h / 2,
        b.x - 8,
        b.y + b.h / 2,
        lane,
        routes.shifts.get(id),
      )
      const measured = measurePath(path)
      if (!measured || !Number.isFinite(measured.length)) return
      const { length } = measured
      // Match FlowStreaks' density and continuous angles, in radians.
      const count = Math.max(16, Math.min(72, Math.round(length / 8)))
      wires.push({
        ...wire,
        path,
        labelX: routes.labels.get(id) ?? cx,
        labelY,
        length,
        ...(taken.has(id) &&
          !wire.orderOnly && {
            samples: sampleOrientedPath(measured, count).map(({ x, y, angle }) => [x, y, angle]),
          }),
      })
    }
    return { width, height, boxes, wires }
  } catch {
    // Geometry is optional. A routing failure must not hide the verified trail.
    return
  }
}
