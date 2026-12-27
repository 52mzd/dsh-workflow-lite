import { useLayoutEffect, useRef, type ReactNode } from 'react'
import {
  Activity,
  ArrowLeft,
  BookOpen,
  Clock3,
  FolderOpen,
  Folders,
  GitBranch,
  Link2,
  ListChecks,
  MessagesSquare,
  Monitor,
  Orbit,
  PackagePlus,
  Plus,
  Radio,
  Search,
  Settings2,
  Unlink,
  Waypoints,
  X,
  type LucideIcon,
} from 'lucide-react'
import type { Host } from '../../model'
import { pageNames, type Page } from '../studio/model'
import type { Tool } from '../studio/commands'
import css from './RingConsole.module.css'

const pages = {
  projects: Folders,
  studio: Waypoints,
  tasks: Orbit,
  relay: GitBranch,
  sessions: MessagesSquare,
  runs: Clock3,
  settings: Settings2,
} satisfies Record<Exclude<Page, 'home'>, LucideIcon>
const icons = {
  'add-project': Plus,
  choose: FolderOpen,
  guide: BookOpen,
  hosting: PackagePlus,
  edit: ArrowLeft,
  new: Plus,
  tasks: Link2,
  unlink: Unlink,
  definition: ListChecks,
  progress: Radio,
  runs: Activity,
} satisfies Record<Exclude<Tool['action'], 'host'>, LucideIcon>

type Props = {
  page: Page
  title: string
  rootName: string
  host: Host
  tools: Tool[]
  busy: boolean
  running: boolean
  navigate(action: string, value?: string): void
}
function Tools({ tools, host, navigate, busy, running }: Props) {
  return (
    <div className={css.tools}>
      {tools.map(({ action, label, tone }) => {
        if (action === 'host')
          return (
            <select
              key={action}
              aria-label={label}
              disabled={busy || running}
              value={host}
              onChange={(e) =>
                e.target.value === 'settings'
                  ? navigate('settings')
                  : navigate(action, e.target.value)
              }
            >
              <option value="codex">Codex</option>
              <option value="dsh">DSH</option>
              <option value="settings">客户端设置…</option>
            </select>
          )
        const Icon = icons[action]
        return (
          <button
            key={action}
            disabled={busy}
            data-command={action}
            data-tone={tone}
            onClick={() => navigate(action)}
            title={label}
          >
            <Icon size={14} />
            {label}
          </button>
        )
      })}
    </div>
  )
}

// Only the presentation changes. The editor must keep its React identity,
// imperative ref, save barrier and measured viewport in either window mode.
export function RingConsole({
  enabled,
  children,
  ...props
}: Props & { enabled: boolean; children: ReactNode }) {
  const { page, navigate, rootName, title, busy } = props
  const open = enabled && page !== 'home'
  const close = useRef<HTMLButtonElement>(null)
  useLayoutEffect(() => {
    if (!open) return
    close.current?.focus({ preventScroll: true })
  }, [open])
  function back() {
    if (!busy) navigate('home')
  }
  return (
    <div
      className={enabled ? css.layer : css.pass}
      data-open={open || undefined}
      inert={enabled && !open}
      onKeyDown={(e) => {
        if (
          !open ||
          e.defaultPrevented ||
          e.key !== 'Escape' ||
          e.nativeEvent.isComposing ||
          document.querySelector('dialog[open]')
        )
          return
        if (
          (e.target as HTMLElement).closest(
            'input,textarea,select,[contenteditable=true], [role=menu]',
          )
        )
          return
        e.stopPropagation()
        back()
      }}
    >
      {open && <div className={css.veil} onClick={back} />}
      <section
        data-ring-console={open ? page : undefined}
        className={enabled ? css.panel : css.pass}
        role={open ? 'region' : undefined}
        aria-label={open ? '星环功能面板' : undefined}
      >
        {open && (
          <>
            <header className={css.heading}>
              <span className={css.label}>
                <Orbit size={17} />
                SPECRUNE
              </span>
              <strong>{pageNames[page]}</strong>
              <span title={page === 'studio' ? title : rootName}>
                {page === 'studio' ? title : rootName}
              </span>
              <Tools {...props} />
              <button
                ref={close}
                className={css.close}
                disabled={busy}
                onClick={back}
                aria-label="返回星环"
                title="返回星环 · Esc"
              >
                <X size={17} />
              </button>
            </header>
            <nav className={css.nav} aria-label="星环功能">
              {Object.entries(pages).map(([action, Icon]) => (
                <button
                  key={action}
                  type="button"
                  data-page={action}
                  aria-current={page === action ? 'page' : undefined}
                  onClick={() => navigate(action)}
                >
                  <Icon size={15} />
                  {pageNames[action as Page]}
                </button>
              ))}
              <button title="快速打开" aria-label="快速打开" onClick={() => navigate('search')}>
                <Search size={15} />
              </button>
              <button title="桌面监控" aria-label="桌面监控" onClick={() => navigate('monitor')}>
                <Monitor size={15} />
              </button>
            </nav>
          </>
        )}
        <div className={enabled ? css.surface : css.pass}>{children}</div>
      </section>
    </div>
  )
}

export function RingMenu({ dismiss, ...props }: Props & { dismiss(): void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const node = dialog.current!
    node.showModal()
    return () => node.close()
  }, [])
  const navigate: Props['navigate'] = (action, value) => {
    dialog.current?.close()
    dismiss()
    props.navigate(action, value)
  }
  return (
    <dialog
      data-ring-menu=""
      ref={dialog}
      aria-label="星环功能"
      className={css.menu}
      onCancel={dismiss}
      onClick={(e) => {
        if (e.target === dialog.current) dismiss()
      }}
    >
      <div>
        <header>
          <span className={css.label}>SPECRUNE</span>
          <button onClick={dismiss} aria-label="关闭功能菜单">
            <X size={16} />
          </button>
        </header>
        {Object.entries(pages).map(([action, Icon]) => (
          <button key={action} data-page={action} onClick={() => navigate(action)}>
            <Icon size={15} />
            {pageNames[action as Page]}
          </button>
        ))}
        <button onClick={() => navigate('search')}>
          <Search size={15} />
          快速打开
        </button>
        <button onClick={() => navigate('monitor')}>
          <Monitor size={15} />
          桌面监控
        </button>
        <Tools {...props} navigate={navigate} />
      </div>
    </dialog>
  )
}
