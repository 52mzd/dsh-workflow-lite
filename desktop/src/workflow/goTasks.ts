// Navigate by the original source identity. Titles can be duplicated or renamed,
// and two projects can each contain a task with the same directory name.
import { createWorkflowLiteRpc } from '../../../src/client/rpc'
import type { WorkflowEntry } from '../../../src/shared/types'
import type { EditorActions } from './Studio'
import { invoke } from '../shell'

export interface TaskSource {
  key: string
  ref: string
  name: string
  hasDefinition: boolean
}

export async function saveBeforeLeaving(editor: EditorActions | null) {
  if (!editor) throw Error('工作流还在加载，请稍后重试。')
  if (!(await editor.flush())) throw Error('当前工作流未能保存，请先处理画布中的错误。')
  return editor
}

export function taskSource(
  entries: (WorkflowEntry & { sourceGeneration?: string })[],
  root: string,
  ref: string,
  generation: string,
): TaskSource {
  const entry = entries.find(
    (row) =>
      row.readonly &&
      !row.invalid &&
      row.workspace === root &&
      row.sourceRef === ref &&
      row.sourceGeneration === generation &&
      row.sourceKey,
  )
  if (!generation || !entry?.sourceKey)
    throw Error('未找到对应的 SpecRune 任务，请检查工作区和任务目录。')
  return { name: entry.name, key: entry.sourceKey, ref, hasDefinition: !!entry.hasDefinition }
}

// Open an existing instance to use the editor's own run/load polling and
// incremental document updates. Do not start a run just to display a task.
export async function showProgress(
  editor: EditorActions,
  root: string,
  source: TaskSource,
  current: () => boolean,
  preview: boolean,
) {
  const rpc = createWorkflowLiteRpc({
    rpc: {
      call(channel, endpoint, args) {
        return invoke('workflow_request', {
          root,
          request: { method: 'rpc', target: { channel, endpoint }, args },
        })
      },
    },
  })
  const { instances } = await rpc.call('run/list', { all: true })
  const row = instances.find((item) => item.cwd === root && item.sourceKey === source.key)
  // A client that has moved to a different project only owns the history.
  // Keep probing the preview so that an explicit return resumes live updates.
  if (row && !row.restored && current() && (await editor.openInstance(row.id, current))) return true
  return preview && current() && editor.openTemplate(source.name, source.key, 'progress', current)
}

export async function returnToEditor(editor: EditorActions, previous?: string) {
  const editable = (await editor.workflows()).filter((row) => !row.invalid && !row.readonly)
  const target =
    editable.find((row) => row.name === previous) ??
    editable.sort((a, b) => b.updatedAt - a.updatedAt)[0]
  if (target) await editor.openTemplate(target.name)
  else await editor.create()
}
