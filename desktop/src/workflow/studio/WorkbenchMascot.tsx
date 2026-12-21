import { useEffect, useState } from 'react'
import css from './WorkbenchMascot.module.css'

// Exposure in ms before advancing to the next pose. Pause briefly as she
// notices the pointer, move through the hand drop, then settle into the smile.
const poses = [
  { art: css.thinking, enter: 32, leave: 0 },
  { art: css.look, enter: 66, leave: 54 },
  { art: css.smirk, enter: 78, leave: 64 },
  { art: css.lowerHand, enter: 48, leave: 43 },
  { art: css.squint, enter: 48, leave: 42 },
  { art: css.smile, enter: 58, leave: 44 },
  { art: css.laugh, enter: 74, leave: 50 },
  { art: css.sparkle, enter: 0, leave: 28 },
]

function usePose(hovered: boolean) {
  const [frame, setFrame] = useState(0)
  useEffect(() => {
    const target = hovered ? poses.length - 1 : 0
    if (frame === target) return
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      setFrame(target)
      return
    }

    // A reversal cancels the pending step and resumes from the visible cel.
    // Never interpolate a strip position: WebKit can resolve even an integer
    // custom property to a fractional value while a transition is running.
    const delay = hovered ? poses[frame].enter : poses[frame].leave
    const timer = window.setTimeout(() => setFrame(frame + (hovered ? 1 : -1)), delay)
    return () => window.clearTimeout(timer)
  }, [frame, hovered])
  return frame
}

export function WorkbenchMascot() {
  const [hovered, setHovered] = useState(false)
  const frame = usePose(hovered)
  return (
    <div
      className={css.portrait}
      data-testid="workbench-mascot"
      aria-hidden="true"
      data-frame={frame}
      onPointerEnter={(event) => setHovered(event.pointerType !== 'touch')}
      onPointerLeave={() => setHovered(false)}
      onPointerCancel={() => setHovered(false)}
    >
      {poses.map(({ art }, i) => (
        <span key={art} className={art} data-visible={i === frame} />
      ))}
    </div>
  )
}
