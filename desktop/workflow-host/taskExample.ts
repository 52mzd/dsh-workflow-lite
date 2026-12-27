/** Desktop compatibility for the original, unchanged 14-step task example. */
import { isDeepStrictEqual } from 'node:util'
import type { T } from '../../src/client/i18n.ts'
import { en, zh } from '../../src/client/i18n/library.ts'
import { initialState, reduce } from '../../src/client/model/editor.ts'
import { legacyTasksStarterGraph, tasksStarterGraph } from '../../src/client/model/library.ts'
import type { Repository, RepositoryOptions } from '../../src/host/store/repository.ts'
import { cloneDocument, withoutWorkflowId } from '../../src/shared/model.ts'
import type { WorkflowDocument } from '../../src/shared/types.ts'

function insert(build: typeof tasksStarterGraph, t: T) {
  const empty = { nodes: [], edges: [], viewport: { x: 0, y: 0, zoom: 1 } }
  const state = { ...initialState, phase: 'ready' as const, doc: empty }
  const { doc } = reduce(state, { type: 'addGraph', ...build(t) })
  if (!doc) throw Error('无法创建任务流示例')
  return doc
}

const samples = [zh, en].map((dictionary) => {
  const translate: T = (key) => dictionary[key as keyof typeof dictionary]
  return {
    old: insert(legacyTasksStarterGraph, translate),
    current: insert(tasksStarterGraph, translate),
  }
})

// The definition viewer borrows only the stock template's geometry and edges.
export const taskExample = samples[0].current

function currentExample(document: WorkflowDocument): WorkflowDocument {
  const sample = samples.find(
    ({ old }) =>
      document.nodes.length === old.nodes.length &&
      document.edges.length === old.edges.length &&
      isDeepStrictEqual(withoutWorkflowId(document), old),
  )
  if (!sample) return document
  return cloneDocument({ ...document, ...sample.current })
}

// Keep the original content hash for optimistic saves. Merely opening the
// example never writes the file, changes a stored version or rewires a run.
export function withTaskExample(
  repository: Repository,
  validate: NonNullable<RepositoryOptions['validate']>,
): Repository {
  return {
    ...repository,
    async load(name) {
      const loaded = await repository.load(name)
      if (!loaded.loadable || !loaded.document) return loaded
      const document = currentExample(loaded.document)
      if (document === loaded.document) return loaded
      return { ...loaded, document, problems: validate(document, name) }
    },
  }
}
