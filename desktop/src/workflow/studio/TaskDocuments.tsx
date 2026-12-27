import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { BookOpen, FileText, RefreshCw, X } from 'lucide-react'
import { errorMessage } from '../../../../src/client/rpc'
import primitives from '../../panel/Primitives'
import type { TaskRow } from './model'
import { loadTaskDocuments, readSpec, type DocEntry } from './TaskDocumentsModel'
import css from './TaskDocuments.module.css'

const labels = { code: { copyLabel: '复制', copiedLabel: '已复制' } }
const id = (doc: DocEntry) => doc.group + '/' + doc.path

function useLoad<T>(load: () => Promise<T>) {
  const [version, setVersion] = useState(0)
  const [result, set] = useState<{ data?: T; error?: string }>({})
  useEffect(() => {
    let alive = true
    set({})
    void load().then(
      (data) => alive && set({ data }),
      (error) => alive && set({ error: errorMessage(error) }),
    )
    return () => {
      alive = false
    }
  }, [load, version])
  return { ...result, reload: () => setVersion((v) => v + 1) }
}

function Status({ error, empty }: { error?: string; empty?: boolean }) {
  return (
    <div className={css.status} role={error ? 'alert' : 'status'}>
      <BookOpen size={26} />
      {error || (empty ? '暂无文档' : '正在读取文档…')}
    </div>
  )
}

export function DocumentText({ content, truncated }: { content: string; truncated?: boolean }) {
  return (
    <>
      {truncated && <div className={css.note}>文档较长，仅显示前 1 MiB。</div>}
      {content ? (
        <primitives.MarkdownText text={content} labels={labels} />
      ) : (
        <div className={css.note}>文档为空</div>
      )}
    </>
  )
}

function SpecText({ root, path }: { root: string; path: string }) {
  const load = useCallback(() => readSpec(root, path), [root, path])
  const { data, error } = useLoad(load)
  return data ? <DocumentText {...data} /> : <Status error={error} />
}

function DocumentBody({ root, entry }: { root: string; entry: DocEntry }) {
  return (
    <article className={css.body} tabIndex={0} aria-label={entry.label}>
      <div className={css.paper}>
        <div className={css.filename}>
          <FileText size={14} />
          {entry.path}
        </div>
        {'context' in entry ? (
          <dl className={css.context}>
            {entry.context.map(({ file, reason, example }, i) => (
              <div key={i}>
                <dt>{example ? '示例条目' : file}</dt>
                {reason && <dd>{reason}</dd>}
              </div>
            ))}
          </dl>
        ) : 'spec' in entry ? (
          <SpecText root={root} path={entry.path} />
        ) : (
          <DocumentText {...entry} />
        )}
      </div>
    </article>
  )
}

function DocumentPicker({
  entries,
  selected,
  choose,
}: {
  entries: DocEntry[]
  selected: DocEntry
  choose(value: string): void
}) {
  const groups = new Map<string, DocEntry[]>()
  for (const entry of entries) {
    if (!groups.has(entry.group)) groups.set(entry.group, [])
    groups.get(entry.group)!.push(entry)
  }
  return (
    <>
      <nav className={css.index} aria-label="文档目录">
        {[...groups].map(([group, docs]) => (
          <div key={group}>
            <h3>{group}</h3>
            {docs.map((doc) => (
              <button
                key={id(doc)}
                aria-current={doc === selected}
                title={doc.path}
                onClick={() => choose(id(doc))}
              >
                {doc.label}
              </button>
            ))}
          </div>
        ))}
      </nav>
      <select
        className={css.picker}
        aria-label="切换文档"
        value={id(selected)}
        onChange={(e) => choose(e.target.value)}
      >
        {[...groups].map(([group, docs]) => (
          <optgroup key={group} label={group}>
            {docs.map((doc) => (
              <option key={id(doc)} value={id(doc)}>
                {doc.label}
              </option>
            ))}
          </optgroup>
        ))}
      </select>
    </>
  )
}

interface ReaderProps {
  title: string
  subtitle?: string
  root: string
  load(): Promise<DocEntry[]>
  close(): void
}

export function DocReader({ title, subtitle, root, load, close }: ReaderProps) {
  const dialog = useRef<HTMLDialogElement>(null)
  const { data, error, reload } = useLoad(load)
  const [choice, choose] = useState('')
  const selected = data?.find((doc) => id(doc) === choice) ?? data?.[0]
  useLayoutEffect(() => {
    const el = dialog.current!
    el.showModal()
    return () => el.close()
  }, [])
  return (
    <dialog
      ref={dialog}
      aria-label={title}
      className={css.reader}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
    >
      <header>
        <BookOpen size={19} />
        <h2>{title}</h2>
        <span title={subtitle}>{subtitle}</span>
        <button title="刷新文档" aria-label="刷新文档" onClick={reload} disabled={!data && !error}>
          <RefreshCw size={15} />
        </button>
        <button title="关闭" aria-label="关闭" onClick={close}>
          <X size={17} />
        </button>
      </header>
      {data && selected ? (
        <div className={css.workspace}>
          {data.length > 1 && <DocumentPicker entries={data} selected={selected} choose={choose} />}
          <DocumentBody key={id(selected)} root={root} entry={selected} />
        </div>
      ) : (
        <Status error={error} empty={!!data} />
      )}
    </dialog>
  )
}

export function TaskDocuments({
  root,
  task,
  close,
}: {
  root: string
  task: TaskRow
  close(): void
}) {
  const load = useCallback(() => loadTaskDocuments(root, task.id), [root, task.id])
  return <DocReader title="任务文档" subtitle={task.title} root={root} load={load} close={close} />
}
