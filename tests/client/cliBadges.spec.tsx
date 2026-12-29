import { ReactFlowProvider } from '@xyflow/react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { en, type T, zh } from '../../src/client/i18n.ts'
import {
  presetCallDetails,
  presetData,
  TASK_PRESETS,
  tasksStarterGraph,
} from '../../src/client/model/library.ts'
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
const callBadge = 'data-testid="wl-step-call"'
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

function checkBadges(html: string, t: T, number?: string) {
  const commands = number && direct.get(number)
  if (commands) {
    const tip = [t('step.cliLabel'), commands].join('\n')
    expect(html).toContain(`role="img" aria-label="${tip}"`)
    expect(html).toContain(`data-wl-tip="${tip}"`)
    expect(html).toContain(`${badge}>CLI</span>`)
  } else expect(html).not.toContain(badge)

  const calls = presetCallDetails(
    TASK_PRESETS.find((p) => p.task?.number === number),
    t,
  )
  const primary = calls[0]
  if (!primary) {
    expect(html).not.toContain(callBadge)
    return
  }
  expect(html.split(callBadge)).toHaveLength(2)
  expect(html).toContain(`${callBadge}>${primary.shortName}</span>`)
  const tag = need(html.match(/<span [^>]*data-testid="wl-step-call"[^>]*>/u)?.[0])
  const tip = need(tag.match(/data-wl-tip="([^"]+)"/u)?.[1])
  expect(tag).toContain(`role="img" aria-label="${tip}"`)
  for (const call of calls) {
    expect(tip).toContain(t(call.kind === 'skill' ? 'step.callSkill' : 'step.callAgent'))
    expect(tip).toContain(call.name)
    expect(tip).toContain(call.purpose)
  }
  expect(tip).not.toContain('specrune dispatch')
}

describe.each([
  ['中文', zh],
  ['英文', en],
] as const)('步骤的调用标记（%s）', (_, dictionary) => {
  const t: T = (key) => dictionary[key]

  it('步骤库只展示名称和说明，保持全部预设可拖动', () => {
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
    expect(library).not.toContain(badge)
    expect(library).not.toContain(callBadge)
    for (const preset of TASK_PRESETS) {
      const item = need(
        items.find((item) => item.includes(`data-testid="wl-lib-preset-${preset.id}"`)),
      )
      const { number } = need(preset.task)
      expect(item).toContain(t(preset.descKey))
      expect(item).toContain('draggable="true"')
      expect(item).toContain(`>${number} ${t(preset.labelKey)}<`)
    }
  })

  it('两种画布保留四个 CLI，显示主要调用并在提示和读屏里列全', () => {
    const nodes = tasksStarterGraph(t).nodes.filter(isStep)
    expect(nodes).toHaveLength(14)
    for (const node of nodes) {
      for (const html of cards(t, node)) checkBadges(html, t, node.id)
    }
  })

  it('同一张卡在跟随或历史图中按宿主的角色判定，切换来源时不复用旧标记', () => {
    const cache: NodeCache = { map: new Map() }
    const data = { label: '1.2 调研', taskPreset: 'context', prompt: '项目步骤正文' }
    const node: StepNode = { id: '1.2', type: NODE_TYPE, position: { x: 0, y: 0 }, data }
    for (const readOnly of [false, true, false]) {
      for (const html of cards(t, node, readOnly, cache)) {
        checkBadges(html, t, readOnly ? '1.3' : undefined)
        if (readOnly) expect(html).not.toContain(data.prompt)
        else expect(html).toContain(data.prompt)
      }
    }
    const review = { ...node, data: { ...data, taskPreset: 'review' } }
    for (const readOnly of [false, true, false]) {
      for (const html of cards(t, review, readOnly, cache)) {
        checkBadges(html, t, readOnly ? '2.2' : undefined)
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
      checkBadges(html, t, '1.4')
      expect(html).toContain(data.label)
      expect(html).toContain(`>${request}<`)
      expect(html).not.toContain(original.prompt)
    }
    for (const html of cards(t, node, true)) checkBadges(html, t)
    for (const custom of [
      { ...node, data: { label: '1.0 创建任务', prompt: request } },
      { ...node, id: '1.2', data: { label: '1.2 调研', prompt: 'specrune_research' } },
    ]) {
      for (const html of [...cards(t, custom), ...cards(t, custom, true)]) checkBadges(html, t)
    }
  })

  it('收尾步骤改名后仍同时标出 CLI 和技能，需求文字不受调用说明影响', () => {
    const preset = need(TASK_PRESETS.find((entry) => entry.id === 'tasks-archive'))
    const request = 'specrune_research'
    const label = 'Record and archive '.repeat(8).trim()
    const prompt = need(taskRequest(presetData(preset, t))).withText(request)
    const node: StepNode = {
      id: 'custom',
      type: NODE_TYPE,
      position: { x: 0, y: 0 },
      data: { label, prompt, color: 'pink' },
    }
    for (const html of cards(t, node)) {
      checkBadges(html, t, '3.4')
      expect(html.indexOf(callBadge)).toBeLessThan(html.indexOf(badge))
      expect(html).toContain('data-color="pink"')
      expect(html).toContain(label)
      expect(html).toContain(`>${request}<`)
    }
  })
})
