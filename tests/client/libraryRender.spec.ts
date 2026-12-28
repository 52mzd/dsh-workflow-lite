/** 用实际组件做无窗口回归。独立列出默认任务流的顺序与文件，避免预设和预期一起漂移。 */
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import type { Workflow } from '../../src/client/app/useWorkflow.ts'
import { en, type T, zh } from '../../src/client/i18n.ts'
import { PRESETS, presetData } from '../../src/client/model/library.ts'
import { QuickAdd } from '../../src/client/ui/canvas/QuickAdd.tsx'
import { Library } from '../../src/client/ui/editor/Library.tsx'
import { StepPanel } from '../../src/client/ui/editor/StepPanel.tsx'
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

function panel(t: T, id: string) {
  return renderToStaticMarkup(
    createElement(StepPanel, {
      t,
      wf: {} as Workflow,
      focus: { kind: 'preset', id },
      onFocus: () => {},
      onAddToCanvas: () => {},
      onCopyToMine: () => {},
    }),
  )
    .replaceAll('&lt;', '<')
    .replaceAll('&gt;', '>')
}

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
    for (const [id, cn, english] of tasks) {
      const label = dictionary === zh ? cn : english
      expect(html).toContain(`>${label}<`)
      expect(menu).toContain(`wl-quick-tasks-${id}`)
      expect(menu).toContain(`>${label}<`)
    }
  })

  it.each(tasks)(
    '%s 详情与复制用的提示词均保留任务产物说明，不产生写入契约',
    (slug, cn, english, paths) => {
      const id = `tasks-${slug}`
      const view = panel(t, id)
      expect(view).toContain(`aria-label="${dictionary === zh ? cn : english}"`)
      expect(view).not.toContain('wl-output-item')
      const artifacts = need(view.split('data-testid="wl-step-artifacts"')[1]).split(
        '</section>',
      )[0]
      const data = presetData(need(PRESETS.find((preset) => preset.id === id)), t)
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
