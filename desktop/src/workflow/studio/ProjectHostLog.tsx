import { useEffect, useRef, useState } from 'react'
import { Check, ChevronRight, Copy, ScrollText } from 'lucide-react'
import { copyText } from '../../../../src/client/ui/kit/clipboard'
import { activityLimit, activityText, type ActivityEntry } from '../../panel/HostActivity'
import css from './ProjectHosts.module.css'

export function ProjectHostLog({ entries }: { entries: ActivityEntry[] }) {
  const body = useRef<HTMLDivElement>(null)
  const [notice, setNotice] = useState('')
  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(''), 3000)
    return () => window.clearTimeout(timer)
  }, [notice])
  const failures = entries.filter((entry) => entry.result === '失败' || entry.result === '超时')
  async function copy() {
    if (await copyText(entries.map(activityText).join('\n\n'))) {
      setNotice('已复制')
      return
    }
    const selection = window.getSelection()
    if (selection && body.current) {
      selection.selectAllChildren(body.current)
      setNotice('已选中，请手动复制')
    } else setNotice('无法复制，请手动选择日志')
  }
  return (
    <details className={css.log}>
      <summary>
        <ScrollText size={15} />
        操作日志
        <span>{entries.length} 条</span>
        {failures.length > 0 && <span className={css.failure}>{failures.length} 条失败</span>}
        <ChevronRight size={15} />
      </summary>
      <div className={css.logActions}>
        <span role="status">{notice || '仅保留本次打开后的最近 ' + activityLimit + ' 条记录'}</span>
        <button type="button" onClick={() => void copy()} disabled={!entries.length}>
          {notice === '已复制' ? <Check size={13} /> : <Copy size={13} />}
          复制日志
        </button>
      </div>
      <div ref={body} className={css.logBody} tabIndex={0} aria-label="操作日志内容">
        {entries.map((entry, index) => (
          <span key={index} data-result={entry.result}>
            {index > 0 && '\n\n'}
            {activityText(entry)}
          </span>
        ))}
      </div>
    </details>
  )
}
