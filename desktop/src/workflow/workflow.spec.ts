import { strToU8, zipSync } from 'fflate'
import { describe, expect, it } from 'vitest'
import { DSH_ONLY_TERMS } from '../../../src/shared/dialect.ts'
import { makeEdgeId, readDocument, writeDocument } from '../../../src/shared/model.ts'
import { PACK_FORMAT, PACK_KIND } from '../../../src/shared/pack.ts'
import { switchedOnCount } from '../../../src/shared/trigger.ts'
import {
  buildWorkflow,
  parsePackage,
  parseWorkflow,
  projectTask,
  serializeWorkflow,
  workflowPrompt,
} from './index'

const step = (id: string) => ({ id, title: id.toUpperCase(), description: `Do ${id}.` })
const work = buildWorkflow('任务 检查', [step('design'), step('check')])
const json = serializeWorkflow(work)
const { document } = work
const version = (n: number, graph = document) =>
  strToU8(JSON.stringify({ n, format: 1, document: graph }))
const manifest = strToU8(
  JSON.stringify({
    kind: PACK_KIND,
    format: PACK_FORMAT,
    workflow: { name: '检查' },
    current: 1,
    versions: [{ n: 1 }, { n: 2 }],
  }),
)
const bundle = {
  'manifest.json': manifest,
  'versions/1.json': version(1),
  'versions/2.json': version(2, buildWorkflow('新版本', [step('new')]).document),
  'assets/manifest.json': strToU8('irrelevant'),
  'assets/triggers/command.js': strToU8('this-must-not-run'),
}

describe('desktop templates', () => {
  it('round trips native Workflow Lite JSON in graph order', () => {
    expect(work.name).toBe('任务-检查')
    expect(work.steps.map(({ id }) => id)).toEqual(['design', 'check'])
    const parsed = readDocument(json).document
    expect(parsed && writeDocument(parsed)).toBe(json)
    expect(parseWorkflow(json, work.name)).toEqual(work)
  })

  it('retains conditionals and loops and compiles a portable inline plan', () => {
    const edge = (source: string, target: string, when?: string) => ({
      id: makeEdgeId(source, target, when),
      source,
      target,
      data: when ? { when } : undefined,
    })
    const flow = parseWorkflow(
      JSON.stringify({
        nodes: ['wrap', 'revise', 'review', 'draft'].map((id) => ({
          id,
          data: { prompt: `Prompt for ${id}.` },
        })),
        edges: [
          edge('draft', 'review'),
          edge('review', 'revise', 'fail'),
          edge('review', 'wrap', 'pass'),
          edge('revise', 'review'),
        ],
        settings: { mode: 'team', runState: true },
      }),
    )
    const plan = workflowPrompt(flow)
    expect(plan).toContain('循环')
    expect(plan).toContain('VERDICT:')
    expect(plan).toContain('Prompt for revise.')
    expect(plan).not.toContain('{skill}')
    expect(plan).not.toContain('state.yaml')
    for (const term of DSH_ONLY_TERMS) expect(plan).not.toContain(term)
    expect(parseWorkflow(serializeWorkflow(flow)).document.edges).toEqual(flow.document.edges)
  })

  it('does not dispatch hidden triggers or retain the source identity', () => {
    const flow = parseWorkflow(
      JSON.stringify({
        ...document,
        workflowId: '123e4567-e89b-42d3-a456-426614174000',
        nodes: [
          ...document.nodes,
          {
            id: 'watch',
            type: 'wfTrigger',
            data: {
              enabled: true,
              source: { kind: 'listen', command: 'never_execute_this' },
            },
          },
        ],
      }),
    )
    expect(switchedOnCount(flow.document)).toBe(0)
    expect(flow.document.workflowId).toBeUndefined()
    expect(workflowPrompt(flow)).not.toContain('never_execute_this')
  })

  it('requires answers before dispatch and protects unsupported resource paths', () => {
    const withExtra = (node: unknown) =>
      parseWorkflow(JSON.stringify({ ...document, nodes: [...document.nodes, node] }))
    const question = withExtra({
      id: 'target',
      type: 'wfInput',
      data: { question: '目的地？', required: true },
    })
    expect(() => workflowPrompt(question)).toThrow('还没有回答')
    expect(workflowPrompt(question, { target: '昆明' })).toContain('昆明')
    const local = withExtra({
      id: 'private',
      type: 'wfResource',
      data: { items: [{ kind: 'file', value: '{workflow}/report.md' }] },
    })
    expect(() => workflowPrompt(local)).toThrow('专用目录')
  })

  it('rejects structural errors and empty prompts before execution', () => {
    expect(() => buildWorkflow('bad', [step('A'), step('a')])).toThrow('大小写')
    expect(() => parseWorkflow('{}')).toThrow('nodes')
    expect(() => parseWorkflow(json.replace('Do design.', ''))).toThrow('提示词')
    expect(() => parseWorkflow(json.replace('"target": "check"', '"target": "nowhere"'))).toThrow()
    expect(() => parseWorkflow(json.replace('wfNode', 'unrecognized'))).toThrow('未知')
  })

  it('reads the selected version of a flat or wrapped bundle without unzipping assets', async () => {
    for (const prefix of ['', '检查/']) {
      const zip = zipSync(
        Object.fromEntries(Object.entries(bundle).map(([key, value]) => [prefix + key, value])),
      )
      const flow = await parsePackage(zip)
      expect(flow.name).toBe('检查')
      expect(flow.steps).toEqual(work.steps)
      expect(workflowPrompt(flow)).not.toContain('this-must-not-run')
    }
  })

  it('rejects unsafe package paths and missing versions', async () => {
    await expect(parsePackage(zipSync({ 'manifest.json': manifest }))).rejects.toThrow(
      'versions/1.json',
    )
    await expect(
      parsePackage(zipSync({ ...bundle, '../bad.txt': strToU8('ignore') })),
    ).rejects.toThrow('路径')
  })
})

const task = {
  id: '01-01-check',
  title: '检查',
  status: 'in_progress',
  archived: false,
  raw: {},
  files: [],
  prd: '',
}

describe('SpecRune task projections', () => {
  it('shows the phase representative without inventing history', () => {
    expect(projectTask(task)).toMatchObject([{ id: '2.1', done: false }])
    expect(projectTask({ ...task, status: 'custom' })).toMatchObject([{ id: '1.1', done: false }])
    expect(projectTask({ ...task, status: 'completed' })).toMatchObject([
      { id: '3.4', done: false },
    ])
    expect(projectTask({ ...task, stale: true })).toEqual([])
  })

  it('uses plugin artifact thresholds and independent evidence of command invocation', () => {
    const fileSizes = { 'prd.md': 800, 'design.md': 801, 'review.md': 0, 'check.jsonl': 1 }
    expect(projectTask({ ...task, fileSizes })).toMatchObject([
      { id: '1.1', done: true },
      { id: '1.3', done: true },
      { id: '2.1', done: false },
    ])
    expect(projectTask({ ...task, prd: 'a'.repeat(800), files: ['review.md'] })).toMatchObject([
      { id: '2.1' },
    ])
    const evidence = [
      '1.0',
      'echo "specrune context --mode phase --step 1.2"',
      'cat <<EOF\nspecrune context --mode phase --step 2.4\nEOF',
      'cd work && specrune context --mode phase --step 2.1',
      '2.2',
      '2.1',
    ]
    expect(projectTask(task, evidence)).toMatchObject([
      { id: '1.0', done: true },
      { id: '2.1', done: false },
      { id: '2.2', done: false },
    ])
  })

  it('respects project workflow definitions and preserves observed progress through archival', () => {
    const workflow = '#### 2.7 定制步骤 [required]\n#### 2.1 处理\n'
    expect(
      projectTask({ ...task, workflow, archived: true, status: 'completed' }, [
        '1.0',
        '2.1',
        '2.7',
      ]),
    ).toMatchObject([
      { id: '2.7', title: '定制步骤', done: true },
      { id: '2.1', done: true },
    ])
  })
})
