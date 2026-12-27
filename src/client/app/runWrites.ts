/** 实例视图和工作流中心共用。切到别的实例或模板后，窗口仍需等已发出的保存。 */
import type { StateEdit } from '../../shared/runState.ts'
import type { WorkflowDocument } from '../../shared/types.ts'
import type { RunSaveRequest, RunSaveResponse } from '../../shared/wire/run.ts'
import { samePath, sameValue } from '../model/runDraft.ts'

interface StateDraft {
  edits: StateEdit[]
  note: string
}

interface GraphDraft {
  base: string
  doc: WorkflowDocument
}

/** 保存后只扣掉提交的那一版。在途时又改了同一字段，以刚写入的值为新的改前值。 */
function remainingEdits(current: StateEdit[], submitted: StateEdit[]): StateEdit[] {
  if (current === submitted) return []
  return current.flatMap((edit) => {
    const sent = submitted.find((item) => samePath(item.path, edit.path))
    if (!sent) return [edit]
    if (sameValue(sent.to, edit.to)) return []
    return [{ ...edit, from: sent.to }]
  })
}

/** 浏览器里已写入的版本和待写版本分开记。失败时保留待写版本，撤回到空白不必访问存储。 */
class DraftFile<T> {
  private readonly key: string
  private stored: T | null = null
  value: T | null

  constructor(key: string, decode: (parsed: Partial<T>) => T | null) {
    this.key = key
    try {
      const raw = window.localStorage.getItem(key)
      if (raw !== null) this.stored = decode(JSON.parse(raw))
    } catch {
      // 与旧草稿兼容：没有可读的本地数据时从实例原件开始。
    }
    this.value = this.stored
  }

  get dirty(): boolean {
    return this.stored !== this.value
  }

  flush(): boolean {
    if (!this.dirty) return true
    try {
      if (this.value === null) window.localStorage.removeItem(this.key)
      else window.localStorage.setItem(this.key, JSON.stringify(this.value))
      this.stored = this.value
      return true
    } catch {
      return false
    }
  }
}

/** 一个实例的本地草稿。图停手 400ms 再写，状态和说明照常立即写。 */
export class RunDraft {
  readonly id: string
  private readonly changed: (draft: RunDraft) => void
  private readonly state: DraftFile<StateDraft>
  private readonly graph: DraftFile<GraphDraft>
  private timer: number | undefined
  saving = false
  failed = false
  onWriteError?: () => void
  onSaveError?: (error: unknown) => void
  onCommit?: (edits: StateEdit[], result: RunSaveResponse, notify: boolean) => void
  onGraphCommit?: (doc: WorkflowDocument, planId: string) => void

  constructor(id: string, changed: (draft: RunDraft) => void) {
    this.id = id
    this.changed = changed
    this.state = new DraftFile<StateDraft>(`workflow-lite.run-draft.${id}`, (data) => ({
      edits: Array.isArray(data.edits) ? data.edits : [],
      note: typeof data.note === 'string' ? data.note : '',
    }))
    this.graph = new DraftFile<GraphDraft>(`workflow-lite.run-graph.${id}`, (data) =>
      typeof data.base === 'string' && typeof data.doc === 'object' && data.doc !== null
        ? { base: data.base, doc: data.doc }
        : null,
    )
  }

  get fields(): StateDraft {
    return this.state.value ?? { edits: [], note: '' }
  }

  get document(): GraphDraft | null {
    return this.graph.value
  }

  get pending(): boolean {
    return this.state.dirty || this.graph.dirty || this.saving || this.failed
  }

  private update(ok: boolean): void {
    if (this.graph.value === null && !this.state.value?.edits.length) this.failed = false
    this.changed(this)
    if (!ok) this.onWriteError?.()
  }

  writeDraft = (id: string, edits: StateEdit[], note: string): void => {
    if (id !== this.id) return
    if (this.state.value?.edits === edits && this.state.value.note === note) return
    this.state.value = edits.length === 0 && note === '' ? null : { edits, note }
    this.update(this.state.flush())
  }

  stageGraph(next: GraphDraft | null): void {
    if (this.graph.value?.doc === next?.doc && this.graph.value?.base === next?.base) return
    window.clearTimeout(this.timer)
    this.graph.value = next
    if (this.graph.dirty) this.timer = window.setTimeout(() => this.flush(), 400)
    this.update(true)
  }

  flush(): boolean {
    window.clearTimeout(this.timer)
    const state = this.state.flush()
    const graph = this.graph.flush()
    this.update(state && graph)
    return state && graph
  }

  /** 只确认本次发出的改动。等待时又改过的字段和图，继续作为新基线上的本地草稿。 */
  async save(
    request: RunSaveRequest,
    send: () => Promise<RunSaveResponse>,
  ): Promise<RunSaveResponse> {
    this.saving = true
    this.failed = false
    this.changed(this)
    const submitted = this.fields
    try {
      const result = await send()
      const edits = remainingEdits(this.fields.edits, submitted.edits)
      const note = this.fields.note === submitted.note ? '' : this.fields.note
      this.state.value = edits.length === 0 && note === '' ? null : { edits, note }
      if (request.graph && result.planId !== undefined) {
        const latest = this.graph.value
        this.graph.value =
          latest && latest.doc !== request.graph.document
            ? { base: result.planId, doc: latest.doc }
            : null
        this.onGraphCommit?.(request.graph.document, result.planId)
      }
      this.onCommit?.(request.edits, result, request.notify !== false)
      this.flush()
      return result
    } catch (error) {
      this.failed = true
      this.onSaveError?.(error)
      throw error
    } finally {
      this.saving = false
      this.update(true)
    }
  }
}

export class RunWrites {
  private readonly drafts = new Map<string, RunDraft>()
  private readonly saves = new Set<Promise<boolean>>()

  /** 只保留尚未写完或需要重试的实例，普通浏览不会缓存整张图。 */
  draft(id: string): RunDraft {
    return (
      this.drafts.get(id) ??
      new RunDraft(id, (draft) => {
        if (draft.pending) this.drafts.set(id, draft)
        else this.drafts.delete(id)
      })
    )
  }

  track(request: Promise<RunSaveResponse>): Promise<RunSaveResponse> {
    const saved = request.then(
      () => true,
      () => false,
    )
    this.saves.add(saved)
    void saved.then(() => this.saves.delete(saved))
    return request
  }

  flushLocal(): boolean {
    let ok = true
    for (const draft of this.drafts.values()) {
      if (!draft.flush() || draft.failed) ok = false
    }
    return ok
  }

  /** 关闭只写本地草稿并等手动保存，永远不代用户提交或通知模型。 */
  async flush(template: () => Promise<boolean>): Promise<boolean> {
    const local = this.flushLocal()
    const results = await Promise.all([template(), ...this.saves])
    while (this.saves.size > 0) results.push(...(await Promise.all(this.saves)))
    return local && results.every(Boolean) && this.flushLocal()
  }
}
