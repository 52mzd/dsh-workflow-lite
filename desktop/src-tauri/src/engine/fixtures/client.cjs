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
createInterface({ input: process.stdin }).on('line', (line) => {
  const { jsonrpc, method, params, id, result } = JSON.parse(line)
  assert.equal(jsonrpc, dsh ? '2.0' : undefined)
  const reply = (result = {}) => send({ id, result })
  switch (method) {
    case 'initialize':
      if (dsh) {
        assert.equal(params.approvalRequests, true)
        assert.equal(params.provider, 'deepseek-official')
        assert.equal(params.model, 'deepseek-flash')
      }
      return reply(dsh ? { serverInfo: { name: 'deepseek-harness-sdk-runtime' } } : {})
    case 'initialized':
    case 'shutdown':
      return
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
