import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { useProjectPreference } from './useProjectPreference'
import css from './ProjectOverview.module.css'

const minDirectory = 210
const minDetail = 350

/** Keep resize renders local, including when the host sidebar changes the viewport. */
export function ProjectSplit({ children, detail }: { children: ReactNode; detail: ReactNode }) {
  const split = useRef<HTMLDivElement>(null)
  const drag = useRef<{ id: number; start: number; width: number } | null>(null)
  const [total, measure] = useState(0)
  const [saved, save] = useProjectPreference('width')
  const [preview, resize] = useState<number>()

  useLayoutEffect(() => {
    const el = split.current!
    const update = () => measure(el.clientWidth)
    update()
    const observer = new ResizeObserver(update)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  const max = Math.max(minDirectory, total - minDetail)
  const clamp = (n: number) => Math.round(Math.min(max, Math.max(minDirectory, n)))
  const preferred = Number(saved)
  const width = clamp(
    preview ??
      (Number.isFinite(preferred) && preferred >= minDirectory
        ? preferred
        : Math.min(420, total * 0.34)),
  )
  const stacked = !!detail && total < minDirectory + minDetail
  const adjustable = !!detail && !stacked
  function cancel() {
    drag.current = null
    resize(undefined)
  }
  useLayoutEffect(() => {
    // Removing the separator mid-drag can send lostpointercapture to the document.
    if (!adjustable && drag.current) cancel()
  }, [adjustable])
  return (
    <div
      ref={split}
      className={css.split}
      data-stacked={stacked}
      style={adjustable ? { gridTemplateColumns: width + 'px 0 minmax(0, 1fr)' } : undefined}
    >
      {children}
      {adjustable && (
        <div
          className={css.divider}
          role="separator"
          tabIndex={0}
          aria-label="工作区列表宽度"
          aria-orientation="vertical"
          aria-valuemin={minDirectory}
          aria-valuemax={max}
          aria-valuenow={width}
          aria-valuetext={width + ' 像素'}
          title="拖动或按左右方向键调整宽度，双击恢复默认宽度"
          onDoubleClick={() => save('')}
          onPointerDown={(e) => {
            if (!e.isPrimary || e.button !== 0) return
            e.currentTarget.setPointerCapture(e.pointerId)
            drag.current = { id: e.pointerId, start: e.clientX, width }
          }}
          onPointerMove={(e) => {
            const anchor = drag.current
            if (anchor?.id === e.pointerId) resize(clamp(anchor.width + e.clientX - anchor.start))
          }}
          onPointerUp={(e) => {
            const anchor = drag.current
            if (anchor?.id !== e.pointerId) return
            const next = clamp(anchor.width + e.clientX - anchor.start)
            if (next !== anchor.width) save(String(next))
            cancel()
          }}
          onPointerCancel={cancel}
          onLostPointerCapture={cancel}
          onKeyDown={(e) => {
            if (e.key === 'Escape') return cancel()
            if (drag.current) return
            const step = e.shiftKey ? 50 : 16
            const keys: Record<string, number> = {
              ArrowLeft: width - step,
              ArrowRight: width + step,
              Home: minDirectory,
              End: max,
            }
            if (!Object.hasOwn(keys, e.key)) return
            e.preventDefault()
            save(String(clamp(keys[e.key])))
          }}
        />
      )}
      {detail}
    </div>
  )
}
