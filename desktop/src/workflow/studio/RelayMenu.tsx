import { useEffect, useRef, useState } from 'react'
import { Copy, Ellipsis, FileInput, FileOutput, PanelsTopLeft, Trash2 } from 'lucide-react'
import css from './Relay.module.css'

type Props = {
  pending: boolean
  graph(): void
  copy(): void
  remove(): void
  upload(): void
  save(): void
}
export function RelayMenu({ pending, graph, copy, remove, upload, save }: Props) {
  const [open, toggle] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (!open) return
    const outside = (e: Event) => {
      if (!box.current?.contains(e.target as Node)) toggle(false)
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
    }
  }, [open])
  const items = [
    { label: '原版画布', Icon: PanelsTopLeft, perform: graph },
    { label: '复制方案', Icon: Copy, perform: copy },
    { label: '导入工作流', Icon: FileInput, perform: upload },
    { label: '导出 JSON', Icon: FileOutput, perform: save },
    { label: '删除方案', Icon: Trash2, perform: remove },
  ]
  return (
    <div
      ref={box}
      className={css.menu}
      onKeyDown={(e) => {
        if (open && e.key === 'Escape') {
          toggle(false)
          trigger.current?.focus()
        }
      }}
    >
      <button
        ref={trigger}
        title="方案操作"
        aria-label="方案操作"
        aria-expanded={open}
        onClick={() => toggle(!open)}
      >
        <Ellipsis size={17} />
      </button>
      {open && (
        <div role="group" aria-label="方案操作">
          {items.map(({ label, Icon, perform }) => (
            <button
              key={label}
              disabled={pending}
              onClick={() => {
                toggle(false)
                trigger.current?.focus()
                perform()
              }}
            >
              <Icon size={15} />
              {label}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
