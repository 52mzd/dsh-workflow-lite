import { expect, it, vi } from 'vitest'
import { taskDocumentEntries, type TaskDocumentData } from '../../studio/TaskDocumentsModel'
import { projection, type Snapshot, type Task } from './projection'

const task: Task = { id: 'task-a', root: 'project-a', title: '测试', revision: 'a', updated: 1000 }
const node = 'task-prd'
const value = 'prd.md'
const graph: Snapshot = {
  name: task.title,
  document: {
    nodes: [
      { id: '1.1', type: 'wfNode', position: { x: 40, y: 50 }, data: { prompt: '需求探索' } },
      {
        id: node,
        type: 'wfResource',
        position: { x: 400, y: 50 },
        data: { items: [{ kind: 'file', value }] },
      },
    ],
    edges: [
      { id: '1.1->prd', source: '1.1', target: node, sourceHandle: null, targetHandle: null },
    ],
    viewport: { x: 0, y: 0, zoom: 1 },
  },
  progress: { nodes: {}, taken: [] },
  files: { [node]: 'prd' },
}
const scope = { name: graph.name, sourceKey: task.id }
const file = { node, id: task.id, item: 0 }
const latest = { workflow: graph.name, sourceKey: task.id, targets: [{ node, value }] }
const detail = (content: string) => ({ docs: { prd: { content } } })

it('keeps only the temporary layout of a read-only graph, without saving or launching a workflow', async () => {
  const get = vi.fn(async () => detail('文档'))
  const { rpc } = projection(task, { ...graph, definition: graph.document }, get)
  expect((await rpc.call('graph/list', {})).workflows).toMatchObject([
    { ...scope, readonly: true, hasDefinition: true },
  ])
  const document = structuredClone(graph.document)
  const position = { x: 12, y: 90 }
  document.nodes[0].position = position
  document.nodes[0].data = { prompt: '伪造的提示词' }
  document.edges = []
  document.settings = { outputRoot: 'tmp' }
  await rpc.call('graph/save', { ...scope, document, baseHash: task.revision })
  const loaded = await rpc.call('graph/load', scope)
  const moved = structuredClone(graph.document)
  moved.nodes[0].position = position
  expect(loaded.document).toEqual(moved)
  expect(loaded.readonly).toBe(true)
  const definition = await rpc.call('graph/load', { ...scope, view: 'definition' })
  expect(definition.document).toEqual(graph.document)
  expect(definition.progress).toBeUndefined()
  const fresh = projection(task, graph, get)
  expect((await fresh.rpc.call('graph/load', scope)).document).toEqual(graph.document)
  await expect(rpc.call('graph/delete', scope)).rejects.toThrow()
  await expect(rpc.call('run/start', { workflow: scope.name, session: 'other' })).rejects.toThrow()
  expect(get).not.toHaveBeenCalled()
})

it('uses only scoped task documents and rejects other tasks, paths and missing cards', async () => {
  const get = vi.fn(async () => detail('文档'))
  const port = projection(task, graph, get)
  const { rpc } = port
  await expect(rpc.call('graph/load', { ...scope, sourceKey: 'other' })).rejects.toThrow()
  await expect(
    rpc.call('graph/save', {
      ...scope,
      sourceKey: 'other',
      document: graph.document,
      baseHash: null,
    }),
  ).rejects.toThrow()
  await expect(rpc.call('run/latest', { ...latest, sourceKey: 'other' })).rejects.toThrow()
  await expect(rpc.call('run/file', { ...file, id: 'other' })).rejects.toThrow()
  await expect(rpc.call('run/file', { ...file, path: 'other.md' })).rejects.toThrow()
  await expect(rpc.call('run/file', { ...file, node: 'constructor' })).rejects.toThrow()
  expect(() => port.update({ ...task, root: 'other' }, graph)).toThrow()
  expect(get).not.toHaveBeenCalled()
  await expect(rpc.call('run/file', file)).resolves.toMatchObject({ text: '文档' })
  expect(get).toHaveBeenCalledExactlyOnceWith('task-docs', { root: task.root, id: task.id })
})

it('updates equal-length edits and reentry, keeping file tokens stable on progress-only refresh', async () => {
  let text = '版本甲'
  const get = vi.fn(async () => detail(text))
  const port = projection(task, graph, get)
  const first = await port.rpc.call('run/file', file)
  expect((await port.rpc.call('run/latest', latest)).latest[0]?.mtime).toBe(first.mtime)
  expect(get).toHaveBeenCalledTimes(1)
  text = '版本乙'
  port.update({ ...task, revision: 'b' }, graph)
  const second = await port.rpc.call('run/file', file)
  expect(second.size).toBe(first.size)
  expect(second.mtime).not.toBe(first.mtime)
  expect(second.text).toBe(text)
  port.update({ ...task, revision: 'c' }, graph)
  expect(await port.rpc.call('run/file', file)).toEqual(second)
  const fresh = projection(task, graph, get)
  expect((await fresh.rpc.call('run/file', file)).mtime).not.toBe(second.mtime)
})

it('ignores in-flight reads after revision changes or disposal', async () => {
  let resolve!: (detail: TaskDocumentData) => void
  const get = () =>
    new Promise<TaskDocumentData>((done) => {
      resolve = done
    })
  const port = projection(task, graph, get)
  const old = port.rpc.call('run/latest', latest)
  port.update({ ...task, revision: 'b' }, graph)
  resolve(detail('旧文档'))
  await expect(old).resolves.toEqual({ latest: [null] })
  const closing = port.rpc.call('run/file', file)
  port.dispose()
  resolve(detail('旧任务'))
  await expect(closing).rejects.toThrow()
  await expect(port.rpc.call('graph/list', {})).rejects.toThrow()
})

it('groups task bodies without enabling project spec lookups in the ring', () => {
  const data = {
    docs: { prd: { content: '需求', spec: true, path: 'other.md' } },
    researchFiles: [{ name: 'notes.md', content: '笔记' }],
    specRefs: ['.specrune/spec/frontend/index.md'],
  }
  const entries = taskDocumentEntries(data)
  expect(entries.map((doc) => doc.path)).toEqual(['prd.md', 'notes.md'])
  expect(entries.some((doc) => 'spec' in doc)).toBe(false)
})
