import { useState } from 'react'
import { names, type Answer, type RelayHost, type InputQuestion, type InputReply } from './model'
import { TextArea } from './workflow/motion'
import styles from './ClientQuestions.module.css'

type Edit = { label: string } | { text: string }

export function editAnswer(answer: Answer, multi: boolean, edit: Edit): Answer {
  if ('text' in edit) {
    return { id: answer.id, selected: multi ? answer.selected : [], custom: edit.text }
  }
  if (!multi) return { id: answer.id, selected: [edit.label] }
  const selected = answer.selected.includes(edit.label)
    ? answer.selected.filter((label) => label !== edit.label)
    : [...answer.selected, edit.label]
  return { ...answer, selected }
}

export function submission(answers: Answer[]): InputReply | undefined {
  const complete = answers.map(({ id, selected, custom }) =>
    custom?.trim() ? { id, selected, custom } : { id, selected },
  )
  if (!complete.length || complete.some((a) => !a.selected.length && !a.custom)) return
  return { kind: 'submit', answers: complete }
}

export function ClientQuestions({
  host,
  items,
  reply,
}: {
  host: RelayHost
  items: InputQuestion[]
  reply: (answer: InputReply) => Promise<void>
}) {
  const [answers, setAnswers] = useState<Answer[]>(() =>
    items.map(({ id }) => ({ id, selected: [] })),
  )
  const [busy, setBusy] = useState(false)
  const ready = submission(answers)
  function change(index: number, edit: Edit) {
    setAnswers((old) =>
      old.map((a, i) => (index === i ? editAnswer(a, items[i].multiSelect, edit) : a)),
    )
  }
  async function send(answer: InputReply) {
    setBusy(true)
    try {
      await reply(answer)
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className={'approval ' + styles.questions}>
      <h3>{names[host]} 请求补充信息</h3>
      <p className="hint">回答将发送到当前会话，请勿填写密码或密钥。等待超过 15 分钟将取消回答。</p>
      {items.map((q, index) => (
        <fieldset key={q.id} disabled={busy}>
          <legend>
            {q.header && <small>{q.header} · </small>}
            {q.question}
            {q.multiSelect && '（可多选）'}
          </legend>
          {q.detail && <p>{q.detail}</p>}
          {q.options?.map(({ label, description }) => (
            <label className={styles.choice} key={label}>
              <input
                name={'client-question-' + index}
                type={q.multiSelect ? 'checkbox' : 'radio'}
                checked={answers[index].selected.includes(label)}
                onChange={() => change(index, { label })}
              />
              <span>
                {label}
                {description && <small>{description}</small>}
              </span>
            </label>
          ))}
          {q.isOther && (
            <TextArea
              aria-label={q.question + (q.options?.length ? ' · 其他回答' : ' · 回答')}
              autoComplete="off"
              placeholder={q.options?.length ? '其他回答' : '输入回答'}
              value={answers[index].custom ?? ''}
              onChange={(e) => change(index, { text: e.target.value })}
            />
          )}
        </fieldset>
      ))}
      <div className="inline">
        <button
          type="button"
          className="secondary"
          disabled={busy}
          onClick={() => send({ kind: 'cancel' })}
        >
          取消回答
        </button>
        <button
          type="button"
          className="primary"
          disabled={busy || !ready}
          onClick={() => ready && send(ready)}
        >
          提交回答
        </button>
      </div>
    </section>
  )
}
