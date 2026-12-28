import { uid } from './uid'
import { attachWebActions } from './nsgoWeb'

interface NSGo {
  postMessage(message: string): void
}
type CloseListener = (id: string) => void
type StudioAction = (action: string, value: string) => void
type Pending = { resolve(value: unknown): void; reject(error: unknown): void }

function connect(bridge: NSGo) {
  // A reply in flight during reload must never resolve a request from the next page.
  const page = uid()
  let sequence = 0
  const pending = new Map<string, Pending>()
  const listeners = new Set<CloseListener>()
  const actions = new Set<StudioAction>()
  window.addEventListener('message', ({ source, origin, data }) => {
    // Ref.PostMessage dispatches a MessageEvent directly. Reject postMessage from windows/frames.
    if (source !== null || origin !== '' || typeof data !== 'string') return
    let message
    try {
      message = JSON.parse(data)
    } catch {
      return
    }
    if (!message || typeof message !== 'object') return
    if (
      message.event === 'studio-action' &&
      typeof message.action === 'string' &&
      typeof message.value === 'string'
    ) {
      for (const action of actions) action(message.action, message.value)
    } else if (message.event === 'workflow-close' && typeof message.payload === 'string') {
      for (const handle of listeners) handle(message.payload)
    } else if (message.event === 'host-error' && typeof message.payload === 'string') {
      for (const request of pending.values()) request.reject(message.payload)
      pending.clear()
    } else if (typeof message.id === 'string') {
      const request = pending.get(message.id)
      if (!request) return
      pending.delete(message.id)
      if (typeof message.error === 'string') request.reject(message.error)
      else request.resolve(message.result)
    }
  })

  return {
    invoke<T>(cmd: string, args: Record<string, unknown> = {}): Promise<T> {
      const id = page + ':' + ++sequence
      return new Promise<T>((resolve, reject) => {
        pending.set(id, { resolve: (value) => resolve(value as T), reject })
        try {
          bridge.postMessage(JSON.stringify({ id, cmd, args }))
        } catch (error) {
          pending.delete(id)
          reject(error)
        }
      })
    },
    onStudioAction(handle: StudioAction) {
      actions.add(handle)
      return () => {
        actions.delete(handle)
      }
    },
    onClose(handle: CloseListener) {
      listeners.add(handle)
      return () => {
        listeners.delete(handle)
      }
    },
  }
}

const bridge =
  typeof window !== 'undefined' && window.location?.href === 'workflow://localhost/index.html'
    ? (window as Window & { nsgo?: NSGo }).nsgo
    : undefined
const nsgo = bridge && connect(bridge)

export function invoke<T>(cmd: string, args?: Record<string, unknown>): Promise<T> {
  if (!nsgo) return Promise.reject(Error('请在 SpecRune 桌面应用中执行此操作。'))
  return nsgo.invoke<T>(cmd, args)
}

export const isNative = () => !!nsgo

export function attachShellActions(notify: (message: string) => void) {
  if (nsgo) return attachWebActions(nsgo.invoke, notify)
}

export function onCloseRequest(handle: CloseListener) {
  return nsgo?.onClose(handle)
}

export function onStudioAction(handle: StudioAction) {
  return nsgo?.onStudioAction(handle)
}
