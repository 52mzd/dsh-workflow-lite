// Keep one request in flight. If the window was hidden during it, retire the
// old response and read again immediately on return, even after a brief hide.
export function pollWorkbench(
  read: () => Promise<unknown>,
  invalidate: () => void,
  fail: (error: unknown) => void,
) {
  let timer = 0
  let epoch = 0
  let reading = false
  let stopped = false

  async function poll() {
    if (reading || stopped || document.hidden) return
    const ticket = epoch
    reading = true
    try {
      await read()
    } catch (error) {
      if (ticket === epoch) fail(error)
    } finally {
      reading = false
      if (!stopped && !document.hidden) {
        if (ticket !== epoch) void poll()
        else timer = window.setTimeout(poll, 1200)
      }
    }
  }
  function visibility() {
    clearTimeout(timer)
    if (document.hidden) {
      epoch++
      invalidate()
    } else void poll()
  }
  document.addEventListener('visibilitychange', visibility)
  void poll()
  return () => {
    stopped = true
    epoch++
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', visibility)
  }
}
