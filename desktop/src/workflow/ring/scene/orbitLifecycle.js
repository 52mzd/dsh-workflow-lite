// A page in the back/forward cache keeps its scene, but must stop work even
// if visibilitychange arrives after pagehide. A real navigation releases it.
export function watchPage(signal, show, dispose) {
  let cached = false
  function refresh() {
    show(!cached && !document.hidden && !signal.aborted)
  }
  document.addEventListener('visibilitychange', refresh, { signal })
  window.addEventListener(
    'pagehide',
    (event) => {
      if (!event.persisted) return dispose()
      cached = true
      refresh()
    },
    { signal },
  )
  window.addEventListener(
    'pageshow',
    () => {
      if (!cached) return
      cached = false
      refresh()
    },
    { signal },
  )
  return refresh
}

// A frame returns true while the next frame is needed. Waking a sleeping
// camera starts a fresh clock so a long pause never advances the simulation.
export function createFrameLoop(frame, fps) {
  const interval = fps ? 1000 / fps : 0
  let pending = null
  let last
  function tick(now) {
    const elapsed = now - last
    if (elapsed >= interval) {
      last = now
      if (!frame(elapsed / 1000)) pending = null
    }
    if (pending !== null) pending = requestAnimationFrame(tick)
  }
  return {
    wake() {
      if (pending !== null) return
      last = performance.now()
      pending = requestAnimationFrame(tick)
    },
    stop() {
      if (pending !== null) cancelAnimationFrame(pending)
      pending = null
    },
  }
}
