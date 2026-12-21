import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ChevronDown, FileText, RefreshCw } from 'lucide-react'
import { DocumentText } from '../../studio/TaskDocuments'
import { taskDocumentEntries, type TaskDocument } from '../../studio/TaskDocumentsModel'
import styles from '../../studio/TaskDocuments.module.css'
import type { Read, Scope } from './projection'
import css from './TaskPane.module.css'

export interface Source extends Scope {
  revision: string
  step: string
  browse?: boolean
  related: string[]
  pick?: string
  focusKey: number
}

const identity = (doc: TaskDocument) => JSON.stringify([doc.group, doc.path])

// A task change remounts the pane. A revision refresh keeps the current scroll position.
function useRead<T>(load: () => Promise<T>, revision: string) {
  const [result, setResult] = useState<{ data?: T; failed?: boolean }>({})
  const [attempt, retry] = useState(0)
  useEffect(() => {
    let current = true
    load().then(
      (data) => {
        if (current) setResult({ data })
      },
      () => {
        if (current) setResult({ failed: true })
      },
    )
    return () => {
      current = false
    }
  }, [load, revision, attempt])
  return { ...result, reload: () => retry((n) => n + 1) }
}

function Notice({ message, retry }: { message: string; retry?: () => void }) {
  return (
    <div className={css.note} role="status">
      {message}
      {retry && (
        <button type="button" onClick={retry}>
          重新读取
        </button>
      )}
    </div>
  )
}

function Paper({ doc, positions }: { doc: TaskDocument; positions: Map<string, number> }) {
  const article = useRef<HTMLElement>(null)
  const key = identity(doc)
  useLayoutEffect(() => {
    const node = article.current!
    const restore = () => {
      node.scrollTop = positions.get(key) ?? 0
    }
    restore()
    // The pane may have been hidden while loading.
    const observer = new ResizeObserver(restore)
    observer.observe(node.firstElementChild!)
    return () => observer.disconnect()
  }, [key, positions])

  return (
    <article
      ref={article}
      className={styles.body}
      aria-label={doc.label}
      tabIndex={0}
      data-doc-path={doc.path}
      data-doc-group={doc.group}
      onScroll={({ currentTarget: el }) => {
        if (el.clientHeight && el.scrollHeight > el.clientHeight) positions.set(key, el.scrollTop)
      }}
    >
      <div className={styles.paper}>
        {'context' in doc ? (
          <dl className={styles.context}>
            {doc.context.map(({ file, reason, example }, i) => (
              <div key={i}>
                <dt>{example ? '示例条目' : file}</dt>
                {reason && <dd>{reason}</dd>}
              </div>
            ))}
          </dl>
        ) : (
          <DocumentText content={doc.content} truncated={doc.truncated} />
        )}
      </div>
    </article>
  )
}

export function TaskPane({ source, read }: { source: Source; read: Read }) {
  const { root, id, revision, step, focusKey, related, pick } = source
  const load = useCallback(
    async () => taskDocumentEntries(await read('task-docs', { root, id })),
    [root, id, read],
  )
  const { data, failed, reload } = useRead(load, revision)
  const positions = useRef(new Map<string, number>())
  const [choice, choose] = useState<{ focus: number; step: string; key: string }>()
  if (failed) return <Notice message="暂时无法读取任务文档。" retry={reload} />
  if (!data) return <Notice message="正在读取任务文档…" />
  if (!data.length) return <Notice message="这个任务还没有文档。" retry={reload} />

  const groups = new Map<string, TaskDocument[]>()
  const artifacts = new Map<string, TaskDocument>()
  for (const doc of data) {
    if (!groups.has(doc.group)) groups.set(doc.group, [])
    groups.get(doc.group)!.push(doc)
    if (doc.group === '任务产物') artifacts.set(doc.path, doc)
  }

  const linked = [...new Set(related)].flatMap((path) => artifacts.get(path) ?? [])
  const explicit = choice?.focus === focusKey && choice.step === step
  const selected = explicit
    ? data.find((doc) => identity(doc) === choice.key)
    : pick
      ? artifacts.get(pick)
      : (linked[0] ?? (step && !source.browse ? undefined : data[0]))
  const select = (key: string) => choose({ focus: focusKey, step, key })
  const associated = !!selected && linked.includes(selected)
  const unavailable = !!(explicit || pick || related.length)

  return (
    <>
      <div className={css.picker}>
        <div className={css.line}>
          <label className={css.menu}>
            <FileText aria-hidden size={15} />
            <select
              aria-label="切换任务文档"
              title={selected?.path || '查看所有任务文档'}
              value={selected ? identity(selected) : ''}
              onChange={(e) => select(e.target.value)}
            >
              {!selected && (
                <option disabled value="">
                  选择任务文档
                </option>
              )}
              {[...groups].map(([group, docs]) => (
                <optgroup key={group} label={group}>
                  {docs.map((doc) => (
                    <option key={identity(doc)} value={identity(doc)}>
                      {doc.label}
                      {doc.label === doc.path ? '' : ' · ' + doc.path}
                    </option>
                  ))}
                </optgroup>
              ))}
            </select>
            <ChevronDown aria-hidden size={14} />
          </label>
          <button
            type="button"
            title="刷新文档"
            aria-label="刷新文档"
            className={css.refresh}
            onClick={reload}
          >
            <RefreshCw size={14} />
          </button>
        </div>
        {linked.length > 0 && (
          <nav aria-label="关联文档" className={css.links}>
            <span>步骤关联</span>
            {linked.map((doc) => (
              <button
                type="button"
                key={identity(doc)}
                data-related-path={doc.path}
                aria-current={doc === selected}
                title={doc.path}
                onClick={() => select(identity(doc))}
              >
                {doc.label}
              </button>
            ))}
          </nav>
        )}
      </div>
      {selected ? (
        <>
          {!associated && (
            <div className={css.source}>
              {selected.group}
              {step && ' · 未关联此步骤'}
            </div>
          )}
          <Paper key={identity(selected)} doc={selected} positions={positions.current} />
        </>
      ) : (
        <Notice
          message={
            unavailable
              ? '文档暂不可用，试试上方目录中的其他文档。'
              : '此步骤没有关联文档，可从上方目录查看任务资料。'
          }
        />
      )}
    </>
  )
}
