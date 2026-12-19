import {
  cloneElement,
  memo,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type HTMLAttributes,
  type InputHTMLAttributes,
  type ReactElement,
  type ReactNode,
  type RefObject,
} from 'react'
import { createPortal } from 'react-dom'
import {
  Archive,
  Check,
  ChevronLeft,
  ChevronRight,
  Code,
  FolderOpen,
  FolderTree,
  GitBranch,
  ListChecks,
  Plus,
  X,
} from 'lucide-react'
import MarkdownIt from 'markdown-it'
import cjkFriendly from 'markdown-it-cjk-friendly'
import { Segment } from '../ui'
import { motion } from '../workflow/motion'
import './primitives.css'

// Only the presentation contracts consumed by the bundled SpecRune panel.
type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant: 'outline' | 'primary' | 'ghost'
  size?: 'sm'
  icon?: ReactNode
}

function Button({ variant, icon, size, className = '', children, ...props }: ButtonProps) {
  return (
    <button
      type="button"
      {...props}
      data-variant={variant}
      data-size={size}
      className={['srp-button', variant === 'primary' ? 'sp-keep' : '', className].join(' ')}
    >
      {icon}
      {children}
    </button>
  )
}

function Pill({ active, ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { active: boolean }) {
  return <button type="button" {...props} className="srp-pill" aria-pressed={active} />
}

function StateDot({ state, size }: { state: 'warning' | 'done'; size: number }) {
  return (
    <span
      className="srp-dot"
      data-state={state}
      style={{ width: size, height: size }}
      aria-hidden
    />
  )
}

function Input({ className = '', autoFocus, ...props }: InputHTMLAttributes<HTMLInputElement>) {
  const field = useRef<HTMLInputElement>(null)
  const labelId = useId()
  useLayoutEffect(() => {
    // The panel supplies labels as siblings of its input wrappers.
    const label = field.current?.closest('.sp-field')?.querySelector('.sp-flabel')
    if (!label) return
    if (!label.id) label.id = labelId
    field.current?.setAttribute('aria-labelledby', label.id)
  }, [labelId])
  return (
    <span className={'srp-input ' + className}>
      <input ref={field} {...props} autoFocus={autoFocus} data-autofocus={autoFocus || undefined} />
    </span>
  )
}

interface SegmentProps {
  id?: string
  value: string
  label: string
  options: { value: string; label: string }[]
  onChange(value: string): void
}

function SegmentedControl({ id, value, label, options, onChange }: SegmentProps) {
  return (
    <div role="group" id={id} aria-label={label} className="srp-segments">
      <Segment
        value={value}
        items={options.map(({ value, label }) => [value, label])}
        change={onChange}
      />
    </div>
  )
}

interface ModalProps {
  open: boolean
  title: string
  description?: string
  closeLabel?: string
  className?: string
  footer?: ReactNode
  children: ReactNode
  onClose(): void
}

function Modal({
  open,
  title,
  description,
  className = '',
  closeLabel = '关闭',
  footer,
  children,
  onClose,
}: ModalProps) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const descId = useId()
  useLayoutEffect(() => {
    const el = dialog.current
    if (!el || !open) return
    el.showModal()
    el.querySelector<HTMLElement>('[data-autofocus]')?.focus()
    return () => el.close()
  }, [open])

  if (!open) return null
  return (
    <dialog
      ref={dialog}
      className={'srp-modal ' + className}
      aria-labelledby={titleId}
      aria-describedby={description ? descId : undefined}
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      onKeyDown={(e) => e.stopPropagation()}
      onClick={(e) => {
        e.stopPropagation()
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div className={'srp-surface ' + motion.dialog}>
        <div className="srp-heading">
          <div>
            <h2 id={titleId}>{title}</h2>
            {description && <p id={descId}>{description}</p>}
          </div>
          <button type="button" className="srp-dismiss" aria-label={closeLabel} onClick={onClose}>
            <X size={16} />
          </button>
        </div>
        <div className="srp-body">{children}</div>
        {footer && <div className="srp-footer">{footer}</div>}
      </div>
    </dialog>
  )
}

// A native dialog is above document.body. Place its own popups in that same top layer.
function hostFor(anchor: HTMLElement) {
  return anchor.closest('dialog[open]') ?? document.body
}

function usePlacement(
  anchor: HTMLElement,
  ref: RefObject<HTMLElement | null>,
  align: 'start' | 'center' | 'end',
) {
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const place = () => {
      const box = anchor.getBoundingClientRect()
      const w = el.offsetWidth,
        h = el.offsetHeight
      const left =
        align === 'start'
          ? box.left
          : align === 'end'
            ? box.right - w
            : box.left + (box.width - w) / 2
      const top =
        box.bottom + h + 12 > innerHeight && box.top > innerHeight - box.bottom
          ? box.top - h - 6
          : box.bottom + 6
      el.style.left = Math.max(8, Math.min(left, innerWidth - w - 8)) + 'px'
      el.style.top = Math.max(8, Math.min(top, innerHeight - h - 8)) + 'px'
    }
    place()
    const observer = new ResizeObserver(place)
    observer.observe(el)
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
    }
  }, [anchor, ref, align])
}

interface TooltipProps {
  children: ReactElement<HTMLAttributes<HTMLElement>>
  label: string
  side?: 'bottom'
  align?: 'end'
  disabled?: boolean
  maxWidth?: number
  portal?: boolean
}

function Bubble({
  anchor,
  id,
  label,
  align,
  maxWidth = 300,
}: Pick<TooltipProps, 'label' | 'align' | 'maxWidth'> & { anchor: HTMLElement; id: string }) {
  const bubble = useRef<HTMLDivElement>(null)
  usePlacement(anchor, bubble, align ?? 'center')
  return createPortal(
    <div ref={bubble} className="srp-tip" id={id} role="tooltip" style={{ maxWidth }}>
      {label}
    </div>,
    hostFor(anchor),
  )
}

function Tooltip({ children, label, disabled, align, maxWidth }: TooltipProps) {
  const [anchor, setAnchor] = useState<HTMLElement>()
  const timer = useRef<number>(0)
  const id = useId()
  function hide() {
    clearTimeout(timer.current)
    setAnchor(undefined)
  }
  useEffect(() => () => clearTimeout(timer.current), [])
  if (disabled || !label) return children
  const original = children.props
  // Preserve the panel's flex/grid children, truncation and keyboard handlers.
  return (
    <>
      {cloneElement(children, {
        'aria-describedby': anchor ? id : original['aria-describedby'],
        onPointerEnter(e) {
          original.onPointerEnter?.(e)
          const target = e.currentTarget
          clearTimeout(timer.current)
          timer.current = window.setTimeout(() => setAnchor(target), 400)
        },
        onPointerLeave(e) {
          original.onPointerLeave?.(e)
          hide()
        },
        onFocus(e) {
          original.onFocus?.(e)
          if (e.currentTarget.matches(':focus-visible')) setAnchor(e.currentTarget)
        },
        onBlur(e) {
          original.onBlur?.(e)
          hide()
        },
        onPointerDown(e) {
          original.onPointerDown?.(e)
          hide()
        },
        onKeyDown(e) {
          original.onKeyDown?.(e)
          if (e.key === 'Escape') hide()
        },
      })}
      {anchor && <Bubble id={id} anchor={anchor} label={label} align={align} maxWidth={maxWidth} />}
    </>
  )
}

interface MenuProps {
  open: boolean
  anchor: ReactElement
  items: { id: string; label: string }[]
  selectedId: string
  listClassName?: string
  onSelect(id: string): void
  onClose(): void
  portal?: boolean
  dense?: boolean
}

function MenuList({
  target,
  items,
  selectedId,
  listClassName = '',
  onSelect,
  onClose,
}: MenuProps & { target: HTMLSpanElement }) {
  const list = useRef<HTMLDivElement>(null)
  usePlacement(target, list, 'start')
  const button = target.querySelector('button')
  useLayoutEffect(() => {
    const current =
      list.current?.querySelector<HTMLButtonElement>('[aria-checked=true]') ??
      list.current?.querySelector('button')
    current?.focus()
  }, [])
  useEffect(() => {
    function outside(e: PointerEvent) {
      if (
        e.target instanceof Node &&
        !target.contains(e.target) &&
        !list.current?.contains(e.target)
      )
        onClose()
    }
    document.addEventListener('pointerdown', outside, true)
    return () => document.removeEventListener('pointerdown', outside, true)
  }, [onClose, target])
  return createPortal(
    <div
      ref={list}
      className={'srp-menu ' + listClassName}
      role="menu"
      aria-label={button?.getAttribute('aria-label') || undefined}
      onKeyDown={(e) => {
        if (e.key === 'Escape' || e.key === 'Tab') {
          if (e.key === 'Escape') e.preventDefault()
          onClose()
          button?.focus()
          return
        }
        const buttons = [...e.currentTarget.querySelectorAll('button')]
        const index = buttons.findIndex((b) => b === e.target)
        const count = buttons.length
        const next = {
          ArrowDown: (index + 1) % count,
          ArrowUp: (index + count - 1) % count,
          Home: 0,
          End: count - 1,
        }[e.key]
        if (next === undefined) return
        e.preventDefault()
        buttons[next]?.focus()
      }}
    >
      {items.map((item) => (
        <button
          type="button"
          key={item.id}
          role="menuitemradio"
          aria-checked={item.id === selectedId}
          tabIndex={-1}
          onClick={() => {
            onSelect(item.id)
            button?.focus()
          }}
        >
          <span className="srp-itemLabel">{item.label}</span>
          {item.id === selectedId && <Check size={14} />}
        </button>
      ))}
    </div>,
    hostFor(target),
  )
}

function Menu(props: MenuProps) {
  const anchor = useRef<HTMLSpanElement>(null)
  return (
    <span ref={anchor} className="srp-anchor">
      {props.anchor}
      {props.open && anchor.current && <MenuList {...props} target={anchor.current} />}
    </span>
  )
}

// Render untrusted project documents as Markdown. Never load images or local paths.
const md = MarkdownIt({ html: false }).use(cjkFriendly)
md.validateLink = (href) => /^https?:\/\//i.test(href)
md.renderer.rules.link_open = (tokens, index, options, _env, self) => {
  tokens[index].attrSet('rel', 'noopener noreferrer')
  tokens[index].attrSet('target', '_blank')
  return self.renderToken(tokens, index, options)
}
md.renderer.rules.image = (tokens, index) => md.utils.escapeHtml(tokens[index].content || '图片')

interface MarkdownProps {
  text: string
  labels: { code: { copyLabel: string; copiedLabel: string } }
}
for (const kind of ['fence', 'code_block'] as const) {
  const render = md.renderer.rules[kind]!
  md.renderer.rules[kind] = (tokens, index, options, env, self) => {
    const copy = md.utils.escapeHtml(typeof env?.copyLabel === 'string' ? env.copyLabel : '复制')
    const code = render(tokens, index, options, env, self)
    return (
      '<div class="srp-code"><button type="button" data-copy="">' +
      copy +
      '</button>' +
      code +
      '</div>'
    )
  }
}

const MarkdownText = memo(function MarkdownText({ text, labels }: MarkdownProps) {
  const { copyLabel, copiedLabel } = labels.code
  const html = useMemo(() => ({ __html: md.render(text, { copyLabel }) }), [text, copyLabel])
  return (
    <div
      className="srp-markdown"
      dangerouslySetInnerHTML={html}
      onClick={async (e) => {
        const button = e.target
        if (!(button instanceof HTMLButtonElement) || !button.hasAttribute('data-copy')) return
        const code = button.parentElement?.querySelector('code')
        if (!code) return
        try {
          await navigator.clipboard.writeText(code.textContent ?? '')
          button.textContent = copiedLabel
        } catch {
          window.getSelection()?.selectAllChildren(code)
          button.textContent = '已选中，请手动复制'
        }
        window.setTimeout(() => {
          button.textContent = copyLabel
        }, 1700)
      }}
    />
  )
})

export default {
  Button,
  Pill,
  Modal,
  SegmentedControl,
  Input,
  Menu,
  StateDot,
  MarkdownText,
  Tooltip,
  IconPlusOutlineRegular: Plus,
  IconChevronRightOutlineRegular: ChevronRight,
  IconChevronLeftOutlineRegular: ChevronLeft,
  IconBranchOutlineRegular: GitBranch,
  IconArchiveOutlineRegular: Archive,
  IconFolderOpenOutlineRegular: FolderOpen,
  IconWorkspaceTreeOutlineRegular: FolderTree,
  IconChecklistOutlineRegular: ListChecks,
  IconCodeOutlineRegular: Code,
}
