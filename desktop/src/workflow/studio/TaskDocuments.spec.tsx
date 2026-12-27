import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { invoke } from '../../shell'
import { DocumentText } from './TaskDocuments'
import { loadTaskDocuments, readSpec } from './TaskDocumentsModel'

vi.mock('../../shell', () => ({ invoke: vi.fn() }))
const root = '/home/A & B'

it('uses the panel task API with the complete archived reference and groups its linked files', async () => {
  vi.mocked(invoke).mockResolvedValueOnce({
    path: root + '/.specrune/tasks/archive/2026-12/first',
    docs: {
      prd: { content: '需求' },
      research: { content: '旧版' },
      record: { content: '历史记录' },
      review: { content: '审查结果', truncated: true },
    },
    researchFiles: [
      { name: 'research.md', content: '新版' },
      { name: 'notes.md', content: '笔记' },
    ],
    sessionRecords: [{ name: 'session.md', content: '---', body: '正文', meta: { title: '交付' } }],
    context: { check: [{ file: 'src/index.ts', reason: '检查', example: false }] },
    specRefs: ['.specrune/spec/ui/design.md'],
  })
  const entries = await loadTaskDocuments(root, 'archive/2026-12/first')
  expect(invoke).toHaveBeenCalledWith('panel_request', {
    method: 'GET',
    active: root,
    path: '/specrune/task?repo=%2Fhome%2FA+%26+B&ref=archive%2F2026-12%2Ffirst',
  })
  expect(entries.map((e) => e.path)).toEqual([
    'prd.md',
    'review.md',
    'record.md',
    'research.md',
    'notes.md',
    'session.md',
    'check.jsonl',
    '.specrune/spec/ui/design.md',
  ])
  expect(entries[1]).toMatchObject({ truncated: true, content: '审查结果' })
  expect(entries[3]).toMatchObject({ content: '新版' })
  expect(entries[5]).toMatchObject({ label: '交付', content: '正文' })
  expect(entries[6]).toMatchObject({ context: [{ file: 'src/index.ts', reason: '检查' }] })
  expect(entries[7]).toMatchObject({ spec: true, label: 'ui/design.md' })
  expect(invoke).toHaveBeenCalledTimes(1)
  vi.mocked(invoke).mockResolvedValueOnce({ content: '项目规范' })
  await expect(readSpec(root, entries[7].path)).resolves.toMatchObject({ content: '项目规范' })
  expect(invoke).toHaveBeenLastCalledWith('panel_request', {
    method: 'GET',
    active: root,
    path: '/specrune/spec?repo=%2Fhome%2FA+%26+B&path=.specrune%2Fspec%2Fui%2Fdesign.md',
  })
})

it('distinguishes missing documents from a CLI failure', async () => {
  vi.mocked(invoke).mockResolvedValueOnce({ path: root + '/.specrune/tasks/first', docs: {} })
  await expect(loadTaskDocuments(root, 'first')).resolves.toEqual([])
  vi.mocked(invoke).mockResolvedValueOnce({ ok: false, error: '退出码 1', stderr: '任务不存在\n' })
  await expect(loadTaskDocuments(root, 'first')).rejects.toThrow('任务不存在')
})

it('keeps the requested month even if the CLI falls back to a matching Windows task slug', async () => {
  const folder = 'C:\\repo\\.specrune\\tasks\\archive\\2026-10\\first'
  const row = { path: folder, docs: { prd: { content: '原任务' } } }
  vi.mocked(invoke).mockResolvedValueOnce(row).mockResolvedValueOnce(row)
  await expect(loadTaskDocuments('C:\\repo', 'archive/2026-10/first')).resolves.toHaveLength(1)
  await expect(loadTaskDocuments('C:\\repo', 'archive/2026-09/first')).rejects.toThrow(
    '任务目录已变化',
  )
})

it('uses the shared Markdown renderer and never loads remote media or project HTML', () => {
  const text =
    '# 示例\n\n![预览](https://example.org/a.jpg)\n<script>alert()</script>\n\n[本地](file:///tmp/private)'
  const html = renderToStaticMarkup(<DocumentText content={text} truncated />)
  expect(html).toContain('<h1>示例</h1>')
  expect(html).toContain('前 1 MiB')
  expect(html).not.toMatch(/<img|<script|href="file:|https:\/\/example.org/)
})
