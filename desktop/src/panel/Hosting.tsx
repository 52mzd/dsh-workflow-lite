import { useState } from 'react'
import { PackageCheck, RefreshCw } from 'lucide-react'
import { Dialog } from '../ui'
import { base } from '../model'
import DshPlugin from './DshPlugin'
import { type HostStatus, request } from './bridge'
import './panel.css'

const titles = { pi: 'Pi', claude: 'Claude Code', opencode: 'OpenCode', codex: 'Codex' }
interface Plan {
  row: HostStatus
  output: string
  force: boolean
}
function route(row: HostStatus, preview: boolean, force: boolean) {
  const q = new URLSearchParams({ host: row.host, verb: row.installed ? 'uninstall' : 'install' })
  if (row.dir) q.set('dir', row.dir)
  if (preview) q.set('dry', '1')
  if (force) q.set('force', '1')
  return '/specrune/host?' + q
}

export default function Hosting({
  root,
  close,
  changed,
}: {
  root: string
  close: () => void
  changed: () => void
}) {
  const [rows, setRows] = useState<HostStatus[]>()
  const [plan, setPlan] = useState<Plan>()
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [note, setNote] = useState('')
  async function check() {
    setBusy('正在检查适配器…')
    setError('')
    try {
      const result = await request(
        root,
        '/specrune/hosts' + (root ? '?dir=' + encodeURIComponent(root) : ''),
      )
      if (!result.hosts?.length) throw Error(result.error || '未读取到宿主列表')
      setRows(result.hosts.filter((r) => r.manageable))
    } catch (e) {
      setError(String(e))
    } finally {
      setBusy('')
    }
  }
  async function action(row: HostStatus, preview: boolean, force = false) {
    setError('')
    setNote('')
    const verb = row.installed ? '卸载' : '安装'
    setBusy(preview ? '正在生成预览…' : '正在' + verb + '…')
    try {
      const r = await request(root, route(row, preview, force), 'POST')
      if (!r.ok) throw Error(r.error || r.err || r.out || verb + '失败')
      if (preview)
        setPlan({
          row,
          output: [r.out, r.err].filter(Boolean).join('\n') || '安装器未提供文件清单。',
          force,
        })
      else {
        setPlan(undefined)
        changed()
        setNote(titles[row.host] + ' 已' + verb + '，请重启对应的客户端。')
        await check()
      }
    } catch (e) {
      setError(String(e))
    } finally {
      setBusy('')
    }
  }
  return (
    <Dialog
      title="宿主安装"
      close={() => {
        if (!busy) close()
      }}
    >
      <section className="wl-hosts">
        {!plan ? (
          <>
            <div className="between">
              <strong>SpecRune 适配器</strong>
              <button className="secondary" disabled={!!busy} onClick={check}>
                <RefreshCw size={14} />
                检查适配
              </button>
            </div>
            <p>检查时会通过 npx 下载并运行与本机 SpecRune 匹配的安装器。安装或卸载前可预览变更。</p>
            <p>安装宿主会自动安装全局 Skills，卸载宿主时保留。</p>
            <p>
              {root
                ? 'Codex 仅作用于当前项目「' + base(root) + '」。'
                : '请先选择项目以管理 Codex。'}
              其他适配器在此管理全局安装，项目级安装请在项目卡片中操作。
            </p>
            {rows?.map((row) => (
              <div className="wl-host" key={row.host}>
                <div className="between">
                  <strong>{titles[row.host]}</strong>
                  <small>
                    {row.dir ? '当前项目' : '全局'} ·{' '}
                    {row.error ? '无法确认' : row.installed ? '已安装' : '未安装'}
                  </small>
                  <button
                    className="secondary"
                    disabled={!!busy || !!row.error}
                    onClick={() => action(row, true)}
                  >
                    {row.installed ? '卸载' : '安装'}
                  </button>
                </div>
                {row.error && <small className="danger">{row.error}</small>}
              </div>
            ))}
          </>
        ) : (
          <>
            <strong>
              {plan.row.installed ? '卸载' : '安装'} {titles[plan.row.host]}
            </strong>
            <p>{plan.row.dir || '全局安装位置'}</p>
            <pre>{plan.output}</pre>
            {plan.row.installed && (
              <label className="inline">
                <input
                  type="checkbox"
                  checked={plan.force}
                  disabled={!!busy}
                  onChange={(e) => action(plan.row, true, e.currentTarget.checked)}
                />
                强制删除已修改的文件
              </label>
            )}
            <footer>
              <button
                className="secondary"
                disabled={!!busy}
                onClick={() => {
                  setError('')
                  setPlan(undefined)
                }}
              >
                取消
              </button>
              <button
                className="primary"
                disabled={!!busy}
                onClick={() => action(plan.row, false, plan.force)}
              >
                确认{plan.row.installed ? '卸载' : '安装'}
              </button>
            </footer>
          </>
        )}
        {busy && <p role="status">{busy}</p>}
        {error && (
          <p className="danger" role="alert">
            {error}
          </p>
        )}
        {note && (
          <p className="inline">
            <PackageCheck size={16} />
            {note}
          </p>
        )}
      </section>
      <div hidden={!!plan}>
        <DshPlugin />
      </div>
    </Dialog>
  )
}
