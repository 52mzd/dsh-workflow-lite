import { useState } from 'react'
import { ArrowRightLeft, ArrowUpRight, ShieldQuestion } from 'lucide-react'
import { ClientQuestions } from '../../ClientQuestions'
import { type InputReply, type RelayHost, type Run, names } from '../../model'
import { invoke } from '../../shell'
import css from './Records.module.css'

interface Props {
  id: string
  root: string
  host: RelayHost
  question: NonNullable<Run['question']>
  stage?: { title: string; reveal?(): void }
  refresh?(): Promise<void>
}

export function sendDecision(
  root: string,
  id: string,
  question: string,
  decision: boolean | InputReply,
) {
  const reply =
    typeof decision === 'boolean'
      ? { allow: decision }
      : decision.kind === 'submit'
        ? { allow: true, answers: decision.answers }
        : { allow: false }
  return invoke<void>('studio_answer', { root, id, question, reply })
}

export function Decision({ id, root, host, question: q, stage, refresh }: Props) {
  const [busy, lock] = useState(false)
  const [error, fail] = useState('')
  async function answer(decision: boolean | InputReply) {
    if (busy) return
    lock(true)
    fail('')
    try {
      await sendDecision(root, id, q.id, decision)
    } catch (e) {
      fail(String(e))
      lock(false)
    }
    void refresh?.().catch((e) => fail(String(e)))
  }
  const handoff = q.kind === 'handoff'
  const source = stage?.reveal ? (
    <button className={css.source} onClick={stage.reveal} title="返回请求所在步骤">
      {stage.title}
      <ArrowUpRight size={14} />
    </button>
  ) : (
    <span className={css.source}>{stage?.title}</span>
  )
  return (
    <div
      className={css.decision}
      role="region"
      aria-label={handoff ? '交接确认' : q.kind === 'input' ? '补充信息' : '客户端审批'}
      data-kind={q.kind}
      aria-busy={busy}
    >
      {q.kind === 'input' ? (
        <>
          {stage && source}
          <ClientQuestions host={host} items={q.items} reply={answer} />
        </>
      ) : (
        <>
          <header>
            <h3>
              {handoff ? <ArrowRightLeft size={16} /> : <ShieldQuestion size={17} />}
              {handoff ? '这一步已完成' : names[host] + ' 请求审批'}
            </h3>
            {stage && source}
          </header>
          <pre>{q.message}</pre>
          <footer>
            <span>仅本次有效 · 15 分钟未确认将{handoff ? '停止交接' : '拒绝'}</span>
            <button disabled={busy} className={css.action} onClick={() => void answer(false)}>
              {handoff ? '结束接力' : '拒绝'}
            </button>
            <button
              disabled={busy}
              className={css.action}
              data-accept
              onClick={() => void answer(true)}
            >
              {handoff ? '交给下一步' : '允许一次'}
            </button>
          </footer>
        </>
      )}
      {error && <p role="alert">{error}</p>}
    </div>
  )
}
