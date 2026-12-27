import { zipSync, strToU8 } from 'fflate'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, expect, it, vi } from 'vitest'
import { makeEdgeId } from '../../../../src/shared/model'
import { PACK_FORMAT, PACK_KIND } from '../../../../src/shared/pack'
import { move, starter, type Flow, type RelayHost } from '../../model'
import { serializeWorkflow } from '..'
import { Relay } from './Relay'
import {
  addFlow,
  blankFlow,
  checkPlan,
  exportGraph,
  initialLibrary,
  readFlow,
  removeCurrent,
  restoreLibrary,
  updateStage,
} from './relayPlans'
import type { TaskRow } from './model'

afterEach(() => vi.unstubAllGlobals())

const task: TaskRow = {
  id: 'cleanup',
  ref: '.specrune/tasks/cleanup',
  generation: 'old',
  title: '检查收尾',
  archived: false,
  active: false,
  status: 'in_progress',
  updated: 4,
}
function render(flow: Flow<RelayHost>, linked?: TaskRow) {
  const raw = JSON.stringify({ flows: [flow], current: flow.id })
  vi.stubGlobal('localStorage', { getItem: () => raw })
  return renderToStaticMarkup(
    <Relay
      root="/repo"
      linked={linked}
      tasks={[task, { ...task, id: 'private', title: '已归档任务', archived: true }]}
      busy={false}
      start={vi.fn()}
      choose={vi.fn()}
    />,
  )
}

it('shows independent execution and the three-stage handoff without approving automatically', () => {
  const flow = starter()
  const html = render(flow)
  expect(html).toContain('独立执行')
  expect(html).toContain('检查收尾')
  expect(html).not.toContain('已归档任务')
  expect(html).toContain('自动交接')
  expect(html).not.toMatch(/type="checkbox"[^>]*checked/)
  expect(html).toContain('下一步交给 Codex')
  expect(checkPlan(flow).map((s) => [s.host, s.role])).toEqual([
    ['dsh', 'research'],
    ['codex', 'implement'],
    ['dsh', 'check'],
  ])
})

it('retains the selected task by identity and prevents silent retargeting after replacement', () => {
  expect(render(starter(), task)).toMatch(/value="cleanup" selected/)
  expect(render(starter(), { ...task, generation: 'other' })).toContain('任务已变更')
})

it('keeps OpenCode and Pi assignments through preview and saved draft restoration', () => {
  const initial = starter()
  const first = updateStage(initial, initial.nodes[0].id, { host: 'opencode' })
  const edited = updateStage(first, initial.nodes[1].id, { host: 'pi' })
  const raw = JSON.stringify({ current: edited.id, flows: [edited] })
  const [restored] = restoreLibrary(raw).flows
  expect(checkPlan(restored).map((s) => s.host)).toEqual(['opencode', 'pi', 'dsh'])
  const html = render(restored)
  expect(html).toContain('下一步交给 Pi')
  expect(html).toContain('需求交付 · OpenCode / Pi / DSH')
  expect(html).toMatch(/aria-pressed="true"><span class="agent opencode"/)
  expect(html).toContain('agent pi')
  expect(html).toContain('agent codex')
  expect(() => restoreLibrary(raw.replace('opencode', 'unsupported'))).toThrow('读取')
})

it('round trips unfinished drafts and their selected ID, keeping a usable library after removal', () => {
  const first = initialLibrary()
  const draft = blankFlow()
  const library = addFlow(addFlow(first, draft), blankFlow())
  const restored = restoreLibrary(JSON.stringify(library))
  expect(restored).toEqual(library)
  expect(restored.flows[2].name).toBe('新方案 2')
  expect(removeCurrent(restored)).toEqual({
    flows: [...first.flows, draft],
    current: first.current,
  })
  expect(removeCurrent(first).flows).toHaveLength(1)
  expect(() => restoreLibrary('{"flows":[{"nodes":[]}]}')).toThrow('读取')
  expect(() => checkPlan(draft)).toThrow('第 1 步')
})

it('submits client and role assignments in the edited step order and caps a relay at 32 turns', () => {
  const initial = starter()
  const first = initial.nodes[0].id
  const edited = updateStage(initial, first, { host: 'codex', role: 'check', prompt: '复核交接' })
  const steps = checkPlan({ ...edited, nodes: move(edited.nodes, first, 2) })
  expect(steps[2]).toMatchObject({ host: 'codex', role: 'check', prompt: '复核交接' })
  expect(steps[0].title).toBe('实现功能')
  expect(initial.nodes[0].host).toBe('dsh')
  expect(() => checkPlan({ ...edited, nodes: Array(33).fill(edited.nodes[0]) })).toThrow('32')
  expect(() => checkPlan({ ...edited, name: '字'.repeat(342) })).toThrow('字节')
})

it('opens imported graphs as a single turn and retains conditional branches on JSON export', async () => {
  const edge = (source: string, target: string, when?: string) => ({
    id: makeEdgeId(source, target, when),
    source,
    target,
    data: when ? { when } : undefined,
  })
  const data = JSON.stringify({
    nodes: ['draft', 'review', 'revise', 'wrap'].map((id) => ({
      id,
      data: { prompt: 'Do ' + id },
    })),
    edges: [
      edge('draft', 'review'),
      edge('review', 'revise', 'fail'),
      edge('review', 'wrap', 'pass'),
      edge('revise', 'review'),
    ],
  })
  const flow = await readFlow(new File([data], '迭代.json'))
  const reassigned = updateStage(flow, flow.nodes[2].id, {
    host: 'dsh',
    role: 'research',
    prompt: 'ignored',
  })
  expect(reassigned.nodes.every((node) => node.host === 'dsh' && node.role === 'research')).toBe(
    true,
  )
  expect(reassigned.nodes[2].prompt).toBe(flow.nodes[2].prompt)
  const stages = checkPlan(reassigned)
  expect(stages).toHaveLength(1)
  for (const host of ['opencode', 'pi'] as const) {
    const imported = checkPlan(updateStage(flow, flow.nodes[1].id, { host }))
    expect(imported).toEqual([{ ...stages[0], role: flow.nodes[0].role, host }])
  }
  expect(stages[0].prompt).toContain('VERDICT:')
  expect(stages[0].prompt).toContain('循环')
  expect(serializeWorkflow(exportGraph(reassigned))).toBe(flow.source)
  const html = render(reassigned)
  expect(html).toContain('整张图的执行客户端')
  expect(html).not.toContain('自动交接')
  expect(html).not.toContain('添加步骤')
})

it('imports only the current packaged version and checks file sizes before reading', async () => {
  const document = exportGraph(starter()).document
  const zip = zipSync({
    'manifest.json': strToU8(
      JSON.stringify({
        kind: PACK_KIND,
        format: PACK_FORMAT,
        workflow: { name: '打包演示' },
        current: 1,
        versions: [{ n: 1 }],
      }),
    ),
    'versions/1.json': strToU8(JSON.stringify({ n: 1, format: 1, document })),
    'assets/triggers/command.js': strToU8('do not install'),
  })
  const flow = await readFlow(new File([new Uint8Array(zip)], '演示.wflite.zip'))
  expect(flow.name).toBe('打包演示')
  expect(flow.nodes).toHaveLength(3)
  expect(checkPlan(flow)[0].prompt).not.toContain('do not install')
  await expect(readFlow({ name: 'too-large.json', size: 9 * 1024 * 1024 } as File)).rejects.toThrow(
    '8 MB',
  )
})
