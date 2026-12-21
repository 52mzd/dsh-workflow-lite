import type { EmbeddedView } from '../../../src/client/app/embeddedView'

// WebKit and WebView2 can take over HTML drag sessions for the OS. Keep library
// gestures within the WebView. External pack drops still use the browser path.
export function createStepDrag(actions: EmbeddedView['actions']) {
  let cancel = () => {}
  const startDrag: EmbeddedView['startDrag'] = (event, source) => {
    if (!event.isPrimary || event.button !== 0) return
    cancel()
    const node = event.currentTarget
    const origin = node.closest('.original-studio')
    const { pointerId, clientX: x, clientY: y } = event
    const listeners = new AbortController()
    const options = { capture: true, signal: listeners.signal }
    let ghost: HTMLElement | undefined
    let moved = false
    const finish = () => {
      listeners.abort()
      ghost?.remove()
      if (node.hasPointerCapture(pointerId)) node.releasePointerCapture(pointerId)
      cancel = () => {}
    }
    cancel = finish
    const canvas = (p: PointerEvent) => {
      const hit = document
        .elementFromPoint(p.clientX, p.clientY)
        ?.closest<HTMLElement>('[data-wl-drop-zone]')
      return hit && origin?.contains(hit) ? hit : null
    }
    const move = (p: PointerEvent) => {
      if (p.pointerId !== pointerId) return
      if (!moved) {
        if (Math.hypot(p.clientX - x, p.clientY - y) < 5) return
        moved = true
        ghost = document.createElement('div')
        ghost.className = 'step-ghost'
        ghost.textContent = node.innerText.split('\n')[0]
        ghost.setAttribute('aria-hidden', 'true')
        document.body.append(ghost)
      }
      if (ghost) {
        ghost.style.transform =
          'translate3d(' + (p.clientX + 14) + 'px,' + (p.clientY + 12) + 'px,0)'
        ghost.toggleAttribute('data-accept', !!canvas(p))
      }
    }
    const end = (p: PointerEvent) => {
      if (p.pointerId !== pointerId) return
      move(p)
      const target = moved && canvas(p)
      finish()
      if (!moved) return
      // Native click synthesis follows pointerup, even after a cancelled drop.
      const suppress = (click: MouseEvent) => {
        click.preventDefault()
        click.stopPropagation()
      }
      node.addEventListener('click', suppress, { once: true, capture: true })
      setTimeout(() => node.removeEventListener('click', suppress, true), 0)
      if (target) {
        actions.current?.add(source, { x: p.clientX, y: p.clientY })
        target.focus({ preventScroll: true })
      }
    }
    node.setPointerCapture(pointerId)
    window.addEventListener('pointermove', move, options)
    window.addEventListener('pointerup', end, options)
    node.addEventListener('lostpointercapture', finish, options)
    window.addEventListener('pointercancel', finish, options)
    window.addEventListener('blur', finish, options)
    window.addEventListener(
      'keydown',
      (p) => {
        if (p.key === 'Escape') finish()
      },
      options,
    )
  }
  return { startDrag, cancel: () => cancel() }
}
