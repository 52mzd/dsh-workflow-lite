import { connect } from './index'
import { type MonitorDiagram, monitorProjection } from './monitorProjection'
import './monitorCanvas.css'

const post = (message: object) =>
  (window as Window & { nsgo?: { postMessage(s: string): void } }).nsgo?.postMessage(
    JSON.stringify(message),
  )
const fail = () => post({ type: 'error' })
const canvas = document.getElementById('orbit')!
const task = { id: 'monitor', root: 'local', title: 'SpecRune', updated: 0 }
let pending = 0
let shown: MonitorDiagram | undefined
const studio = connect({
  holder: canvas,
  get: async () => ({ docs: {} }),
  onStep(id, owner) {
    if (!shown || owner !== task.id || pending !== shown.rev) return
    const index = shown.nodes.findIndex((node) => node.id === id)
    if (index >= 0) post({ type: 'pick', rev: shown.rev, index })
  },
})
window.addEventListener('message', async ({ source, origin, data }) => {
  if (source !== null || origin !== '' || typeof data !== 'string') return
  try {
    const frame: MonitorDiagram = JSON.parse(data)
    if (!Number.isSafeInteger(frame?.rev) || frame.rev <= pending) return
    pending = frame.rev
    canvas.dataset.paused = String(frame.paused)
    await studio.project(
      { ...task, revision: String(frame.rev) },
      monitorProjection(frame, window.innerWidth),
    )
    if (pending !== frame.rev) return
    shown = frame
    studio.highlight(frame.nodes[frame.current]?.id ?? '')
  } catch {
    fail()
  }
})
window.addEventListener('keydown', (event) => {
  if (event.key === 'Escape' && !event.defaultPrevented) post({ type: 'exit' })
})
window.addEventListener('error', fail)
window.addEventListener('unhandledrejection', fail)
window.addEventListener('pagehide', () => studio.dispose(), { once: true })
post({ type: 'ready' })
