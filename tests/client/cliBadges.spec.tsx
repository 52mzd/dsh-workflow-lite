import { ReactFlowProvider } from '@xyflow/react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { en, type T, zh } from '../../src/client/i18n.ts'
import { presetData, TASK_PRESETS, tasksStarterGraph } from '../../src/client/model/library.ts'
import { taskRequest } from '../../src/client/model/taskRequest.ts'
import { StepCard } from '../../src/client/ui/canvas/cards/StepCard.tsx'
import { buildNodes, type NodeCache } from '../../src/client/ui/canvas/flow/buildNodes.ts'
import { buildRoutes } from '../../src/client/ui/canvas/flow/buildRoutes.ts'
import { buildTexts } from '../../src/client/ui/canvas/flow/buildTexts.ts'
import { Library } from '../../src/client/ui/editor/Library.tsx'
import { ShowStep } from '../../src/client/ui/show/ShowStep.tsx'
import { isStep } from '../../src/shared/model.ts'
import { NODE_TYPE, type StepNode, type WorkflowDocument } from '../../src/shared/types.ts'
import { need } from '../support/need.ts'

const badge = 'data-testid="wl-step-cli"'
const direct = new Map([
  ['1.0', 'specrune task create'],
  ['1.3', 'specrune task add-context'],
  ['1.4', 'specrune task start'],
  ['3.4', 'specrune task finish\nspecrune session record\nspecrune task archive'],
])

function cards(t: T, node: StepNode, readOnly = false, cache: NodeCache = { map: new Map() }) {
  const { id } = node
  const doc: WorkflowDocument = { nodes: [node], edges: [], viewport: { x: 0, y: 0, zoom: 1 } }
  const sizes = new Map()
  const state = { status: 'running', round: 2, edited: false } as const
  const [flow] = buildNodes({
    t,
    doc,
    readOnly,
    sizes,
    cache: { current: cache },
    routes: buildRoutes({ doc, sizes, dragging: {}, sized: 0, routeBase: { current: null } }),
    selection: null,
    tones: new Map(),
    dragging: {},
    texts: buildTexts(t),
    onAdd: () => {},
    onFocusFile: () => {},
    onView: () => {},
    focused: undefined,
    focusFile: null,
    run: { nodes: { [id]: state }, files: {}, taken: new Set() },
    onRunStatus: undefined,
    memorySteps: new Set(),
    memoryToggle: true,
    onMemory: () => {},
    memories: null,
    workflow: null,
    agents: null,
    files: new Map(),
  })
  if (flow?.type !== 'wfNode') throw new Error(id)
  const edit = renderToStaticMarkup(
    <ReactFlowProvider>
      <StepCard
        id={id}
        data={flow.data}
        type="wfNode"
        dragging={false}
        selected={false}
        draggable
        selectable
        deletable
        isConnectable
        zIndex={0}
        positionAbsoluteX={0}
        positionAbsoluteY={0}
      />
    </ReactFlowProvider>,
  )
  const show = renderToStaticMarkup(
    <ShowStep
      t={t}
      node={node}
      readOnly={readOnly}
      state={state}
      step={{
        id,
        num: 14,
        column: 0,
        entry: true,
        x: 0,
        y: 0,
        w: 168,
        h: 58,
        marks: { pause: false, memory: false, files: 0, executor: false },
      }}
      desc
      lit={false}
      peek={false}
      outLit={false}
      tail={undefined}
      executor={null}
      from={undefined}
      onHover={() => {}}
      onStep={() => {}}
      onStatus={undefined}
    />,
  )
  expect(edit).toContain('wl-run-chip')
  expect(edit).toContain('wl-step-memory')
  expect(show).toContain('wl-show-step-num')
  expect(show).toContain('wl-show-status')
  return [edit, show]
}

function checkBadge(html: string, t: T, commands?: string) {
  if (!commands) {
    expect(html).not.toContain(badge)
    return
  }
  const tip = [t('step.cliLabel'), commands].join('\n')
  expect(html).toContain(`role="img" aria-label="${tip}"`)
  expect(html).toContain(`data-wl-tip="${tip}"`)
  expect(html).toContain(`${badge}>CLI</span>`)
}

describe.each([
  ['中文', zh],
  ['英文', en],
] as const)('步骤的 CLI 标记（%s）', (_, dictionary) => {
  const t: T = (key) => dictionary[key]

  it('步骤库和示例的两种画布只标四个直接命令，保留可拖动的名称和步骤状态', () => {
    const library = renderToStaticMarkup(
      <Library
        t={t}
        templates={[{ name: '1.0', description: 'specrune task create' }]}
        focus={{ kind: 'preset', id: 'tasks-activate' }}
        onFocus={() => {}}
        onNewStep={() => {}}
        onClose={() => {}}
      />,
    )
    const items = library.split('</button>')
    expect(items.filter((item) => item.includes(badge))).toHaveLength(direct.size)
    for (const preset of TASK_PRESETS) {
      const item = need(
        items.find((item) => item.includes(`data-testid="wl-lib-preset-${preset.id}"`)),
      )
      const { number } = need(preset.task)
      checkBadge(item, t, direct.get(number))
      expect(item).toContain('draggable="true"')
      expect(item).toContain(`>${number} ${t(preset.labelKey)}<`)
    }
    const nodes = tasksStarterGraph(t).nodes.filter(isStep)
    expect(nodes).toHaveLength(14)
    for (const node of nodes) {
      for (const html of cards(t, node)) checkBadge(html, t, direct.get(node.id))
    }
  })

  it('同一张卡在跟随或历史图中按宿主的角色判定，切换来源时不复用旧标记', () => {
    const cache: NodeCache = { map: new Map() }
    const data = { label: '1.2 调研', taskPreset: 'context', prompt: '项目步骤正文' }
    const node: StepNode = { id: '1.2', type: NODE_TYPE, position: { x: 0, y: 0 }, data }
    for (const readOnly of [false, true, false]) {
      for (const html of cards(t, node, readOnly, cache)) {
        checkBadge(html, t, readOnly ? 'specrune task add-context' : undefined)
        if (readOnly) expect(html).not.toContain(data.prompt)
        else expect(html).toContain(data.prompt)
      }
    }
  })

  it('改名和编辑需求保留归类，需求里的其他命令和同号自定义步骤不影响判断', () => {
    const preset = need(TASK_PRESETS.find((entry) => entry.id === 'tasks-activate'))
    const original = presetData(preset, t)
    const request = 'specrune task create'
    const data = {
      label: '自定名称'.repeat(12),
      prompt: need(taskRequest(original)).withText(request),
    }
    const node: StepNode = { id: '1.0', type: NODE_TYPE, position: { x: 0, y: 0 }, data }
    for (const html of cards(t, node)) {
      checkBadge(html, t, 'specrune task start')
      expect(html).toContain(data.label)
      expect(html).toContain(`>${request}<`)
      expect(html).not.toContain(original.prompt)
    }
    for (const html of cards(t, node, true)) checkBadge(html, t)
    const custom = { ...node, data: { label: '1.0 创建任务', prompt: request } }
    for (const html of [...cards(t, custom), ...cards(t, custom, true)]) checkBadge(html, t)
  })
})
