import '@xyflow/react/dist/base.css'
import { createRef } from 'react'
import { createRoot } from 'react-dom/client'
import {
  EmbeddedViewContext,
  type EmbeddedView,
  type EditorActions,
} from '../../../../../src/client/app/embeddedView'
import { type T, zh } from '../../../../../src/client/i18n'
import { WorkflowView } from '../../../../../src/client/ui/shell/WorkflowView'
import { DocReader } from '../../studio/TaskDocuments'
import { taskDocumentEntries } from '../../studio/TaskDocumentsModel'
import { bindTaskCanvas } from './canvasEvents'
import { projection, type Read, type Scope, type Snapshot, type Task } from './projection'
import { TaskPane, type Source } from './TaskPane'
import paneStyles from './TaskPane.module.css'
import css from './canvas.module.css'

interface Options {
  get: Read
  holder: HTMLElement
  onStep(id: string, taskId: string): void
}
type Reading = Scope & { kind: 'task'; title: string }
const scopeKey = ({ root, id }: Scope) => JSON.stringify([root, id])
const label: T = (key) => {
  if (key === 'show.mode.edit') return '流程'
  if (key === 'show.mode.editTip') return '查看步骤和连线'
  return zh[key]
}

function mountCanvas(host: HTMLElement, task: Task, graph: Snapshot, { get, onStep }: Options) {
  const key = scopeKey(task)
  const port = projection(task, graph, get)
  const actions = createRef<EditorActions>()
  const events = bindTaskCanvas(host, (id) => onStep(id, task.id))
  const element = document.createElement('div')
  element.className = css.content
  host.append(element)
  host.hidden = host.inert = false
  const root = createRoot(element)
  const embedded: EmbeddedView = {
    actions,
    followSource: null,
    displayScope: key,
    fitSmall: true,
    workspace: { cwd: undefined, unchosen: true, choosable: false, choices: [], choose() {} },
    startDrag() {},
    onLocation(location) {
      if (location.sourceKey !== task.id || !element.isConnected) return
      host.dataset.view = location.view || 'progress'
      host.dataset.ready = 'true'
    },
  }
  root.render(
    <EmbeddedViewContext.Provider value={embedded}>
      <WorkflowView rpc={port.rpc} t={label} place={{ kind: 'page', workspace: 'ring:' + key }} />
    </EmbeddedViewContext.Provider>,
  )

  let revision = task.revision
  let definitionJSON = JSON.stringify(graph.definition)
  return {
    key,
    highlight: events.highlight,
    hasDefinition: port.hasDefinition,
    async update(next: Task, snapshot: Snapshot) {
      if (next.revision === revision) return
      const name = port.name()
      const hadDefinition = port.hasDefinition()
      port.update(next, snapshot)
      const definition = host.dataset.view === 'definition' && port.hasDefinition()
      const nextJSON = JSON.stringify(snapshot.definition)
      const reopen =
        name !== port.name() ||
        hadDefinition !== port.hasDefinition() ||
        (definition && definitionJSON !== nextJSON)
      revision = next.revision
      definitionJSON = nextJSON
      if (reopen) {
        await actions.current?.openTemplate(
          port.name(),
          task.id,
          definition ? 'definition' : 'progress',
        )
      } else if (!definition) {
        await actions.current?.refreshProgress(task.id)
      }
    },
    async toggleDefinition() {
      if (!port.hasDefinition() || host.hidden) return
      const view = host.dataset.view === 'definition' ? 'progress' : 'definition'
      await actions.current?.openTemplate(port.name(), task.id, view)
    },
    dispose() {
      events.dispose()
      port.dispose()
      host.hidden = host.inert = true
      delete host.dataset.ready
      delete host.dataset.view
      element.remove()
      // The workbench can dispose the surface during its own React commit.
      queueMicrotask(() => root.unmount())
    },
  }
}

/** The ring owns navigation and the graph request. Only the document reader
 * and the original canvas are mounted in the two light DOM slots. */
export function connect(options: Options) {
  const { holder, get } = options
  const documents = document.createElement('div')
  documents.slot = 'documents'
  documents.className = 'ring-task-pane ' + paneStyles.pane
  const canvas = document.createElement('div')
  canvas.slot = 'task'
  canvas.className = 'original-studio ' + css.canvas
  canvas.dataset.workspace = 'task'
  canvas.hidden = canvas.inert = true
  holder.append(documents, canvas)
  const reader = document.createElement('div')
  document.body.append(reader)
  const dialog = createRoot(reader)
  const paneRoot = createRoot(documents)

  let editor: ReturnType<typeof mountCanvas> | undefined
  let disposed = false
  let generation = 0

  function hide() {
    generation++
    editor?.dispose()
    editor = undefined
  }

  async function project(task: Task, snapshot: Promise<Snapshot> | Snapshot) {
    if (disposed) return
    if (editor && editor.key !== scopeKey(task)) hide()
    const ticket = ++generation
    const graph = await snapshot
    if (ticket !== generation) return
    if (!Array.isArray(graph.document?.nodes) || !graph.progress)
      throw Error('暂时无法读取流程图。')
    if (editor) await editor.update(task, graph)
    else editor = mountCanvas(canvas, task, graph, options)
  }

  function close() {
    if (!disposed) dialog.render(null)
  }

  function docs({ root, id, title, kind }: Reading) {
    if (disposed || kind !== 'task' || !root || !id) return
    const load = async () => taskDocumentEntries(await get('task-docs', { root, id }))
    dialog.render(
      <DocReader
        key={scopeKey({ root, id })}
        title="任务文档"
        subtitle={title}
        root=""
        load={load}
        close={close}
      />,
    )
  }

  const pane = {
    update(source: Source) {
      if (!disposed) paneRoot.render(<TaskPane key={scopeKey(source)} source={source} read={get} />)
    },
    clear() {
      if (disposed) return
      close()
      paneRoot.render(null)
    },
  }

  return {
    pane,
    highlight: (id: string) => editor?.highlight(id),
    project,
    hide,
    docs,
    toggleDefinition: () => editor?.toggleDefinition(),
    hasDefinition: () => editor?.hasDefinition() ?? false,
    dispose() {
      if (disposed) return
      disposed = true
      hide()
      canvas.remove()
      documents.remove()
      reader.remove()
      queueMicrotask(() => {
        dialog.unmount()
        paneRoot.unmount()
      })
    },
  }
}
