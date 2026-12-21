import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Check, Folder, FolderOpen, FolderPlus, GitBranch, GitFork, X } from 'lucide-react'
import { base } from '../../model'
import { invoke } from '../../shell'
import {
  createProject,
  inspectProject,
  projectRequest,
  type ProjectInfo,
} from './ProjectSetupModel'
import css from './ProjectSetup.module.css'

interface Props {
  active: string
  path?: string
  close: () => void
  done: (dir: string) => Promise<void>
}

const sources = [
  ['local', '本地项目', FolderOpen],
  ['create', '新建项目', FolderPlus],
  ['clone', '克隆仓库', GitFork],
] as const
type Source = (typeof sources)[number][0]
const platformNames = {
  codex: 'Codex',
  claude: 'Claude Code',
  opencode: 'OpenCode',
  pi: 'Pi',
  dsh: 'DSH',
}
const message = (e: unknown) => (e instanceof Error ? e.message : String(e))

function ProjectStatus({ info }: { info: ProjectInfo }) {
  const detected = Object.entries(platformNames)
    .filter(([key]) => info.platforms?.[key])
    .map(([, name]) => name)
  return (
    <div className={css.status}>
      <div>
        <span>
          <GitBranch size={14} />
          {info.isGit ? 'Git 仓库' : '未初始化 Git'}
        </span>
        <span data-ready={info.hasSpecrune}>
          {info.hasSpecrune && <Check size={14} />}
          {info.hasSpecrune
            ? '已接入 SpecRune'
            : info.hasTrellis
              ? 'Trellis 项目'
              : '未接入 SpecRune'}
        </span>
      </div>
      {detected.length > 0 && <p>检测到配置目录 · {detected.join('、')}</p>}
    </div>
  )
}

export function ProjectSetup({ active, path, close, done }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [source, setSource] = useState<Source>('local')
  const [parent, setParent] = useState('')
  const [name, setName] = useState('')
  const [remote, setRemote] = useState('')
  const [developer, setDeveloper] = useState('')
  const [dir, setDir] = useState(path || '')
  const [info, describe] = useState<ProjectInfo>()
  const [preview, setPreview] = useState('')
  const [busy, setBusy] = useState('')
  const [error, fail] = useState('')
  const [registered, setRegistered] = useState(false)
  const [revision, recheck] = useState(0)
  const [checking, inspect] = useState(!!path)
  const local = source === 'local'
  const creating = source === 'create'
  const folder = local ? dir : parent
  const setup = info && !info.hasSpecrune
  const migrate = setup && info.hasTrellis
  useLayoutEffect(() => {
    const el = dialog.current!
    el.showModal()
    el.querySelector<HTMLButtonElement>('button[type=submit]')?.focus()
    return () => el.close()
  }, [])
  useEffect(() => {
    if (!dir) return
    let disposed = false
    inspect(true)
    inspectProject(active, dir)
      .then((data) => {
        if (!disposed) describe(data)
      })
      .catch((e) => {
        if (!disposed) fail(message(e))
      })
      .finally(() => {
        if (!disposed) inspect(false)
      })
    return () => {
      disposed = true
    }
  }, [active, dir, revision])

  function select(next: string) {
    describe(undefined)
    setPreview('')
    setRegistered(false)
    setDir(next)
    inspect(!!next)
    recheck((n) => n + 1)
  }

  async function run(progress: string, action: () => Promise<void>) {
    if (busy || checking) return
    setBusy(progress)
    fail('')
    try {
      await action()
    } catch (e) {
      fail(message(e))
    } finally {
      setBusy('')
    }
  }
  function pick() {
    void run('正在选择文件夹…', async () => {
      const next = await invoke<string | null>('panel_folder')
      if (next) {
        if (local) select(next)
        else setParent(next)
      }
    })
  }

  async function finish(target: string) {
    if (!registered) {
      await projectRequest(active, 'register', { dir: target })
      setRegistered(true)
    }
    await done(target)
    close()
  }
  // Re-inspect after a CLI write, including failures. If a later step fails,
  // the retry resumes from the actual disk state, never from create or clone.
  async function configure(action: 'init' | 'import' | 'gitinit') {
    if (!info) return
    const target = info.dir
    try {
      const result = await projectRequest(
        active,
        action,
        action === 'init'
          ? { dir: target, developer: developer.trim() }
          : action === 'import'
            ? { dir: target, step: 'commit' }
            : { dir: target },
      )
      if (result.versionAligned === false)
        throw Error(result.err || '项目模板版本未对齐，请检查后再添加。')
      const updated = await inspectProject(active, target)
      describe(updated)
      setPreview('')
      if (action === 'gitinit') return
      if (!updated.hasSpecrune) throw Error('未找到 SpecRune 工作流，请检查初始化结果。')
    } catch (e) {
      select(target)
      throw e
    }
    await finish(target)
  }

  function submit() {
    if (!local) {
      void run(creating ? '正在创建项目…' : '正在克隆仓库…', async () => {
        const result = await createProject(active, source, parent, name, remote)
        setSource('local')
        select(result)
      })
    } else if (!dir) pick()
    else if (!info) {
      fail('')
      select(dir)
    } else if (migrate && !preview) {
      void run('正在检查迁移内容…', async () => {
        const result = await projectRequest(active, 'import', { dir: info.dir, step: 'preview' })
        setPreview(result.out || result.err || '未返回迁移清单。')
      })
    } else if (setup) {
      void run(migrate ? '正在导入…' : '正在初始化…', async () =>
        configure(migrate ? 'import' : 'init'),
      )
    } else void run('正在打开项目…', async () => finish(info.dir))
  }
  function actionLabel() {
    if (!local) return creating ? '创建项目' : '克隆仓库'
    if (!dir) return '选择文件夹…'
    if (!info) return '重新检查'
    if (registered) return '打开项目'
    if (migrate) return preview ? '确认导入' : '预览迁移'
    return setup ? '初始化并添加' : '添加并打开'
  }
  const disabled = !!busy || checking
  const incomplete = local
    ? setup && !migrate && !developer.trim()
    : !parent || !(creating ? name : remote).trim()

  return (
    <dialog
      ref={dialog}
      className={css.dialog}
      aria-label="添加项目"
      onCancel={(e) => {
        e.preventDefault()
        if (!busy) close()
      }}
    >
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (!disabled && !incomplete) submit()
        }}
      >
        <header>
          <h2>{path ? '设置项目' : '添加项目'}</h2>
          <button type="button" aria-label="关闭" disabled={!!busy} onClick={close}>
            <X size={16} />
          </button>
        </header>
        <fieldset disabled={disabled}>
          {!path && (
            <div className={css.source} role="group" aria-label="项目来源">
              {sources.map(([value, label, Icon]) => (
                <button
                  key={value}
                  type="button"
                  aria-pressed={source === value}
                  onClick={() => {
                    if (value === source) return
                    setSource(value)
                    select('')
                    setRemote('')
                    fail('')
                  }}
                >
                  <Icon size={15} />
                  {label}
                </button>
              ))}
            </div>
          )}
          {creating && (
            <label>
              项目名称
              <input
                value={name}
                placeholder="新文件夹的名称"
                onChange={(e) => setName(e.target.value)}
                required
              />
            </label>
          )}
          {!local && (
            <label>
              {creating ? '远程仓库（可选）' : '仓库地址'}
              <input
                value={remote}
                placeholder="HTTPS 或 SSH 地址"
                spellCheck={false}
                onChange={(e) => setRemote(e.target.value)}
                required={!creating}
              />
            </label>
          )}
          {local && !dir ? (
            <div className={css.intro}>
              <FolderOpen size={28} strokeWidth={1.65} />
              <div>
                <strong>从现有文件夹添加</strong>
                <p>先检查 Git 和 SpecRune 配置，再选择是否初始化。</p>
              </div>
            </div>
          ) : (
            <button type="button" className={css.location} onClick={pick} disabled={!!path}>
              <Folder size={25} />
              <span>
                <strong>{folder ? base(folder) : '选择存放位置'}</strong>
                <small title={folder}>{folder || '在所选文件夹下创建项目目录'}</small>
              </span>
              {!path && <b>{folder ? '更改…' : '选择…'}</b>}
            </button>
          )}
          {info && <ProjectStatus info={info} />}
          {info && !info.isGit && (
            <div className={css.git}>
              <p>初始化 Git 会创建仓库和首个空提交。</p>
              <button
                type="button"
                onClick={() => void run('正在初始化 Git…', () => configure('gitinit'))}
              >
                初始化 Git
              </button>
            </div>
          )}
          {setup && !migrate && (
            <>
              <label>
                开发者名称
                <input
                  value={developer}
                  placeholder="用于标记任务和会话记录"
                  onChange={(e) => setDeveloper(e.target.value)}
                  required
                />
              </label>
              <p>将在项目下创建 .specrune 并同步模板。添加后可在项目详情中安装宿主。</p>
            </>
          )}
          {migrate &&
            (preview ? (
              <pre>{preview}</pre>
            ) : (
              <p>检测到 .trellis 目录。可先预览迁移内容，再导入 SpecRune。</p>
            ))}
        </fieldset>
        {error && <p role="alert">{error}</p>}
        <footer>
          <button type="button" disabled={!!busy} onClick={close}>
            取消
          </button>
          <button type="submit" className={css.primary} disabled={disabled || !!incomplete}>
            {busy || (checking ? '正在检查…' : actionLabel())}
          </button>
        </footer>
      </form>
    </dialog>
  )
}
