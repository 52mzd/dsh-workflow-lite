/** Download handoff shared by plans and packs. The browser is the default host. */
type Download = (blob: Blob, name: string) => void
let native: Download | undefined

export function attachDownload(handler: Download): () => void {
  native = handler
  return () => {
    if (native === handler) native = undefined
  }
}

export function downloadFile(blob: Blob, name: string): void {
  if (native) {
    native(blob, name)
    return
  }
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.style.display = 'none'
  document.body.append(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000)
}
