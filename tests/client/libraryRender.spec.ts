/** 用实际组件做无窗口回归。独立列出默认任务流的顺序与文件，避免预设和预期一起漂移。 */
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import type { HostAccess } from '../../src/client/app/host.ts'
import type { Run } from '../../src/client/app/useRuns.ts'
import type { Workflow } from '../../src/client/app/useWorkflow.ts'
import { en, type LocaleKey, type T, zh } from '../../src/client/i18n.ts'
import { PRESETS, presetData } from '../../src/client/model/library.ts'
import { taskRequest } from '../../src/client/model/taskRequest.ts'
import { QuickAdd } from '../../src/client/ui/canvas/QuickAdd.tsx'
import { Inspector } from '../../src/client/ui/editor/Inspector.tsx'
import { Library } from '../../src/client/ui/editor/Library.tsx'
import { StepPanel } from '../../src/client/ui/editor/StepPanel.tsx'
import { RunStepDetail } from '../../src/client/ui/run/RunStep.tsx'
import { ShowCard } from '../../src/client/ui/show/ShowCard.tsx'
import { analyzeGraph } from '../../src/shared/graph.ts'
import { setStepOutputs } from '../../src/shared/resources.ts'
import {
  NODE_TYPE,
  type NodeData,
  type StepNode,
  type WorkflowDocument,
} from '../../src/shared/types.ts'
import { need } from '../support/need.ts'

const tasks = [
  [
    'create-task',
    '1.0 创建任务',
    '1.0 Create task',
    ['task.json', 'prd.md', 'implement.jsonl', 'check.jsonl'],
  ],
  ['explore', '1.1 需求探索', '1.1 Explore requirements', ['prd.md', 'design.md', 'implement.md']],
  ['research', '1.2 调研', '1.2 Research', ['research/<slug>.md', '.dispatch/<slug>.json']],
  ['context', '1.3 配置上下文', '1.3 Configure context', ['implement.jsonl', 'check.jsonl']],
  [
    'activate',
    '1.4 激活任务',
    '1.4 Activate task',
    ['task.json', '.specrune/.runtime/sessions/<context-key>.json'],
  ],
  [
    'criteria',
    '1.5 检查规划完成条件',
    '1.5 Check plan readiness',
    ['prd.md', 'design.md', 'implement.jsonl', 'check.jsonl'],
  ],
  [
    'implement',
    '2.1 实现',
    '2.1 Implement',
    ['prd.md', 'design.md', 'implement.md', 'implement.jsonl'],
  ],
  ['review', '2.2 独立复审', '2.2 Independent review', ['review.md', 'check.jsonl']],
  ['fix', '2.3 修复并复审', '2.3 Fix and re-review', ['review.md']],
  ['rollback', '2.4 回退', '2.4 Roll back', []],
  ['retrospective', '3.1 调试复盘', '3.1 Debug retrospective', []],
  ['spec-update', '3.2 更新规范', '3.2 Update specs', ['.specrune/spec/']],
  ['commit', '3.3 提交并创建 PR', '3.3 Commit and open PR', []],
  [
    'archive',
    '3.4 记录与归档',
    '3.4 Record and archive',
    ['task.json', '.specrune/sessions/<id>.md', '.specrune/tasks/archive/<YYYY-MM>/'],
  ],
] as const

function library(t: T) {
  return renderToStaticMarkup(
    createElement(Library, {
      t,
      templates: [{ name: 'custom' }],
      focus: { kind: 'preset', id: 'tasks-implement' },
      onFocus: () => {},
      onNewStep: () => {},
      onClose: () => {},
    }),
  )
}

function panel(t: T, id: string, seed?: NodeData) {
  return renderToStaticMarkup(
    createElement(StepPanel, {
      t,
      wf: {} as Workflow,
      focus: seed ? { kind: 'new', seed, name: `my-${id}` } : { kind: 'preset', id },
      onFocus: () => {},
      onAddToCanvas: () => {},
      onCopyToMine: () => {},
    }),
  )
    .replaceAll('&lt;', '<')
    .replaceAll('&gt;', '>')
    .replaceAll('&quot;', '"')
}

function stepViews(
  t: T,
  step: StepNode,
  readOnly = false,
  doc: WorkflowDocument = { nodes: [step], edges: [], viewport: { x: 0, y: 0, zoom: 1 } },
) {
  const analysis = analyzeGraph(doc)
  const canvas = renderToStaticMarkup(
    createElement(Inspector, {
      t,
      doc,
      readOnly,
      analysis,
      selection: { kind: 'node', id: step.id },
      focusPrompt: false,
      onEdit: () => {},
      onSelect: () => {},
      onSeal: () => {},
      onDuplicate: () => {},
      onRemoveNode: () => {},
      onSaveTemplate: async () => false,
      onFocusFile: () => {},
      host: {} as HostAccess,
    }),
  )
  const run = renderToStaticMarkup(
    createElement(RunStepDetail, {
      t,
      current: { view: { summary: readOnly ? { sourceKey: 'task' } : {} } } as Run,
      snapshot: doc,
      analysis,
      step,
      state: null,
      taken: null,
      verdicts: undefined,
      answers: undefined,
      made: {},
      desktop: undefined,
      onRerun: () => {},
      onSelectNode: () => {},
      onSelectEdge: () => {},
      onFocusFile: () => {},
      onViewPath: () => {},
      onEditPrompt: () => {},
      onSeal: () => {},
    }),
  )
  const show = renderToStaticMarkup(
    createElement(ShowCard, {
      t,
      doc,
      id: step.id,
      item: null,
      readOnly,
      run: undefined,
      state: undefined,
      files: undefined,
      memories: undefined,
      answers: undefined,
      workflows: undefined,
      runOrigin: undefined,
      host: undefined,
      mcp: null,
      desktop: undefined,
      at: { left: 0, top: 0 },
      origin: step.position,
      side: 'right',
      room: 400,
      aim: { track: () => {}, toward: () => false },
      cardRef: { current: null },
      leaving: false,
      onOpen: () => {},
      onPoint: () => {},
    }),
  )
  return [canvas, run, show].map((view) => view.replaceAll('&lt;', '<').replaceAll('&gt;', '>'))
}

function artifactsOf(view: string) {
  return need(view.split('data-testid="wl-step-artifacts"')[1]).split('</section>')[0]
}

function commandsOf(view: string) {
  return view
    .split('data-testid="wl-step-commands"')[1]
    ?.split('</section>')[0]
    .replaceAll('&quot;', '"')
}

function callsOf(view: string) {
  return view.split('data-testid="wl-step-calls"')[1]?.split('</section>')[0]
}

const callExamples = new Map<string, [string, LocaleKey][]>([
  ['explore', [['specrune-brainstorm', 'step.callBrainstorm']]],
  ['research', [['specrune_research', 'step.callResearch']]],
  [
    'implement',
    [
      ['specrune-before-dev', 'step.callBeforeDev'],
      ['specrune_implement', 'step.callImplement'],
    ],
  ],
  [
    'review',
    [
      ['specrune-review', 'step.callReview'],
      ['specrune_check', 'step.callCheck'],
    ],
  ],
  [
    'fix',
    [
      ['specrune_implement', 'step.callFix'],
      ['specrune-before-dev', 'step.callFixPrep'],
    ],
  ],
  ['retrospective', [['specrune-break-loop', 'step.callBreakLoop']]],
  ['spec-update', [['specrune-update-spec', 'step.callUpdateSpec']]],
  ['archive', [['specrune-finish-work', 'step.callFinishWork']]],
])

const commandExamples = new Map<string, [string, LocaleKey][]>([
  [
    'create-task',
    [
      [
        'specrune task create "<title>" --slug <slug> --description "<description>"',
        'step.cliCreate',
      ],
    ],
  ],
  ['research', [['specrune dispatch <slug> [--codex]', 'step.cliDispatch']]],
  ['context', [['specrune task add-context <task> <implement|check> <file>', 'step.cliContext']]],
  ['activate', [['specrune task start <task>', 'step.cliStart']]],
  [
    'archive',
    [
      ['specrune task finish', 'step.cliFinish'],
      ['specrune session record --title "<title>"', 'step.cliRecord'],
      ['specrune task archive <task>', 'step.cliArchive'],
    ],
  ],
])

describe.each([
  ['中文', zh, 'specrune任务流步骤'],
  ['英文', en, 'SpecRune workflow steps'],
] as const)('步骤库（%s）', (_, dictionary, heading) => {
  const t: T = (key) => dictionary[key]
  const html = library(t)

  it('基础十项、任务流十四项和我的步骤各自计数，同名预设仅选中一项', () => {
    expect(html).toContain('data-testid="wl-lib-section-basic-count">10<')
    expect(html).not.toContain('wl-lib-section-builtin')
    expect(html).toContain(`>${heading}<`)
    expect(html).toContain('data-testid="wl-lib-section-tasks-count">14<')
    expect(html).toContain('data-testid="wl-lib-section-custom-count">1<')
    expect(html).toContain('wl-lib-template-custom')
    const ids = [...html.matchAll(/data-testid="wl-lib-(?!section-)([^"]+)"/g)].map(
      (match) => match[1],
    )
    expect(ids.slice(0, 10)).toEqual([
      'blank',
      'resource',
      'input',
      'memory',
      'trigger',
      'preset-scan',
      'preset-implement',
      'preset-review',
      'preset-fix',
      'preset-report',
    ])
    expect(ids.slice(10, 24)).toEqual(tasks.map(([id]) => `preset-tasks-${id}`))
    expect(html.match(/aria-pressed="true"/g)).toHaveLength(1)
    expect(html).toMatch(/data-testid="wl-lib-preset-tasks-implement"[^>]*aria-pressed="true"/)
  })

  it('快捷添加与步骤库使用同一编号和标题，保留普通实现的文件契约', () => {
    const menu = renderToStaticMarkup(
      createElement(QuickAdd, {
        t,
        at: { x: 0, y: 0 },
        bounds: { width: 640, height: 480 },
        templates: [],
        origin: 'none',
        onPick: () => {},
        onClose: () => {},
      }),
    )
    expect(menu).toContain('wl-quick-implement')
    expect(menu).toContain(`>${t('preset.implement.label')}<`)
    expect(panel(t, 'implement')).toContain('changes.md')
    expect(panel(t, 'implement')).toContain('wl-step-prompt-view')
    for (const [id, cn, english] of tasks) {
      const label = dictionary === zh ? cn : english
      expect(html).toContain(`>${label}<`)
      expect(menu).toContain(`wl-quick-tasks-${id}`)
      expect(menu).toContain(`>${label}<`)
    }
  })

  it('个人模板中的基础实现仅改名为示例同名时仍可编辑完整提示词', () => {
    const basic = presetData(need(PRESETS.find(({ id }) => id === 'implement')), t)
    const renamed = { ...basic, label: `2.1 ${basic.label}` }
    const view = panel(t, 'implement', renamed)
    expect(view).toContain('changes.md')
    expect(view).toContain('wl-step-prompt-card-edit')
    expect(view).toContain(basic.prompt)
    expect(callsOf(view)).toBeUndefined()
    expect(view).not.toContain(t('step.requestPlaceholder'))
    expect(taskRequest({ ...renamed, output: undefined })).toBeNull()
    expect(taskRequest(renamed, '2.1')).toBeNull()
  })

  it.each(['tasks-create-task', 'tasks-research'])(
    '%s 切换语言后按界面语言显示调用和产物，需求及字数独立于说明',
    (presetId) => {
      const source = dictionary === zh ? en : zh
      const preset = need(PRESETS.find(({ id }) => id === presetId))
      const original = presetData(preset, (key) => source[key])
      const request = '核对🧪'
      const data = { ...original, prompt: need(taskRequest(original)).withText(request) }
      const step: StepNode = { id: 'copy', type: NODE_TYPE, position: { x: 0, y: 0 }, data }
      const builtin = panel(t, preset.id)
      const calls = callsOf(builtin)
      const artifacts = artifactsOf(builtin)
      for (const view of [panel(t, step.id, data), ...stepViews(t, step)]) {
        expect(callsOf(view)).toEqual(calls)
        expect(commandsOf(view)).toEqual(commandsOf(builtin))
        expect(artifactsOf(view)).toEqual(artifacts)
        expect(artifactsOf(view)).not.toContain(request)
        expect(view).toContain(`>${t('step.request')}<`)
        expect(view).toContain(`3 ${t('ins.chars')}`)
        expect(view).toContain(request)
        expect(view).not.toContain(source[preset.promptKey])
        expect(view).not.toContain(source['step.requestHeading'])
      }
    },
  )

  it('只读图按角色展示指令，同号的自定义步骤和正文中的指令保持原样', () => {
    const data = { label: '1.2 配置上下文', prompt: 'specrune task start <task>' }
    const step: StepNode = { id: '1.2', type: NODE_TYPE, position: { x: 0, y: 0 }, data }
    const verified = { ...data, taskPreset: 'context' }
    for (const view of stepViews(t, { ...step, data: verified }, true)) {
      expect(callsOf(view)).toBeUndefined()
      expect(commandsOf(view)).toContain('specrune task add-context')
      expect(view).not.toContain('specrune dispatch')
      expect(view).not.toContain(data.prompt)
    }
    for (const view of [...stepViews(t, step), ...stepViews(t, step, true)]) {
      expect(callsOf(view)).toBeUndefined()
      expect(commandsOf(view)).toBeUndefined()
      expect(view).toContain(data.prompt)
    }
  })

  it('只读图按宿主确认的角色显示产物，保留既有来源，替换过的编号不决定步骤含义', () => {
    const data = {
      label: '2.4 审查',
      prompt: '内置执行文字',
      description: '文档推断 · 暂无执行记录',
      taskPreset: 'review',
    }
    const step: StepNode = { id: '2.4', type: NODE_TYPE, position: { x: 0, y: 0 }, data }
    const calls = callsOf(panel(t, 'tasks-review'))
    for (const view of stepViews(t, step, true)) {
      expect(view).toContain(data.description)
      expect(callsOf(view)).toEqual(calls)
      expect(artifactsOf(view)).toContain('review.md')
      expect(artifactsOf(view)).toContain('.specrune/workflow.md')
      expect(view).not.toContain(data.prompt)
      expect(view).not.toContain(t('step.requestPlaceholder'))
      expect(view).not.toContain(t('run.noFiles'))
    }
    const custom = { label: data.label, prompt: '保留项目原文' }
    for (const view of stepViews(t, { ...step, data: custom }, true)) {
      expect(callsOf(view)).toBeUndefined()
      expect(view).not.toContain('wl-step-artifacts')
      expect(view).toContain(custom.prompt)
      expect(view).not.toContain('wl-ins-prompt-card-edit')
      expect(view).not.toContain('wl-run-prompt-edit')
    }
    for (const view of stepViews(t, step)) {
      expect(callsOf(view)).toBeUndefined()
      expect(view).not.toContain('wl-step-artifacts')
      expect(view).toContain(data.prompt)
    }
  })

  it('用户额外配置的写入文件与任务产物单独列出', () => {
    const preset = need(PRESETS.find(({ id }) => id === 'tasks-research'))
    const data = presetData(preset, t)
    const path = 'extra.md'
    const step: StepNode = { id: preset.id, type: NODE_TYPE, position: { x: 0, y: 0 }, data }
    const doc: WorkflowDocument = { nodes: [step], edges: [], viewport: { x: 0, y: 0, zoom: 1 } }
    setStepOutputs(doc, step.id, [{ path }])
    const mine = panel(t, preset.id, { ...data, output: path })
    expect(mine).toContain('wl-output-item')
    expect(mine).toContain(t('out.additional'))
    const views = stepViews(t, step, false, doc)
    const [canvas, run] = views
    expect(canvas).toContain('data-testid="wl-step-resource"')
    expect(run).toContain('wl-run-step-outputs')
    expect(run).not.toContain(t('run.noLinkedFiles'))
    for (const view of [mine, ...views]) {
      expect(view).toContain(path)
      expect(artifactsOf(view)).toContain('research/<slug>.md')
      expect(artifactsOf(view)).not.toContain(path)
    }
  })

  it('改写的预设保留原文和普通产出提示', () => {
    const preset = need(PRESETS.find(({ id }) => id === 'tasks-review'))
    const data = presetData(preset, t)
    data.prompt += ' 用户自行改写'
    const mine = panel(t, preset.id, data)
    expect(mine).toContain(t('out.unsetHint'))
    const views = stepViews(t, { id: '2.2', type: NODE_TYPE, position: { x: 0, y: 0 }, data })
    expect(views[1]).toContain(t('run.noFiles'))
    for (const view of [mine, ...views]) {
      expect(view).toContain('用户自行改写')
      expect(callsOf(view)).toBeUndefined()
      expect(view).not.toContain('wl-step-artifacts')
    }
  })

  it.each(tasks)(
    '%s 详情与复制用的提示词均保留任务产物说明，不产生写入契约',
    (slug, cn, english, paths) => {
      const id = `tasks-${slug}`
      const view = panel(t, id)
      expect(view).toContain(`aria-label="${dictionary === zh ? cn : english}"`)
      expect(view).toContain('wl-step-add')
      expect(view).toContain('wl-step-copy')
      expect(view).not.toContain('wl-step-prompt')
      expect(view).not.toContain('wl-output-item')
      const artifacts = artifactsOf(view)
      const commands = commandsOf(view)
      const examples = commandExamples.get(slug)
      if (examples) {
        expect(view.indexOf('wl-step-commands')).toBeLessThan(view.indexOf('wl-step-artifacts'))
        expect(commands).toContain(t(slug === 'research' ? 'step.cliHelper' : 'step.cliCommands'))
        expect(commands?.match(/<code>/g)).toHaveLength(examples.length)
        for (const [usage, purpose] of examples) {
          expect(commands).toContain(`<code>${usage}</code>`)
          expect(commands).toContain(t(purpose))
        }
        expect(commands).not.toMatch(/<button|<input|<textarea/)
      } else expect(commands).toBeUndefined()
      const preset = need(PRESETS.find((preset) => preset.id === id))
      const data = presetData(preset, t)
      const calls = callsOf(view)
      const expected = callExamples.get(slug)
      if (expected) {
        const next = commands ? 'wl-step-commands' : 'wl-step-artifacts'
        expect(view.indexOf('wl-step-calls')).toBeLessThan(view.indexOf(next))
        expect(calls).toContain(`aria-label="${t('step.calls')}"`)
        expect(calls).not.toMatch(/<button|<input|<textarea|specrune dispatch/)
        const names = Array.from(need(calls).matchAll(/<code>(.*?)<\/code>/g), (m) => m[1])
        expect(names).toEqual(expected.map(([name]) => name))
        for (const [name, purpose] of expected) {
          const agent = name.startsWith('specrune_')
          expect(calls).toContain(t(agent ? 'step.callAgentTitle' : 'step.callSkillTitle'))
          expect(calls).toContain(t(purpose))
          if (agent) expect(t(purpose)).toMatch(/主会话|main session/i)
          expect(data.prompt).not.toContain(name)
          expect(data.prompt).not.toContain(t(purpose))
        }
      } else expect(calls).toBeUndefined()
      expect(view).toContain(data.description)
      expect(view).not.toContain(t(preset.promptKey))
      const mine = panel(t, id, data)
      expect(mine).toContain(t('step.requestPlaceholder'))
      expect(mine).toContain(`0 ${t('ins.chars')}`)
      expect(mine).not.toContain(t(preset.promptKey))
      const step: StepNode = { id: 'copy', type: NODE_TYPE, position: { x: 0, y: 0 }, data }
      for (const detail of [mine, ...stepViews(t, step)]) {
        expect(callsOf(detail)).toEqual(calls)
        expect(commandsOf(detail)).toEqual(commands)
        expect(artifactsOf(detail)).toEqual(artifacts)
        expect(detail).not.toContain(t(preset.promptKey))
        expect(detail).not.toContain(t('out.unsetHint'))
        expect(detail).not.toContain(t('run.noFiles'))
        expect(detail).not.toContain('wl-output-item')
      }
      expect(data).not.toHaveProperty('output')
      expect(view).not.toMatch(/research-notes\.md|changes\.md|fix-notes\.md/)
      expect(data.prompt).not.toMatch(/research-notes\.md|changes\.md|fix-notes\.md/)
      if (paths.some((path) => !path.startsWith('.specrune/'))) {
        expect(artifacts).toContain('.specrune/tasks/<MM-DD-slug>/')
      } else {
        expect(data.prompt).not.toContain('.specrune/tasks/')
      }
      if (paths.some((path) => path === 'prd.md')) expect(artifacts).toContain('issue')
      for (const path of paths) {
        expect(artifacts).toContain(path)
        expect(data.prompt).toContain(path)
      }
      if (paths.length === 0) expect(artifacts).toMatch(/无固定|no fixed/i)
      if (slug === 'create-task') expect(artifacts).toMatch(/子代理平台|subagent platform/i)
      if (slug === 'explore') {
        expect(artifacts).toMatch(/技术决策|technical decision/i)
        expect(artifacts).toMatch(/有序计划|ordered plan/i)
      }
      if (slug === 'research') expect(artifacts).toMatch(/按需.*可重复|optional and repeatable/i)
      if (slug === 'retrospective') {
        expect(calls).toMatch(/耗时超出预期|longer than expected/i)
        expect(calls).not.toMatch(/三轮|重试|three rounds|retry/i)
      }
      if (slug === 'activate') expect(artifacts).toMatch(/有会话身份|with a session identity/i)
      if (slug === 'criteria' || slug === 'implement') expect(artifacts).toMatch(/无固定|no fixed/i)
      if (slug === 'review' || slug === 'fix') expect(artifacts).toMatch(/追加|append/i)
      if (slug === 'review') {
        expect(t('taskPreset.review.prompt')).toMatch(/Candidate.*green.*red/i)
        for (const text of [artifacts, data.prompt]) {
          expect(text).toMatch(/(?:复审者只追加|reviewer.*append only).*Candidate: green\|red/i)
          expect(text).toMatch(
            /(?:主会话确认后写入|main session confirms.*records).*Verdict: green\|red/i,
          )
        }
      }
      if (slug === 'spec-update') expect(artifacts).toMatch(/会话记录|session record/i)
      if (slug === 'commit') expect(artifacts).toMatch(/远端|remote/i)
      if (slug === 'archive') expect(artifacts).toMatch(/会话指针|session pointers/i)
      if (['activate', 'rollback', 'commit', 'archive'].includes(slug)) {
        expect(data.prompt).toMatch(/明确|explicit/i)
      }
      if (['create-task', 'research', 'context', 'activate', 'archive'].includes(slug)) {
        expect(artifacts).toContain('CLI')
      }
    },
  )
})

it('读取旧偏好时忽略已移除的常用组，保留任务流和我的步骤折叠状态', () => {
  vi.stubGlobal('window', { localStorage: { getItem: () => '["builtin","tasks","custom"]' } })
  try {
    const html = library((key) => zh[key])
    expect(html).toContain('wl-lib-preset-scan')
    expect(html).not.toContain('wl-lib-preset-tasks-')
    expect(html).not.toContain('wl-lib-template-custom')
  } finally {
    vi.unstubAllGlobals()
  }
})
