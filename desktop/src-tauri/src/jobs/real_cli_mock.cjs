// Loopback OpenAI-compatible endpoints for the two real CLI processes.
// The Rust test caller has already created isolated homes and cleared credentials.
const assert = require('node:assert/strict')
const { spawn } = require('node:child_process')
const { once } = require('node:events')
const { writeFileSync } = require('node:fs')
const { createServer } = require('node:http')

function dsh(res) {
  const emit = (delta, finish_reason = null) => {
    const data = {
      id: 'chatcmpl-1',
      object: 'chat.completion.chunk',
      created: Math.floor(Date.now() / 1000),
      model: 'mock-model',
      choices: [{ index: 0, delta, finish_reason }],
    }
    res.write('data: ' + JSON.stringify(data) + '\n\n')
  }
  emit({ role: 'assistant', content: 'draft-from-dsh' })
  emit({}, 'stop')
  res.end('data: [DONE]\n\n')
}

function codex(res) {
  const text = 'checked-by-codex'
  const msg = {
    type: 'message',
    id: 'msg_1',
    role: 'assistant',
    status: 'completed',
    content: [{ type: 'output_text', text, annotations: [] }],
  }
  const emit = (type, event) =>
    res.write('event: ' + type + '\ndata: ' + JSON.stringify({ type, ...event }) + '\n\n')
  const response = {
    id: 'resp_1',
    object: 'response',
    created_at: Math.floor(Date.now() / 1000),
    status: 'in_progress',
    model: 'offline-model',
    output: [],
  }
  emit('response.created', { response })
  emit('response.output_item.added', {
    output_index: 0,
    item: { ...msg, status: 'in_progress', content: [] },
  })
  emit('response.output_text.delta', {
    item_id: msg.id,
    output_index: 0,
    content_index: 0,
    delta: text,
  })
  emit('response.output_item.done', { output_index: 0, item: msg })
  emit('response.completed', {
    response: {
      ...response,
      status: 'completed',
      output: [msg],
      usage: { input_tokens: 50, output_tokens: 4, total_tokens: 54 },
    },
  })
  res.end()
}

async function main() {
  const requests = []
  const server = createServer(async (req, res) => {
    if (!['/v1/chat/completions', '/v1/responses'].includes(req.url)) {
      res.writeHead(404).end('{}')
      return
    }
    let text = ''
    req.setEncoding('utf8')
    for await (const chunk of req) text += chunk
    requests.push({
      path: req.url,
      task: text.includes('Offline handoff fixture'),
      ...(text.includes('studio-check-A') && {
        graph:
          text.includes('studio-check-B') &&
          !text.includes('只执行第 1 步') &&
          text.includes('state.yaml'),
      }),
      handoff: text.includes('draft-from-dsh'),
    })
    res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' })
    if (req.url.endsWith('/responses')) codex(res)
    else dsh(res)
  })
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  try {
    const url = 'http://127.0.0.1:' + server.address().port + '/v1'
    writeFileSync(
      'codex/config.toml',
      `model = "offline-model"
model_provider = "localmock"
check_for_update_on_startup = false
[model_providers.localmock]
name = "Local"
base_url = "${url}"
wire_api = "responses"
requires_openai_auth = false
supports_websockets = false
[analytics]
enabled = false
`,
    )
    writeFileSync(
      'dsh/cordis.patch.yml',
      `- id: llm-pi-ai
  name: "@deepseek-ai/dsh-llm-pi-ai"
  config:
    providers:
      mock:
        displayName: Mock
        apiKeyEnv: MOCK_LLM_KEY
        api: openai-completions
        baseURL: ${url}
        models:
          - id: mock-model
            name: mock-model
            contextWindow: 100000
            input:
              - text
`,
    )
    const proc = spawn(
      process.argv[2],
      ['--exact', 'jobs::real_cli_test::managed_handoff', '--ignored', '--nocapture'],
      { stdio: 'inherit', env: { ...process.env, WF_HANDOFF_CHILD: '1' }, timeout: 90000 },
    )
    const [code] = await once(proc, 'exit')
    assert.equal(code, 0)
    assert.deepEqual(requests, [
      { path: '/v1/chat/completions', task: true, handoff: false },
      { path: '/v1/responses', task: true, handoff: true },
      { path: '/v1/chat/completions', task: false, handoff: false, graph: true },
      { path: '/v1/responses', task: false, handoff: false, graph: true },
      { path: '/v1/chat/completions', task: false, handoff: false, graph: true },
    ])
  } finally {
    server.closeAllConnections()
    server.close()
  }
}
main().catch((error) => {
  console.error(error)
  process.exitCode = 1
})
