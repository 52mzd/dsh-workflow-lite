import { fromBase64 } from './workflow/package'

type Invoke = <T>(cmd: string, args: Record<string, unknown>) => Promise<T>
type Chunk = { name: string; data: string; next: string }

// WKWebView's file input depends on a host picker. Pass an ordinary File back
// to the original change handlers so both import flows retain their validation.
async function pickFile(input: HTMLInputElement, invoke: Invoke) {
  const allowJSON = input.accept.toLowerCase().split(',').includes('.json')
  let chunk = await invoke<Chunk | null>('pick_import', { allowJSON })
  if (!chunk) return
  const parts: BlobPart[] = []
  while (input.isConnected) {
    parts.push(new Uint8Array(fromBase64(chunk.data)))
    if (!chunk.next) {
      const type = /\.json$/i.test(chunk.name) ? 'application/json' : 'application/zip'
      const transfer = new DataTransfer()
      transfer.items.add(new File(parts, chunk.name, { type }))
      input.files = transfer.files
      input.dispatchEvent(new Event('change', { bubbles: true }))
      return
    }
    chunk = await invoke<Chunk>('read_import', { token: chunk.next })
  }
}

export function attachWebActions(invoke: Invoke, notify: (text: string) => void) {
  const report = (error: unknown) => notify(String(error))
  function click(event: MouseEvent) {
    const target = event.target
    if (event.defaultPrevented || !(target instanceof Element)) return
    // Both file inputs are clicked programmatically from a visible button.
    // The native picker always asks the user to choose the file.
    if (target instanceof HTMLInputElement && target.type === 'file') {
      event.preventDefault()
      void pickFile(target, invoke).catch(report)
      return
    }
    const link = target.closest<HTMLAnchorElement>('a[target="_blank"][href]')
    if (!link || link.hasAttribute('download')) return
    event.preventDefault()
    if (event.isTrusted && (link.protocol === 'https:' || link.protocol === 'http:')) {
      void invoke('open_external', { url: link.href }).catch(report)
    }
  }
  document.addEventListener('click', click, true)
  return () => document.removeEventListener('click', click, true)
}
