import { useLayoutEffect, useRef, type PointerEvent as ReactPointerEvent } from 'react'
import type { Project } from '../../projects/catalog'

// A WebView can synthesize both click and dblclick after releasing a captured
// pointer. Escape may also end the drag before the button is released.
function suppressDragClicks(grid: HTMLElement) {
  const guard = new AbortController()
  const options = { capture: true, signal: guard.signal }
  const suppress = (event: MouseEvent) => {
    if (!event.detail) return // Keyboard activation
    event.preventDefault()
    event.stopPropagation()
  }
  grid.addEventListener('click', suppress, options)
  grid.addEventListener('dblclick', suppress, options)
  window.addEventListener('pointerdown', () => guard.abort(), options)
}

export function useProjectDrag(rows: Project[], move: (from: number, to: number) => void) {
  const cancel = useRef<() => void>(() => {})
  useLayoutEffect(() => () => cancel.current(), [rows])

  return (event: ReactPointerEvent<HTMLButtonElement>, from: number) => {
    if (rows.length < 2 || !event.isPrimary || event.button !== 0) return
    cancel.current()
    const { currentTarget: button, pointerId, clientX: x, clientY: y } = event
    const grid = button.parentElement!
    const area = grid.parentElement!
    const origin = button.getBoundingClientRect()
    const scroll = area.scrollTop
    const listeners = new AbortController()
    const options = { capture: true, signal: listeners.signal }
    let frame = 0
    let pointer: PointerEvent
    let dragging = false
    let target: HTMLButtonElement | null = null

    function preview() {
      const p = pointer
      const bounds = area.getBoundingClientRect()
      const inside =
        p.clientX >= bounds.left &&
        p.clientX < bounds.right &&
        p.clientY >= bounds.top &&
        p.clientY < bounds.bottom
      // Hit-test actual tiles, including incomplete rows and dynamic column counts.
      const hit = inside ? document.elementFromPoint(p.clientX, p.clientY)?.closest('button') : null
      const next = hit && hit !== button && hit.parentElement === grid ? hit : null
      if (target !== next) {
        if (target) delete target.dataset.drop
        target = next
        if (target)
          target.dataset.drop =
            button.compareDocumentPosition(target) & Node.DOCUMENT_POSITION_FOLLOWING
              ? 'after'
              : 'before'
      }
      // Constrain the transformed tile so it cannot grow its own scroll range.
      const dx = Math.max(
        bounds.left - origin.left,
        Math.min(p.clientX - x, bounds.left + area.clientWidth - origin.right),
      )
      const dy = Math.max(
        bounds.top - origin.top,
        Math.min(p.clientY - y, bounds.top + area.clientHeight - origin.bottom),
      )
      button.style.transform = `translate(${dx}px, ${dy + area.scrollTop - scroll}px)`
      const step = p.clientY < bounds.top + 30 ? -10 : p.clientY > bounds.bottom - 30 ? 10 : 0
      if (!inside || !step) {
        cancelAnimationFrame(frame)
        frame = 0
      } else if (!frame) {
        frame = requestAnimationFrame(() => {
          frame = 0
          const before = area.scrollTop
          area.scrollTop += step
          if (area.scrollTop !== before) preview()
        })
      }
    }

    function track(p: PointerEvent) {
      if (p.pointerId !== pointerId) return
      if (!dragging) {
        if (Math.hypot(p.clientX - x, p.clientY - y) < 5) return
        dragging = true
        button.dataset.dragging = ''
        suppressDragClicks(grid)
      }
      pointer = p
      preview()
    }

    function finish() {
      listeners.abort()
      cancelAnimationFrame(frame)
      if (button.hasPointerCapture(pointerId)) button.releasePointerCapture(pointerId)
      button.style.removeProperty('transform')
      delete button.dataset.dragging
      if (target) delete target.dataset.drop
      cancel.current = () => {}
    }
    cancel.current = finish
    button.setPointerCapture(pointerId)
    window.addEventListener('pointermove', track, options)
    window.addEventListener(
      'pointerup',
      (p) => {
        if (p.pointerId !== pointerId) return
        track(p)
        const to = target ? Array.prototype.indexOf.call(grid.children, target) : -1
        finish()
        if (to >= 0 && to !== from) move(from, to)
      },
      options,
    )
    button.addEventListener('lostpointercapture', finish, options)
    button.addEventListener('pointercancel', finish, options)
    // Capture would also see the previously focused button losing focus on pointerdown.
    window.addEventListener('blur', finish, { signal: listeners.signal })
    window.addEventListener(
      'keydown',
      (e) => {
        if (e.key === 'Escape') finish()
      },
      options,
    )
  }
}
