import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { ClientQuestions, editAnswer, submission } from './ClientQuestions'
import type { InputQuestion } from './model'
import { invoke } from './shell'
import { sendDecision } from './workflow/studio/Decisions'

vi.mock('./shell', () => ({ invoke: vi.fn() }))

const pick: InputQuestion = {
  id: 'pick',
  header: '范围',
  question: '选择目标',
  detail: '详细说明',
  options: [{ label: '桌面版', description: '包含 Mac 和 Windows' }],
  multiSelect: false,
  isOther: false,
}

it('presents each supported input without selecting or submitting any option', () => {
  const reply = vi.fn()
  const markup = renderToStaticMarkup(
    <ClientQuestions
      host="dsh"
      items={[pick, { ...pick, id: 'multi', multiSelect: true, isOther: true }]}
      reply={reply}
    />,
  )
  for (const text of ['范围', '详细说明', '包含 Mac 和 Windows', '取消回答', '提交回答']) {
    expect(markup).toContain(text)
  }
  expect(markup).toContain('type="radio"')
  expect(markup).toContain('type="checkbox"')
  expect(markup).not.toContain('checked')
  expect(markup.match(/<textarea/g)).toHaveLength(1)
  expect(markup).toMatch(/disabled="">提交回答/)
  expect(markup).not.toContain('允许这一次')
  expect(reply).not.toHaveBeenCalled()
})

it('replaces single choices with text and combines text with multiple selections', () => {
  const first = { id: 'pick', selected: ['A'] }
  const custom = editAnswer(first, false, { text: '其他内容' })
  expect(custom).toEqual({ id: 'pick', selected: [], custom: '其他内容' })
  expect(editAnswer(custom, false, { label: 'A' })).toEqual(first)
  const multiple = editAnswer(first, true, { label: 'B' })
  const answer = editAnswer(multiple, true, { text: '其他内容' })
  expect(answer).toEqual({ id: 'pick', selected: ['A', 'B'], custom: '其他内容' })
  expect(editAnswer(answer, true, { label: 'A' }).selected).toEqual(['B'])
  expect(submission([answer, { id: 'free', selected: [], custom: '   ' }])).toBeUndefined()
})

it('sends answers and one-time approvals only to the selected project, run and question', async () => {
  const answers = [{ id: 'pick', selected: ['A'] }]
  const submit = submission(answers)
  if (!submit) throw new Error('Missing submission')
  const root = '/project'
  const id = 'run'
  await sendDecision(root, id, 'one', submit)
  await sendDecision(root, id, 'two', { kind: 'cancel' })
  await sendDecision(root, id, 'three', false)
  await sendDecision(root, id, 'four', true)
  expect(vi.mocked(invoke).mock.calls).toEqual([
    ['studio_answer', { root, id, question: 'one', reply: { allow: true, answers } }],
    ['studio_answer', { root, id, question: 'two', reply: { allow: false } }],
    ['studio_answer', { root, id, question: 'three', reply: { allow: false } }],
    ['studio_answer', { root, id, question: 'four', reply: { allow: true } }],
  ])
})
