/** Download handoff shared by plans and packs. The browser is the default host. */
/** Return the saved filename, null for cancellation, or reject on failure. */
type Download = (blob: Blob, name: string) => Promise<string | null>
let native: Download | undefined

export function attachDownload(handler: Download): () => void {
  native = handler
  return () => {
    if (native === handler) native = undefined
  }
}

export async function downloadFile(blob: Blob, name: string): Promise<string | null> {
  if (native) return native(blob, name)
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.style.display = 'none'
  document.body.append(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000)
  return name
}
