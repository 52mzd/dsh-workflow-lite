import type { WorkflowLiteRpc } from '../../../../../src/client/rpc'
import type { Point, WorkflowDocument } from '../../../../../src/shared/types'
import type { WorkflowLiteEndpoint, WorkflowLiteRpcMap } from '../../../../../src/shared/wire'
import type { GraphProgress } from '../../../../../src/shared/wire/graph'
import { RUN_FILE_TEXT_MAX, type RunFileResponse } from '../../../../../src/shared/wire/run'
import type { TaskDocumentData } from '../../studio/TaskDocumentsModel'

export interface Scope {
  root: string
  id: string
}
export interface Task extends Scope {
  title: string
  revision: string
  updated: number
}
export interface Snapshot {
  name: string
  document: WorkflowDocument
  definition?: WorkflowDocument
  progress: GraphProgress
  files?: Record<string, string>
}
export type Read = (route: 'task-docs', scope: Scope) => Promise<TaskDocumentData>

type Handlers = {
  [K in WorkflowLiteEndpoint]?: (
    args: WorkflowLiteRpcMap[K]['args'],
  ) => WorkflowLiteRpcMap[K]['result'] | Promise<WorkflowLiteRpcMap[K]['result']>
}

// The viewer's file cache is shared by every mount. A signal must also change
// on reentry, even if two versions have the same length and task timestamp.
let lastSignal = 0

/** Only the observer resolves opaque identifiers. Layout changes stay in this
 * instance, and no request can reach the editable workflow store. */
export function projection(task: Task, graph: Snapshot, read: Read) {
  const { root, id } = task
  const positions = new Map<string, Point>()
  const signals = new Map<string, { text: string; truncated: boolean; mtime: number }>()
  let pending: Promise<TaskDocumentData> | undefined
  let disposed = false

  const name = () => graph.name || task.title
  const hasDefinition = () =>
    !!graph.definition?.nodes.some((node) => node.type === 'wfNode' && node.id !== 'task')
  const metadata = () => ({
    name: name(),
    source: 'specrune',
    sourceLabel: 'SpecRune',
    readonly: true as const,
    sourceKey: id,
  })

  function progressDocument(): WorkflowDocument {
    if (!positions.size) return graph.document
    return {
      ...graph.document,
      nodes: graph.document.nodes.map((node) => {
        const position = positions.get(node.id)
        return position ? { ...node, position } : node
      }),
    }
  }

  async function file(node: string, value?: string): Promise<RunFileResponse | null> {
    const { files } = graph
    if (!files || !Object.hasOwn(files, node)) return null
    const key = files[node]
    const card = graph.document.nodes.find((n) => n.id === node)
    const item = card?.type === 'wfResource' ? card.data.items[0] : undefined
    if (item?.kind !== 'file' || (value !== undefined && value !== item.value)) return null
    const request = (pending ??= read('task-docs', { root, id }))
    const { docs } = await request.catch((error) => {
      if (pending === request) pending = undefined
      throw error
    })
    if (pending !== request || !Object.hasOwn(docs, key)) return null
    const { content: text, truncated = false } = docs[key]
    let signal = signals.get(key)
    if (!signal || signal.text !== text || signal.truncated !== truncated) {
      lastSignal = Math.max(lastSignal + 1, task.updated || 1)
      signal = { text, truncated, mtime: lastSignal }
      signals.set(key, signal)
    }
    return {
      text,
      mtime: signal.mtime,
      size: new TextEncoder().encode(text).length,
      kind: truncated ? 'tooLarge' : 'markdown',
      limit: RUN_FILE_TEXT_MAX,
      display: item.value,
      path: item.value,
      exists: true,
    }
  }

  const handlers: Handlers = {
    'graph/list': () => ({
      workflows: [
        {
          ...metadata(),
          sourceRef: id,
          hasDefinition: hasDefinition() || undefined,
          nodeCount: graph.document.nodes.length,
          updatedAt: task.updated,
        },
      ],
      templates: { nodes: [] },
      tagColors: {},
      warnings: [],
      limits: { maxNodes: 400, saveDebounceMs: 350 },
    }),
    'graph/load': ({ view }) => {
      const definition = view === 'definition' && hasDefinition() ? graph.definition : undefined
      return {
        ...metadata(),
        hash: task.revision,
        view: definition ? 'definition' : 'progress',
        document: definition ?? progressDocument(),
        progress: definition ? undefined : graph.progress,
        problems: [],
        warnings: [],
      }
    },
    'graph/save': ({ document, sourceKey }) => {
      if (sourceKey !== id) throw Error('当前流程仅供查看。')
      for (const { id, position } of document.nodes) {
        if (Number.isFinite(position?.x) && Number.isFinite(position?.y)) {
          positions.set(id, { x: position.x, y: position.y })
        }
      }
      return { hash: task.revision, warnings: [], conflictIds: [] }
    },
    'run/latest': async ({ targets }) => ({
      latest: await Promise.all(
        targets.map(async ({ node, value }) => {
          const result = await file(node, value)
          return result ? { instance: id, item: 0, size: result.size, mtime: result.mtime } : null
        }),
      ),
    }),
    'run/file': async (args) => {
      const result =
        args.id === id && args.item === 0 && args.node && !args.path && !args.sub
          ? await file(args.node)
          : null
      if (!result) throw Error('当前步骤没有此文档。')
      return result
    },
    'run/list': () => ({ instances: [] }),
    'trigger/list': () => ({ triggers: [], hookOrigin: '' }),
    'trigger/all': () => ({ triggers: [], hookOrigin: '' }),
    'memory/list': () => ({ memories: [] }),
    'host/agents': () => ({ presets: [], providers: [], failures: [], modelSelectable: false }),
    'host/mcpServers': () => ({ servers: [], available: false, complete: false }),
    'host/skills': () => ({ skills: [], available: false }),
    'remote/origins': () => ({ origins: [] }),
  }

  const rpc: WorkflowLiteRpc = {
    async call(endpoint, args) {
      if (
        disposed ||
        ('sourceKey' in args && args.sourceKey !== undefined && args.sourceKey !== id)
      )
        throw Error('任务已切换。')
      const handler = handlers[endpoint]
      if (!handler) throw Error('当前流程仅供查看。')
      return handler(args)
    },
  }

  return {
    rpc,
    name,
    hasDefinition,
    update(next: Task, snapshot: Snapshot) {
      if (disposed || id !== next.id || root !== next.root) throw Error('任务已切换。')
      task = next
      graph = snapshot
      pending = undefined
    },
    dispose() {
      disposed = true
      pending = undefined
      signals.clear()
      positions.clear()
    },
  }
}
