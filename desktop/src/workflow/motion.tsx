// Keep imports from the plugin UI behind this adapter. No Cordis, DSH or plugin boot.
import { useState, useSyncExternalStore, type ReactNode } from 'react'
import { FlowStreaks, StreaksMode } from '../../../src/client/ui/faces/FlowStreaks'
import { LabelLayer } from '../../../src/client/ui/faces/LabelLayer'
import { ViewCovered } from '../../../src/client/ui/kit/viewCover'
import { useSwap } from '../../../src/client/ui/motion/swap'
import frames from '../../../src/client/ui/chrome/frame.module.css'
import card from '../../../src/client/ui/faces/card.module.css'
import canvas from '../../../src/client/ui/canvas/canvas.module.css'
import overlay from '../../../src/client/ui/kit/overlay.module.css'
import shell from '../../../src/client/ui/shell/shell.module.css'
import line from '../../../src/client/ui/canvas/lines/fileLine.module.css'
import chip from '../../../src/client/ui/faces/runChip.module.css'
export { TextArea } from '../../../src/client/ui/kit/TextArea'
export { useFlip } from '../../../src/client/ui/motion/flip'
export { holdCanvasMove, resetCanvasMoving } from '../../../src/client/ui/motion/canvasMoving'
export { SwapText, SwapNode } from '../../../src/client/ui/motion/swapText'
export { RollingNumber } from '../../../src/client/ui/motion/RollingNumber'
export { PickThumb } from '../../../src/client/ui/motion/thumb'
export { ghostOut } from '../../../src/client/ui/kit/ghost'

export const motion = {
  root: shell.root,
  node: [canvas.card, card.card].join(' '),
  card: card.card,
  status: chip.chip,
  dialog: overlay.dialog,
  line: line.lineIn,
}
const query = globalThis.matchMedia?.('(prefers-reduced-motion: reduce)')
function watch(notify: () => void) {
  query?.addEventListener('change', notify)
  document.addEventListener('visibilitychange', notify)
  return () => {
    query?.removeEventListener('change', notify)
    document.removeEventListener('visibilitychange', notify)
  }
}
function quiet() {
  return query?.matches || document.hidden
}
export type Wire = { path: string; active: boolean; key: string }
export function Streaks({
  wires,
  dragging,
  covered,
}: {
  wires: Wire[]
  dragging?: boolean
  covered?: boolean
}) {
  const [layer, set] = useState<HTMLDivElement | null>(null)
  const reduced = useSyncExternalStore(watch, quiet)
  return (
    <>
      <div className="streakLayer" ref={set} />
      {layer && !reduced && typeof KeyframeEffect !== 'undefined' && (
        <LabelLayer.Provider value={layer}>
          <ViewCovered.Provider value={!!covered}>
            <StreaksMode.Provider value={dragging ? 'hold' : 'run'}>
              {wires.map((w) => (
                <FlowStreaks key={w.key} active={w.active} color="var(--wl-accent)" path={w.path} />
              ))}
            </StreaksMode.Provider>
          </ViewCovered.Provider>
        </LabelLayer.Provider>
      )}
    </>
  )
}
export function Inspector({
  id,
  index,
  children,
}: {
  id: string
  index: number
  children: ReactNode
}) {
  const panel = useSwap<HTMLDivElement>(id, index)
  return (
    <aside className={'inspector ' + frames.inspectorOpen}>
      <div ref={panel} className="inspectorContent">
        {children}
      </div>
    </aside>
  )
}
