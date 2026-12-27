import { useEffectEvent, useLayoutEffect, useState } from 'react'
import { onStudioAction } from '../../shell'

const reducedMotion = '(prefers-reduced-motion: reduce)'

// The native window owns the animation. Keep the workspace mounted and change
// its mode only when the entire window is obscured, including the sidebar.
export function useEclipse(onSwap: (ring: boolean) => void) {
  const [target, setTarget] = useState<boolean>()
  const commit = useEffectEvent(onSwap)

  function transitionTo(ring: boolean) {
    if (document.hidden || matchMedia(reducedMotion).matches) onSwap(ring)
    else setTarget(ring)
  }

  useLayoutEffect(() => {
    if (target === undefined) return
    const root = document.getElementById('root')!
    root.inert = true
    let swapped = false
    const swap = () => {
      if (swapped) return
      swapped = true
      commit(target)
    }
    function finish() {
      swap()
      setTarget(undefined)
    }
    const detach = onStudioAction((action) => {
      if (action === 'eclipse-swap') swap()
      if (action === 'eclipse-done') finish()
    })
    // A hidden window may stop receiving display frames or bridge messages.
    const motion = matchMedia(reducedMotion)
    const timeout = window.setTimeout(finish, 3500)
    document.addEventListener('visibilitychange', finish)
    motion.addEventListener('change', finish)
    return () => {
      detach?.()
      clearTimeout(timeout)
      document.removeEventListener('visibilitychange', finish)
      motion.removeEventListener('change', finish)
      root.inert = false
    }
  }, [target])
  return { eclipse: target !== undefined, transitionTo }
}
