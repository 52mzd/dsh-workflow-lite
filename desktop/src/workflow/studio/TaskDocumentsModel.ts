import { request, type ResponseData } from '../../panel/bridge'

type Markdown = { content: string; truncated?: boolean }
type ContextRow = { file: string; reason: string; example: boolean }
type Piece = Markdown & { name: string; body?: string; meta?: { title?: string } }

export interface TaskDocumentData {
  docs: Record<string, Markdown>
  researchFiles?: Piece[]
  sessionRecords?: Piece[]
  context?: { implement?: ContextRow[]; check?: ContextRow[] }
}

// /specrune/task returns the bodies of task files, but only paths for project specs.
interface Detail extends TaskDocumentData {
  path: string
  specRefs?: string[]
}

export type DocEntry = { group: string; label: string; path: string } & (
  Markdown | { context: ContextRow[] } | { spec: true }
)

async function read<T>(root: string, path: string): Promise<T> {
  const result = (await request(root, path)) as T & ResponseData & { stderr?: string }
  if (result.error || result.ok === false)
    throw new Error(result.stderr?.trim() || result.error || '无法读取文档')
  return result
}

export async function readSpec(root: string, path: string) {
  const query = new URLSearchParams({ repo: root, path })
  return read<Markdown>(root, '/specrune/spec?' + query)
}

export async function loadTaskDocuments(root: string, id: string) {
  // id is relative to .specrune/tasks, including archive/<month>/ when applicable.
  const query = new URLSearchParams({ repo: root, ref: id })
  const detail = await read<Detail>(root, '/specrune/task?' + query)
  // A missing task can make "task show" fall back to a matching slug in another month.
  if (!detail.path?.replaceAll('\\', '/').endsWith('/.specrune/tasks/' + id))
    throw new Error('任务目录已变化，请重新选择任务。')
  const entries: DocEntry[] = taskDocumentEntries(detail)
  for (const path of new Set(detail.specRefs)) {
    entries.push({
      group: '规范引用',
      label: path.replace(/^\.specrune\/spec\//, ''),
      path,
      spec: true,
    })
  }
  return entries
}

export type TaskDocument = Exclude<DocEntry, { spec: true }>

// The observer has task bodies only. Project spec links require a trusted
// workspace and are added by loadTaskDocuments after checking the real path.
export function taskDocumentEntries(detail: TaskDocumentData): TaskDocument[] {
  const { docs, researchFiles = [], sessionRecords = [], context } = detail
  const entries: TaskDocument[] = []
  const labels = {
    prd: '需求 PRD',
    design: '设计',
    implement: '实施',
    review: '审查',
    record: '记录',
  }
  for (const [key, label] of Object.entries(labels)) {
    const file = docs[key]
    if (file) {
      const { content, truncated } = file
      entries.push({ group: '任务产物', label, path: key + '.md', content, truncated })
    }
  }
  // The panel also includes research.md in researchFiles. Respect its deduplication.
  if (!researchFiles.length && docs.research)
    entries.push({
      group: '调研',
      label: '调研报告',
      path: 'research.md',
      content: docs.research.content,
      truncated: docs.research.truncated,
    })
  for (const { name, content, truncated } of researchFiles) {
    entries.push({
      group: '调研',
      label: name === 'research.md' ? '调研报告' : name,
      path: name,
      content,
      truncated,
    })
  }
  for (const file of sessionRecords) {
    entries.push({
      group: '会话记录',
      label: file.meta?.title || file.name,
      path: file.name,
      content: file.body || file.content,
      truncated: file.truncated,
    })
  }
  for (const key of ['implement', 'check'] as const) {
    const rows = context?.[key]
    if (rows?.length)
      entries.push({
        group: '上下文',
        label: key === 'implement' ? '实施清单' : '检查清单',
        path: key + '.jsonl',
        context: rows,
      })
  }
  return entries
}
