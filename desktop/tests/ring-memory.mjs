// node tests/ring-memory.mjs <Chrome DevTools port>
// Exercise the production CSS preload path. In dev mode the stylesheet is
// injected differently and the original detached-scene retention disappears.
import assert from 'node:assert/strict'
import { once } from 'node:events'
import { createServer } from 'node:http'
import { fileURLToPath } from 'node:url'
import { build } from 'vite'
import { newTab } from './browser.mjs'

const root = fileURLToPath(new URL('..', import.meta.url))
const { output } = await build({
  root,
  logLevel: 'error',
  build: {
    write: false,
    rollupOptions: {
      input: root + '/src/workflow/ring/scene/chart.js',
      preserveEntrySignatures: 'strict',
    },
  },
})
const files = new Map(output.map((file) => ['/' + file.fileName, file]))
const entry = '/' + output.find((file) => file.isEntry).fileName
const server = createServer((req, res) => {
  if (req.url === '/')
    return res
      .writeHead(200, { 'Content-Type': 'text/html' })
      .end('<title>ring-memory</title><body>')
  const file = files.get(req.url)
  if (!file) return res.writeHead(404).end()
  res.setHeader('Content-Type', file.type === 'chunk' ? 'text/javascript' : 'text/css')
  res.end(file.code ?? file.source)
})

async function exercise(path) {
  const { createSurface } = await import(path)
  const refs = []
  for (let i = 0; i < 3; i++) {
    const lifetime = new AbortController()
    const host = document.createElement('div')
    document.body.append(host)
    const shadow = host.attachShadow({ mode: 'open' })
    shadow.innerHTML =
      '<section id="flow"></section><div id="graphStatus"></div><button id="defineView"></button>'
    const find = (s) => shadow.querySelector(s)
    const surface = createSurface({ host, $: find, sheet: find('#flow'), signal: lifetime.signal })
    await surface.lazy()
    if (!host.querySelector('[data-workspace=task]')) throw Error('missing task surface')
    refs.push(new WeakRef(host))
    lifetime.abort()
    surface.dispose()
    host.remove()
  }
  window.retained = () => refs.filter((ref) => ref.deref()).length
  return document.querySelectorAll('link[rel=stylesheet]').length
}

const page = await newTab('ring-memory')
try {
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  await page.send('Page.navigate', { url: 'http://127.0.0.1:' + server.address().port + '/' })
  await page.until("document.title==='ring-memory' && !!document.body")
  assert.ok(
    await page.evaluate('(' + exercise + ')(' + JSON.stringify(entry) + ')'),
    'missing lazy stylesheet',
  )
  for (let i = 0; i < 3; i++) await page.send('HeapProfiler.collectGarbage')
  assert.equal(await page.evaluate('window.retained()'), 0, 'a detached ring survived GC')
  assert.deepEqual(page.errors, [])
  console.log('All three task surfaces released their hosts after GC.')
} finally {
  server.close()
  server.closeAllConnections()
  await page.close()
}
