import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { createHostAccess } from '../../../src/client/app/host'
import { displayTargets } from '../../../src/client/app/useDisplayStats'
import { useWorkflow } from '../../../src/client/app/useWorkflow'
import { type T, zh } from '../../../src/client/i18n'
import { initialState } from '../../../src/client/model/editor'
import { Inspector } from '../../../src/client/ui/editor/Inspector'
import { ResourceItemDialog } from '../../../src/client/ui/resources/ResourceItemDialog'
import { WorkflowView } from '../../../src/client/ui/shell/WorkflowView'
import { InspectorPanes } from '../../../src/client/ui/shell/workflowView/InspectorPanes'
import { useCanvasDisplay } from '../../../src/client/ui/shell/workflowView/useCanvasDisplay'
import { analyzeGraph } from '../../../src/shared/graph'
import type { ResourceItem, WorkflowDocument } from '../../../src/shared/types'
import Studio from './Studio'

// Mount the real desktop provider and inspector without the surrounding React Flow canvas.
vi.mock('../../../src/client/ui/shell/WorkflowView', () => ({ WorkflowView: vi.fn() }))
const t: T = (key) => zh[key]
const rpc = { call: vi.fn() }
const host = createHostAccess(rpc, {})
const placeholder = 'tasks/<task>/design.md'

function render({
  linkedTask,
  outputRoot,
  node = 'task-design',
  item = { kind: 'file', value: placeholder },
  view = 'template',
}: {
  linkedTask?: string
  outputRoot?: string
  node?: string
  item?: ResourceItem
  view?: 'template' | 'plugin' | 'run' | 'follow'
}) {
  const selection = { kind: 'node' as const, id: node }
  const doc: WorkflowDocument = {
    nodes: [
      { id: 'write', type: 'wfNode', position: { x: 0, y: 0 }, data: { prompt: '写设计' } },
      { id: node, type: 'wfResource', position: { x: 200, y: 0 }, data: { items: [item] } },
    ],
    edges: [
      {
        id: 'write->' + node,
        source: 'write',
        target: node,
        sourceHandle: null,
        targetHandle: null,
      },
    ],
    settings: { outputRoot },
    viewport: { x: 0, y: 0, zoom: 1 },
  }
  const analysis = analyzeGraph(doc)
  function Panel() {
    const wf = useWorkflow(rpc, t)
    const common = {
      t,
      host,
      focusPrompt: false,
      onFocusFile: vi.fn(),
    }
    if (view === 'run')
      return (
        <Inspector
          {...common}
          doc={doc}
          analysis={analysis}
          selection={selection}
          onEdit={wf.edit}
          onSelect={wf.select}
          onSeal={wf.seal}
          onSaveTemplate={wf.saveTemplate}
          onDuplicate={vi.fn()}
          onRemoveNode={vi.fn()}
        />
      )
    return (
      <InspectorPanes
        {...common}
        wf={{
          ...wf,
          analysis,
          state: {
            ...wf.state,
            phase: 'ready',
            name: '设计',
            doc,
            selection,
            readOnly: view === 'follow',
          },
        }}
        live
        focus={null}
        focusLibrary={vi.fn()}
        addToCanvas={vi.fn()}
        freshTemplateLook={vi.fn()}
        freeStepName={vi.fn()}
        select={wf.select}
        duplicate={vi.fn()}
        removeNode={vi.fn()}
        focusCanvas={vi.fn()}
        openMemoryPick={vi.fn()}
      />
    )
  }
  vi.mocked(WorkflowView).mockImplementation(Panel)
  const html = renderToStaticMarkup(
    view === 'plugin' ? (
      <Panel />
    ) : (
      <Studio
        active
        root="/work"
        host="codex"
        linkedTask={linkedTask}
        runs={[]}
        recent={[]}
        actions={{ current: null }}
        onLocation={vi.fn()}
        openWorkspace={vi.fn()}
        launch={vi.fn()}
        notify={vi.fn()}
      />
    ),
  )
  const row = html.match(/data-testid="wl-resource-item">([\s\S]*?)<\/button>/u)?.[1]
  return {
    location: row?.match(/data-mono="true">([^<]*)</u)?.[1],
    tip: row?.match(/data-wl-tip="([^"]*)"/u)?.[1],
  }
}

it('uses the selected task for the resource location and tooltip without rewriting the template', () => {
  const item: ResourceItem = Object.freeze({ kind: 'file', value: placeholder, note: '保留' })
  for (const linkedTask of ['search', '第二个任务']) {
    const path = `.specrune/tasks/${linkedTask}/design.md`
    expect(render({ linkedTask, item, outputRoot: '/other' })).toEqual({
      location: path,
      tip: path,
    })
  }
  const path = '.workflow-lite/runs/{instance}/out/design.md'
  expect(render({ item })).toEqual({ location: path, tip: path })
})

it('uses the configured output for each unlinked stock document', () => {
  for (const name of ['prd', 'design', 'implement', 'review']) {
    const item: ResourceItem = { kind: 'file', value: `tasks/<task>/${name}.md` }
    const path = `D:/out/${name}.md`
    expect(render({ item, node: 'task-' + name, outputRoot: 'D:\\out' })).toEqual({
      location: path,
      tip: path,
    })
  }
  expect(render({ outputRoot: '.' })).toEqual({ location: 'design.md', tip: 'design.md' })
})

it('leaves ordinary resources, edited paths and other views under their original ownership', () => {
  const props = { linkedTask: 'search', outputRoot: 'saved' }
  const raw = 'tasks/&lt;task&gt;/design.md'
  const original = { location: 'saved/' + raw, tip: raw }
  for (const view of ['plugin', 'run', 'follow'] as const)
    expect(render({ ...props, view })).toEqual(original)
  expect(render({ ...props, node: 'other' })).toEqual(original)
  expect(render({ ...props, item: { kind: 'folder', value: placeholder } })).toEqual(original)
  const value = 'docs/design.md'
  expect(render({ ...props, item: { kind: 'file', value } })).toEqual({
    location: 'saved/' + value,
    tip: value,
  })
  const snapshot = '/work/.specrune/tasks/older/design.md'
  expect(render({ ...props, view: 'run', item: { kind: 'file', value: snapshot } })).toEqual({
    location: snapshot,
    tip: snapshot,
  })
})

it('keeps the placeholder editable while previewing the effective file destination', () => {
  const path = '.specrune/tasks/search/design.md'
  const html = renderToStaticMarkup(
    <ResourceItemDialog
      t={t}
      host={host}
      owner="设计"
      kind="file"
      initial={{ kind: 'file', value: placeholder }}
      written
      root="other"
      others={[]}
      locate={(item) => (item.value === placeholder ? path : undefined)}
      onSave={vi.fn()}
      onClose={vi.fn()}
    />,
  )
  expect(html).toContain('value="tasks/&lt;task&gt;/design.md"')
  expect(html).toContain('>' + path + '</code>')
})

it('marks desktop folders in both polling and on-demand lookups, leaving plugin requests alone', () => {
  const node = 'task-design'
  const value = placeholder
  const doc: WorkflowDocument = {
    viewport: { x: 0, y: 0, zoom: 1 },
    edges: [],
    nodes: [
      {
        id: node,
        type: 'wfResource',
        position: { x: 0, y: 0 },
        data: { view: { item: 0, width: 320, height: 200 }, items: [{ kind: 'folder', value }] },
      },
    ],
  }
  for (const scope of [undefined, '', 'search']) {
    const target = scope === undefined ? { node, value } : { node, value, kind: 'folder' }
    expect(displayTargets(doc, scope)).toEqual([{ ...target, item: 0 }])
    const call = vi.fn().mockResolvedValue({ latest: [null] })
    function Probe() {
      const { canvasDisplay } = useCanvasDisplay({
        rpc: { call },
        scope,
        state: { ...initialState, doc, name: '设计' },
        runId: null,
        openRun: vi.fn(),
        quiet: true,
      })
      canvasDisplay.latest.want(node, 0)
      return null
    }
    renderToStaticMarkup(<Probe />)
    expect(call).toHaveBeenCalledWith('run/latest', expect.objectContaining({ targets: [target] }))
  }
})
