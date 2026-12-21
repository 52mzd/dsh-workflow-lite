import { invoke, isNative, onCloseRequest } from './shell'
import { type RefObject, useEffect } from 'react'
import type { EditorActions } from './workflow/Studio'

type Editor = RefObject<Pick<EditorActions, 'flush'> | null>
type Notify = (text: string) => void

export function closeHandler(editor: Editor, notify: Notify) {
  let last: string | undefined
  let previous: boolean | undefined
  return async (id: string) => {
    if (last === id) return
    last = id
    // Keep the saved revision stable through the native stop confirmation.
    previous ??= document.body.inert
    document.body.inert = true
    let exiting = false
    try {
      const saved = await flush(editor)
      if (last !== id) return
      if (!saved) {
        notify('工作流尚未保存。请在「工作流」中检查保存进度或处理冲突，然后重试退出。')
      }
      exiting = await invoke<boolean>('workflow_close_result', { id, saved })
    } catch (error) {
      if (last === id) notify('已取消退出。' + String(error))
    } finally {
      if (last === id && !exiting) {
        document.body.inert = previous
        previous = undefined
      }
    }
  }
}

async function flush(editor: Editor): Promise<boolean> {
  if (!editor.current) return true
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    // A stalled write must not leave the editor locked. Never treat a timeout
    // as a save, even if the original promise eventually resolves.
    return await Promise.race([
      editor.current.flush(),
      new Promise<boolean>((resolve) => {
        timer = setTimeout(() => resolve(false), 15_000)
      }),
    ])
  } catch {
    return false
  } finally {
    clearTimeout(timer)
  }
}

export function useClose(editor: Editor, notify: Notify) {
  useEffect(() => {
    if (!isNative()) return
    const handle = closeHandler(editor, notify)
    const listener = onCloseRequest(handle).catch(() =>
      notify('无法接收退出前的保存请求，请先确认工作流已保存。'),
    )
    return () => void listener.then((unlisten) => unlisten?.())
  }, [editor, notify])
}
