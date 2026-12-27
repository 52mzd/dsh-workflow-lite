#!/usr/bin/env node
// A local, deterministic host for the Rust stdio integration tests.
const assert = require('node:assert/strict')
const fs = require('node:fs')
const { createInterface } = require('node:readline')

const args = process.argv.slice(2)
const dsh = args[0] === '--profile'
assert.deepEqual(args, dsh ? ['--profile', 'sdk'] : ['app-server', '--listen', 'stdio://'])
setTimeout(() => process.exit(2), 6000).unref()
const send = (frame) => console.log(JSON.stringify(dsh ? { jsonrpc: '2.0', ...frame } : frame))
const threadId = 'original'
const turnId = 'turn1'
const notify = (method, params) => send({ method, params: { threadId, turnId, ...params } })
let lastPrompt = ''
let wait
let currentSession
let userQuestions
function finishQuestion() {
  if (!dsh) return notify('turn/completed', { turn: { id: turnId, status: 'completed' } })
  send({
    method: 'session.event',
    params: {
      sessionId: currentSession,
      event: { type: 'turn/end', data: { reason: { kind: 'completed' } } },
    },
  })
  return send({ id: wait, result: {} })
}
function ask(sessionId) {
  currentSession = sessionId
  const options = [
    { label: 'A', description: 'First' },
    { label: 'B', description: 'Second' },
  ]
  const questions = [
    { id: 'pick', header: 'Choice', question: 'Which?', options },
    { id: 'note', header: 'Notes', question: 'Any notes?' },
  ]
  if (dsh) {
    questions[0].multiSelect = true
    questions[0].detail = 'Choose all that apply'
  } else {
    questions[1].options = null
  }
  const params = dsh
    ? { sessionId, requestId: 'req', questions }
    : { threadId, turnId, itemId: 'item', isBlocking: true, questions }
  if (lastPrompt.endsWith('mcp-question')) {
    return send({
      id: 'question',
      method: 'mcpServer/elicitation/request',
      params: {
        threadId,
        turnId,
        serverName: 'test',
        elicitationId: 'example',
        message: 'External URL',
        mode: 'url',
        url: 'https://example.invalid/',
      },
    })
  }
  if (lastPrompt.endsWith('other-question')) params[dsh ? 'sessionId' : 'threadId'] = 'other'
  if (lastPrompt.endsWith('old-question')) params.turnId = 'old'
  if (lastPrompt.endsWith('secret-question')) questions[1].isSecret = true
  if (lastPrompt.endsWith('approval-question')) {
    questions[0].intent = { kind: 'approval', approve: 'A', reject: 'B' }
  }
  const withdraw = lastPrompt.endsWith('withdraw-question')
  if (!dsh && withdraw) params.isBlocking = false
  send({ id: 'question', method: dsh ? 'user-question/ask' : 'item/tool/requestUserInput', params })
  // A notification for an unrelated request must leave this one open.
  send(
    dsh
      ? {
          method: 'user-question.cancelled',
          params: { sessionId, requestId: withdraw ? 'req' : 'other' },
        }
      : {
          method: 'serverRequest/resolved',
          params: { threadId, requestId: withdraw ? 'question' : 'other' },
        },
  )
  if (withdraw) finishQuestion()
}
createInterface({ input: process.stdin }).on('line', (line) => {
  const { jsonrpc, method, params, id, result } = JSON.parse(line)
  assert.equal(jsonrpc, dsh ? '2.0' : undefined)
  const reply = (result = {}) => send({ id, result })
  if (dsh && method?.startsWith('session/') && !params.sessionId) {
    assert.deepEqual(params, {})
    const message = {
      'session/wait': 'session/wait requires a sessionId string',
      'session/resume': 'session/resume requires a non-empty sessionId string',
      'session/working-directory/get': 'working-directory requests require a non-empty sessionId',
    }[method]
    assert.ok(message)
    return send({ id, error: { code: -32603, message } })
  }
  switch (method) {
    case 'initialize':
      if (dsh) {
        userQuestions = params.capabilities?.userQuestions
        assert.equal(params.approvalRequests, true)
        assert.equal(params.provider, 'deepseek-official')
        assert.equal(params.model, 'deepseek-flash')
      }
      return reply(dsh ? { serverInfo: { name: 'deepseek-harness-sdk-runtime' } } : {})
    case 'initialized':
      return
    case 'shutdown':
      return reply()
    case 'session/resume':
      return reply()
    case 'session/working-directory/get':
      return reply({ cwd: params.sessionId === 'stale' ? '..' : process.cwd() })
    case 'session/prompt':
      lastPrompt = params.contentBlocks[0].text
      fs.writeFileSync('sent', lastPrompt)
      return reply({ messageId: 'enqueued' })
    case 'session/wait': {
      wait = id
      const sessionId = params.sessionId
      if (lastPrompt.endsWith('question')) return ask(sessionId)
      const event = (type, data, target = sessionId) =>
        send({ method: 'session.event', params: { sessionId: target, event: { type, data } } })
      if (lastPrompt === 'phase') {
        const command = 'specrune context --mode phase --step 2.1'
        event('tool/call', {
          name: 'bash',
          callId: 'action1',
          arguments: JSON.stringify({ command }),
        })
        event('tool/call', { name: 'write', arguments: { command } })
        event('tool/call', { name: 'shell', arguments: { command: 'echo ' + command } })
      }
      event('turn/end', { reason: { kind: 'completed' } }, 'other')
      event('assistant/message', {
        message: {
          content: [
            { type: 'reasoning', text: 'private' },
            { type: 'text', text: 'hello' },
          ],
        },
      })
      event('turn/end', {
        reason:
          lastPrompt === 'fail'
            ? { kind: 'error', error: { message: 'model offline' } }
            : { kind: 'completed' },
      })
      return send({
        id: 'tool',
        method: 'approval/request',
        params:
          lastPrompt === 'phase'
            ? { sessionId, toolName: 'bash', callId: 'action1' }
            : { sessionId, toolName: 'edit' },
      })
    }
    case 'thread/start':
      return reply({ thread: { id: threadId } })
    case 'thread/resume':
      assert.equal(params.threadId, threadId)
      assert.equal(params.excludeTurns, true)
      return reply({ thread: { id: threadId } })
    case 'turn/start': {
      lastPrompt = params.input[0].text
      fs.writeFileSync('sent', lastPrompt)
      const turn = { id: turnId, status: 'inProgress' }
      notify('turn/started', { turn })
      reply({ turn })
      if (lastPrompt.endsWith('question')) return ask()
      notify('item/agentMessage/delta', { threadId: 'other', itemId: 'x', delta: 'other' })
      notify('item/agentMessage/delta', { turnId: 'old', itemId: 'x', delta: 'old' })
      notify('item/agentMessage/delta', { itemId: 'x', delta: 'hello' })
      notify('item/completed', { item: { type: 'agentMessage', id: 'x', text: 'hello' } })
      if (lastPrompt === 'phase') {
        const command = "/bin/zsh -lc 'specrune context --mode phase --step 2.1'"
        notify('item/started', { item: { type: 'commandExecution', command } })
        notify('item/started', { item: { type: 'agentMessage', command } })
      }
      if (lastPrompt === 'cancel') return
      return send({
        id: 'command',
        method: 'item/commandExecution/requestApproval',
        params: { threadId, turnId, command: 'example command' },
      })
    }
    case 'turn/interrupt':
      assert.equal(params.turnId, turnId)
      fs.writeFileSync('interrupt', 'received')
      return reply()
    case undefined:
      if (id === 'question') {
        fs.writeFileSync('response', line)
        if (dsh) assert.equal(userQuestions, true)
        return finishQuestion()
      }
      if (dsh) {
        assert.equal(result.outcome, 'rejected')
        return send({ id: wait, result: {} })
      }
      assert.equal(result.decision, 'accept')
      return notify('turn/completed', { turn: { id: turnId, status: 'completed' } })
    default:
      throw new Error(method)
  }
})
