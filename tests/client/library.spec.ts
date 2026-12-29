import { createHash } from 'node:crypto'
import { describe, expect, it } from 'vitest'
import { addFromSource } from '../../src/client/app/addStep.ts'
import type { LocaleKey } from '../../src/client/i18n.ts'
import { en, zh } from '../../src/client/i18n.ts'
import { boundsOf, cardRect } from '../../src/client/model/canvasGeometry.ts'
import { initialState, reduce } from '../../src/client/model/editor.ts'
import { NODE_W } from '../../src/client/model/layout.ts'
import {
  decodeStepSource,
  encodeStepSource,
  INPUT_KIND_OPTIONS,
  legacyTasksStarterGraph,
  PRESETS,
  presetCallDetails,
  presetCliCommands,
  presetData,
  STARTERS,
  type StepSource,
  starterGraph,
  TASK_PRESETS,
} from '../../src/client/model/library.ts'
import { SHOW_TYPES, showLayout } from '../../src/client/model/showLayout.ts'
import { stepDetails, taskRequest } from '../../src/client/model/taskRequest.ts'
import { buildRoutes } from '../../src/client/ui/canvas/flow/buildRoutes.ts'
import { descOf } from '../../src/client/ui/show/showText.ts'
import { buildPortablePlan } from '../../src/shared/compile/render.ts'
import { buildFullText, buildTaskTexts } from '../../src/shared/compile.ts'
import { analyzeGraph } from '../../src/shared/graph.ts'
import {
  isInput,
  isResource,
  isStep,
  makeEdgeId,
  outputSpecs,
  readDocument,
  writeDocument,
} from '../../src/shared/model.ts'
import { checkLabel, checkName, checkText } from '../../src/shared/naming.ts'
import { resourceGraph } from '../../src/shared/resources.ts'
import { INPUT_KINDS, NODE_TYPE, type WorkflowDocument } from '../../src/shared/types.ts'
import { validateDocument } from '../../src/shared/validate.ts'
import { need } from '../support/need.ts'

const t = (key: LocaleKey): string => zh[key]

describe('拖放载荷', () => {
  it('编码后能原样解回来，非法或原型污染载荷返回 null', () => {
    for (const source of [
      { kind: 'blank' },
      { kind: 'resource' },
      { kind: 'input' },
      { kind: 'preset', id: 'scan' },
      { kind: 'template', name: 'my-check' },
    ] as const) {
      expect(decodeStepSource(encodeStepSource(source))).toEqual(source)
    }
    for (const raw of [
      null,
      undefined,
      '',
      'hello',
      '42',
      '[]',
      '{"kind":"preset"}',
      '{"kind":"preset","id":""}',
      '{"kind":"template","name":7}',
      '{"kind":"other"}',
      '{"__proto__":{"kind":"blank"}}',
    ]) {
      expect(decodeStepSource(raw)).toBeNull()
    }
  })
})

describe('内置步骤与词典', () => {
  it('id、双语显示名与输出规则都合法，输入类型齐全', () => {
    expect(INPUT_KIND_OPTIONS.map((option) => option.kind)).toEqual([...INPUT_KINDS])
    for (const preset of PRESETS) {
      expect(checkName(preset.id)).toBeNull()
      expect(checkLabel(t(preset.labelKey))).toBeNull()
      expect(checkLabel(en[preset.labelKey])).toBeNull()
      const data = presetData(preset, t)
      expect(data.prompt).not.toBe('')
      if (typeof preset.output !== 'string') {
        expect(data.output).toBe(preset.output)
      } else {
        const specs = outputSpecs(data.output)
        expect(specs).toHaveLength(1)
        expect(specs[0]?.path).toBe(preset.output)
        expect(checkText(specs[0]?.rule ?? '', 'rule')).toBeNull()
        if (preset.ruleKey !== undefined) expect(en[preset.ruleKey]).not.toBe('')
      }
    }
  })

  it('中英文词典键完全一致', () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(zh).sort())
  })

  it('只有四个任务预设有直接 CLI 指令，调研的派发记录命令仅用于辅助说明', () => {
    const direct = PRESETS.map((preset) => [preset.id, presetCliCommands(preset)] as const)
    expect(direct.filter(([, commands]) => commands.length)).toEqual([
      ['tasks-create-task', ['specrune task create']],
      ['tasks-context', ['specrune task add-context']],
      ['tasks-activate', ['specrune task start']],
      [
        'tasks-archive',
        ['specrune task finish', 'specrune session record', 'specrune task archive'],
      ],
    ])
    expect(presetCliCommands(null)).toEqual([])
    expect(presetCliCommands(undefined)).toEqual([])
  })

  it('调研和收尾可同时说明职责与命令，普通步骤和未识别的步骤没有调用说明', () => {
    const calls = (id: string) =>
      presetCallDetails(
        PRESETS.find((p) => p.id === id),
        t,
      )
    expect(calls('tasks-research')).toMatchObject([{ kind: 'agent', name: 'specrune_research' }])
    expect(calls('tasks-archive')).toMatchObject([{ kind: 'skill', name: 'specrune-finish-work' }])
    for (const preset of PRESETS.filter((p) => !p.task)) {
      expect(calls(preset.id)).toEqual([])
    }
    expect(presetCallDetails(null, t)).toEqual([])
    expect(presetCallDetails(undefined, t)).toEqual([])
  })

  it('只读图用核实过的角色匹配预设，包括汇总外观的归档步骤。标识不进入工作流', () => {
    for (const preset of TASK_PRESETS) {
      const data = { prompt: '项目流程', taskPreset: need(preset.task).appearance }
      const node = { id: '9.8', type: NODE_TYPE, position: { x: 0, y: 0 }, data } as const
      const details = stepDetails(data, node.id, true)
      expect(details.preset).toBe(preset)
      expect(details.text).toBeNull()
      expect(details.request).toBeNull()
      const saved = writeDocument({ nodes: [node], edges: [], viewport: { x: 0, y: 0, zoom: 1 } })
      expect(saved).not.toContain('taskPreset')
    }
    const unknown = { prompt: '项目流程', taskPreset: 'custom' }
    expect(stepDetails(unknown, '3.4', true).text).toBe(unknown.prompt)
  })

  it('拖入任务步骤与复用其副本均只添加步骤，基础预设和自定义模板照常展开文件', async () => {
    let state = reduce(initialState, {
      type: 'loaded',
      name: 'g',
      baseHash: 'h0',
      problems: [],
      doc: { nodes: [], edges: [], viewport: { x: 0, y: 0, zoom: 1 } },
    })
    const add = async (source: StepSource, from?: string) =>
      addFromSource(
        {
          t,
          doc: state.doc,
          edit: (edit) => {
            state = reduce(state, edit)
          },
          loadTemplate: async (name) =>
            name === 'custom'
              ? { prompt: 'custom', output: 'custom.md' }
              : presetData(need(PRESETS.find((preset) => preset.id === name)), t),
        },
        need(decodeStepSource(encodeStepSource(source))),
        { x: 0, y: 0 },
        from,
      )
    const tasks = PRESETS.filter(({ id }) => id.startsWith('tasks-'))
    expect(tasks).toHaveLength(14)
    for (const preset of tasks) {
      await add({ kind: 'preset', id: preset.id })
      await add({ kind: 'template', name: preset.id }, preset.id)
      const { output, ...expected } = presetData(preset, t)
      expect(output).toBeUndefined()
      expect(expected.icon).not.toBe('blank')
      expect(
        need(state.doc)
          .nodes.slice(-2)
          .map((node) => node.data),
      ).toEqual([expected, expected])
    }
    expect(need(state.doc).nodes.filter(isResource)).toEqual([])
    expect(need(state.doc).edges).toHaveLength(tasks.length)
    for (const id of ['scan', 'implement', 'review', 'fix', 'report'])
      await add({ kind: 'preset', id })
    await add({ kind: 'template', name: 'custom' })
    expect(
      need(state.doc)
        .nodes.filter(isResource)
        .map((node) => node.data.items[0].value),
    ).toEqual(['scan-notes.md', 'changes.md', 'review.md', 'fix-notes.md', 'custom.md'])
  })
})

describe('示例流程', () => {
  it('连线、资源交接与提问齐全，且整张图零警告通过校验', () => {
    const { nodes, edges, settings } = starterGraph(t)
    const ids = new Set(nodes.map((node) => node.id))
    for (const edge of edges) {
      expect(ids.has(edge.source)).toBe(true)
      expect(ids.has(edge.target)).toBe(true)
    }
    expect(settings).toEqual({ runState: true })
    expect(nodes.filter(isInput).length).toBeGreaterThanOrEqual(2)
    expect(nodes.filter(isResource).length).toBeGreaterThanOrEqual(4)
    expect(edges.some((edge) => edge.update === true)).toBe(true)
    expect(edges.some((edge) => edge.handoff !== undefined)).toBe(true)

    const document: WorkflowDocument = {
      nodes,
      edges: edges.map((edge) => ({
        id: makeEdgeId(edge.source, edge.target, edge.when),
        source: edge.source,
        target: edge.target,
        sourceHandle: null,
        targetHandle: null,
        data: {
          ...(edge.when === undefined ? {} : { when: edge.when }),
          ...(edge.handoff === undefined ? {} : { handoff: edge.handoff }),
          ...(edge.update === true ? { update: true as const } : {}),
        },
      })),
      viewport: { x: 0, y: 0, zoom: 1 },
      settings,
    }
    const report = validateDocument(document, { workflowName: 'starter', maxNodes: 200 })
    expect(report.save).toEqual([])
    expect(report.warning).toEqual([])
    expect(report.compile).toEqual([])
  })
})

describe.each([
  ['中文', zh],
  ['英文', en],
] as const)('任务流示例（%s）', (_, dictionary) => {
  const translate = (key: LocaleKey) => dictionary[key]
  const starter = need(STARTERS.find((item) => item.id === 'tasks')).build(translate)
  const inserted = reduce(
    {
      ...initialState,
      phase: 'ready',
      doc: { nodes: [], edges: [], viewport: { x: 0, y: 0, zoom: 1 } },
    },
    { type: 'addGraph', ...starter },
  )
  const saved = readDocument(writeDocument(need(inserted.doc)))
  const document = need(saved.document)
  const analysis = analyzeGraph(document)
  const prompts = new Map(document.nodes.filter(isStep).map((step) => [step.id, step.data.prompt]))

  it('保存重开示例后按底稿识别调用，需求中提及其他技能和命令不改变分类', () => {
    const marked = document.nodes.filter(isStep).filter(({ id, data }) => {
      const request = need(taskRequest(data, id))
      const prompt = request.withText(
        'specrune task start <task>、specrune-review、specrune_research',
      )
      const { preset } = stepDetails({ ...data, prompt }, id)
      const calls = presetCallDetails(preset, translate)
      expect(calls).toEqual(presetCallDetails(request.preset, translate))
      for (const { name, purpose } of calls) {
        expect(purpose.trim()).not.toBe('')
        expect(data.prompt).not.toContain(name)
        expect(data.prompt).not.toContain(purpose)
      }
      return presetCliCommands(preset).length
    })
    expect(marked.map(({ id }) => id)).toEqual(['1.0', '1.3', '1.4', '3.4'])
  })

  it('任务流示例只编辑需求，基础预设、相同编号、同名步骤和已改写的正文不受影响', () => {
    for (const { id, data } of document.nodes.filter(isStep)) {
      const empty = need(taskRequest(data, id))
      expect(empty.text).toBe('')
      expect(empty.preset.task?.number).toBe(id)
      const prompt = empty.withText('补充说明')
      const edited = need(taskRequest({ ...data, prompt }, id))
      expect(edited.text).toBe('补充说明')
      expect(edited.withText('')).toBe(data.prompt)
      expect(taskRequest({ ...data, prompt: `${data.prompt}\n用户改过` }, id)).toBeNull()
    }
    for (const { id, data } of starterGraph(translate).nodes.filter(isStep)) {
      expect(taskRequest(data, id)).toBeNull()
      expect(taskRequest(data, '2.1')).toBeNull()
      expect(
        taskRequest({ ...data, label: `2.1 ${translate('preset.implement.label')}` }, id),
      ).toBeNull()
    }
  })

  it('独立预设改名、保存和修改需求后只执行一份底稿，清空后恢复原文', () => {
    for (const preset of TASK_PRESETS) {
      const original = presetData(preset, translate).prompt
      const id = 'my-step'
      const empty = need(taskRequest({ prompt: original }, id))
      expect(empty.text).toBe('')
      const data = { label: '我的步骤', prompt: empty.withText('第一版') }
      const doc = {
        nodes: [{ id, type: NODE_TYPE, data, position: { x: 80, y: 80 } }],
        edges: [],
        viewport: { x: 0, y: 0, zoom: 1 },
      } satisfies WorkflowDocument
      const saved = need(readDocument(writeDocument(doc)).document)
      expect(writeDocument(saved)).not.toMatch(/specrune (task|session|dispatch) /)
      const step = need(saved.nodes.find(isStep))
      const first = need(taskRequest(step.data, id))
      expect(first.preset).toBe(preset)
      expect(first.text).toBe('第一版')
      const request = '保留换行\n\n## 用户需求\n\n🧪 复核'
      step.data.prompt = first.withText(request)
      const next = need(taskRequest(step.data, id))
      expect(next.text).toBe(request)
      expect(descOf(step)).toBe('保留换行 ## 用户需求 🧪 复核')
      const facts = { name: 'demo', document: saved, payloadPaths: new Map() }
      const analysis = analyzeGraph(saved)
      for (const text of [
        need(buildTaskTexts(facts, analysis).get(id)),
        buildFullText(facts, analysis),
        buildPortablePlan(facts, analysis).plan,
      ]) {
        expect(text.split(original)).toHaveLength(2)
        expect(text.split(request)).toHaveLength(2)
        expect(text).not.toContain('第一版')
        expect(text).not.toMatch(/specrune (task|session|dispatch) /)
      }
      step.data.prompt = next.withText('')
      expect(step.data.prompt).toBe(original)
      const reopened = need(need(readDocument(writeDocument(saved)).document).nodes.find(isStep))
      expect(taskRequest(reopened.data, id)?.preset).toBe(preset)
      expect(descOf(step)).toBe('')
      expect(buildFullText(facts, analysis)).toContain(original)
      for (const prompt of [original.slice(1), `${original}\n\n## 旧备注\n\n改写`, '']) {
        expect(taskRequest({ ...data, prompt }, preset.id)).toBeNull()
      }
    }
  })

  it('展示与执行都从 1.0 开始，14 步全部可达，修好后回到独立审查', () => {
    const layout = showLayout(
      document,
      analysis,
      { types: SHOW_TYPES, desc: true, split: true },
      () => 100,
    )
    expect(layout.entries.map((entry) => entry.step)).toEqual(['1.0'])
    expect(analysis.batches[0]?.nodes).toEqual(['1.0'])
    const reached = new Set(['1.0'])
    for (const id of reached) {
      for (const next of analysis.successors.get(id) ?? []) reached.add(next)
    }
    expect(reached.size).toBe(14)
    expect(reached).toEqual(new Set(analysis.nodeIds))
    expect(analysis.cycles).toMatchObject([{ entry: '2.2', nodes: ['2.2', '2.3'] }])
    expect(analysis.successors.get('2.4')).toEqual([])
    expect(analysis.successors.get('3.1')).toEqual(['3.2'])
    expect(analysis.successors.get('3.2')).toEqual(['3.3'])
    expect(analysis.successors.get('3.3')).toEqual(['3.4'])
    expect(starter.edges.filter((edge) => edge.when)).toEqual([
      { source: '2.2', target: '2.3', when: 'fail' },
      { source: '2.2', target: '3.1', when: 'pass' },
      { source: '2.3', target: '2.2', when: 'pass' },
      { source: '2.3', target: '2.4', when: 'fail' },
    ])
  })

  it('四份 Markdown 正文有展示区，保留相对路径，可复用关联任务的原文', () => {
    const resources = [...resourceGraph(document).values()]
    expect(resources.map(({ resource }) => resource.data.items[0]?.value)).toEqual(
      ['prd', 'design', 'implement', 'review'].map((file) => `tasks/<task>/${file}.md`),
    )
    for (const { resource, writers } of resources) {
      expect(resource.data.view).toEqual({ item: 0, width: 320, height: 200, look: 'card' })
      expect(writers.length).toBeGreaterThan(0)
      expect(writers.every((writer) => writer.update)).toBe(true)
    }
  })

  it('卡片不重叠，首尾步骤和全部产物都在紧凑的画布范围内', () => {
    const sizes = new Map()
    const bounds = need(boundsOf(document.nodes, sizes))
    expect(bounds.w).toBeLessThanOrEqual(1160)
    expect(bounds.h).toBeLessThanOrEqual(1030)
    const boxes = document.nodes.map((node) => cardRect(node, sizes))
    for (const [index, a] of boxes.entries()) {
      expect(a.x).toBeGreaterThan(0)
      expect(a.y).toBeGreaterThan(0)
      for (const b of boxes.slice(index + 1)) {
        expect(a.x + a.w <= b.x || b.x + b.w <= a.x || a.y + a.h <= b.y || b.y + b.h <= a.y).toBe(
          true,
        )
      }
    }
  })

  it.each([74, 96, 104])('步骤高 %i 时，四条判定线分开并留在步骤之间', (height) => {
    const sizes = new Map(analysis.nodeIds.map((id) => [id, { width: NODE_W, height }]))
    const { lanes } = buildRoutes({
      doc: document,
      dragging: {},
      sized: sizes.size,
      sizes,
      routeBase: { current: null },
    })
    const branches = document.edges.filter((edge) => edge.data?.when)
    const ys = branches.map((edge) => need(lanes.get(edge.id)))
    expect(new Set(ys).size).toBe(4)
    const box = need(boundsOf(document.nodes.filter(isStep), sizes))
    expect(Math.max(...ys)).toBeLessThan(box.y + box.h)
    expect(Math.min(...ys)).toBeGreaterThan(box.y)
  })

  it('保存重读后无校验问题，计划按判定分流并保留人工决定', () => {
    const report = validateDocument(
      document,
      { workflowName: 'tasks', maxNodes: 200 },
      saved.problems,
    )
    expect(report).toMatchObject({ save: [], compile: [], warning: [], hint: [] })
    const { plan, problems } = buildPortablePlan(
      { name: 'tasks', document, payloadPaths: new Map() },
      analysis,
    )
    expect(problems).toEqual([])
    expect(plan).not.toContain('每次执行整份重写')
    for (const prompt of prompts.values()) expect(plan).toContain(need(prompt))
    for (const id of ['2.2', '2.3']) {
      expect(prompts.get(id)).toContain('VERDICT: pass')
      expect(prompts.get(id)).toContain('VERDICT: fail')
    }
    expect(prompts.get('1.0')).toMatch(/不另建|do not create another/i)
    expect(prompts.get('1.1')).toMatch(/不覆盖|do not overwrite/i)
    expect(prompts.get('2.3')).toMatch(/3 轮|3 rounds/i)
    expect(prompts.get('2.4')).toMatch(/仅在用户明确要求|only if the user explicitly requests/i)
    expect(prompts.get('3.1')).toMatch(/按需|if needed/i)
    expect(prompts.get('3.3')).toMatch(/仅在用户明确要求|only if the user explicitly requests/i)
    expect(prompts.get('3.4')).toMatch(/不.*归档|do not .*archive/i)
  })

  it('按旧版原样重建，保留中英文文案、位置和全部连线供精确匹配', () => {
    // 修改前直接对任务流示例的完整 JSON 取摘要，避免在测试里再抄一套图定义。
    const digest = createHash('sha256').update(JSON.stringify(legacyTasksStarterGraph(translate)))
    expect(digest.digest('hex')).toBe(
      dictionary === zh
        ? '09453d3b3b96e00f0a428466c4fbb850ed7f5538d4b0ac119dbf55ff28b45daf'
        : '0c0c2aa99974de683926ed818660c30b1b0d3f22208633bfeecb4f89757ad1e1',
    )
  })
})
