import { useState } from 'react'
import { CornerUpLeft, Pause, Play, Workflow } from 'lucide-react'
import { errorMessage } from '../../../../src/client/rpc'
import { invoke } from '../../shell'
import type { ManagedProgress } from './execution'
import css from './Records.module.css'

type Props = {
  root: string
  id: string
  progress: ManagedProgress
  live: boolean
  stopping: boolean
  refresh?(): Promise<void>
}

export function ManagedControls({ root, id, progress, live, stopping, refresh }: Props) {
  const [busy, lock] = useState(false)
  const [error, fail] = useState('')
  const { phase, round, paused, pauseRequested, returning, summary } = progress
  const resume = paused || pauseRequested
  const disabled = busy || stopping || returning
  const state = returning
    ? '本轮结束后交还'
    : paused
      ? '已暂停'
      : pauseRequested
        ? '本轮结束后暂停'
        : ''
  async function control(action: 'pause' | 'resume' | 'return') {
    if (disabled || !live) return
    lock(true)
    fail('')
    try {
      await invoke('studio_manage_control', { root, id, action })
      await refresh?.()
    } catch (err) {
      fail(errorMessage(err))
    } finally {
      lock(false)
    }
  }
  return (
    <section className={css.managed} aria-label="会话托管">
      <div>
        <strong role="status">
          <Workflow size={16} />
          {['托管', round ? '第 ' + round + ' 轮' : '', phase, live && state]
            .filter(Boolean)
            .join(' · ')}
        </strong>
        {live && (
          <div className={css.actions}>
            <button
              className={css.action}
              disabled={disabled}
              onClick={() => void control(resume ? 'resume' : 'pause')}
            >
              {resume ? <Play size={13} /> : <Pause size={13} />}
              {paused ? '继续托管' : pauseRequested ? '取消暂停' : '本轮后暂停'}
            </button>
            <button
              className={css.action}
              disabled={disabled}
              title="结束托管并交还控制，当前轮会继续完成"
              onClick={() => void control('return')}
            >
              <CornerUpLeft size={14} />
              {returning ? '交还中…' : paused ? '交还控制' : '本轮后交还'}
            </button>
          </div>
        )}
      </div>
      {summary && <p>{summary}</p>}
      {live && error && <p role="alert">{error}</p>}
    </section>
  )
}
