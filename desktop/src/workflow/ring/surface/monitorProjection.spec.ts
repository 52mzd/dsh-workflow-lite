import { readFileSync } from 'node:fs'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { EmbeddedViewContext, type EmbeddedView } from '../../../../../src/client/app/embeddedView'
import type { T } from '../../../../../src/client/i18n'
import { initialState } from '../../../../../src/client/model/editor'
import { showLayout, type ShowView } from '../../../../../src/client/model/showLayout'
import type { RunDecor } from '../../../../../src/client/ui/canvas/Canvas'
import { buildEdges } from '../../../../../src/client/ui/canvas/flow/buildEdges'
import { buildRoutes } from '../../../../../src/client/ui/canvas/flow/buildRoutes'
import { buildTexts } from '../../../../../src/client/ui/canvas/flow/buildTexts'
import { FlowStreaks } from '../../../../../src/client/ui/faces/FlowStreaks'
import { TopBar, type TopBarProps } from '../../../../../src/client/ui/shell/TopBar'
import { ShowScene } from '../../../../../src/client/ui/show/ShowScene'
import { analyzeGraph } from '../../../../../src/shared/graph'
import { type MonitorDiagram, monitorProjection } from './monitorProjection'
import { projection, type Snapshot } from './projection'

// Record the actual paths passed to the animation layer without a browser clock.
vi.mock('../../../../../src/client/ui/faces/FlowStreaks', () => ({
  FlowStreaks: vi.fn(() => null),
}))
vi.mock('../../../../../src/client/ui/shell/WorkflowSwitcher', () => ({
  WorkflowSwitcher: () => null,
}))

const frame: MonitorDiagram = {
  rev: 3,
  current: 1,
  paused: false,
  incoming: 2,
  nodes: [
    { id: '2.1', title: '实现', round: 1, status: 'done' },
    { id: '2.2', title: '审查', round: 2, status: 'running' },
    { id: '2.3', title: '修复', round: 1, status: 'done' },
    { id: '3.4', title: '自定义', round: 0, status: 'pending' },
  ],
  edges: [
    { from: 0, to: 1, taken: true },
    { from: 1, to: 2, taken: true, when: 'fail' },
    { from: 2, to: 1, taken: true, when: 'pass' },
    { from: 1, to: 3, taken: false, when: 'pass', orderOnly: true },
  ],
}

const t: T = (key) => key
const noop = () => {}

it('omits launch and session controls only from an observer toolbar', () => {
  // The switcher is mocked. Type the real state and controls used in this
  // render without constructing an editor, a session or a running instance.
  type ToolbarFixture = Pick<TopBarProps, 't' | 'runId'> & {
    wf: Pick<TopBarProps['wf'], 'state'>
    canvas: Pick<TopBarProps['canvas'], 'mode' | 'pick'>
    launch: Pick<TopBarProps['launch'], 'blocked' | 'follow'>
  }
  const props: ToolbarFixture = {
    t,
    runId: null,
    wf: {
      state: {
        ...initialState,
        phase: 'ready',
        name: 'SpecRune',
        readOnly: true,
        sourceKey: 'now',
      },
    },
    canvas: { mode: 'edit', pick: { types: [], desc: false, split: true } },
    launch: {
      blocked: 'launch.followOnly',
      follow: { running: true, onPause: noop, onResume: noop },
    },
  }
  const render = (followSource?: string | null, bar = props) =>
    renderToStaticMarkup(
      createElement(
        EmbeddedViewContext.Provider,
        { value: { followSource } as EmbeddedView },
        createElement(TopBar, bar as TopBarProps),
      ),
    )
  expect(render(null)).toContain('wl-canvas-mode-edit')
  for (const scope of [null, 'previous'])
    expect(render(scope)).not.toMatch(
      /wl-launch|wl-follow-controls|wl-follow-pause|wl-follow-resume/,
    )
  expect(render('now')).toContain('wl-follow-controls')
  const unknown = {
    ...props,
    launch: { ...props.launch, follow: { onPause: noop, onResume: noop } },
  }
  expect(render('now', unknown)).not.toContain('wl-follow-controls')
  expect(render(undefined, unknown)).toContain('wl-follow-controls')
  expect(render()).toContain('wl-follow-controls')
})

function editingEdges(doc: Snapshot['document'], run: RunDecor, hoverEdge: string | null) {
  const edges = buildEdges({
    doc,
    analysis: analyzeGraph(doc),
    selection: null,
    texts: buildTexts(t),
    onPick: noop,
    acts: { note: noop, seal: noop },
    focusFile: null,
    hoverEdge,
    routes: buildRoutes({
      doc,
      sizes: new Map(),
      dragging: {},
      sized: 0,
      routeBase: { current: null },
    }),
    t,
    run,
    edgeCache: { current: { t, onPick: noop, acts: null, map: new Map() } },
  })
  return edges.filter((edge) => edge.data?.active).map((edge) => edge.id)
}

function showingEdges(
  doc: Snapshot['document'],
  run: RunDecor,
  peekLine: string | null,
  view?: ShowView,
) {
  const layout = showLayout(
    doc,
    analyzeGraph(doc),
    { types: [], desc: false, split: true },
    () => 0,
    view,
  )
  const streaks = vi.mocked(FlowStreaks)
  streaks.mockClear()
  const html = renderToStaticMarkup(
    createElement(ShowScene, {
      t,
      doc,
      layout,
      run,
      peekLine,
      desc: false,
      answers: undefined,
      memories: null,
      mcp: null,
      workflows: undefined,
      agents: null,
      peek: null,
      point: null,
      live: null,
      enter: null,
      glidePhase: null,
      glideDelay: 0,
      fx: { attach: noop, before: null, leaving: [] },
      onStep: noop,
      onDock: noop,
      onTrigger: noop,
      onStatus: undefined,
      onLine: noop,
      onBoard: noop,
      onBoardOpen: noop,
    }),
  )
  const active = layout.lines.filter((line) =>
    html.includes(`d="${line.drawn}" data-active="true"`),
  )
  expect(streaks.mock.calls.filter(([p]) => p.active).map(([p]) => p.path)).toEqual(
    active.map((line) => line.path),
  )
  return active.map((line) => line.id)
}

function decorate(progress: Snapshot['progress']): RunDecor {
  return {
    nodes: Object.fromEntries(
      Object.entries(progress.nodes).map(([id, node]) => [id, { ...node, edited: false }]),
    ),
    taken: new Set(progress.taken),
    files: {},
  }
}

for (const activeEdges of [editingEdges, showingEdges]) {
  it(`${activeEdges.name} distinguishes the current arrival from previously taken edges`, () => {
    const active = (incoming: number, hover: string | null = null, legacy = false) => {
      const { document, progress } = monitorProjection({ ...frame, incoming }, 1320)
      if (legacy) for (const node of Object.values(progress.nodes)) delete node.incoming
      return activeEdges(document, decorate(progress), hover).sort()
    }
    const original = '2.1->2.2'
    const review = '2.3->2.2#pass'
    expect(active(2)).toEqual([review])
    expect(active(0)).toEqual([original])
    expect(active(-1)).toEqual([])
    expect(active(2, original)).toEqual([original, review])
    expect(active(2)).toEqual([review])
    expect(active(-1, null, true)).toEqual([original, review])
  })
}

it('keeps the confirmed review streak when the presentation wraps across rows', () => {
  const { document, progress } = monitorProjection(frame, 320)
  expect(showingEdges(document, decorate(progress), null, { w: 320, h: 1200 })).toEqual([
    '2.3->2.2#pass',
  ])
})

it('keeps real review order, conditions and the original read-only canvas', async () => {
  const graph = monitorProjection(frame, 1320)
  const { document, progress } = graph
  expect(document.nodes.map((n) => n.position)).toEqual([
    { x: 80, y: 80 },
    { x: 430, y: 80 },
    { x: 780, y: 80 },
    { x: 80, y: 234 },
  ])
  expect(document.nodes[0].data).toMatchObject({
    label: '2.1 实现',
    description: expect.any(String),
    icon: expect.any(String),
  })
  expect(document.nodes[3].data).toEqual({ label: '3.4 自定义' })
  expect(document.edges[3].data).toEqual({ when: 'pass', handoff: false })
  expect(progress.taken).toEqual(['2.1->2.2', '2.2->2.3#fail', '2.3->2.2#pass'])
  expect(progress.nodes['2.2']).toEqual({ status: 'running', round: 2, incoming: '2.3->2.2#pass' })
  const task = { id: 'monitor', root: 'local', revision: '3', updated: 0, title: 'SpecRune' }
  const { rpc } = projection(task, graph, async () => {
    throw Error('unexpected file read')
  })
  const list = await rpc.call('graph/list', {})
  expect(list.workflows[0]).toMatchObject({ readonly: true, sourceKey: task.id })
  expect(JSON.stringify(graph)).not.toMatch(/prompt|\.specrune|\.md|\/Users|messages/)
})
it('adapts the viewport without inventing a connection between neighboring steps', () => {
  const graph = monitorProjection({ ...frame, edges: [] }, 490)
  expect(graph.document.edges).toEqual([])
  expect(graph.progress.taken).toEqual([])
  expect(graph.document.nodes.map((n) => n.position.x)).toEqual([80, 80, 80, 80])
})

it('keeps a second review round read-only and clears live activity when it ends', async () => {
  const task = { id: 'monitor', root: 'local', revision: '3', updated: 0, title: 'SpecRune' }
  const read = vi.fn()
  const view = projection(task, monitorProjection(frame, 980), read)
  const args = { name: 'SpecRune', sourceKey: task.id }
  const active = await view.rpc.call('graph/load', args)
  expect(active.progress?.nodes['2.2']).toMatchObject({ round: 2, status: 'running' })
  const done = monitorProjection(
    {
      ...frame,
      rev: 4,
      current: -1,
      nodes: frame.nodes.map((node) =>
        node.status === 'running' ? { ...node, status: 'done' } : node,
      ),
    },
    980,
  )
  view.update({ ...task, revision: '4' }, done)
  const ended = await view.rpc.call('graph/load', args)
  expect(ended).toMatchObject({ readonly: true, hash: '4', view: 'progress' })
  expect(ended.progress?.nodes['2.2']).toEqual({ status: 'done', round: 2, incoming: null })
  expect(showingEdges(done.document, decorate(done.progress), null)).toEqual([])
  expect(await view.rpc.call('run/list', {})).toEqual({ instances: [] })
  await expect(view.rpc.call('run/load', { id: task.id })).rejects.toThrow('仅供查看')
  await expect(
    view.rpc.call('run/start', { session: task.id, workflow: args.name }),
  ).rejects.toThrow('仅供查看')
  for (const action of ['pause', 'resume'] as const)
    await expect(view.rpc.call('follow/control', { workflow: args.name, action })).rejects.toThrow(
      '仅供查看',
    )
  expect(read).not.toHaveBeenCalled()
})

it('keeps offscreen steps and their actual edges in a large read-only document', () => {
  const nodes = [
    ...frame.nodes,
    ...Array.from({ length: 61 }, (_, i) => ({ ...frame.nodes[3], id: '9.' + (i + 1) })),
  ]
  const edges = [...frame.edges, { from: 64, to: 1, taken: true, when: 'pass' }]
  const { document, progress } = monitorProjection({ ...frame, nodes, edges }, 490)
  expect(document.nodes.map(({ id }) => id)).toEqual(nodes.map(({ id }) => id))
  expect(document.nodes[64].position.y).toBeGreaterThan(document.nodes[63].position.y)
  expect(document.edges).toHaveLength(edges.length)
  expect(document.edges.at(-1)).toMatchObject({
    source: '9.61',
    target: '2.2',
    data: { when: 'pass' },
  })
  expect(progress.taken.at(-1)).toBe('9.61->2.2#pass')
})

it('applies pause before the first render and on live updates, ignoring stale frames', async () => {
  const postMessage = vi.fn()
  const page = Object.assign(new EventTarget(), { nsgo: { postMessage } })
  const holder = { dataset: { paused: '' } }
  const render = vi.fn(() => holder.dataset.paused)
  vi.stubGlobal('window', page)
  vi.stubGlobal('document', { getElementById: () => holder })
  vi.doMock('./index', () => ({ connect: () => ({ project: render, highlight: vi.fn() }) }))
  try {
    await import('./monitorCanvas')
    const send = (rev: number, paused: boolean) =>
      page.dispatchEvent(
        new MessageEvent('message', { data: JSON.stringify({ ...frame, rev, paused }) }),
      )
    send(1, true)
    send(2, false)
    send(3, true)
    send(2, false)
    expect(render.mock.results.map((r) => r.value)).toEqual(['true', 'false', 'true'])
    expect(holder.dataset.paused).toBe('true')
    const escape = () =>
      Object.assign(new Event('keydown', { cancelable: true }), { key: 'Escape' })
    const handled = escape()
    handled.preventDefault()
    page.dispatchEvent(handled)
    page.dispatchEvent(escape())
    expect(postMessage.mock.calls.map(([value]) => JSON.parse(value))).toEqual([
      { type: 'ready' },
      { type: 'exit' },
    ])
  } finally {
    vi.doUnmock('./index')
    vi.unstubAllGlobals()
  }
})

it('only animates unpaused wires while the system allows motion', () => {
  const css = readFileSync(new URL('./monitorCanvas.css', import.meta.url), 'utf8')
  expect(css.replace(/\s+/g, ' ')).toContain(
    '@media (prefers-reduced-motion: no-preference) { ' +
      "#orbit[data-paused='false'] .react-flow__edge .react-flow__edge-path { animation: enter-wire",
  )
})
