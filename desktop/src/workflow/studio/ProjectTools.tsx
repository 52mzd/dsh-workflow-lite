import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { FolderOpen, GitBranch, GitMerge, Plus, RefreshCw, X } from 'lucide-react'
import { errorMessage } from '../../../../src/client/rpc'
import { projectTools, type Branches, type Preview, type Tree } from './ProjectToolsModel'
import css from './ProjectTools.module.css'

type Props = {
  active: string
  root: string
  open(dir: string): void
  close(): void
  changed(): Promise<void>
}
type API = ReturnType<typeof projectTools>
type Tab = 'trees' | 'templates'
const modes = { trees: '分支与工作树', templates: '模板更新' } as const
const actions = {
  trees: '正在读取工作树…',
  templates: '正在比对项目模板…',
  edit: '正在更新工作树…',
  enter: '正在打开工作树…',
  update: '正在更新模板…',
}

export function ProjectTools({ active, root, open, close, changed }: Props) {
  const api = useMemo(() => projectTools(active, root), [active, root])
  const dialog = useRef<HTMLDialogElement>(null)
  const [tab, setTab] = useState<Tab>('trees')
  const [inventory, setInventory] = useState<Branches>()
  const [preview, setPreview] = useState<Preview>()
  const [pending, setPending] = useState<keyof typeof actions>()
  const [message, notify] = useState('')
  const [error, fail] = useState('')
  const [output, log] = useState('')
  const upgrade = useRef<AbortController | null>(null)
  const locked = pending === 'edit' || pending === 'enter'
  useLayoutEffect(() => {
    const el = dialog.current!
    el.showModal()
    return () => {
      upgrade.current?.abort()
      el.close()
    }
  }, [])
  async function run(action: keyof typeof actions, job: () => Promise<void>) {
    if (pending) return false
    setPending(action)
    notify('')
    fail('')
    try {
      await job()
      return true
    } catch (err) {
      fail(errorMessage(err))
      return false
    } finally {
      setPending(undefined)
    }
  }
  function refresh(next: Tab) {
    setTab(next)
    void run(next, async () => {
      if (next === 'trees') {
        setInventory(undefined)
        setInventory(await api.branches())
      } else {
        setPreview(undefined)
        log('')
        setPreview(await api.check())
      }
    })
  }
  useEffect(() => {
    refresh('trees')
  }, [api])

  function write(...command: Parameters<API['mutate']>) {
    return run('edit', async () => {
      const r = await api.mutate(...command)
      notify(
        r.warning ||
          (r.mergedInto
            ? r.merged === false
              ? r.mergedInto + ' 已是最新'
              : '已合并到 ' + r.mergedInto
            : '工作树已更新'),
      )
      setInventory(await api.branches())
      await changed()
    })
  }

  function enter(tree: Tree) {
    void run('enter', async () => {
      if (tree.path !== root && tree.path !== active) {
        await api.register(tree.path)
        await changed()
      }
      close()
      open(tree.path)
    })
  }
  function update() {
    void run('update', async () => {
      const controller = new AbortController()
      upgrade.current = controller
      log('')
      setPreview(undefined)
      await api.update(controller.signal, (part) => log((old) => old + part))
      notify('模板更新完成')
      await changed()
      setPreview(await api.check())
    })
  }

  return (
    <dialog
      className={css.dialog}
      ref={dialog}
      aria-label="项目工具"
      onCancel={(e) => {
        e.preventDefault()
        if (!locked) close()
      }}
    >
      <header>
        <div>
          <h2>项目工具</h2>
          <span title={root}>{root}</span>
        </div>
        <button aria-label="刷新" title="刷新" onClick={() => refresh(tab)} disabled={!!pending}>
          <RefreshCw size={15} />
        </button>
        <button aria-label="关闭" onClick={close} disabled={locked}>
          <X size={16} />
        </button>
      </header>
      <div className={css.switcher} role="group" aria-label="项目工具类别">
        {(['trees', 'templates'] as const).map((key) => (
          <button
            key={key}
            aria-pressed={tab === key}
            disabled={!!pending}
            onClick={() => refresh(key)}
          >
            {modes[key]}
          </button>
        ))}
      </div>
      <section className={css.content}>
        {tab === 'trees' && inventory && (
          <BranchesPane
            key={root}
            data={inventory}
            {...{ active, root, write, enter }}
            busy={!!pending}
          />
        )}
        {tab === 'templates' && <TemplatePane {...{ preview, output, update }} busy={!!pending} />}
      </section>
      <footer>
        <span role={error ? 'alert' : 'status'}>
          {error ||
            (pending && actions[pending]) ||
            message ||
            (tab === 'trees' ? '工作树可单独打开为项目。' : '预览基于本机 SpecRune CLI 的模板。')}
        </span>
        {pending === 'update' && <small>关闭后更新将继续。</small>}
      </footer>
    </dialog>
  )
}

function BranchesPane({
  data,
  active,
  root,
  write,
  enter,
  busy,
}: {
  data: Branches
  active: string
  root: string
  write(...args: Parameters<API['mutate']>): Promise<boolean>
  enter(tree: Tree): void
  busy: boolean
}) {
  const { worktrees, refs, bases } = data
  const [picked, select] = useState('')
  const [compose, showForm] = useState(false)
  const rows: { branch: string; tree?: Tree }[] = worktrees.map((tree) => ({
    branch: tree.branch || '',
    tree,
  }))
  const mounted = new Set(rows.map((r) => r.branch))
  for (const branch of refs) if (!mounted.has(branch)) rows.push({ branch })
  const keyOf = ({ branch, tree }: (typeof rows)[number]) => branch || tree!.path
  const selected =
    rows.find((r) => keyOf(r) === picked) ?? rows.find((r) => r.tree?.path === root) ?? rows[0]
  if (!selected) return <p className={css.empty}>此项目没有可用的 Git 分支。</p>
  const { branch, tree } = selected
  const parent = Object.hasOwn(bases, branch) ? bases[branch] : ''
  const target = parent || worktrees[0]?.branch
  const baseOptions = (except = '') =>
    refs
      .filter((v) => v !== except)
      .map((v) => (
        <option key={v} value={v}>
          {v}
        </option>
      ))
  return (
    <>
      <div className={css.bar}>
        <strong>
          {worktrees.length} 个工作树 · {refs.length} 个本地分支
        </strong>
        <button disabled={busy} onClick={() => showForm(!compose)}>
          <Plus size={14} />
          {compose ? '收起' : '新建工作树'}
        </button>
      </div>
      {compose && (
        <form
          className={css.row}
          onSubmit={async (event) => {
            event.preventDefault()
            const fields = new FormData(event.currentTarget)
            const branch = String(fields.get('branch')).trim()
            const base = String(fields.get('base'))
            if (!branch || busy) return
            if (await write('worktrees', { branch, ...(base && { base }) })) {
              select(branch)
              showForm(false)
            }
          }}
        >
          <input
            aria-label="新分支名称"
            name="branch"
            placeholder="feature/new-view"
            required
            maxLength={50}
          />
          <select name="base" aria-label="基准分支" defaultValue={branch}>
            <option value="">当前 HEAD</option>
            {baseOptions()}
          </select>
          <button className={css.primary} disabled={busy}>
            创建
          </button>
        </form>
      )}
      <div className={css.split}>
        <nav aria-label="本地分支">
          {rows.map((row) => (
            <button
              key={keyOf(row)}
              aria-current={row === selected}
              onClick={() => select(keyOf(row))}
              disabled={busy}
            >
              <GitBranch size={14} />
              <span>{row.branch || '游离 HEAD'}</span>
              <small>{row.tree?.main ? '主检出' : row.tree ? '工作树' : '未检出'}</small>
            </button>
          ))}
        </nav>
        <div className={css.detail}>
          <h3>{branch || '游离 HEAD'}</h3>
          {tree ? (
            <>
              <code>{tree.path}</code>
              <p data-dirty={tree.dirty}>
                {tree.dirty ? '有未提交改动' : '工作树干净'}
                {tree.ahead !== undefined && ' · 领先 ' + tree.ahead + ' · 落后 ' + tree.behind}
              </p>
              {tree.lastCommit && <p>{tree.lastCommit}</p>}
            </>
          ) : (
            <p>可切换当前目录的分支，也可检出到独立工作树。</p>
          )}
          {branch && !tree?.main && (
            <label className={css.row}>
              父分支
              <select
                disabled={busy}
                value={parent}
                onChange={(e) => write('worktrees/base', { branch, base: e.target.value })}
              >
                <option value="">未指定</option>
                {baseOptions(branch)}
              </select>
            </label>
          )}
          <div className={css.row}>
            {tree ? (
              <>
                <button disabled={busy} className={css.primary} onClick={() => enter(tree)}>
                  <FolderOpen size={14} />
                  {tree.path === root || tree.path === active ? '打开项目' : '登记并打开'}
                </button>
                {!tree.main && (
                  <>
                    {!tree.detached && branch && target && (
                      <button
                        disabled={busy}
                        title={'合并到 ' + target}
                        onClick={() => write('worktrees/merge', { path: tree.path })}
                      >
                        <GitMerge size={14} />
                        合并到 {target}
                      </button>
                    )}
                    <button
                      className={css.danger}
                      title="删除工作树和对应分支"
                      disabled={busy || tree.path === active || tree.path === root}
                      onClick={() => write('worktrees/delete', { path: tree.path })}
                    >
                      删除
                    </button>
                  </>
                )}
              </>
            ) : (
              <>
                <button
                  disabled={busy}
                  className={css.primary}
                  onClick={() => write('worktrees', { branch })}
                >
                  检出为工作树
                </button>
                <button disabled={busy} onClick={() => write('worktrees/checkout', { branch })}>
                  切换分支
                </button>
              </>
            )}
          </div>
        </div>
      </div>
    </>
  )
}

function TemplatePane({
  preview,
  output,
  update,
  busy,
}: {
  preview?: Preview
  output: string
  update(): void
  busy: boolean
}) {
  const log = useRef<HTMLPreElement>(null)
  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight
  }, [output])
  const labels = {
    latest: '已是最新',
    upgradable: '可更新模板',
    downgrade: '本机模板版本较低',
    unknown: '无法判断模板版本',
  }
  return (
    <>
      {preview && (
        <>
          <div className={css.bar}>
            <strong>
              {labels[preview.status]} {preview.summary}
            </strong>
            {['upgradable', 'downgrade'].includes(preview.status) && (
              <button className={css.primary} disabled={busy} onClick={update}>
                {preview.status === 'downgrade' ? '降级模板' : '更新模板'}
              </button>
            )}
          </div>
          {preview.stampPinned && <p>本次更新将保留原版本标记。</p>}
          {preview.detail && <pre>{preview.detail}</pre>}
        </>
      )}
      {output && (
        <>
          <h3>执行记录</h3>
          <pre ref={log}>{output}</pre>
        </>
      )}
    </>
  )
}
