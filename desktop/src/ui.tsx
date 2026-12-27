import { PickThumb, SwapNode, SwapText, motion, ghostOut } from './workflow/motion'
import { useLayoutEffect, useRef, type ReactNode, type ButtonHTMLAttributes } from 'react'
import {
  Bot,
  Box,
  CircleHelp,
  CheckCheck,
  Command,
  Pi,
  ScanSearch,
  SquareCode,
  X,
  type LucideIcon,
} from 'lucide-react'
import { isRelayHost, names, labels, type Role } from './model'

export const glyphs = { research: ScanSearch, implement: SquareCode, check: CheckCheck }
export function Badge({ role }: { role: Role }) {
  return (
    <span className={'badge ' + role}>
      <SwapNode
        id={role}
        render={(id) => {
          const Icon = glyphs[id as Role]
          return <Icon size={24} strokeWidth={1.9} />
        }}
      />
    </span>
  )
}
const clientIcons = { codex: Command, dsh: Bot, opencode: Box, pi: Pi }
export const clientIcon = (host: string) => (isRelayHost(host) ? clientIcons[host] : CircleHelp)
export function Agent({ host }: { host: string }) {
  const Icon = clientIcon(host)
  return (
    <span className={'agent ' + host}>
      <Icon size={14} strokeWidth={2} />
      {names[host] || host}
    </span>
  )
}
export function Status({ value }: { value: string }) {
  return (
    <span className={'status ' + value}>
      <i />
      <SwapText text={labels[value] || value} />
    </span>
  )
}
export function IconButton({
  icon: Icon,
  title,
  className = '',
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { icon: LucideIcon; title: string }) {
  return (
    <button
      type="button"
      title={title}
      aria-label={title}
      className={'icon ' + className}
      {...rest}
    >
      <Icon size={17} />
    </button>
  )
}
export function Empty({
  icon: Icon,
  title,
  children,
}: {
  icon: LucideIcon
  title: string
  children?: ReactNode
}) {
  return (
    <div className="empty">
      <Icon size={36} strokeWidth={1.45} />
      <h3>{title}</h3>
      {children}
    </div>
  )
}
export function Dialog({
  title,
  close,
  children,
}: {
  title: string
  close: () => void
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const el = ref.current!
    el.showModal()
    return () => {
      ghostOut(el, document.body, null)
      el.close()
    }
  }, [])
  return (
    <dialog
      aria-label={title}
      ref={ref}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
    >
      <div className={motion.dialog + ' sheet'}>
        <header>
          <h2>{title}</h2>
          <IconButton icon={X} title="关闭" onClick={close} />
        </header>
        {children}
      </div>
    </dialog>
  )
}
export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="field">
      <span>{label}</span>
      {children}
    </label>
  )
}
export function Segment<T extends string>({
  value,
  items,
  change,
}: {
  value: T
  items: readonly (readonly [T, ReactNode])[]
  change: (v: T) => void
}) {
  return (
    <div className="segment">
      <PickThumb layout={value} item=':scope > [aria-pressed="true"]' className="slider" />
      {items.map(([key, label]) => (
        <button key={key} type="button" aria-pressed={key === value} onClick={() => change(key)}>
          {label}
        </button>
      ))}
    </div>
  )
}
